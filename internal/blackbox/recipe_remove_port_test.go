package blackbox

import (
	"path/filepath"
	"strings"
	"testing"
)

// Ported from tests/test_recipe_remove.py.
//
// Deleted, carried by internal/cli.TestRecipeRemoveDifferentialAgainstShell and
// its locked fixtures (byte-for-byte whole-tree comparison of stdout, stderr,
// exit code, manifest and lock, which also catches a leaked temp file):
//   - test_remove_preserves_managed_and_agents_in_lock
//   - test_remove_preserves_multiline_string_blank_lines
//   - test_remove_invalid_result_restores_manifest

// test_recipe_remove.RecipeRemoveCliTests.test_remove_tolerates_already_invalid_manifest
func TestRecipeRemovePortToleratesAnAlreadyInvalidManifest(t *testing.T) {
	project := TempDir(t)
	manifest := filepath.Join(project, "ai-specs", "ai-specs.toml")
	WriteFile(t, manifest, "[project]\nname = \"test\"\nbroken line\n[recipes.foo]\nenabled = true\n")

	res := Run(t, project, "recipe", "remove", "foo")

	if res.Code != 0 {
		t.Fatalf("exit = %d, stderr = %q", res.Code, res.Stderr)
	}
	if raw := ReadFile(t, manifest); strings.Contains(raw, "[recipes.foo]") {
		t.Errorf("[recipes.foo] still in the manifest:\n%s", raw)
	}
}
