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

func TestJinnaOpenProjectMcpRendersHTTPOAuthPerRuntime(t *testing.T) {
	f := jinnaPortNew(t, "claude", "cursor", "opencode", "pi", "omp")
	f.wantExit(f.recipeAdd(jinnaPortRecipeID), 0)
	f.wantExit(f.sync(jinnaPortPathOpts{}), 0)

	t.Run(".mcp.json", func(t *testing.T) {
		jinnaOPWantEntry(t, f, ".mcp.json",
			`{"type":"http","url":"${OPENPROJECT_BASE_URL}/mcp","timeout":30000,`+
				`"oauth":{"clientId":"${OPENPROJECT_OAUTH_CLIENT_ID}","callbackPort":8787}}`)
	})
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
	t.Run(".pi/mcp.json", func(t *testing.T) {
		jinnaOPWantEntry(t, f, filepath.Join(".pi", "mcp.json"),
			`{"type":"http","url":"${OPENPROJECT_BASE_URL}/mcp","timeout":30000,"auth":"oauth",`+
				`"oauth":{"clientId":"${OPENPROJECT_OAUTH_CLIENT_ID}","clientSecret":"${OPENPROJECT_OAUTH_CLIENT_SECRET}",`+
				`"scope":"mcp","redirectUri":"http://localhost:8787/callback"}}`)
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

func TestJinnaOpenProjectMcpNeedsNoJinnaCLI(t *testing.T) {
	f := jinnaPortNew(t, "claude")
	f.wantExit(f.recipeAdd(jinnaPortRecipeID), 0)
	res := f.sync(jinnaPortPathOpts{})
	f.wantExit(res, 0)
	if out := res.Stdout + res.Stderr; strings.Contains(out, "provider jinna") || strings.Contains(out, "unresolved") {
		t.Errorf("sync must not require the jinna CLI, output:\n%s", out)
	}
	if _, err := os.Stat(f.cacheBin()); err == nil {
		t.Errorf("no managed jinna provider may be installed, found %s", f.cacheBin())
	}
	jinnaOPWantEntry(t, f, ".mcp.json",
		`{"type":"http","url":"${OPENPROJECT_BASE_URL}/mcp","timeout":30000,`+
			`"oauth":{"clientId":"${OPENPROJECT_OAUTH_CLIENT_ID}","callbackPort":8787}}`)

	doctor := f.doctor(jinnaPortPathOpts{})
	f.wantExit(doctor, 0)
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
			f := jinnaPortNew(t, "claude")
			f.enable(jinnaPortRecipeID)
			f.appendManifest("\n[recipes." + jinnaPortRecipeID + ".config]\nmode = '" + mode + "'\n")
			res := f.sync(jinnaPortPathOpts{})
			f.wantExit(res, 0)
			jinnaOPWantEntry(t, f, ".mcp.json",
				`{"type":"http","url":"${OPENPROJECT_BASE_URL}/mcp","timeout":30000,`+
					`"oauth":{"clientId":"${OPENPROJECT_OAUTH_CLIENT_ID}","callbackPort":8787}}`)
			if _, ok := f.mcpServers(".mcp.json")["jinna-remote"]; ok {
				t.Errorf("the stale mode key must not register jinna-remote")
			}
		})
	}
}
