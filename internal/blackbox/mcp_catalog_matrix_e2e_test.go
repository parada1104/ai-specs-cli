package blackbox

// End-to-end dynamic catalog-driven MCP matrix tests running the real `ai-specs`
// binary against real git repositories and linked worktrees for every
// [[provides.mcp]] entry discovered from catalog/recipes/*/recipe.toml:
//   - Direct mode: `ai-specs sync`, all 8 runtimes, `ai-specs doctor` (0 ERROR),
//     and offline `ai-specs sync --worktree-bootstrap` (zero-dirty, exact shape).
//   - Managed MetaMCP mode: isolated in-process fake MetaMCP HTTP server (never
//     touches live MetaMCP/DB), legacy STDIO -> STREAMABLE_HTTP upgrade for HTTP
//     DCR servers, static-OAuth bypass for jinna, stdio registration for
//     playwright (local) and vault-canonical (local), and offline
//     `ai-specs sync --worktree-bootstrap` against a dead gateway URL (zero raw
//     leaks, zero network/Docker calls, zero-dirty).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

type e2eCatalogMCP struct {
	recipeID string
	mcpID    string
	key      string
	kind     string // "http-dcr", "static-oauth", "vault-fs", "playwright"
	cfgTOML  string
	wantURL  string
}

var e2eCatalogMatrix = map[string]struct {
	kind    string
	cfgTOML string
	wantURL string
}{
	"playwright-ui-flow/playwright": {
		kind:    "playwright",
		cfgTOML: "mcp = true\n",
	},
	"tracker-flow/trello": {
		kind:    "http-dcr",
		cfgTOML: "provider = 'trello'\nboard_id = 'BTfTuT6W'\n",
		wantURL: "https://mcp.trello.com/v1",
	},
	"tracker-flow/linear": {
		kind:    "http-dcr",
		cfgTOML: "provider = 'linear'\nteam_key = 'ENG'\n",
		wantURL: "https://mcp.linear.app/mcp",
	},
	"tracker-flow/jinna": {
		kind:    "static-oauth",
		cfgTOML: "provider = 'jinna'\n",
		wantURL: "${OPENPROJECT_BASE_URL}/mcp",
	},
	"tracker-flow/jira": {
		kind:    "http-dcr",
		cfgTOML: "provider = 'jira'\nproject_key = 'PROJ'\n",
		wantURL: "https://mcp.atlassian.com/v2/mcp",
	},
	"vault-canonical-store/vault-canonical": {
		kind: "vault-fs",
	},
	"vcs-flow/bitbucket": {
		kind:    "http-dcr",
		cfgTOML: "provider = 'bitbucket'\n",
		wantURL: "https://mcp.atlassian.com/v2/mcp",
	},
}

var e2eAllAgents = []string{"claude", "cursor", "opencode", "codex", "gemini", "pi", "omp", "antigravity"}

var e2eAgentMCPFile = map[string]struct {
	path string
	key  string
}{
	"claude":      {".mcp.json", "mcpServers"},
	"cursor":      {".cursor/mcp.json", "mcpServers"},
	"opencode":    {"opencode.json", "mcp"},
	"codex":       {".codex/config.toml", "mcp_servers"},
	"gemini":      {".gemini/settings.json", "mcpServers"},
	"pi":          {".pi/mcp.json", "mcpServers"},
	"omp":         {".omp/mcp.json", "mcpServers"},
	"antigravity": {".agents/plugins/ai-specs/mcp_config.json", "mcpServers"},
}

func discoverE2ECatalogMCPs(t *testing.T) []e2eCatalogMCP {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(repoRoot, "catalog", "recipes", "*", "recipe.toml"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(matches)
	var out []e2eCatalogMCP
	seen := map[string]bool{}
	for _, p := range matches {
		recipeID := filepath.Base(filepath.Dir(p))
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := toml.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		provides, ok := doc.Table("provides")
		if !ok || provides == nil {
			continue
		}
		mcps, ok := provides.Tables("mcp")
		if !ok {
			continue
		}
		for _, tbl := range mcps {
			if tbl == nil {
				continue
			}
			id, _ := tbl.String("id")
			key := recipeID + "/" + id
			seen[key] = true
			spec, ok := e2eCatalogMatrix[key]
			if !ok {
				t.Fatalf("catalog MCP %q missing from e2eCatalogMatrix; add matrix coverage", key)
			}
			out = append(out, e2eCatalogMCP{
				recipeID: recipeID,
				mcpID:    id,
				key:      key,
				kind:     spec.kind,
				cfgTOML:  spec.cfgTOML,
				wantURL:  spec.wantURL,
			})
		}
	}
	for k := range e2eCatalogMatrix {
		if !seen[k] {
			t.Fatalf("stale e2eCatalogMatrix entry %q not found in catalog/recipes", k)
		}
	}
	return out
}

type e2eFakeMetaMCP struct {
	mu         sync.Mutex
	srv        *httptest.Server
	servers    []map[string]any
	namespaces []map[string]any
	endpoints  []map[string]any
	updates    []map[string]any
	creates    []map[string]any
	n          atomic.Int32
}

func newE2EFakeMetaMCP(t *testing.T) *e2eFakeMetaMCP {
	t.Helper()
	f := &e2eFakeMetaMCP{}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *e2eFakeMetaMCP) uuid(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, f.n.Add(1))
}

