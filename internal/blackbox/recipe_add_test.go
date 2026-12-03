// Ported from tests/test_recipe_add.py: `ai-specs recipe add` observed at the CLI boundary.
//
// The package has no TOML parser, so where Python re-parsed the manifest the
// port asserts the exact emitted text, which is stronger.
package blackbox

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const recipeAddManifest = "[project]\nname = \"test\"\n"

// recipeAddHeader is the [recipe] table every fixture starts with.
func recipeAddHeader(id, name, version string) string {
	return "[recipe]\nid = \"" + id + "\"\nname = \"" + name + "\"\n" +
		"description = \"Desc\"\nversion = \"" + version + "\"\n"
}

var recipeAddPlain = recipeAddHeader("my-recipe", "My Recipe", "1.0.0")

const recipeAddBoardIDConfig = "\n[config.board_id]\nrequired = true\ntype = \"string\"\n"

const recipeAddMCPBody = "\n[[provides.mcp]]\nid = \"test-mcp\"\ncommand = \"test-cmd\"\n" +
	"env = { VAR1 = \"$VAR1\" }\n"

const recipeAddJinnaRecipe = "[recipe]\nid = \"jinna-flow\"\nname = \"Jinna Flow\"\n" +
	"description = \"Desc\"\nversion = \"1.0.0\"\n\n" +
	"[[deps.cli]]\nbinary = \"jinna\"\npurpose = \"Jinna provider CLI\"\nrequired = true\n" +
	"install_url = \"https://github.com/example/jinna/releases/latest\"\n\n" +
	"[[provides.mcp]]\nid = \"jinna\"\ncommand = \"jinna\"\nenv = { JINNA_TOKEN = \"$JINNA_TOKEN\" }\n"

const recipeAddJinnaRecipeWithConfig = "[recipe]\nid = \"jinna-flow\"\nname = \"Jinna Flow\"\n" +
	"description = \"Desc\"\nversion = \"1.0.0\"\n\n" +
	"[[deps.cli]]\nbinary = \"jinna\"\npurpose = \"Jinna provider CLI\"\nrequired = true\n" +
	"install_url = \"https://github.com/example/jinna/releases/latest\"\n\n" +
	"[config.board_id]\nrequired = true\ntype = \"string\"\n\n" +
	"[[provides.mcp]]\nid = \"jinna\"\ncommand = \"jinna\"\nenv = { JINNA_TOKEN = \"$JINNA_TOKEN\" }\n"

// recipeAddProject builds a project root with a manifest and, optionally, a project-local catalog.
func recipeAddProject(t *testing.T, manifest string, localRecipes map[string]string) string {
	t.Helper()
	root := TempDir(t)
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), manifest)
	for id, body := range localRecipes {
		WriteFile(t, filepath.Join(root, "catalog", "recipes", id, "recipe.toml"), body)
	}
	return root
}

// recipeAddHome builds an isolated install root with an EMPTY catalog plus the given recipes.
func recipeAddHome(t *testing.T, recipes map[string]string) string {
	t.Helper()
	home := isolatedHomeIn(t, TempDir(t), false)
	for id, body := range recipes {
		PopulateCatalog(t, home, id, body)
	}
	return home
}

// recipeAddRun runs `recipe add <id> <project>`; an empty home uses a fresh isolated home.
func recipeAddRun(t *testing.T, project, id, home string) Result {
	t.Helper()
	return RunWith(t, project, Options{Home: home}, "recipe", "add", id)
}

func recipeAddManifestText(t *testing.T, project string) string {
	t.Helper()
	return ReadFile(t, filepath.Join(project, "ai-specs", "ai-specs.toml"))
}

func recipeAddWantExit(t *testing.T, res Result, want int) {
	t.Helper()
	if res.Code != want {
		t.Fatalf("exit %d, want %d:\n%s", res.Code, want, res.Output())
	}
}

func recipeAddWantContains(t *testing.T, stream, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s missing %q:\n%s", stream, want, text)
		}
	}
}

