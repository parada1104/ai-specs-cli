// Ported from tests/test_recipe_init.py: `ai-specs recipe init` observed at the CLI boundary.
package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const recipeInitTrackerBody = `[recipe]
id = "tracker"
name = "Tracker"
description = "Tracker setup"
version = "1.0"

[init]
prompt = "init.md"
description = "Configure tracker"
needs_manifest = true
needs_mcp = ["trello", "missing-mcp"]

[config.board_id]
required = true
type = "string"

[config.timeout]
required = false
type = "integer"
default = 30

[[provides.mcp]]
id = "trello"
command = "npx"
args = ["-y", "@recipe/trello"]
env = { API_TOKEN = "recipe-secret" }

[[provides.templates]]
source = "templates/mapping.toml"
target = "ai-specs/trello-mapping.toml"
condition = "not_exists"
`

const (
	recipeInitTrackerInitMD  = "# Tracker init\nChoose a board and list mapping.\n"
	recipeInitTrackerMapping = "[mapping]\n"
)

// recipeInitWriteTracker writes the tracker recipe files under dir.
func recipeInitWriteTracker(t *testing.T, dir string) {
	t.Helper()
	WriteFile(t, filepath.Join(dir, "init.md"), recipeInitTrackerInitMD)
	WriteFile(t, filepath.Join(dir, "templates", "mapping.toml"), recipeInitTrackerMapping)
	WriteFile(t, filepath.Join(dir, "recipe.toml"), recipeInitTrackerBody)
}

// recipeInitProject builds a project with a manifest and a project-local tracker catalog.
func recipeInitProject(t *testing.T, installed bool, config string) string {
	t.Helper()
	root := TempDir(t)
	manifest := "[project]\nname = \"fixture\"\n\n" +
		"[agents]\nenabled = [\"claude\", \"opencode\"]\n\n" +
		"[mcp.trello]\ncommand = \"npx\"\nargs = [\"-y\", \"@trello/mcp\"]\n" +
		"env = { TRELLO_TOKEN = \"$TRELLO_TOKEN\", literal_secret = \"super-secret\" }\n" +
		"headers = { Authorization = \"literal-auth\" }\n\n"
	if installed {
		manifest += "[recipes.tracker]\nenabled = true\nversion = \"1.0\"\n"
		if config != "" {
			manifest += "\n[recipes.tracker.config]\n" + config + "\n"
		}
	}
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), manifest)
	recipeInitWriteTracker(t, filepath.Join(root, "catalog", "recipes", "tracker"))
	return root
}

// recipeInitHome builds an isolated install root with an EMPTY catalog plus the tracker recipe.
func recipeInitHome(t *testing.T) string {
	t.Helper()
	home := isolatedHomeIn(t, TempDir(t), false)
	recipeInitWriteTracker(t, PopulateCatalog(t, home, "tracker", recipeInitTrackerBody))
	return home
}

// recipeInitRun runs `recipe init <id> <project>`; an empty home uses a fresh isolated home.
func recipeInitRun(t *testing.T, project, id, home string) Result {
	t.Helper()
	return RunWith(t, project, Options{Home: home}, "recipe", "init", id)
}

// recipeInitSnapshot maps relative paths to a kind and a symlink target or content hash.
func recipeInitSnapshot(t *testing.T, root string) map[string][2]string {
	t.Helper()
	out := map[string][2]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			out[rel] = [2]string{"symlink", target}
		case d.IsDir():
			out[rel] = [2]string{"dir", ""}
		default:
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			out[rel] = [2]string{"file", hex.EncodeToString(sum[:])}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("snapshotting %s: %v", root, err)
	}
	return out
}

func recipeInitWantContains(t *testing.T, stream, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s missing %q:\n%s", stream, want, text)
		}
	}
}

func recipeInitWantAbsent(t *testing.T, stream, text string, unwanted ...string) {
	t.Helper()
	for _, bad := range unwanted {
		if strings.Contains(text, bad) {
			t.Errorf("%s must not contain %q:\n%s", stream, bad, text)
		}
	}
}

func TestRecipeInitBriefForInstalledRecipeIsReadOnlyAndContextRich(t *testing.T) {
	root := recipeInitProject(t, true, "board_id = \"abc123\"\n")
	res := recipeInitRun(t, root, "tracker", recipeInitHome(t))
	if res.Code != 0 {
		t.Fatalf("exit %d:\n%s", res.Code, res.Output())
	}
	recipeInitWantContains(t, "stdout", res.Stdout, "# Recipe Init Brief")
}

