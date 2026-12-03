// Real pseudo-terminal coverage for the interactive paths of `recipe add`.
//
// Closes the gap recorded in odd/tasks/suite-go-4-recipes.md (L5): the six
// `TestRecipeAddTTY*`/`NonTTY*` ports in recipe_add_test.go run over pipes and
// only pin the non-interactive contract. These tests drive the same prompts
// ("Configure now?", the dep gate's "Configure anyway?", the env offer) through
// RunPTY. The prompt markers come from internal/cli/recipe.go (runRecipeAddVerb),
// internal/deps/gate.go (Gate) and internal/tui/tui.go (Confirm).
//
// The TUI redraws text prompts with ANSI escapes, so interactive assertions pin
// stable substrings plus the exit code and the exact manifest text, never the
// full terminal transcript.
package blackbox

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const recipeAddTTYTimeout = 45 * time.Second

// A hermetic PATH: "jinna" is absent and "sh" is present, whatever the developer installed.
const recipeAddTTYPath = "/usr/bin:/bin"

const recipeAddTTYDepConfigRecipe = "[recipe]\nid = \"jinna-flow\"\nname = \"Jinna Flow\"\n" +
	"description = \"Desc\"\nversion = \"1.0.0\"\n\n" +
	"[[deps.cli]]\nbinary = \"jinna\"\npurpose = \"Jinna provider CLI\"\nrequired = true\n" +
	"install_url = \"https://github.com/example/jinna/releases/latest\"\n" +
	recipeAddBoardIDConfig

// Same shape, but the required binary exists on the hermetic PATH.
const recipeAddTTYPresentDepRecipe = "[recipe]\nid = \"jinna-flow\"\nname = \"Jinna Flow\"\n" +
	"description = \"Desc\"\nversion = \"1.0.0\"\n\n" +
	"[[deps.cli]]\nbinary = \"sh\"\npurpose = \"POSIX shell\"\nrequired = true\n" +
	recipeAddBoardIDConfig

// recipeAddTTYPlaceholder is the manifest `recipe add` leaves before any answer lands.
const recipeAddTTYPlaceholder = recipeAddManifest +
	"\n[recipes.jinna-flow]\nenabled = true\n\n[recipes.jinna-flow.config]\nboard_id = \"\"  # REQUIRED\n"

const recipeAddTTYWritten = recipeAddManifest +
	"\n[recipes.jinna-flow]\nenabled = true\n\n[recipes.jinna-flow.config]\nboard_id = \"abc\"  # REQUIRED\n"

// recipeAddTTYRun runs `recipe add <id>` under a pty, answering the staged prompts.
func recipeAddTTYRun(t *testing.T, project, id, home string, stages []PTYStage) PTYResult {
	t.Helper()
	return RunPTY(t, PTYSpec{
		Argv:    []string{binary, "recipe", "add", id, project},
		Dir:     project,
		Home:    home,
		Env:     map[string]string{"PATH": recipeAddTTYPath},
		Stages:  stages,
		Timeout: recipeAddTTYTimeout,
	})
}

func recipeAddTTYWantExit(t *testing.T, res PTYResult, want int) {
	t.Helper()
	if res.Code != want {
		t.Fatalf("exit %d, want %d; output:\n%q", res.Code, want, res.Output)
	}
}

// The gate's "Configure anyway?" confirm is declined: the wizard never opens and no value is written.
func TestRecipeAddTTYGateDeclineSkipsWizardAndWritesNothing(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"jinna-flow": recipeAddTTYDepConfigRecipe})
	res := recipeAddTTYRun(t, project, "jinna-flow", home, []PTYStage{
		{Marker: "Configure now?", Payload: "\r"},
		{Marker: "Configure anyway?", Payload: "n\r"},
	})

	recipeAddTTYWantExit(t, res, 0)
	recipeAddWantContains(t, "output", res.Output,
		"Configure now? (Y/n) yes",
		"1 required CLI tool(s) missing. Configure anyway? (y/N) no",
		"Skipped jinna-flow (missing CLI deps)")
	recipeAddWantAbsent(t, "output", res.Output, "jinna-flow.board_id", "Next steps:")
	recipeAddWantText(t, recipeAddManifestText(t, project), recipeAddTTYPlaceholder)
}

// Accepting the gate's confirm continues into the config wizard, whose answer is written back.
func TestRecipeAddTTYGateAcceptRunsWizardAndWritesValue(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"jinna-flow": recipeAddTTYDepConfigRecipe})
	res := recipeAddTTYRun(t, project, "jinna-flow", home, []PTYStage{
		{Marker: "Configure now?", Payload: "\r"},
		{Marker: "Configure anyway?", Payload: "y\r"},
		{Marker: "jinna-flow.board_id", Payload: "abc\r"},
	})

	recipeAddTTYWantExit(t, res, 0)
	recipeAddWantContains(t, "output", res.Output,
		"Configure anyway? (y/N) yes", "jinna-flow.board_id (required, string)")
	recipeAddWantAbsent(t, "output", res.Output, "Skipped jinna-flow")
	recipeAddWantText(t, recipeAddManifestText(t, project), recipeAddTTYWritten)
}

