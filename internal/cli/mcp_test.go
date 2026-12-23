package cli

// `ai-specs mcp run|login|logout` (odd/tasks/env-sin-direnv.md): argument
// parsing, what a missing piece says, and how a server is started.

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/credentials"
)

// mcpProject writes a manifest with the given [mcp.*] tables and isolates the
// credentials store, the shell and the browser.
func mcpProject(t *testing.T, tables string) string {
	t.Helper()
	t.Setenv("AI_SPECS_HOME", t.TempDir())
	t.Setenv("SHELL", "") // no login-shell PATH lookup
	root := t.TempDir()
	mcpWrite(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), "[project]\nname = 'app'\n\n"+tables)
	return root
}

func mcpWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runMCPTest(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(append([]string{"mcp"}, args...), t.TempDir(), strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestMCPArguments(t *testing.T) {
	cases := []struct {
		args   []string
		code   int
		stdout string
		stderr string
	}{
		{nil, 2, "", "Usage: ai-specs mcp"},
		{[]string{"--help"}, 0, "Usage: ai-specs mcp", ""},
		{[]string{"bogus"}, 2, "", "unknown subcommand 'bogus'"},
		{[]string{"run"}, 2, "", "Usage: ai-specs mcp"},
		{[]string{"run", "--help"}, 0, "Usage: ai-specs mcp", ""},
		{[]string{"login", "-h"}, 0, "Usage: ai-specs mcp", ""},
		{[]string{"run", "a", "b"}, 2, "", "unexpected argument 'b'"},
		{[]string{"run", "a", "--nope"}, 2, "", "unexpected argument '--nope'"},
		{[]string{"run", "a", "--root"}, 2, "", "unexpected argument '--root'"},
	}
	for _, tc := range cases {
		code, stdout, stderr := runMCPTest(t, "", tc.args...)
		if code != tc.code || !strings.Contains(stdout, tc.stdout) || !strings.Contains(stderr, tc.stderr) {
			t.Errorf("%v: code=%d stdout=%q stderr=%q", tc.args, code, stdout, stderr)
		}
		if tc.stdout == "" && stdout != "" {
			t.Errorf("%v: wrote to stdout, which is the MCP stream: %q", tc.args, stdout)
		}
	}
}

func TestMCPRootForms(t *testing.T) {
	root := mcpProject(t, "[mcp.ok]\ncommand = 'true'\n")
	for _, args := range [][]string{
		{"run", "ok", "--root", root},
		{"run", "--root=" + root, "ok"},
	} {
		if code, _, stderr := runMCPTest(t, "", args...); code != 0 {
			t.Errorf("%v: %d %s", args, code, stderr)
		}
	}
}

func TestMCPUnknownServerListsTheKnownOnes(t *testing.T) {
	root := mcpProject(t, "[mcp.zeta]\ncommand = 'true'\n\n[mcp.alpha]\ncommand = 'true'\n")
	for _, verb := range []string{"run", "login", "logout"} {
		code, stdout, stderr := runMCPTest(t, "", verb, "nope", "--root", root)
		if code != 1 || stdout != "" || !strings.Contains(stderr, `no MCP server "nope"`) || !strings.Contains(stderr, "(known: alpha, zeta)") {
			t.Errorf("%s: code=%d stderr=%q", verb, code, stderr)
		}
	}
}

func TestMCPMissingVariableNamesTheCommandToSetIt(t *testing.T) {
	root := mcpProject(t, "[mcp.web]\ntype = 'http'\nurl = 'http://127.0.0.1:1'\nheaders = { X-Key = '${MCPT_ABSENT}' }\n")
	for _, verb := range []string{"run", "login", "logout"} {
		code, stdout, stderr := runMCPTest(t, "", verb, "web", "--root", root)
		if code != 1 || stdout != "" || !strings.Contains(stderr, "MCPT_ABSENT has no value") || !strings.Contains(stderr, "ai-specs credentials set MCPT_ABSENT") {
			t.Errorf("%s: code=%d stderr=%q", verb, code, stderr)
		}
	}
}

func TestMCPLocalServerEnvPrecedence(t *testing.T) {
	root := mcpProject(t, `[mcp.local]
command = 'sh'
args = ['-c', 'for v in A B C LITERAL; do printenv "$v"; done']
env = { A = '${MCPT_PROC}', B = '${MCPT_FILE}', C = '${MCPT_CRED}', LITERAL = 'plain' }
`)
	t.Setenv("MCPT_PROC", "from-process")
	t.Setenv("MCPT_FILE", "")
	t.Setenv("MCPT_CRED", "")
	t.Setenv("A", "stale")
	mcpWrite(t, filepath.Join(root, "ai-specs.env"), "MCPT_PROC=from-file\nMCPT_FILE=from-file\n")
	store := credentials.Store{Dir: credentials.DefaultDir()}
	for _, name := range []string{"MCPT_PROC", "MCPT_FILE", "MCPT_CRED"} {
		if err := store.Set(name, "from-credentials"); err != nil {
			t.Fatal(err)
		}
	}
	code, stdout, stderr := runMCPTest(t, "", "run", "local", "--root", root)
	if code != 0 || stdout != "from-process\nfrom-file\nfrom-credentials\nplain\n" || stderr != "" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestMCPLocalServerKeepsStdinExitCodeAndWarnsAboutMissing(t *testing.T) {
	root := mcpProject(t, "[mcp.local]\ncommand = 'sh'\nargs = ['-c', 'cat; exit 7']\nenv = { A = '${MCPT_ABSENT}' }\n")
	code, stdout, stderr := runMCPTest(t, "hello\n", "run", "local", "--root", root)
	if code != 7 || stdout != "hello\n" || !strings.Contains(stderr, "MCPT_ABSENT has no value") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestMCPMissingCommandGives127(t *testing.T) {
	root := mcpProject(t, "[mcp.local]\ncommand = 'ai-specs-no-such-server'\n")
	code, stdout, stderr := runMCPTest(t, "", "run", "local", "--root", root)
	if code != 127 || stdout != "" || !strings.Contains(stderr, "ai-specs-no-such-server is not installed or not on PATH") {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
}

func TestMCPMissingCommandGivenAsAPathIs127(t *testing.T) {
	root := mcpProject(t, "[mcp.local]\ncommand = '/nonexistent/server'\n")
	code, _, stderr := runMCPTest(t, "", "run", "local", "--root", root)
	if code != 127 {
		t.Fatalf("code=%d want 127, stderr=%q", code, stderr)
	}
}

// A "$word" inside a resolved value is data, not a variable of the entry: it
// must not be reported (and printed) as a missing one.
func TestMCPDollarInAResolvedValueIsNotReportedAsMissing(t *testing.T) {
	root := mcpProject(t, "[mcp.local]\ncommand = 'true'\nargs = ['${MCPT_DSN}']\n")
	t.Setenv("MCPT_DSN", "pa$SEEDEDtail")
	code, stdout, stderr := runMCPTest(t, "", "run", "local", "--root", root)
	if code != 0 || strings.Contains(stdout+stderr, "SEEDED") {
		t.Fatalf("part of a resolved value was printed: %d %q", code, stderr)
	}
}

// A name does not always tell: the value is checked before it reaches the
// process list.
func TestMCPRefusesASecretValueInTheCommandLine(t *testing.T) {
	root := mcpProject(t, "[mcp.local]\ncommand = 'echo'\nargs = ['--db=${MCPT_DATABASE_URL}']\n")
	for value, leaks := range map[string]bool{
		"postgres://u:hunter2@db/x":        true,
		"host=db password=hunter2":         true,
		"https://db/x?api_key=hunter2":     true,
		"github_pat_hunter2hunter2hunter2": true,
		"postgres://localhost/x":           false,
		"postgres://u@db/x":                false,
		"/Users/me/sk-notes":               false,
	} {
		t.Setenv("MCPT_DATABASE_URL", value)
		code, stdout, stderr := runMCPTest(t, "", "run", "local", "--root", root)
		if strings.Contains(stderr, value) {
			t.Errorf("%s: the value was printed: %q", value, stderr)
		}
		if leaks && (code != 1 || stdout != "" || !strings.Contains(stderr, "MCPT_DATABASE_URL")) {
			t.Errorf("%s: code=%d stdout=%q stderr=%q; want a refusal that names the variable", value, code, stdout, stderr)
		}
		if !leaks && (code != 0 || stdout != "--db="+value+"\n") {
			t.Errorf("%s: code=%d stdout=%q stderr=%q; want it to run", value, code, stdout, stderr)
		}
	}
}

// The Dock's PATH has sh but not what the script or an absolute command calls.
func TestMCPSystemPATHIsCompletedFromTheLoginShell(t *testing.T) {
	root := mcpProject(t, `[mcp.local]
command = 'sh'
args = ['-c', 'ai-specs-test-tool']
[mcp.extends]
command = 'sh'
args = ['-c', 'PATH="$PATH:/opt/x" ai-specs-test-tool']
[mcp.env]
command = 'sh'
args = ['-c', 'ai-specs-test-tool']
env = { PATH = '/opt/x:${PATH}' }
[mcp.bare]
command = 'sh'
args = ['-c', 'ai-specs-test-tool']
env = { PATH = '/opt/x:$PATH' }
`)
	bin := t.TempDir()
	mcpWrite(t, filepath.Join(bin, "ai-specs-test-tool"), "#!/bin/sh\necho found\n")
	shell := filepath.Join(t.TempDir(), "login-shell")
	mcpWrite(t, shell, "#!/bin/sh\nPATH='"+bin+":/usr/bin:/bin'\nshift\neval \"$1\"\n")
	for _, path := range []string{shell, filepath.Join(bin, "ai-specs-test-tool")} {
		if err := os.Chmod(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SHELL", shell)
	for _, name := range []string{"local", "extends", "env", "bare"} {
		t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")
		if code, stdout, stderr := runMCPTest(t, "", "run", name, "--root", root); code != 0 || stdout != "found\n" {
			t.Errorf("%s with the system PATH: code=%d stdout=%q stderr=%q", name, code, stdout, stderr)
		}
	}
	// A PATH the user set is left alone.
	t.Setenv("PATH", t.TempDir()+":/usr/bin:/bin")
	if code, stdout, _ := runMCPTest(t, "", "run", "local", "--root", root); code != 127 || stdout != "" {
		t.Errorf("own PATH: code=%d stdout=%q, want the script's 127", code, stdout)
	}
}

// An agent need not export PWD; the launcher knows the directory.
func TestMCPWorkingDirectoryWithoutPWD(t *testing.T) {
	root := mcpProject(t, "[mcp.local]\ncommand = 'echo'\nargs = ['${PWD}', 'x $PATH']\n")
	t.Setenv("PWD", "")
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runMCPTest(t, "", "run", "local", "--root", root)
	if code != 0 || stdout != dir+" x $PATH\n" || stderr != "" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestMCPShellScriptKeepsItsOwnVariables(t *testing.T) {
	root := mcpProject(t, "[mcp.local]\ncommand = 'sh'\nargs = ['-c', 'D=ok; echo ${D} ${MCPT_API_KEY}']\n")
	t.Setenv("MCPT_API_KEY", "")
	mcpWrite(t, filepath.Join(root, "ai-specs.env"), "MCPT_API_KEY=from-file\n")
	code, stdout, stderr := runMCPTest(t, "", "run", "local", "--root", root)
	if code != 0 || stdout != "ok from-file\n" || stderr != "" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

const mcpInit = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}` + "\n"

func TestMCPRunBridgesAnHTTPServerWithoutPrintingValues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") != "SEEDED-GOOD" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{}}`)
	}))
	defer srv.Close()
	root := mcpProject(t, "[mcp.web]\ntype = 'http'\nurl = '${MCPT_URL}/mcp'\nheaders = { X-Key = '${MCPT_KEY}' }\n")
	t.Setenv("MCPT_URL", srv.URL+"/")
	t.Setenv("MCPT_KEY", "SEEDED-GOOD")
	code, stdout, stderr := runMCPTest(t, mcpInit, "run", "web", "--root", root)
	if code != 0 || stdout != `{"jsonrpc":"2.0","id":1,"result":{}}`+"\n" || stderr != "" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	t.Setenv("MCPT_KEY", "SEEDED-BAD")
	code, stdout, stderr = runMCPTest(t, mcpInit, "run", "web", "--root", root)
	if code != 0 || !strings.Contains(stdout, "check the value of MCPT_KEY, MCPT_URL") || strings.Contains(stdout+stderr, "SEEDED") || strings.Contains(stdout+stderr, srv.URL) {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

// An OAuth server that registers clients needs no [oauth] table, so before the
// first login the 401 is the only chance to name `ai-specs mcp login`.
func TestMCPRunSuggestsLoginForARegisteringOAuthServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="/.well-known/oauth-protected-resource"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	root := mcpProject(t, "[mcp.web]\ntype = 'http'\nurl = '${MCPT_URL}/mcp'\n")
	t.Setenv("MCPT_URL", srv.URL)
	_, stdout, _ := runMCPTest(t, mcpInit, "run", "web", "--root", root)
	if !strings.Contains(stdout, "ai-specs mcp login web") {
		t.Fatalf("stdout=%q, want the login command", stdout)
	}
}

func TestMCPRunWithOAuthClientAsksToLogIn(t *testing.T) {
	root := mcpProject(t, "[mcp.web]\ntype = 'http'\nurl = 'http://127.0.0.1:1'\noauth = { client_id = 'cid', client_secret = '${MCPT_SECRET}' }\n")
	t.Setenv("MCPT_SECRET", "SEEDED-SECRET")
	code, stdout, stderr := runMCPTest(t, mcpInit, "run", "web", "--root", root)
	if code != 0 || !strings.Contains(stdout, "not logged in; run: ai-specs mcp login web") || strings.Contains(stdout+stderr, "SEEDED") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = runMCPTest(t, "", "logout", "web", "--root", root)
	if code != 0 || stdout != "mcp web: there was no login\n" || stderr != "" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestMCPLoginRefusesServersWithoutOAuth(t *testing.T) {
	root := mcpProject(t, "[mcp.local]\ncommand = 'true'\n\n[mcp.key]\ntype = 'http'\nurl = 'http://127.0.0.1:1'\nheaders = { X-Key = 'k' }\n")
	for _, name := range []string{"local", "key"} {
		code, _, stderr := runMCPTest(t, "", "login", name, "--root", root)
		if code != 1 || !strings.Contains(stderr, "does not use an OAuth login") {
			t.Errorf("%s: code=%d stderr=%q", name, code, stderr)
		}
	}
}
