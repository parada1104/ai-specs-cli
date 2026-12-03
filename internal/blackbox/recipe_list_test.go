// Ported from tests/test_recipe_list.py: `ai-specs recipe list` observed at the CLI boundary.
package blackbox

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const listRecipeTOML = "[recipe]\nid = \"my-recipe\"\nname = \"My Recipe\"\ndescription = \"Desc\"\nversion = \"1.0.0\"\n"

// listRecipes runs `recipe list` in an isolated home holding exactly catalogRecipes.
func listRecipes(t *testing.T, manifest string, catalogRecipes, projectCatalog map[string]string) Result {
	t.Helper()
	project := TempProject(t, "test")
	WriteFile(t, filepath.Join(project, "ai-specs", "ai-specs.toml"), manifest)
	for id, content := range projectCatalog {
		WriteFile(t, filepath.Join(project, "catalog", "recipes", id, "recipe.toml"), content)
	}
	home := isolatedHomeIn(t, TempDir(t), false)
	for id, content := range catalogRecipes {
		WriteFile(t, filepath.Join(home, "catalog", "recipes", id, "recipe.toml"), content)
	}
	return RunWith(t, project, Options{Home: home}, "recipe", "list")
}

// listFullCatalog runs `recipe list` with the repository catalog.
func listFullCatalog(t *testing.T, manifest string) Result {
	t.Helper()
	project := TempProject(t, "test")
	WriteFile(t, filepath.Join(project, "ai-specs", "ai-specs.toml"), manifest)
	return Run(t, project, "recipe", "list")
}

func requireListOK(t *testing.T, r Result) {
	t.Helper()
	if r.Code != 0 {
		t.Fatalf("recipe list exit %d:\n%s", r.Code, r.Output())
	}
}

func requireContains(t *testing.T, stdout, want string) {
	t.Helper()
	if !strings.Contains(stdout, want) {
		t.Errorf("stdout missing %q:\n%s", want, stdout)
	}
}

func requireNoInternalTestRecipe(t *testing.T, stdout string) {
	t.Helper()
	for _, line := range strings.Split(stdout, "\n") {
		parts := strings.Fields(line)
		if len(parts) >= 2 && strings.HasPrefix(parts[1], "test-") {
			t.Errorf("internal test recipe leaked into CLI list: %q", line)
		}
	}
}

func TestRecipeListShowsAvailableWhenNotInManifest(t *testing.T) {
	r := listRecipes(t, "[project]\nname = \"test\"\n", map[string]string{"my-recipe": listRecipeTOML}, nil)
	requireListOK(t, r)
	requireContains(t, r.Stdout, "[available   ]  my-recipe")
}

func TestRecipeListShowsInstalledWhenEnabledTrue(t *testing.T) {
	manifest := "[project]\nname = \"test\"\n" +
		"[recipes.my-recipe]\nenabled = true\nversion = \"1.0.0\"\n"
	r := listRecipes(t, manifest, map[string]string{"my-recipe": listRecipeTOML}, nil)
	requireListOK(t, r)
	requireContains(t, r.Stdout, "[installed   ]  my-recipe")
}

func TestRecipeListCatalogVersionInfoOnlyNotOutdated(t *testing.T) {
	manifest := "[project]\nname = \"test\"\n" +
		"[recipes.my-recipe]\nenabled = true\n"
	r := listRecipes(t, manifest, map[string]string{"my-recipe": listRecipeTOML}, nil)
	requireListOK(t, r)
	requireContains(t, r.Stdout, "[installed   ]  my-recipe                 1.0.0")
	if strings.Contains(r.Stdout, "[outdated") {
		t.Errorf("stdout must not report outdated:\n%s", r.Stdout)
	}
}

func TestRecipeListShowsDisabledWhenEnabledFalse(t *testing.T) {
	manifest := "[project]\nname = \"test\"\n" +
		"[recipes.my-recipe]\nenabled = false\nversion = \"1.0.0\"\n"
	r := listRecipes(t, manifest, map[string]string{"my-recipe": listRecipeTOML}, nil)
	requireListOK(t, r)
	requireContains(t, r.Stdout, "[disabled    ]  my-recipe")
}