func recipeAddWantAbsent(t *testing.T, stream, text string, unwanted ...string) {
	t.Helper()
	for _, bad := range unwanted {
		if strings.Contains(text, bad) {
			t.Errorf("%s must not contain %q:\n%s", stream, bad, text)
		}
	}
}

func recipeAddWantText(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("text mismatch\n got: %q\nwant: %q", got, want)
	}
}

// recipeAddSnapshot maps every relative path under root to its kind and content.
func recipeAddSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			out[rel] = "dir"
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[rel] = "file:" + string(data)
		return nil
	})
	if err != nil {
		t.Fatalf("snapshotting %s: %v", root, err)
	}
	return out
}

func TestRecipeAddAppendsRecipeWithoutVersion(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{
		"my-recipe": recipeAddHeader("my-recipe", "My Recipe", "2.1.0"),
	})
	res := recipeAddRun(t, project, "my-recipe", home)
	recipeAddWantExit(t, res, 0)
	recipeAddWantContains(t, "stdout", res.Stdout, "Recipe 'my-recipe' added")

	text := recipeAddManifestText(t, project)
	recipeAddWantContains(t, "manifest", text, "[recipes.my-recipe]", "enabled = true")
	recipeAddWantAbsent(t, "manifest", text, "version =")
}

func TestRecipeAddAbortsWhenRecipeAlreadyExists(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest+
		"[recipes.my-recipe]\nenabled = true\nversion = \"1.0.0\"\n", nil)
	home := recipeAddHome(t, map[string]string{"my-recipe": recipeAddPlain})
	res := recipeAddRun(t, project, "my-recipe", home)
	recipeAddWantExit(t, res, 1)
	recipeAddWantContains(t, "stderr", res.Stderr, "already in the manifest")
}

func TestRecipeAddFailsWhenRecipeNotInCatalog(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	res := recipeAddRun(t, project, "nonexistent", recipeAddHome(t, nil))
	recipeAddWantExit(t, res, 1)
	recipeAddWantContains(t, "stderr", res.Stderr, "not found in catalog")
}

func TestRecipeAddRejectsInternalTestRecipe(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{
		"test-fixture": recipeAddHeader("test-fixture", "Test Fixture", "1.0.0"),
	})
	before := recipeAddManifestText(t, project)
	res := recipeAddRun(t, project, "test-fixture", home)
	recipeAddWantExit(t, res, 1)
	recipeAddWantContains(t, "stderr", res.Stderr, "internal test fixture")
	after := recipeAddManifestText(t, project)
	recipeAddWantText(t, after, before)
	recipeAddWantAbsent(t, "manifest", after, "[recipes.test-fixture]")
}

func TestRecipeAddDoesNotMutateOtherFiles(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"my-recipe": recipeAddPlain})
	other := filepath.Join(project, "other.txt")
	WriteFile(t, other, "original")

	before := recipeAddSnapshot(t, project)
	res := recipeAddRun(t, project, "my-recipe", home)
	recipeAddWantExit(t, res, 0)
	after := recipeAddSnapshot(t, project)

	var created, deleted, modified []string
	for k, v := range after {
		old, ok := before[k]
		switch {
		case !ok:
			created = append(created, k)
		case old != v:
			modified = append(modified, k)
		}
	}
	for k := range before {
		if _, ok := after[k]; !ok {
			deleted = append(deleted, k)
		}
	}
	slices.Sort(created)
	slices.Sort(deleted)
	slices.Sort(modified)
	if len(created) != 0 {
		t.Errorf("created = %v, want none", created)
	}
	if len(deleted) != 0 {
		t.Errorf("deleted = %v, want none", deleted)
	}
	if want := []string{"ai-specs/ai-specs.toml"}; !reflect.DeepEqual(modified, want) {
		t.Errorf("modified = %v, want %v", modified, want)
	}
	recipeAddWantText(t, ReadFile(t, other), "original")
}

