package mcpbridge

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"ai-specs.dev/ai-specs/internal/credentials"
)

const (
	oauthTimeout = 15 * time.Second
	// expirySlack renews a token before the server can reject it mid-call.
	expirySlack  = 60 * time.Second
	maxOAuthBody = 1 << 20
)

// OAuthClient is the OAuth client configured for one server. ID and Secret are
// resolved values: they live in memory only. An empty ID means the client is
// registered with the authorization server at login. SecretVariable names the
// variable Secret comes from, for messages; it may be empty.
type OAuthClient struct {
	ID, Secret, SecretVariable, Scope, RedirectURI string
}

// OAuth keeps the login of one server in an encrypted store under the global
// credentials directory, shared by every agent and project that uses the server.
type OAuth struct {
	Name      string
	ServerURL string
	Client    OAuthClient
	Dir       string
	HTTP      *http.Client
}

// loginRequired means there is no usable login; its text names the command.
type loginRequired struct{ name, reason string }

func (e *loginRequired) Error() string {
	return fmt.Sprintf("%s; run: ai-specs mcp login %s", e.reason, e.name)
}

// login is what one successful login leaves in the store. The configured client
// secret is not part of it; only a secret issued by a registration is.
type login struct {
	Access       string    `json:"access"`
	Refresh      string    `json:"refresh,omitempty"`
	Expiry       time.Time `json:"expiry"`
	TokenURL     string    `json:"token_url"`
	Resource     string    `json:"resource"`
	SecretPost   bool      `json:"secret_post,omitempty"`
	ClientID     string    `json:"client_id"`
	IssuedSecret string    `json:"issued_secret,omitempty"`
}

// OAuthDir is where the logins of HTTP servers are kept.
func OAuthDir() string {
	dir := credentials.DefaultDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "mcp-oauth")
}

func (o *OAuth) key() string {
	sum := sha256.Sum256([]byte(o.ServerURL + "\n" + o.Client.ID))
	return "L_" + hex.EncodeToString(sum[:16])
}

func (o *OAuth) store() credentials.Store { return credentials.Store{Dir: o.Dir} }

func (o *OAuth) load() (login, error) {
	values, err := o.store().Values()
	if err != nil {
		return login{}, err
	}
	raw := values[o.key()]
	if raw == "" {
		return login{}, &loginRequired{o.Name, "not logged in"}
	}
	var saved login
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		return login{}, &loginRequired{o.Name, "the saved login is unreadable"}
	}
	return saved, nil
}

func (o *OAuth) save(saved login) error {
	raw, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	return o.store().Set(o.key(), string(raw))
}

// LoggedIn reports whether a login is stored, without contacting the server.
func (o *OAuth) LoggedIn() bool {
	_, err := o.load()
	return err == nil
}

// Logout forgets the stored login.
func (o *OAuth) Logout() (bool, error) { return o.store().Unset(o.key()) }

// Token implements TokenSource.
func (o *OAuth) Token(ctx context.Context) (string, error) {
	saved, err := o.load()
	if err != nil {
		return "", err
	}
	if saved.Expiry.IsZero() || time.Until(saved.Expiry) > expirySlack {
		return saved.Access, nil
	}
	if saved.Refresh == "" {
		if time.Until(saved.Expiry) > 0 {
			return saved.Access, nil
		}
		return "", &loginRequired{o.Name, "the login expired"}
	}
	return o.Renew(ctx, saved.Access)
}

// Renew implements TokenSource. The lock spans processes: several agents share
// one login, and a server that rotates refresh tokens accepts each only once.
func (o *OAuth) Renew(ctx context.Context, stale string) (string, error) {
	unlock, err := credentials.Lock(filepath.Join(o.Dir, "renew"))
	if err != nil {
		return "", err
	}
	defer unlock()
	saved, err := o.load()
	if err != nil {
		return "", err
	}
	if saved.Access != stale {
		return saved.Access, nil // another process renewed it meanwhile
	}
	if saved.Refresh == "" {
		return "", &loginRequired{o.Name, "the login expired"}
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {saved.Refresh}}
	if saved.Resource != "" {
		form.Set("resource", saved.Resource)
	}
	answer, err := o.token(ctx, saved, form)
	if err != nil {
		var rejected *tokenRejected
		if errors.As(err, &rejected) {
			return "", &loginRequired{o.Name, "the login is no longer valid (" + rejected.code + ")"}
		}
		return "", fmt.Errorf("cannot renew the login: %w", err)
	}
	refresh := saved.Refresh
	answer.apply(&saved)
	if saved.Refresh == "" {
		saved.Refresh = refresh
	}
	if err := o.save(saved); err != nil {
		return "", err
	}
	return saved.Access, nil
}

type tokenAnswer struct {
	AccessToken  string  `json:"access_token"`
	RefreshToken string  `json:"refresh_token"`
	ExpiresIn    float64 `json:"expires_in"`
	Error        string  `json:"error"`
}

func (t tokenAnswer) apply(saved *login) {
	saved.Access, saved.Refresh, saved.Expiry = t.AccessToken, t.RefreshToken, time.Time{}
	if t.ExpiresIn > 0 {
		saved.Expiry = time.Now().Add(time.Duration(t.ExpiresIn) * time.Second).UTC()
	}
}

type tokenRejected struct{ code string }

func (e *tokenRejected) Error() string { return "the authorization server answered " + e.code }

var oauthCodeRe = regexp.MustCompile(`^[a-z_]{1,64}$`)

