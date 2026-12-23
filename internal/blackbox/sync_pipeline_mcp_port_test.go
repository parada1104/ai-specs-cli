// Ported from tests/test_sync_pipeline.py (slice 10E, MCP env rendering): every
// case drives init + sync through the CLI and reads the rendered agent configs.
package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// spMcpPortSync builds a workspace shaped like tests/fixtures/sync-workspace/root
// (packages/a and packages/b present), runs init, writes manifest, optionally
// seeds files, then runs sync. It returns the workspace.
func spMcpPortSync(t *testing.T, manifest string, seed map[string]string) string {
	t.Helper()
	ws := filepath.Join(TempDir(t), "workspace")
	for _, sub := range []string{"packages/a", "packages/b"} {
		mustMkdir(t, filepath.Join(ws, filepath.FromSlash(sub)))
	}
	o := Options{Home: IsolatedHome(t, true)}
	if r := RunWith(t, ws, o, "init"); r.Code != 0 {
		t.Fatalf("init exit %d: %s%s", r.Code, r.Stdout, r.Stderr)
	}
	WriteFile(t, filepath.Join(ws, "ai-specs", "ai-specs.toml"), manifest)
	for rel, content := range seed {
		WriteFile(t, filepath.Join(ws, filepath.FromSlash(rel)), content)
	}
	if r := RunWith(t, ws, o, "sync"); r.Code != 0 {
		t.Fatalf("sync exit %d: %s%s", r.Code, r.Stdout, r.Stderr)
	}
	return ws
}

// spMcpPortManifest is the shared manifest head plus the demo server body.
func spMcpPortManifest(agents, body string) string {
	return "[project]\nname = 'fixture-sync'\n\n[agents]\nenabled = [" + agents + "]\n\n[mcp.demo]\n" + body
}

func spMcpPortJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	var parsed map[string]any
	if err := json.Unmarshal([]byte(ReadFile(t, path)), &parsed); err != nil {
		t.Fatalf("%s is not JSON: %v", path, err)
	}
	return parsed
}

// spMcpPortField digs parsed[keys[0]][keys[1]]... and fails when a level is not an object.
func spMcpPortField(t *testing.T, parsed map[string]any, keys ...string) any {
	t.Helper()
	var cur any = parsed
	for _, k := range keys {
		obj, ok := cur.(map[string]any)
		if !ok {
			t.Fatalf("%v: %q is not an object in %v", keys, k, cur)
		}
		cur = obj[k]
	}
	return cur
}

func spMcpPortWantEqual(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %#v, want %#v", what, got, want)
	}
}

