// Ported from tests/test_init_tui.py: the wizard's manifest rendering, the catalog picker and
// the init mode gating. The wizard cases need a terminal (init --tui opens a raw-mode key source),
// so they run under RunPTY; the gating cases run over pipes, where the wizard cannot open.
//
// No TOML parser exists in this package: where Python asserted parsed values, these tests
// assert the exact emitted manifest text instead.
package blackbox

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

const initTuiTimeout = 90 * time.Second

// Prompt markers shared by the wizard stages.
const (
	initTuiNName    = "Project name"
	initTuiNTopo    = "Repo topology"
	initTuiNAgents  = "Select agents"
	initTuiNRecipes = "Select recipes"
	initTuiNConfirm = "Write ai-specs"
)

var initTuiANSI = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

func initTuiPlain(s string) string { return initTuiANSI.ReplaceAllString(s, "") }

// initTuiRecipeBody is a minimal recipe.toml followed by extra.
func initTuiRecipeBody(id, name, extra string) string {
	return "[recipe]\nid = \"" + id + "\"\nname = \"" + name + "\"\n" +
		"description = \"test recipe " + id + "\"\nversion = \"1.0.0\"\n" + extra
}

// initTuiSandbox is a base temp dir, an isolated home with an EMPTY catalog and an empty target.
func initTuiSandbox(t *testing.T) (base, home, target string) {
	t.Helper()
	base = TempDir(t)
	home = isolatedHomeIn(t, base, false)
	target = filepath.Join(base, "demo-proj")
	mustMkdir(t, target)
	return base, home, target
}

// initTuiWizard runs `init --tui --name demo` under a pty with the staged answers.
func initTuiWizard(t *testing.T, base, home, target string, stages []PTYStage) PTYResult {
	t.Helper()
	return RunPTY(t, PTYSpec{
		Argv:    []string{binary, "init", "--tui", "--name", "demo", target},
		Dir:     target,
		Home:    home,
		TmpDir:  base,
		Stages:  stages,
		Timeout: initTuiTimeout,
	})
}

// initTuiPickRecipes answers name, topology and agents with defaults, then the recipe picker.
func initTuiPickRecipes(recipeKeys string, rest ...PTYStage) []PTYStage {
	stages := []PTYStage{
		{Marker: initTuiNName, Payload: "\n"},
		{Marker: initTuiNTopo, Payload: "\n"},
		{Marker: initTuiNAgents, Payload: "\n"},
		{Marker: initTuiNRecipes, Payload: recipeKeys},
	}
	return append(stages, rest...)
}

func initTuiWantExit(t *testing.T, res PTYResult, want int) {
	t.Helper()
	if res.Code != want {
		t.Fatalf("exit %d, want %d; output:\n%q", res.Code, want, initTuiPlain(res.Output))
	}
}

func initTuiManifest(t *testing.T, target string) string {
	t.Helper()
	return ReadFile(t, filepath.Join(target, "ai-specs", "ai-specs.toml"))
}

func initTuiWantHas(t *testing.T, what, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s missing %q:\n%s", what, want, text)
		}
	}
}

func initTuiWantLacks(t *testing.T, what, text string, unwanted ...string) {
	t.Helper()
	for _, bad := range unwanted {
		if strings.Contains(text, bad) {
			t.Errorf("%s must not contain %q:\n%s", what, bad, text)
		}
	}
}

// initTuiRecipeTables lists the [recipes.*] table headers in order.
func initTuiRecipeTables(text string) []string {
	var tables []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "[recipes.") {
			tables = append(tables, line)
		}
	}
	return tables
}

func TestInitTuiRenderManifestRoundtripTOML(t *testing.T) {
	base, home, target := initTuiSandbox(t)
	PopulateCatalog(t, home, "session-context", initTuiRecipeBody("session-context", "Session Context", ""))
	PopulateCatalog(t, home, "tdd-flow", initTuiRecipeBody("tdd-flow", "TDD Flow", ""))
	res := initTuiWizard(t, base, home, target, initTuiPickRecipes("\x1b[B \n", // keep session-context, add tdd-flow
		PTYStage{Marker: initTuiNConfirm, Payload: "\n"}))
	initTuiWantExit(t, res, 0)

	// Exact text stands in for tomllib.loads: name, agents, enabled recipes, no version key.
	text := initTuiManifest(t, target)
	initTuiWantHas(t, "manifest", text,
		"[project]\nname = \"demo\"\n",
		"[agents]\nenabled = [\"claude\", \"cursor\", \"opencode\"]\n",
		"[recipes.session-context]\nenabled = true\n\n[recipes.tdd-flow]\nenabled = true\n")
	initTuiWantLacks(t, "manifest", text, "version =")
}

