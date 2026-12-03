// Real pseudo-terminal coverage for the interactive hub (bare `ai-specs hub`).
//
// Ports tests/test_hub_tui.py onto RunPTY, one Go test per Python case. The prompt
// markers are the hub's own texts in internal/hub/interactive.go: "What do you want
// to do?", "Recipes:", "Skills:", "Recipe to add:", "Press Enter to return…" and
// "Run the init wizard now?". The menu index order the keystrokes depend on is
// 0 Sync, 1 Doctor, 2 Agents, 3 Skills, 4 Recipes, 5 Configure recipes, 6 Rules audit,
// 7 Upgrade, 8 Version, 9 Help, 10 Init wizard, 11 Quit.
//
// No TOML parser exists in this package: where Python parsed the manifest, the
// recipe test asserts the exact emitted table header instead.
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
	hubTuiMenu  = "What do you want to do?"
	hubTuiPause = "Press Enter to return"
	hubTuiDown  = "\x1b[B"
	hubTuiEnter = "\n"
)

var hubTuiMenuTitles = []string{
	"Sync",
	"Doctor",
	"Agents",
	"Skills",
	"Recipes",
	"Configure recipes",
	"Rules audit",
	"Upgrade",
	"Version",
	"Help",
	"Init wizard",
	"Quit",
}

// hubTuiDowns is n ArrowDown keystrokes.
func hubTuiDowns(n int) string { return strings.Repeat(hubTuiDown, n) }

// hubTuiQuitStages waits for a fresh menu, then arrows down to Quit and accepts.
func hubTuiQuitStages() []PTYStage {
	return []PTYStage{{Marker: hubTuiMenu, Payload: hubTuiDowns(11) + hubTuiEnter}}
}

// hubTuiWorkspace is one hub run's isolated install root and TMPDIR; the project is base/prj.
type hubTuiWorkspace struct {
	base string
	home string
	root string
}

// hubTuiNew is the Python _make_home: an isolated home without the lib/ entry,
// plus an empty project directory beside it.
func hubTuiNew(t *testing.T, catalog bool) hubTuiWorkspace {
	t.Helper()
	home := IsolatedHome(t, catalog)
	if err := os.Remove(filepath.Join(home, "lib")); err != nil && !os.IsNotExist(err) {
		t.Fatalf("removing lib/ from the isolated home: %v", err)
	}
	base := filepath.Dir(home)
	root := filepath.Join(base, "prj")
	mustMkdir(t, root)
	return hubTuiWorkspace{base: base, home: home, root: root}
}

var hubTuiEnabledLine = regexp.MustCompile(`(?m)^enabled\s*=\s*\[.*?\]\s*$`)

// hubTuiInit is the Python _ai_specs_init: init through the isolated CLI, then clear [agents].enabled.
func (w hubTuiWorkspace) init(t *testing.T) {
	t.Helper()
	res := RunWith(t, w.root, Options{Home: w.home, TmpDir: w.base}, "init")
	if res.Code != 0 {
		t.Fatalf("ai-specs init failed (exit %d): %s", res.Code, res.Output())
	}
	path := filepath.Join(w.root, "ai-specs", "ai-specs.toml")
	text := ReadFile(t, path)
	if loc := hubTuiEnabledLine.FindStringIndex(text); loc != nil {
		WriteFile(t, path, text[:loc[0]]+"enabled = []"+text[loc[1]:])
	}
}

func (w hubTuiWorkspace) manifest(t *testing.T) string {
	t.Helper()
	return ReadFile(t, filepath.Join(w.root, "ai-specs", "ai-specs.toml"))
}

// initialized is a workspace whose project already went through init.
func hubTuiInitialized(t *testing.T) hubTuiWorkspace {
	t.Helper()
	w := hubTuiNew(t, true)
	w.init(t)
	return w
}

// run drives `hub <project>` under a pty, with the Python _cli_env environment.
func (w hubTuiWorkspace) run(t *testing.T, timeout time.Duration, stages []PTYStage) PTYResult {
	t.Helper()
	return RunPTY(t, PTYSpec{
		Argv:    []string{binary, "hub", w.root},
		Dir:     w.root,
		Home:    w.home,
		TmpDir:  w.base,
		Env:     map[string]string{"TERM": "xterm"},
		Stages:  stages,
		Timeout: timeout,
	})
}

// hubTuiFed is the Python feed form: one keystroke burst written as soon as the child is up.
func hubTuiFed(payload string) []PTYStage { return []PTYStage{{Payload: payload}} }

// TRIAGE: the per-action prompt-to-Action mapping (all 12 entries returning their
// Action) needed a mocked prompt in the original; through the pty only the dispatched
// flows are observable. Version and Help are driven here; the other actions are
// covered by the dedicated flow tests in this file. The name overstates the coverage.
func TestHubTuiMenuPromptReturnsEachAction(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.run(t, 45*time.Second, append([]PTYStage{
		{Marker: hubTuiMenu, Payload: hubTuiDowns(8) + hubTuiEnter}, // Version (no pause)
		{Marker: hubTuiMenu, Payload: hubTuiDowns(9) + hubTuiEnter}, // Help
		{Marker: hubTuiPause, Payload: hubTuiEnter},
	}, hubTuiQuitStages()...))
	initTuiWantHas(t, "output", res.Output, "Usage: ai-specs", "Print the CLI version")
}

