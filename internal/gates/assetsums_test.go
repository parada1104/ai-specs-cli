package gates

// R-c: a change to a project-declared embedded asset root must travel with the
// declared sums file. Every case builds a git fixture and grades its real diff.

import (
	"path/filepath"
	"strings"
	"testing"
)

// assetSumsRepo is a git repository whose baseline manifest declares the asset
// roots and sums file, or neither when declare is false.
func assetSumsRepo(t *testing.T, declare bool) (root, base string) {
	t.Helper()
	root = t.TempDir()
	gitRun(t, root, "init", "-q")
	gitRun(t, root, "config", "user.email", "test@example.invalid")
	gitRun(t, root, "config", "user.name", "test")
	manifest := "[recipes.plan-build-flow.config]\nmode = \"odd\"\n"
	if declare {
		manifest += "asset_roots = [\"catalog\", \"templates\"]\nasset_sums = \"bin/SHA256SUMS\"\n"
	}
	writeFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), manifest)
	writeFile(t, filepath.Join(root, "README.md"), "# base\n")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "baseline")
	return root, strings.TrimSpace(gitOutput(t, root, "rev-parse", "HEAD"))
}

func commitPaths(t *testing.T, root string, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		writeFile(t, filepath.Join(root, filepath.FromSlash(rel)), "changed\n")
	}
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "change")
}

func TestAssetSumsBlocksAnAssetChangeWithoutTheSums(t *testing.T) {
	root, base := assetSumsRepo(t, true)
	commitPaths(t, root, "catalog/a.txt", "catalog/b.txt")

	blockers := refutations(root, "odd", "thing", &base)
	joined := joinedBlockers(blockers)
	if len(blockers) != 1 || !strings.HasPrefix(joined, "R-c:") {
		t.Fatalf("Refutations = %q, want one R-c blocker", blockers)
	}
	for _, want := range []string{"bin/SHA256SUMS", "catalog/a.txt", "and 1 more", "release build", "same commit"} {
		if !strings.Contains(joined, want) {
			t.Errorf("blocker %q does not contain %q", joined, want)
		}
	}
}

func TestAssetSumsPassesWhenTheSumsTravelWithTheAssets(t *testing.T) {
	root, base := assetSumsRepo(t, true)
	commitPaths(t, root, "templates/x.tmpl", "bin/SHA256SUMS")
	if blockers := refutations(root, "odd", "thing", &base); len(blockers) != 0 {
		t.Fatalf("Refutations = %q, want none", blockers)
	}
}

func TestAssetSumsPassesWhenNoAssetIsTouched(t *testing.T) {
	root, base := assetSumsRepo(t, true)
	commitPaths(t, root, "catalogue/near-miss.txt", "docs/a.md")
	if blockers := refutations(root, "odd", "thing", &base); len(blockers) != 0 {
		t.Fatalf("Refutations = %q, want none", blockers)
	}
}

func TestAssetSumsIsNotGradedWhenTheProjectDeclaresNothing(t *testing.T) {
	root, base := assetSumsRepo(t, false)
	commitPaths(t, root, "catalog/a.txt")
	if blockers := refutations(root, "odd", "thing", &base); len(blockers) != 0 {
		t.Fatalf("Refutations = %q, want none", blockers)
	}
	if file, roots := assetSumsRule(root, base); file != "" || roots != nil {
		t.Fatalf("assetSumsRule = %q, %q, want no rule", file, roots)
	}
}

// baseWith commits files into the baseline and returns the new base revision.
func baseWith(t *testing.T, root string, rels ...string) string {
	t.Helper()
	commitPaths(t, root, rels...)
	return strings.TrimSpace(gitOutput(t, root, "rev-parse", "HEAD"))
}

