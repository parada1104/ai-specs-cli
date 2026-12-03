// Real pseudo-terminal coverage for the `ai-specs init --tui` wizard.
//
// Ports the PTY classes of tests/test_init_tui.py (TestInitTuiPTYE2E,
// TopologyWizardNodeTests, TestConfigureRecipesStep) onto RunPTY. The prompt
// markers are the wizard's own prompt texts in internal/cli/initwizard.go:
// "Project name:" (:193), "Repo topology for worktree-flow:" (:205), "Select
// agents to enable:" (:223), "Select recipes to enable:" (:245), "Configure
// <id> now?" (:290) and "Write ai-specs.toml with these choices?" (:347).
//
// The TUI redraws prompts with ANSI escapes, so interactive assertions pin
// stable substrings of the ANSI-stripped output plus the exit code and the
// manifest the run leaves, never the full terminal transcript.
package blackbox

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	initTuiPTYTimeout = 60 * time.Second

	initTuiPTYName    = "Project name"
	initTuiPTYTopo    = "Repo topology"
	initTuiPTYAgents  = "Select agents"
	initTuiPTYRecipes = "Select recipes"
	initTuiPTYConfirm = "Write ai-specs"

	initTuiPTYCtrlC = "\x03"
	initTuiPTYEOF   = "\x04"
	initTuiPTYDown  = "\x1b[B"
	initTuiPTYSpace = " "
	initTuiPTYEnter = "\n"
)

var initTuiPTYANSI = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

func initTuiPTYStrip(s string) string { return initTuiPTYANSI.ReplaceAllString(s, "") }

// initTuiPTYWorkspace is one wizard run's isolated project, install root and TMPDIR.
type initTuiPTYWorkspace struct {
	project string
	home    string
	tmp     string
}

// initTuiPTYNew builds a workspace. catalog=true links the repository catalog;
// otherwise the catalog is empty and only the seeded recipes are offered.
func initTuiPTYNew(t *testing.T, catalog bool, name string, recipes map[string]string) initTuiPTYWorkspace {
	t.Helper()
	tmp := TempDir(t)
	home := isolatedHomeIn(t, tmp, catalog)
	for id, body := range recipes {
		PopulateCatalog(t, home, id, body)
	}
	project := filepath.Join(tmp, name)
	mustMkdir(t, project)
	return initTuiPTYWorkspace{project: project, home: home, tmp: tmp}
}

func (w initTuiPTYWorkspace) manifestPath() string {
	return filepath.Join(w.project, "ai-specs", "ai-specs.toml")
}

func (w initTuiPTYWorkspace) manifest(t *testing.T) string {
	t.Helper()
	return ReadFile(t, w.manifestPath())
}

// run drives `init --tui [extra...] <project>` under a pty.
func (w initTuiPTYWorkspace) run(t *testing.T, stages []PTYStage, extra ...string) PTYResult {
	t.Helper()
	argv := append([]string{binary, "init", "--tui"}, extra...)
	argv = append(argv, w.project)
	return RunPTY(t, PTYSpec{
		Argv: argv, Dir: w.project, Home: w.home, TmpDir: w.tmp,
		Stages: stages, Timeout: initTuiPTYTimeout,
	})
}

// runNamed is run with the name prefilled to "demo", as the recipe-config cases do.
func (w initTuiPTYWorkspace) runNamed(t *testing.T, stages []PTYStage) PTYResult {
	t.Helper()
	return w.run(t, stages, "--name", "demo")
}

func initTuiPTYWantExit(t *testing.T, res PTYResult, want int) {
	t.Helper()
	if res.Code != want {
		t.Fatalf("exit %d, want %d; output:\n%q", res.Code, want, initTuiPTYStrip(res.Output))
	}
}

