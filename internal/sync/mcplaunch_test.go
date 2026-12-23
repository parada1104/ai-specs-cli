package sync

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func launchEntry(t *testing.T, doc string) *mcpObj {
	t.Helper()
	parsed, err := mcpParseJSONOrdered([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	return parsed.(*mcpObj)
}

func TestMCPLaunchable(t *testing.T) {
	cases := []struct {
		name, entry string
		launch      bool
		why         string // substring of the reason, "" for none
	}{
		{"no variables", `{"command": "npx"}`, false, ""},
		{"literal env", `{"command": "npx", "env": {"A": "$lower"}}`, false, ""},
		{"env reference", `{"command": "npx", "env": {"A": "$A"}}`, true, ""},
		{"header reference", `{"type": "http", "url": "https://x/mcp", "headers": {"Authorization": "Bearer ${T}"}}`, true, ""},
		{"oauth client without variables", `{"type": "http", "url": "https://x/mcp", "oauth": {"client_id": "abc"}}`, true, ""},
		{"non-secret variable in args", `{"command": "npx", "args": ["${VAULT_PATH}"]}`, true, ""},
		{"secret variable in args", `{"command": "npx", "args": ["--key=${API_KEY}"]}`, false, "API_KEY in the command line"},
		{"access token by another name", `{"command": "npx", "args": ["${GITHUB_PAT}"]}`, false, "GITHUB_PAT in the command line"},
		{"key", `{"command": "npx", "args": ["--key", "$OPENAI_KEY"]}`, false, "OPENAI_KEY in the command line"},
		{"password", `{"command": "npx", "args": ["${DB_PASS}"]}`, false, "DB_PASS in the command line"},
		{"names that only look alike", `{"command": "npx", "args": ["${KEY_PATH}", "${COMPASS_DIR}", "${PATTERN}"]}`, true, ""},
		{"PATH extended in env", `{"command": "npx", "env": {"PATH": "/opt/x:$PATH"}}`, true, ""},
		{"other bare names in env are text", `{"command": "npx", "env": {"A": "pa$PATHS", "B": "x$HOME"}}`, false, ""},
		{"identifiers", `{"command": "npx", "args": ["${PWD}", "--project=${JIRA_PROJECT_KEY}", "${PUBLIC_KEY}"]}`, true, ""},
		{"database password", `{"command": "npx", "args": ["${DB_PWD}"]}`, false, "DB_PWD in the command line"},
		{"secret in a shell script", `{"command": "sh", "args": ["-c", "K=${API_KEY} exec server"]}`, true, ""},
		{"secret beside a shell script", `{"command": "sh", "args": ["-c", "exec server", "x", "${API_KEY}"]}`, false, "API_KEY in the command line"},
		{"default value", `{"type": "http", "url": "${BASE:-https://x}/mcp"}`, true, ""},
		{"sse", `{"type": "sse", "url": "${BASE}/sse"}`, false, "retired SSE transport"},
	}
	for _, tc := range cases {
		launch, why := mcpLaunchable(launchEntry(t, tc.entry))
		if launch != tc.launch || (tc.why == "") != (why == "") || !strings.Contains(why, tc.why) {
			t.Errorf("%s: mcpLaunchable = (%v, %q), want (%v, %q)", tc.name, launch, why, tc.launch, tc.why)
		}
	}
}

// The launcher keeps what the agent itself reads and drops everything the CLI
// resolves at start, so no value or reference is written.
func TestMCPLaunchServers(t *testing.T) {
	pinMCPLauncher(t)
	servers := launchEntry(t, `{
  "api": {"type": "http", "url": "${BASE}/mcp", "headers": {"Authorization": "Bearer ${T}"}, "env": {"BASE": "$BASE"}, "timeout": 30, "enabled": true},
  "plain": {"command": "npx"}
}`)
	got, err := mcpJSONDumpsIndent2(mcpLaunchServers(servers, "/project", ""))
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "api": {
    "command": "ai-specs",
    "args": [
      "mcp",
      "run",
      "api",
      "--root",
      "/project"
    ],
    "timeout": 30,
    "enabled": true
  },
  "plain": {
    "command": "npx"
  }
}`
	if got != want {
		t.Errorf("mcpLaunchServers =\n%s\nwant\n%s", got, want)
	}
}

func TestResolveMCPLaunch(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	spineWrite(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), `[project]
name = "p"

[mcp.local]
command = "server"
args = ["--dir", "${DIR}", "echo $SHELL_LOCAL"]
env = { TOKEN = "$TOKEN", LITERAL = "$lower", GONE = "$MISSING" }

[mcp.web]
type = "http"
url = "${BASE}/mcp"
headers = { Authorization = "Bearer ${TOKEN}" }
oauth = { client_id = "$CLIENT", scope = "mcp" }
`, 0o644)
	spineWrite(t, filepath.Join(root, "ai-specs.env"), "TOKEN=from-file\nBASE=https://host/\nCLIENT=id\n", 0o600)
	t.Setenv("DIR", "/from/process")
	t.Setenv("TOKEN", "")
	t.Setenv("MISSING", "")
	t.Setenv("SHELL_LOCAL", "shell")

	local, err := ResolveMCPLaunch(root, home, "local")
	if err != nil {
		t.Fatal(err)
	}
	if local.Command != "server" || !reflect.DeepEqual(local.Args, []string{"--dir", "/from/process", "echo $SHELL_LOCAL"}) {
		t.Errorf("command line = %s %q", local.Command, local.Args)
	}
	// Variables of the command line are exported too, for a shell it starts.
	wantEnv := map[string]string{"TOKEN": "from-file", "LITERAL": "$lower", "SHELL_LOCAL": "shell", "DIR": "/from/process"}
	if !reflect.DeepEqual(local.Env, wantEnv) {
		t.Errorf("env = %v, want %v", local.Env, wantEnv)
	}
	if !reflect.DeepEqual(local.Missing, []string{"MISSING"}) {
		t.Errorf("missing = %v, want [MISSING]", local.Missing)
	}

	web, err := ResolveMCPLaunch(root, home, "web")
	if err != nil {
		t.Fatal(err)
	}
	if web.URL != "https://host/mcp" || web.Headers["Authorization"] != "Bearer from-file" {
		t.Errorf("url = %q headers = %v", web.URL, web.Headers)
	}
	if web.OAuth == nil || web.OAuth.ClientID != "id" || web.OAuth.Scope != "mcp" {
		t.Errorf("oauth = %+v", web.OAuth)
	}

	if _, err := ResolveMCPLaunch(root, home, "nope"); err == nil || !strings.Contains(err.Error(), "known: local, web") {
		t.Errorf("unknown server error = %v", err)
	}
}

// Sync names the entries it leaves to the agent's own environment.
func TestRenderMCPNamesEntriesItDoesNotLaunch(t *testing.T) {
	root := t.TempDir()
	manifest := filepath.Join(root, "ai-specs", "ai-specs.toml")
	spineWrite(t, manifest, "[mcp.leaky]\ncommand = \"npx\"\nargs = [\"${API_TOKEN}\"]\n", 0o644)
	var stderr strings.Builder
	target := filepath.Join(root, ".mcp.json")
	if rc := RenderMCPFile(manifest, "claude", target, "mcpServers", RenderMCPOptions{}, io.Discard, &stderr); rc != 0 {
		t.Fatalf("rc=%d %s", rc, stderr.String())
	}
	if !strings.Contains(stderr.String(), `mcp server "leaky" only works when the agent already has its variables`) {
		t.Errorf("stderr = %q", stderr.String())
	}
	written, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(written), "mcp run") || !strings.Contains(string(written), "${API_TOKEN}") {
		t.Errorf("entry must be rendered as declared:\n%s", written)
	}
}

// The post-checkout hook and graphical Git clients run sync without the user's
// PATH; the entry must still start from an agent opened from the Dock.
func TestRenderMCPFindsTheLauncherWithoutPATH(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	manifest := filepath.Join(root, "ai-specs", "ai-specs.toml")
	spineWrite(t, manifest, "[mcp.demo]\ncommand = \"npx\"\nenv = { A = \"$A\" }\n", 0o644)
	target := filepath.Join(root, ".mcp.json")
	t.Setenv("PATH", t.TempDir())
	render := func() (string, string) {
		var stderr strings.Builder
		if rc := RenderMCPFile(manifest, "claude", target, "mcpServers", RenderMCPOptions{Home: home}, io.Discard, &stderr); rc != 0 {
			t.Fatalf("rc=%d %s", rc, stderr.String())
		}
		written, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(target); err != nil {
			t.Fatal(err)
		}
		return string(written), stderr.String()
	}

	written, stderr := render()
	if !strings.Contains(written, `"command": "ai-specs"`) || !strings.Contains(stderr, "ai-specs is not on PATH") {
		t.Errorf("without any launcher the problem must be named; stderr=%q\n%s", stderr, written)
	}

	launcher := filepath.Join(home, "bin", "ai-specs")
	spineWrite(t, launcher, "#!/bin/sh\n", 0o755)
	written, stderr = render()
	if !strings.Contains(written, `"command": "`+launcher+`"`) || strings.Contains(stderr, "not on PATH") {
		t.Errorf("want the launcher of the CLI home; stderr=%q\n%s", stderr, written)
	}
}

// The text of `sh -c` belongs to the shell: its own variables must survive, and
// the entry's reach it through the environment.
func TestResolveMCPLaunchLeavesShellScriptsAlone(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	spineWrite(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), `[project]
name = "p"

[mcp.script]
command = "/bin/bash"
args = ["-lc", "D=ok; echo ${D} ${KEY_FILE}", "name", "${KEY_FILE}"]

[mcp.web]
type = "http"
url = "${MCPL_BASE:-https://host}/mcp"
headers = { X-Mode = "${MCPL_MODE:-read}", X-Key = "${KEY_FILE}" }
`, 0o644)
	t.Setenv("D", "")
	t.Setenv("MCPL_BASE", "")
	t.Setenv("MCPL_MODE", "write")
	t.Setenv("KEY_FILE", "/k")

	script, err := ResolveMCPLaunch(root, home, "script")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"-lc", "D=ok; echo ${D} ${KEY_FILE}", "name", "/k"}; !reflect.DeepEqual(script.Args, want) {
		t.Errorf("args = %q, want %q", script.Args, want)
	}
	if len(script.Missing) != 0 || script.Env["KEY_FILE"] != "/k" {
		t.Errorf("missing = %v, env = %v", script.Missing, script.Env)
	}
	web, err := ResolveMCPLaunch(root, home, "web")
	if err != nil {
		t.Fatal(err)
	}
	if web.URL != "https://host/mcp" || web.Headers["X-Mode"] != "write" || len(web.Missing) != 0 {
		t.Errorf("url = %q headers = %v missing = %v", web.URL, web.Headers, web.Missing)
	}
	if got := MCPManifestVariables(root); !reflect.DeepEqual(got, []string{"KEY_FILE"}) {
		t.Errorf("variables that need a value = %v, want [KEY_FILE]", got)
	}
}