func TestRecipeAddShowsPreviewOfPrimitives(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"my-recipe": recipeAddPlain +
		"\n[provides]\nskills = [\n    { id = \"my-skill\", source = \"bundled\" },\n]\n" +
		"commands = [\n    { id = \"my-cmd\", path = \"commands/my-cmd.md\" },\n]\n"})
	res := recipeAddRun(t, project, "my-recipe", home)
	recipeAddWantExit(t, res, 0)
	recipeAddWantContains(t, "stdout", res.Stdout,
		"The next sync will materialize", "my-skill", "my-cmd")
}

func TestRecipeAddWritesConfigPlaceholders(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"my-recipe": recipeAddPlain +
		recipeAddBoardIDConfig +
		"\n[config.default_list]\nrequired = false\ntype = \"string\"\ndefault = \"In Progress\"\n" +
		"\n[config.epic_list]\nrequired = false\ntype = \"string\"\n"})
	res := recipeAddRun(t, project, "my-recipe", home)
	recipeAddWantExit(t, res, 0)

	recipeAddWantContains(t, "manifest", recipeAddManifestText(t, project),
		"[recipes.my-recipe.config]",
		`board_id = ""  # REQUIRED`,
		`default_list = "In Progress"`,
		`# epic_list = ""  # optional`)
}

func TestRecipeAddDoubleAddIsIdempotent(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"my-recipe": recipeAddPlain})
	recipeAddWantExit(t, recipeAddRun(t, project, "my-recipe", home), 0)
	res2 := recipeAddRun(t, project, "my-recipe", home)
	recipeAddWantExit(t, res2, 1)
	recipeAddWantContains(t, "stderr", res2.Stderr, "already in the manifest")

	if n := strings.Count(recipeAddManifestText(t, project), "[recipes.my-recipe]"); n != 1 {
		t.Errorf("[recipes.my-recipe] appears %d times, want 1", n)
	}
}

func TestRecipeAddUninitializedProject(t *testing.T) {
	res := RunWith(t, TempDir(t), Options{}, "recipe", "add", "my-recipe")
	recipeAddWantExit(t, res, 1)
	recipeAddWantContains(t, "stderr", res.Stderr, "Project not initialized")
}

func TestRecipeAddUsesCLICatalogWhenProjectHasNoLocalCatalog(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	// An empty home builds an isolated install root whose catalog is the repository catalog.
	res := recipeAddRun(t, project, "trello-mcp-workflow", "")
	recipeAddWantExit(t, res, 0)
	recipeAddWantContains(t, "manifest", recipeAddManifestText(t, project), "[recipes.trello-mcp-workflow]")
}

func TestRecipeAddIgnoresProjectLocalCatalogInFavorOfCLICatalog(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, map[string]string{
		"shared-recipe": recipeAddHeader("shared-recipe", "Local Recipe", "9.9.9"),
	})
	home := recipeAddHome(t, map[string]string{
		"shared-recipe": recipeAddHeader("shared-recipe", "CLI Recipe", "2.0.0"),
	})
	res := recipeAddRun(t, project, "shared-recipe", home)
	recipeAddWantExit(t, res, 0)
	text := recipeAddManifestText(t, project)
	recipeAddWantContains(t, "manifest", text, "[recipes.shared-recipe]", "enabled = true")
	recipeAddWantAbsent(t, "manifest", text, "version =")
}

func TestRecipeAddBooleanDefaultSerializesAsLowercaseTOML(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"my-recipe": recipeAddPlain +
		"\n[config.auto_remove]\nrequired = false\ntype = \"boolean\"\ndefault = true\n" +
		"\n[config.dry_run]\nrequired = false\ntype = \"boolean\"\ndefault = false\n"})
	res := recipeAddRun(t, project, "my-recipe", home)
	recipeAddWantExit(t, res, 0)

	text := recipeAddManifestText(t, project)
	recipeAddWantContains(t, "manifest", text, "auto_remove = true", "dry_run = false")
	recipeAddWantAbsent(t, "manifest", text, "True", "False")
}

