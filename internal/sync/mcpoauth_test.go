package sync

import (
	"bytes"
	"encoding/json"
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

func renderOAuthForWrite(t *testing.T, agent string) string {
	t.Helper()
	parsed, err := mcpParseJSONOrdered([]byte(oauthServers))
	if err != nil {
		t.Fatal(err)
	}
	translated := mcpTranslateServers(agent, parsed.(*mcpObj))
	cfg := translated.vals["jinna"].(*mcpObj)
	out, err := mcpJSONDumpsIndent2(mcpSlimConfigForWrite(cfg))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMCPRenderOAuthPerRuntime(t *testing.T) {
	cases := map[string]string{
		"cursor": `{
  "type": "http",
  "url": "${env:OPENPROJECT_BASE_URL}/mcp",
  "timeout": 30000,
  "auth": {
    "CLIENT_ID": "${env:OPENPROJECT_OAUTH_CLIENT_ID}",
    "CLIENT_SECRET": "${env:OPENPROJECT_OAUTH_CLIENT_SECRET}",
    "scopes": [
      "mcp"
    ]
  }
}`,
		"opencode": `{
  "type": "remote",
  "url": "{env:OPENPROJECT_BASE_URL}/mcp",
  "timeout": 30000,
  "oauth": {
    "clientId": "{env:OPENPROJECT_OAUTH_CLIENT_ID}",
    "clientSecret": "{env:OPENPROJECT_OAUTH_CLIENT_SECRET}",
    "scope": "mcp",
    "callbackPort": 8787,
    "redirectUri": "http://localhost:8787/callback"
  }
}`,
		"omp": `{
  "type": "http",
  "url": "${OPENPROJECT_BASE_URL}/mcp",
  "timeout": 30000,
  "oauth": {
    "clientId": "${OPENPROJECT_OAUTH_CLIENT_ID}",
    "clientSecret": "${OPENPROJECT_OAUTH_CLIENT_SECRET}",
    "scope": "mcp",
    "redirectUri": "http://localhost:8787/callback",
    "callbackPort": 8787,
    "callbackPath": "/callback"
  }
}`,
	}
	for agent, want := range cases {
		t.Run(agent, func(t *testing.T) {
			if got := renderOAuthForWrite(t, agent); got != want {
				t.Fatalf("render for %s:\n%s\nwant:\n%s", agent, got, want)
			}
		})
	}
}

// renderServersForWrite translates a JSON servers document for agent and
// returns the written shape of server name, or "" when the entry is omitted.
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

// Codex, Claude Code and Pi cannot use a generated OAuth entry (Codex and Pi
// do not expand environment references in url, Claude Code and Pi none in
// oauth), so it is omitted there, with a warning naming the target; the
// other servers stay.
func TestMCPRenderOAuthOmittedRuntimes(t *testing.T) {
	cases := []struct{ agent, target, key, reason, other string }{
		{"codex", ".codex/config.toml", "mcp_servers", "Codex does not expand environment references in url", "[mcp_servers.alpha]"},
		{"claude", ".mcp.json", "mcpServers", "Claude Code does not expand environment references in oauth; register it with `claude mcp add-json`", `"alpha"`},
		{"pi", ".pi/mcp.json", "mcpServers", "Pi does not expand environment references in url or oauth; add it by hand", `"alpha"`},
	}
	for _, tc := range cases {
		t.Run(tc.agent, func(t *testing.T) {
			if got := renderServersForWrite(t, tc.agent, oauthServers, "jinna"); got != "" {
				t.Fatalf("%s kept the OAuth entry:\n%s", tc.agent, got)
			}
			written, stderr := renderFileWithRecipe(t, tc.agent, tc.target, tc.key, oauthServers)
			if strings.Contains(written, "jinna") || strings.Contains(written, "OPENPROJECT") {
				t.Fatalf("%s config carries the OAuth entry:\n%s", tc.agent, written)
			}
			if !strings.Contains(written, tc.other) {
				t.Fatalf("%s config lost the other servers:\n%s", tc.agent, written)
			}
			want := `    ! server "jinna" uses OAuth; not written to <target>: ` + tc.reason + "\n"
			if strings.Count(stderr, want) != 1 || strings.Count(stderr, "jinna") != 1 {
				t.Fatalf("stderr %q lacks exactly one %q", stderr, want)
			}
			if !OmitsMCPOAuth(tc.agent) {
				t.Errorf("OmitsMCPOAuth(%q) = false", tc.agent)
			}
		})
	}
	for _, agent := range []string{"cursor", "opencode", "omp"} {
		if OmitsMCPOAuth(agent) || renderServersForWrite(t, agent, oauthServers, "jinna") == "" {
			t.Errorf("%s must keep the OAuth entry", agent)
		}
	}
}

// An oauth block with no recognized neutral key renders as before the oauth
// support (block discarded) and warns, instead of writing an empty block.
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
	want := `    ! server "jinna": oauth names none of client_id, client_secret, scope, redirect_uri; block not written to <target>` + "\n"
	if strings.Count(stderr, want) != 1 {
		t.Fatalf("stderr %q lacks exactly one %q", stderr, want)
	}
}

// A literal client_secret is never copied into a runtime config: the rest of
// the block renders, and the warning does not echo the value.
func TestMCPRenderOAuthLiteralSecretNotWritten(t *testing.T) {
	doc := strings.Replace(oauthServers, `"$OPENPROJECT_OAUTH_CLIENT_SECRET"`, `"s3cr3t-literal"`, 1)
	for _, agent := range []string{"cursor", "opencode", "omp"} {
		got := renderServersForWrite(t, agent, doc, "jinna")
		if strings.Contains(got, "s3cr3t-literal") || !strings.Contains(got, "OPENPROJECT_OAUTH_CLIENT_ID") {
			t.Errorf("%s:\n%s", agent, got)
		}
	}
	written, stderr := renderFileWithRecipe(t, "cursor", ".cursor/mcp.json", "mcpServers", doc)
	if strings.Contains(written, "s3cr3t-literal") || strings.Contains(stderr, "s3cr3t-literal") {
		t.Fatalf("literal secret leaked:\n%s\n%s", written, stderr)
	}
	want := `    ! server "jinna": oauth client_secret is not a $VAR reference; not written to <target>` + "\n"
	if strings.Count(stderr, want) != 1 {
		t.Fatalf("stderr %q lacks exactly one %q", stderr, want)
	}
	// An omitted runtime warns about the omission only, never the secret.
	if _, stderr := renderFileWithRecipe(t, "pi", ".pi/mcp.json", "mcpServers", doc); strings.Contains(stderr, "client_secret") || strings.Contains(stderr, "s3cr3t-literal") {
		t.Fatalf("pi warned about the secret: %q", stderr)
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
		// doctor's count of omitted servers must apply the same rule to the raw oauth value.
		var plain map[string]any
		if err := json.Unmarshal([]byte(doc), &plain); err != nil {
			t.Fatal(err)
		}
		if got := HasMCPOAuthClient(plain["oauth"]); got != want {
			t.Errorf("HasMCPOAuthClient %s: got %v want %v", doc, got, want)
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
