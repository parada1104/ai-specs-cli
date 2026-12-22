package sync

// Dynamic catalog-driven MCP matrix test suite covering BOTH:
//   1. Direct mode across all 8 supported agent runtimes (claude, cursor,
//      opencode, codex, gemini, pi, omp, antigravity).
//   2. Managed MetaMCP gateway mode (isolated in-process fake MetaMCP server,
//      never mutating any live container or DB), including legacy STDIO ->
//      STREAMABLE_HTTP upgrades, static-OAuth bypass, stdio vault-fs mount
//      semantics, playwright container suppression vs local/remote registration,
//      and offline worktree-bootstrap shape.
//
// Discovers every [[provides.mcp]] entry directly from catalog/recipes/*/recipe.toml
// at test time and fails immediately if a new catalog MCP lacks a matrix entry or
// if the matrix carries a stale key.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

type discoveredCatalogMCP struct {
	recipeID   string
	mcpID      string
	key        string // "<recipeID>/<mcpID>"
	whenConfig map[string]string
	mcpType    string
	url        string
	command    string
	args       []string
	hasOAuth   bool
}

type catalogMCPKind int

const (
	catalogMCPHTTPDCR catalogMCPKind = iota
	catalogMCPStaticOAuth
	catalogMCPVaultFS
	catalogMCPPlaywright
)

type catalogMCPExpectation struct {
	kind                 catalogMCPKind
	extraRecipeConfigTOM string
	wantURL              string
	wantCommand          string
	wantArgs             []string
	wantAntigravity      bool // rendered in direct mode on antigravity
	wantAntigravityWarn  string
	// For HTTP DCR servers, MetaMCP registers STREAMABLE_HTTP with wantURL.
	// For static-OAuth servers, MetaMCP skips registration and renders directly.
	// For vault-fs, MetaMCP registers STDIO with resolved CANONICAL_VAULT_PATH.
	// For playwright, container ignores it; local & remote register STDIO.
}

var catalogMCPMatrix = map[string]catalogMCPExpectation{
	"playwright-ui-flow/playwright": {
		kind:                 catalogMCPPlaywright,
		extraRecipeConfigTOM: "mcp = true\n",
		wantCommand:          "npx",
		wantArgs:             []string{"-y", "@playwright/mcp@0.0.88", "--browser", "chromium", "--headless"},
		wantAntigravity:      true,
	},
	"tracker-flow/trello": {
		kind:                 catalogMCPHTTPDCR,
		extraRecipeConfigTOM: "provider = 'trello'\n",
		wantURL:              "https://mcp.trello.com/v1",
		wantAntigravity:      true,
	},
	"tracker-flow/linear": {
		kind:                 catalogMCPHTTPDCR,
		extraRecipeConfigTOM: "provider = 'linear'\n",
		wantURL:              "https://mcp.linear.app/mcp",
		wantAntigravity:      true,
	},
	"tracker-flow/jinna": {
		kind:                 catalogMCPStaticOAuth,
		extraRecipeConfigTOM: "provider = 'jinna'\n",
		wantURL:              "${OPENPROJECT_BASE_URL}/mcp",
		wantAntigravity:      false,
		wantAntigravityWarn:  "jinna",
	},
	"tracker-flow/jira": {
		kind:                 catalogMCPHTTPDCR,
		extraRecipeConfigTOM: "provider = 'jira'\n",
		wantURL:              "https://mcp.atlassian.com/v2/mcp",
		wantAntigravity:      true,
	},
	"vault-canonical-store/vault-canonical": {
		kind:                catalogMCPVaultFS,
		wantCommand:         "ai-specs",
		wantArgs:            []string{"mcp", "vault-fs"},
		wantAntigravity:     false,
		wantAntigravityWarn: "env-var reference",
	},
	"vcs-flow/bitbucket": {
		kind:                 catalogMCPHTTPDCR,
		extraRecipeConfigTOM: "provider = 'bitbucket'\n",
		wantURL:              "https://mcp.atlassian.com/v2/mcp",
		wantAntigravity:      true,
	},
}

var matrixAgents = []string{
	"claude",
	"cursor",
	"opencode",
	"codex",
	"gemini",
	"pi",
	"omp",
	"antigravity",
}

func matrixCatalogDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "catalog", "recipes"))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func discoverAllCatalogMCPs(t *testing.T) []discoveredCatalogMCP {
	t.Helper()
	catalogDir := matrixCatalogDir(t)
	matches, err := filepath.Glob(filepath.Join(catalogDir, "*", "recipe.toml"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(matches)
	var out []discoveredCatalogMCP
	for _, path := range matches {
		recipeID := filepath.Base(filepath.Dir(path))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		doc, err := toml.Parse(raw)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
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
			typ, _ := tbl.String("type")
			urlVal, _ := tbl.String("url")
			cmd, _ := tbl.String("command")
			var args []string
			if rawArgs, ok := tbl.Get("args"); ok {
				if list, ok := rawArgs.([]any); ok {
					for _, a := range list {
						if s, ok := a.(string); ok {
							args = append(args, s)
						}
					}
				}
			}
			when := map[string]string{}
			if wt, ok := tbl.Table("when_config"); ok && wt != nil {
				for _, k := range wt.Keys() {
					if s, ok := wt.String(k); ok {
						when[k] = s
					}
				}
			}
			_, hasOAuth := tbl.Table("oauth")
			out = append(out, discoveredCatalogMCP{
				recipeID:   recipeID,
				mcpID:      id,
				key:        recipeID + "/" + id,
				whenConfig: when,
				mcpType:    typ,
				url:        urlVal,
				command:    cmd,
				args:       args,
				hasOAuth:   hasOAuth,
			})
		}
	}
	if len(out) == 0 {
		t.Fatal("discovered zero [[provides.mcp]] entries under catalog/recipes")
	}
	return out
}

func assertMatrixCoversCatalog(t *testing.T, discovered []discoveredCatalogMCP) {
	t.Helper()
	seen := make(map[string]bool, len(discovered))
	for _, entry := range discovered {
		seen[entry.key] = true
		if _, ok := catalogMCPMatrix[entry.key]; !ok {
			t.Fatalf("catalog MCP %q discovered in catalog/recipes/%s/recipe.toml is missing from catalogMCPMatrix; add matrix coverage", entry.key, entry.recipeID)
		}
	}
	for key := range catalogMCPMatrix {
		if !seen[key] {
			t.Fatalf("catalogMCPMatrix entry %q no longer exists in catalog/recipes/*/recipe.toml; remove stale entry", key)
		}
	}
}

func buildMatrixManifest(entry discoveredCatalogMCP, exp catalogMCPExpectation, extraTOML string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[project]\nname = 'Matrix App'\n\n[agents]\nenabled = [%s]\n", quotedJoin(matrixAgents))
	fmt.Fprintf(&b, "\n[recipes.%s]\nenabled = true\n", entry.recipeID)
	if exp.extraRecipeConfigTOM != "" {
		fmt.Fprintf(&b, "\n[recipes.%s.config]\n%s", entry.recipeID, exp.extraRecipeConfigTOM)
	}
	b.WriteString(extraTOML)
	return b.String()
}

func quotedJoin(items []string) string {
	out := make([]string, len(items))
	for i, s := range items {
		out[i] = `"` + s + `"`
	}
	return strings.Join(out, ", ")
}

func parseRenderedJSONServers(t *testing.T, path, key string) (map[string]any, map[string]any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("invalid JSON in %s: %v\n%s", path, err, raw)
	}
	servers, _ := doc[key].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	return doc, servers
}

func parseRenderedTOMLServers(t *testing.T, path, key string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	doc, err := toml.Parse(raw)
	if err != nil {
		t.Fatalf("invalid TOML in %s: %v\n%s", path, err, raw)
	}
	tbl, ok := doc.Table(key)
	if !ok || tbl == nil {
		return map[string]any{}
	}
	out := map[string]any{}
	for _, k := range tbl.Keys() {
		if sub, ok := tbl.Table(k); ok && sub != nil {
			out[k] = sub.Any()
		}
	}
	return out
}

