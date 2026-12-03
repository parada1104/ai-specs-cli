// Ported from tests/test_tdd_flow_recipe.py: the tdd-flow recipe observed
// through recipe add, sync and the catalog declaration. Shares the recipe
// fixture and TOML helpers of session_context_recipe_test.go.
package blackbox

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestTDDFlowRecipeValidatesAndDeclaresCapability(t *testing.T) {
	f := newRecipeFixture(t)
	result := f.recipeAdd(t, "tdd-flow")
	for _, want := range []string{
		"Recipe 'tdd-flow' added to the manifest.",
		"The next sync will materialize:",
		"- skills: tdd-flow",
		"- commands: tdd",
	} {
		if !strings.Contains(result.Stdout, want) {
			t.Errorf("recipe add stdout missing %q:\n%s", want, result.Stdout)
		}
	}

	raw := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "tdd-flow", "recipe.toml"))
	if !regexp.MustCompile(`(?m)^id = "tdd-flow"$`).MatchString(tomlSection(t, raw, "[recipe]")) {
		t.Errorf("recipe.id is not tdd-flow")
	}
	if !slices.Contains(capabilityIDs(raw), "test-runner") {
		t.Errorf("capabilities %v missing test-runner", capabilityIDs(raw))
	}
	if !slices.Contains(providedPairs(t, raw, providesSkills), [2]string{"tdd-flow", "bundled"}) {
		t.Errorf("provides.skills missing (tdd-flow, bundled)")
	}
	var commands []string
	for _, c := range providedPairs(t, raw, providesCommands) {
		commands = append(commands, c[0])
	}
	if !slices.Contains(commands, "tdd") {
		t.Errorf("provides.commands %v missing tdd", commands)
	}

	// test_command is declared, optional, and carries no invented default.
	field := tomlSection(t, raw, "[config.test_command]")
	if !regexp.MustCompile(`(?m)^required = false$`).MatchString(field) {
		t.Errorf("test_command must be optional (required = false):\n%s", field)
	}
	if !regexp.MustCompile(`(?m)^type = "string"$`).MatchString(field) {
		t.Errorf("test_command type must be string:\n%s", field)
	}
	if regexp.MustCompile(`(?m)^default\b`).MatchString(field) {
		t.Errorf("test_command must not carry an invented default:\n%s", field)
	}
}

func TestTDDFlowMaterializeProducesSkillCommandAndDoc(t *testing.T) {
	f := newRecipeFixture(t)
	f.recipeAdd(t, "tdd-flow")
	result := f.sync(t)
	if result.Code != 0 {
		t.Fatalf("sync exit %d: %s", result.Code, result.Output())
	}

	if skill := filepath.Join(f.cache(t), ".recipe", "tdd-flow", "skills", "tdd-flow", "SKILL.md"); !isFile(skill) {
		t.Errorf("missing bundled skill at %s", skill)
	}
	if cmd := filepath.Join(f.cache(t), "commands", "tdd.md"); !isFile(cmd) {
		t.Errorf("missing command at %s", cmd)
	}
	if doc := filepath.Join(f.project, "ai-specs", "recipes", "tdd-flow", "README.md"); exists(doc) {
		t.Errorf("README must not be materialized at %s", doc)
	}
}
