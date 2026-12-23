package doctor

// S9: managed mode's reachability, credentials and project endpoint.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"ai-specs.dev/ai-specs/internal/credentials"
	"ai-specs.dev/ai-specs/internal/sync"
)

// gatewayServer is a minimal MetaMCP management API: sign-in, a reachability
// probe and the endpoint list.
func gatewayServer(t *testing.T, rejectSignIn bool, endpoints []string, servers ...map[string]any) *httptest.Server {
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
			reply(append([]map[string]any{}, servers...))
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
	creds := "METAMCP_ADMIN_EMAIL=admin@example.test\nMETAMCP_ADMIN_PASSWORD=test-placeholder-managed-doctor\n"
	cases := []struct {
		name     string
		manifest string
		env      string
		want     []Check
	}{
		{"absent", "[project]\nname = 'x'\n", "", nil},
		{"disabled", "[recipes.mcp-gateway]\nenabled = false\n\n[recipes.mcp-gateway.config]\nmode = 'managed'\n", "", nil},
		{"retired provider", "[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nprovider = 'composio'\n", "", []Check{{WARN, "gateway-managed",
			"mcp-gateway: provider composio was retired; run ai-specs sync",
			"run ai-specs sync to move the connection into [mcp.*]"}}},
		{"missing credentials", "", "", []Check{{WARN, "gateway-managed",
			"mcp-gateway managed mode needs METAMCP_ADMIN_EMAIL and METAMCP_ADMIN_PASSWORD in the global credentials store (ai-specs credentials set)",
			"run ai-specs credentials set METAMCP_ADMIN_EMAIL and ai-specs credentials set METAMCP_ADMIN_PASSWORD, then ai-specs gateway up to bootstrap the administrator and write the endpoint API key to ai-specs.env (never the manifest)"}}},
		{"unreachable", "", creds, []Check{{WARN, "gateway-managed",
			"mcp-gateway managed mode cannot reach the MetaMCP gateway at http://127.0.0.1:1",
			"run ai-specs gateway up (or start it where it runs and fix [recipes.mcp-gateway.config] url), then ai-specs sync"}}},
		{"rejected credentials", "", creds, []Check{{WARN, "gateway-managed",
			"mcp-gateway managed mode could not open a session on the MetaMCP gateway",
			"check that METAMCP_ADMIN_EMAIL and METAMCP_ADMIN_PASSWORD in the global credentials store are an existing MetaMCP account"}}},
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

// A project whose name belongs to another one in the gateway is not OK, even
// though the endpoint of that name is registered.
func TestGatewayManagedDoctorNameTakenByAnotherProject(t *testing.T) {
	srv := gatewayServer(t, false, []string{"my-app"}, map[string]any{"uuid": "s1", "name": "my-app-fs",
		"description": "ai-specs mcp-gateway: scope=project project=my-app root=0000000000000000 origin=-"})
	t.Setenv("METAMCP_ADMIN_EMAIL", "admin@example.test")
	t.Setenv("METAMCP_ADMIN_PASSWORD", "test-placeholder-managed-doctor")
	root := t.TempDir()
	writeManifest(t, root, managedManifestFor(srv.URL))
	d := New(root, t.TempDir())
	d.checkGatewayManaged()
	if len(d.Checks) != 1 || d.Checks[0].Severity != WARN ||
		!containsSubstr(d.Checks[0].Message, "another project already uses that name") ||
		!containsSubstr(d.Checks[0].Guidance, "[project].name") || !containsSubstr(d.Checks[0].Guidance, "my-app-fs") {
		t.Fatalf("checks = %+v", d.Checks)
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

// Admin credentials may live only in the global store: doctor resolves them through
// sync.GatewayEnvValue (process env > ai-specs.env > credentials) and treats them as present.
func TestGatewayManagedDoctorAdminFromGlobalStoreOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AI_SPECS_HOME", home)
	store := credentials.Store{Dir: filepath.Join(home, "credentials")}
	if err := store.Set("METAMCP_ADMIN_EMAIL", "admin@example.test"); err != nil {
		t.Fatal(err)
	}
	if err := store.Set("METAMCP_ADMIN_PASSWORD", "test-placeholder-managed-doctor"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"METAMCP_ADMIN_EMAIL", "METAMCP_ADMIN_PASSWORD"} {
		t.Setenv(key, "")
	}
	root := t.TempDir()
	writeManifest(t, root, managedManifestFor(gatewayServer(t, false, []string{"my-app"}).URL))
	d := New(root, t.TempDir())
	d.checkGatewayManaged()
	assertChecks(t, d, []Check{{OK, "gateway-managed", "MetaMCP endpoint my-app is registered", ""}})
}

func TestGatewayMountsDoctorDetectsCollisionsAndMismatches(t *testing.T) {
	t.Run("collision across projects in registry", func(t *testing.T) {
		home := t.TempDir()
		rootA := t.TempDir()
		rootB := t.TempDir()
		vaultB := filepath.Join(t.TempDir(), "vault-b")
		if err := os.MkdirAll(vaultB, 0o755); err != nil {
			t.Fatal(err)
		}
		writeManifest(t, rootB, "[project]\nname = 'Project B'\n\n"+
			"[mcp.vault]\ncommand = 'ai-specs'\nargs = ['mcp', 'vault-fs']\n\n"+
			"[mcp.vault.env]\nCANONICAL_VAULT_PATH = '"+vaultB+"'\n\n"+
			"[recipes.mcp-gateway]\nenabled = true\n\n"+
			"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:12999'\nruntime = 'container'\n")

		regDir := filepath.Join(home, "metamcp")
		if err := os.MkdirAll(regDir, 0o755); err != nil {
			t.Fatal(err)
		}
		reg := map[string]any{
			"version": 1,
			"projects": map[string]any{
				rootA: map[string]any{
					"slug": "project-a",
					"mounts": []map[string]string{
						{"source": "/host/other-cli", "target": "/usr/local/bin/ai-specs", "mode": "ro"},
					},
				},
			},
		}
		raw, _ := json.Marshal(reg)
		if err := os.WriteFile(filepath.Join(regDir, "mounts.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "VERSION"), []byte("0.32.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		d := New(rootB, home)
		d.checkGatewayMounts()
		if len(d.Checks) == 0 || d.Checks[0].Severity != ERROR || d.Checks[0].Name != "gateway-mounts" {
			t.Fatalf("checks = %+v, want ERROR gateway-mounts", d.Checks)
		}
	})

	t.Run("mismatch with docker-compose missing mount", func(t *testing.T) {
		home := t.TempDir()
		root := t.TempDir()
		vault := filepath.Join(t.TempDir(), "vault-a")
		if err := os.MkdirAll(vault, 0o755); err != nil {
			t.Fatal(err)
		}
		writeManifest(t, root, "[project]\nname = 'Project A'\n\n"+
			"[mcp.vault]\ncommand = 'ai-specs'\nargs = ['mcp', 'vault-fs']\n\n"+
			"[mcp.vault.env]\nCANONICAL_VAULT_PATH = '"+vault+"'\n\n"+
			"[recipes.mcp-gateway]\nenabled = true\n\n"+
			"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:12999'\nruntime = 'container'\n")
		if err := os.WriteFile(filepath.Join(home, "VERSION"), []byte("0.32.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"), []byte("services:\n  app:\n    image: x\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		d := New(root, home)
		d.checkGatewayMounts()
		if len(d.Checks) == 0 || d.Checks[0].Severity != WARN || d.Checks[0].Name != "gateway-mounts" {
			t.Fatalf("checks = %+v, want WARN gateway-mounts for missing mount in compose", d.Checks)
		}
	})

	t.Run("mismatch with docker-compose different host path", func(t *testing.T) {
		home := t.TempDir()
		root := t.TempDir()
		vault := filepath.Join(t.TempDir(), "vault-a")
		if err := os.MkdirAll(vault, 0o755); err != nil {
			t.Fatal(err)
		}
		writeManifest(t, root, "[project]\nname = 'Project A'\n\n"+
			"[mcp.vault]\ncommand = 'ai-specs'\nargs = ['mcp', 'vault-fs']\n\n"+
			"[mcp.vault.env]\nCANONICAL_VAULT_PATH = '"+vault+"'\n\n"+
			"[recipes.mcp-gateway]\nenabled = true\n\n"+
			"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:12999'\nruntime = 'container'\n")
		if err := os.WriteFile(filepath.Join(home, "VERSION"), []byte("0.32.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o755); err != nil {
			t.Fatal(err)
		}
		compose := "services:\n  app:\n    volumes:\n      - /host/wrong-cli:/usr/local/bin/ai-specs:ro\n      - " + vault + ":" + vault + ":rw\n"
		if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}

		d := New(root, home)
		d.checkGatewayMounts()
		if len(d.Checks) == 0 || d.Checks[0].Severity != ERROR || d.Checks[0].Name != "gateway-mounts" {
			t.Fatalf("checks = %+v, want ERROR gateway-mounts for host path collision/mismatch", d.Checks)
		}
	})

	t.Run("multi-project spaced mounts healthy OK", func(t *testing.T) {
		home := t.TempDir()
		rootA := t.TempDir()
		rootB := t.TempDir()
		vaultA := filepath.Join(t.TempDir(), "Vault A")
		vaultB := filepath.Join(t.TempDir(), "Vault B")
		for _, v := range []string{vaultA, vaultB} {
			if err := os.MkdirAll(v, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		writeManifest(t, rootB, "[project]\nname = 'Project B'\n\n"+
			"[mcp.vault]\ncommand = 'ai-specs'\nargs = ['mcp', 'vault-fs']\n\n"+
			"[mcp.vault.env]\nCANONICAL_VAULT_PATH = '"+vaultB+"'\n\n"+
			"[recipes.mcp-gateway]\nenabled = true\n\n"+
			"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:12999'\nruntime = 'container'\n")
		if err := os.WriteFile(filepath.Join(home, "VERSION"), []byte("0.32.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mountsB, _, err := sync.GatewayProjectMounts(rootB, home)
		if err != nil || len(mountsB) == 0 {
			t.Fatalf("GatewayProjectMounts: %v, %v", mountsB, err)
		}
		cliPath := mountsB[0].Source
		if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o755); err != nil {
			t.Fatal(err)
		}
		reg := map[string]any{
			"version": 1,
			"projects": map[string]any{
				rootA: map[string]any{
					"slug": "project-a",
					"mounts": []map[string]string{
						{"source": cliPath, "target": "/usr/local/bin/ai-specs", "mode": "ro"},
						{"source": vaultA, "target": vaultA, "mode": "rw"},
					},
				},
			},
		}
		raw, _ := json.Marshal(reg)
		if err := os.WriteFile(filepath.Join(home, "metamcp", "mounts.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		compose := "services:\n  app:\n    volumes:\n" +
			"      - " + cliPath + ":/usr/local/bin/ai-specs:ro\n" +
			`      - "` + vaultA + `:` + vaultA + `:rw"` + "\n" +
			`      - "` + vaultB + `:` + vaultB + `:rw"` + "\n"
		if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}

		d := New(rootB, home)
		d.checkGatewayMounts()
		if len(d.Checks) != 1 || d.Checks[0].Severity != OK || d.Checks[0].Name != "gateway-mounts" {
			t.Fatalf("checks = %+v, want single OK gateway-mounts", d.Checks)
		}
	})

	t.Run("upgrade version mismatch reports actionable recreate instead of collision", func(t *testing.T) {
		home := t.TempDir()
		rootA := t.TempDir()
		rootB := t.TempDir()
		vaultA := filepath.Join(t.TempDir(), "vault-a")
		vaultB := filepath.Join(t.TempDir(), "vault-b")
		for _, v := range []string{vaultA, vaultB} {
			if err := os.MkdirAll(v, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		writeManifest(t, rootB, "[project]\nname = 'Project B'\n\n"+
			"[mcp.vault]\ncommand = 'ai-specs'\nargs = ['mcp', 'vault-fs']\n\n"+
			"[mcp.vault.env]\nCANONICAL_VAULT_PATH = '"+vaultB+"'\n\n"+
			"[recipes.mcp-gateway]\nenabled = true\n\n"+
			"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:12999'\nruntime = 'container'\n")
		if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "VERSION"), []byte("0.32.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mounts32, _, err := sync.GatewayProjectMounts(rootB, home)
		if err != nil || len(mounts32) == 0 {
			t.Fatalf("GatewayProjectMounts: %v, %v", mounts32, err)
		}
		cli32 := mounts32[0].Source
		reg := map[string]any{
			"version": 1,
			"projects": map[string]any{
				rootA: map[string]any{
					"slug":              "project-a",
					"needs_managed_cli": true,
					"mounts":            []map[string]string{{"source": vaultA, "target": vaultA, "mode": "rw"}},
				},
			},
		}
		raw, _ := json.Marshal(reg)
		if err := os.WriteFile(filepath.Join(home, "metamcp", "mounts.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		compose := "services:\n  app:\n    volumes:\n" +
			"      - " + cli32 + ":/usr/local/bin/ai-specs:ro\n" +
			"      - " + vaultA + ":" + vaultA + ":rw\n" +
			"      - " + vaultB + ":" + vaultB + ":rw\n"
		if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}
		// Bump VERSION to 0.33.0 before recreating compose.
		if err := os.WriteFile(filepath.Join(home, "VERSION"), []byte("0.33.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		d := New(rootB, home)
		d.checkGatewayMounts()
		if len(d.Checks) != 1 || d.Checks[0].Name != "gateway-mounts" {
			t.Fatalf("checks = %+v, want single gateway-mounts check", d.Checks)
		}
		if d.Checks[0].Guidance == "" || !containsSubstr(d.Checks[0].Guidance, "ai-specs gateway up --recreate") {
			t.Fatalf("guidance = %q, want actionable ai-specs gateway up --recreate", d.Checks[0].Guidance)
		}
		if containsSubstr(d.Checks[0].Message, "project-a") {
			t.Fatalf("message reported cross-project collision instead of compose mismatch: %q", d.Checks[0].Message)
		}
	})

	t.Run("internal collision in docker-compose.yml", func(t *testing.T) {
		home := t.TempDir()
		root := t.TempDir()
		writeManifest(t, root, managedManifestFor("http://127.0.0.1:12999")+"runtime = 'container'\n")
		if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o755); err != nil {
			t.Fatal(err)
		}
		compose := "services:\n  app:\n    volumes:\n" +
			"      - /host/one:/extra/target:rw\n" +
			"      - /host/two:/extra/target:rw\n"
		if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}

		d := New(root, home)
		d.checkGatewayMounts()
		if len(d.Checks) != 1 || d.Checks[0].Severity != ERROR || d.Checks[0].Name != "gateway-mounts" {
			t.Fatalf("checks = %+v, want ERROR gateway-mounts for internal compose collision", d.Checks)
		}
		if !containsSubstr(d.Checks[0].Guidance, "ai-specs gateway up --recreate") {
			t.Fatalf("guidance = %q, want ai-specs gateway up --recreate", d.Checks[0].Guidance)
		}
	})

	t.Run("leftover retired mount in docker-compose.yml", func(t *testing.T) {
		home := t.TempDir()
		root := t.TempDir()
		vaultB := filepath.Join(t.TempDir(), "vault-b")
		retiredVault := filepath.Join(t.TempDir(), "vault-retired")
		for _, v := range []string{vaultB, retiredVault} {
			if err := os.MkdirAll(v, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		writeManifest(t, root, "[project]\nname = 'Project B'\n\n"+
			"[mcp.vault]\ncommand = 'ai-specs'\nargs = ['mcp', 'vault-fs']\n\n"+
			"[mcp.vault.env]\nCANONICAL_VAULT_PATH = '"+vaultB+"'\n\n"+
			"[recipes.mcp-gateway]\nenabled = true\n\n"+
			"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:12999'\nruntime = 'container'\n")
		if err := os.WriteFile(filepath.Join(home, "VERSION"), []byte("0.32.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mountsB, _, err := sync.GatewayProjectMounts(root, home)
		if err != nil || len(mountsB) == 0 {
			t.Fatalf("GatewayProjectMounts: %v, %v", mountsB, err)
		}
		cliPath := mountsB[0].Source
		if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o755); err != nil {
			t.Fatal(err)
		}
		reg := map[string]any{
			"version": 1,
			"projects": map[string]any{
				root: map[string]any{
					"slug":              "project-b",
					"needs_managed_cli": true,
					"mounts":            []map[string]string{{"source": vaultB, "target": vaultB, "mode": "rw"}},
				},
			},
		}
		raw, _ := json.Marshal(reg)
		if err := os.WriteFile(filepath.Join(home, "metamcp", "mounts.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		compose := "services:\n  app:\n    volumes:\n" +
			"      - " + cliPath + ":/usr/local/bin/ai-specs:ro\n" +
			"      - " + vaultB + ":" + vaultB + ":rw\n" +
			"      - " + retiredVault + ":" + retiredVault + ":rw\n"
		if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}

		d := New(root, home)
		d.checkGatewayMounts()
		if len(d.Checks) != 1 || d.Checks[0].Severity != WARN || d.Checks[0].Name != "gateway-mounts" {
			t.Fatalf("checks = %+v, want WARN gateway-mounts for leftover retired mount", d.Checks)
		}
		if !containsSubstr(d.Checks[0].Guidance, "ai-specs gateway up --recreate") {
			t.Fatalf("guidance = %q, want ai-specs gateway up --recreate", d.Checks[0].Guidance)
		}
	})

	t.Run("malformed or unsupported volume in docker-compose.yml", func(t *testing.T) {
		home := t.TempDir()
		root := t.TempDir()
		writeManifest(t, root, managedManifestFor("http://127.0.0.1:12999")+"runtime = 'container'\n")
		if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o755); err != nil {
			t.Fatal(err)
		}
		compose := "services:\n  app:\n    volumes:\n" +
			"      - type: volume\n" +
			"        source: mydata\n" +
			"        target: /data\n"
		if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}

		d := New(root, home)
		d.checkGatewayMounts()
		if len(d.Checks) != 1 || d.Checks[0].Severity != ERROR || d.Checks[0].Name != "gateway-mounts" {
			t.Fatalf("checks = %+v, want ERROR gateway-mounts for unsupported volume in compose", d.Checks)
		}
	})

	t.Run("missing docker-compose.yml when mounts.json has configured vault", func(t *testing.T) {
		home := t.TempDir()
		root := t.TempDir()
		vault := filepath.Join(t.TempDir(), "vault-a")
		if err := os.MkdirAll(vault, 0o755); err != nil {
			t.Fatal(err)
		}
		writeManifest(t, root, "[project]\nname = 'Project A'\n\n"+
			"[mcp.vault]\ncommand = 'ai-specs'\nargs = ['mcp', 'vault-fs']\n\n"+
			"[mcp.vault.env]\nCANONICAL_VAULT_PATH = '"+vault+"'\n\n"+
			"[recipes.mcp-gateway]\nenabled = true\n\n"+
			"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:12999'\nruntime = 'container'\n")
		if err := os.WriteFile(filepath.Join(home, "VERSION"), []byte("0.32.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		regDir := filepath.Join(home, "metamcp")
		if err := os.MkdirAll(regDir, 0o755); err != nil {
			t.Fatal(err)
		}
		reg := map[string]any{
			"version": 1,
			"projects": map[string]any{
				root: map[string]any{
					"slug":              "project-a",
					"needs_managed_cli": true,
					"mounts":            []map[string]string{{"source": vault, "target": vault, "mode": "rw"}},
				},
			},
		}
		raw, _ := json.Marshal(reg)
		if err := os.WriteFile(filepath.Join(regDir, "mounts.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}

		d := New(root, home)
		d.checkGatewayMounts()
		if len(d.Checks) != 1 || d.Checks[0].Severity != WARN || d.Checks[0].Name != "gateway-mounts" {
			t.Fatalf("checks = %+v, want WARN gateway-mounts for missing docker-compose.yml", d.Checks)
		}
		if !containsSubstr(d.Checks[0].Guidance, "ai-specs gateway up --recreate") {
			t.Fatalf("guidance = %q, want ai-specs gateway up --recreate", d.Checks[0].Guidance)
		}
	})

	t.Run("unreadable docker-compose.yml directory returns ERROR", func(t *testing.T) {
		home := t.TempDir()
		root := t.TempDir()
		writeManifest(t, root, managedManifestFor("http://127.0.0.1:12999")+"runtime = 'container'\n")
		if err := os.MkdirAll(filepath.Join(home, "metamcp", "docker-compose.yml"), 0o755); err != nil {
			t.Fatal(err)
		}

		d := New(root, home)
		d.checkGatewayMounts()
		if len(d.Checks) != 1 || d.Checks[0].Severity != ERROR || d.Checks[0].Name != "gateway-mounts" {
			t.Fatalf("checks = %+v, want ERROR gateway-mounts when docker-compose.yml is unreadable", d.Checks)
		}
	})

	t.Run("YAML merge key under services.app returns ERROR", func(t *testing.T) {
		home := t.TempDir()
		root := t.TempDir()
		writeManifest(t, root, managedManifestFor("http://127.0.0.1:12999")+"runtime = 'container'\n")
		if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o755); err != nil {
			t.Fatal(err)
		}
		compose := "x-common: &common\n  volumes:\n    - /a:/b:rw\nservices:\n  app:\n    <<: *common\n"
		if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}

		d := New(root, home)
		d.checkGatewayMounts()
		if len(d.Checks) != 1 || d.Checks[0].Severity != ERROR || d.Checks[0].Name != "gateway-mounts" {
			t.Fatalf("checks = %+v, want ERROR gateway-mounts for YAML merge key", d.Checks)
		}
	})

	t.Run("dollar variable interpolation in docker-compose.yml returns ERROR", func(t *testing.T) {
		home := t.TempDir()
		root := t.TempDir()
		writeManifest(t, root, managedManifestFor("http://127.0.0.1:12999")+"runtime = 'container'\n")
		if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o755); err != nil {
			t.Fatal(err)
		}
		compose := "services:\n  app:\n    volumes:\n      - ${HOME}/vault:/vault:ro\n"
		if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}

		d := New(root, home)
		d.checkGatewayMounts()
		if len(d.Checks) != 1 || d.Checks[0].Severity != ERROR || d.Checks[0].Name != "gateway-mounts" {
			t.Fatalf("checks = %+v, want ERROR gateway-mounts for dollar variable interpolation", d.Checks)
		}
	})

	t.Run("uniformly indented root docker-compose.yml returns OK", func(t *testing.T) {
		home := t.TempDir()
		root := t.TempDir()
		vault := filepath.Join(t.TempDir(), "vault-a")
		if err := os.MkdirAll(vault, 0o755); err != nil {
			t.Fatal(err)
		}
		writeManifest(t, root, "[project]\nname = 'Project A'\n\n"+
			"[mcp.vault]\ncommand = 'ai-specs'\nargs = ['mcp', 'vault-fs']\n\n"+
			"[mcp.vault.env]\nCANONICAL_VAULT_PATH = '"+vault+"'\n\n"+
			"[recipes.mcp-gateway]\nenabled = true\n\n"+
			"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:12999'\nruntime = 'container'\n")
		if err := os.WriteFile(filepath.Join(home, "VERSION"), []byte("0.32.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mounts, _, err := sync.GatewayProjectMounts(root, home)
		if err != nil || len(mounts) == 0 {
			t.Fatalf("GatewayProjectMounts: %v, %v", mounts, err)
		}
		cliPath := mounts[0].Source
		if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o755); err != nil {
			t.Fatal(err)
		}
		compose := "---\n" +
			"  x-meta:\n" +
			"    services:\n" +
			"      app:\n" +
			"        volumes:\n" +
			"          - /decoy:/decoy:ro\n" +
			"  services:\n" +
			"    app:\n" +
			"      volumes:\n" +
			"        - " + cliPath + ":/usr/local/bin/ai-specs:ro\n" +
			"        - " + vault + ":" + vault + ":rw\n" +
			"        - /a:/b:ro\n"
		if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}

		d := New(root, home)
		d.checkGatewayMounts()
		if len(d.Checks) != 1 || d.Checks[0].Severity != OK || d.Checks[0].Name != "gateway-mounts" {
			t.Fatalf("checks = %+v, want OK gateway-mounts for indented root compose", d.Checks)
		}
	})

	t.Run("non-empty docker-compose.yml without services.app returns ERROR", func(t *testing.T) {
		home := t.TempDir()
		root := t.TempDir()
		writeManifest(t, root, managedManifestFor("http://127.0.0.1:12999")+"runtime = 'container'\n")
		if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o755); err != nil {
			t.Fatal(err)
		}
		compose := "services:\n  postgres:\n    image: postgres:16-alpine\n"
		if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}

		d := New(root, home)
		d.checkGatewayMounts()
		if len(d.Checks) != 1 || d.Checks[0].Severity != ERROR || d.Checks[0].Name != "gateway-mounts" {
			t.Fatalf("checks = %+v, want ERROR gateway-mounts when compose lacks services.app", d.Checks)
		}
		if !containsSubstr(d.Checks[0].Guidance, "ai-specs gateway up --recreate") {
			t.Fatalf("guidance = %q, want ai-specs gateway up --recreate", d.Checks[0].Guidance)
		}
	})
}

func TestGatewayMountsDoctorNegativeModes(t *testing.T) {
	cases := []struct {
		name     string
		manifest string
	}{
		{"runtime local", managedManifestFor("http://127.0.0.1:12999") + "runtime = 'local'\n"},
		{"runtime remote", managedManifestFor("http://127.0.0.1:12999") + "runtime = 'remote'\n"},
		{"mode endpoint", "[project]\nname = 'My App'\n\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = 'endpoint'\nprovider = 'composio'\n"},
		{"no mcp-gateway", "[project]\nname = 'My App'\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o755); err != nil {
				t.Fatal(err)
			}
			// Seed colliding compose/registry that should be ignored outside container managed mode.
			if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"),
				[]byte("services:\n  app:\n    volumes:\n      - /a:/x:rw\n      - /b:/x:rw\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			writeManifest(t, root, tc.manifest)
			d := New(root, home)
			d.checkGatewayMounts()
			if len(d.Checks) != 0 {
				t.Fatalf("expected no gateway-mounts checks for %s, got %+v", tc.name, d.Checks)
			}
		})
	}
}

func containsSubstr(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && func() bool {
		for i := 0; i <= len(s)-len(sub); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	}())
}