func buildEffectiveRecipeMCP(t *testing.T, manifestPath string, stderr *bytes.Buffer) (*toml.Table, *mcpObj) {
	t.Helper()
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := toml.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	enabled := loadMaterializeRecipes(manifest)
	var ids []string
	for _, r := range enabled {
		if r.Enabled {
			ids = append(ids, r.ID)
		}
	}
	manifestMCP := mcpReadServers(manifest)
	mcpIDs, effectiveManifestMCP := playwrightMCPInputs(ids, manifest, manifestMCP, stderr)
	home := t.TempDir()
	merged, err := BuildRecipeMCPFor(matrixCatalogDir(t), mcpIDs, manifest, effectiveManifestMCP, &home, stderr)
	if err != nil {
		t.Fatalf("BuildRecipeMCPFor: %v", err)
	}
	return manifest, merged
}

func writeRecipeMCPFile(t *testing.T, dir string, merged *mcpObj) string {
	t.Helper()
	encoded, err := mcpJSONDumpsIndent2(merged)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "recipe-mcp.json")
	if err := os.WriteFile(path, []byte(encoded+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func renderAgentMCP(t *testing.T, root, manifestPath, recipeMCPPath, agent string) (string, map[string]any, string) {
	t.Helper()
	plat := agentPlatformMatrix[agent]
	target := filepath.Join(root, filepath.FromSlash(plat.mcpConfigPath))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	opts := RenderMCPOptions{RecipeMCPPath: recipeMCPPath}
	if rc := RenderMCPFile(manifestPath, agent, target, plat.mcpKey, opts, &out, &errBuf); rc != 0 {
		t.Fatalf("RenderMCPFile(%s) rc=%d stderr=%s", agent, rc, errBuf.String())
	}
	if _, statErr := os.Stat(target); os.IsNotExist(statErr) {
		return target, map[string]any{}, errBuf.String()
	}
	if agent == "codex" {
		return target, parseRenderedTOMLServers(t, target, plat.mcpKey), errBuf.String()
	}
	doc, servers := parseRenderedJSONServers(t, target, plat.mcpKey)
	if agent == "antigravity" {
		if _, hasVars := doc["variables"]; hasVars {
			t.Fatalf("antigravity mcp_config.json must not emit variables: %v", doc)
		}
	}
	return target, servers, errBuf.String()
}

func TestCatalogMCPMatrixDirectAndAllRuntimes(t *testing.T) {
	discovered := discoverAllCatalogMCPs(t)
	assertMatrixCoversCatalog(t, discovered)

	for _, entry := range discovered {
		exp := catalogMCPMatrix[entry.key]
		t.Run(entry.key, func(t *testing.T) {
			root := t.TempDir()
			manifestPath := filepath.Join(root, "ai-specs", "ai-specs.toml")
			if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(manifestPath, []byte(buildMatrixManifest(entry, exp, "")), 0o644); err != nil {
				t.Fatal(err)
			}
			var buildErr bytes.Buffer
			_, merged := buildEffectiveRecipeMCP(t, manifestPath, &buildErr)
			if !merged.has(entry.mcpID) {
				t.Fatalf("BuildRecipeMCPFor omitted %q (stderr=%s)", entry.mcpID, buildErr.String())
			}
			recipeMCPPath := writeRecipeMCPFile(t, t.TempDir(), merged)

			for _, agent := range matrixAgents {
				t.Run(agent, func(t *testing.T) {
					_, servers, stderr := renderAgentMCP(t, root, manifestPath, recipeMCPPath, agent)
					rawEntry, present := servers[entry.mcpID]
					switch exp.kind {
					case catalogMCPHTTPDCR:
						if !present {
							t.Fatalf("%s omitted HTTP DCR server %q; stderr=%s", agent, entry.mcpID, stderr)
						}
						cfg := rawEntry.(map[string]any)
						if got := cfg["url"]; got != exp.wantURL {
							t.Fatalf("%s url = %v, want %q", agent, got, exp.wantURL)
						}
						if agent == "antigravity" {
							if len(cfg) != 1 {
								t.Fatalf("antigravity %q must be strictly {url}, got %v", entry.mcpID, cfg)
							}
						}
					case catalogMCPPlaywright:
						if !present {
							t.Fatalf("%s omitted playwright; stderr=%s", agent, stderr)
						}
						cfg := rawEntry.(map[string]any)
						if agent == "opencode" {
							cmd, _ := cfg["command"].([]any)
							want := []any{"npx", "-y", "@playwright/mcp@0.0.88", "--browser", "chromium", "--headless"}
							if !reflect.DeepEqual(cmd, want) {
								t.Fatalf("opencode playwright command = %v, want %v", cmd, want)
							}
						} else {
							if cfg["command"] != exp.wantCommand {
								t.Fatalf("%s playwright command = %v, want %q", agent, cfg["command"], exp.wantCommand)
							}
							wantArgs := make([]any, len(exp.wantArgs))
							for i, a := range exp.wantArgs {
								wantArgs[i] = a
							}
							if !reflect.DeepEqual(cfg["args"], wantArgs) {
								t.Fatalf("%s playwright args = %v, want %v", agent, cfg["args"], wantArgs)
							}
						}
						if agent == "antigravity" {
							for k := range cfg {
								if k != "command" && k != "args" && k != "env" {
									t.Fatalf("antigravity playwright has unsupported key %q: %v", k, cfg)
								}
							}
						}
					case catalogMCPVaultFS:
						if agent == "antigravity" {
							if present {
								t.Fatalf("antigravity must skip env-ref server %q, got %v", entry.mcpID, rawEntry)
							}
							if !strings.Contains(stderr, entry.mcpID) || !strings.Contains(stderr, exp.wantAntigravityWarn) {
								t.Fatalf("antigravity stderr missing skip warning for %q: %q", entry.mcpID, stderr)
							}
							return
						}
						if !present {
							t.Fatalf("%s omitted %q; stderr=%s", agent, entry.mcpID, stderr)
						}
						cfg := rawEntry.(map[string]any)
						if agent == "opencode" {
							cmd, _ := cfg["command"].([]any)
							want := []any{"ai-specs", "mcp", "vault-fs"}
							if !reflect.DeepEqual(cmd, want) {
								t.Fatalf("opencode vault-canonical command = %v, want %v", cmd, want)
							}
						} else {
							if cfg["command"] != exp.wantCommand {
								t.Fatalf("%s vault-canonical command = %v, want %q", agent, cfg["command"], exp.wantCommand)
							}
							wantArgs := make([]any, len(exp.wantArgs))
							for i, a := range exp.wantArgs {
								wantArgs[i] = a
							}
							if !reflect.DeepEqual(cfg["args"], wantArgs) {
								t.Fatalf("%s vault-canonical args = %v, want %v", agent, cfg["args"], wantArgs)
							}
						}
					case catalogMCPStaticOAuth:
						if OmitsMCPOAuth(agent) {
							if present {
								t.Fatalf("%s must omit static-OAuth server %q, got %v", agent, entry.mcpID, rawEntry)
							}
							if !strings.Contains(stderr, entry.mcpID) {
								t.Fatalf("%s stderr missing OAuth skip warning for %q: %q", agent, entry.mcpID, stderr)
							}
							return
						}
						if !present {
							t.Fatalf("%s omitted static-OAuth server %q; stderr=%s", agent, entry.mcpID, stderr)
						}
						cfg := rawEntry.(map[string]any)
						switch agent {
						case "cursor":
							if _, ok := cfg["auth"].(map[string]any); !ok {
								t.Fatalf("cursor jinna missing auth block: %v", cfg)
							}
						case "opencode", "omp":
							if _, ok := cfg["oauth"].(map[string]any); !ok {
								t.Fatalf("%s jinna missing oauth block: %v", agent, cfg)
							}
						}
					}
				})
			}
		})
	}
}

func TestCatalogMCPMatrixManagedMetaMCP(t *testing.T) {
	discovered := discoverAllCatalogMCPs(t)
	assertMatrixCoversCatalog(t, discovered)

	for _, entry := range discovered {
		exp := catalogMCPMatrix[entry.key]
		t.Run(entry.key, func(t *testing.T) {
			fake := newFakeMetaMCP(t)
			t.Setenv("METAMCP_ADMIN_EMAIL", fakeAdminEmail)
			t.Setenv("METAMCP_ADMIN_PASSWORD", fakeAdminPassword)

			stubBin := t.TempDir()
			if err := os.WriteFile(filepath.Join(stubBin, "npx"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(stubBin, "ai-specs"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
				t.Fatal(err)
			}

			const slug = "matrix-app"
			srvName := slug + "-" + entry.mcpID
			ownerDesc := gatewayOwnerMarker(slug)

			writeCase := func(runtimeName string) (string, string) {
				root := t.TempDir()
				gwTOML := fmt.Sprintf("\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nruntime = '%s'\nurl = '%s'\nauth_env = 'GW_KEY'\n",
					runtimeName, fake.srv.URL)
				manifestPath := filepath.Join(root, "ai-specs", "ai-specs.toml")
				if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(manifestPath, []byte(buildMatrixManifest(entry, exp, gwTOML)), 0o644); err != nil {
					t.Fatal(err)
				}
				return root, manifestPath
			}

			switch exp.kind {
			case catalogMCPHTTPDCR:
				// 1) Legacy STDIO entry with the exact same name upgrades to STREAMABLE_HTTP.
				legacyUUID := fake.uuid("srv")
				fake.servers = append(fake.servers, map[string]any{
					"uuid":        legacyUUID,
					"name":        srvName,
					"description": ownerDesc,
					"type":        "STDIO",
					"command":     "npx",
					"args":        []any{"-y", "legacy-mcp"},
					"env":         map[string]any{"OLD": "1"},
					"headers":     map[string]any{},
				})
				root, manifestPath := writeCase("container")
				var buildErr, stdout, stderr bytes.Buffer
				manifest, merged := buildEffectiveRecipeMCP(t, manifestPath, &buildErr)
				handled, err := applyGatewayManaged(merged, manifest, root, t.TempDir(), &stdout, &stderr)
				if err != nil || !handled {
					t.Fatalf("applyGatewayManaged: handled=%v err=%v stderr=%s", handled, err, stderr.String())
				}
				if fake.count("frontend.mcpServers.update") != 1 || fake.count("frontend.mcpServers.create") != 0 {
					t.Fatalf("expected legacy STDIO->HTTP upgrade via update (not create); calls=%+v", fake.calls)
				}
				updateBody := fake.lastBody("frontend.mcpServers.update")
				if updateBody["uuid"] != legacyUUID || updateBody["type"] != "STREAMABLE_HTTP" || updateBody["url"] != exp.wantURL {
					t.Fatalf("unexpected update body: %+v", updateBody)
				}
				if _, hasCmd := updateBody["command"]; hasCmd {
					t.Fatalf("STREAMABLE_HTTP update payload must not carry command: %+v", updateBody)
				}
				// Agent view must contain ONLY gateway (zero raw server leak).
				if !slices.Equal(merged.keys, []string{"gateway"}) {
					t.Fatalf("managed merged keys = %v, want [gateway]", merged.keys)
				}
				// 2) Re-sync is idempotent (0 changes).
				fake.calls = nil
				stdout.Reset()
				stderr.Reset()
				_, merged2 := buildEffectiveRecipeMCP(t, manifestPath, &buildErr)
				if _, err := applyGatewayManaged(merged2, manifest, root, t.TempDir(), &stdout, &stderr); err != nil {
					t.Fatalf("second applyGatewayManaged: %v", err)
				}
				if !strings.Contains(stdout.String(), "0 change(s)") || fake.mutations() != 0 {
					t.Fatalf("re-sync not idempotent: stdout=%q mutations=%d", stdout.String(), fake.mutations())
				}

				// 3) Offline bootstrap emits ONLY gateway with zero network calls.
				_, offlineMerged := buildEffectiveRecipeMCP(t, manifestPath, &buildErr)
				applyGatewayManagedOffline(offlineMerged, manifest, &bytes.Buffer{})
				if !slices.Equal(offlineMerged.keys, []string{"gateway"}) {
					t.Fatalf("offline merged keys = %v, want [gateway]", offlineMerged.keys)
				}

			case catalogMCPStaticOAuth:
				t.Setenv("OPENPROJECT_BASE_URL", "https://op.example")
				t.Setenv("OPENPROJECT_OAUTH_CLIENT_ID", "cid-test")
				t.Setenv("OPENPROJECT_OAUTH_CLIENT_SECRET", "csec-test")
				root, manifestPath := writeCase("container")
				var buildErr, stdout, stderr bytes.Buffer
				manifest, merged := buildEffectiveRecipeMCP(t, manifestPath, &buildErr)
				handled, err := applyGatewayManaged(merged, manifest, root, t.TempDir(), &stdout, &stderr)
				if err != nil || !handled {
					t.Fatalf("applyGatewayManaged: handled=%v err=%v stderr=%s", handled, err, stderr.String())
				}
				if fake.server(srvName) != nil || fake.count("frontend.mcpServers.create") != 0 {
					t.Fatalf("static-OAuth %q must NOT register in MetaMCP; servers=%+v", srvName, fake.servers)
				}
				if !strings.Contains(stderr.String(), "uses OAuth; rendered directly in each runtime") {
					t.Fatalf("expected OAuth bypass warning, got stderr=%q", stderr.String())
				}
				if !slices.Equal(merged.keys, []string{"jinna", "gateway"}) {
					t.Fatalf("managed merged keys = %v, want [jinna gateway]", merged.keys)
				}
				// Verify per-agent rendering alongside gateway.
				recipeMCPPath := writeRecipeMCPFile(t, t.TempDir(), merged)
				for _, agent := range matrixAgents {
					_, servers, rErr := renderAgentMCP(t, root, manifestPath, recipeMCPPath, agent)
					_, hasJinna := servers["jinna"]
					_, hasGW := servers["gateway"]
					if agent == "antigravity" {
						if hasJinna {
							t.Fatalf("antigravity must omit bypassed static-OAuth jinna")
						}
						// gateway carries x-api-key=${GW_KEY}, which Antigravity also omits cleanly.
						if hasGW {
							t.Fatalf("antigravity must omit env-ref gateway header server")
						}
						if !strings.Contains(rErr, "jinna") || !strings.Contains(rErr, "gateway") {
							t.Fatalf("antigravity stderr missing skip notices: %q", rErr)
						}
						continue
					}
					if !hasGW {
						t.Fatalf("%s missing gateway alongside jinna", agent)
					}
					if OmitsMCPOAuth(agent) && hasJinna {
						t.Fatalf("%s must omit jinna", agent)
					}
					if !OmitsMCPOAuth(agent) && !hasJinna {
						t.Fatalf("%s must keep bypassed jinna alongside gateway", agent)
					}
				}
				// Offline bootstrap emits jinna + gateway without network calls.
				_, offlineMerged := buildEffectiveRecipeMCP(t, manifestPath, &buildErr)
				applyGatewayManagedOffline(offlineMerged, manifest, &bytes.Buffer{})
				if !slices.Equal(offlineMerged.keys, []string{"jinna", "gateway"}) {
					t.Fatalf("offline merged keys = %v, want [jinna gateway]", offlineMerged.keys)
				}

			case catalogMCPVaultFS:
				vaultDir := t.TempDir()
				t.Setenv("CANONICAL_VAULT_PATH", vaultDir)
				home := rtHome(t)
				artifact := rtCLIHome(t, home, "verified")
				// Mirror catalog into home so GatewayProjectMounts resolves recipe presets.
				if err := os.MkdirAll(filepath.Join(home, "catalog"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(matrixCatalogDir(t), filepath.Join(home, "catalog", "recipes")); err != nil {
					t.Fatal(err)
				}
				root, manifestPath := writeCase("container")

				// Verify GatewayProjectMounts emits CLI ro mount + vault rw mount.
				mounts, hasCLI, mErr := GatewayProjectMounts(root, home)
				if mErr != nil || !hasCLI || len(mounts) != 2 {
					t.Fatalf("GatewayProjectMounts = (%+v, %v, %v), want 2 mounts + hasCLI=true", mounts, hasCLI, mErr)
				}
				if mounts[0].Target != managedCLITarget || mounts[0].Mode != "ro" {
					t.Fatalf("mount[0] = %+v, want %s:ro", mounts[0], managedCLITarget)
				}
				if mounts[1].Source != vaultDir || mounts[1].Target != vaultDir || mounts[1].Mode != "rw" {
					t.Fatalf("mount[1] = %+v, want %s:%s:rw", mounts[1], vaultDir, vaultDir)
				}

				// Without compose mounts, container holds vault-canonical safely.
				var buildErr, stdout, stderr bytes.Buffer
				manifest, merged := buildEffectiveRecipeMCP(t, manifestPath, &buildErr)
				if _, err := applyGatewayManaged(merged, manifest, root, home, &stdout, &stderr); err != nil {
					t.Fatalf("applyGatewayManaged (missing mounts): %v", err)
				}
				if fake.server(srvName) != nil || !strings.Contains(stderr.String(), "not registered") {
					t.Fatalf("expected hold without compose mounts; server=%v stderr=%q", fake.server(srvName), stderr.String())
				}

				// With compose mounts present, registers cleanly as STDIO with resolved vault path.
				rtCompose(t, home, "services:\n  app:\n    volumes:\n      - "+artifact+":"+rtCLIMount()+"\n      - "+vaultDir+":"+vaultDir+":rw\n")
				fake.calls = nil
				stderr.Reset()
				_, merged = buildEffectiveRecipeMCP(t, manifestPath, &buildErr)
				if _, err := applyGatewayManaged(merged, manifest, root, home, &stdout, &stderr); err != nil {
					t.Fatalf("applyGatewayManaged (with mounts): %v\nstderr=%s", err, stderr.String())
				}
				got := fake.server(srvName)
				if got == nil || got["type"] != "STDIO" || got["command"] != "ai-specs" {
					t.Fatalf("vault-canonical server = %+v", got)
				}
				if !reflect.DeepEqual(got["args"], []any{"mcp", "vault-fs"}) {
					t.Fatalf("vault-canonical args = %v", got["args"])
				}
				envMap, _ := got["env"].(map[string]any)
				if envMap["CANONICAL_VAULT_PATH"] != vaultDir {
					t.Fatalf("vault-canonical env = %v, want CANONICAL_VAULT_PATH=%s", envMap, vaultDir)
				}
				if !slices.Equal(merged.keys, []string{"gateway"}) {
					t.Fatalf("managed merged keys = %v, want [gateway]", merged.keys)
				}

				// 3) Local runtime with ai-specs on PATH registers vault-canonical as STDIO.
				oldLookPath := gatewayLookPath
				gatewayLookPath = func(file string) (string, error) {
					if file == "ai-specs" {
						return filepath.Join(stubBin, "ai-specs"), nil
					}
					return oldLookPath(file)
				}
				t.Cleanup(func() { gatewayLookPath = oldLookPath })

				lRoot, lManifestPath := writeCase("local")
				fake.calls = nil
				fake.servers = nil
				fake.namespaces = nil
				fake.endpoints = nil
				stderr.Reset()
				lManifest, lMerged := buildEffectiveRecipeMCP(t, lManifestPath, &buildErr)
				if _, err := applyGatewayManaged(lMerged, lManifest, lRoot, t.TempDir(), &stdout, &stderr); err != nil {
					t.Fatalf("local applyGatewayManaged: %v\nstderr=%s", err, stderr.String())
				}
				if lgot := fake.server(srvName); lgot == nil || lgot["type"] != "STDIO" || lgot["command"] != "ai-specs" {
					t.Fatalf("local vault-canonical server = %+v (stderr=%s)", lgot, stderr.String())
				}

				// Offline bootstrap emits ONLY gateway.
				_, offlineMerged := buildEffectiveRecipeMCP(t, manifestPath, &buildErr)
				applyGatewayManagedOffline(offlineMerged, manifest, &bytes.Buffer{})
				if !slices.Equal(offlineMerged.keys, []string{"gateway"}) {
					t.Fatalf("offline merged keys = %v, want [gateway]", offlineMerged.keys)
				}

			case catalogMCPPlaywright:
				// 1) Container runtime suppresses playwright preset (no browsers/host localhost).
				cRoot, cManifestPath := writeCase("container")
				var buildErr, stdout, stderr bytes.Buffer
				cManifest, cMerged := buildEffectiveRecipeMCP(t, cManifestPath, &buildErr)
				if !strings.Contains(buildErr.String(), "mcp = true ignored: mcp-gateway runs in a container") {
					t.Fatalf("expected container ignore warning, got %q", buildErr.String())
				}
				if cMerged.has("playwright") {
					t.Fatalf("container runtime must drop playwright preset")
				}
				if _, err := applyGatewayManaged(cMerged, cManifest, cRoot, t.TempDir(), &stdout, &stderr); err != nil {
					t.Fatalf("container applyGatewayManaged: %v", err)
				}
				if fake.server(srvName) != nil {
					t.Fatalf("playwright must not register in container runtime: %v", fake.server(srvName))
				}
				if !slices.Equal(cMerged.keys, []string{"gateway"}) {
					t.Fatalf("container managed merged keys = %v, want [gateway]", cMerged.keys)
				}

				// 2) Local runtime with npx on PATH registers playwright as STDIO.
				oldLookPath := gatewayLookPath
				gatewayLookPath = func(file string) (string, error) {
					if file == "npx" {
						return filepath.Join(stubBin, "npx"), nil
					}
					return oldLookPath(file)
				}
				t.Cleanup(func() { gatewayLookPath = oldLookPath })

				lRoot, lManifestPath := writeCase("local")
				buildErr.Reset()
				stdout.Reset()
				stderr.Reset()
				lManifest, lMerged := buildEffectiveRecipeMCP(t, lManifestPath, &buildErr)
				if _, err := applyGatewayManaged(lMerged, lManifest, lRoot, t.TempDir(), &stdout, &stderr); err != nil {
					t.Fatalf("local applyGatewayManaged: %v\nstderr=%s", err, stderr.String())
				}
				got := fake.server(srvName)
				if got == nil || got["type"] != "STDIO" || got["command"] != "npx" {
					t.Fatalf("local playwright server = %+v (stderr=%s)", got, stderr.String())
				}
				if !reflect.DeepEqual(got["args"], []any{"-y", "@playwright/mcp@0.0.88", "--browser", "chromium", "--headless"}) {
					t.Fatalf("local playwright args = %v", got["args"])
				}
				if !slices.Equal(lMerged.keys, []string{"gateway"}) {
					t.Fatalf("local managed merged keys = %v, want [gateway]", lMerged.keys)
				}

				// 3) Remote runtime keeps playwright and registers it unchecked as STDIO.
				rRoot, rManifestPath := writeCase("remote")
				fake.calls = nil
				fake.servers = nil
				fake.namespaces = nil
				fake.endpoints = nil
				buildErr.Reset()
				stdout.Reset()
				stderr.Reset()
				rManifest, rMerged := buildEffectiveRecipeMCP(t, rManifestPath, &buildErr)
				if _, err := applyGatewayManaged(rMerged, rManifest, rRoot, t.TempDir(), &stdout, &stderr); err != nil {
					t.Fatalf("remote applyGatewayManaged: %v\nstderr=%s", err, stderr.String())
				}
				if rgot := fake.server(srvName); rgot == nil || rgot["type"] != "STDIO" || rgot["command"] != "npx" {
					t.Fatalf("remote playwright server = %+v (stderr=%s)", rgot, stderr.String())
				}

				// 4) Offline bootstrap emits ONLY gateway (even for local runtime).
				_, offlineMerged := buildEffectiveRecipeMCP(t, lManifestPath, &buildErr)
				applyGatewayManagedOffline(offlineMerged, lManifest, &bytes.Buffer{})
				if !slices.Equal(offlineMerged.keys, []string{"gateway"}) {
					t.Fatalf("offline merged keys = %v, want [gateway]", offlineMerged.keys)
				}
			}
		})
	}
}

func TestCatalogMCPMatrixOfflineRejectsNetwork(t *testing.T) {
	// Closed local listener guarantees any accidental HTTP call fails immediately.
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected network request during offline bootstrap: %s %s", r.Method, r.URL.Path)
		http.Error(w, "offline", http.StatusServiceUnavailable)
	}))
	deadURL := dead.URL
	dead.Close()

	discovered := discoverAllCatalogMCPs(t)
	assertMatrixCoversCatalog(t, discovered)

	for _, entry := range discovered {
		exp := catalogMCPMatrix[entry.key]
		t.Run(entry.key, func(t *testing.T) {
			root := t.TempDir()
			gwTOML := fmt.Sprintf("\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nruntime = 'local'\nurl = '%s'\nauth_env = 'GW_KEY'\n", deadURL)
			manifestPath := filepath.Join(root, "ai-specs", "ai-specs.toml")
			if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(manifestPath, []byte(buildMatrixManifest(entry, exp, gwTOML)), 0o644); err != nil {
				t.Fatal(err)
			}
			var stderr bytes.Buffer
			manifest, merged := buildEffectiveRecipeMCP(t, manifestPath, &stderr)
			applyGatewayManagedOffline(merged, manifest, &stderr)
			want := []string{"gateway"}
			if exp.kind == catalogMCPStaticOAuth {
				want = []string{"jinna", "gateway"}
			}
			if !slices.Equal(merged.keys, want) {
				t.Fatalf("offline keys = %v, want %v", merged.keys, want)
			}
		})
	}
}