func spMcpPortWantText(t *testing.T, path, want string) {
	t.Helper()
	if got := ReadFile(t, path); got != want {
		t.Errorf("%s differs\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
	}
}

// spMcpPortWantLauncher requires that the demo server is started by
// `ai-specs mcp run` and that no variable reference reaches the file; the
// per-agent reference spellings are left to the agent only for entries that are
// not launched (internal/sync).
func spMcpPortWantLauncher(t *testing.T, path string) {
	t.Helper()
	text := ReadFile(t, path)
	compact := stripNameRefs(strings.Join(strings.Fields(text), ""))
	if !strings.Contains(compact, `"mcp","run","demo","--root",`) || strings.Contains(compact, "DEMO_API_KEY") || strings.Contains(compact, "VAULT_PATH") {
		t.Errorf("%s must start demo with ai-specs mcp run:\n%s", path, text)
	}
}

const spMcpPortCommonBody = "command = 'npx'\nargs = ['-y', '@demo/server']\n"
const spMcpPortTail = "timeout = 30000\nenabled = true\n"

func TestSpMcpPortMinimalManifestOmittedSections(t *testing.T) {
	ws := spMcpPortSync(t, "[project]\nname = 'fixture-sync'\n", nil)

	if _, err := os.Stat(filepath.Join(ws, "AGENTS.md")); err != nil {
		t.Errorf("AGENTS.md missing: %v", err)
	}
	for _, rel := range []string{"packages/a/AGENTS.md", ".mcp.json"} {
		if _, err := os.Stat(filepath.Join(ws, filepath.FromSlash(rel))); err == nil {
			t.Errorf("%s must not exist for a minimal manifest", rel)
		}
	}
}

// Every spelling of a reference, in env or in the command line, hands the
// entry to the launcher.
func TestSpMcpPortEnvReferencesRenderTheLauncher(t *testing.T) {
	server := "command = 'npx'\nargs = ['-y', '@modelcontextprotocol/server-filesystem'"
	cases := []struct{ name, agent, target, body string }{
		{"environment alias", "opencode", "opencode.json", spMcpPortCommonBody + "environment = { API_KEY = '$DEMO_API_KEY' }\n"},
		{"opencode braced env", "opencode", "opencode.json", spMcpPortCommonBody + "environment = { API_KEY = '${DEMO_API_KEY}' }\n"},
		{"cursor braced env", "cursor", ".cursor/mcp.json", spMcpPortCommonBody + "env = { API_KEY = '${DEMO_API_KEY}' }\n"},
		{"claude bare env", "claude", ".mcp.json", spMcpPortCommonBody + "env = { API_KEY = '$DEMO_API_KEY' }\n"},
		{"env list", "cursor", ".cursor/mcp.json", spMcpPortCommonBody + "env = ['DEMO_API_KEY']\n"},
		{"braced argument", "opencode", "opencode.json", server + ", '${VAULT_PATH}']\n"},
		{"bare argument", "opencode", "opencode.json", server + ", '$VAULT_PATH']\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := spMcpPortSync(t, spMcpPortManifest("'"+tc.agent+"'", tc.body+spMcpPortTail), nil)
			spMcpPortWantLauncher(t, filepath.Join(ws, filepath.FromSlash(tc.target)))
		})
	}
}

func TestSpMcpPortStaticEnvValuesArePreserved(t *testing.T) {
	ws := spMcpPortSync(t, spMcpPortManifest("'cursor', 'opencode'",
		spMcpPortCommonBody+"env = { MODE = 'fixture' }\n"), nil)

	cursor := spMcpPortJSON(t, filepath.Join(ws, ".cursor", "mcp.json"))
	opencode := spMcpPortJSON(t, filepath.Join(ws, "opencode.json"))
	spMcpPortWantEqual(t, "cursor env", spMcpPortField(t, cursor, "mcpServers", "demo", "env"),
		map[string]any{"MODE": "fixture"})
	spMcpPortWantEqual(t, "opencode environment", spMcpPortField(t, opencode, "mcp", "demo", "environment"),
		map[string]any{"MODE": "fixture"})
}

func TestSpMcpPortOpencodeKeepsSchemaFirstWhenPreservingConfig(t *testing.T) {
	existing := "{\n" +
		"  \"mcp\": {\"old\": {\"type\": \"local\", \"command\": [\"old\"]}},\n" +
		"  \"theme\": \"system\",\n" +
		"  \"$schema\": \"https://opencode.ai/config.json\"\n" +
		"}\n"
	ws := spMcpPortSync(t, spMcpPortManifest("'opencode'",
		spMcpPortCommonBody+"env = { API_KEY = '$DEMO_API_KEY' }\n"),
		map[string]string{"opencode.json": existing})

	path := filepath.Join(ws, "opencode.json")
	dec := json.NewDecoder(strings.NewReader(ReadFile(t, path)))
	if _, err := dec.Token(); err != nil { // opening brace
		t.Fatal(err)
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, tok.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	spMcpPortWantEqual(t, "top-level key order", keys, []string{"$schema", "mcp", "theme"})

	parsed := spMcpPortJSON(t, path)
	spMcpPortWantEqual(t, "theme", parsed["theme"], "system")
	spMcpPortWantLauncher(t, path)
	// An unrecorded user server survives the per-server merge.
	spMcpPortWantEqual(t, "user server", spMcpPortField(t, parsed, "mcp", "old"),
		map[string]any{"type": "local", "command": []any{"old"}})
}