func initTuiPTYWantContains(t *testing.T, res PTYResult, subs ...string) {
	t.Helper()
	plain := initTuiPTYStrip(res.Output)
	for _, sub := range subs {
		if !strings.Contains(plain, sub) {
			t.Errorf("output missing %q; output:\n%q", sub, plain)
		}
	}
}

func initTuiPTYWantAbsent(t *testing.T, res PTYResult, subs ...string) {
	t.Helper()
	plain := initTuiPTYStrip(res.Output)
	for _, sub := range subs {
		if strings.Contains(plain, sub) {
			t.Errorf("output must not contain %q; output:\n%q", sub, plain)
		}
	}
}

func initTuiPTYWantNoManifest(t *testing.T, w initTuiPTYWorkspace, res PTYResult) {
	t.Helper()
	if _, err := os.Stat(w.manifestPath()); err == nil {
		t.Errorf("manifest must not exist; output:\n%q", initTuiPTYStrip(res.Output))
	}
}

func initTuiPTYWantManifest(t *testing.T, w initTuiPTYWorkspace, want string) {
	t.Helper()
	if got := w.manifest(t); got != want {
		t.Errorf("manifest:\n%q\nwant:\n%q", got, want)
	}
}

// initTuiPTYRecipe is the minimal catalog recipe the Python _recipe_toml built.
func initTuiPTYRecipe(id, name, extra string) string {
	return "[recipe]\nid = \"" + id + "\"\nname = \"" + name + "\"\n" +
		"description = \"test recipe " + id + "\"\nversion = \"1.0.0\"\n" + extra
}

const initTuiPTYGateModeConfig = "[config.gate_mode]\nrequired = false\ntype = \"string\"\n" +
	"enum = [\"always\", \"ask\", \"off\"]\ndefault = \"always\"\n"

// initTuiPTYThroughAgents accepts the name prefill, the topology default and the default agents.
func initTuiPTYThroughAgents() []PTYStage {
	return []PTYStage{
		{Marker: initTuiPTYName, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYTopo, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYAgents, Payload: initTuiPTYEnter},
	}
}

// initTuiPTYManifest is the staged manifest the wizard writes (init_tui.TOML_HEADER layout).
// recipeBlocks are complete `[recipes.<id>]` blocks, each ending in a blank line.
func initTuiPTYManifest(name, topology string, agents []string, recipeBlocks ...string) string {
	quoted := make([]string, len(agents))
	for i, agent := range agents {
		quoted[i] = `"` + agent + `"`
	}
	out := "# ai-specs.toml — project root manifest (generated by ai-specs init --tui).\n#\n" +
		"# Canonical surface: [project], [agents], [recipes.<id>], [[deps]],\n" +
		"# [[bindings]], [mcp.<name>], [brief]. See docs/ai-specs-toml.md.\n#\n" +
		"# Local skills under ai-specs/skills/<name>/ are autodiscovered.\n\n" +
		"[project]\nname = \"" + name + "\"\nsubrepos = []\nrepo_topology = \"" + topology + "\"\n\n" +
		"[agents]\nenabled = [" + strings.Join(quoted, ", ") + "]\n\n"
	if len(recipeBlocks) > 0 {
		out += "# Recipes — named bundles from catalog/recipes/<id>/\n" + strings.Join(recipeBlocks, "")
	}
	return out + "# [[deps]] — add with: ai-specs skills add <url>\n" +
		"# [mcp.*]  — optional MCP servers; distributed by sync-agent\n"
}

func initTuiPTYRecipeBlock(id string) string { return "[recipes." + id + "]\nenabled = true\n\n" }

var initTuiPTYDefaultAgents = []string{"claude", "cursor", "opencode"}

// ---- TestInitTuiPTYE2E: the real wizard against the repository catalog ----

