// jinna-mcp-recipe is OpenProject's native streamable HTTP MCP with OAuth
// (odd/tasks/jinna-openproject-mcp.md, T3, S1, S2, S4, S7). These tests run the
// public ai-specs CLI and pin the rendered per-runtime entry, the env example,
// the absence of any jinna CLI requirement, and the tolerance of a stale mode key.
package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// jinnaOPEnvNames is the complete set of variables the recipe asks the user for.
var jinnaOPEnvNames = []string{"OPENPROJECT_BASE_URL", "OPENPROJECT_OAUTH_CLIENT_ID", "OPENPROJECT_OAUTH_CLIENT_SECRET"}

var jinnaOPEnvNameRe = regexp.MustCompile(`(?m)^#?\s*([A-Z][A-Z0-9_]*)=`)

// jinnaOPJSON parses an expected JSON literal so entries compare as data.
func jinnaOPJSON(t *testing.T, literal string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(literal), &out); err != nil {
		t.Fatalf("bad expected literal: %v", err)
	}
	return out
}

// jinnaOPWantEntry compares the whole rendered jinna entry: any command, env,
// environment or token key fails the comparison.
func jinnaOPWantEntry(t *testing.T, f *jinnaPortFx, rel string, want string) {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(ReadFile(t, filepath.Join(f.project, rel))), &doc); err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	servers, _ := doc["mcpServers"].(map[string]any)
	if servers == nil {
		servers, _ = doc["mcp"].(map[string]any)
	}
	got, _ := servers["jinna"].(map[string]any)
	if got == nil {
		t.Fatalf("%s has no jinna entry:\n%s", rel, ReadFile(t, filepath.Join(f.project, rel)))
	}
	if !reflect.DeepEqual(got, jinnaOPJSON(t, want)) {
		t.Errorf("%s jinna entry\n got: %v\nwant: %s", rel, got, want)
	}
}

// jinnaOPWantLauncher requires that rel starts jinna through `ai-specs mcp run`
// and carries neither the OpenProject address nor a variable reference.
func jinnaOPWantLauncher(t *testing.T, path string) {
	t.Helper()
	text := ReadFile(t, path)
	compact := stripNameRefs(strings.Join(strings.Fields(text), ""))
	if !strings.Contains(compact, `"mcp","run","jinna","--root",`) || strings.Contains(compact, "OPENPROJECT") {
		t.Errorf("%s must start jinna with ai-specs mcp run:\n%s", path, text)
	}
}

// nameRefRe is an env pair that forwards a variable by name, which Cursor needs.
var nameRefRe = regexp.MustCompile(`"[A-Z0-9_]+":"\$\{env:[A-Z0-9_]+\}",?`)

func stripNameRefs(compact string) string { return nameRefRe.ReplaceAllString(compact, "") }

var jinnaOPRuntimeFiles = []string{".mcp.json", ".cursor/mcp.json", "opencode.json", ".pi/mcp.json", ".omp/mcp.json"}

func TestJinnaOpenProjectMcpRendersHTTPOAuthPerRuntime(t *testing.T) {
	f := jinnaPortNew(t, "claude", "cursor", "opencode", "pi", "omp")
	f.wantExit(f.recipeAdd("tracker-flow"), 0)
	f.wantExit(f.cli(jinnaPortPathOpts{}, "recipe", "configure", "tracker-flow", "--set", "provider=jinna"), 0)
	res := f.sync(jinnaPortPathOpts{})
	f.wantExit(res, 0)

	for _, rel := range jinnaOPRuntimeFiles {
		t.Run(rel, func(t *testing.T) {
			jinnaOPWantLauncher(t, filepath.Join(f.project, rel))
		})
	}

	t.Run("ai-specs.env.example lists exactly the three OpenProject variables", func(t *testing.T) {
		text := ReadFile(t, filepath.Join(f.project, "ai-specs.env.example"))
		var names []string
		for _, m := range jinnaOPEnvNameRe.FindAllStringSubmatch(text, -1) {
			if strings.Contains(m[1], "OPENPROJECT") {
				names = append(names, m[1])
			}
		}
		if !reflect.DeepEqual(names, jinnaOPEnvNames) {
			t.Errorf("OpenProject env names = %v, want %v\n%s", names, jinnaOPEnvNames, text)
		}
		for _, stale := range []string{"OPENPROJECT_API_TOKEN", "OPENPROJECT_AUTH"} {
			if strings.Contains(text, stale) {
				t.Errorf("ai-specs.env.example must not mention %s:\n%s", stale, text)
			}
		}
	})
}

