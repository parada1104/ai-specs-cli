package mcpbridge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"
)

const defaultRedirectURI = "http://localhost:8787/callback"

// loginWait bounds how long login waits for the browser.
var loginWait = 5 * time.Minute

// Login runs the authorization-code flow with PKCE: it listens on the loopback
// redirect address, sends the user to the browser through open, and stores the
// resulting login. Nothing secret is printed or passed to the browser.
func (o *OAuth) Login(ctx context.Context, open func(address string)) error {
	server, err := o.discover(ctx)
	if err != nil {
		return err
	}
	if len(server.PKCE) > 0 && !slices.Contains(server.PKCE, "S256") {
		return errors.New("the authorization server does not support PKCE with S256")
	}
	redirect := o.Client.RedirectURI
	if redirect == "" {
		redirect = defaultRedirectURI
	}
	callback, err := url.Parse(redirect)
	if err != nil || callback.Scheme != "http" || callback.Port() == "" || !isLoopback(callback.Hostname()) {
		return fmt.Errorf("the redirect URI %s must be http on localhost with a port", redirect)
	}
	listeners, err := listenLoopback(callback.Port())
	if err != nil {
		return fmt.Errorf("port %s for the login callback is not available; close whatever uses it (another login, or an agent logging in by itself) and retry", callback.Port())
	}

	saved := login{TokenURL: server.TokenURL, Resource: server.resource, ClientID: o.Client.ID,
		SecretPost: len(server.TokenAuth) > 0 && !slices.Contains(server.TokenAuth, "client_secret_basic")}
	if saved.ClientID == "" {
		if err := o.register(ctx, server, redirect, &saved); err != nil {
			closeAll(listeners)
			return err
		}
	}

	state, verifier := randomToken(), randomToken()
	challenge := sha256.Sum256([]byte(verifier))
	authorize, err := url.Parse(server.AuthorizeURL)
	if err != nil {
		closeAll(listeners)
		return errors.New("the authorization endpoint is not a valid URL")
	}
	query := authorize.Query()
	for name, value := range map[string]string{
		"response_type": "code", "client_id": saved.ClientID, "redirect_uri": redirect,
		"state": state, "code_challenge_method": "S256", "resource": saved.Resource,
		"code_challenge": base64.RawURLEncoding.EncodeToString(challenge[:]),
	} {
		query.Set(name, value)
	}
	if scope := o.scope(server); scope != "" {
		query.Set("scope", scope)
	}
	authorize.RawQuery = query.Encode()

	type result struct {
		code string
		err  error
	}
	results := make(chan result, 1)
	path := callback.Path
	if path == "" {
		path = "/"
	}
	web := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		got := r.URL.Query()
		if got.Get("state") != state {
			http.Error(w, "This login does not match the one in progress.", http.StatusBadRequest)
			return
		}
		res := result{code: got.Get("code")}
		if res.code == "" {
			reason := got.Get("error")
			if !oauthCodeRe.MatchString(reason) {
				reason = "no authorization code"
			}
			res.err = fmt.Errorf("the login was not granted: %s", reason)
			http.Error(w, "Login not granted. You can close this tab.", http.StatusOK)
		} else {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "Login received. You can close this tab and go back to the terminal.")
		}
		select {
		case results <- res:
		default:
		}
	})}
	for _, l := range listeners {
		go func() { _ = web.Serve(l) }()
	}
	defer func() {
		// Let the browser receive the page before the listener goes away.
		stop, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = web.Shutdown(stop)
	}()

	open(authorize.String())
	var res result
	select {
	case res = <-results:
	case <-ctx.Done():
		return errors.New("login cancelled")
	case <-time.After(loginWait):
		return fmt.Errorf("no answer from the browser after %s", loginWait)
	}
	if res.err != nil {
		return res.err
	}
	answer, err := o.token(ctx, saved, url.Values{
		"grant_type": {"authorization_code"}, "code": {res.code}, "redirect_uri": {redirect},
		"code_verifier": {verifier}, "resource": {saved.Resource},
	})
	if err != nil {
		return fmt.Errorf("the login could not be completed: %w%s", err, o.clientAdvice(err))
	}
	answer.apply(&saved)
	return o.save(saved)
}

// clientAdvice says what to check when the server rejects the configured client:
// only it knows whether the client is confidential, so a missing secret shows here.
func (o *OAuth) clientAdvice(err error) string {
	var rejected *tokenRejected
	if o.Client.ID == "" || !errors.As(err, &rejected) || rejected.code != "invalid_client" {
		return ""
	}
	variable := o.Client.SecretVariable
	if variable == "" {
		variable = "oauth client_secret for this entry"
	}
	if o.Client.Secret == "" {
		return ". Check the client ID. No client secret was sent: if the application is confidential, set " + variable
	}
	return ". Check the client ID and " + variable + "; if the application is not confidential, remove the secret"
}

func (o *OAuth) scope(server authServer) string {
	if o.Client.Scope != "" {
		return o.Client.Scope
	}
	return strings.Join(server.scopes, " ")
}

// register creates a client for servers whose entry configures none (RFC 7591).
func (o *OAuth) register(ctx context.Context, server authServer, redirect string, saved *login) error {
	if server.RegisterURL == "" {
		return errors.New("the server needs an OAuth client: configure oauth client_id for this entry")
	}
	method := "none"
	if len(server.TokenAuth) > 0 && !slices.Contains(server.TokenAuth, "none") {
		method = "client_secret_basic"
		if saved.SecretPost {
			method = "client_secret_post"
		}
	}
	metadata := map[string]any{
		"client_name": "ai-specs", "redirect_uris": []string{redirect},
		"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"},
		"token_endpoint_auth_method": method,
	}
	if scope := o.scope(server); scope != "" {
		metadata["scope"] = scope
	}
	body, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, oauthTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.RegisterURL, bytes.NewReader(body))
	if err != nil {
		return errors.New("the registration endpoint is not a valid URL")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := o.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("cannot register the client: %w", scrub(err))
	}
	defer resp.Body.Close()
	var issued struct {
		ID     string `json:"client_id"`
		Secret string `json:"client_secret"`
	}
	decodeErr := json.NewDecoder(io.LimitReader(resp.Body, maxOAuthBody)).Decode(&issued)
	if resp.StatusCode/100 != 2 || decodeErr != nil || issued.ID == "" {
		return fmt.Errorf("the server refused to register a client (HTTP %d); configure oauth client_id for this entry", resp.StatusCode)
	}
	saved.ClientID, saved.IssuedSecret = issued.ID, issued.Secret
	return nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// listenLoopback binds the port on both loopback families: the browser may
// resolve localhost to either.
func listenLoopback(port string) ([]net.Listener, error) {
	v4, err := net.Listen("tcp4", "127.0.0.1:"+port)
	if err != nil {
		return nil, err
	}
	v6, err := net.Listen("tcp6", "[::1]:"+port)
	switch {
	case err == nil:
		return []net.Listener{v4, v6}, nil
	case errors.Is(err, syscall.EADDRINUSE):
		// Whoever holds it could receive the login's answer.
		_ = v4.Close()
		return nil, err
	}
	return []net.Listener{v4}, nil // no IPv6 on this host
}

func closeAll(listeners []net.Listener) {
	for _, l := range listeners {
		_ = l.Close()
	}
}

// NewHTTPClient is the client logins and bridges share.
func NewHTTPClient() *http.Client { return newHTTPClient() }