// A required CLI dep that is on PATH never reaches the question: the wizard opens straight away.
func TestRecipeAddTTYAvailableDepSkipsGateQuestion(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"jinna-flow": recipeAddTTYPresentDepRecipe})
	res := recipeAddTTYRun(t, project, "jinna-flow", home, []PTYStage{
		{Marker: "Configure now?", Payload: "\r"},
		{Marker: "jinna-flow.board_id", Payload: "abc\r"},
	})

	recipeAddTTYWantExit(t, res, 0)
	recipeAddWantAbsent(t, "output", res.Output, "Configure anyway?", "Skipped jinna-flow")
	recipeAddWantText(t, recipeAddManifestText(t, project), recipeAddTTYWritten)
}

// Declining "Configure now?" ends the add with the deferral line and no gate.
func TestRecipeAddTTYDeclineConfigureNowDefersToConfigureRecipes(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"jinna-flow": recipeAddTTYDepConfigRecipe})
	res := recipeAddTTYRun(t, project, "jinna-flow", home, []PTYStage{
		{Marker: "Configure now?", Payload: "n\r"},
	})

	recipeAddTTYWantExit(t, res, 0)
	recipeAddWantContains(t, "output", res.Output,
		"Configure now? (Y/n) no", "You can configure later with: ai-specs configure-recipes")
	recipeAddWantAbsent(t, "output", res.Output, "Configure anyway?", "jinna-flow.board_id", "Next steps:")
	recipeAddWantText(t, recipeAddManifestText(t, project), recipeAddTTYPlaceholder)
}

// With no config fields, a declined gate prints the install guidance; the env offer is then declined too.
func TestRecipeAddTTYGateDeclineWithoutConfigPrintsInstallGuidance(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"jinna-flow": recipeAddJinnaRecipe})
	res := recipeAddTTYRun(t, project, "jinna-flow", home, []PTYStage{
		{Marker: "Configure now?", Payload: "\r"},
		{Marker: "Configure anyway?", Payload: "n\r"},
		{Marker: "Configure these values now?", Payload: "n\r"},
	})

	recipeAddTTYWantExit(t, res, 0)
	recipeAddWantContains(t, "output", res.Output,
		"  - jinna: https://github.com/example/jinna/releases/latest",
		"required CLI dependencies are still missing; install them and re-run, or continue with:",
		"  ai-specs configure-recipes")
	recipeAddWantText(t, recipeAddManifestText(t, project),
		recipeAddManifest+"\n[recipes.jinna-flow]\nenabled = true\n")
	if _, err := os.Stat(filepath.Join(project, "ai-specs.env")); err == nil {
		t.Errorf("ai-specs.env must not exist after the env offer was declined")
	}
}

// The MCP env scaffold: accepting the offer writes the typed value to ai-specs.env.
func TestRecipeAddTTYMCPEnvOfferWritesEnvFile(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{
		"mcp-recipe": recipeAddHeader("mcp-recipe", "MCP Recipe", "1.0.0") + recipeAddMCPBody,
	})
	res := recipeAddTTYRun(t, project, "mcp-recipe", home, []PTYStage{
		{Marker: "Configure now?", Payload: "\r"},
		{Marker: "Configure these values now?", Payload: "\r"},
		{Marker: "? VAR1", Payload: "secret\r"},
	})

	recipeAddTTYWantExit(t, res, 0)
	recipeAddWantContains(t, "output", res.Output, "Required environment variables", "VAR1 — required by test-mcp (mcp-recipe)")
	recipeAddWantContains(t, "ai-specs.env", ReadFile(t, filepath.Join(project, "ai-specs.env")), "VAR1=secret")
	recipeAddWantContains(t, "manifest", recipeAddManifestText(t, project), "[recipes.mcp-recipe]")
}

// Declining the offer leaves the add standing and writes no env file.
func TestRecipeAddTTYMCPEnvOfferDeclinedWritesNothing(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{
		"mcp-recipe": recipeAddHeader("mcp-recipe", "MCP Recipe", "1.0.0") + recipeAddMCPBody,
	})
	res := recipeAddTTYRun(t, project, "mcp-recipe", home, []PTYStage{
		{Marker: "Configure now?", Payload: "\r"},
		{Marker: "Configure these values now?", Payload: "n\r"},
	})

	recipeAddTTYWantExit(t, res, 0)
	recipeAddWantText(t, recipeAddManifestText(t, project),
		recipeAddManifest+"\n[recipes.mcp-recipe]\nenabled = true\n")
	if _, err := os.Stat(filepath.Join(project, "ai-specs.env")); err == nil {
		t.Errorf("ai-specs.env must not exist after the env offer was declined")
	}
}

// The piped counterpart of the declined run: no prompt is drawn, the guidance block is
// printed, and the manifest is byte-identical to what the declined interactive run leaves.
func TestRecipeAddTTYPipedCounterpartMatchesDeclinedInteractiveManifest(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"jinna-flow": recipeAddTTYDepConfigRecipe})
	res := recipeAddRun(t, project, "jinna-flow", home)

	recipeAddWantExit(t, res, 0)
	recipeAddWantContains(t, "stdout", res.Stdout, "Next steps:", "Configure required values: ai-specs configure-recipes")
	recipeAddWantAbsent(t, "output", res.Output(), "Configure now?", "Configure anyway?", "Skipped jinna-flow")
	recipeAddWantText(t, recipeAddManifestText(t, project), recipeAddTTYPlaceholder)
}
