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

// jinnaOPWantNoEntry requires that rel, when sync wrote it at all, carries no
// jinna server.
func jinnaOPWantNoEntry(t *testing.T, path string) {
	t.Helper()
	text, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(text), "jinna") || strings.Contains(string(text), "OPENPROJECT") {
		t.Errorf("%s carries the jinna entry:\n%s", path, text)
	}
}

// jinnaOPOmitWarnings are the sync warnings for the runtimes that get no jinna entry.
var jinnaOPOmitWarnings = map[string]string{
	".mcp.json":    "Claude Code does not expand environment references in oauth; register it with `claude mcp add-json`",
	".pi/mcp.json": "Pi does not expand environment references in url or oauth; add it by hand",
}

func TestJinnaOpenProjectMcpRendersHTTPOAuthPerRuntime(t *testing.T) {
	f := jinnaPortNew(t, "claude", "cursor", "opencode", "pi", "omp")
	f.wantExit(f.recipeAdd("tracker-flow"), 0)
	f.wantExit(f.cli(jinnaPortPathOpts{}, "recipe", "configure", "tracker-flow", "--set", "provider=jinna"), 0)
	res := f.sync(jinnaPortPathOpts{})
	f.wantExit(res, 0)

	for rel, reason := range jinnaOPOmitWarnings {
		t.Run(rel+" omits jinna", func(t *testing.T) {
			jinnaOPWantNoEntry(t, filepath.Join(f.project, rel))
			out := res.Stdout + res.Stderr
			want := rel + ": " + reason
			if n := strings.Count(out, want); n != 1 || !strings.Contains(out, `! server "jinna" uses OAuth; not written to `) {
				t.Errorf("sync output has %d of %q:\n%s\n%s", n, want, res.Stdout, res.Stderr)
			}
		})
	}
	t.Run(".cursor/mcp.json", func(t *testing.T) {
		jinnaOPWantEntry(t, f, filepath.Join(".cursor", "mcp.json"),
			`{"type":"http","url":"${env:OPENPROJECT_BASE_URL}/mcp","timeout":30000,`+
				`"auth":{"CLIENT_ID":"${env:OPENPROJECT_OAUTH_CLIENT_ID}","CLIENT_SECRET":"${env:OPENPROJECT_OAUTH_CLIENT_SECRET}","scopes":["mcp"]}}`)
	})
	t.Run("opencode.json", func(t *testing.T) {
		jinnaOPWantEntry(t, f, "opencode.json",
			`{"type":"remote","url":"{env:OPENPROJECT_BASE_URL}/mcp","timeout":30000,`+
				`"oauth":{"clientId":"{env:OPENPROJECT_OAUTH_CLIENT_ID}","clientSecret":"{env:OPENPROJECT_OAUTH_CLIENT_SECRET}",`+
				`"scope":"mcp","callbackPort":8787,"redirectUri":"http://localhost:8787/callback"}}`)
	})
	t.Run(".omp/mcp.json", func(t *testing.T) {
		jinnaOPWantEntry(t, f, filepath.Join(".omp", "mcp.json"),
			`{"type":"http","url":"${OPENPROJECT_BASE_URL}/mcp","timeout":30000,`+
				`"oauth":{"clientId":"${OPENPROJECT_OAUTH_CLIENT_ID}","clientSecret":"${OPENPROJECT_OAUTH_CLIENT_SECRET}",`+
				`"scope":"mcp","redirectUri":"http://localhost:8787/callback","callbackPort":8787,"callbackPath":"/callback"}}`)
	})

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

// With only Claude Code and Pi enabled no runtime gets the jinna entry, and
// doctor requires neither config file.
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
	for rel := range jinnaOPOmitWarnings {
		jinnaOPWantNoEntry(t, filepath.Join(f.project, rel))
	}

	_ = os.Remove(filepath.Join(f.home, "dist"))
	mustMkdir(t, filepath.Join(f.home, "dist"))
	if err := os.Symlink(binary, filepath.Join(f.home, "dist", "ai-specs")); err != nil {
		t.Fatal(err)
	}
	doctor := RunWith(t, f.project, Options{Home: f.home}, "doctor")
	f.wantExit(doctor, 0)
	for _, check := range []string{"mcp-claude", "mcp-pi"} {
		if strings.Contains(doctor.Stdout, check) {
			t.Errorf("doctor must not check %s:\n%s", check, doctor.Stdout)
		}
	}
	for _, row := range jinnaPortDepRows(doctor.Stdout) {
		if strings.Contains(row.body, "jinna") {
			t.Errorf("doctor must not check a jinna CLI dependency: %s %s", row.sev, row.body)
		}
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
			jinnaOPWantEntry(t, f, "opencode.json",
				`{"type":"remote","url":"{env:OPENPROJECT_BASE_URL}/mcp","timeout":30000,`+
					`"oauth":{"clientId":"{env:OPENPROJECT_OAUTH_CLIENT_ID}","clientSecret":"{env:OPENPROJECT_OAUTH_CLIENT_SECRET}",`+
					`"scope":"mcp","callbackPort":8787,"redirectUri":"http://localhost:8787/callback"}}`)
			if strings.Contains(ReadFile(t, filepath.Join(f.project, "opencode.json")), "jinna-remote") {
				t.Errorf("the stale mode key must not register jinna-remote")
			}
		})
	}
}
