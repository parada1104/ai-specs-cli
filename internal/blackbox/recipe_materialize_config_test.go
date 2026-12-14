// Ported from tests/test_recipe_materialize.py (RecipeMaterializeTests, config half):
// V2 binding resolution, config merge, hook execution and MCP preset merge,
// observed through `ai-specs sync` and `ai-specs baseline-brief`.
package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// materializeConfigEnv is one project plus the install root it runs against.
type materializeConfigEnv struct {
	base string
	root string
	home string
}

// materializeConfigRunEnv mirrors the Python runner: internal fixtures allowed, offline vendor root.
func materializeConfigRunEnv() map[string]string {
	return map[string]string{
		"AI_SPECS_ALLOW_INTERNAL_TEST_RECIPES": "1",
		"AI_SPECS_VENDOR_FIXTURE_ROOT":         filepath.Join(repoRoot, "tests", "fixtures", "kepano-obsidian-skills"),
	}
}

// materializeConfigProject builds a project whose home also exposes the test-fixture recipe.
func materializeConfigProject(t *testing.T, recipeSection, mcpSection string) materializeConfigEnv {
	t.Helper()
	base := TempDir(t)
	root := filepath.Join(base, "project")
	mustMkdir(t, filepath.Join(root, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(root, "ai-specs", "commands"))
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'fixture'\n\n[agents]\nenabled = ['claude']\n\n"+mcpSection+recipeSection+"\n")
	home := isolatedHomeIn(t, base, true)

	// Seeding materializes the catalog; the real directory is then swapped for a link to the fixture.
	fixture := filepath.Join(repoRoot, "tests", "fixtures", "recipes", "test-fixture")
	dir := PopulateCatalog(t, home, "test-fixture", ReadFile(t, filepath.Join(fixture, "recipe.toml")))
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("clearing seeded fixture dir %s: %v", dir, err)
	}
	if err := os.Symlink(fixture, dir); err != nil {
		t.Fatalf("linking fixture recipe: %v", err)
	}
	return materializeConfigEnv{base: base, root: root, home: home}
}

func (e materializeConfigEnv) run(t *testing.T, args ...string) Result {
	t.Helper()
	return RunWith(t, e.root, Options{Home: e.home, TmpDir: e.base, Env: materializeConfigRunEnv()}, args...)
}

func (e materializeConfigEnv) sync(t *testing.T) Result {
	t.Helper()
	return e.run(t, "sync")
}

// resolvedConfig runs baseline-brief and decodes the resolved-config document it writes.
func (e materializeConfigEnv) resolvedConfig(t *testing.T, name string) map[string]any {
	t.Helper()
	out := filepath.Join(e.base, name)
	r := e.run(t, "baseline-brief", "--resolved-config-out", out)
	materializeConfigWantExit(t, r, 0)
	var doc map[string]any
	if err := json.Unmarshal([]byte(ReadFile(t, out)), &doc); err != nil {
		t.Fatalf("resolved config is not a JSON object: %v", err)
	}
	return doc
}

func (e materializeConfigEnv) marker(t *testing.T, rid string) string {
	t.Helper()
	return filepath.Join(CacheProjectDir(t, e.root, e.home), ".recipe", rid, "bootstrap-ready")
}

func (e materializeConfigEnv) recipeSkill(t *testing.T, rid, sid string) string {
	t.Helper()
	return filepath.Join(CacheProjectDir(t, e.root, e.home), ".recipe", rid, "skills", sid)
}

func (e materializeConfigEnv) cacheCommand(t *testing.T, id string) string {
	t.Helper()
	return filepath.Join(CacheProjectDir(t, e.root, e.home), "commands", id+".md")
}

// materializeConfigSeed seeds one catalog recipe as a real directory in the temp home.
func materializeConfigSeed(t *testing.T, home, rid, toml string, files map[string]string) {
	t.Helper()
	dir := PopulateCatalog(t, home, rid, toml)
	for rel, content := range files {
		WriteFile(t, filepath.Join(dir, rel), content)
	}
}

func materializeConfigCapRecipe(t *testing.T, home, rid string, caps ...string) {
	t.Helper()
	var lines string
	for _, c := range caps {
		lines += "\n[[capabilities]]\nid = \"" + c + "\"\n"
	}
	materializeConfigSeed(t, home, rid,
		"[recipe]\nid = \""+rid+"\"\nname = \""+rid+"\"\ndescription = \"D\"\nversion = \"1.0\"\n"+lines, nil)
}

