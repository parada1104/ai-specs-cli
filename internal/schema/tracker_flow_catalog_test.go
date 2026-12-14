package schema

import (
	"reflect"
	"testing"
)

// ROB-14 C1: the shipped catalog/recipes/tracker-flow/recipe.toml carries the
// provider contract. Loaded through the real schema, so a drift in the catalog
// fails here.

func loadTrackerFlowCatalog(t *testing.T) *Recipe {
	t.Helper()
	recipe, err := LoadRecipeToml("../../catalog/recipes/tracker-flow/recipe.toml")
	if err != nil {
		t.Fatalf("tracker-flow recipe must load: %v", err)
	}
	return recipe
}

func TestTrackerFlowCatalogIdentityAndCapabilities(t *testing.T) {
	recipe := loadTrackerFlowCatalog(t)
	if recipe.ID != "tracker-flow" {
		t.Errorf("id = %q, want tracker-flow", recipe.ID)
	}
	if !reflect.DeepEqual(recipe.Tags, []string{"tracker"}) {
		t.Errorf("tags = %v, want [tracker]", recipe.Tags)
	}
	caps := []string{}
	for _, c := range recipe.Capabilities {
		caps = append(caps, c.ID)
	}
	if !reflect.DeepEqual(caps, []string{"tracker"}) {
		t.Errorf("capabilities = %v, want exactly [tracker] (no trello-* capabilities)", caps)
	}
	if recipe.Init != nil && len(recipe.Init.NeedsMCP) != 0 {
		t.Errorf("[init] needs_mcp must be dropped (it cannot be conditional), got %v", recipe.Init.NeedsMCP)
	}
}

func TestTrackerFlowCatalogProviderContract(t *testing.T) {
	recipe := loadTrackerFlowCatalog(t)
	provider := recipe.ConfigSchema.Fields["provider"]
	if provider == nil || provider.Required || provider.Default != "trello" {
		t.Fatalf("provider must be optional with default trello, got %+v", provider)
	}
	if !reflect.DeepEqual(provider.Enum, []string{"trello", "linear", "jinna"}) {
		t.Errorf("provider enum = %v, want trello|linear|jinna", provider.Enum)
	}
	cases := map[string]map[string]string{
		"board_id": {"provider": "trello"},
		"team_key": {"provider": "linear"},
	}
	for key, want := range cases {
		if got := recipe.ConfigSchema.Fields[key].RequiredWhen; !reflect.DeepEqual(got, want) {
			t.Errorf("%s required_when = %v, want %v", key, got, want)
		}
		if recipe.ConfigSchema.Fields[key].Required {
			t.Errorf("%s must not be unconditionally required", key)
		}
	}
	if !recipe.FieldRequiredFor("board_id", nil) {
		t.Error("board_id must be required under the default trello provider")
	}
	if recipe.FieldRequiredFor("board_id", map[string]any{"provider": "linear"}) {
		t.Error("board_id must not be required under linear")
	}
	if !recipe.FieldRequiredFor("team_key", map[string]any{"provider": "linear"}) {
		t.Error("team_key must be required under linear")
	}
}

func TestTrackerFlowCatalogPresetsPerProvider(t *testing.T) {
	recipe := loadTrackerFlowCatalog(t)
	ids := func(presets []*McpPreset) []string {
		out := []string{}
		for _, p := range presets {
			out = append(out, p.ID)
		}
		return out
	}
	if got := ids(recipe.McpPresetsFor(nil)); !reflect.DeepEqual(got, []string{"trello"}) {
		t.Errorf("default provider presets = %v, want [trello]", got)
	}
	if got := ids(recipe.McpPresetsFor(map[string]any{"provider": "linear"})); !reflect.DeepEqual(got, []string{"linear"}) {
		t.Errorf("linear presets = %v, want [linear]", got)
	}
	if got := ids(recipe.McpPresetsFor(map[string]any{"provider": "jinna"})); len(got) != 0 {
		t.Errorf("jinna ships no preset (jinna-mcp-recipe serves it), got %v", got)
	}
	linear := recipe.MCP[1]
	wantArgs := []any{"-y", "mcp-remote@0.18.3", "https://mcp.linear.app/mcp"}
	if linear.ID != "linear" || linear.Config["command"] != "npx" || !reflect.DeepEqual(linear.Config["args"], wantArgs) {
		t.Errorf("linear preset = %+v, want npx mcp-remote@0.18.3 https://mcp.linear.app/mcp", linear)
	}
	if _, hasEnv := linear.Config["env"]; hasEnv {
		t.Errorf("linear preset must carry no env (OAuth), got %v", linear.Config["env"])
	}
}
