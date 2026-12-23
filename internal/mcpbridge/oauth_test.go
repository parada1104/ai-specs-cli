package mcpbridge

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// idp is an MCP server with its authorization server on the same host.
type idp struct {
	srv *httptest.Server

	// knobs, set before the first request
	challenge    string // published in WWW-Authenticate, as a path
	resourceMeta map[string]bool
	issuerPath   string // "" means the origin is the issuer
	issuerName   string // overrides the issuer the metadata claims
	endpoints    map[string]string
	authMethods  []string
	registration string // JSON answered by /register

	mu          sync.Mutex
	tokenForms  []url.Values
	basic       []string
	registered  map[string]any
	paths       []string
	refresh     string
	n           int
	omitRefresh bool
	tokenStatus int
	tokenBody   string
}

func newIDP(t *testing.T) *idp {
	t.Helper()
	p := &idp{refresh: "SEEDED-REFRESH-0"}
	p.srv = serve(t, p.ServeHTTP)
	return p
}

func (p *idp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.paths = append(p.paths, r.URL.Path)
	base := "http://" + r.Host
	if r.TLS != nil {
		base = "https://" + r.Host
	}
	issuer := base + p.issuerPath
	switch {
	case r.URL.Path == "/mcp":
		if p.challenge != "" {
			w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token", resource_metadata="`+base+p.challenge+`"`)
		}
		w.WriteHeader(http.StatusUnauthorized)
	case p.resourceMeta[r.URL.Path]:
		_ = json.NewEncoder(w).Encode(map[string]any{"resource": base + "/mcp", "authorization_servers": []string{issuer}, "scopes_supported": []string{"read", "write"}})
	case r.URL.Path == "/.well-known/oauth-authorization-server"+p.issuerPath:
		if p.issuerName != "" {
			issuer = p.issuerName
		}
		meta := map[string]any{"issuer": issuer, "authorization_endpoint": base + "/authorize", "token_endpoint": base + "/token"}
		if p.registration != "" {
			meta["registration_endpoint"] = base + "/register"
		}
		if p.authMethods != nil {
			meta["token_endpoint_auth_methods_supported"] = p.authMethods
		}
		for k, v := range p.endpoints {
			meta[k] = v
		}
		_ = json.NewEncoder(w).Encode(meta)
	case r.URL.Path == "/register":
		_ = json.NewDecoder(r.Body).Decode(&p.registered)
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, p.registration)
	case r.URL.Path == "/token":
		p.serveToken(w, r)
	default:
		http.NotFound(w, r)
	}
}

