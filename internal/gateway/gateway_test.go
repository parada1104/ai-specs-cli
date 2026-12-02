package gateway

// Guided install (odd/tasks/metamcp-guided-install.md S1-S4): the reachability
// answer, the pinned compose file, the first boot and the env write.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGateway is the slice of MetaMCP the bootstrap talks to.
type fakeGateway struct {
	srv       *httptest.Server
	signIns   int
	signUps   int
	keys      []string
	keysMade  []string
	rejectNew bool
}

func newFakeGateway(t *testing.T) *fakeGateway {
	t.Helper()
	f := &fakeGateway{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/sign-in/email":
			f.signIns++
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "ok", Path: "/"})
			_, _ = w.Write([]byte(`{"user":{"email":"admin@ai-specs.local"}}`))
		case "/api/auth/sign-up/email":
			f.signUps++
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
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "docker compose ") || !strings.HasSuffix(calls[0], " up -d") {
		t.Fatalf("docker calls = %v", calls)
	}
	compose, err := os.ReadFile(result.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(compose), metamcpImage) || strings.Contains(string(compose), ":latest") {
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

// TestGatewayUpBootstrapWritesEnvNames: the values land in ai-specs.env and never
// in the output.
func TestGatewayUpBootstrapWritesEnvNames(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	var out bytes.Buffer
	result, err := Up(context.Background(), root, Info{
		Active: true, Base: fake.srv.URL, Local: true, Slug: "my-app",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY",
	}, Options{
		Home: t.TempDir(), Out: &out, Email: "admin@example.test", Password: "s3cret",
		Runner: func(context.Context, string, []string, io.Writer, io.Writer) error {
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	raw, err := os.ReadFile(result.EnvPath)
	if err != nil {
		t.Fatal(err)
	}
	env := string(raw)
	for _, want := range []string{"METAMCP_ADMIN_EMAIL=admin@example.test", "METAMCP_ADMIN_PASSWORD=s3cret", "GW_KEY=sk_mt_fresh"} {
		if !strings.Contains(env, want) {
			t.Fatalf("ai-specs.env lacks %q:\n%s", want, env)
		}
	}
	for _, secret := range []string{"s3cret", "sk_mt_fresh"} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("output leaked %q: %s", secret, out.String())
		}
	}
}

// TestGatewayUpKeepsExistingValues: a second boot never rotates what the project
// already set.
func TestGatewayUpKeepsExistingValues(t *testing.T) {
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	envPath := filepath.Join(root, "ai-specs.env")
	if err := os.WriteFile(envPath, []byte("METAMCP_ADMIN_PASSWORD=operator-choice\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := Up(context.Background(), root, Info{
		Active: true, Base: fake.srv.URL, Local: true, Slug: "my-app",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY",
	}, Options{
		Home: t.TempDir(), Email: "admin@example.test", Password: "generated",
		Runner: func(context.Context, string, []string, io.Writer, io.Writer) error {
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	raw, _ := os.ReadFile(result.EnvPath)
	if !strings.Contains(string(raw), "METAMCP_ADMIN_PASSWORD=operator-choice") {
		t.Fatalf("existing value overwritten:\n%s", raw)
	}
	if !strings.Contains(string(raw), "GW_KEY=sk_mt_fresh") {
		t.Fatalf("the missing key was not added:\n%s", raw)
	}
}

// TestIsLocalURL pins what counts as local.
func TestIsLocalURL(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want bool
	}{
		{"http://127.0.0.1:12010", true},
		{"http://localhost:12010", true},
		{"https://mcp.example.com", false},
		{"not a url", false},
	} {
		if got := IsLocalURL(tc.url); got != tc.want {
			t.Errorf("IsLocalURL(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}