func TestRecipeListEmptyCatalog(t *testing.T) {
	r := listRecipes(t, "[project]\nname = \"test\"\n", map[string]string{}, nil)
	requireListOK(t, r)
	if got := strings.TrimSpace(r.Stdout); got != "No recipes available." {
		t.Errorf("stdout = %q, want %q", got, "No recipes available.")
	}
}

func TestRecipeListHidesInternalTestRecipes(t *testing.T) {
	public := "[recipe]\nid = \"public-recipe\"\nname = \"Public\"\n" +
		"description = \"Desc\"\nversion = \"1.0.0\"\n"
	internal := "[recipe]\nid = \"test-fixture\"\nname = \"Test Fixture\"\n" +
		"description = \"internal\"\nversion = \"1.0.0\"\n"
	r := listRecipes(t, "[project]\nname = \"test\"\n",
		map[string]string{"public-recipe": public, "test-fixture": internal}, nil)
	requireListOK(t, r)
	requireContains(t, r.Stdout, "public-recipe")
	if strings.Contains(r.Stdout, "test-fixture") {
		t.Errorf("stdout lists the internal test recipe:\n%s", r.Stdout)
	}
	rows := []string{}
	for _, line := range strings.Split(r.Stdout, "\n") {
		if strings.HasPrefix(line, "[") {
			rows = append(rows, line)
		}
	}
	if len(rows) != 1 {
		t.Errorf("recipe rows = %d, want 1: %q", len(rows), rows)
	}
	for _, row := range rows {
		if strings.HasPrefix(row, "test-") {
			t.Errorf("internal test row listed: %q", row)
		}
	}
}

func TestRecipeListUsesCLICatalogWhenProjectHasNoLocalCatalog(t *testing.T) {
	r := listFullCatalog(t, "[project]\nname = \"test\"\n")
	requireListOK(t, r)
	requireContains(t, r.Stdout, "trello-mcp-workflow")
	if strings.Contains(r.Stdout, "test-fixture") {
		t.Errorf("stdout lists test-fixture:\n%s", r.Stdout)
	}
	requireNoInternalTestRecipe(t, r.Stdout)
}

func TestRecipeListInvalidRecipeTOMLShowsError(t *testing.T) {
	bad := "[recipe]\nname = \"Bad\"\ndescription = \"Missing id\"\n"
	r := listRecipes(t, "[project]\nname = \"test\"\n", map[string]string{"bad-recipe": bad}, nil)
	requireListOK(t, r)
	if !regexp.MustCompile(`\[error .*\]  bad-recipe`).MatchString(r.Stdout) {
		t.Errorf("stdout has no error row for bad-recipe:\n%s", r.Stdout)
	}
}

func TestRecipeListIgnoresProjectLocalCatalogInFavorOfCLICatalog(t *testing.T) {
	cli := "[recipe]\nid = \"shared-recipe\"\nname = \"CLI Recipe\"\ndescription = \"Desc\"\nversion = \"2.0.0\"\n"
	local := "[recipe]\nid = \"shared-recipe\"\nname = \"Local Recipe\"\ndescription = \"Desc\"\nversion = \"9.9.9\"\n"
	r := listRecipes(t, "[project]\nname = \"test\"\n",
		map[string]string{"shared-recipe": cli}, map[string]string{"shared-recipe": local})
	requireListOK(t, r)
	requireContains(t, r.Stdout, "CLI Recipe")
	requireContains(t, r.Stdout, "2.0.0")
	if strings.Contains(r.Stdout, "9.9.9") {
		t.Errorf("stdout shows the project-local version:\n%s", r.Stdout)
	}
}

func TestRecipeListUninitializedProject(t *testing.T) {
	r := Run(t, TempDir(t), "recipe", "list")
	if r.Code != 1 {
		t.Errorf("exit = %d, want 1:\n%s", r.Code, r.Output())
	}
	if !strings.Contains(r.Stderr, "Project not initialized") {
		t.Errorf("stderr missing %q: %q", "Project not initialized", r.Stderr)
	}
}

func TestRecipeListProducesOutput(t *testing.T) {
	r := Run(t, repoRoot, "recipe", "list")
	requireListOK(t, r)
	requireContains(t, r.Stdout, "trello-mcp-workflow")
	if strings.Contains(r.Stdout, "test-fixture") {
		t.Errorf("stdout lists test-fixture:\n%s", r.Stdout)
	}
	requireNoInternalTestRecipe(t, r.Stdout)
}