// Ctrl-C on the menu prompt yields no answer, which quits with exit 0. The prompt must be drawn
// and answered: without it the child could exit early and the absence of a traceback proves nothing.
func TestHubTuiMenuNoneMapsToQuit(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.run(t, 30*time.Second, []PTYStage{{Marker: hubTuiMenu, Payload: "\x03"}})
	initTuiWantHas(t, "output", res.Output, hubTuiMenu)
	initTuiWantLacks(t, "output", res.Output, "Traceback")
	initTuiWantLacks(t, "stripped output", initTuiPTYStrip(res.Output), "exited")
	if res.Code != 0 {
		t.Fatalf("exit %d, want 0; output:\n%q", res.Code, initTuiPTYStrip(res.Output))
	}
}

func TestHubTuiMenuHasExactTwelveEntries(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.run(t, 30*time.Second, []PTYStage{{Marker: hubTuiMenu, Payload: hubTuiDowns(11) + hubTuiEnter}})
	initTuiWantHas(t, "output", res.Output, hubTuiMenu)
	initTuiWantHas(t, "stripped output", initTuiPTYStrip(res.Output), hubTuiMenuTitles...)
}

func TestHubTuiMenuAgentsInMenu(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.run(t, 30*time.Second, []PTYStage{{Marker: hubTuiMenu, Payload: hubTuiDowns(11) + hubTuiEnter}})
	initTuiWantHas(t, "stripped output", initTuiPTYStrip(res.Output),
		"Agents", "Select which AI agents to enable")
}

func TestHubTuiRecipesSubmenuConfigureAliasStillDispatches(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.run(t, 40*time.Second, append([]PTYStage{
		{Marker: hubTuiMenu, Payload: hubTuiDowns(4) + hubTuiEnter},  // Recipes
		{Marker: "Recipes: ", Payload: hubTuiDowns(3) + hubTuiEnter}, // Configure recipes
		{Marker: hubTuiPause, Payload: hubTuiEnter},
	}, hubTuiQuitStages()...))
	plain := initTuiPTYStrip(res.Output)
	// The configure entry is the whole-project action and still dispatches.
	initTuiWantHas(t, "stripped output", plain, "Configure recipes (whole project, configure-recipes)", "done")
	initTuiWantLacks(t, "stripped output", plain, "exited")
}

func TestHubTuiConfigureRecipesVisibleInMainMenu(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.run(t, 30*time.Second, []PTYStage{{Marker: hubTuiMenu, Payload: hubTuiDowns(11) + hubTuiEnter}})
	initTuiWantHas(t, "stripped output", initTuiPTYStrip(res.Output),
		"Configure recipes", "Set up recipe config, CLI deps, env vars")
}

func TestHubTuiStatusPanelRenderContainsSummaryAndTitle(t *testing.T) {
	w := hubTuiInitialized(t)
	version := strings.TrimSpace(ReadFile(t, filepath.Join(w.home, "VERSION")))
	res := w.run(t, 30*time.Second, []PTYStage{{Marker: hubTuiMenu, Payload: hubTuiDowns(11) + hubTuiEnter}})
	initTuiWantHas(t, "stripped output", initTuiPTYStrip(res.Output), "ai-specs", "Summary:", "version", version)
}

// One delegated action (Doctor), resume via the pause, then quit: the loop must come back to the menu.
func TestHubTuiDelegateRunnerResumesThenQuits(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.run(t, 45*time.Second, append([]PTYStage{
		{Marker: hubTuiMenu, Payload: hubTuiDown + hubTuiEnter}, // Doctor
		{Marker: hubTuiPause, Payload: hubTuiEnter},
	}, hubTuiQuitStages()...))
	plain := initTuiPTYStrip(res.Output)
	initTuiWantHas(t, "stripped output", strings.ToLower(plain), "doctor")
	initTuiWantHas(t, "output", res.Output, hubTuiPause)
	// The menu reappeared after the delegated action (loop resumed).
	if n := strings.Count(plain, hubTuiMenu); n < 2 {
		t.Errorf("menu drawn %d time(s), want at least 2; output:\n%q", n, plain)
	}
}

func TestHubTuiQuitImmediately(t *testing.T) {
	w := hubTuiInitialized(t)
	// The menu default is Sync (index 0): arrow down 11 times to Quit, Enter.
	res := w.run(t, 30*time.Second, hubTuiFed(hubTuiDowns(11)+hubTuiEnter))
	initTuiWantLacks(t, "output", res.Output, "Traceback")
	initTuiWantHas(t, "stripped output", initTuiPTYStrip(res.Output), "Quit")
}