// Every runtime starts jinna through ai-specs, so no jinna CLI is ever needed
// and doctor names the missing login.
func TestJinnaOpenProjectMcpNeedsNoJinnaCLI(t *testing.T) {
	f := jinnaPortNew(t, "claude", "pi")
	f.wantExit(f.recipeAdd("tracker-flow"), 0)
	f.wantExit(f.cli(jinnaPortPathOpts{}, "recipe", "configure", "tracker-flow", "--set", "provider=jinna"), 0)
	res := f.sync(jinnaPortPathOpts{})
	f.wantExit(res, 0)
	if out := res.Stdout + res.Stderr; strings.Contains(out, "provider jinna") || strings.Contains(out, "unresolved") {
		t.Errorf("sync must not require the jinna CLI, output:\n%s", out)
	}
	if _, err := os.Stat(f.cacheBin()); err == nil {
		t.Errorf("no managed jinna provider may be installed, found %s", f.cacheBin())
	}
	for _, rel := range []string{".mcp.json", ".pi/mcp.json"} {
		jinnaOPWantLauncher(t, filepath.Join(f.project, rel))
	}

	_ = os.Remove(filepath.Join(f.home, "dist"))
	mustMkdir(t, filepath.Join(f.home, "dist"))
	if err := os.Symlink(binary, filepath.Join(f.home, "dist", "ai-specs")); err != nil {
		t.Fatal(err)
	}
	doctor := RunWith(t, f.project, Options{Home: f.home}, "doctor")
	f.wantExit(doctor, 0)
	if !strings.Contains(doctor.Stdout, "ai-specs mcp login jinna") {
		t.Errorf("doctor must name the login command:\n%s", doctor.Stdout)
	}
	for _, row := range jinnaPortDepRows(doctor.Stdout) {
		if strings.Contains(row.body, "jinna") {
			t.Errorf("doctor must not check a jinna CLI dependency: %s %s", row.sev, row.body)
		}
	}
}

// A public OAuth application has no secret to give: sync, doctor and the launcher
// treat the missing one as normal, while the client ID is still asked for.
func TestJinnaOpenProjectMcpWorksWithoutTheClientSecret(t *testing.T) {
	f := jinnaPortNew(t, "claude")
	f.wantExit(f.recipeAdd("tracker-flow"), 0)
	f.wantExit(f.cli(jinnaPortPathOpts{}, "recipe", "configure", "tracker-flow", "--set", "provider=jinna"), 0)
	run := func(args ...string) string {
		t.Helper()
		res := RunWith(t, f.project, Options{Home: f.home, NoProjectPath: true, Env: map[string]string{"PATH": f.pathFor(jinnaPortPathOpts{})},
			Stdin: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}` + "\n"}, args...)
		return res.Output()
	}
	const env = "OPENPROJECT_BASE_URL=http://127.0.0.1:1\n"

	WriteFile(t, filepath.Join(f.project, "ai-specs.env"), env+"OPENPROJECT_OAUTH_CLIENT_ID=cid\n")
	for _, args := range [][]string{{"sync", f.project}, {"doctor", f.project}, {"mcp", "run", "jinna", "--root", f.project}, {"mcp", "login", "jinna", "--root", f.project}} {
		if out := run(args...); strings.Contains(out, "OPENPROJECT_OAUTH_CLIENT_SECRET") || strings.Contains(out, "has no value") {
			t.Errorf("%v must not miss the client secret:\n%s", args, out)
		}
	}
	if out := run("mcp", "run", "jinna", "--root", f.project); !strings.Contains(out, "not logged in; run: ai-specs mcp login jinna") {
		t.Errorf("mcp run must get as far as the login:\n%s", out)
	}
	if text := ReadFile(t, filepath.Join(f.project, "ai-specs.env.example")); !strings.Contains(text, "OPENPROJECT_OAUTH_CLIENT_SECRET=  # optional for jinna") {
		t.Errorf("ai-specs.env.example must list the secret as optional:\n%s", text)
	}

	WriteFile(t, filepath.Join(f.project, "ai-specs.env"), env)
	if out := run("mcp", "run", "jinna", "--root", f.project); !strings.Contains(out, "OPENPROJECT_OAUTH_CLIENT_ID has no value") {
		t.Errorf("the client ID is still required:\n%s", out)
	}
}

// A manifest written before the native recipe still carries its mode key; sync
// must ignore the stale key instead of failing or switching endpoints.
func TestJinnaOpenProjectMcpIgnoresStaleModeKey(t *testing.T) {
	for _, mode := range []string{"local", "remote", "both"} {
		t.Run(mode, func(t *testing.T) {
			f := jinnaPortNew(t, "opencode")
			f.enable("tracker-flow")
			f.appendManifest("\n[recipes.tracker-flow.config]\nprovider = 'jinna'\nmode = '" + mode + "'\n")
			res := f.sync(jinnaPortPathOpts{})
			f.wantExit(res, 0)
			jinnaOPWantLauncher(t, filepath.Join(f.project, "opencode.json"))
			if strings.Contains(ReadFile(t, filepath.Join(f.project, "opencode.json")), "jinna-remote") {
				t.Errorf("the stale mode key must not register jinna-remote")
			}
		})
	}
}