func TestAssetSumsExemptsFilesInABaseNestedGoModule(t *testing.T) {
	root, _ := assetSumsRepo(t, true)
	base := baseWith(t, root, "catalog/recipes/worktree-flow/gate/go.mod")
	commitPaths(t, root, "catalog/recipes/worktree-flow/gate/runner/x_test.go", "catalog/recipes/worktree-flow/gate/go.mod")
	if blockers := refutations(root, "odd", "thing", &base); len(blockers) != 0 {
		t.Fatalf("nested-module file: Refutations = %q, want none", blockers)
	}
}

func TestAssetSumsStillReportsAPlainAssetBesideANestedModule(t *testing.T) {
	root, _ := assetSumsRepo(t, true)
	base := baseWith(t, root, "catalog/recipes/worktree-flow/gate/go.mod")
	commitPaths(t, root, "catalog/recipes/worktree-flow/gate/x.go", "catalog/recipes/jinna-mcp-recipe/recipe.toml")
	joined := joinedBlockers(refutations(root, "odd", "thing", &base))
	if !strings.Contains(joined, "catalog/recipes/jinna-mcp-recipe/recipe.toml") || strings.Contains(joined, "gate/") {
		t.Fatalf("real asset must still be reported alone, got %q", joined)
	}
}

func TestAssetSumsAddedGoModDoesNotExemptItselfOrItsSiblings(t *testing.T) {
	root, base := assetSumsRepo(t, true)
	commitPaths(t, root, "catalog/recipes/jinna-mcp-recipe/go.mod", "catalog/recipes/jinna-mcp-recipe/recipe.toml")
	joined := joinedBlockers(refutations(root, "odd", "thing", &base))
	for _, want := range []string{"R-c:", "catalog/recipes/jinna-mcp-recipe/go.mod", "and 1 more"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("blocker %q does not contain %q", joined, want)
		}
	}
}

func TestAssetSumsDeletedGoModDoesNotExemptItsSiblings(t *testing.T) {
	root, _ := assetSumsRepo(t, true)
	base := baseWith(t, root, "catalog/g/go.mod", "catalog/g/x.go")
	gitRun(t, root, "rm", "-q", "catalog/g/go.mod")
	commitPaths(t, root, "catalog/g/y.go")
	joined := joinedBlockers(refutations(root, "odd", "thing", &base))
	for _, want := range []string{"R-c:", "catalog/g/go.mod", "and 1 more"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("blocker %q does not contain %q", joined, want)
		}
	}
}

func TestAssetSumsUntrackedGoModDoesNotExempt(t *testing.T) {
	root, base := assetSumsRepo(t, true)
	commitPaths(t, root, "catalog/recipes/jinna-mcp-recipe/recipe.toml")
	writeFile(t, filepath.Join(root, "catalog", "recipes", "jinna-mcp-recipe", "go.mod"), "module x\n")
	joined := joinedBlockers(refutations(root, "odd", "thing", &base))
	if !strings.Contains(joined, "R-c:") || !strings.Contains(joined, "catalog/recipes/jinna-mcp-recipe/recipe.toml") {
		t.Fatalf("untracked go.mod must not exempt the asset change, got %q", joined)
	}
}

func TestAssetSumsGoModNameIsCaseSensitive(t *testing.T) {
	root, _ := assetSumsRepo(t, true)
	base := baseWith(t, root, "catalog/a/GO.MOD")
	commitPaths(t, root, "catalog/a/x.txt")
	joined := joinedBlockers(refutations(root, "odd", "thing", &base))
	if !strings.Contains(joined, "R-c:") || !strings.Contains(joined, "catalog/a/x.txt") {
		t.Fatalf("GO.MOD must not exempt, got %q", joined)
	}
}

func TestInNestedModuleRefusesDotDotSegments(t *testing.T) {
	mods := map[string]bool{"catalog/a": true}
	if !inNestedModule(mods, "catalog", "catalog/a/x") {
		t.Fatal("control: catalog/a/x must be exempt")
	}
	if inNestedModule(mods, "catalog", "catalog/a/../../evil/x") {
		t.Fatal("a path with a .. segment must never be exempt")
	}
}
