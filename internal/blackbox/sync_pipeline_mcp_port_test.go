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

// spMcpPortOpencodeDemo is the exact opencode.json for the demo server with one
// environment entry.
func spMcpPortOpencodeDemo(envKey, envVal string) string {
	return "{\n" +
		"  \"$schema\": \"https://opencode.ai/config.json\",\n" +
		"  \"mcp\": {\n" +
		"    \"demo\": {\n" +
		"      \"type\": \"local\",\n" +
		"      \"command\": [\n" +
		"        \"npx\",\n" +
		"        \"-y\",\n" +
		"        \"@demo/server\"\n" +
		"      ],\n" +
		"      \"environment\": {\n" +
		"        \"" + envKey + "\": \"" + envVal + "\"\n" +
		"      },\n" +
		"      \"timeout\": 30000,\n" +
		"      \"enabled\": true\n" +
		"    }\n" +
		"  }\n" +
		"}\n"
}

// spMcpPortServersDemo is the exact cursor/claude mcpServers file for the demo server.
func spMcpPortServersDemo(envKey, envVal string) string {
	return "{\n" +
		"  \"mcpServers\": {\n" +
		"    \"demo\": {\n" +
		"      \"command\": \"npx\",\n" +
		"      \"args\": [\n" +
		"        \"-y\",\n" +
		"        \"@demo/server\"\n" +
		"      ],\n" +
		"      \"env\": {\n" +
		"        \"" + envKey + "\": \"" + envVal + "\"\n" +
		"      },\n" +
		"      \"timeout\": 30000,\n" +
		"      \"enabled\": true\n" +
		"    }\n" +
		"  }\n" +
		"}\n"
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

func TestSpMcpPortEnvironmentAliasRendersCanonicalOutput(t *testing.T) {
	ws := spMcpPortSync(t, spMcpPortManifest("'opencode'",
		spMcpPortCommonBody+"environment = { API_KEY = '$DEMO_API_KEY' }\n"+spMcpPortTail), nil)

	spMcpPortWantText(t, filepath.Join(ws, "opencode.json"),
		spMcpPortOpencodeDemo("API_KEY", "{env:DEMO_API_KEY}"))
}

func TestSpMcpPortOpencodeBracedDollarEnvInput(t *testing.T) {
	ws := spMcpPortSync(t, spMcpPortManifest("'opencode'",
		spMcpPortCommonBody+"environment = { API_KEY = '${DEMO_API_KEY}' }\n"+spMcpPortTail), nil)

	spMcpPortWantText(t, filepath.Join(ws, "opencode.json"),
		spMcpPortOpencodeDemo("API_KEY", "{env:DEMO_API_KEY}"))
}

// A var in a command ARG must render as {env:VAR} for OpenCode, which only
// expands that form at config load; $VAR and ${VAR} would stay literal.
func TestSpMcpPortOpencodeArgVarRendersAsEnvForm(t *testing.T) {
	ws := spMcpPortSync(t, spMcpPortManifest("'opencode'",
		"command = 'npx'\n"+
			"args = ['-y', '@modelcontextprotocol/server-filesystem', '${VAULT_PATH}']\n"+
			"env = { VAULT_PATH = '$VAULT_PATH' }\n"+spMcpPortTail), nil)

	demo := spMcpPortField(t, spMcpPortJSON(t, filepath.Join(ws, "opencode.json")), "mcp", "demo").(map[string]any)
	command, _ := demo["command"].([]any)
	spMcpPortWantEqual(t, "command", command,
		[]any{"npx", "-y", "@modelcontextprotocol/server-filesystem", "{env:VAULT_PATH}"})
	spMcpPortWantEqual(t, "environment", demo["environment"],
		map[string]any{"VAULT_PATH": "{env:VAULT_PATH}"})
}

func TestSpMcpPortOpencodeBareDollarArgRendersAsEnvForm(t *testing.T) {
	ws := spMcpPortSync(t, spMcpPortManifest("'opencode'",
		"command = 'npx'\n"+
			"args = ['-y', '@modelcontextprotocol/server-filesystem', '$VAULT_PATH']\n"+spMcpPortTail), nil)

	command := spMcpPortField(t, spMcpPortJSON(t, filepath.Join(ws, "opencode.json")), "mcp", "demo", "command")
	spMcpPortWantEqual(t, "command", command,
		[]any{"npx", "-y", "@modelcontextprotocol/server-filesystem", "{env:VAULT_PATH}"})
}

func TestSpMcpPortCursorAndClaudeEnvRendering(t *testing.T) {
	cases := []struct {
		name, agent, target, input string
	}{
		{"cursor braced dollar", "cursor", ".cursor/mcp.json", "${DEMO_API_KEY}"},
		{"claude braced dollar", "claude", ".mcp.json", "${DEMO_API_KEY}"},
		{"cursor bare dollar", "cursor", ".cursor/mcp.json", "$DEMO_API_KEY"},
		{"claude bare dollar", "claude", ".mcp.json", "$DEMO_API_KEY"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := spMcpPortSync(t, spMcpPortManifest("'"+tc.agent+"'",
				spMcpPortCommonBody+"env = { API_KEY = '"+tc.input+"' }\n"+spMcpPortTail), nil)

			spMcpPortWantText(t, filepath.Join(ws, filepath.FromSlash(tc.target)),
				spMcpPortServersDemo("API_KEY", "${DEMO_API_KEY}"))
		})
	}
}

func TestSpMcpPortEnvListRendersAsEnvironmentReferences(t *testing.T) {
	ws := spMcpPortSync(t, spMcpPortManifest("'cursor', 'opencode'",
		spMcpPortCommonBody+"env = ['VAR1', 'VAR2']\n"), nil)

	cursor := spMcpPortJSON(t, filepath.Join(ws, ".cursor", "mcp.json"))
	opencode := spMcpPortJSON(t, filepath.Join(ws, "opencode.json"))
	spMcpPortWantEqual(t, "cursor env", spMcpPortField(t, cursor, "mcpServers", "demo", "env"),
		map[string]any{"VAR1": "${VAR1}", "VAR2": "${VAR2}"})
	spMcpPortWantEqual(t, "opencode environment", spMcpPortField(t, opencode, "mcp", "demo", "environment"),
		map[string]any{"VAR1": "{env:VAR1}", "VAR2": "{env:VAR2}"})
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
	spMcpPortWantEqual(t, "demo API_KEY", spMcpPortField(t, parsed, "mcp", "demo", "environment", "API_KEY"), "{env:DEMO_API_KEY}")
	// An unrecorded user server survives the per-server merge.
	spMcpPortWantEqual(t, "user server", spMcpPortField(t, parsed, "mcp", "old"),
		map[string]any{"type": "local", "command": []any{"old"}})
}