func (f *e2eFakeMetaMCP) reply(w http.ResponseWriter, data any) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"result": map[string]any{
			"data": map[string]any{"success": true, "data": data},
		},
	})
}

func (f *e2eFakeMetaMCP) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/api/auth/sign-in/email" {
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "ok", Path: "/"})
		_, _ = w.Write([]byte(`{"user":{"email":"admin@example.test"}}`))
		return
	}
	proc, ok := strings.CutPrefix(r.URL.Path, "/trpc/frontend/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if c, err := r.Cookie("session"); err != nil || c.Value != "ok" {
		http.Error(w, `{"error":{"message":"UNAUTHORIZED"}}`, http.StatusUnauthorized)
		return
	}
	in := map[string]any{}
	if r.Method == http.MethodGet {
		_ = json.Unmarshal([]byte(r.URL.Query().Get("input")), &in)
	} else {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &in)
	}
	switch proc {
	case "frontend.mcpServers.list":
		f.reply(w, f.servers)
	case "frontend.mcpServers.create":
		row := map[string]any{"uuid": f.uuid("srv"), "args": []any{}, "env": map[string]any{}, "headers": map[string]any{}}
		for k, v := range in {
			row[k] = v
		}
		f.servers = append(f.servers, row)
		f.creates = append(f.creates, in)
		f.reply(w, row)
	case "frontend.mcpServers.update":
		f.updates = append(f.updates, in)
		for _, s := range f.servers {
			if s["uuid"] == in["uuid"] {
				for k, v := range in {
					s[k] = v
				}
				if in["type"] == "STREAMABLE_HTTP" {
					delete(s, "command")
				}
				f.reply(w, s)
				return
			}
		}
		http.Error(w, `{"result":{"data":{"success":false,"message":"not found"}}}`, http.StatusOK)
	case "frontend.mcpServers.delete":
		f.reply(w, nil)
	case "frontend.namespaces.list":
		rows := []map[string]any{}
		for _, ns := range f.namespaces {
			rows = append(rows, map[string]any{"uuid": ns["uuid"], "name": ns["name"]})
		}
		f.reply(w, rows)
	case "frontend.namespaces.get":
		for _, ns := range f.namespaces {
			if ns["uuid"] == in["uuid"] {
				srvs := []map[string]any{}
				for _, u := range ns["servers"].([]string) {
					srvs = append(srvs, map[string]any{"uuid": u})
				}
				f.reply(w, map[string]any{"uuid": ns["uuid"], "name": ns["name"], "servers": srvs})
				return
			}
		}
		f.reply(w, nil)
	case "frontend.namespaces.create":
		members := []string{}
		if list, ok := in["mcpServerUuids"].([]any); ok {
			for _, u := range list {
				members = append(members, u.(string))
			}
		}
		row := map[string]any{"uuid": f.uuid("ns"), "name": in["name"], "servers": members}
		f.namespaces = append(f.namespaces, row)
		f.reply(w, map[string]any{"uuid": row["uuid"], "name": row["name"]})
	case "frontend.namespaces.update":
		for _, ns := range f.namespaces {
			if ns["uuid"] == in["uuid"] {
				members := []string{}
				if list, ok := in["mcpServerUuids"].([]any); ok {
					for _, u := range list {
						members = append(members, u.(string))
					}
				}
				ns["servers"] = members
				f.reply(w, map[string]any{"uuid": ns["uuid"], "name": ns["name"]})
				return
			}
		}
		f.reply(w, nil)
	case "frontend.endpoints.list":
		f.reply(w, f.endpoints)
	case "frontend.endpoints.create":
		row := map[string]any{"uuid": f.uuid("ep"), "name": in["name"], "namespace_uuid": in["namespaceUuid"]}
		f.endpoints = append(f.endpoints, row)
		f.reply(w, row)
	case "frontend.endpoints.update":
		f.reply(w, nil)
	default:
		http.NotFound(w, r)
	}
}