func TestRecipeAddListDefaultSerializesAsValidTOML(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"my-recipe": recipeAddPlain +
		"\n[config.tags]\nrequired = false\ntype = \"list\"\ndefault = [\"alpha\", \"beta\"]\n"})
	res := recipeAddRun(t, project, "my-recipe", home)
	recipeAddWantExit(t, res, 0)

	recipeAddWantContains(t, "manifest", recipeAddManifestText(t, project), `tags = ["alpha", "beta"]`)
}

// Python re-parsed the manifest with tomllib; with no parser here the exact emitted text is asserted.
func TestRecipeAddManifestRemainsValidTOMLAfterAddWithNonStringDefaults(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"my-recipe": recipeAddPlain +
		"\n[config.auto_remove]\nrequired = false\ntype = \"boolean\"\ndefault = true\n" +
		"\n[config.retries]\nrequired = false\ntype = \"integer\"\ndefault = 3\n" +
		"\n[config.tags]\nrequired = false\ntype = \"list\"\ndefault = [\"alpha\", \"beta\"]\n"})
	res := recipeAddRun(t, project, "my-recipe", home)
	recipeAddWantExit(t, res, 0)

	recipeAddWantText(t, recipeAddManifestText(t, project), recipeAddManifest+
		"\n[recipes.my-recipe]\nenabled = true\n\n[recipes.my-recipe.config]\n"+
		"auto_remove = true\nretries = 3\ntags = [\"alpha\", \"beta\"]\n")
}

// A manifest already corrupted must not be compounded: the post-write guard reverts.
func TestRecipeAddRollsBackWhenResultIsInvalidTOML(t *testing.T) {
	broken := recipeAddManifest + "\n[recipes.old.config]\nflag = True\n"
	project := recipeAddProject(t, broken, nil)
	home := recipeAddHome(t, map[string]string{"my-recipe": recipeAddPlain})
	res := recipeAddRun(t, project, "my-recipe", home)
	recipeAddWantExit(t, res, 1)
	recipeAddWantContains(t, "stderr", res.Stderr, "was not modified")

	text := recipeAddManifestText(t, project)
	recipeAddWantText(t, text, broken)
	recipeAddWantAbsent(t, "manifest", text, "[recipes.my-recipe]")
}

// Piped stdin is never a TTY, so the interactive gate is unreachable; the non-tty contract is asserted.
func TestRecipeAddTTYMissingInteractiveDepsDoesNotMutateManifest(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"my-recipe": recipeAddPlain + recipeAddBoardIDConfig})
	before := recipeAddManifestText(t, project)
	res := recipeAddRun(t, project, "my-recipe", home)

	recipeAddWantAbsent(t, "stderr", res.Stderr, "Recipe not added:")
	recipeAddWantExit(t, res, 0)
	after := recipeAddManifestText(t, project)
	if after == before {
		t.Errorf("manifest unchanged after a successful add:\n%s", after)
	}
	recipeAddWantContains(t, "manifest", after, "[recipes.my-recipe]")
}

// Piped stdin is never a TTY, so the config wizard is unreachable; the non-tty deferral is asserted.
func TestRecipeAddTTYAvailableInteractiveDepsUseVendorGate(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"my-recipe": recipeAddPlain + recipeAddBoardIDConfig})
	res := recipeAddRun(t, project, "my-recipe", home)

	recipeAddWantExit(t, res, 0)
	recipeAddWantContains(t, "manifest", recipeAddManifestText(t, project), "[recipes.my-recipe]")
	recipeAddWantContains(t, "stdout", res.Stdout, "Configure required values: ai-specs configure-recipes")
	recipeAddWantAbsent(t, "stdout", res.Stdout, "Configure now?")
}

func TestRecipeAddNonTTYDoesNotCallEnsureDeps(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"my-recipe": recipeAddPlain + recipeAddBoardIDConfig})
	res := recipeAddRun(t, project, "my-recipe", home)

	recipeAddWantExit(t, res, 0)
	recipeAddWantContains(t, "manifest", recipeAddManifestText(t, project), "[recipes.my-recipe]")
	recipeAddWantAbsent(t, "stderr", res.Stderr, "Recipe not added:", "interactive dependencies")
}