func TestInitTuiRenderManifestDottedRecipeIDIsQuotedLiteralKey(t *testing.T) {
	base, home, target := initTuiSandbox(t)
	PopulateCatalog(t, home, "foo.bar", initTuiRecipeBody("foo.bar", "Dotted", ""))
	res := initTuiWizard(t, base, home, target, initTuiPickRecipes(" \n", // single recipe: toggle on, submit
		PTYStage{Marker: initTuiNConfirm, Payload: "\n"}))
	initTuiWantExit(t, res, 0)

	// The quoted header is one literal key (not foo -> bar), enabled, with no version key.
	text := initTuiManifest(t, target)
	initTuiWantHas(t, "manifest", text, "[recipes.\"foo.bar\"]\nenabled = true\n")
	initTuiWantLacks(t, "manifest", text, "version =", "[recipes.foo")
}

func TestInitTuiRenderManifestWritesConfigBlock(t *testing.T) {
	base, home, target := initTuiSandbox(t)
	PopulateCatalog(t, home, "cfg-one", initTuiRecipeBody("cfg-one", "Cfg One",
		"[config.auto_remove_merged]\nrequired = false\ntype = \"bool\"\ndefault = true\n\n"+
			"[config.gate_mode]\nrequired = false\ntype = \"string\"\n"+
			"enum = [\"always\", \"ask\", \"off\"]\ndefault = \"always\"\n"))
	res := initTuiWizard(t, base, home, target, initTuiPickRecipes(" \n", // select cfg-one
		PTYStage{Marker: "Configure cfg-one", Payload: "\n"},  // configure now
		PTYStage{Marker: "auto_remove_merged", Payload: "\n"}, // bool confirm, default true
		PTYStage{Marker: "gate_mode", Payload: "\n"},          // enum select, default "always"
		PTYStage{Marker: initTuiNConfirm, Payload: "\n"}))
	initTuiWantExit(t, res, 0)

	// Exact lines stand in for the parsed values: a bool true literal and the string "always".
	initTuiWantHas(t, "manifest", initTuiManifest(t, target),
		"[recipes.cfg-one.config]",
		"auto_remove_merged = true",
		"gate_mode = \"always\"")
}

func TestInitTuiRunWizardHarnessEnvFreshInitWritesRealTOMLAndOffersHarnessEnv(t *testing.T) {
	base, home, target := initTuiSandbox(t)
	// A recipe whose MCP preset declares a $VAR harness env reference.
	PopulateCatalog(t, home, "env-one", initTuiRecipeBody("env-one", "Env One",
		"[[provides.mcp]]\nid = \"test-mcp\"\ncommand = \"echo\"\n"+
			"env = { TRELLO_API_KEY = \"$TRELLO_API_KEY\" }\n"))
	res := initTuiWizard(t, base, home, target, initTuiPickRecipes(" \n", // select env-one
		PTYStage{Marker: initTuiNConfirm, Payload: "\n"},               // write manifest
		PTYStage{Marker: "Configure these values now?", Payload: "\n"}, // accept env offer
		PTYStage{Marker: "TRELLO_API_KEY", Payload: "trello-harness-value\n"}))
	plain := initTuiPlain(res.Output)
	initTuiWantExit(t, res, 0)

	// The real manifest existed before the offer: it could only collect vars by reading it.
	if _, err := os.Stat(filepath.Join(target, "ai-specs", "ai-specs.toml")); err != nil {
		t.Errorf("real manifest missing: %v", err)
	}
	initTuiWantHas(t, "output", plain, "Required environment variables")
	envFile := filepath.Join(target, "ai-specs.env")
	if _, err := os.Stat(envFile); err != nil {
		t.Fatalf("no harness env written (%v); output: %q", err, plain)
	}
	initTuiWantHas(t, "ai-specs.env", ReadFile(t, envFile), "TRELLO_API_KEY", "trello-harness-value")
	// The root .envrc managed block was part of the same offer.
	if _, err := os.Stat(filepath.Join(target, ".envrc")); err != nil {
		t.Errorf(".envrc missing: %v", err)
	}
}

