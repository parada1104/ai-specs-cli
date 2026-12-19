package sync

// ROB-14 (C1): a [[provides.mcp]] preset with when_config is rendered only when
// the bound recipe's config selects it, and its condition key never reaches the
// rendered MCP config. A config field with required_when is enforced by the
// validate-config hook over the merged config.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/toml"
)

const trackerFlowFixtureRecipe = `[recipe]
id = "tracker-fixture"
name = "Tracker Fixture"
description = "d"
version = "1.0.0"

[config.provider]
required = false
type = "string"
default = "trello"
enum = ["trello", "linear"]

[[provides.mcp]]
id = "trello-srv"
command = "npx"
args = ["trello"]
when_config = { provider = "trello" }

[[provides.mcp]]
id = "linear-srv"
command = "npx"
args = ["linear"]
when_config = { provider = "linear" }
`

func writeTrackerFixtureCatalog(t *testing.T) string {
	t.Helper()
	catalog := t.TempDir()
	dir := filepath.Join(catalog, "tracker-fixture")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "recipe.toml"), []byte(trackerFlowFixtureRecipe), 0o644); err != nil {
		t.Fatal(err)
	}
	return catalog
}

func parseTrackerFixtureManifest(t *testing.T, src string) *toml.Table {
	t.Helper()
	tbl, err := toml.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return tbl
}

// The bound provider picks the preset: a linear manifest renders linear-srv and
// not trello-srv, and no rendered server carries a when_config key.
func TestBuildRecipeMCPRendersOnlyTheBoundProviderPreset(t *testing.T) {
	catalog := writeTrackerFixtureCatalog(t)
	manifest := parseTrackerFixtureManifest(t, "[recipes.tracker-fixture]\nenabled = true\n\n"+
		"[recipes.tracker-fixture.config]\nprovider = \"linear\"\n")
	var stderr bytes.Buffer
	merged, err := BuildRecipeMCPFor(catalog, []string{"tracker-fixture"}, manifest, nil, nil, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := merged.get("linear-srv"); !ok {
		t.Errorf("linear-srv must render for provider=linear; keys=%v", merged.keys)
	}
	if _, ok := merged.get("trello-srv"); ok {
		t.Errorf("trello-srv must not render for provider=linear; keys=%v", merged.keys)
	}
	for _, id := range merged.keys {
		cfg, _ := merged.get(id)
		if obj, ok := cfg.(*mcpObj); ok {
			if _, leaked := obj.get("when_config"); leaked {
				t.Errorf("%s: when_config leaked into the rendered config", id)
			}
		}
	}
}

// With no provider in the manifest the field default (trello) decides.
func TestBuildRecipeMCPUsesTheConfigDefaultWhenUnset(t *testing.T) {
	catalog := writeTrackerFixtureCatalog(t)
	manifest := parseTrackerFixtureManifest(t, "[recipes.tracker-fixture]\nenabled = true\n")
	var stderr bytes.Buffer
	merged, err := BuildRecipeMCPFor(catalog, []string{"tracker-fixture"}, manifest, nil, nil, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := merged.get("trello-srv"); !ok {
		t.Errorf("trello-srv must render under the default provider; keys=%v", merged.keys)
	}
	if _, ok := merged.get("linear-srv"); ok {
		t.Errorf("linear-srv must not render under the default provider; keys=%v", merged.keys)
	}
}

// required_when is enforced over the merged config: a linear provider without
// team_key fails validate-config, the trello provider does not need it.
func TestValidateConfigEnforcesRequiredWhen(t *testing.T) {
	src := "[recipe]\nid = \"x\"\nname = \"X\"\ndescription = \"d\"\nversion = \"1\"\n\n" +
		"[config.provider]\nrequired = false\ntype = \"string\"\ndefault = \"trello\"\n\n" +
		"[config.team_key]\nrequired = false\ntype = \"string\"\nrequired_when = { provider = \"linear\" }\n\n" +
		"[[hooks]]\nevent = \"on-sync\"\naction = \"validate-config\"\n"
	tbl, err := toml.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := schema.ValidateRecipeToml(tbl, "")
	if err != nil {
		t.Fatal(err)
	}
	order := []string{"provider", "team_key"}

	err = hooksValidateConfig(recipe, order, map[string]any{"provider": "linear"})
	if err == nil || !strings.Contains(err.Error(), "missing required config field 'team_key'") {
		t.Fatalf("linear without team_key: err = %v, want missing required team_key", err)
	}
	if err := hooksValidateConfig(recipe, order, map[string]any{"provider": "trello"}); err != nil {
		t.Errorf("trello without team_key must pass: %v", err)
	}
}