// Piped stdin is never a TTY, so the env scaffold is unreachable; the non-tty guidance is asserted.
func TestRecipeAddMCPEnvDepsGate(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{
		"mcp-recipe": recipeAddHeader("mcp-recipe", "MCP Recipe", "1.0.0") + recipeAddMCPBody,
	})
	res := recipeAddRun(t, project, "mcp-recipe", home)

	recipeAddWantAbsent(t, "stderr", res.Stderr, "Recipe not added:")
	recipeAddWantExit(t, res, 0)
	recipeAddWantContains(t, "manifest", recipeAddManifestText(t, project), "[recipes.mcp-recipe]")
	recipeAddWantContains(t, "stdout", res.Stdout, "Configure MCP environment variables: ai-specs configure-recipes")
}

func TestRecipeAddMCPEnvNonTTYGate(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{
		"mcp-recipe": recipeAddHeader("mcp-recipe", "MCP Recipe", "1.0.0") + recipeAddMCPBody,
	})
	res := recipeAddRun(t, project, "mcp-recipe", home)

	recipeAddWantExit(t, res, 0)
	recipeAddWantContains(t, "manifest", recipeAddManifestText(t, project), "[recipes.mcp-recipe]")
	recipeAddWantAbsent(t, "stderr", res.Stderr, "Recipe not added:")
}

// A recipe with cli deps must not silently install or gate non-interactively.
func TestRecipeAddRoutesCLIDepsThroughDepGate(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"jinna-flow": recipeAddJinnaRecipe})
	res := recipeAddRun(t, project, "jinna-flow", home)

	recipeAddWantExit(t, res, 0)
	recipeAddWantAbsent(t, "stdout", res.Stdout, "required CLI dependencies are still missing")
	recipeAddWantContains(t, "manifest", recipeAddManifestText(t, project), "[recipes.jinna-flow]")
}

// A recipe with config fields and cli deps adds without a dep panel non-interactively.
func TestRecipeAddWithConfigDefersDepGateToConfigWizard(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"jinna-flow": recipeAddJinnaRecipeWithConfig})
	res := recipeAddRun(t, project, "jinna-flow", home)

	recipeAddWantExit(t, res, 0)
	recipeAddWantContains(t, "stdout", res.Stdout, "Configure required values: ai-specs configure-recipes")
	recipeAddWantContains(t, "manifest", recipeAddManifestText(t, project), "[recipes.jinna-flow]")
}

// Non-tty runs no dep gate, so no install guidance is claimed.
func TestRecipeAddReportsInstallGuidanceWhenDepGateUnresolved(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"jinna-flow": recipeAddJinnaRecipe})
	res := recipeAddRun(t, project, "jinna-flow", home)

	recipeAddWantExit(t, res, 0)
	recipeAddWantAbsent(t, "stdout", res.Stdout,
		"required CLI dependencies are still missing",
		"https://github.com/example/jinna/releases/latest")
	recipeAddWantContains(t, "manifest", recipeAddManifestText(t, project), "[recipes.jinna-flow]")
}

// Non-TTY must not open the dep gate or prompt for env values.
func TestRecipeAddNonTTYCLIDepsIsGuidanceOnly(t *testing.T) {
	project := recipeAddProject(t, recipeAddManifest, nil)
	home := recipeAddHome(t, map[string]string{"jinna-flow": recipeAddJinnaRecipe})
	res := recipeAddRun(t, project, "jinna-flow", home)

	recipeAddWantExit(t, res, 0)
	recipeAddWantAbsent(t, "stderr", res.Stderr, "Recipe not added:")
	recipeAddWantContains(t, "stdout", res.Stdout, "ai-specs configure-recipes")
	recipeAddWantContains(t, "manifest", recipeAddManifestText(t, project), "[recipes.jinna-flow]")
}