func TestInitTuiCatalogRecipesSkipsBrokenRecipeTOML(t *testing.T) {
	base, home, target := initTuiSandbox(t)
	PopulateCatalog(t, home, "good-one", initTuiRecipeBody("good-one", "Good", ""))
	PopulateCatalog(t, home, "bad-one", "this is not toml {{{")
	res := initTuiWizard(t, base, home, target, initTuiPickRecipes(" \n", // good-one is the only offered recipe
		PTYStage{Marker: initTuiNConfirm, Payload: "\n"}))
	initTuiWantExit(t, res, 0)

	// The broken entry was skipped with a notice, not a crash.
	initTuiWantHas(t, "output", initTuiPlain(res.Output), "skip catalog recipe bad-one")
	if got := initTuiRecipeTables(initTuiManifest(t, target)); !reflect.DeepEqual(got, []string{"[recipes.good-one]"}) {
		t.Errorf("recipe tables = %q, want only good-one", got)
	}
}

func TestInitTuiCatalogRecipesHidesInternalTestRecipes(t *testing.T) {
	base, home, target := initTuiSandbox(t)
	PopulateCatalog(t, home, "good-one", initTuiRecipeBody("good-one", "Good", ""))
	PopulateCatalog(t, home, "test-fixture", initTuiRecipeBody("test-fixture", "Test Fixture", ""))
	res := initTuiWizard(t, base, home, target, initTuiPickRecipes(" \n",
		PTYStage{Marker: initTuiNConfirm, Payload: "\n"}))
	initTuiWantExit(t, res, 0)

	initTuiWantLacks(t, "output", initTuiPlain(res.Output), "test-fixture")
	if got := initTuiRecipeTables(initTuiManifest(t, target)); !reflect.DeepEqual(got, []string{"[recipes.good-one]"}) {
		t.Errorf("recipe tables = %q, want only good-one", got)
	}
}

// initTuiGateInit runs a non-interactive `init` (stdin is a closed pipe, never a TTY).
func initTuiGateInit(t *testing.T, home, target string, args ...string) Result {
	t.Helper()
	return RunWith(t, target, Options{Home: home}, append([]string{"init"}, args...)...)
}

// initTuiGateTarget is a fresh empty target dir named "target" and an isolated home with the catalog.
func initTuiGateTarget(t *testing.T) (home, target string) {
	t.Helper()
	base := TempDir(t)
	home = isolatedHomeIn(t, base, true)
	target = filepath.Join(base, "target")
	mustMkdir(t, target)
	return home, target
}

func initTuiWantClassic(t *testing.T, res Result) {
	t.Helper()
	if res.Code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", res.Code, res.Output())
	}
	initTuiWantHas(t, "stdout", res.Stdout, "tui:     no")
}

func TestInitTuiShellGatingNonTTYAutoIsClassic(t *testing.T) {
	home, target := initTuiGateTarget(t)
	initTuiWantClassic(t, initTuiGateInit(t, home, target))
	if _, err := os.Stat(filepath.Join(target, "ai-specs", "ai-specs.toml")); err != nil {
		t.Errorf("manifest missing: %v", err)
	}
}

func TestInitTuiShellGatingNoTUIFlagIsClassic(t *testing.T) {
	home, target := initTuiGateTarget(t)
	initTuiWantClassic(t, initTuiGateInit(t, home, target, "--no-tui"))
}

func TestInitTuiShellGatingNameSuppressesAutoTUI(t *testing.T) {
	home, target := initTuiGateTarget(t)
	initTuiWantClassic(t, initTuiGateInit(t, home, target, "--name", "named-app"))
	initTuiWantHas(t, "manifest", initTuiManifest(t, target), "name = \"named-app\"")
}

func TestInitTuiShellGatingForceSuppressesAutoTUI(t *testing.T) {
	home, target := initTuiGateTarget(t)
	initTuiWantClassic(t, initTuiGateInit(t, home, target, "--no-tui"))
	initTuiWantClassic(t, initTuiGateInit(t, home, target, "--force"))
}

// --tui with a non-TTY stdin: the wizard cannot open its key source, so init falls back to classic.
func TestInitTuiShellGatingTUIUnavailableFallsBackToClassic(t *testing.T) {
	home, target := initTuiGateTarget(t)
	res := initTuiGateInit(t, home, target, "--tui")
	initTuiWantClassic(t, res)
	initTuiWantHas(t, "stderr", res.Stderr, "falling back to classic init")
	initTuiWantLacks(t, "output", res.Output(), "Project name:")
	// The classic manifest is named after the target directory; a wizard payload would carry its own name.
	initTuiWantHas(t, "manifest", initTuiManifest(t, target), "name = \"target\"")
}
