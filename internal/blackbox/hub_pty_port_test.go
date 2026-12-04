// Ported from tests/test_hub.py: the 12 PTY-driven cases that drive the hub under a
// real pseudo-terminal (the 13th, test_extra_args_appended, is carried by
// TestHubTuiRecipeAddUsesPicker). Built on the RunPTY harness and the hubTui*
// helpers of hub_tui_pty_test.go; every run has a timeout, so a hung hub fails.
package blackbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const hubPtyTimeout = 45 * time.Second

func hubPtyAppend(t *testing.T, w hubTuiWorkspace, body string) {
	t.Helper()
	path := filepath.Join(w.root, "ai-specs", "ai-specs.toml")
	WriteFile(t, path, strings.TrimRight(ReadFile(t, path), "\n ")+"\n\n"+body+"\n")
}

func hubPtyRecipes(t *testing.T, w hubTuiWorkspace, ids ...string) {
	t.Helper()
	for _, id := range ids {
		PopulateCatalog(t, w.home, id, initTuiPTYRecipe(id, strings.ToUpper(id[len(id)-1:]), ""))
	}
}

// hubPtySegment is the ANSI-stripped text between the first start marker and the next
// end marker; a missing marker fails instead of slicing garbage.
func hubPtySegment(t *testing.T, out, start, end string) string {
	t.Helper()
	i := strings.Index(out, start)
	if i < 0 {
		t.Fatalf("marker %q never drawn; output:\n%q", start, initTuiPTYStrip(out))
	}
	j := strings.Index(out[i:], end)
	if j < 0 {
		t.Fatalf("marker %q never drawn after %q; output:\n%q", end, start, initTuiPTYStrip(out))
	}
	return initTuiPTYStrip(out[i : i+j])
}

// hubPtyRecipePicker opens Recipes, takes the entry `downs` below Add, and accepts the picker.
func hubPtyRecipePicker(prompt string, downs int) []PTYStage {
	return append([]PTYStage{
		{Marker: hubTuiMenu, Payload: hubTuiDowns(4) + hubTuiEnter},
		{Marker: "Recipes: ", Payload: hubTuiDowns(downs) + hubTuiEnter},
		{Marker: prompt, Payload: hubTuiEnter},
		{Marker: hubTuiPause, Payload: hubTuiEnter},
	}, hubTuiQuitStages()...)
}

func TestHubPtyPortGatingInitializedTTYOpensMenu(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.run(t, hubPtyTimeout, hubTuiQuitStages())
	initTuiWantHas(t, "output", res.Output, hubTuiMenu)
}

func TestHubPtyPortGatingUninitializedTTYOffersInit(t *testing.T) {
	w := hubTuiNew(t, true)
	res := w.run(t, hubPtyTimeout, []PTYStage{{Marker: "Run the init wizard now?", Payload: "n\n"}})
	initTuiWantHas(t, "output", res.Output, "Run the init wizard now?")
}

func TestHubPtyPortDelegateRunnerHelpResumes(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.run(t, hubPtyTimeout, append([]PTYStage{
		{Marker: hubTuiMenu, Payload: hubTuiDowns(9) + hubTuiEnter}, // Help
		{Marker: hubTuiPause, Payload: hubTuiEnter},
	}, hubTuiQuitStages()...))
	initTuiWantHas(t, "output", res.Output, "Usage: ai-specs", "done")
}

// The Agents picker opens, names the supported agents, aborts on Ctrl-C with no
// traceback and returns to the menu (which then quits).
func hubPtyAgentsPickerAbort(t *testing.T) {
	t.Helper()
	w := hubTuiInitialized(t)
	res := w.run(t, hubPtyTimeout, append([]PTYStage{
		{Marker: hubTuiMenu, Payload: hubTuiDowns(2) + hubTuiEnter}, // Agents
		{Marker: "Select agents to enable:", Payload: "\x03"},
	}, hubTuiQuitStages()...))
	initTuiWantHas(t, "output", res.Output, "Select agents to enable:", "claude")
	initTuiWantLacks(t, "output", res.Output, "Traceback")
	if res.Code != 0 {
		t.Errorf("exit %d, want 0 after quitting from the menu", res.Code)
	}
}

func TestHubPtyPortAgentsPickerOpensAndAborts(t *testing.T) { hubPtyAgentsPickerAbort(t) }

