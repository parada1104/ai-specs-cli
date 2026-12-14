// Ported from tests/test_tdd_flow_recipe.py: the tdd-flow recipe observed
// through recipe add, sync and the catalog declaration. Version 2.0.0 (C3) is a
// light recipe: one optional skill, no /tdd command, no config, no capability.
// Shares the recipe fixture and TOML helpers of session_context_recipe_test.go.
package blackbox

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestTDDFlowRecipeIsASlimSkillOnlyRecipe(t *testing.T) {
	f := newRecipeFixture(t)
	result := f.recipeAdd(t, "tdd-flow")
	for _, want := range []string{
		"Recipe 'tdd-flow' added to the manifest.",
		"The next sync will materialize:",
		"- skills: tdd-flow",
	} {
		if !strings.Contains(result.Stdout, want) {
			t.Errorf("recipe add stdout missing %q:\n%s", want, result.Stdout)
		}
	}
	if strings.Contains(result.Stdout, "- commands: tdd") {
		t.Errorf("recipe add still promises the retired /tdd command:\n%s", result.Stdout)
	}

	raw := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "tdd-flow", "recipe.toml"))
	if !regexp.MustCompile(`(?m)^id = "tdd-flow"$`).MatchString(tomlSection(t, raw, "[recipe]")) {
		t.Errorf("recipe.id is not tdd-flow")
	}
	if !regexp.MustCompile(`(?m)^version = "2\.0\.0"$`).MatchString(tomlSection(t, raw, "[recipe]")) {
		t.Errorf("recipe.version is not 2.0.0")
	}
	if !slices.Contains(providedPairs(t, raw, providesSkills), [2]string{"tdd-flow", "bundled"}) {
		t.Errorf("provides.skills missing (tdd-flow, bundled)")
	}
	for _, retired := range []string{"[config", "[[capabilities]]", "[[hooks]]", "test-runner", "provides.brief", "commands = ["} {
		if strings.Contains(raw, retired) {
			t.Errorf("recipe.toml still declares %q", retired)
		}
	}
}

func TestTDDFlowMaterializeProducesOnlyTheSkill(t *testing.T) {
	f := newRecipeFixture(t)
	f.recipeAdd(t, "tdd-flow")
	result := f.sync(t)
	if result.Code != 0 {
		t.Fatalf("sync exit %d: %s", result.Code, result.Output())
	}

	if skill := filepath.Join(f.cache(t), ".recipe", "tdd-flow", "skills", "tdd-flow", "SKILL.md"); !isFile(skill) {
		t.Errorf("missing bundled skill at %s", skill)
	}
	if cmd := filepath.Join(f.cache(t), "commands", "tdd.md"); exists(cmd) {
		t.Errorf("retired /tdd command must not materialize: %s", cmd)
	}
	if doc := filepath.Join(f.project, "ai-specs", "recipes", "tdd-flow", "README.md"); exists(doc) {
		t.Errorf("README must not be materialized at %s", doc)
	}
}
