package gateway

// Guided install (odd/tasks/metamcp-guided-install.md S1-S4): the reachability
// answer, the pinned compose file, the first boot and the env write.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	gosync "sync"
	"testing"

	"ai-specs.dev/ai-specs/internal/credentials"
	"ai-specs.dev/ai-specs/internal/provider"
	"ai-specs.dev/ai-specs/internal/sync"
)

// fakeGateway is the slice of MetaMCP the bootstrap talks to.
type fakeGateway struct {
	srv       *httptest.Server
	mu        gosync.Mutex // requests run concurrently when several boots share the fake
	signIns   int
	signUps   int
	logins    []adminLogin
	keys      []string
	keysMade  []string
	rejectNew bool
	closed    []string // sign-up settings disabled, in arrival order
	failClose bool
	noAdmin   bool // sign-in is refused until someone signs up
}

// adminLogin is one administrator sign-in or sign-up the fake received.
type adminLogin struct{ email, password string }

// recordLogin keeps the credentials a request signed in or up with.
func (f *fakeGateway) recordLogin(r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.logins = append(f.logins, adminLogin{email: body.Email, password: body.Password})
}

// loginsSeen returns every administrator sign-in and sign-up, in arrival order.
func (f *fakeGateway) loginsSeen() []adminLogin {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]adminLogin(nil), f.logins...)
}

func newFakeGateway(t *testing.T) *fakeGateway {
	t.Helper()
	f := &fakeGateway{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/api/auth/sign-in/email":
			f.signIns++
			f.recordLogin(r)
			if f.noAdmin && f.signUps == 0 {
				http.Error(w, `{"message":"invalid"}`, http.StatusUnauthorized)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "ok", Path: "/"})
			_, _ = w.Write([]byte(`{"user":{"email":"admin@ai-specs.local"}}`))
		case "/api/auth/sign-up/email":
			f.signUps++
			f.recordLogin(r)
			if f.rejectNew {
				http.Error(w, `{"message":"disabled"}`, http.StatusForbidden)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "ok", Path: "/"})
			_, _ = w.Write([]byte(`{"user":{"email":"admin@ai-specs.local"}}`))
		default:
			reply := func(data any) {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"result": map[string]any{"data": map[string]any{"success": true, "data": data}}})
			}
			switch {
			case strings.HasSuffix(r.URL.Path, "frontend.config.setSignupDisabled"), strings.HasSuffix(r.URL.Path, "frontend.config.setSsoSignupDisabled"):
				var body struct {
					Disabled bool `json:"disabled"`
				}
				_ = json.NewDecoder(r.Body).Decode(&body)
				if f.failClose || r.Method != http.MethodPost || !body.Disabled {
					http.Error(w, `{"error":{"message":"refused"}}`, http.StatusInternalServerError)
					return
				}
				f.closed = append(f.closed, r.URL.Path[strings.LastIndex(r.URL.Path, ".")+1:])
				_, _ = w.Write([]byte(`{"result":{"data":{"success":true}}}`)) // no data, as MetaMCP answers
			case strings.HasSuffix(r.URL.Path, "apiKeys.list"):
				rows := []map[string]any{}
				for i, name := range f.keys {
					rows = append(rows, map[string]any{"uuid": "k" + string(rune('a'+i)), "name": name, "key": "sk_mt_seeded"})
				}
				reply(map[string]any{"apiKeys": rows})
			case strings.HasSuffix(r.URL.Path, "apiKeys.create"):
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				name, _ := body["name"].(string)
				f.keysMade = append(f.keysMade, name)
				reply(map[string]any{"uuid": "knew", "name": name, "key": "sk_mt_fresh"})
			default:
				http.NotFound(w, r)
			}
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// Item 5 end to end: a password with significant spaces, stored in ai-specs
// credentials, reaches the administrator sign-in unchanged.
func TestGatewayUpSignsInWithStoredSpacedPasswordIntact(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	store := isolatedCredentials(t)
	t.Setenv("METAMCP_ADMIN_EMAIL", "")
	t.Setenv("METAMCP_ADMIN_PASSWORD", "")
	const password = "  test-placeholder-spaced-value  "
	if err := store.Set("METAMCP_ADMIN_EMAIL", "admin@example.test"); err != nil {
		t.Fatal(err)
	}
	if err := store.Set("METAMCP_ADMIN_PASSWORD", password); err != nil {
		t.Fatal(err)
	}
	if _, err := Up(context.Background(), root, adminInfo(fake.srv.URL), Options{
		Home: t.TempDir(), Runner: noopRunner,
	}); err != nil {
		t.Fatalf("Up: %v", err)
	}
	logins := fake.loginsSeen()
	if len(logins) == 0 {
		t.Fatal("the bootstrap never signed in")
	}
	for _, login := range logins {
		if login.email != "admin@example.test" || login.password != password {
			t.Fatal("the bootstrap altered the stored administrator values")
		}
	}
}

