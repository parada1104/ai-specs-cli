package sync

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// oauthServers is one HTTP preset carrying the recipe-neutral oauth block
// (values are `$VAR` references, never literals) plus the env table a recipe
// uses only to declare its variables.
const oauthServers = `{"jinna": {
  "type": "http",
  "url": "${OPENPROJECT_BASE_URL}/mcp",
  "timeout": 30000,
  "env": {"OPENPROJECT_BASE_URL": "$OPENPROJECT_BASE_URL"},
  "oauth": {
    "client_id": "$OPENPROJECT_OAUTH_CLIENT_ID",
    "client_secret": "$OPENPROJECT_OAUTH_CLIENT_SECRET",
    "scope": "mcp",
    "redirect_uri": "http://localhost:8787/callback"
  }
}}`

// renderServersForWrite translates a JSON servers document for agent, without
// launching it, and returns the written shape of server name ("" when omitted).
func renderServersForWrite(t *testing.T, agent, doc, name string) string {
	t.Helper()
	parsed, err := mcpParseJSONOrdered([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	cfg, ok := mcpTranslateServers(agent, parsed.(*mcpObj)).vals[name].(*mcpObj)
	if !ok {
		return ""
	}
	out, err := mcpJSONDumpsIndent2(mcpSlimConfigForWrite(cfg))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// renderFileWithRecipe runs RenderMCPFile for agent with doc as the recipe MCP
// document and returns the written target and stderr.
func renderFileWithRecipe(t *testing.T, agent, target, key, doc string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	recipe := filepath.Join(dir, "recipe-mcp.json")
	if err := os.WriteFile(recipe, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(dir, "ai-specs.toml")
	if err := os.WriteFile(manifest, []byte(mcpOwnershipManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, target)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	if rc := RenderMCPFile(manifest, agent, path, key, RenderMCPOptions{RecipeMCPPath: recipe}, &out, &errBuf); rc != 0 {
		t.Fatalf("rc=%d stderr %q", rc, errBuf.String())
	}
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(written), strings.ReplaceAll(errBuf.String(), path, "<target>")
}

// Every agent gets the same launcher for an OAuth server: no value or oauth block
// reaches the file. Codex and Cursor also get the variable names (mcppassenv_test.go).
func TestMCPRenderOAuthLaunchedForEveryRuntime(t *testing.T) {
	cases := []struct{ agent, target, key string }{
		{"claude", ".mcp.json", "mcpServers"},
		{"codex", ".codex/config.toml", "mcp_servers"},
		{"cursor", ".cursor/mcp.json", "mcpServers"},
		{"opencode", "opencode.json", "mcp"},
		{"pi", ".pi/mcp.json", "mcpServers"},
		{"omp", ".omp/mcp.json", "mcpServers"},
		{"antigravity", ".agents/plugins/ai-specs/mcp_config.json", "mcpServers"},
	}
	for _, tc := range cases {
		t.Run(tc.agent, func(t *testing.T) {
			written, stderr := renderFileWithRecipe(t, tc.agent, tc.target, tc.key, oauthServers)
			for _, want := range []string{"jinna", "mcp", "run", "--root"} {
				if !strings.Contains(written, want) {
					t.Errorf("config lacks %q:\n%s", want, written)
				}
			}
			leaks := []string{"oauth", "client_id", "8787"}
			if tc.agent != "codex" && tc.agent != "cursor" {
				leaks = append(leaks, "OPENPROJECT")
			}
			for _, leaked := range leaks {
				if strings.Contains(written, leaked) {
					t.Errorf("config carries %q:\n%s", leaked, written)
				}
			}
			if strings.Contains(stderr, "jinna") {
				t.Errorf("unexpected notice: %q", stderr)
			}
		})
	}
}

// An entry ai-specs does not launch is rendered without any oauth block.
func TestMCPRenderOAuthNotLaunchedHasNoBlock(t *testing.T) {
	doc := strings.Replace(oauthServers, `"type": "http"`, `"type": "sse"`, 1)
	for _, agent := range []string{"claude", "cursor", "opencode", "pi", "omp", "codex"} {
		if got := renderServersForWrite(t, agent, doc, "jinna"); got == "" || strings.Contains(got, "oauth") || strings.Contains(got, "OAUTH") {
			t.Errorf("%s:\n%s", agent, got)
		}
	}
	_, stderr := renderFileWithRecipe(t, "claude", ".mcp.json", "mcpServers", doc)
	if !strings.Contains(stderr, "retired SSE transport") {
		t.Errorf("missing notice: %q", stderr)
	}
}

// An oauth block with no recognized neutral key is ignored, with a warning.
func TestMCPRenderOAuthWithoutNeutralKeysDiscarded(t *testing.T) {
	doc := `{"jinna": {"type": "http", "url": "https://op.example/mcp", "oauth": {"clientId": "x"}}}`
	plain := `{
  "type": "http",
  "url": "https://op.example/mcp"
}`
	for _, agent := range []string{"claude", "cursor", "pi", "omp", "codex"} {
		if got := renderServersForWrite(t, agent, doc, "jinna"); got != plain {
			t.Errorf("%s:\n%s", agent, got)
		}
	}
	written, stderr := renderFileWithRecipe(t, "pi", ".pi/mcp.json", "mcpServers", doc)
	if strings.Contains(written, "oauth") {
		t.Fatalf("pi config carries an oauth block:\n%s", written)
	}
	want := `    ! server "jinna": oauth names none of client_id, client_secret, scope, redirect_uri; the block is ignored` + "\n"
	if strings.Count(stderr, want) != 1 {
		t.Fatalf("stderr %q lacks exactly one %q", stderr, want)
	}
}

// The managed gateway bypasses only an oauth block it can render.
func TestMCPOAuthClientRecognizesNeutralKeys(t *testing.T) {
	for doc, want := range map[string]bool{
		`{"type": "http"}`:               false,
		`{"oauth": {}}`:                  false,
		`{"oauth": {"clientId": "x"}}`:   false,
		`{"oauth": {"client_id": ""}}`:   false,
		`{"oauth": "yes"}`:               false,
		`{"oauth": {"scope": "mcp"}}`:    true,
		`{"oauth": {"client_id": "$X"}}`: true,
	} {
		parsed, err := mcpParseJSONOrdered([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		if _, got := mcpOAuthClient(parsed.(*mcpObj)); got != want {
			t.Errorf("%s: got %v want %v", doc, got, want)
		}
	}
}

// An HTTP entry without oauth keeps its previous shape on every runtime.
func TestMCPRenderHTTPWithoutOAuthUnchanged(t *testing.T) {
	parsed, err := mcpParseJSONOrdered([]byte(`{"gw": {"type": "http", "url": "http://localhost:12008/metamcp/x/mcp", "headers": {"Authorization": "Bearer ${TOKEN}"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"claude", "cursor", "pi", "omp", "codex"} {
		translated := mcpTranslateServers(agent, parsed.(*mcpObj))
		got, _ := mcpJSONDumpsIndent2(mcpSlimConfigForWrite(translated.vals["gw"].(*mcpObj)))
		want := `{
  "type": "http",
  "url": "http://localhost:12008/metamcp/x/mcp",
  "headers": {
    "Authorization": "Bearer ${TOKEN}"
  }
}`
		if got != want {
			t.Fatalf("%s:\n%s", agent, got)
		}
	}
}