// materializeConfigConfigRecipe seeds a recipe with a board_id/default_list/epic_list schema.
func materializeConfigConfigRecipe(t *testing.T, home, hooks string) {
	t.Helper()
	materializeConfigSeed(t, home, "cfg-recipe",
		"[recipe]\nid = \"cfg-recipe\"\nname = \"CR\"\ndescription = \"D\"\nversion = \"1.0\"\n\n"+
			"[config.board_id]\nrequired = true\ntype = \"string\"\n\n"+
			"[config.default_list]\nrequired = false\ntype = \"string\"\ndefault = \"In Progress\"\n\n"+
			"[config.epic_list]\nrequired = false\ntype = \"string\"\ndefault = \"Epic\"\n\n"+hooks, nil)
}

// materializeConfigField is one string config field of a seeded hook recipe.
type materializeConfigField struct {
	name     string
	required bool
}

// materializeConfigBoardFields are declared so manifest values survive the merge.
var materializeConfigBoardFields = []materializeConfigField{
	{"board_id", false}, {"default_list", false}, {"epic_list", false},
}

// materializeConfigHookRecipe seeds a recipe with a config schema and on-sync hooks.
func materializeConfigHookRecipe(t *testing.T, home, rid string, fields []materializeConfigField, actions ...string) {
	t.Helper()
	toml := "[recipe]\nid = \"" + rid + "\"\nname = \"R\"\ndescription = \"D\"\nversion = \"1.0\"\n\n"
	for _, f := range fields {
		required := "false"
		if f.required {
			required = "true"
		}
		toml += "[config." + f.name + "]\nrequired = " + required + "\ntype = \"string\"\n"
	}
	for _, action := range actions {
		toml += "\n[[hooks]]\nevent = \"on-sync\"\naction = \"" + action + "\"\n"
	}
	materializeConfigSeed(t, home, rid, toml, nil)
}

func materializeConfigWantExit(t *testing.T, r Result, code int) {
	t.Helper()
	if r.Code != code {
		t.Fatalf("exit = %d, want %d\nstdout:\n%s\nstderr:\n%s", r.Code, code, r.Stdout, r.Stderr)
	}
}

func materializeConfigWantFailure(t *testing.T, r Result) {
	t.Helper()
	if r.Code == 0 {
		t.Fatalf("exit = 0, want non-zero\nstdout:\n%s\nstderr:\n%s", r.Stdout, r.Stderr)
	}
}

func materializeConfigWantContains(t *testing.T, stream, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("%s lacks %q:\n%s", stream, want, got)
	}
}

func materializeConfigWantFile(t *testing.T, path string) {
	t.Helper()
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		t.Errorf("%s is not a regular file (err=%v)", path, err)
	}
}

func materializeConfigWantDir(t *testing.T, path string) {
	t.Helper()
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		t.Errorf("%s is not a directory (err=%v)", path, err)
	}
}

func materializeConfigWantText(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// materializeConfigBindings decodes the bindings object of the resolved config.
func materializeConfigBindings(t *testing.T, e materializeConfigEnv) map[string]any {
	t.Helper()
	bindings, ok := e.resolvedConfig(t, "resolved-config.json")["bindings"].(map[string]any)
	if !ok {
		t.Fatalf("resolved config has no bindings object")
	}
	return bindings
}

// materializeConfigMCPServer decodes root/.mcp.json and returns the test-mcp server.
func materializeConfigMCPServer(t *testing.T, root string) map[string]any {
	t.Helper()
	var doc struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(ReadFile(t, filepath.Join(root, ".mcp.json"))), &doc); err != nil {
		t.Fatalf("decoding .mcp.json: %v", err)
	}
	server, ok := doc.MCPServers["test-mcp"]
	if !ok {
		t.Fatalf("mcpServers has no test-mcp: %v", doc.MCPServers)
	}
	return server
}

// --- V2 binding resolution ---------------------------------------------------

func TestMaterializeConfigResolveBindingsExplicit(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.recipe-a]\nenabled = true\n\n"+
		"[[bindings]]\ncapability = 'tracker'\nrecipe = 'recipe-a'\n", "")
	materializeConfigCapRecipe(t, e.home, "recipe-a", "tracker")
	if got, want := materializeConfigBindings(t, e), map[string]any{"tracker": "recipe-a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("bindings = %v, want %v", got, want)
	}
}