// Enter through every question: defaults give the default agents and the session-context recipe.
func TestInitTuiPTYE2EAcceptDefaultsWritesTomlWithDefaultRecipes(t *testing.T) {
	w := initTuiPTYNew(t, true, "proj", nil)
	res := w.run(t, append(initTuiPTYThroughAgents(),
		PTYStage{Marker: initTuiPTYRecipes, Payload: initTuiPTYEnter},
		PTYStage{Marker: initTuiPTYConfirm, Payload: initTuiPTYEnter}))
	initTuiPTYWantExit(t, res, 0)
	initTuiPTYWantContains(t, res, "tui:     yes", "(from TUI)")
	initTuiPTYWantManifest(t, w, initTuiPTYManifest("proj", "auto", initTuiPTYDefaultAgents,
		initTuiPTYRecipeBlock("session-context")))
}

// Ctrl-A Ctrl-K clears the prefilled name, then a custom name is typed.
func TestInitTuiPTYE2ECustomNameWritesToml(t *testing.T) {
	w := initTuiPTYNew(t, true, "proj", nil)
	res := w.run(t, []PTYStage{
		{Marker: initTuiPTYName, Payload: "\x01\x0bmy-app\n"},
		{Marker: initTuiPTYTopo, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYAgents, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYRecipes, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYConfirm, Payload: initTuiPTYEnter},
	})
	initTuiPTYWantExit(t, res, 0)
	initTuiPTYWantManifest(t, w, initTuiPTYManifest("my-app", "auto", initTuiPTYDefaultAgents,
		initTuiPTYRecipeBlock("session-context")))
}

// Declining the final confirm is a cancel: exit 1 and nothing is written.
func TestInitTuiPTYE2EDeclineConfirmNoToml(t *testing.T) {
	w := initTuiPTYNew(t, true, "proj", nil)
	res := w.run(t, append(initTuiPTYThroughAgents(),
		PTYStage{Marker: initTuiPTYRecipes, Payload: initTuiPTYEnter},
		PTYStage{Marker: initTuiPTYConfirm, Payload: "n\n"}))
	initTuiPTYWantExit(t, res, 1)
	initTuiPTYWantContains(t, res, "ai-specs init: cancelled")
	initTuiPTYWantNoManifest(t, w, res)
}

// Ctrl-C (\x03) reaches the prompt as a byte because the wizard's raw mode clears ISIG.
func TestInitTuiPTYE2ECtrlCAtPromptCancelsCleanly(t *testing.T) {
	w := initTuiPTYNew(t, true, "proj", nil)
	res := w.run(t, []PTYStage{{Marker: initTuiPTYName, Payload: initTuiPTYCtrlC}})
	initTuiPTYWantExit(t, res, 1)
	initTuiPTYWantContains(t, res, "ai-specs init: cancelled")
	initTuiPTYWantNoManifest(t, w, res)
}

// EOF on the emptied name line aborts exactly like Ctrl-C: same exit code, message and no manifest.
func TestInitTuiPTYE2EEOFAtPromptCancelsLikeCtrlC(t *testing.T) {
	w := initTuiPTYNew(t, true, "proj", nil)
	// Ctrl-D only aborts an empty line, so clear the prefill (Ctrl-A Ctrl-K) first.
	res := w.run(t, []PTYStage{{Marker: initTuiPTYName, Payload: "\x01\x0b" + initTuiPTYEOF}})
	initTuiPTYWantExit(t, res, 1)
	initTuiPTYWantContains(t, res, "ai-specs init: cancelled")
	initTuiPTYWantNoManifest(t, w, res)
}

// Arrow-down plus space in the agents checkbox adds codex (index 3) and pi (index 6).
func TestInitTuiPTYE2ECheckboxToggleChangesAgentSelection(t *testing.T) {
	w := initTuiPTYNew(t, true, "proj", nil)
	toggle := strings.Repeat(initTuiPTYDown, 3) + initTuiPTYSpace +
		strings.Repeat(initTuiPTYDown, 3) + initTuiPTYSpace + initTuiPTYEnter
	res := w.run(t, []PTYStage{
		{Marker: initTuiPTYName, Payload: "\x01\x0bcustom-app\n"},
		{Marker: initTuiPTYTopo, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYAgents, Payload: toggle},
		{Marker: initTuiPTYRecipes, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYConfirm, Payload: initTuiPTYEnter},
	})
	initTuiPTYWantExit(t, res, 0)
	initTuiPTYWantManifest(t, w, initTuiPTYManifest("custom-app", "auto",
		[]string{"claude", "cursor", "opencode", "codex", "pi"}, initTuiPTYRecipeBlock("session-context")))
}