// managedProject writes a project that enables managed mode against url.
func managedProject(t *testing.T, url string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "ai-specs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "[project]\nname = 'My App'\n\n[recipes.mcp-gateway]\nenabled = true\n\n" +
		"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = '" + url + "'\nauth_env = 'GW_KEY'\n"
	if err := os.WriteFile(filepath.Join(dir, "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The default flow: no auth_env declared, gateway up writes the endpoint key and
// the rendered entry references it.
func TestGatewayUpWithDefaultAuthEnv(t *testing.T) {
	fake := newFakeGateway(t)
	isolatedCredentials(t)
	t.Setenv("METAMCP_ENDPOINT_KEY", "")
	root := managedProject(t, fake.srv.URL)
	manifest := filepath.Join(root, "ai-specs", "ai-specs.toml")
	declared := readEnv(t, manifest)
	if err := os.WriteFile(manifest, []byte(strings.ReplaceAll(declared, "auth_env = 'GW_KEY'\n", "")), 0o644); err != nil {
		t.Fatal(err)
	}
	info := Inspect(root)
	info.Reachable = false // a first boot
	var out bytes.Buffer
	result, err := Up(context.Background(), root, info, Options{Home: t.TempDir(), Out: &out, Runner: noopRunner})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	if env := readEnv(t, sync.HarnessEnvPath(root)); !strings.Contains(env, "METAMCP_ENDPOINT_KEY=sk_mt_fresh") {
		t.Fatalf("ai-specs.env has no endpoint key (wrote=%t), output:\n%s", result.EnvWrote, out.String())
	}
	rendered, err := sync.MaterializeRecipes(sync.MaterializeRequest{
		ProjectRoot: root, AISpecsHome: "../..", BootstrapOnly: true, Stdout: io.Discard, Stderr: &out,
	})
	if err != nil {
		t.Fatalf("render: %v\n%s", err, out.String())
	}
	if !strings.Contains(rendered.RecipeMCPDocument, `"x-api-key": "${METAMCP_ENDPOINT_KEY}"`) {
		t.Fatalf("rendered = %s", rendered.RecipeMCPDocument)
	}
	if strings.Contains(out.String()+rendered.RecipeMCPDocument, "sk_mt_fresh") {
		t.Fatal("the key was printed or rendered")
	}
}

// TestGatewayUpIsIdempotent: a gateway that answers is left alone.
func TestGatewayUpIsIdempotent(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	info := Inspect(root)
	if !info.Active || !info.Reachable || !info.Local {
		t.Fatalf("Inspect = %+v, want an active, reachable, local gateway", info)
	}
	calls := 0
	var out bytes.Buffer
	result, err := Up(context.Background(), root, info, Options{
		Home: t.TempDir(), Out: &out,
		Runner: func(context.Context, string, []string, io.Writer, io.Writer) error {
			calls++
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	if !result.AlreadyRunning || result.Installed || calls != 0 {
		t.Fatalf("result = %+v calls=%d, want a no-op", result, calls)
	}
	if fake.signIns != 0 || fake.signUps != 0 {
		t.Fatalf("a running gateway was probed for a session")
	}
}

// TestGatewayUpRefusesARemoteURL: nothing is installed for a host that is not
// this machine.
func TestGatewayUpRefusesARemoteURL(t *testing.T) {
	root := managedProject(t, "https://mcp.example.com")
	info := Info{Active: true, Base: "https://mcp.example.com", Local: false, Slug: "my-app"}
	calls := 0
	_, err := Up(context.Background(), root, info, Options{
		Home: t.TempDir(),
		Runner: func(context.Context, string, []string, io.Writer, io.Writer) error {
			calls++
			return nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "not a local URL") {
		t.Fatalf("error = %v, want the remote refusal", err)
	}
	if calls != 0 {
		t.Fatalf("the runner was called for a remote gateway")
	}
}

// TestGatewayUpInstallsALocalGateway: a local URL that does not answer gets a
// CLI-managed compose file with a pinned image.
func TestGatewayUpInstallsALocalGateway(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	isolatedCredentials(t)
	home := t.TempDir()
	var calls []string
	var out bytes.Buffer
	result, err := Up(context.Background(), root, Info{
		Active: true, Base: fake.srv.URL, Local: true, Slug: "my-app",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY",
	}, Options{
		Home: home, Out: &out,
		Runner: func(_ context.Context, name string, args []string, _, _ io.Writer) error {
			calls = append(calls, name+" "+strings.Join(args, " "))
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	if !result.Installed || !result.Bootstrapped || !result.EnvWrote {
		t.Fatalf("result = %+v, want installed, bootstrapped and env written", result)
	}
	if len(calls) != 2 || calls[0] != calls[1] || !strings.HasPrefix(calls[0], "docker compose ") || !strings.HasSuffix(calls[0], " up -d") {
		t.Fatalf("docker calls = %v", calls)
	}
	compose, err := os.ReadFile(result.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(compose), sync.GatewayMetaMCPImage) || strings.Contains(string(compose), ":latest") {
		t.Fatalf("compose file does not pin the image:\n%s", compose)
	}
	info, err := os.Stat(result.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("compose mode = %v, want 0600", info.Mode().Perm())
	}
	if len(fake.keysMade) != 1 || fake.keysMade[0] != apiKeyName {
		t.Fatalf("keys created = %v, want one %q", fake.keysMade, apiKeyName)
	}
	if !strings.Contains(out.String(), "installing") {
		t.Fatalf("output = %q, want the install notice", out.String())
	}
}

// isolatedCredentials gives one test its own global credentials store, so the
// administrator values Up stores never reach another test or the operator's store.
func isolatedCredentials(t *testing.T) credentials.Store {
	t.Helper()
	t.Setenv("AI_SPECS_HOME", t.TempDir())
	return credentials.Store{Dir: credentials.DefaultDir()}
}

func storedValues(t *testing.T, store credentials.Store) map[string]string {
	t.Helper()
	values, err := store.Values()
	if err != nil {
		t.Fatal(err)
	}
	return values
}

func readEnv(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// adminInfo is the managed gateway the admin tests install against base.
func adminInfo(base string) Info {
	return Info{
		Active: true, Base: base, Local: true, Slug: "my-app",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY",
	}
}

// noopRunner stands in for docker in the admin tests.
func noopRunner(context.Context, string, []string, io.Writer, io.Writer) error { return nil }

// S4: the administrator values go to the global credentials store, only the
// endpoint API key reaches ai-specs.env, and no secret is printed.
func TestGatewayUpWritesOnlyTheAPIKeyToEnv(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	store := isolatedCredentials(t)
	var out bytes.Buffer
	result, err := Up(context.Background(), root, adminInfo(fake.srv.URL), Options{
		Home: t.TempDir(), Out: &out, Email: "admin@example.test", Password: "test-placeholder-admin-value", Runner: noopRunner,
	})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	env := readEnv(t, result.EnvPath)
	if !strings.Contains(env, "GW_KEY=sk_mt_fresh") {
		t.Fatalf("ai-specs.env lacks the endpoint API key:\n%s", env)
	}
	for _, name := range []string{"METAMCP_ADMIN_EMAIL", "METAMCP_ADMIN_PASSWORD"} {
		if strings.Contains(env, name) {
			t.Fatalf("ai-specs.env holds %s, want only the API key:\n%s", name, env)
		}
	}
	values := storedValues(t, store)
	if values["METAMCP_ADMIN_EMAIL"] != "admin@example.test" || values["METAMCP_ADMIN_PASSWORD"] != "test-placeholder-admin-value" {
		t.Fatalf("credentials store = %v, want the administrator email and password", values)
	}
	for _, secret := range []string{"test-placeholder-admin-value", "sk_mt_fresh"} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("output leaked %q: %s", secret, out.String())
		}
	}
}

// S2/S4: an operator value already in ai-specs.env is kept and never copied into
// the store; a name that is not set anywhere is stored.
func TestGatewayUpKeepsOperatorValueAndStoresTheRest(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	store := isolatedCredentials(t)
	envPath := filepath.Join(root, "ai-specs.env")
	if err := os.WriteFile(envPath, []byte("METAMCP_ADMIN_PASSWORD=operator-choice\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := Up(context.Background(), root, adminInfo(fake.srv.URL), Options{
		Home: t.TempDir(), Email: "admin@example.test", Password: "generated", Runner: noopRunner,
	})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	env := readEnv(t, result.EnvPath)
	if !strings.Contains(env, "METAMCP_ADMIN_PASSWORD=operator-choice") {
		t.Fatalf("existing value overwritten:\n%s", env)
	}
	if !strings.Contains(env, "GW_KEY=sk_mt_fresh") {
		t.Fatalf("the missing key was not added:\n%s", env)
	}
	values := storedValues(t, store)
	if _, copied := values["METAMCP_ADMIN_PASSWORD"]; copied {
		t.Fatalf("an ai-specs.env value was copied into the credentials store: %v", values)
	}
	if values["METAMCP_ADMIN_EMAIL"] != "admin@example.test" {
		t.Fatalf("credentials store = %v, want the unresolved email stored", values)
	}
}

// S4: a value already resolvable in the store is never overwritten; the other
// unresolved name is still stored.
func TestGatewayUpNeverOverwritesAStoredAdmin(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	store := isolatedCredentials(t)
	if err := store.Set("METAMCP_ADMIN_EMAIL", "kept@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := Up(context.Background(), root, adminInfo(fake.srv.URL), Options{
		Home: t.TempDir(), Email: "admin@example.test", Password: "test-placeholder-admin-value", Runner: noopRunner,
	}); err != nil {
		t.Fatalf("Up: %v", err)
	}
	values := storedValues(t, store)
	if values["METAMCP_ADMIN_EMAIL"] != "kept@example.test" {
		t.Fatalf("stored email overwritten: %v", values)
	}
	if values["METAMCP_ADMIN_PASSWORD"] != "test-placeholder-admin-value" {
		t.Fatalf("unresolved password not stored: %v", values)
	}
}

// S4: with nothing set, the default administrator and a generated password are
// stored, and the password reaches neither ai-specs.env nor the output.
func TestGatewayUpStoresDefaultsWhenNothingIsSet(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	store := isolatedCredentials(t)
	var out bytes.Buffer
	result, err := Up(context.Background(), root, adminInfo(fake.srv.URL), Options{
		Home: t.TempDir(), Out: &out, Runner: noopRunner,
	})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	values := storedValues(t, store)
	password := values["METAMCP_ADMIN_PASSWORD"]
	if values["METAMCP_ADMIN_EMAIL"] != defaultAdmin || password == "" {
		t.Fatalf("credentials store = %v, want the default email and a generated password", values)
	}
	env := readEnv(t, result.EnvPath)
	if strings.Contains(env, "METAMCP_ADMIN_") || strings.Contains(env, password) {
		t.Fatalf("ai-specs.env holds an administrator value:\n%s", env)
	}
	if strings.Contains(out.String(), password) {
		t.Fatalf("output leaked the generated password")
	}
}

// TestIsLocalURL pins what counts as local. S3: the *.localhost fix was
// dropped, so IsLocalURL stays exactly as before (only the exact hosts).
func TestIsLocalURL(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want bool
	}{
		{"http://127.0.0.1:12010", true},
		{"http://localhost:12010", true},
		{"http://localhost:80", true},
		{"http://localhost", true},
		{"http://LOCALHOST:12010", true},
		{"http://[::1]:12010", true},
		{"http://host.docker.internal:12010", true},
		{"http://metamcp.localhost", false},
		{"http://METAMCP.LOCALHOST:8080", false},
		{"http://localhost.example.com", false},
		{"https://mcp.example.com", false},
		{"http://example.com", false},
		{"not a url", false},
	} {
		if got := IsLocalURL(tc.url); got != tc.want {
			t.Errorf("IsLocalURL(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

// S1/S3: a URL without a port uses the scheme's default port; an explicit
// port wins; unparseable and non-http(s) URLs keep the 12010 fallback.
func TestPortSchemeDefaults(t *testing.T) {
	for _, tc := range []struct{ url, want string }{
		{"http://localhost", "80"},
		{"http://localhost:80", "80"},
		{"http://127.0.0.1", "80"},
		{"https://x.localhost", "443"},
		{"https://example.com", "443"},
		{"http://127.0.0.1:12010", "12010"},
		{"https://example.com:8443", "8443"},
		{"ftp://127.0.0.1", "12010"},
		{"", "12010"},
		{"://missing-scheme", "12010"},
	} {
		if got := Port(tc.url); got != tc.want {
			t.Errorf("Port(%q) = %q, want %q", tc.url, got, tc.want)
		}
	}
}

// S1/S3: the compose publishes Port(Base); APP_URL/NEXT_PUBLIC_APP_URL omit
// port 80 only, so the default (:12010) rendering stays byte-identical.
func TestGatewayComposePortAndAppURLRendering(t *testing.T) {
	for _, tc := range []struct{ base, portLine, appURL string }{
		{"http://localhost", `"127.0.0.1:80:12008"`, "http://localhost"},
		{"http://localhost:80", `"127.0.0.1:80:12008"`, "http://localhost"},
		{"https://localhost", `"127.0.0.1:443:12008"`, "http://localhost:443"},
		{"http://127.0.0.1:12010", `"127.0.0.1:12010:12008"`, "http://localhost:12010"},
	} {
		home := t.TempDir()
		path, err := writeCompose(home, Info{Active: true, Base: tc.base, Slug: "my-app"}, nil)
		if err != nil {
			t.Fatalf("writeCompose(%q): %v", tc.base, err)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"- " + tc.portLine + "\n",
			"APP_URL: " + tc.appURL + "\n",
			"NEXT_PUBLIC_APP_URL: " + tc.appURL + "\n",
		} {
			if !strings.Contains(string(body), want) {
				t.Errorf("base %q compose lacks %q:\n%s", tc.base, want, body)
			}
		}
	}
	// The explicit :80 URL must not render the port into APP_URL.
	home := t.TempDir()
	path, err := writeCompose(home, Info{Active: true, Base: "http://localhost", Slug: "my-app"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "APP_URL: http://localhost:80") || strings.Contains(string(body), "NEXT_PUBLIC_APP_URL: http://localhost:80") {
		t.Fatalf("portless URL rendered a :80 APP_URL:\n%s", body)
	}
}

// managedProjectImage writes a managed project declaring config image.
func managedProjectImage(t *testing.T, url, image string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "ai-specs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "[project]\nname = 'My App'\n\n[recipes.mcp-gateway]\nenabled = true\n\n" +
		"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = '" + url + "'\nauth_env = 'GW_KEY'\nimage = '" + image + "'\n"
	if err := os.WriteFile(filepath.Join(dir, "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

const customMetaMCPImage = "metamcp:ai-dev-6e8cad1"

// imageRunner records docker calls: inspect fails unless present, pull
// returns pullErr, anything else (compose up) succeeds.
func imageRunner(calls *[]string, present bool, pullErr error) func(context.Context, string, []string, io.Writer, io.Writer) error {
	return func(_ context.Context, name string, args []string, _, _ io.Writer) error {
		*calls = append(*calls, name+" "+strings.Join(args, " "))
		joined := strings.Join(args, " ")
		switch {
		case strings.HasPrefix(joined, "image inspect "):
			if present {
				return nil
			}
			return errors.New("no such image")
		case strings.HasPrefix(joined, "pull "):
			return pullErr
		default:
			return nil
		}
	}
}

func customImageInfo(fakeURL string) Info {
	return Info{Active: true, Base: fakeURL, Local: true, Runtime: "container", Image: customMetaMCPImage, Slug: "my-app",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
}

func hasComposeUp(calls []string) bool {
	for _, c := range calls {
		if strings.HasPrefix(c, "docker compose ") && strings.HasSuffix(c, " up -d") {
			return true
		}
	}
	return false
}

func hasPull(calls []string) bool {
	for _, c := range calls {
		if strings.HasPrefix(c, "docker pull ") {
			return true
		}
	}
	return false
}

// S9/(a): without config.image the compose pins GatewayMetaMCPImage exactly
// and no docker image inspect/pull runs (only the existing compose up).
func TestGatewayUpDefaultImageIsPinnedWithoutInspectOrPull(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	if cfg := sync.GatewayManagedConfigFor(root); cfg.Image != sync.GatewayMetaMCPImage {
		t.Fatalf("default GatewayManagedConfigFor Image = %q, want %q", cfg.Image, sync.GatewayMetaMCPImage)
	}
	if info := Inspect(root); info.Image != sync.GatewayMetaMCPImage {
		t.Fatalf("default Inspect Image = %q, want %q", info.Image, sync.GatewayMetaMCPImage)
	}
	var calls []string
	result, err := Up(context.Background(), root, Info{
		Active: true, Base: fake.srv.URL, Local: true, Slug: "my-app",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY",
	}, Options{Home: t.TempDir(), Out: &bytes.Buffer{}, Runner: imageRunner(&calls, false, nil)})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	body, err := os.ReadFile(result.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "    image: "+sync.GatewayMetaMCPImage+"\n") {
		t.Fatalf("compose app image is not exactly the pin:\n%s", body)
	}
	for _, c := range calls {
		if strings.Contains(c, "image inspect") || strings.Contains(c, "pull") {
			t.Fatalf("default path issued an extra docker call: %v", calls)
		}
	}
	if len(calls) != 2 || calls[0] != calls[1] || !hasComposeUp(calls) {
		t.Fatalf("docker calls = %v, want only the two compose up", calls)
	}
}

// S9/(b): a configured image appears verbatim in the compose app service and
// is exposed by GatewayManagedConfigFor / Inspect.
func TestGatewayUpCustomImageVerbatimInComposeAndExposed(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProjectImage(t, fake.srv.URL, customMetaMCPImage)
	if cfg := sync.GatewayManagedConfigFor(root); cfg.Image != customMetaMCPImage {
		t.Fatalf("GatewayManagedConfigFor Image = %q, want %q", cfg.Image, customMetaMCPImage)
	}
	if info := Inspect(root); info.Image != customMetaMCPImage {
		t.Fatalf("Inspect Image = %q, want %q", info.Image, customMetaMCPImage)
	}
	var calls []string
	result, err := Up(context.Background(), root, customImageInfo(fake.srv.URL),
		Options{Home: t.TempDir(), Out: &bytes.Buffer{}, Runner: imageRunner(&calls, true, nil)})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	body, err := os.ReadFile(result.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "    image: "+customMetaMCPImage+"\n") {
		t.Fatalf("compose app image is not the custom image verbatim:\n%s", body)
	}
	if strings.Contains(string(body), sync.GatewayMetaMCPImage) {
		t.Fatalf("compose still pins the default image:\n%s", body)
	}
}

// S9/(c): a custom image present locally is used without a pull.
func TestGatewayUpCustomImagePresentLocallyNoPull(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProjectImage(t, fake.srv.URL, customMetaMCPImage)
	var calls []string
	_, err := Up(context.Background(), root, customImageInfo(fake.srv.URL),
		Options{Home: t.TempDir(), Out: &bytes.Buffer{}, Runner: imageRunner(&calls, true, nil)})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	if hasPull(calls) {
		t.Fatalf("present custom image was pulled: %v", calls)
	}
	if !hasComposeUp(calls) {
		t.Fatalf("compose up did not run: %v", calls)
	}
	wantInspect := "docker image inspect " + customMetaMCPImage
	found := false
	for _, c := range calls {
		if c == wantInspect {
			found = true
		}
	}
	if !found {
		t.Fatalf("docker calls = %v, want %q", calls, wantInspect)
	}
}

// S9/(d) pull succeeds: an absent custom image is pulled, then Up continues.
func TestGatewayUpCustomImageAbsentPullSucceedsContinues(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProjectImage(t, fake.srv.URL, customMetaMCPImage)
	var calls []string
	result, err := Up(context.Background(), root, customImageInfo(fake.srv.URL),
		Options{Home: t.TempDir(), Out: &bytes.Buffer{}, Runner: imageRunner(&calls, false, nil)})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	if !result.Installed {
		t.Fatalf("result = %+v, want installed after a successful pull", result)
	}
	wantPull := "docker pull " + customMetaMCPImage
	found := false
	for _, c := range calls {
		if c == wantPull {
			found = true
		}
	}
	if !found || !hasComposeUp(calls) {
		t.Fatalf("docker calls = %v, want %q then compose up", calls, wantPull)
	}
}

// S9/(d) pull fails: Up returns the exact L10 error naming the image and
// never runs compose up.
func TestGatewayUpCustomImagePullFailureExactErrorNoComposeUp(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProjectImage(t, fake.srv.URL, customMetaMCPImage)
	var calls []string
	_, err := Up(context.Background(), root, customImageInfo(fake.srv.URL),
		Options{Home: t.TempDir(), Out: &bytes.Buffer{}, Runner: imageRunner(&calls, false, errors.New("pull boom"))})
	want := `mcp-gateway: image "metamcp:ai-dev-6e8cad1" is not available locally and docker pull failed (pull boom); build it (see the mcp-gateway recipe docs) or clear [recipes.mcp-gateway.config] image`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
	if hasComposeUp(calls) {
		t.Fatalf("compose up ran after a failed pull: %v", calls)
	}
}

// ctrHomeArtifact lays down a managed jinna host artifact for home and, when
// verified, its linux sibling with a verified receipt. Returns host, linux,
// arch and whether the host platform differs from linux/<arch>.
func ctrHomeArtifact(t *testing.T, home string, verified bool) (host, linux, arch string, cross bool) {
	t.Helper()
	goos, goarch := provider.DetectPlatform(nil, nil)
	if goos == "" || goarch == "" {
		t.Skipf("unsupported host platform %q/%q", goos, goarch)
	}
	root := provider.CacheRoot(&home)
	host = provider.ManagedBinaryPath(root, "v0.1.0", goos, goarch)
	linux = provider.ManagedBinaryPath(root, "v0.1.0", "linux", goarch)
	write := func(path, content string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(host, "host-binary\n")
	if verified {
		content := "linux-binary\n"
		write(linux, content)
		sum := sha256.Sum256([]byte(content))
		receipt := map[string]any{
			"status": "verified", "repository": provider.Repository, "release_tag": "v0.1.0",
			"target": "linux-" + goarch, "binary_sha256": hex.EncodeToString(sum[:]),
			"archive": "jinna_v0.1.0_linux_" + goarch + ".tar.gz", "archive_sha256": strings.Repeat("0", 64),
		}
		raw, err := json.Marshal(receipt)
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(filepath.Dir(linux), "install.json"), string(raw))
	}
	return host, linux, goarch, host != linux
}

// S1/S5: the compose pins the container platform and mounts the verified
// linux artifact read-only over the host path; regenerating keeps the mount.
func TestGatewayComposePlatformMountAndRegeneration(t *testing.T) {
	home := t.TempDir()
	host, linux, arch, _ := ctrHomeArtifact(t, home, true)
	info := Info{Active: true, Base: "http://127.0.0.1:12010", Runtime: "container", Slug: "my-app"}
	mount := "- " + linux + ":" + host + ":ro"
	for i := 0; i < 2; i++ {
		path, err := writeCompose(home, info, nil)
		if err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"platform: linux/" + arch, mount, "# " + linux} {
			if !strings.Contains(string(body), want) {
				t.Fatalf("run %d compose lacks %q:\n%s", i, want, body)
			}
		}
	}
}

// container: a missing linux sibling is installed through the seam before the
// compose is written; an existing verified sibling is left alone.
func TestGatewayUpContainerInstallsMissingLinuxThroughSeam(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	info := Info{Active: true, Base: fake.srv.URL, Local: true, Runtime: "container", Slug: "my-app",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
	noop := func(context.Context, string, []string, io.Writer, io.Writer) error { return nil }

	home := t.TempDir()
	_, _, _, cross := ctrHomeArtifact(t, home, false)
	calls := 0
	gotHome := ""
	if cross {
		result, err := Up(context.Background(), root, info, Options{Home: home, Out: &bytes.Buffer{}, Runner: noop,
			InstallContainerArtifact: func(h, _ string) error { calls++; gotHome = h; return nil }})
		if err != nil {
			t.Fatalf("Up: %v", err)
		}
		if calls != 1 || gotHome != home {
			t.Fatalf("seam calls=%d home=%q, want 1 call with %q", calls, gotHome, home)
		}
		body, err := os.ReadFile(result.ComposePath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), "platform: linux/") {
			t.Fatalf("compose lacks platform:\n%s", body)
		}
	}

	home2 := t.TempDir()
	ctrHomeArtifact(t, home2, true)
	calls = 0
	if _, err := Up(context.Background(), root, info, Options{Home: home2, Out: &bytes.Buffer{}, Runner: noop,
		InstallContainerArtifact: func(string, string) error { calls++; return nil }}); err != nil {
		t.Fatalf("Up with verified sibling: %v", err)
	}
	if calls != 0 {
		t.Fatalf("seam called %d times with a present linux sibling, want 0", calls)
	}
}

// runtime remote: even a local URL that does not answer installs nothing and
// writes no compose.
func TestGatewayUpRuntimeRemoteRefusesLocalURL(t *testing.T) {
	root := managedProject(t, "http://127.0.0.1:12010")
	home := t.TempDir()
	calls := 0
	_, err := Up(context.Background(), root, Info{Active: true, Base: "http://127.0.0.1:12010", Local: true, Runtime: "remote", Slug: "my-app"}, Options{
		Home: home, Out: &bytes.Buffer{},
		Runner: func(context.Context, string, []string, io.Writer, io.Writer) error { calls++; return nil },
	})
	if err == nil || !strings.Contains(err.Error(), `runtime "remote"`) {
		t.Fatalf("error = %v, want a runtime remote refusal", err)
	}
	if calls != 0 {
		t.Fatalf("runner called %d times", calls)
	}
	if _, statErr := os.Stat(filepath.Join(home, "metamcp", "docker-compose.yml")); !os.IsNotExist(statErr) {
		t.Fatalf("compose written for runtime remote (stat err = %v)", statErr)
	}
}

// The linux artifact installed for the container is the host's own release
// tag, never "latest": a host older than the newest release must not end up
// with a mismatched linux sibling that blocks every later gateway up.
func TestGatewayUpContainerInstallTagMatchesHost(t *testing.T) {
	goos, goarch := provider.DetectPlatform(nil, nil)
	if goos == "" || goos == "linux" {
		t.Skipf("needs a non-linux supported host, got %q/%q", goos, goarch)
	}
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	info := Info{Active: true, Base: fake.srv.URL, Local: true, Runtime: "container", Slug: "my-app",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
	noop := func(context.Context, string, []string, io.Writer, io.Writer) error { return nil }
	home := t.TempDir()
	host := provider.ManagedBinaryPath(provider.CacheRoot(&home), "v0.0.9", goos, goarch)
	if err := os.MkdirAll(filepath.Dir(host), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(host, []byte("host-binary\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gotTag := ""
	if _, err := Up(context.Background(), root, info, Options{Home: home, Out: &bytes.Buffer{}, Runner: noop,
		InstallContainerArtifact: func(_, tag string) error { gotTag = tag; return nil }}); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if gotTag != "v0.0.9" {
		t.Fatalf("installed tag = %q, want the host tag v0.0.9", gotTag)
	}
}

// A linux sibling that exists but is not verified (Robert's hand-placed
// artifact without install.json) makes gateway up refuse before it rewrites the
// compose: the live mount line is never dropped in silence.
func TestGatewayUpRefusesUnverifiedLinuxSibling(t *testing.T) {
	home := t.TempDir()
	host, linux, _, cross := ctrHomeArtifact(t, home, true)
	if !cross {
		t.Skip("host is linux: no separate container artifact")
	}
	if err := os.Remove(filepath.Join(filepath.Dir(linux), "install.json")); err != nil {
		t.Fatal(err)
	}
	composePath := filepath.Join(home, "metamcp", "docker-compose.yml")
	before := "services:\n  app:\n    volumes:\n      - " + linux + ":" + host + ":ro\n"
	if err := os.MkdirAll(filepath.Dir(composePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(composePath, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	root := managedProject(t, "http://127.0.0.1:12999")
	ran := false
	_, err := Up(context.Background(), root, Info{Active: true, Base: "http://127.0.0.1:12999", Local: true, Runtime: "container", Slug: "my-app"}, Options{
		Home: home, Out: &bytes.Buffer{},
		Runner:                   func(context.Context, string, []string, io.Writer, io.Writer) error { ran = true; return nil },
		InstallContainerArtifact: func(string, string) error { t.Fatal("install called over an existing sibling"); return nil },
	})
	if err == nil || !strings.Contains(err.Error(), "no install.json receipt") {
		t.Fatalf("err = %v, want the unverified-sibling refusal", err)
	}
	after, readErr := os.ReadFile(composePath)
	if readErr != nil || string(after) != before {
		t.Fatalf("compose changed:\n%s", after)
	}
	if ran {
		t.Fatalf("docker ran")
	}
}

// --- managed CLI + vault mounts (odd/tasks/gateway-vault-mount.md T1, S1-S4):
// a project whose stdio server is `ai-specs mcp vault-fs` gets the verified
// linux CLI artifact mounted ro at /usr/local/bin/ai-specs and its
// CANONICAL_VAULT_PATH directory mounted rw at the same path. Failures refuse
// before the compose is rewritten and before docker runs.

const gwCLIVersion = "0.32.0"

var gwCLIPayload = []byte("linux-cli-binary\n")

// gwCLIHome lays down VERSION + bin/SHA256SUMS for home and, when cached is
// non-nil, the cached linux CLI artifact bytes. Returns the artifact path.
func gwCLIHome(t *testing.T, home string, cached []byte) string {
	t.Helper()
	arch := containerArch()
	asset := "ai-specs-linux-" + arch
	sum := sha256.Sum256(gwCLIPayload)
	sums := "# Expected SHA-256 digests of the published ai-specs release assets (v" + gwCLIVersion + ").\n" +
		hex.EncodeToString(sum[:]) + "  " + asset + "\n"
	if err := os.MkdirAll(filepath.Join(home, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "VERSION"), []byte(gwCLIVersion+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "bin", "SHA256SUMS"), []byte(sums), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "cache", "bin", "ai-specs", gwCLIVersion, "linux-"+arch, "ai-specs")
	if cached != nil {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, cached, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func gwVaultProject(t *testing.T, url, vault string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "ai-specs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "[project]\nname = 'My App'\n\n[mcp.vault]\ncommand = 'ai-specs'\nargs = ['mcp', 'vault-fs']\n\n[mcp.vault.env]\nCANONICAL_VAULT_PATH = '" + vault + "'\n\n" +
		"[recipes.mcp-gateway]\nenabled = true\n\n" +
		"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = '" + url + "'\nauth_env = 'GW_KEY'\n"
	if err := os.WriteFile(filepath.Join(dir, "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func gwSeedCompose(t *testing.T, home, body string) string {
	t.Helper()
	path := filepath.Join(home, "metamcp", "docker-compose.yml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func gwVaultInfo(url string) Info {
	return Info{Active: true, Base: url, Local: true, Runtime: "container", Slug: "my-app",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
}

// (a) container + vault-canonical server + verified cached linux CLI →
// compose carries exactly the CLI ro mount and the vault rw mount, commented.
func TestGatewayUpContainerMountsVerifiedCLIAndVault(t *testing.T) {
	fake := newFakeGateway(t)
	vault := t.TempDir()
	root := gwVaultProject(t, fake.srv.URL, vault)
	home := t.TempDir()
	artifact := gwCLIHome(t, home, gwCLIPayload)
	seamCalls := 0
	var calls []string
	result, err := Up(context.Background(), root, gwVaultInfo(fake.srv.URL), Options{
		Home: home, Out: &bytes.Buffer{},
		Runner: func(_ context.Context, name string, args []string, _, _ io.Writer) error {
			calls = append(calls, name+" "+strings.Join(args, " "))
			return nil
		},
		InstallContainerCLI: func(string) error { seamCalls++; return nil },
	})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	body, err := os.ReadFile(result.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"- " + artifact + ":/usr/local/bin/ai-specs:ro",
		"- " + vault + ":" + vault + ":rw",
		"# " + artifact,
		"# " + vault,
	} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("compose lacks %q:\n%s", want, body)
		}
	}
	if seamCalls != 0 {
		t.Fatalf("install seam called %d times with a verified cached artifact, want 0", seamCalls)
	}
}

// (b) no managed-CLI server → compose byte-identical across regenerations, no
// CLI/vault mounts, seam never called, only the compose-up docker call.
func TestGatewayUpContainerNoManagedServerComposeUnchanged(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	home := t.TempDir()
	seamCalls := 0
	var bodies []string
	for i := 0; i < 2; i++ {
		var calls []string
		result, err := Up(context.Background(), root, gwVaultInfo(fake.srv.URL), Options{
			Home: home, Out: &bytes.Buffer{},
			Runner: func(_ context.Context, name string, args []string, _, _ io.Writer) error {
				calls = append(calls, name+" "+strings.Join(args, " "))
				return nil
			},
			InstallContainerCLI: func(string) error { seamCalls++; return nil },
		})
		if err != nil {
			t.Fatalf("run %d Up: %v", i, err)
		}
		body, err := os.ReadFile(result.ComposePath)
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, string(body))
		if len(calls) != 2 || calls[0] != calls[1] || !hasComposeUp(calls) {
			t.Fatalf("run %d docker calls = %v, want only the two compose up", i, calls)
		}
	}
	if bodies[0] != bodies[1] {
		t.Fatalf("compose changed between regenerations:\n%s\n---\n%s", bodies[0], bodies[1])
	}
	for _, absent := range []string{"cache/bin/ai-specs", "/usr/local/bin/ai-specs"} {
		if strings.Contains(bodies[0], absent) {
			t.Fatalf("compose without a managed-CLI server contains %q:\n%s", absent, bodies[0])
		}
	}
	if seamCalls != 0 {
		t.Fatalf("install seam called %d times, want 0", seamCalls)
	}
}

// (c) missing artifact + failed install → clear error naming the
// artifact/version, existing compose byte-identical, runner never called.
func TestGatewayUpContainerFailedCLIInstallRefusesWithoutComposeWrite(t *testing.T) {
	vault := t.TempDir()
	root := gwVaultProject(t, "http://127.0.0.1:12999", vault)
	home := t.TempDir()
	gwCLIHome(t, home, nil)
	const before = "sentinel compose\n"
	composePath := gwSeedCompose(t, home, before)
	asset := "ai-specs-linux-" + containerArch()
	ran := false
	_, err := Up(context.Background(), root, gwVaultInfo("http://127.0.0.1:12999"), Options{
		Home: home, Out: &bytes.Buffer{},
		Runner: func(context.Context, string, []string, io.Writer, io.Writer) error { ran = true; return nil },
		InstallContainerCLI: func(string) error {
			return errors.New("managed CLI artifact " + asset + " (version " + gwCLIVersion + ") could not be installed: boom")
		},
	})
	if err == nil || !strings.Contains(err.Error(), asset) || !strings.Contains(err.Error(), gwCLIVersion) {
		t.Fatalf("error = %v, want a refusal naming %s and %s", err, asset, gwCLIVersion)
	}
	after, readErr := os.ReadFile(composePath)
	if readErr != nil || string(after) != before {
		t.Fatalf("compose changed:\n%s", after)
	}
	if ran {
		t.Fatalf("docker ran")
	}
}

// (d) vault dir missing → same refusal shape naming the path, before any
// install attempt.
func TestGatewayUpContainerMissingVaultRefuses(t *testing.T) {
	vault := filepath.Join(t.TempDir(), "no-such-vault")
	root := gwVaultProject(t, "http://127.0.0.1:12999", vault)
	home := t.TempDir()
	gwCLIHome(t, home, gwCLIPayload)
	const before = "sentinel compose\n"
	composePath := gwSeedCompose(t, home, before)
	seamCalls := 0
	ran := false
	_, err := Up(context.Background(), root, gwVaultInfo("http://127.0.0.1:12999"), Options{
		Home: home, Out: &bytes.Buffer{},
		Runner:              func(context.Context, string, []string, io.Writer, io.Writer) error { ran = true; return nil },
		InstallContainerCLI: func(string) error { seamCalls++; return nil },
	})
	if err == nil || !strings.Contains(err.Error(), vault) {
		t.Fatalf("error = %v, want a refusal naming the vault path %s", err, vault)
	}
	after, readErr := os.ReadFile(composePath)
	if readErr != nil || string(after) != before {
		t.Fatalf("compose changed:\n%s", after)
	}
	if ran || seamCalls != 0 {
		t.Fatalf("ran=%v seamCalls=%d, want neither", ran, seamCalls)
	}
}

// (e) existing but unverified cached artifact (digest mismatch vs the trust
// root) → refusal through the real installer, no download overwrite.
func TestGatewayUpContainerUnverifiedCachedArtifactRefuses(t *testing.T) {
	vault := t.TempDir()
	root := gwVaultProject(t, "http://127.0.0.1:12999", vault)
	home := t.TempDir()
	artifact := gwCLIHome(t, home, []byte("tampered\n"))
	const before = "sentinel compose\n"
	composePath := gwSeedCompose(t, home, before)
	asset := "ai-specs-linux-" + containerArch()
	ran := false
	_, err := Up(context.Background(), root, gwVaultInfo("http://127.0.0.1:12999"), Options{
		Home: home, Out: &bytes.Buffer{},
		Runner: func(context.Context, string, []string, io.Writer, io.Writer) error { ran = true; return nil },
	})
	if err == nil || !strings.Contains(err.Error(), asset) || !strings.Contains(err.Error(), gwCLIVersion) {
		t.Fatalf("error = %v, want a refusal naming %s and %s", err, asset, gwCLIVersion)
	}
	after, readErr := os.ReadFile(composePath)
	if readErr != nil || string(after) != before {
		t.Fatalf("compose changed:\n%s", after)
	}
	if ran {
		t.Fatalf("docker ran")
	}
	if cached, readErr := os.ReadFile(artifact); readErr != nil || string(cached) != "tampered\n" {
		t.Fatalf("unverified artifact overwritten: %q (%v)", cached, readErr)
	}
}

// missing artifact installed through the seam → mounts land in the compose.
func TestGatewayUpContainerInstallsMissingCLIThroughSeam(t *testing.T) {
	fake := newFakeGateway(t)
	vault := t.TempDir()
	root := gwVaultProject(t, fake.srv.URL, vault)
	home := t.TempDir()
	artifact := gwCLIHome(t, home, nil)
	seamCalls := 0
	gotHome := ""
	result, err := Up(context.Background(), root, gwVaultInfo(fake.srv.URL), Options{
		Home: home, Out: &bytes.Buffer{},
		Runner: func(context.Context, string, []string, io.Writer, io.Writer) error { return nil },
		InstallContainerCLI: func(h string) error {
			seamCalls++
			gotHome = h
			if err := os.MkdirAll(filepath.Dir(artifact), 0o755); err != nil {
				return err
			}
			return os.WriteFile(artifact, gwCLIPayload, 0o755)
		},
	})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	if seamCalls != 1 || gotHome != home {
		t.Fatalf("seam calls=%d home=%q, want 1 call with %q", seamCalls, gotHome, home)
	}
	body, err := os.ReadFile(result.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- " + artifact + ":/usr/local/bin/ai-specs:ro", "- " + vault + ":" + vault + ":rw"} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("compose lacks %q:\n%s", want, body)
		}
	}
}

// Recipe-provided vault-canonical (the melon case: only
// [recipes.vault-canonical-store] enabled, no [mcp.*] of its own): gateway up
// derives both mounts from the merged set sync registers, resolving
// "$CANONICAL_VAULT_PATH" from the process env.
func TestGatewayUpContainerRecipeProvidedVaultMounts(t *testing.T) {
	fake := newFakeGateway(t)
	vault := t.TempDir()
	t.Setenv("CANONICAL_VAULT_PATH", vault)
	root := t.TempDir()
	dir := filepath.Join(root, "ai-specs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "[project]\nname = 'My App'\n\n[recipes.vault-canonical-store]\nenabled = true\n\n" +
		"[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = '" + fake.srv.URL + "'\nauth_env = 'GW_KEY'\nruntime = 'container'\n"
	if err := os.WriteFile(filepath.Join(dir, "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	artifact := gwCLIHome(t, home, gwCLIPayload)
	catDir := filepath.Join(home, "catalog", "recipes", "vault-canonical-store")
	if err := os.MkdirAll(catDir, 0o755); err != nil {
		t.Fatal(err)
	}
	recipe := "[recipe]\nid = \"vault-canonical-store\"\nname = \"Vault Canonical Store\"\n" +
		"description = \"Durable decisions and handoffs in a configured vault MCP\"\nversion = \"1.2.0\"\n" +
		"\n[[provides.mcp]]\nid = \"vault-canonical\"\ncommand = \"ai-specs\"\nargs = [\"mcp\", \"vault-fs\"]\n" +
		"env = { CANONICAL_VAULT_PATH = \"$CANONICAL_VAULT_PATH\" }\ntimeout = 30000\n"
	if err := os.WriteFile(filepath.Join(catDir, "recipe.toml"), []byte(recipe), 0o644); err != nil {
		t.Fatal(err)
	}
	gwCatDir := filepath.Join(home, "catalog", "recipes", "mcp-gateway")
	if err := os.MkdirAll(gwCatDir, 0o755); err != nil {
		t.Fatal(err)
	}
	gwRecipe := "[recipe]\nid = \"mcp-gateway\"\nname = \"MCP Gateway\"\ndescription = \"Opt-in MCP gateway\"\nversion = \"1.0.0\"\n"
	if err := os.WriteFile(filepath.Join(gwCatDir, "recipe.toml"), []byte(gwRecipe), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Up(context.Background(), root, gwVaultInfo(fake.srv.URL), Options{
		Home: home, Out: &bytes.Buffer{},
		Runner: func(context.Context, string, []string, io.Writer, io.Writer) error { return nil },
	})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	body, err := os.ReadFile(result.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"- " + artifact + ":/usr/local/bin/ai-specs:ro",
		"- " + vault + ":" + vault + ":rw",
	} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("compose lacks %q:\n%s", want, body)
		}
	}
}

// --- --recreate (odd/tasks/gateway-recreate.md T1, S1/S3): a reachable
// gateway is recomposed and restarted through the Runner seam, after the
// same validations; a failed validation refuses without touching the
// compose; without the flag a reachable gateway is still left alone (the
// idempotent test above).

// (d) --recreate with a reachable gateway writes the compose and runs
// docker compose up -d, then the usual bootstrap fills only missing env.
func TestGatewayUpRecreateRegeneratesLiveGateway(t *testing.T) {
	withUsers(t, true)
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	info := Inspect(root)
	if !info.Active || !info.Reachable || !info.Local {
		t.Fatalf("Inspect = %+v, want an active, reachable, local gateway", info)
	}
	home := t.TempDir()
	var calls []string
	result, err := Up(context.Background(), root, info, Options{
		Home: home, Out: &bytes.Buffer{}, Recreate: true,
		Runner: func(_ context.Context, name string, args []string, _, _ io.Writer) error {
			calls = append(calls, name+" "+strings.Join(args, " "))
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	if result.AlreadyRunning || !result.Installed || !result.Recreated {
		t.Fatalf("result = %+v, want recreated (not already-running)", result)
	}
	if len(calls) != 1 || !hasComposeUp(calls) {
		t.Fatalf("docker calls = %v, want only compose up", calls)
	}
	if _, err := os.Stat(result.ComposePath); err != nil {
		t.Fatalf("compose was not written: %v", err)
	}
	// A live gateway already has its administrator and endpoint key: recreating
	// it never runs the first-boot bootstrap (no new key, no ai-specs.env write).
	if len(fake.keysMade) != 0 || result.Bootstrapped || result.EnvWrote {
		t.Fatalf("keys created = %v, bootstrapped=%v, envWrote=%v; want no bootstrap on a live recreate",
			fake.keysMade, result.Bootstrapped, result.EnvWrote)
	}
	if _, err := os.Stat(filepath.Join(root, "ai-specs", "ai-specs.env")); err == nil {
		raw, _ := os.ReadFile(filepath.Join(root, "ai-specs", "ai-specs.env"))
		if strings.Contains(string(raw), "GW_KEY=") {
			t.Fatalf("ai-specs.env was written on a live recreate:\n%s", raw)
		}
	}
}

// The compose is YAML: no TAB ever appears in it, and DATABASE_URL keeps the
// service's 6-space indentation (a TAB makes docker compose reject the file).
func TestComposeHasNoTabIndentation(t *testing.T) {
	for _, base := range []string{"http://127.0.0.1:12010", "http://localhost", "http://localhost:80"} {
		path, err := writeCompose(t.TempDir(), Info{Active: true, Base: base, Slug: "s"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := os.ReadFile(path)
		if strings.Contains(string(body), "\t") {
			t.Fatalf("%s: compose contains a TAB (invalid YAML)", base)
		}
		if !strings.Contains(string(body), "\n      DATABASE_URL: postgresql://") {
			t.Fatalf("%s: DATABASE_URL indentation changed", base)
		}
	}
}

// (e) --recreate with a failing validation refuses: no compose write, no
// docker call. Covers a missing vault dir and a failed CLI install.
func TestGatewayUpRecreateRefusesOnValidationFailure(t *testing.T) {
	fake := newFakeGateway(t)

	// Missing vault dir: GatewayProjectMounts refuses before any install.
	missingVault := filepath.Join(t.TempDir(), "no-such-vault")
	root := gwVaultProject(t, fake.srv.URL, missingVault)
	home := t.TempDir()
	gwCLIHome(t, home, gwCLIPayload)
	const beforeVault = "sentinel compose\n"
	composePath := gwSeedCompose(t, home, beforeVault)
	info := gwVaultInfo(fake.srv.URL)
	info.Reachable = true
	seamCalls := 0
	ran := false
	_, err := Up(context.Background(), root, info, Options{
		Home: home, Out: &bytes.Buffer{}, Recreate: true,
		Runner:              func(context.Context, string, []string, io.Writer, io.Writer) error { ran = true; return nil },
		InstallContainerCLI: func(string) error { seamCalls++; return nil },
	})
	if err == nil || !strings.Contains(err.Error(), missingVault) {
		t.Fatalf("missing-vault recreate error = %v, want a refusal naming %s", err, missingVault)
	}
	if after, readErr := os.ReadFile(composePath); readErr != nil || string(after) != beforeVault {
		t.Fatalf("missing-vault recreate changed the compose:\n%s", after)
	}
	if ran || seamCalls != 0 {
		t.Fatalf("missing-vault recreate ran docker=%v seam=%d, want neither", ran, seamCalls)
	}

	// Failed CLI install: the seam error refuses before the compose write.
	vault := t.TempDir()
	root = gwVaultProject(t, fake.srv.URL, vault)
	home = t.TempDir()
	gwCLIHome(t, home, nil)
	const beforeCLI = "sentinel compose\n"
	composePath = gwSeedCompose(t, home, beforeCLI)
	info = gwVaultInfo(fake.srv.URL)
	info.Reachable = true
	asset := "ai-specs-linux-" + containerArch()
	ran = false
	_, err = Up(context.Background(), root, info, Options{
		Home: home, Out: &bytes.Buffer{}, Recreate: true,
		Runner: func(context.Context, string, []string, io.Writer, io.Writer) error { ran = true; return nil },
		InstallContainerCLI: func(string) error {
			return errors.New("managed CLI artifact " + asset + " (version " + gwCLIVersion + ") could not be installed: boom")
		},
	})
	if err == nil || !strings.Contains(err.Error(), asset) {
		t.Fatalf("failed-install recreate error = %v, want a refusal naming %s", err, asset)
	}
	if after, readErr := os.ReadFile(composePath); readErr != nil || string(after) != beforeCLI {
		t.Fatalf("failed-install recreate changed the compose:\n%s", after)
	}
	if ran {
		t.Fatalf("failed-install recreate ran docker")
	}
}

// Both services restart with Docker (restart: unless-stopped), so a gateway
// regenerated by gateway up (or --recreate) comes back after a Docker restart.
func TestComposeServicesRestartUnlessStopped(t *testing.T) {
	path, err := writeCompose(t.TempDir(), Info{Active: true, Base: "http://127.0.0.1:12010", Slug: "s"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := os.ReadFile(path)
	for _, want := range []string{
		"    container_name: ai-specs-metamcp-pg\n    restart: unless-stopped\n",
		"    container_name: ai-specs-metamcp-app\n    restart: unless-stopped\n",
	} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("compose lacks %q:\n%s", want, body)
		}
	}
}

// A new administrator leaves registration open to anyone who reaches the
// gateway, and a signed-in user can run commands through STDIO servers.
func TestGatewayUpClosesSignUpAfterCreatingTheAdmin(t *testing.T) {
	boot := func(fake *fakeGateway) (Result, error) {
		isolatedCredentials(t)
		return Up(context.Background(), managedProject(t, fake.srv.URL), adminInfo(fake.srv.URL), Options{Home: t.TempDir(), Runner: noopRunner})
	}
	fake := newFakeGateway(t)
	fake.noAdmin = true
	if _, err := boot(fake); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(fake.closed, " "); fake.signUps != 1 || got != "setSignupDisabled setSsoSignupDisabled" {
		t.Fatalf("sign-ups = %d, closed = %q; want both the form and SSO closed", fake.signUps, got)
	}

	// An existing administrator's container keeps the setting they chose.
	fake = newFakeGateway(t)
	fake.keys = []string{apiKeyName}
	if _, err := boot(fake); err != nil || len(fake.closed) != 0 {
		t.Fatalf("closed = %v, err = %v", fake.closed, err)
	}

	fake = newFakeGateway(t)
	fake.noAdmin, fake.failClose = true, true
	if _, err := boot(fake); err == nil || !strings.Contains(err.Error(), "registration") || len(fake.keysMade) != 0 {
		t.Fatalf("err = %v, keys = %v; want a refusal that names registration", err, fake.keysMade)
	}
}

// A container left running with registration open would make the next run say
// "already running" and never close it.
func TestGatewayUpRetriesClosingSignUp(t *testing.T) {
	isolatedCredentials(t)
	fake := newFakeGateway(t)
	fake.noAdmin, fake.failClose = true, true
	root, home := managedProject(t, fake.srv.URL), t.TempDir()
	var calls []string
	up := func() error {
		_, err := Up(context.Background(), root, adminInfo(fake.srv.URL), Options{Home: home, Runner: imageRunner(&calls, true, nil)})
		return err
	}
	if err := up(); err == nil {
		t.Fatal("first boot succeeded with registration open")
	}
	if last := calls[len(calls)-1]; !strings.HasPrefix(last, "docker compose ") || !strings.HasSuffix(last, " stop") {
		t.Errorf("last command = %q, want the container stopped", last)
	}
	fake.failClose = false // the administrator exists now
	if err := up(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(fake.closed, " "); fake.signUps != 1 || got != "setSignupDisabled setSsoSignupDisabled" {
		t.Errorf("sign-ups = %d, closed = %q; want the second boot to close both", fake.signUps, got)
	}
}
