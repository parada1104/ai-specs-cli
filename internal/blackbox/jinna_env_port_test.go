// Optional recipe env vars (odd/changes/jinna-recipe-fixes, S1/S2): a variable a
// recipe declares in env_optional is never demanded by the env offer and never
// warned about by doctor, while a required variable beside it still is. The
// fixture uses names unrelated to any one recipe, so the rule is proven general.
package blackbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const optionalEnvRecipe = "[recipe]\nid = \"opt-env\"\nname = \"Opt Env\"\n" +
	"description = \"Desc\"\nversion = \"1.0.0\"\n\n" +
	"[[provides.mcp]]\nid = \"opt-mcp\"\ncommand = \"opt-cmd\"\n" +
	"env = { OPENPROJECT_AUTH = \"$OPENPROJECT_AUTH\", OPT_REGION = \"$OPT_REGION\", REQ_TOKEN = \"$REQ_TOKEN\" }\n" +
	"env_optional = [\"OPENPROJECT_AUTH\", \"OPT_REGION\"]\n"

// optionalEnvProject enables the fixture recipe through the real `recipe add`.
func optionalEnvProject(t *testing.T) (project, home string) {
	t.Helper()
	project = recipeAddProject(t, recipeAddManifest, nil)
	home = recipeAddHome(t, map[string]string{"opt-env": optionalEnvRecipe})
	recipeAddWantExit(t, recipeAddRun(t, project, "opt-env", home), 0)
	return project, home
}

func TestOptionalEnvDoctorWarnsOnlyForTheRequiredVariable(t *testing.T) {
	project, home := optionalEnvProject(t)
	res := RunWith(t, project, Options{Home: home}, "doctor")

	out := res.Output()
	recipeAddWantContains(t, "doctor", out, "missing/empty in ai-specs.env: REQ_TOKEN")
	recipeAddWantAbsent(t, "doctor", out, "OPENPROJECT_AUTH", "OPT_REGION")
}

func TestOptionalEnvDoctorIsGreenOnceTheRequiredVariableIsSet(t *testing.T) {
	project, home := optionalEnvProject(t)
	WriteFile(t, filepath.Join(project, "ai-specs.env"), "REQ_TOKEN=secret\n")
	res := RunWith(t, project, Options{Home: home}, "doctor")

	out := res.Output()
	recipeAddWantAbsent(t, "doctor", out, "missing/empty in ai-specs.env")
	recipeAddWantContains(t, "doctor", out, "ai-specs.env has 1 required MCP env key(s)")
}

func TestOptionalEnvOfferPromptsOnlyForTheRequiredVariable(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"opt-env": optionalEnvRecipe})
	res := RunPTY(t, PTYSpec{
		Argv: []string{binary, "recipe", "add", "opt-env", project},
		Dir:  project,
		Home: home,
		Env:  map[string]string{"PATH": recipeAddTTYPath},
		Stages: []PTYStage{
			{Marker: "Configure now?", Payload: "\r"},
			{Marker: "Configure these values now?", Payload: "\r"},
			{Marker: "? REQ_TOKEN", Payload: "secret\r"},
		},
		Timeout: 15 * time.Second,
	})

	recipeAddTTYWantExit(t, res, 0)
	recipeAddWantContains(t, "output", res.Output, "REQ_TOKEN — required by opt-mcp (opt-env)")
	recipeAddWantAbsent(t, "output", res.Output, "? OPENPROJECT_AUTH", "? OPT_REGION", "OPENPROJECT_AUTH — required", "OPT_REGION — required")
	envFile, err := os.ReadFile(filepath.Join(project, "ai-specs.env"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(envFile); !strings.Contains(got, "REQ_TOKEN=secret") || strings.Contains(got, "OPENPROJECT_AUTH") || strings.Contains(got, "OPT_REGION") {
		t.Errorf("ai-specs.env must carry only REQ_TOKEN, got:\n%s", got)
	}
}