func (o *OAuth) token(ctx context.Context, saved login, form url.Values) (tokenAnswer, error) {
	secret := o.Client.Secret
	if saved.IssuedSecret != "" {
		secret = saved.IssuedSecret
	}
	if secret == "" || saved.SecretPost {
		form.Set("client_id", saved.ClientID)
	}
	if secret != "" && saved.SecretPost {
		form.Set("client_secret", secret)
	}
	ctx, cancel := context.WithTimeout(ctx, oauthTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, saved.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenAnswer{}, errors.New("the token endpoint is not a valid URL")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if secret != "" && !saved.SecretPost {
		req.SetBasicAuth(url.QueryEscape(saved.ClientID), url.QueryEscape(secret))
	}
	resp, err := o.HTTP.Do(req)
	if err != nil {
		return tokenAnswer{}, scrub(err)
	}
	defer resp.Body.Close()
	var answer tokenAnswer
	decodeErr := json.NewDecoder(io.LimitReader(resp.Body, maxOAuthBody)).Decode(&answer)
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode < 500 && oauthCodeRe.MatchString(answer.Error) {
			return tokenAnswer{}, &tokenRejected{answer.Error}
		}
		return tokenAnswer{}, fmt.Errorf("the token endpoint answered HTTP %d", resp.StatusCode)
	}
	if decodeErr != nil || answer.AccessToken == "" {
		return tokenAnswer{}, errors.New("the token endpoint did not return a token")
	}
	return answer, nil
}

// authServer is what login needs from the server's published OAuth metadata.
type authServer struct {
	Issuer       string   `json:"issuer"`
	AuthorizeURL string   `json:"authorization_endpoint"`
	TokenURL     string   `json:"token_endpoint"`
	RegisterURL  string   `json:"registration_endpoint"`
	TokenAuth    []string `json:"token_endpoint_auth_methods_supported"`
	PKCE         []string `json:"code_challenge_methods_supported"`

	resource string
	scopes   []string
}

var resourceMetadataRe = regexp.MustCompile(`(?i)resource_metadata="?([^",\s]+)"?`)

// discover follows RFC 9728 (which authorization server protects this resource)
// and RFC 8414 (where its endpoints are).
func (o *OAuth) discover(ctx context.Context) (authServer, error) {
	server, err := url.Parse(o.ServerURL)
	if err != nil || server.Host == "" {
		return authServer{}, errors.New("the server URL is not valid")
	}
	origin := server.Scheme + "://" + server.Host
	path := strings.TrimRight(server.EscapedPath(), "/")

	var candidates []string
	if published := o.challenge(ctx); published != "" {
		candidates = append(candidates, published)
	}
	candidates = append(candidates, origin+"/.well-known/oauth-protected-resource"+path)
	if path != "" {
		candidates = append(candidates, origin+"/.well-known/oauth-protected-resource")
	}
	var protected struct {
		Resource string   `json:"resource"`
		Servers  []string `json:"authorization_servers"`
		Scopes   []string `json:"scopes_supported"`
	}
	issuer := origin // servers older than RFC 9728 are their own issuer
	for _, candidate := range candidates {
		if o.getJSON(ctx, candidate, &protected) == nil && len(protected.Servers) > 0 {
			issuer = protected.Servers[0]
			break
		}
	}
	base, err := url.Parse(issuer)
	if err != nil || !allowedEndpoint(issuer, server.Scheme) {
		return authServer{}, errors.New("the server publishes an authorization server that is not a valid HTTPS address")
	}
	baseOrigin := base.Scheme + "://" + base.Host
	basePath := strings.TrimRight(base.EscapedPath(), "/")
	for _, candidate := range []string{
		baseOrigin + "/.well-known/oauth-authorization-server" + basePath,
		baseOrigin + "/.well-known/openid-configuration" + basePath,
		baseOrigin + basePath + "/.well-known/openid-configuration",
	} {
		var found authServer
		if o.getJSON(ctx, candidate, &found) != nil || found.AuthorizeURL == "" || found.TokenURL == "" {
			continue
		}
		if strings.TrimRight(found.Issuer, "/") != strings.TrimRight(issuer, "/") {
			return authServer{}, fmt.Errorf("the authorization server at %s identifies itself as another issuer", base.Host)
		}
		for _, endpoint := range []string{found.AuthorizeURL, found.TokenURL, found.RegisterURL} {
			if endpoint != "" && !allowedEndpoint(endpoint, server.Scheme) {
				return authServer{}, fmt.Errorf("the authorization server at %s publishes an endpoint without HTTPS", base.Host)
			}
		}
		// The resource travels through the browser: no query, which may be a key.
		found.resource, found.scopes = origin+server.EscapedPath(), protected.Scopes
		if protected.Resource != "" && strings.HasPrefix(o.ServerURL, strings.TrimRight(protected.Resource, "/")) {
			found.resource = protected.Resource
		}
		return found, nil
	}
	return authServer{}, fmt.Errorf("%s publishes no OAuth configuration", server.Host)
}

func allowedEndpoint(raw, serverScheme string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Host != "" && (u.Scheme == "https" || (u.Scheme == "http" && serverScheme == "http"))
}

// challenge asks the server without a token and reads where its metadata is.
func (o *OAuth) challenge(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, oauthTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.ServerURL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	if err != nil {
		return ""
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := o.HTTP.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	for _, header := range resp.Header.Values("WWW-Authenticate") {
		if m := resourceMetadataRe.FindStringSubmatch(header); m != nil && allowedEndpoint(m[1], req.URL.Scheme) {
			return m[1]
		}
	}
	return ""
}

func (o *OAuth) getJSON(ctx context.Context, address string, into any) error {
	ctx, cancel := context.WithTimeout(ctx, oauthTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := o.HTTP.Do(req)
	if err != nil {
		return scrub(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &statusError{resp.StatusCode}
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxOAuthBody)).Decode(into)
}

func randomToken() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw) // crypto/rand.Read never fails since Go 1.24
	return base64.RawURLEncoding.EncodeToString(raw)
}
