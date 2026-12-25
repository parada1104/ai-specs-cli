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
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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
		"Skipped jinna-flow (CLI deps not ready)")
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

// recipeAddTTYRunPath is recipeAddTTYRun over an explicit PATH.
func recipeAddTTYRunPath(t *testing.T, project, id, home, path string, stages []PTYStage) PTYResult {
	t.Helper()
	return RunPTY(t, PTYSpec{
		Argv:    []string{binary, "recipe", "add", id, project},
		Dir:     project,
		Home:    home,
		Env:     map[string]string{"PATH": path},
		Stages:  stages,
		Timeout: recipeAddTTYTimeout,
	})
}

// recipeAddTTYShOnlyPath is a hermetic PATH holding only `sh`: every CLI dep a
// vcs-flow provider names is then missing, so the gate's probe is fully determined.
func recipeAddTTYShOnlyPath(t *testing.T) string {
	t.Helper()
	dir := TempDir(t)
	if err := os.Symlink("/bin/sh", filepath.Join(dir, "sh")); err != nil {
		t.Fatalf("linking sh into the hermetic PATH: %v", err)
	}
	// git is a declared dep of the recipes under test; it is present so the
	// counts name only the provider CLIs.
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(git, filepath.Join(dir, "git")); err != nil {
		t.Fatalf("linking git into the hermetic PATH: %v", err)
	}
	return dir
}

// recipeAddTTYAfter is the transcript from the first marker on; the provider
// help line sits before that marker, so it never counts as an answer.
func recipeAddTTYAfter(output, marker string) string {
	i := strings.Index(output, marker)
	if i < 0 {
		return ""
	}
	return output[i:]
}

// recipeAddTTYDeclineInstalls declines the official-release offers: on Linux the
// gate offers gh, glab and jq even on a PATH without a package manager.
func recipeAddTTYDeclineInstalls(tools ...string) []PTYStage {
	if runtime.GOOS != "linux" {
		return nil
	}
	stages := make([]PTYStage, len(tools))
	for i, tool := range tools {
		stages[i] = PTYStage{Marker: "Install " + tool + " now?", Payload: "n\r"}
	}
	return stages
}

// recipeAddTTYVcsFlowAnswers answers the head of vcs-flow's ROB-15 tree: the
// provider (its branch key) comes first, right after "Configure now?", and the
// CLI gate follows it before any other field.
func recipeAddTTYVcsFlowAnswers(providerKeys string) []PTYStage {
	return []PTYStage{
		{Marker: "Configure now?", Payload: "\r"},
		{Marker: "vcs-flow.provider", Payload: providerKeys},
	}
}

// ROB-6 S3: vcs-flow's CLI deps follow the provider answered in the wizard, so the
// gate runs after the answer: a gitlab pick is never asked about gh.
func TestRecipeAddTTYVcsFlowGitlabPickNeverAsksAboutGh(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	stages := append(recipeAddTTYVcsFlowAnswers("j\r"), recipeAddTTYDeclineInstalls("glab", "jq")...) // github -> gitlab
	stages = append(stages, PTYStage{Marker: "Configure anyway?", Payload: "n\r"})
	res := recipeAddTTYRunPath(t, project, "vcs-flow", IsolatedHome(t, true), recipeAddTTYShOnlyPath(t), stages)

	recipeAddTTYWantExit(t, res, 0)
	after := recipeAddTTYAfter(res.Output, "vcs-flow.provider")
	if strings.Contains(after, "gh") {
		t.Errorf("gitlab pick mentions gh after the provider answer:\n%q", after)
	}
	recipeAddWantContains(t, "output", res.Output,
		"2 required CLI tool(s) missing. Configure anyway? (y/N) no",
		"Skipped vcs-flow (CLI deps not ready)")
}

// The github default keeps gating gh: the answer is taken first, then the gate probes gh.
func TestRecipeAddTTYVcsFlowGithubDefaultStillGatesGh(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	stages := append(recipeAddTTYVcsFlowAnswers("\r"), recipeAddTTYDeclineInstalls("gh")...) // keep github
	stages = append(stages, PTYStage{Marker: "Configure anyway?", Payload: "n\r"})
	res := recipeAddTTYRunPath(t, project, "vcs-flow", IsolatedHome(t, true), recipeAddTTYShOnlyPath(t), stages)

	recipeAddTTYWantExit(t, res, 0)
	recipeAddWantContains(t, "output", res.Output,
		"1 required CLI tool(s) missing. Configure anyway? (y/N) no",
		"Skipped vcs-flow (CLI deps not ready)")
	// The gate panel names the probed tools just before its question.
	panel := recipeAddTTYAfter(res.Output, "vcs-flow.provider")
	if i := strings.Index(panel, "Configure anyway?"); i >= 0 {
		panel = panel[:i]
	}
	if !strings.Contains(panel, "gh") {
		t.Errorf("github default did not gate gh:\n%q", panel)
	}
}

// configure-recipes walks the enabled recipes the same way: vcs-flow's wizard
// answers come first, then the gate probes the answered provider.
func TestConfigureRecipesVcsFlowGitlabPickNeverAsksAboutGh(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest+
		"\n[recipes.vcs-flow]\nenabled = true\n\n[recipes.vcs-flow.config]\n"+
		"provider = \"github\"\nbase_branch = \"main\"\nexpected_owner = \"\"\nauto_switch_account = false\n", nil)
	res := RunPTY(t, PTYSpec{
		Argv: []string{binary, "configure-recipes", project},
		Dir:  project,
		Home: IsolatedHome(t, true),
		Env:  map[string]string{"PATH": recipeAddTTYShOnlyPath(t)},
		Stages: append(append([]PTYStage{
			{Marker: "vcs-flow.auto_switch_account", Payload: "\r"},
			{Marker: "vcs-flow.base_branch", Payload: "\r"},
			{Marker: "vcs-flow.expected_owner", Payload: "\r"},
			{Marker: "vcs-flow.pr_template", Payload: "\r"},
			{Marker: "vcs-flow.provider", Payload: "j\r"}, // github -> gitlab
		}, recipeAddTTYDeclineInstalls("glab", "jq")...), PTYStage{Marker: "Configure anyway?", Payload: "n\r"}),
		Timeout: recipeAddTTYTimeout,
	})

	recipeAddTTYWantExit(t, res, 0)
	after := recipeAddTTYAfter(res.Output, "vcs-flow.provider")
	if strings.Contains(after, "gh") {
		t.Errorf("configure-recipes asked about gh after a gitlab pick:\n%q", after)
	}
	recipeAddWantContains(t, "output", res.Output,
		"2 required CLI tool(s) missing. Configure anyway? (y/N) no",
		"Skipped vcs-flow (CLI deps not ready)")
}