// serveToken rotates refresh tokens: each one is accepted exactly once.
func (p *idp) serveToken(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	p.tokenForms = append(p.tokenForms, r.PostForm)
	user, pass, ok := r.BasicAuth()
	if ok {
		p.basic = append(p.basic, user+":"+pass)
	}
	if p.tokenStatus != 0 {
		w.WriteHeader(p.tokenStatus)
		_, _ = io.WriteString(w, p.tokenBody)
		return
	}
	if r.PostForm.Get("grant_type") == "refresh_token" && r.PostForm.Get("refresh_token") != p.refresh {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"invalid_grant","error_description":"SEEDED-DESCRIPTION `+r.PostForm.Get("refresh_token")+`"}`)
		return
	}
	p.n++
	out := map[string]any{"access_token": "SEEDED-ACCESS-" + strconv.Itoa(p.n), "expires_in": 3600}
	if !p.omitRefresh {
		p.refresh = "SEEDED-REFRESH-" + strconv.Itoa(p.n)
		out["refresh_token"] = p.refresh
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (p *idp) oauth(t *testing.T, client OAuthClient) *OAuth {
	t.Helper()
	if client.RedirectURI == "" {
		client.RedirectURI = "http://127.0.0.1:" + freePort(t) + "/callback"
	}
	return &OAuth{Name: "srv", ServerURL: p.srv.URL + "/mcp", Client: client, Dir: filepath.Join(t.TempDir(), "mcp-oauth"), HTTP: NewHTTPClient()}
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

// visit calls the loopback callback as a browser would and returns the status.
func visit(t *testing.T, redirect string, query url.Values) int {
	t.Helper()
	resp, err := http.Get(redirect + "?" + query.Encode())
	if err != nil {
		t.Errorf("callback: %v", err)
		return 0
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

// browserLogin runs Login with a browser that grants access, and returns the authorize URL.
func browserLogin(t *testing.T, o *OAuth) (*url.URL, error) {
	t.Helper()
	var authorize *url.URL
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	err := o.Login(ctx, func(address string) {
		u, err := url.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		authorize = u
		q := u.Query()
		go visit(t, q.Get("redirect_uri"), url.Values{"state": {q.Get("state")}, "code": {"SEEDED-CODE"}})
	})
	return authorize, err
}

func TestLoginDiscovery(t *testing.T) {
	cases := map[string]struct {
		setup    func(p *idp)
		scope    string
		resource bool
	}{
		"WWW-Authenticate": {func(p *idp) {
			p.challenge = "/custom/metadata"
			p.resourceMeta = map[string]bool{"/custom/metadata": true}
			p.issuerPath = "/tenant"
		}, "read write", true},
		"well-known with path": {func(p *idp) {
			p.resourceMeta = map[string]bool{"/.well-known/oauth-protected-resource/mcp": true}
		}, "read write", true},
		"well-known at the root": {func(p *idp) {
			p.resourceMeta = map[string]bool{"/.well-known/oauth-protected-resource": true}
		}, "read write", true},
		"server is its own issuer": {func(*idp) {}, "", true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			p := newIDP(t)
			tc.setup(p)
			o := p.oauth(t, OAuthClient{ID: "cid"})
			authorize, err := browserLogin(t, o)
			if err != nil {
				t.Fatalf("%v; paths %v", err, p.paths)
			}
			q := authorize.Query()
			if q.Get("resource") != o.ServerURL || q.Get("scope") != tc.scope || q.Get("code_challenge_method") != "S256" || q.Get("client_id") != "cid" {
				t.Fatalf("authorize query = %v", q)
			}
			form := p.tokenForms[0]
			if form.Get("code") != "SEEDED-CODE" || form.Get("code_verifier") == "" || form.Get("resource") != o.ServerURL || form.Get("client_id") != "cid" {
				t.Fatalf("token form = %v", form)
			}
			if token, err := o.Token(context.Background()); err != nil || token != "SEEDED-ACCESS-1" || !o.LoggedIn() {
				t.Fatalf("token after login: %q %v", token, err)
			}
		})
	}
}

func TestLoginRefusesBadMetadata(t *testing.T) {
	t.Run("issuer mismatch", func(t *testing.T) {
		p := newIDP(t)
		p.issuerName = "http://other.example"
		_, err := browserLogin(t, p.oauth(t, OAuthClient{ID: "cid"}))
		if err == nil || !strings.Contains(err.Error(), "another issuer") {
			t.Fatalf("err = %v", err)
		}
	})
	for _, endpoint := range []string{"authorization_endpoint", "token_endpoint", "registration_endpoint"} {
		t.Run("plain http "+endpoint+" for an https server", func(t *testing.T) {
			p := &idp{endpoints: map[string]string{endpoint: "http://127.0.0.1:1/x"}}
			p.srv = httptest.NewTLSServer(p)
			t.Cleanup(p.srv.Close)
			o := p.oauth(t, OAuthClient{ID: "cid"})
			o.HTTP = p.srv.Client()
			err := o.Login(context.Background(), func(string) { t.Fatal("browser opened") })
			if err == nil || !strings.Contains(err.Error(), "without HTTPS") {
				t.Fatalf("err = %v", err)
			}
		})
	}
	t.Run("nothing published", func(t *testing.T) {
		srv := serve(t, http.NotFound)
		o := &OAuth{Name: "srv", ServerURL: srv.URL + "/mcp?k=SEEDED-QUERY", Dir: t.TempDir(), HTTP: NewHTTPClient()}
		err := o.Login(context.Background(), func(string) { t.Fatal("browser opened") })
		if err == nil || !strings.Contains(err.Error(), "no OAuth configuration") {
			t.Fatalf("err = %v", err)
		}
		assertNoSeeds(t, err.Error())
	})
}

// The metadata of an https server must not come from a plain-http issuer: anyone
// on the path could point the token endpoint at their own https host.
func TestPlainHTTPIssuerRefusedForAnHTTPSServer(t *testing.T) {
	plain := newIDP(t)
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/oauth-protected-resource/mcp" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"authorization_servers": []string{plain.srv.URL}})
	}))
	t.Cleanup(secure.Close)
	plain.endpoints = map[string]string{"authorization_endpoint": secure.URL + "/authorize", "token_endpoint": secure.URL + "/token"}
	o := plain.oauth(t, OAuthClient{ID: "cid"})
	o.ServerURL, o.HTTP = secure.URL+"/mcp", secure.Client()
	opened := false
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := o.Login(ctx, func(string) { opened = true; cancel() })
	if opened || err == nil {
		t.Fatalf("login went on with metadata fetched over plain http: opened=%v err=%v", opened, err)
	}
}

func TestConfidentialClientSendsItsSecretAsTheServerAccepts(t *testing.T) {
	for name, methods := range map[string][]string{"default": nil, "basic": {"client_secret_post", "client_secret_basic"}, "post": {"client_secret_post"}} {
		t.Run(name, func(t *testing.T) {
			p := newIDP(t)
			p.authMethods = methods
			o := p.oauth(t, OAuthClient{ID: "c id", Secret: "SEEDED s:ecret", Scope: "mine"})
			authorize, err := browserLogin(t, o)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(authorize.String(), "SEEDED") || authorize.Query().Get("scope") != "mine" {
				t.Fatalf("authorize = %s", authorize)
			}
			if _, err := o.Renew(context.Background(), "SEEDED-ACCESS-1"); err != nil {
				t.Fatal(err)
			}
			for i, form := range p.tokenForms {
				if name == "post" {
					if form.Get("client_secret") != "SEEDED s:ecret" || form.Get("client_id") != "c id" {
						t.Fatalf("form %d = %v", i, form)
					}
				} else if form.Get("client_secret") != "" || form.Get("client_id") != "" {
					t.Fatalf("form %d carries the client in the body: %v", i, form)
				}
			}
			want := 2
			if name == "post" {
				want = 0
			}
			if len(p.basic) != want || (want > 0 && p.basic[0] != "c+id:SEEDED+s%3Aecret") {
				t.Fatalf("basic = %v", p.basic)
			}
		})
	}
}

func TestInvalidClientSaysWhatToCheck(t *testing.T) {
	cases := map[string]struct {
		client OAuthClient
		want   string
	}{
		"no secret": {OAuthClient{ID: "cid", SecretVariable: "MY_SECRET"},
			"No client secret was sent: if the application is confidential, set MY_SECRET"},
		"no secret declared": {OAuthClient{ID: "cid"},
			"No client secret was sent: if the application is confidential, set oauth client_secret for this entry"},
		"with secret": {OAuthClient{ID: "cid", Secret: "SEEDED-CLIENT-SECRET", SecretVariable: "MY_SECRET"},
			"Check the client ID and MY_SECRET; if the application is not confidential, remove the secret"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			p := newIDP(t)
			p.tokenStatus, p.tokenBody = http.StatusUnauthorized, `{"error":"invalid_client","error_description":"SEEDED-DESCRIPTION"}`
			_, err := browserLogin(t, p.oauth(t, tc.client))
			if err == nil || !strings.Contains(err.Error(), "answered invalid_client. ") || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			assertNoSeeds(t, err.Error())
		})
	}
	t.Run("registered at login", func(t *testing.T) {
		p := newIDP(t)
		p.registration = `{"client_id":"reg"}`
		p.tokenStatus, p.tokenBody = http.StatusUnauthorized, `{"error":"invalid_client"}`
		_, err := browserLogin(t, p.oauth(t, OAuthClient{}))
		if err == nil || !strings.HasSuffix(err.Error(), "answered invalid_client") {
			t.Fatalf("err = %v, want no advice about a client nobody configured", err)
		}
	})
}

func TestDynamicRegistration(t *testing.T) {
	cases := map[string]struct {
		methods []string
		answer  string
		method  string
		basic   bool
	}{
		"public":        {nil, `{"client_id":"reg"}`, "none", false},
		"issued secret": {[]string{"client_secret_basic"}, `{"client_id":"reg","client_secret":"SEEDED-ISSUED"}`, "client_secret_basic", true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			p := newIDP(t)
			p.authMethods, p.registration = tc.methods, tc.answer
			o := p.oauth(t, OAuthClient{})
			authorize, err := browserLogin(t, o)
			if err != nil {
				t.Fatal(err)
			}
			if authorize.Query().Get("client_id") != "reg" || p.registered["token_endpoint_auth_method"] != tc.method {
				t.Fatalf("authorize=%s registered=%v", authorize, p.registered)
			}
			if _, err := o.Renew(context.Background(), "SEEDED-ACCESS-1"); err != nil {
				t.Fatal(err)
			}
			if tc.basic && (len(p.basic) != 2 || p.basic[1] != "reg:SEEDED-ISSUED") {
				t.Fatalf("basic = %v", p.basic)
			}
			if !tc.basic && (len(p.basic) != 0 || p.tokenForms[1].Get("client_id") != "reg") {
				t.Fatalf("basic=%v form=%v", p.basic, p.tokenForms[1])
			}
			assertEncrypted(t, o.Dir, "SEEDED", "reg")
		})
	}
}

func TestRegistrationRefusedOrUnavailableNamesTheFix(t *testing.T) {
	for _, registration := range []string{"", `{"error":"SEEDED-REFUSAL"}`} {
		p := newIDP(t)
		p.registration = registration
		_, err := browserLogin(t, p.oauth(t, OAuthClient{}))
		if err == nil || !strings.Contains(err.Error(), "client_id") {
			t.Fatalf("err = %v", err)
		}
		assertNoSeeds(t, err.Error())
	}
}

func TestWrongStateIsIgnoredAndDeniedConsentFails(t *testing.T) {
	p := newIDP(t)
	o := p.oauth(t, OAuthClient{ID: "cid"})
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	err := o.Login(ctx, func(address string) {
		q, _ := url.Parse(address)
		redirect, state := q.Query().Get("redirect_uri"), q.Query().Get("state")
		if got := visit(t, redirect, url.Values{"state": {"forged"}, "code": {"SEEDED-FORGED"}}); got != http.StatusBadRequest {
			t.Errorf("forged state: HTTP %d", got)
		}
		if got := visit(t, redirect+"/other", url.Values{"state": {state}, "code": {"SEEDED-FORGED"}}); got != http.StatusNotFound {
			t.Errorf("other path: HTTP %d", got)
		}
		go visit(t, redirect, url.Values{"state": {state}, "code": {"real"}})
	})
	if err != nil || len(p.tokenForms) != 1 || p.tokenForms[0].Get("code") != "real" {
		t.Fatalf("err=%v forms=%v", err, p.tokenForms)
	}

	for reason, want := range map[string]string{"access_denied": "access_denied", "SEEDED Denied <b>": "no authorization code"} {
		o := p.oauth(t, OAuthClient{ID: "cid"})
		err := o.Login(ctx, func(address string) {
			q, _ := url.Parse(address)
			go visit(t, q.Query().Get("redirect_uri"), url.Values{"state": {q.Query().Get("state")}, "error": {reason}})
		})
		if err == nil || !strings.Contains(err.Error(), "not granted: "+want) || o.LoggedIn() {
			t.Fatalf("err = %v", err)
		}
		assertNoSeeds(t, err.Error())
	}
}

func TestLoginWaitIsBoundedAndCancellable(t *testing.T) {
	p := newIDP(t)
	old := loginWait
	loginWait = 20 * time.Millisecond
	t.Cleanup(func() { loginWait = old })
	err := p.oauth(t, OAuthClient{ID: "cid"}).Login(context.Background(), func(string) {})
	if err == nil || !strings.Contains(err.Error(), "no answer from the browser") {
		t.Fatalf("err = %v", err)
	}
	loginWait = waitFor
	ctx, cancel := context.WithCancel(context.Background())
	err = p.oauth(t, OAuthClient{ID: "cid"}).Login(ctx, func(string) { cancel() })
	if err == nil || !strings.Contains(err.Error(), "login cancelled") {
		t.Fatalf("err = %v", err)
	}
}

func TestBusyPortAndBadRedirectURI(t *testing.T) {
	p := newIDP(t)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	o := p.oauth(t, OAuthClient{ID: "cid", RedirectURI: "http://localhost:" + port + "/callback"})
	err = o.Login(context.Background(), func(string) { t.Fatal("browser opened") })
	if err == nil || !strings.Contains(err.Error(), "port "+port) || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("err = %v", err)
	}
	for _, uri := range []string{"https://localhost:1/cb", "http://example.com:1/cb", "http://localhost/cb"} {
		o := p.oauth(t, OAuthClient{ID: "cid", RedirectURI: uri})
		if err := o.Login(context.Background(), func(string) { t.Fatal("browser opened") }); err == nil || !strings.Contains(err.Error(), "must be http on localhost") {
			t.Fatalf("%s: err = %v", uri, err)
		}
	}
}

// The browser may resolve localhost to ::1. If another process holds the port
// there, the code goes to it, so login must report the port as busy.
func TestPortBusyOnIPv6LoopbackIsReported(t *testing.T) {
	l, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("no IPv6 loopback here: %v", err)
	}
	defer l.Close()
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	p := newIDP(t)
	o := p.oauth(t, OAuthClient{ID: "cid", RedirectURI: "http://localhost:" + port + "/callback"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opened := false
	err = o.Login(ctx, func(string) { opened = true; cancel() })
	if opened {
		t.Fatalf("browser opened although [::1]:%s belongs to someone else (err %v)", port, err)
	}
}

// A secret resolved into the server URL must not reach the authorize address,
// which `mcp login` prints and hands to the browser.
func TestAuthorizeAddressOmitsTheServerURLQuery(t *testing.T) {
	p := newIDP(t)
	o := p.oauth(t, OAuthClient{ID: "cid"})
	o.ServerURL += "?api_key=SEEDED-URL-KEY"
	authorize, err := browserLogin(t, o)
	if err != nil {
		t.Fatal(err)
	}
	assertNoSeeds(t, authorize.String())
}

func assertEncrypted(t *testing.T, dir string, secrets ...string) {
	t.Helper()
	info, err := os.Stat(filepath.Join(dir, "store.enc"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("store mode = %v", info.Mode().Perm())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range append(secrets, "access_token", "token_url", "/token") {
			if len(secret) > 3 && strings.Contains(string(raw), secret) {
				t.Fatalf("%s holds %q in clear", e.Name(), secret)
			}
		}
	}
}

// loggedIn stores a login as a successful `mcp login` would.
func (p *idp) loggedIn(t *testing.T, expiry time.Duration, refresh string) *OAuth {
	t.Helper()
	o := p.oauth(t, OAuthClient{ID: "cid"})
	saved := login{Access: "SEEDED-ACCESS-0", Refresh: refresh, TokenURL: p.srv.URL + "/token", Resource: o.ServerURL, ClientID: "cid"}
	if expiry != 0 {
		saved.Expiry = time.Now().Add(expiry)
	}
	if err := o.save(saved); err != nil {
		t.Fatal(err)
	}
	return o
}

func TestTokenRenewsByExpiry(t *testing.T) {
	cases := []struct {
		name    string
		expiry  time.Duration
		refresh string
		want    string
		login   bool
	}{
		{"no expiry", 0, "SEEDED-REFRESH-0", "SEEDED-ACCESS-0", false},
		{"still valid", time.Hour, "SEEDED-REFRESH-0", "SEEDED-ACCESS-0", false},
		{"about to expire", 30 * time.Second, "SEEDED-REFRESH-0", "SEEDED-ACCESS-1", false},
		{"expired", -time.Hour, "SEEDED-REFRESH-0", "SEEDED-ACCESS-1", false},
		{"about to expire without refresh", 30 * time.Second, "", "SEEDED-ACCESS-0", false},
		{"expired without refresh", -time.Hour, "", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := newIDP(t).loggedIn(t, tc.expiry, tc.refresh)
			token, err := o.Token(context.Background())
			if token != tc.want || (err != nil) != tc.login {
				t.Fatalf("token=%q err=%v", token, err)
			}
			if tc.login && !strings.Contains(err.Error(), "ai-specs mcp login srv") {
				t.Fatalf("err = %v", err)
			}
			assertEncrypted(t, o.Dir, "SEEDED")
		})
	}
}

func TestConcurrentRenewalsOfARotatingTokenRefreshOnce(t *testing.T) {
	p := newIDP(t)
	first := p.loggedIn(t, -time.Hour, "SEEDED-REFRESH-0")
	const n = 25
	got := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			o := *first // one value per agent process, one shared directory
			if i%2 == 0 {
				got[i], errs[i] = o.Token(context.Background())
			} else {
				got[i], errs[i] = o.Renew(context.Background(), "SEEDED-ACCESS-0")
			}
		}()
	}
	wg.Wait()
	for i := range got {
		if errs[i] != nil || got[i] != "SEEDED-ACCESS-1" {
			t.Fatalf("#%d: %q %v", i, got[i], errs[i])
		}
	}
	if len(p.tokenForms) != 1 {
		t.Fatalf("refreshed %d times, want 1", len(p.tokenForms))
	}
}

func TestRenewKeepsTheRefreshTokenWhenNoneIsReturned(t *testing.T) {
	p := newIDP(t)
	p.omitRefresh = true
	o := p.loggedIn(t, -time.Hour, "SEEDED-REFRESH-0")
	for _, stale := range []string{"SEEDED-ACCESS-0", "SEEDED-ACCESS-1"} {
		if _, err := o.Renew(context.Background(), stale); err != nil {
			t.Fatal(err)
		}
	}
	if got := p.tokenForms[1].Get("refresh_token"); got != "SEEDED-REFRESH-0" {
		t.Fatalf("second renewal used %q", got)
	}
}

func TestRenewalFailuresSayWhatToDoWithoutSecrets(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
		want   []string
		login  bool
	}{
		"invalid_grant": {400, `{"error":"invalid_grant","error_description":"SEEDED-REFRESH-0"}`, []string{"invalid_grant", "ai-specs mcp login srv"}, true},
		"server error":  {503, "SEEDED-BODY", []string{"cannot renew the login", "503"}, false},
		"hostile error": {400, `{"error":"SEEDED-Error value"}`, []string{"HTTP 400"}, false},
		"not json":      {200, "SEEDED-BODY", []string{"did not return a token"}, false},
		"redirect":      {307, "", []string{"HTTP 307"}, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			p := newIDP(t)
			p.tokenStatus, p.tokenBody = tc.status, tc.body
			o := p.loggedIn(t, -time.Hour, "SEEDED-REFRESH-0")
			o.Client.Secret = "SEEDED-CLIENT-SECRET"
			_, err := o.Token(context.Background())
			if err == nil {
				t.Fatal("no error")
			}
			for _, part := range tc.want {
				if !strings.Contains(err.Error(), part) {
					t.Fatalf("err = %v, want %q", err, part)
				}
			}
			var required *loginRequired
			if errors.As(err, &required) != tc.login {
				t.Fatalf("login required = %v for %v", !tc.login, err)
			}
			assertNoSeeds(t, err.Error())
		})
	}
}

func TestUnreachableTokenEndpointDoesNotPrintIt(t *testing.T) {
	p := newIDP(t)
	o := p.loggedIn(t, -time.Hour, "SEEDED-REFRESH-0")
	saved, err := o.load()
	if err != nil {
		t.Fatal(err)
	}
	saved.TokenURL = "http://127.0.0.1:1/token?k=SEEDED-QUERY"
	if err := o.save(saved); err != nil {
		t.Fatal(err)
	}
	_, err = o.Token(context.Background())
	if err == nil {
		t.Fatal("no error")
	}
	assertNoSeeds(t, err.Error())
}

func TestBridgeWithoutALoginAsksToLogInAndLogoutForgets(t *testing.T) {
	p := newIDP(t)
	o := p.oauth(t, OAuthClient{ID: "cid"})
	c := start(t, &Bridge{URL: o.ServerURL, Auth: o})
	c.send(initLine)
	c.failure("0", "not logged in", "ai-specs mcp login srv")
	c.close()
	if _, err := browserLogin(t, o); err != nil {
		t.Fatal(err)
	}
	if removed, err := o.Logout(); !removed || err != nil || o.LoggedIn() {
		t.Fatalf("logout: %v %v", removed, err)
	}
}