func TestInitTuiPTYE2ECtrlCDuringCheckboxCancelsCleanly(t *testing.T) {
	w := initTuiPTYNew(t, true, "proj", nil)
	res := w.run(t, []PTYStage{
		{Marker: initTuiPTYName, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYTopo, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYAgents, Payload: initTuiPTYCtrlC},
	})
	initTuiPTYWantExit(t, res, 1)
	initTuiPTYWantContains(t, res, "ai-specs init: cancelled")
	initTuiPTYWantNoManifest(t, w, res)
}

// ---- TopologyWizardNodeTests: topology is a [project] field, never recipe config ----

func initTuiPTYWorktreeFlow(t *testing.T) initTuiPTYWorkspace {
	t.Helper()
	return initTuiPTYNew(t, false, "demo-proj", map[string]string{
		"worktree-flow": initTuiPTYRecipe("worktree-flow", "Worktree Flow", initTuiPTYGateModeConfig),
	})
}

// "standalone" is picked with one ArrowDown past the auto row; the recipe config carries only gate_mode.
func TestInitTuiPTYTopologyRendersAsProjectFieldNotRecipeConfig(t *testing.T) {
	w := initTuiPTYWorktreeFlow(t)
	res := w.runNamed(t, []PTYStage{
		{Marker: initTuiPTYName, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYTopo, Payload: initTuiPTYDown + initTuiPTYEnter},
		{Marker: initTuiPTYAgents, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYRecipes, Payload: initTuiPTYSpace + initTuiPTYEnter},
		{Marker: "Configure worktree-flow", Payload: initTuiPTYEnter},
		{Marker: "gate_mode", Payload: initTuiPTYEnter},
		{Marker: initTuiPTYConfirm, Payload: initTuiPTYEnter},
	})
	initTuiPTYWantExit(t, res, 0)
	initTuiPTYWantManifest(t, w, initTuiPTYManifest("demo", "standalone", initTuiPTYDefaultAgents,
		"[recipes.worktree-flow]\nenabled = true\n\n[recipes.worktree-flow.config]\ngate_mode = \"always\"\n\n"))
}

// The topology prompt lists the detected value first; declining the recipe config leaves it unconfigured.
func TestInitTuiPTYRunWizardAsksTopologyAndWritesOverride(t *testing.T) {
	w := initTuiPTYWorktreeFlow(t)
	res := w.runNamed(t, []PTYStage{
		{Marker: initTuiPTYName, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYTopo, Payload: initTuiPTYDown + initTuiPTYEnter},
		{Marker: initTuiPTYAgents, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYRecipes, Payload: initTuiPTYSpace + initTuiPTYEnter},
		{Marker: "Configure worktree-flow", Payload: "n\n"},
		{Marker: initTuiPTYConfirm, Payload: initTuiPTYEnter},
	})
	initTuiPTYWantExit(t, res, 0)
	initTuiPTYWantContains(t, res, "Repo topology for worktree-flow:", "standalone (detected)")
	initTuiPTYWantManifest(t, w, initTuiPTYManifest("demo", "standalone", initTuiPTYDefaultAgents,
		initTuiPTYRecipeBlock("worktree-flow")))
}

// ---- TestConfigureRecipesStep: the per-recipe configure step ----