func TestMaterializeConfigResolveBindingsAutoBindSingleProvider(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.recipe-a]\nenabled = true\n", "")
	materializeConfigCapRecipe(t, e.home, "recipe-a", "tracker")
	if got, want := materializeConfigBindings(t, e), map[string]any{"tracker": "recipe-a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("bindings = %v, want %v", got, want)
	}
}

func TestMaterializeConfigResolveBindingsAutoBindSkipsAmbiguity(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.recipe-a]\nenabled = true\n[recipes.recipe-b]\nenabled = true\n", "")
	materializeConfigCapRecipe(t, e.home, "recipe-a", "tracker")
	materializeConfigCapRecipe(t, e.home, "recipe-b", "tracker")
	if _, bound := materializeConfigBindings(t, e)["tracker"]; bound {
		t.Errorf("ambiguous capability tracker was auto-bound")
	}
}

func TestMaterializeConfigResolveBindingsExplicitDisabledFails(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.recipe-a]\nenabled = true\n\n"+
		"[[bindings]]\ncapability = 'tracker'\nrecipe = 'recipe-b'\n", "")
	materializeConfigCapRecipe(t, e.home, "recipe-a", "tracker")
	r := e.sync(t)
	materializeConfigWantFailure(t, r)
	materializeConfigWantContains(t, "stderr", r.Stderr, "disabled/unknown")
}

func TestMaterializeConfigResolveBindingsDuplicateExplicitFails(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.recipe-a]\nenabled = true\n[recipes.recipe-b]\nenabled = true\n\n"+
		"[[bindings]]\ncapability = 'tracker'\nrecipe = 'recipe-a'\n\n"+
		"[[bindings]]\ncapability = 'tracker'\nrecipe = 'recipe-b'\n", "")
	materializeConfigCapRecipe(t, e.home, "recipe-a", "tracker")
	materializeConfigCapRecipe(t, e.home, "recipe-b", "tracker")
	r := e.sync(t)
	materializeConfigWantFailure(t, r)
	materializeConfigWantContains(t, "stderr", r.Stderr, "duplicate explicit binding")
}

// --- V2 config merge ---------------------------------------------------------

func TestMaterializeConfigMergeConfigDefaultsAndOverride(t *testing.T) {
	// The merged config is observable through the bootstrap-board marker content.
	e := materializeConfigProject(t, "[recipes.cfg-recipe]\nenabled = true\n"+
		"[recipes.cfg-recipe.config]\nboard_id = 'abc123'\n", "")
	materializeConfigConfigRecipe(t, e.home, "[[hooks]]\nevent = \"on-sync\"\naction = \"bootstrap-board\"\n")
	materializeConfigWantExit(t, e.sync(t), 0)
	marker := e.marker(t, "cfg-recipe")
	materializeConfigWantFile(t, marker)
	// board_id comes from the manifest; the lists come from the schema defaults.
	materializeConfigWantText(t, ReadFile(t, marker), "board_id=abc123\ndefault_list=In Progress\nepic_list=Epic\n")
}

func TestMaterializeConfigMergeConfigMissingRequiredFails(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.cfg-recipe]\nenabled = true\n", "")
	materializeConfigConfigRecipe(t, e.home, "")
	r := e.sync(t)
	materializeConfigWantFailure(t, r)
	materializeConfigWantContains(t, "stderr", r.Stderr, "missing required config field")
	materializeConfigWantContains(t, "stderr", r.Stderr, "board_id")
}

func TestMaterializeConfigMergeConfigWarnsOnUnknownKey(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.cfg-recipe]\nenabled = true\n"+
		"[recipes.cfg-recipe.config]\nboard_id = 'abc123'\nunknown = 1\n", "")
	materializeConfigConfigRecipe(t, e.home, "")
	r := e.sync(t)
	materializeConfigWantExit(t, r, 0)
	materializeConfigWantContains(t, "stderr", r.Stderr, "unknown config key 'unknown'")
}