// pick_many's empty-options branch is unreachable (the Agents picker always offers the
// fixed agent list); the nearest observable is the populated picker, as in Python.
func TestHubPtyPortPickManyPopulatedPickerAborts(t *testing.T) { hubPtyAgentsPickerAbort(t) }

func TestHubPtyPortRecipeAddKeepsAvailableOnly(t *testing.T) {
	w := hubTuiNew(t, false)
	hubPtyRecipes(t, w, "conv-a", "conv-b", "conv-c")
	w.init(t)
	hubPtyAppend(t, w, "[recipes.conv-b]\nenabled = true")
	res := w.run(t, hubPtyTimeout, hubPtyRecipePicker("Recipe to add:", 1))
	seg := hubPtySegment(t, res.Output, "Recipe to add:", hubTuiPause)
	initTuiWantHas(t, "add picker", seg, "conv-a")
	initTuiWantLacks(t, "add picker", seg, "conv-b")
}

func TestHubPtyPortRecipeRemoveKeepsInstalledAndDisabled(t *testing.T) {
	w := hubTuiNew(t, false)
	hubPtyRecipes(t, w, "conv-a", "conv-b", "conv-c")
	w.init(t)
	hubPtyAppend(t, w, "[recipes.conv-b]\nenabled = true\n\n[recipes.conv-c]\nenabled = false")
	res := w.run(t, hubPtyTimeout, hubPtyRecipePicker("Recipe to remove:", 2))
	seg := hubPtySegment(t, res.Output, "Recipe to remove:", hubTuiPause)
	initTuiWantHas(t, "remove picker", seg, "conv-b", "conv-c")
	initTuiWantLacks(t, "remove picker", seg, "conv-a")
	// Removing conv-b actually edited the manifest.
	initTuiWantLacks(t, "manifest", w.manifest(t), "[recipes.conv-b]")
}

// A catalog whose only recipe is broken offers nothing to add; the hub says so and goes on.
func TestHubPtyPortEmptyAndAllErrorCatalogOffersNothing(t *testing.T) {
	w := hubTuiNew(t, false)
	PopulateCatalog(t, w.home, "conv-broken", "not [valid toml")
	w.init(t)
	res := w.run(t, hubPtyTimeout, append([]PTYStage{
		{Marker: hubTuiMenu, Payload: hubTuiDowns(4) + hubTuiEnter},
		{Marker: "Recipes: ", Payload: hubTuiDown + hubTuiEnter},
		{Marker: "No catalog recipes available to add.", Payload: hubTuiEnter},
	}, hubTuiQuitStages()...))
	initTuiWantHas(t, "output", res.Output, "No catalog recipes available to add.")
	initTuiWantLacks(t, "output", res.Output, "Traceback")
}

// An empty catalog makes pick_one return nothing without crashing; the menu comes back.
func TestHubPtyPortPickOneEmptyReturnsNone(t *testing.T) {
	w := hubTuiNew(t, false)
	w.init(t)
	res := w.run(t, hubPtyTimeout, append([]PTYStage{
		{Marker: hubTuiMenu, Payload: hubTuiDowns(4) + hubTuiEnter},
		{Marker: "Recipes: ", Payload: hubTuiDown + hubTuiEnter},
		{Marker: "No catalog recipes available to add.", Payload: hubTuiEnter},
	}, hubTuiQuitStages()...))
	initTuiWantHas(t, "output", res.Output, "No catalog recipes available to add.")
	initTuiWantLacks(t, "output", res.Output, "Traceback")
	if res.Code != 0 {
		t.Errorf("exit %d, want 0", res.Code)
	}
}

// The errored recipe is excluded, the installed one is excluded, the available one is
// offered and chosen by its real id.
func TestHubPtyPortMixedStatusPartitionPreservesIDs(t *testing.T) {
	w := hubTuiNew(t, false)
	PopulateCatalog(t, w.home, "conv-err", "not [valid toml")
	hubPtyRecipes(t, w, "conv-avail", "conv-inst")
	w.init(t)
	hubPtyAppend(t, w, "[recipes.conv-inst]\nenabled = true")
	res := w.run(t, hubPtyTimeout, hubPtyRecipePicker("Recipe to add:", 1))
	seg := hubPtySegment(t, res.Output, "Recipe to add:", hubTuiPause)
	initTuiWantHas(t, "add picker", seg, "conv-avail")
	initTuiWantLacks(t, "add picker", seg, "conv-inst", "conv-err")
	initTuiWantHas(t, "manifest", w.manifest(t), "[recipes.conv-avail]")
}

