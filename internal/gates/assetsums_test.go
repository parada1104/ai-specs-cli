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

func TestAssetSumsExemptsFilesInANestedGoModule(t *testing.T) {
	root, base := assetSumsRepo(t, true)
	writeFile(t, filepath.Join(root, "catalog", "recipes", "worktree-flow", "gate", "go.mod"), "module gate\n")
	commitPaths(t, root, "catalog/recipes/worktree-flow/gate/runner/x_test.go", "catalog/recipes/worktree-flow/gate/go.mod")
	if blockers := refutations(root, "odd", "thing", &base); len(blockers) != 0 {
		t.Fatalf("nested-module file: Refutations = %q, want none", blockers)
	}

	commitPaths(t, root, "catalog/recipes/jinna-mcp-recipe/recipe.toml")
	joined := joinedBlockers(refutations(root, "odd", "thing", &base))
	if !strings.Contains(joined, "catalog/recipes/jinna-mcp-recipe/recipe.toml") || strings.Contains(joined, "gate/") {
		t.Fatalf("real asset must still be reported alone, got %q", joined)
	}
}