func TestMaterializeConfigMergeConfigCarriesDeclaredReconcileTable(t *testing.T) {
	// A declared [config.reconcile] table passes through the merge unflagged.
	e := materializeConfigProject(t, "[recipes.reconcile-recipe]\nenabled = true\n"+
		"[recipes.reconcile-recipe.config]\n"+
		"board_id = '69ec097f13e2d38ecd89a557'\n"+
		"[recipes.reconcile-recipe.config.reconcile]\n"+
		"scope_field = 'board_id'\n"+
		"max_age_seconds = 900\n"+
		"[[recipes.reconcile-recipe.config.reconcile.expectations]]\n"+
		"event = 'delivery'\nproperty = 'list'\nconfig_field = 'default_list'\n", "")
	materializeConfigSeed(t, e.home, "reconcile-recipe",
		"[recipe]\nid = \"reconcile-recipe\"\nname = \"Reconcile\"\ndescription = \"D\"\nversion = \"1.0\"\n\n"+
			"[config.board_id]\nrequired = true\ntype = \"string\"\n\n"+
			"[config.reconcile]\nscope_field = \"board_id\"\nmax_age_seconds = 900\n\n"+
			"[[config.reconcile.expectations]]\n"+
			"event = \"delivery\"\nproperty = \"list\"\nconfig_field = \"default_list\"\n", nil)
	r := e.sync(t)
	materializeConfigWantExit(t, r, 0)
	if strings.Contains(r.Stderr, "unknown config key") {
		t.Errorf("stderr flags the declared reconcile table as unknown:\n%s", r.Stderr)
	}
	// The resolved config is the merged config the pipeline consumes.
	recipes, _ := e.resolvedConfig(t, "reconcile-carry.json")["recipes"].(map[string]any)
	carried := recipes["reconcile-recipe"].(map[string]any)["reconcile"]
	want := map[string]any{
		"scope_field":     "board_id",
		"max_age_seconds": float64(900),
		"expectations": []any{
			map[string]any{"event": "delivery", "property": "list", "config_field": "default_list"},
		},
	}
	if !reflect.DeepEqual(carried, want) {
		t.Errorf("the merged config must carry exactly the declared reconcile table:\ngot  %#v\nwant %#v", carried, want)
	}
}

func TestMaterializeConfigMergeConfigRejectsMalformedReconcileTable(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.reconcile-recipe]\nenabled = true\n"+
		"[recipes.reconcile-recipe.config]\nboard_id = 'abc123'\n"+
		"[recipes.reconcile-recipe.config.reconcile]\nmax_age_seconds = 'soon'\n", "")
	materializeConfigSeed(t, e.home, "reconcile-recipe",
		"[recipe]\nid = \"reconcile-recipe\"\nname = \"Reconcile\"\ndescription = \"D\"\nversion = \"1.0\"\n\n"+
			"[config.board_id]\nrequired = true\ntype = \"string\"\n\n"+
			"[config.reconcile]\nscope_field = \"board_id\"\nmax_age_seconds = 900\n", nil)
	r := e.sync(t)
	materializeConfigWantFailure(t, r)
	materializeConfigWantContains(t, "stderr", r.Stderr, "reconcile")
	materializeConfigWantContains(t, "stderr", r.Stderr, "integer")
}

// --- Hook execution ----------------------------------------------------------

func TestMaterializeConfigExecuteHooksValidateConfigSuccess(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.hk]\nenabled = true\n[recipes.hk.config]\nkey = 'value'\n", "")
	materializeConfigHookRecipe(t, e.home, "hk", []materializeConfigField{{"key", true}}, "validate-config")
	materializeConfigWantExit(t, e.sync(t), 0)
}

func TestMaterializeConfigExecuteHooksValidateConfigFails(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.hk]\nenabled = true\n", "")
	materializeConfigHookRecipe(t, e.home, "hk", []materializeConfigField{{"key", true}}, "validate-config")
	r := e.sync(t)
	materializeConfigWantFailure(t, r)
	materializeConfigWantContains(t, "stderr", r.Stderr, "missing required config field")
	materializeConfigWantContains(t, "stderr", r.Stderr, "key")
}

func TestMaterializeConfigExecuteHooksUnknownActionWarns(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.hk]\nenabled = true\n", "")
	materializeConfigHookRecipe(t, e.home, "hk", nil, "unknown")
	r := e.sync(t)
	materializeConfigWantExit(t, r, 0)
	materializeConfigWantContains(t, "stderr", r.Stderr, "unknown hook action 'unknown'")
}