func (f *e2eFakeMetaMCP) findServer(name string) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.servers {
		if s["name"] == name {
			return s
		}
	}
	return nil
}

func setupMatrixRepo(t *testing.T, home string, entry e2eCatalogMCP, extraTOML string, extraEnv []string) (string, string) {
	t.Helper()
	base := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(base); err == nil {
		base = resolved
	}
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	wbGit(t, repo, "init", "-b", "development")

	var agentsQuoted []string
	for _, a := range e2eAllAgents {
		agentsQuoted = append(agentsQuoted, `"`+a+`"`)
	}
	manifest := fmt.Sprintf(`[project]
name = "e2e-matrix"

[agents]
enabled = [%s]

[recipes.%s]
enabled = true
`, strings.Join(agentsQuoted, ", "), entry.recipeID)
	if entry.cfgTOML != "" {
		manifest += fmt.Sprintf("\n[recipes.%s.config]\n%s", entry.recipeID, entry.cfgTOML)
	}
	manifest += "\n" + extraTOML + "\n"
	if err := os.WriteFile(filepath.Join(repo, "ai-specs", "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	gitignore := `.claude/
.cursor/
.opencode/
opencode.json
.pi/
.omp/
.codex/
.gemini/
.agents/plugins/ai-specs/
.github/copilot-instructions.md
CLAUDE.md
GEMINI.md
.mcp.json
.worktrees/
ai-specs.env
.env
`
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(gitignore), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("# e2e-matrix\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(extraEnv) > 0 {
		if err := os.WriteFile(filepath.Join(repo, "ai-specs.env"), []byte(strings.Join(extraEnv, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return base, repo
}

func runMatrixCLI(t *testing.T, home, dir string, env []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Dir = dir
	cmd.Env = append([]string{
		"HOME=" + home,
		"AI_SPECS_HOME=" + home,
		"PATH=" + filepath.Join(home, "bin") + ":" + os.Getenv("PATH"),
	}, env...)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %v: %v", args, err)
		}
	}
	return code, out.String(), errOut.String()
}

func readServerNames(t *testing.T, repo, agent string) ([]string, bool) {
	t.Helper()
	spec := e2eAgentMCPFile[agent]
	path := filepath.Join(repo, filepath.FromSlash(spec.path))
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, false
	}
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if agent == "codex" {
		doc, err := toml.Parse(raw)
		if err != nil {
			t.Fatalf("parse codex TOML: %v\n%s", err, raw)
		}
		tbl, ok := doc.Table(spec.key)
		if !ok || tbl == nil {
			return nil, true
		}
		keys := tbl.Keys()
		sort.Strings(keys)
		return keys, true
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse %s JSON: %v\n%s", path, err, raw)
	}
	m, _ := doc[spec.key].(map[string]any)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys, true
}

func TestE2ECatalogMCPMatrixDirect(t *testing.T) {
	entries := discoverE2ECatalogMCPs(t)
	for _, entry := range entries {
		t.Run(entry.key, func(t *testing.T) {
			home := setupWBHome(t)
			// Stub direnv, npx, and ai-specs so doctor and local commands stay isolated.
			vaultDir := t.TempDir()
			extraEnv := []string{
				"CANONICAL_VAULT_PATH=" + vaultDir,
				"OPENPROJECT_BASE_URL=https://op.example",
				"OPENPROJECT_OAUTH_CLIENT_ID=cid-test",
				"OPENPROJECT_OAUTH_CLIENT_SECRET=csec-test",
			}
			base, repo := setupMatrixRepo(t, home, entry, "", extraEnv)
			if code, out, errOut := runMatrixCLI(t, home, repo, nil, "sync"); code != 0 {
				t.Fatalf("sync failed (rc=%d):\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
			}
			// Verify expected direct MCP presence/omission per runtime before comparing bootstrap parity.
			for _, agent := range e2eAllAgents {
				keys, exists := readServerNames(t, repo, agent)
				switch entry.kind {
				case "http-dcr", "playwright":
					if !exists || !slices.Equal(keys, []string{entry.mcpID}) {
						t.Fatalf("direct %s servers = %v (exists=%v), want [%s]", agent, keys, exists, entry.mcpID)
					}
				case "vault-fs":
					if agent == "antigravity" {
						if exists && len(keys) != 0 {
							t.Fatalf("direct antigravity must omit %s, got %v", entry.mcpID, keys)
						}
					} else if !exists || !slices.Equal(keys, []string{entry.mcpID}) {
						t.Fatalf("direct %s servers = %v (exists=%v), want [%s]", agent, keys, exists, entry.mcpID)
					}
				case "static-oauth":
					if agent == "claude" || agent == "codex" || agent == "pi" || agent == "antigravity" {
						if exists && len(keys) != 0 {
							t.Fatalf("direct %s must omit static-OAuth %s, got %v", agent, entry.mcpID, keys)
						}
					} else if !exists || !slices.Equal(keys, []string{entry.mcpID}) {
						t.Fatalf("direct %s servers = %v (exists=%v), want [%s]", agent, keys, exists, entry.mcpID)
					}
				}
			}

			// Record primary MCP file bytes for parity check against offline worktree-bootstrap.
			primaryFiles := map[string][]byte{}
			for _, agent := range e2eAllAgents {
				p := filepath.Join(repo, filepath.FromSlash(e2eAgentMCPFile[agent].path))
				if raw, err := os.ReadFile(p); err == nil {
					primaryFiles[agent] = raw
				}
			}

			// Verify doctor reports 0 ERROR.
			if code, out, errOut := runMatrixCLI(t, home, repo, nil, "doctor"); code != 0 || strings.Contains(out, "[ERROR]") {
				t.Fatalf("doctor reported error (rc=%d):\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
			}

			// Create linked worktree and run offline bootstrap.
			wbGit(t, repo, "add", ".")
			wbGit(t, repo, "commit", "-m", "initial")
			wt := filepath.Join(base, "wt-direct")
			wbGit(t, repo, "worktree", "add", wt, "-b", "feat/direct", "development")

			if code, out, errOut := runMatrixCLI(t, home, wt, nil, "sync", "--worktree-bootstrap", "--root", wt); code != 0 {
				t.Fatalf("worktree-bootstrap failed (rc=%d):\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
			}
			assertZeroDirty(t, wt)

			for _, agent := range e2eAllAgents {
				p := filepath.Join(wt, filepath.FromSlash(e2eAgentMCPFile[agent].path))
				got, err := os.ReadFile(p)
				want, hadPrimary := primaryFiles[agent]
				if hadPrimary && err != nil {
					t.Fatalf("%s: bootstrap missing %s (primary had it)", agent, e2eAgentMCPFile[agent].path)
				}
				if !hadPrimary && err == nil {
					t.Fatalf("%s: bootstrap wrote unexpected %s:\n%s", agent, e2eAgentMCPFile[agent].path, got)
				}
				if hadPrimary && string(got) != string(want) {
					t.Fatalf("%s: bootstrap shape differs from primary:\ngot:\n%s\nwant:\n%s", agent, got, want)
				}
			}
		})
	}
}

func TestE2ECatalogMCPMatrixManagedMetaMCPAndOfflineBootstrap(t *testing.T) {
	entries := discoverE2ECatalogMCPs(t)
	for _, entry := range entries {
		t.Run(entry.key, func(t *testing.T) {
			home := setupWBHome(t)
			binDir := filepath.Join(home, "bin")
			for _, tool := range []string{"npx", "ai-specs"} {
				if err := os.WriteFile(filepath.Join(binDir, tool), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			fake := newE2EFakeMetaMCP(t)
			const slug = "e2e-matrix"
			srvName := slug + "-" + entry.mcpID
			if entry.kind == "http-dcr" {
				// Seed a legacy STDIO entry to prove live sync upgrades it to STREAMABLE_HTTP.
				fake.servers = append(fake.servers, map[string]any{
					"uuid":        fake.uuid("srv"),
					"name":        srvName,
					"description": "ai-specs mcp-gateway: scope=project project=" + slug,
					"type":        "STDIO",
					"command":     "npx",
					"args":        []any{"-y", "legacy-mcp"},
					"env":         map[string]any{},
					"headers":     map[string]any{},
				})
			}

			runtimeName := "container"
			if entry.kind == "playwright" || entry.kind == "vault-fs" {
				runtimeName = "local"
			}
			gwTOML := fmt.Sprintf(`[recipes.mcp-gateway]
enabled = true

[recipes.mcp-gateway.config]
mode = "managed"
provider = "metamcp"
runtime = "%s"
url = "%s"
auth_env = "GW_KEY"
`, runtimeName, fake.srv.URL)
			vaultDir := t.TempDir()
			extraEnv := []string{
				"METAMCP_ADMIN_EMAIL=admin@example.test",
				"METAMCP_ADMIN_PASSWORD=s3cret",
				"GW_KEY=sk_mt_test",
				"CANONICAL_VAULT_PATH=" + vaultDir,
				"OPENPROJECT_BASE_URL=https://op.example",
				"OPENPROJECT_OAUTH_CLIENT_ID=cid-test",
				"OPENPROJECT_OAUTH_CLIENT_SECRET=csec-test",
			}
			base, repo := setupMatrixRepo(t, home, entry, gwTOML, extraEnv)
			if code, out, errOut := runMatrixCLI(t, home, repo, nil, "sync"); code != 0 {
				t.Fatalf("managed sync failed (rc=%d):\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
			}

			switch entry.kind {
			case "http-dcr":
				got := fake.findServer(srvName)
				if got == nil || got["type"] != "STREAMABLE_HTTP" || got["url"] != entry.wantURL {
					t.Fatalf("expected upgraded STREAMABLE_HTTP server %s at %s, got %+v", srvName, entry.wantURL, got)
				}
				if _, hasCmd := got["command"]; hasCmd {
					t.Fatalf("upgraded HTTP server must not keep command: %+v", got)
				}
			case "static-oauth":
				if got := fake.findServer(srvName); got != nil {
					t.Fatalf("static-OAuth %s must bypass MetaMCP, got %+v", srvName, got)
				}
			case "vault-fs":
				got := fake.findServer(srvName)
				if got == nil || got["type"] != "STDIO" || got["command"] != "ai-specs" {
					t.Fatalf("vault-fs server = %+v", got)
				}
			case "playwright":
				got := fake.findServer(srvName)
				if got == nil || got["type"] != "STDIO" || got["command"] != "npx" {
					t.Fatalf("playwright server = %+v", got)
				}
			}

			checkAgentKeys := func(dir, phase string) {
				t.Helper()
				for _, agent := range e2eAllAgents {
					keys, exists := readServerNames(t, dir, agent)
					if agent == "antigravity" {
						// gateway carries x-api-key=${GW_KEY}, jinna is static-OAuth; both omitted cleanly.
						if exists && len(keys) != 0 {
							t.Fatalf("[%s] antigravity leaked servers: %v", phase, keys)
						}
						continue
					}
					want := []string{"gateway"}
					if entry.kind == "static-oauth" && (agent == "cursor" || agent == "opencode" || agent == "omp" || agent == "gemini") {
						want = []string{"gateway", "jinna"}
					}
					if !slices.Equal(keys, want) {
						t.Fatalf("[%s] %s servers = %v, want %v", phase, agent, keys, want)
					}
				}
			}
			checkAgentKeys(repo, "managed-sync")

			// Offline worktree bootstrap against a dead gateway URL (no network/Docker).
			dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Errorf("unexpected network call during offline bootstrap: %s %s", r.Method, r.URL.Path)
			}))
			deadURL := dead.URL
			dead.Close()

			manifestPath := filepath.Join(repo, "ai-specs", "ai-specs.toml")
			raw, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			patched := strings.ReplaceAll(string(raw), fake.srv.URL, deadURL)
			if err := os.WriteFile(manifestPath, []byte(patched), 0o644); err != nil {
				t.Fatal(err)
			}
			wbGit(t, repo, "add", ".")
			wbGit(t, repo, "commit", "-m", "managed-dead-url")
			wt := filepath.Join(base, "wt-managed")
			wbGit(t, repo, "worktree", "add", wt, "-b", "feat/managed", "development")

			// Use PATH with no docker binary to prove Docker is never invoked.
			noDockerHome := setupWBHome(t)
			if code, out, errOut := runMatrixCLI(t, noDockerHome, wt, nil, "sync", "--worktree-bootstrap", "--root", wt); code != 0 {
				t.Fatalf("offline managed worktree-bootstrap failed (rc=%d):\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
			}
			assertZeroDirty(t, wt)
			checkAgentKeys(wt, "offline-bootstrap")
		})
	}
}
