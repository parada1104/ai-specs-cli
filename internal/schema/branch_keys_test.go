package schema

import (
	"reflect"
	"strings"
	"testing"
)

// ROB-15 S2: the recipe tree is derived from the recipe's own declarations.
// BranchKeys names every config key a when_config or required_when depends on,
// and FieldAppliesFor drops the fields required only under another branch.

func TestBranchKeysCollectsEveryConditionKeySorted(t *testing.T) {
	recipe, err := validateRecipeSrc(t, trackerFlowProviderBody)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if got, want := recipe.BranchKeys(), []string{"provider"}; !reflect.DeepEqual(got, want) {
		t.Errorf("BranchKeys = %v, want %v", got, want)
	}
}

func TestBranchKeysIsEmptyWithoutConditions(t *testing.T) {
	recipe, err := validateRecipeSrc(t, `
[config.name]
required = false
type = "string"

[[provides.mcp]]
id = "always"
command = "npx"
`)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if got := recipe.BranchKeys(); len(got) != 0 {
		t.Errorf("BranchKeys = %v, want none", got)
	}
}

func TestFieldAppliesForFollowsTheAnsweredBranch(t *testing.T) {
	recipe, err := validateRecipeSrc(t, trackerFlowProviderBody)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	cases := []struct {
		key      string
		provider string
		want     bool
	}{
		{"board_id", "trello", true},
		{"board_id", "linear", false},
		{"team_key", "linear", true},
		{"team_key", "trello", false},
		{"provider", "jinna", true},
		{"undeclared", "trello", false},
	}
	for _, c := range cases {
		got := recipe.FieldAppliesFor(c.key, map[string]any{"provider": c.provider})
		if got != c.want {
			t.Errorf("FieldAppliesFor(%q, provider=%s) = %v, want %v", c.key, c.provider, got, c.want)
		}
	}
	// A missing branch answer takes the declared default (trello).
	if !recipe.FieldAppliesFor("board_id", nil) || recipe.FieldAppliesFor("team_key", nil) {
		t.Errorf("FieldAppliesFor over defaults must follow provider default trello")
	}
}

// ROB-15 fix: a field's when_config scopes it to a branch without making it
// required there (trello's list fields, jinna's project).
func TestFieldWhenConfigScopesWithoutRequiring(t *testing.T) {
	recipe, err := validateRecipeSrc(t, `
[config.provider]
required = false
type = "string"
default = "trello"
enum = ["trello", "linear"]

[config.done_list]
required = false
type = "string"
when_config = { provider = "trello" }
`)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if got, want := recipe.BranchKeys(), []string{"provider"}; !reflect.DeepEqual(got, want) {
		t.Errorf("BranchKeys = %v, want %v", got, want)
	}
	if !recipe.FieldAppliesFor("done_list", map[string]any{"provider": "trello"}) ||
		recipe.FieldAppliesFor("done_list", map[string]any{"provider": "linear"}) {
		t.Errorf("done_list must apply under trello only")
	}
	if recipe.FieldRequiredFor("done_list", map[string]any{"provider": "trello"}) {
		t.Errorf("when_config must not make done_list required")
	}
}

func TestFieldWhenConfigRejectsUndeclaredKey(t *testing.T) {
	_, err := validateRecipeSrc(t, `
[config.done_list]
required = false
type = "string"
when_config = { tracker = "trello" }
`)
	if err == nil || !strings.Contains(err.Error(), "[config.done_list].when_config: key 'tracker' is not a declared [config] field") {
		t.Fatalf("err = %v, want the undeclared when_config key error", err)
	}
}