func TestMaterializeConfigEndToEndV2RecipeWithConfigAndHooks(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.v2-recipe]\nenabled = true\n"+
		"[recipes.v2-recipe.config]\nboard_id = 'abc123'\n", "")
	materializeConfigSeed(t, e.home, "v2-recipe",
		"[recipe]\nid = \"v2-recipe\"\nname = \"V2 Recipe\"\ndescription = \"D\"\nversion = \"1.0\"\n\n"+
			"[[capabilities]]\nid = \"tracker\"\n\n"+
			"[[hooks]]\nevent = \"on-sync\"\naction = \"validate-config\"\n\n"+
			"[config.board_id]\nrequired = true\ntype = \"string\"\n\n"+
			"[[provides.skills]]\nid = \"v2-skill\"\nsource = \"bundled\"\n\n"+
			"[[provides.commands]]\nid = \"v2-cmd\"\npath = \"commands/v2-cmd.md\"\n\n"+
			"[[provides.docs]]\nsource = \"docs/doc.md\"\ntarget = \"docs/v2-doc-output.md\"\n",
		map[string]string{
			"skills/v2-skill/SKILL.md": "skill",
			"commands/v2-cmd.md":       "cmd",
			"docs/doc.md":              "doc",
		})
	materializeConfigWantExit(t, e.sync(t), 0)
	skill := e.recipeSkill(t, "v2-recipe", "v2-skill")
	materializeConfigWantDir(t, skill)
	materializeConfigWantFile(t, filepath.Join(skill, "SKILL.md"))
	materializeConfigWantFile(t, e.cacheCommand(t, "v2-cmd"))
	materializeConfigWantFile(t, filepath.Join(e.root, "docs", "v2-doc-output.md"))
}

// --- MCP preset merge safety -------------------------------------------------

const materializeConfigFixtureRecipe = "[recipes.test-fixture]\nenabled = true\nversion = \"1.0.0\"\n"

func TestMaterializeConfigMCPPresetManifestPrecedenceOnConflict(t *testing.T) {
	e := materializeConfigProject(t, materializeConfigFixtureRecipe,
		"[mcp.test-mcp]\ncommand = \"custom-cmd\"\nargs = [\"--flag\"]\n")
	materializeConfigWantExit(t, e.sync(t), 0)
	// The manifest value must win.
	server := materializeConfigMCPServer(t, e.root)
	if got := server["command"]; got != "custom-cmd" {
		t.Errorf("command = %#v, want %q", got, "custom-cmd")
	}
	if got, want := server["args"], []any{"--flag"}; !reflect.DeepEqual(got, want) {
		t.Errorf("args = %#v, want %#v", got, want)
	}
}

func TestMaterializeConfigMCPPresetRecipeCreatesWhenNotInManifest(t *testing.T) {
	e := materializeConfigProject(t, materializeConfigFixtureRecipe, "")
	materializeConfigWantExit(t, e.sync(t), 0)
	server := materializeConfigMCPServer(t, e.root)
	if got := server["command"]; got != "npx" {
		t.Errorf("command = %#v, want %q", got, "npx")
	}
	if got, want := server["args"], []any{"-y", "@test/mcp-server"}; !reflect.DeepEqual(got, want) {
		t.Errorf("args = %#v, want %#v", got, want)
	}
}

func TestMaterializeConfigMCPPresetMergeWarnsOnConflict(t *testing.T) {
	e := materializeConfigProject(t, materializeConfigFixtureRecipe, "[mcp.test-mcp]\ncommand = \"custom-cmd\"\n")
	r := e.sync(t)
	materializeConfigWantExit(t, r, 0)
	materializeConfigWantContains(t, "stderr", r.Stderr, "conflicts with project manifest")
}

// --- Hook execution: bootstrap-board -----------------------------------------

func TestMaterializeConfigExecuteHooksBootstrapBoardCreatesMarker(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.bb]\nenabled = true\n[recipes.bb.config]\n"+
		"board_id = 'test-board-123'\ndefault_list = 'In Progress'\nepic_list = 'Epic'\n", "")
	materializeConfigHookRecipe(t, e.home, "bb", materializeConfigBoardFields, "bootstrap-board")
	materializeConfigWantExit(t, e.sync(t), 0)
	marker := e.marker(t, "bb")
	materializeConfigWantFile(t, marker)
	content := ReadFile(t, marker)
	materializeConfigWantContains(t, "marker", content, "board_id=test-board-123")
	materializeConfigWantContains(t, "marker", content, "default_list=In Progress")
	materializeConfigWantContains(t, "marker", content, "epic_list=Epic")
}

