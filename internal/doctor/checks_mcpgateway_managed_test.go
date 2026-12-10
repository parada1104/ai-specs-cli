package doctor

// S9: managed mode's reachability, credentials and project endpoint.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"ai-specs.dev/ai-specs/internal/sync"
)

// gatewayServer is a minimal MetaMCP management API: sign-in, a reachability
// probe and the endpoint list.
func gatewayServer(t *testing.T, rejectSignIn bool, endpoints []string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/sign-in/email" {
			if rejectSignIn {
				http.Error(w, `{"message":"Invalid email or password"}`, http.StatusUnauthorized)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "ok", Path: "/"})
			_, _ = w.Write([]byte(`{"user":{"email":"admin@example.test"}}`))
			return
		}
		reply := func(data any) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result": map[string]any{"data": map[string]any{"success": true, "data": data}}})
		}
		switch r.URL.Path {
		case "/trpc/frontend/frontend.mcpServers.list":
			reply([]any{})
		case "/trpc/frontend/frontend.endpoints.list":
			rows := []map[string]any{}
			for _, name := range endpoints {
				rows = append(rows, map[string]any{"uuid": "ep-" + name, "name": name})
			}
			reply(rows)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func managedManifestFor(url string) string {
	return "[project]\nname = 'My App'\n\n[recipes.mcp-gateway]\nenabled = true\n\n" +
		"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = '" + url + "'\nauth_env = 'GW_KEY'\n"
}

func TestGatewayManagedDoctor(t *testing.T) {
	creds := "METAMCP_ADMIN_EMAIL=admin@example.test\nMETAMCP_ADMIN_PASSWORD=s3cret\n"
	cases := []struct {
		name     string
		manifest string
		env      string
		want     []Check
	}{
		{"absent", "[project]\nname = 'x'\n", "", nil},
		{"disabled", "[recipes.mcp-gateway]\nenabled = false\n\n[recipes.mcp-gateway.config]\nmode = 'managed'\n", "", nil},
		{"endpoint mode", "[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nprovider = 'composio'\n", "", nil},
		{"missing credentials", "", "", []Check{{WARN, "gateway-managed",
			"mcp-gateway managed mode needs METAMCP_ADMIN_EMAIL and METAMCP_ADMIN_PASSWORD in ai-specs.env",
			"run ai-specs gateway up to create the session and store it in ai-specs.env (never the manifest)"}}},
		{"unreachable", "", creds, []Check{{WARN, "gateway-managed",
			"mcp-gateway managed mode cannot reach the MetaMCP gateway at http://127.0.0.1:1",
			"run ai-specs gateway up (or start it where it runs and fix [recipes.mcp-gateway.config] url), then ai-specs sync"}}},
		{"rejected credentials", "", creds, []Check{{WARN, "gateway-managed",
			"mcp-gateway managed mode could not open a session on the MetaMCP gateway",
			"check that METAMCP_ADMIN_EMAIL and METAMCP_ADMIN_PASSWORD in ai-specs.env are an existing MetaMCP account"}}},
		{"missing endpoint", "", creds, []Check{{WARN, "gateway-managed",
			"mcp-gateway managed mode has no endpoint my-app in the gateway yet",
			"run ai-specs sync to reconcile the project namespace and endpoint"}}},
		{"registered", "", creds, []Check{{OK, "gateway-managed", "MetaMCP endpoint my-app is registered", ""}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			url := "http://127.0.0.1:1"
			var endpoints []string
			switch tc.name {
			case "rejected credentials":
				url = gatewayServer(t, true, nil).URL
			case "missing endpoint":
				url = gatewayServer(t, false, nil).URL
			case "registered":
				url = gatewayServer(t, false, nil).URL
				endpoints = []string{"my-app"}
			}
			manifest := tc.manifest
			if manifest == "" {
				if len(endpoints) == 0 && tc.name == "registered" {
					t.Fatal("unreachable")
				}
				if tc.name == "registered" {
					url = gatewayServer(t, false, endpoints).URL
				}
				manifest = managedManifestFor(url)
			}
			root := t.TempDir()
			writeManifest(t, root, manifest)
			if tc.env != "" {
				path := sync.HarnessEnvPath(root)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tc.env), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, key := range []string{"METAMCP_ADMIN_EMAIL", "METAMCP_ADMIN_PASSWORD"} {
				t.Setenv(key, "")
			}
			d := New(root, t.TempDir())
			d.checkGatewayManaged()
			assertChecks(t, d, tc.want)
		})
	}
}

// An invalid runtime is reported by doctor with the same validation message
// sync gives, instead of being silently treated as "not managed".
func TestGatewayManagedDoctorInvalidRuntime(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, managedManifestFor("http://127.0.0.1:12999")+"runtime = 'cloud'\n")
	d := New(root, t.TempDir())
	d.checkGatewayManaged()
	assertChecks(t, d, []Check{{Severity: ERROR, Name: "gateway-managed",
		Message:  `mcp-gateway: unknown runtime "cloud" (valid: local, container, remote)`,
		Guidance: "fix [recipes.mcp-gateway.config] in ai-specs/ai-specs.toml"}})
}