func hubPtySeedSkill(t *testing.T, dir, name, desc string) {
	t.Helper()
	WriteFile(t, filepath.Join(dir, "SKILL.md"), "---\nname: "+name+"\ndescription: "+desc+"\n---\n# "+name+"\n")
}

func TestHubPtyPortSkillsPartitionBundledLocalRecipeDep(t *testing.T) {
	w := hubTuiInitialized(t)
	skills := filepath.Join(w.root, "ai-specs", "skills")
	hubPtySeedSkill(t, filepath.Join(skills, "conv-my-local"), "conv-my-local", "local only skill")
	// A local skill whose id is CLI-bundled lands in the bundled bucket.
	hubPtySeedSkill(t, filepath.Join(skills, "skill-creator"), "skill-creator", "bundled dup")
	cache := CacheProjectDir(t, w.root, w.home)
	hubPtySeedSkill(t, filepath.Join(cache, ".recipe", "conv-demo", "skills", "conv-recipe-skill"), "conv-recipe-skill", "from recipe")
	hubPtySeedSkill(t, filepath.Join(cache, ".deps", "conv-dep1", "skills", "conv-dep-skill"), "conv-dep-skill", "from dep")
	res := w.run(t, hubPtyTimeout, append([]PTYStage{
		{Marker: hubTuiMenu, Payload: hubTuiDowns(3) + hubTuiEnter}, // Skills
		{Marker: "Skills: ", Payload: hubTuiEnter},                  // List skills
		{Marker: hubTuiPause, Payload: hubTuiEnter},
	}, hubTuiQuitStages()...))
	i := strings.Index(res.Output, "Skills: ")
	if i < 0 {
		t.Fatalf("Skills submenu never drawn:\n%q", initTuiPTYStrip(res.Output))
	}
	window := initTuiPTYStrip(res.Output[i:])
	segment := func(start, end string) string {
		a := strings.Index(window, start)
		if a < 0 {
			t.Fatalf("%q not in:\n%s", start, window)
		}
		b := strings.Index(window[a+1:], end)
		if b < 0 {
			t.Fatalf("%q not after %q in:\n%s", end, start, window)
		}
		return window[a : a+1+b]
	}
	bundled := segment("Bundled (CLI-shipped)", "Local / vendored")
	initTuiWantHas(t, "bundled", bundled, "skill-creator")
	initTuiWantLacks(t, "bundled", bundled, "conv-my-local")
	local := segment("Local / vendored", "Provided by recipes")
	initTuiWantHas(t, "local", local, "conv-my-local")
	initTuiWantLacks(t, "local", local, "skill-creator")
	initTuiWantHas(t, "recipe", segment("Provided by recipes", "Registered deps"), "conv-recipe-skill")
	initTuiWantHas(t, "dep", segment("Registered deps", hubTuiPause), "conv-dep-skill")
}

// Confirm-yes at the init offer proceeds into the wizard, which Ctrl-C then aborts.
func TestHubPtyPortConfirmYesOpensInitWizard(t *testing.T) {
	w := hubTuiNew(t, false)
	res := w.run(t, hubPtyTimeout, []PTYStage{
		{Marker: "Run the init wizard now?", Payload: "y\n"},
		{Marker: "Project name:", Payload: "\x03"},
	})
	initTuiWantHas(t, "output", res.Output, "Run the init wizard now?", "Project name:")
	initTuiWantLacks(t, "output", res.Output, "Traceback")
	if _, err := os.Stat(filepath.Join(w.root, "ai-specs", "ai-specs.toml")); err == nil {
		t.Errorf("aborting the wizard must not write a manifest")
	}
}

// Enter at the pause resumes the loop; Ctrl-D (EOF) at the next pause ends the hub.
func TestHubPtyPortPauseEnterResumesAndEOFEnds(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.run(t, hubPtyTimeout, []PTYStage{
		{Marker: hubTuiMenu, Payload: hubTuiDowns(9) + hubTuiEnter}, // Help
		{Marker: hubTuiPause, Payload: hubTuiEnter},
		{Marker: hubTuiMenu, Payload: hubTuiDown + hubTuiEnter}, // Doctor
		{Marker: hubTuiPause, Payload: "\x04"},
	})
	initTuiWantHas(t, "output", res.Output, "Usage: ai-specs")
	initTuiWantLacks(t, "output", res.Output, "Traceback")
	if res.Code != 0 {
		t.Errorf("exit %d, want 0 after EOF at the pause", res.Code)
	}
}