func TestMaterializeConfigExecuteHooksBootstrapBoardMarkerContent(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.myrecipe]\nenabled = true\n[recipes.myrecipe.config]\n"+
		"board_id = 'b1'\ndefault_list = 'Todo'\nepic_list = 'Backlog'\n", "")
	materializeConfigHookRecipe(t, e.home, "myrecipe", materializeConfigBoardFields, "bootstrap-board")
	materializeConfigWantExit(t, e.sync(t), 0)
	materializeConfigWantText(t, ReadFile(t, e.marker(t, "myrecipe")), "board_id=b1\ndefault_list=Todo\nepic_list=Backlog\n")
}

func TestMaterializeConfigExecuteHooksBootstrapBoardMissingBoardID(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.hk]\nenabled = true\n", "")
	materializeConfigHookRecipe(t, e.home, "hk", []materializeConfigField{{"board_id", true}},
		"validate-config", "bootstrap-board")
	r := e.sync(t)
	materializeConfigWantFailure(t, r)
	materializeConfigWantContains(t, "stderr", r.Stderr, "missing required config field")
	materializeConfigWantContains(t, "stderr", r.Stderr, "board_id")
}

// --- Hook execution: deferred hooks ------------------------------------------

func materializeConfigDeferredHook(t *testing.T, action string) {
	t.Helper()
	e := materializeConfigProject(t, "[recipes.hk]\nenabled = true\n", "")
	materializeConfigHookRecipe(t, e.home, "hk", nil, action)
	r := e.sync(t)
	materializeConfigWantExit(t, r, 0)
	materializeConfigWantContains(t, "stdout", r.Stdout, action)
	materializeConfigWantContains(t, "stdout", r.Stdout, "deferred")
}

// C1 renamed the tracker hook actions (provider-neutral); the deferred line names the new action.
func TestMaterializeConfigExecuteHooksDeferredLinkTrackerItem(t *testing.T) {
	materializeConfigDeferredHook(t, "link-tracker-item")
}

func TestMaterializeConfigExecuteHooksDeferredSyncItemState(t *testing.T) {
	materializeConfigDeferredHook(t, "sync-item-state")
}

func TestMaterializeConfigExecuteHooksDeferredCommentVerification(t *testing.T) {
	materializeConfigDeferredHook(t, "comment-verification")
}

// --- Hook execution: project_root parameter ----------------------------------

func TestMaterializeConfigExecuteHooksProjectRootUsedByBootstrapBoard(t *testing.T) {
	e := materializeConfigProject(t, "[recipes.hk]\nenabled = true\n[recipes.hk.config]\nboard_id = 'b1'\n", "")
	materializeConfigHookRecipe(t, e.home, "hk", materializeConfigBoardFields[:1], "bootstrap-board")
	materializeConfigWantExit(t, e.sync(t), 0)
	marker := e.marker(t, "hk")
	materializeConfigWantFile(t, marker)
	materializeConfigWantContains(t, "marker", ReadFile(t, marker), "board_id=b1")
}

func TestMaterializeConfigExecuteHooksProjectRootDifferentPaths(t *testing.T) {
	e1 := materializeConfigProject(t, "[recipes.hk]\nenabled = true\n[recipes.hk.config]\n"+
		"board_id = 'board-1'\ndefault_list = 'List1'\nepic_list = 'Epic1'\n", "")
	e2 := materializeConfigProject(t, "[recipes.hk]\nenabled = true\n[recipes.hk.config]\n"+
		"board_id = 'board-2'\ndefault_list = 'List2'\nepic_list = 'Epic2'\n", "")
	materializeConfigHookRecipe(t, e1.home, "hk", materializeConfigBoardFields, "bootstrap-board")
	materializeConfigHookRecipe(t, e2.home, "hk", materializeConfigBoardFields, "bootstrap-board")
	materializeConfigWantExit(t, e1.sync(t), 0)
	materializeConfigWantExit(t, e2.sync(t), 0)
	m1, m2 := e1.marker(t, "hk"), e2.marker(t, "hk")
	materializeConfigWantFile(t, m1)
	materializeConfigWantFile(t, m2)
	materializeConfigWantContains(t, "marker 1", ReadFile(t, m1), "board_id=board-1")
	materializeConfigWantContains(t, "marker 2", ReadFile(t, m2), "board_id=board-2")
}
