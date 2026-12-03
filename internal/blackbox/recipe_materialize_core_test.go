// Ported from tests/test_recipe_materialize.py (class RecipeMaterializeTests, core cases):
// `ai-specs sync` materialization observed at the CLI boundary.
//
// The package has no TOML parser; every parsed value here was JSON in Python
// (.mcp.json, resolved-config), so encoding/json decodes it the same way.
package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const materializeCoreFixtureRecipe = "[recipes.test-fixture]\nenabled = true\nversion = \"1.0.0\"\n"

// materializeCoreHome is an isolated home whose catalog is a real dir of
// per-recipe links, so tests never write through into the repository catalog,
// plus the internal test-* fixture recipes.
func materializeCoreHome(t *testing.T, base string) string {
	t.Helper()
	home := isolatedHomeIn(t, base, true)
	catalog := filepath.Join(home, "catalog")
	target, err := os.Readlink(catalog)
	if err != nil {
		t.Fatalf("catalog is not a link: %v", err)
	}
	if err := os.Remove(catalog); err != nil {
		t.Fatal(err)
	}
	recipes := filepath.Join(catalog, "recipes")
	mustMkdir(t, recipes)
	entries, err := os.ReadDir(target)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		src := filepath.Join(target, entry.Name())
		if entry.Name() != "recipes" {
			if err := os.Symlink(src, filepath.Join(catalog, entry.Name())); err != nil {
				t.Fatal(err)
			}
			continue
		}
		list, err := os.ReadDir(src)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range list {
			if err := os.Symlink(filepath.Join(src, r.Name()), filepath.Join(recipes, r.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}
	fixtures := filepath.Join(repoRoot, "tests", "fixtures", "recipes")
	list, err := os.ReadDir(fixtures)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range list {
		if r.IsDir() && !strings.HasPrefix(r.Name(), ".") {
			if err := os.Symlink(filepath.Join(fixtures, r.Name()), filepath.Join(recipes, r.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}
	return home
}

// materializeCoreProject builds the project manifest; home "" means the fixture home.
func materializeCoreProject(t *testing.T, recipeSection, home string) (root, h string) {
	t.Helper()
	root = TempProject(t, "fixture", "claude")
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'fixture'\n\n[agents]\nenabled = ['claude']\n\n"+recipeSection+"\n")
	if home == "" {
		home = materializeCoreHome(t, filepath.Dir(root))
	}
	return root, home
}

func materializeCoreRun(t *testing.T, root, home string, allowInternal bool, args ...string) Result {
	t.Helper()
	env := map[string]string{
		"AI_SPECS_VENDOR_FIXTURE_ROOT": filepath.Join(repoRoot, "tests", "fixtures", "kepano-obsidian-skills"),
	}
	if allowInternal {
		env["AI_SPECS_ALLOW_INTERNAL_TEST_RECIPES"] = "1"
	}
	return RunWith(t, root, Options{Home: home, TmpDir: filepath.Dir(root), Env: env}, args...)
}

func materializeCoreSync(t *testing.T, root, home string, allowInternal bool) Result {
	t.Helper()
	return materializeCoreRun(t, root, home, allowInternal, "sync")
}

func materializeCoreWantExit0(t *testing.T, r Result) {
	t.Helper()
	if r.Code != 0 {
		t.Fatalf("exit = %d, want 0\nstdout:\n%s\nstderr:\n%s", r.Code, r.Stdout, r.Stderr)
	}
}

func materializeCoreWantDir(t *testing.T, path string) {
	t.Helper()
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		t.Errorf("%s is not a directory (err=%v)", path, err)
	}
}

func materializeCoreWantFile(t *testing.T, path string) {
	t.Helper()
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		t.Errorf("%s is not a file (err=%v)", path, err)
	}
}

func materializeCoreWantAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err == nil {
		t.Errorf("%s exists, want absent", path)
	}
}

func materializeCoreWantContains(t *testing.T, label, got, sub string) {
	t.Helper()
	if !strings.Contains(got, sub) {
		t.Errorf("%s does not contain %q:\n%s", label, sub, got)
	}
}

func materializeCoreRecipeSkill(t *testing.T, root, home, rid, sid string) string {
	t.Helper()
	return filepath.Join(CacheProjectDir(t, root, home), ".recipe", rid, "skills", sid)
}

func TestMaterializeCoreMaterializesBundledSkill(t *testing.T) {
	root, home := materializeCoreProject(t, materializeCoreFixtureRecipe, "")
	materializeCoreWantExit0(t, materializeCoreSync(t, root, home, true))
	skillDir := materializeCoreRecipeSkill(t, root, home, "test-fixture", "test-skill")
	materializeCoreWantDir(t, skillDir)
	materializeCoreWantFile(t, filepath.Join(skillDir, "SKILL.md"))
}

func TestMaterializeCoreTagConflictsStayAdvisoryAndKeepTodaysText(t *testing.T) {
	root, home := materializeCoreProject(t,
		"[recipes.bb-tag-warn-a]\nenabled = true\n"+
			"[recipes.bb-tag-warn-b]\nenabled = true\n"+
			"[recipes.bb-tag-flow-a]\nenabled = true\n"+
			"[recipes.bb-tag-flow-b]\nenabled = true\n", "")
	PopulateCatalog(t, home, "bb-tag-warn-a",
		"[recipe]\nid = \"bb-tag-warn-a\"\nname = \"A\"\n"+
			"description = \"D\"\nversion = \"1.0\"\ntags = [\"vcs\"]\n")
	PopulateCatalog(t, home, "bb-tag-warn-b",
		"[recipe]\nid = \"bb-tag-warn-b\"\nname = \"B\"\n"+
			"description = \"D\"\nversion = \"1.0\"\ntags = [\"vcs\"]\n")
	PopulateCatalog(t, home, "bb-tag-flow-a",
		"[recipe]\nid = \"bb-tag-flow-a\"\nname = \"FA\"\n"+
			"description = \"D\"\nversion = \"1.0\"\ntags = [\"flow\"]\n"+
			"conflicts_with = [\"bb-tag-flow-b\"]\n")
	PopulateCatalog(t, home, "bb-tag-flow-b",
		"[recipe]\nid = \"bb-tag-flow-b\"\nname = \"FB\"\n"+
			"description = \"D\"\nversion = \"1.0\"\ntags = [\"flow\"]\n"+
			"conflicts_with = [\"bb-tag-flow-a\"]\n")
	r := materializeCoreSync(t, root, home, true)
	materializeCoreWantExit0(t, r)
	materializeCoreWantContains(t, "stderr", r.Stderr,
		"tag overlap: recipes bb-tag-warn-a, bb-tag-warn-b share tag 'vcs' "+
			"(same capability category).")
	materializeCoreWantContains(t, "stderr", r.Stderr,
		"tag conflict: recipes bb-tag-flow-a, bb-tag-flow-b share tag 'flow' "+
			"and declare an explicit conflicts_with. Review whether both should "+
			"be enabled.")
}

func TestMaterializeCoreMaterializesCommand(t *testing.T) {
	root, home := materializeCoreProject(t, materializeCoreFixtureRecipe, "")
	materializeCoreWantExit0(t, materializeCoreSync(t, root, home, true))
	materializeCoreWantFile(t, filepath.Join(CacheProjectDir(t, root, home), "commands", "test-command.md"))
}

func TestMaterializeCoreMaterializesDoc(t *testing.T) {
	root, home := materializeCoreProject(t, materializeCoreFixtureRecipe, "")
	materializeCoreWantExit0(t, materializeCoreSync(t, root, home, true))
	materializeCoreWantFile(t, filepath.Join(root, "docs", "test-doc-output.md"))
}

func TestMaterializeCoreMaterializesTemplateNotExists(t *testing.T) {
	root, home := materializeCoreProject(t, materializeCoreFixtureRecipe, "")
	materializeCoreWantExit0(t, materializeCoreSync(t, root, home, true))
	materializeCoreWantFile(t, filepath.Join(root, "docs", "test-template-output.md"))
}

func TestMaterializeCoreSkipsTemplateWhenTargetExists(t *testing.T) {
	root, home := materializeCoreProject(t, materializeCoreFixtureRecipe, "")
	existing := filepath.Join(root, "docs", "test-template-output.md")
	WriteFile(t, existing, "existing")
	materializeCoreWantExit0(t, materializeCoreSync(t, root, home, true))
	if got := ReadFile(t, existing); got != "existing" {
		t.Errorf("template target = %q, want %q", got, "existing")
	}
}

func TestMaterializeCoreWritesRecipeMCPJSON(t *testing.T) {
	root, home := materializeCoreProject(t, materializeCoreFixtureRecipe, "")
	materializeCoreWantExit0(t, materializeCoreSync(t, root, home, true))
	mcpPath := filepath.Join(root, ".mcp.json")
	materializeCoreWantFile(t, mcpPath)
	var data struct {
		MCPServers map[string]struct {
			Command string `json:"command"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(ReadFile(t, mcpPath)), &data); err != nil {
		t.Fatalf(".mcp.json is not JSON: %v", err)
	}
	server, ok := data.MCPServers["test-mcp"]
	if !ok {
		t.Fatalf("mcpServers has no test-mcp: %v", data.MCPServers)
	}
	if server.Command != "npx" {
		t.Errorf("test-mcp command = %q, want %q", server.Command, "npx")
	}
}

func TestMaterializeCoreDisabledRecipeSkipsMaterialization(t *testing.T) {
	root, home := materializeCoreProject(t, "[recipes.test-fixture]\nenabled = false\nversion = \"1.0.0\"\n", "")
	materializeCoreWantExit0(t, materializeCoreSync(t, root, home, true))
	materializeCoreWantAbsent(t, materializeCoreRecipeSkill(t, root, home, "test-fixture", "test-skill"))
}

func TestMaterializeCoreSyncWithoutVersionSucceeds(t *testing.T) {
	root, home := materializeCoreProject(t, "[recipes.test-fixture]\nenabled = true\n", "")
	materializeCoreWantExit0(t, materializeCoreSync(t, root, home, true))
	materializeCoreWantDir(t, materializeCoreRecipeSkill(t, root, home, "test-fixture", "test-skill"))
}

func TestMaterializeCoreLegacyVersionWarnsAndSucceeds(t *testing.T) {
	root, home := materializeCoreProject(t, "[recipes.test-fixture]\nenabled = true\nversion = \"2.0.0\"\n", "")
	r := materializeCoreSync(t, root, home, true)
	materializeCoreWantExit0(t, r)
	lower := strings.ToLower(r.Stderr)
	materializeCoreWantContains(t, "lowercased stderr", lower, "legacy")
	materializeCoreWantContains(t, "lowercased stderr", lower, "version")
	materializeCoreWantDir(t, materializeCoreRecipeSkill(t, root, home, "test-fixture", "test-skill"))
}

func TestMaterializeCoreUnknownRecipeFails(t *testing.T) {
	root, home := materializeCoreProject(t, "[recipes.nonexistent]\nenabled = true\nversion = \"1.0.0\"\n", "")
	r := materializeCoreRun(t, root, home, true, "sync")
	if r.Code == 0 {
		t.Fatalf("exit = 0, want non-zero\nstdout:\n%s\nstderr:\n%s", r.Stdout, r.Stderr)
	}
	materializeCoreWantContains(t, "stderr", r.Stderr, "nonexistent")
}

func TestMaterializeCoreNoRecipesSectionSucceeds(t *testing.T) {
	root, home := materializeCoreProject(t, "", "")
	materializeCoreWantExit0(t, materializeCoreSync(t, root, home, true))
}

func TestMaterializeCoreRecipeDoesNotOverwriteUserLocalSkill(t *testing.T) {
	root, home := materializeCoreProject(t, materializeCoreFixtureRecipe, "")
	userSkill := filepath.Join(root, "ai-specs", "skills", "test-skill", "SKILL.md")
	WriteFile(t, userSkill, "user local")
	materializeCoreWantExit0(t, materializeCoreSync(t, root, home, true))
	if got := ReadFile(t, userSkill); got != "user local" {
		t.Errorf("user skill = %q, want %q", got, "user local")
	}
	materializeCoreWantDir(t, materializeCoreRecipeSkill(t, root, home, "test-fixture", "test-skill"))
}

func TestMaterializeCoreV1ManifestWithoutBindingsOrConfigSucceeds(t *testing.T) {
	root, home := materializeCoreProject(t, materializeCoreFixtureRecipe, "")
	materializeCoreWantExit0(t, materializeCoreSync(t, root, home, true))
}

func TestMaterializeCoreRefusesInternalTestRecipeWithoutAllowEnv(t *testing.T) {
	root, home := materializeCoreProject(t, materializeCoreFixtureRecipe, IsolatedHome(t, true))
	r := materializeCoreSync(t, root, home, false)
	if r.Code == 0 {
		t.Fatalf("exit = 0, want non-zero\nstdout:\n%s\nstderr:\n%s", r.Stdout, r.Stderr)
	}
	materializeCoreWantContains(t, "stderr", r.Stderr, "internal test fixture")
	materializeCoreWantAbsent(t, materializeCoreRecipeSkill(t, root, home, "test-fixture", "test-skill"))
}

// materializeCoreResolvedContext reads the resolved-config document that the
// native baseline-brief chain writes.
func materializeCoreResolvedContext(t *testing.T, root, home string) map[string]any {
	t.Helper()
	out := filepath.Join(filepath.Dir(root), "resolved-config.json")
	r := materializeCoreRun(t, root, home, true, "baseline-brief", "--resolved-config-out", out)
	materializeCoreWantExit0(t, r)
	materializeCoreWantFile(t, out)
	var data map[string]any
	if err := json.Unmarshal([]byte(ReadFile(t, out)), &data); err != nil {
		t.Fatalf("resolved config is not a JSON object: %v", err)
	}
	return data
}

func TestMaterializeCoreForwardsAISpecsHomeWhenNoRecipesEnabled(t *testing.T) {
	root, home := materializeCoreProject(t, "", "")
	materializeCoreWantExit0(t, materializeCoreSync(t, root, home, true))
	data := materializeCoreResolvedContext(t, root, home)
	if data["project_root"] != root {
		t.Errorf("project_root = %v, want %q", data["project_root"], root)
	}
	if !reflect.DeepEqual(data["enabled"], []any{}) {
		t.Errorf("enabled = %#v, want []", data["enabled"])
	}
}

func TestMaterializeCoreForwardsAISpecsHomeWhenRecipesEnabled(t *testing.T) {
	root, home := materializeCoreProject(t, materializeCoreFixtureRecipe, "")
	materializeCoreWantExit0(t, materializeCoreSync(t, root, home, true))
	data := materializeCoreResolvedContext(t, root, home)
	if data["project_root"] != root {
		t.Errorf("project_root = %v, want %q", data["project_root"], root)
	}
	enabled, _ := data["enabled"].([]any)
	found := false
	for _, id := range enabled {
		if id == "test-fixture" {
			found = true
		}
	}
	if !found {
		t.Errorf("enabled = %#v, want it to contain test-fixture", data["enabled"])
	}
}