func TestRecipeInitBriefReportsExistingConfigWithoutDuplicatingKeys(t *testing.T) {
	root := recipeInitProject(t, true, "board_id = \"abc123\"\n")
	res := recipeInitRun(t, root, "tracker", recipeInitHome(t))
	if res.Code != 0 {
		t.Fatalf("exit %d:\n%s", res.Code, res.Output())
	}
	recipeInitWantContains(t, "stdout", res.Stdout,
		"Install state: installed",
		"Existing config keys: board_id",
		"Update existing key `board_id`")
	recipeInitWantAbsent(t, "stdout", res.Stdout, "board_id =")
}

func TestRecipeInitAvailableRecipeBeforeAddGivesReviewableManifestGuidance(t *testing.T) {
	root := recipeInitProject(t, false, "")
	res := recipeInitRun(t, root, "tracker", recipeInitHome(t))
	if res.Code != 0 {
		t.Fatalf("exit %d:\n%s", res.Code, res.Output())
	}
	recipeInitWantContains(t, "stdout", res.Stdout,
		"Install state: available (not installed)",
		"[recipes.tracker]")
}

func TestRecipeInitMissingRecipeFails(t *testing.T) {
	root := recipeInitProject(t, true, "")
	res := recipeInitRun(t, root, "missing", recipeInitHome(t))
	if res.Code != 1 {
		t.Fatalf("exit %d, want 1:\n%s", res.Code, res.Output())
	}
	recipeInitWantContains(t, "stderr", res.Stderr, "Recipe 'missing' not found")
}

func TestRecipeInitRejectsInternalTestRecipe(t *testing.T) {
	root := recipeInitProject(t, true, "")
	res := recipeInitRun(t, root, "test-fixture", recipeInitHome(t))
	if res.Code != 1 {
		t.Fatalf("exit %d, want 1:\n%s", res.Code, res.Output())
	}
	recipeInitWantContains(t, "stderr", res.Stderr, "internal test fixture")
}

func TestRecipeInitUninitializedProjectFailsWithoutMutating(t *testing.T) {
	root := TempDir(t)
	res := recipeInitRun(t, root, "tracker", "")
	if res.Code != 1 {
		t.Fatalf("exit %d, want 1:\n%s", res.Code, res.Output())
	}
	recipeInitWantContains(t, "stderr", res.Stderr, "Project not initialized")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("project was mutated: %d entries", len(entries))
	}
}

func TestRecipeInitRecipeWithoutInitWorkflowFails(t *testing.T) {
	root := recipeInitProject(t, true, "")
	home := recipeInitHome(t)
	recipeTOML := filepath.Join(home, "catalog", "recipes", "tracker", "recipe.toml")
	text := ReadFile(t, recipeTOML)
	initBlock := "[init]\nprompt = \"init.md\"\ndescription = \"Configure tracker\"\n" +
		"needs_manifest = true\nneeds_mcp = [\"trello\", \"missing-mcp\"]\n\n"
	stripped := strings.ReplaceAll(text, initBlock, "")
	if stripped == text {
		t.Fatalf("init block not found in %s", recipeTOML)
	}
	WriteFile(t, recipeTOML, stripped)
	res := recipeInitRun(t, root, "tracker", home)
	if res.Code != 1 {
		t.Fatalf("exit %d, want 1:\n%s", res.Code, res.Output())
	}
	recipeInitWantContains(t, "stderr", res.Stderr, "has no init workflow")
}

func TestRecipeInitMCPDiscoveryRedactsSecretsAndMentionsManifestPrecedence(t *testing.T) {
	root := recipeInitProject(t, true, "board_id = \"abc123\"\n")
	res := recipeInitRun(t, root, "tracker", recipeInitHome(t))
	if res.Code != 0 {
		t.Fatalf("exit %d:\n%s", res.Code, res.Output())
	}
	recipeInitWantContains(t, "stdout", res.Stdout,
		"trello: configured",
		"missing-mcp: missing",
		"${TRELLO_TOKEN}",
		"literal_secret: ***",
		"Authorization: ***",
		"API_TOKEN: ***",
		"project manifest values take precedence")
	recipeInitWantAbsent(t, "stdout", res.Stdout, "super-secret", "literal-auth", "recipe-secret")
}

func TestRecipeInitUnknownConfigKeysAreReportedWithoutClaimingSyncSuccess(t *testing.T) {
	root := recipeInitProject(t, true, "board_id = \"abc123\"\nunknown = \"value\"\n")
	res := recipeInitRun(t, root, "tracker", recipeInitHome(t))
	if res.Code != 0 {
		t.Fatalf("exit %d:\n%s", res.Code, res.Output())
	}
	recipeInitWantContains(t, "stdout", res.Stdout, "Unknown config keys: unknown", "sync still validates")
}