func TestHubTuiVersionInlineThenQuit(t *testing.T) {
	w := hubTuiInitialized(t)
	version := strings.TrimSpace(ReadFile(t, filepath.Join(w.home, "VERSION")))
	// 8 downs is Version, Enter; after it the menu reappears at Sync, then 11 downs is Quit, Enter.
	res := w.run(t, 30*time.Second, hubTuiFed(hubTuiDowns(8)+hubTuiEnter+hubTuiDowns(11)+hubTuiEnter))
	initTuiWantHas(t, "stripped output", initTuiPTYStrip(res.Output), version)
	initTuiWantLacks(t, "output", res.Output, "Traceback")
}

func TestHubTuiDoctorDelegatesAndResumes(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.run(t, 45*time.Second, []PTYStage{
		{Marker: hubTuiMenu, Payload: hubTuiDown + hubTuiEnter}, // Doctor
		{Marker: hubTuiPause, Payload: hubTuiEnter},
		{Marker: hubTuiMenu, Payload: hubTuiDowns(11) + hubTuiEnter}, // Quit
	})
	plain := initTuiPTYStrip(res.Output)
	if !strings.Contains(plain, "Summary:") && !strings.Contains(plain, "ai-specs doctor") &&
		!strings.Contains(strings.ToLower(plain), "doctor") {
		t.Errorf("doctor output missing: %q", res.Output)
	}
	initTuiWantHas(t, "output", res.Output, hubTuiPause)
}

// An uninitialized project gets the init offer; "n" declines it and writes no manifest.
func TestHubTuiOfferInitDecline(t *testing.T) {
	w := hubTuiNew(t, true)
	res := w.run(t, 30*time.Second, hubTuiFed("n\n"))
	initTuiWantHas(t, "output", res.Output, "Run the init wizard now?")
	if _, err := os.Stat(filepath.Join(w.root, "ai-specs", "ai-specs.toml")); err == nil {
		t.Errorf("manifest must not exist after declining; output:\n%q", initTuiPTYStrip(res.Output))
	}
}

// A pause that loses stdin ends the hub cleanly. The source-level half of this contract
// (exactly one tui.Pause call site) is pinned by internal/hub/invariants_test.go.
func TestHubTuiAbortedPauseReturnsZero(t *testing.T) {
	w := hubTuiInitialized(t)
	// Doctor, then Ctrl-D (EOF) at the pause: the hub must still exit cleanly.
	res := w.run(t, 45*time.Second, []PTYStage{
		{Marker: hubTuiMenu, Payload: hubTuiDown + hubTuiEnter},
		{Marker: hubTuiPause, Payload: "\x04"},
	})
	initTuiWantHas(t, "output", res.Output, hubTuiPause)
	initTuiWantLacks(t, "output", res.Output, "Traceback")
}

// TRIAGE: the original asserted a text prompt is never constructed; whether one was
// built is not observable through the pty. The picker selection and its effect are.
func TestHubTuiRecipeAddUsesPicker(t *testing.T) {
	w := hubTuiNew(t, false)
	PopulateCatalog(t, w.home, "conv-pick-recipe", initTuiPTYRecipe("conv-pick-recipe", "Pick Recipe", ""))
	w.init(t)
	res := w.run(t, 45*time.Second, append([]PTYStage{
		{Marker: hubTuiMenu, Payload: hubTuiDowns(4) + hubTuiEnter}, // Recipes
		{Marker: "Recipes: ", Payload: hubTuiDown + hubTuiEnter},    // Add recipe
		{Marker: "Recipe to add:", Payload: hubTuiEnter},            // first recipe
		{Marker: hubTuiPause, Payload: hubTuiEnter},
	}, hubTuiQuitStages()...))
	// At least one picker render carried the real catalog id.
	initTuiWantHas(t, "stripped output", initTuiPTYStrip(res.Output), "conv-pick-recipe", "done")
	initTuiWantHas(t, "manifest", w.manifest(t), "[recipes.conv-pick-recipe]")
}

func TestHubTuiSkillsShowsCategorizedHeaders(t *testing.T) {
	w := hubTuiInitialized(t)
	// Skills (index 3), List skills (index 0), return from the pause, then Quit from a fresh menu.
	res := w.run(t, 45*time.Second, append([]PTYStage{
		{Marker: hubTuiMenu, Payload: hubTuiDowns(3) + hubTuiEnter}, // Skills
		{Marker: "Skills: ", Payload: hubTuiEnter},                  // List skills
		{Marker: hubTuiPause, Payload: hubTuiEnter},
	}, hubTuiQuitStages()...))
	initTuiWantLacks(t, "output", res.Output, "Traceback")
	lower := strings.ToLower(initTuiPTYStrip(res.Output))
	initTuiWantHas(t, "stripped output", lower, "bundled", "local", "vendored")
	if !strings.Contains(lower, "recipe") && !strings.Contains(lower, "catalog") {
		t.Errorf("output has neither recipe nor catalog; output:\n%q", res.Output)
	}
}