// Answering "n" to "Configure <id> now?" never opens the field wizard.
func TestInitTuiPTYConfigureRecipesSkipLater(t *testing.T) {
	w := initTuiPTYNew(t, false, "demo-proj", map[string]string{
		"cfg-later": initTuiPTYRecipe("cfg-later", "Cfg Later",
			"[config.base_branch]\nrequired = false\ntype = \"string\"\ndefault = \"main\"\n"+
				"help_text = \"Base branch for PRs\"\n"),
	})
	res := w.runNamed(t, []PTYStage{
		{Marker: initTuiPTYName, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYTopo, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYAgents, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYRecipes, Payload: initTuiPTYSpace + initTuiPTYEnter},
		{Marker: "Configure cfg-later", Payload: "n\n"},
		{Marker: initTuiPTYConfirm, Payload: initTuiPTYEnter},
	})
	initTuiPTYWantExit(t, res, 0)
	initTuiPTYWantManifest(t, w, initTuiPTYManifest("demo", "auto", initTuiPTYDefaultAgents,
		initTuiPTYRecipeBlock("cfg-later")))
	// The field wizard never ran, so its help text was never rendered.
	initTuiPTYWantAbsent(t, res, "Base branch for PRs")
}

func initTuiPTYDepRecipe(t *testing.T, id, name, purpose string) initTuiPTYWorkspace {
	t.Helper()
	return initTuiPTYNew(t, false, "demo-proj", map[string]string{
		id: initTuiPTYRecipe(id, name, "[[deps.cli]]\nbinary = \"zzz-definitely-missing-binary\"\n"+
			"purpose = \""+purpose+"\"\nrequired = true\n"),
	})
}

// A missing required CLI dep goes through the dep gate: panel, "Configure anyway?" offer, then skip.
func TestInitTuiPTYConfigureRecipesUsesDepGateForCLIDeps(t *testing.T) {
	w := initTuiPTYDepRecipe(t, "dep-gate", "Dep Gate", "test dep gate")
	res := w.runNamed(t, []PTYStage{
		{Marker: initTuiPTYName, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYTopo, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYAgents, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYRecipes, Payload: initTuiPTYSpace + initTuiPTYEnter},
		{Marker: "Configure anyway", Payload: initTuiPTYEnter}, // default No: skip
		{Marker: initTuiPTYConfirm, Payload: initTuiPTYEnter},
	})
	initTuiPTYWantExit(t, res, 0)
	initTuiPTYWantContains(t, res, "zzz-definitely-missing-binary", "Configure anyway",
		"Skipped dep-gate", "missing CLI deps")
	initTuiPTYWantManifest(t, w, initTuiPTYManifest("demo", "auto", initTuiPTYDefaultAgents,
		initTuiPTYRecipeBlock("dep-gate")))
}

// After the gate returns, the wizard's raw mode is back: a keystroke typed with no newline is read
// silently. A terminal left cooked would echo "qqq" into the output.
func TestInitTuiPTYDepGateHandsTheTerminalBack(t *testing.T) {
	w := initTuiPTYDepRecipe(t, "dep-tail", "Dep Tail", "test dep tail")
	res := w.runNamed(t, []PTYStage{
		{Marker: initTuiPTYName, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYTopo, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYAgents, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYRecipes, Payload: initTuiPTYSpace + initTuiPTYEnter},
		{Marker: "Configure anyway", Payload: initTuiPTYEnter}, // default No: skip
		{Marker: "Skipped dep-tail", Payload: "qqq"},
		{Marker: initTuiPTYConfirm, Payload: initTuiPTYEnter},
	})
	initTuiPTYWantExit(t, res, 0)
	initTuiPTYWantContains(t, res, "Skipped dep-tail")
	initTuiPTYWantAbsent(t, res, "qqq")
	// The wizard completed: the gate did not swallow the terminal.
	initTuiPTYWantManifest(t, w, initTuiPTYManifest("demo", "auto", initTuiPTYDefaultAgents,
		initTuiPTYRecipeBlock("dep-tail")))
}