func TestRecipeInitTemplatePreviewReportsExistingTargetsWithoutOverwrite(t *testing.T) {
	root := recipeInitProject(t, true, "")
	target := filepath.Join(root, "ai-specs", "trello-mapping.toml")
	WriteFile(t, target, "existing")
	res := recipeInitRun(t, root, "tracker", recipeInitHome(t))
	if res.Code != 0 {
		t.Fatalf("exit %d:\n%s", res.Code, res.Output())
	}
	recipeInitWantContains(t, "stdout", res.Stdout,
		"ai-specs/trello-mapping.toml", "exists", "review update/skip/diff")
	if got := ReadFile(t, target); got != "existing" {
		t.Errorf("template target overwritten: %q", got)
	}
}

func TestRecipeInitCLIDispatchSuccessAndUsageErrors(t *testing.T) {
	root := recipeInitProject(t, true, "board_id = \"abc123\"\n")
	home := recipeInitHome(t)
	res := recipeInitRun(t, root, "tracker", home)
	if res.Code != 0 {
		t.Fatalf("exit %d:\n%s", res.Code, res.Output())
	}
	recipeInitWantContains(t, "stdout", res.Stdout, "# Recipe Init Brief")
	if res.Stderr != "" {
		t.Errorf("stderr = %q, want empty", res.Stderr)
	}

	missing := RunWith(t, root, Options{Home: home, NoProjectPath: true}, "recipe", "init")
	if missing.Code != 2 {
		t.Fatalf("missing id exit %d, want 2:\n%s", missing.Code, missing.Output())
	}
	recipeInitWantContains(t, "stderr", missing.Stderr, "missing recipe id")
}

func TestRecipeInitDoesNotSyncOrMaterialize(t *testing.T) {
	root := recipeInitProject(t, true, "board_id = \"abc123\"\n")
	home := recipeInitHome(t)
	before := recipeInitSnapshot(t, root)
	res := recipeInitRun(t, root, "tracker", home)
	if res.Code != 0 {
		t.Fatalf("exit %d:\n%s", res.Code, res.Output())
	}
	recipeInitWantContains(t, "stdout", res.Stdout, "No files were changed")
	// Equal snapshots mean nothing was created, deleted or modified.
	if after := recipeInitSnapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Errorf("project tree changed:\nbefore=%v\nafter=%v", before, after)
	}
	for _, path := range []string{
		filepath.Join(root, "ai-specs", ".recipe"),
		filepath.Join(root, "ai-specs", ".tmp", "recipe-mcp.json"),
	} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("%s must not exist (err=%v)", path, err)
		}
	}
}

// Python defined this test twice (a "_v2" copy with an identical body); one Go test covers both.
func TestRecipeInitTrelloUsesCLICatalogWhenProjectHasNoLocalCatalog(t *testing.T) {
	root := TempDir(t)
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = \"fixture\"\n\n[agents]\nenabled = [\"claude\"]\n\n"+
			"[mcp.trello]\ncommand = \"npx\"\nargs = [\"-y\", \"@trello/mcp\"]\n")
	// An empty home builds an isolated install root whose catalog is the repository catalog.
	res := recipeInitRun(t, root, "trello-mcp-workflow", "")
	if res.Code != 0 {
		t.Fatalf("exit %d:\n%s", res.Code, res.Output())
	}
	recipeInitWantContains(t, "stdout", res.Stdout,
		"- ID: trello-mcp-workflow",
		"- Install state: available (not installed)",
		"Configure Trello board and list mappings before sync",
		"board_id",
		"trello: configured",
		"# Recipe Init Contract")
}

// Python defined this test twice with an identical body; one Go test covers both.
func TestRecipeInitIgnoresProjectLocalCatalogInFavorOfCLICatalog(t *testing.T) {
	root := recipeInitProject(t, true, "board_id = \"abc123\"\n")
	localTOML := filepath.Join(root, "catalog", "recipes", "tracker", "recipe.toml")
	text := ReadFile(t, localTOML)
	edited := strings.ReplaceAll(strings.ReplaceAll(text,
		"name = \"Tracker\"", "name = \"Local Tracker\""),
		"version = \"1.0\"", "version = \"9.9\"")
	if edited == text {
		t.Fatalf("local recipe edit did not apply to %s", localTOML)
	}
	WriteFile(t, localTOML, edited)
	res := recipeInitRun(t, root, "tracker", recipeInitHome(t))
	if res.Code != 0 {
		t.Fatalf("exit %d:\n%s", res.Code, res.Output())
	}
	recipeInitWantContains(t, "stdout", res.Stdout, "- Name: Tracker", "- Version: 1.0")
	recipeInitWantAbsent(t, "stdout", res.Stdout, "Local Tracker", "9.9")
}
