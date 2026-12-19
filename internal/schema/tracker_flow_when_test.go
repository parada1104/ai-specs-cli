package schema

import (
	"reflect"
	"testing"
)

// ROB-14 contracts (C1): a config field may be required only under a condition
// (`required_when`, validated exactly like [[deps.cli]].when_config), and a
// [[provides.mcp]] preset may be in force only under one (`when_config`). The
// condition key never reaches the preset's rendered config.

const trackerFlowProviderBody = `
[config.provider]
required = false
type = "string"
default = "trello"
enum = ["trello", "linear", "jinna"]
validation.regex = '^(trello|linear|jinna)$'

[config.board_id]
required = false
type = "string"
required_when = { provider = "trello" }

[config.team_key]
required = false
type = "string"
required_when = { provider = "linear" }

[[provides.mcp]]
id = "trello"
command = "npx"
when_config = { provider = "trello" }

[[provides.mcp]]
id = "linear"
command = "npx"
when_config = { provider = "linear" }

[[provides.mcp]]
id = "always"
command = "npx"
`

func TestMcpPresetWhenConfigParsesOutOfTheRenderedConfig(t *testing.T) {
	recipe, err := validateRecipeSrc(t, trackerFlowProviderBody)
	if err != nil {
		t.Fatalf("recipe with mcp when_config must validate: %v", err)
	}
	if got := recipe.MCP[0].WhenConfig; !reflect.DeepEqual(got, map[string]string{"provider": "trello"}) {
		t.Errorf("trello preset WhenConfig = %v, want provider=trello", got)
	}
	if _, leaked := recipe.MCP[0].Config["when_config"]; leaked {
		t.Errorf("when_config must never reach the preset's rendered config: %v", recipe.MCP[0].Config)
	}
	if got := recipe.MCP[2].WhenConfig; len(got) != 0 {
		t.Errorf("unconditional preset WhenConfig = %v, want empty", got)
	}
}

func TestMcpPresetWhenConfigRejectsNonTable(t *testing.T) {
	_, err := validateRecipeSrc(t, "[config.provider]\nrequired = false\ndefault = \"trello\"\n\n"+
		"[[provides.mcp]]\nid = \"x\"\ncommand = \"npx\"\nwhen_config = \"provider\"\n")
	want := "[provides.mcp][0].when_config: expected table, got str"
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestMcpPresetWhenConfigRejectsNonStringValue(t *testing.T) {
	_, err := validateRecipeSrc(t, "[config.provider]\nrequired = false\ndefault = \"trello\"\n\n"+
		"[[provides.mcp]]\nid = \"x\"\ncommand = \"npx\"\nwhen_config = { provider = 5 }\n")
	want := "[provides.mcp][0].when_config.provider: expected string, got int"
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestMcpPresetWhenConfigRejectsUndeclaredKey(t *testing.T) {
	_, err := validateRecipeSrc(t, "[[provides.mcp]]\nid = \"x\"\ncommand = \"npx\"\n"+
		"when_config = { provider = \"trello\" }\n")
	want := "[provides.mcp][0].when_config: key 'provider' is not a declared [config] field"
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

// McpPresetsFor keeps only the presets in force for the effective config: a key
// missing from the values takes the field default, and an unconditional preset
// is always in force.
func TestMcpPresetsForFiltersByEffectiveConfigAndDefaults(t *testing.T) {
	recipe, err := validateRecipeSrc(t, trackerFlowProviderBody)
	if err != nil {
		t.Fatal(err)
	}
	ids := func(presets []*McpPreset) []string {
		out := []string{}
		for _, p := range presets {
			out = append(out, p.ID)
		}
		return out
	}
	cases := []struct {
		name   string
		values map[string]any
		want   []string
	}{
		{"default provider trello", nil, []string{"trello", "always"}},
		{"explicit linear", map[string]any{"provider": "linear"}, []string{"linear", "always"}},
		{"explicit jinna keeps only unconditional", map[string]any{"provider": "jinna"}, []string{"always"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ids(recipe.McpPresetsFor(tc.values)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("McpPresetsFor = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRequiredWhenParsesAndValidatesItsKeys(t *testing.T) {
	recipe, err := validateRecipeSrc(t, trackerFlowProviderBody)
	if err != nil {
		t.Fatalf("recipe with required_when must validate: %v", err)
	}
	if got := recipe.ConfigSchema.Fields["team_key"].RequiredWhen; !reflect.DeepEqual(got, map[string]string{"provider": "linear"}) {
		t.Errorf("team_key RequiredWhen = %v, want provider=linear", got)
	}
}

func TestRequiredWhenRejectsUndeclaredKey(t *testing.T) {
	_, err := validateRecipeSrc(t, "[config.provider]\nrequired = false\ndefault = \"trello\"\n\n"+
		"[config.team_key]\nrequired = false\ntype = \"string\"\nrequired_when = { project = \"x\" }\n")
	want := "[config.team_key].required_when: key 'project' is not a declared [config] field"
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestRequiredWhenRejectsNonTable(t *testing.T) {
	_, err := validateRecipeSrc(t, "[config.team_key]\nrequired = false\ntype = \"string\"\n"+
		"required_when = \"provider\"\n")
	want := "[config.team_key].required_when: expected table, got str"
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

// FieldRequiredFor is `required` OR the required_when condition holding over the
// effective config (defaults applied).
func TestFieldRequiredForFollowsRequiredWhen(t *testing.T) {
	recipe, err := validateRecipeSrc(t, trackerFlowProviderBody)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		key    string
		values map[string]any
		want   bool
	}{
		{"board_id required under default trello", "board_id", nil, true},
		{"board_id not required under linear", "board_id", map[string]any{"provider": "linear"}, false},
		{"team_key required under linear", "team_key", map[string]any{"provider": "linear"}, true},
		{"team_key not required under default trello", "team_key", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := recipe.FieldRequiredFor(tc.key, tc.values); got != tc.want {
				t.Errorf("FieldRequiredFor(%s) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

// A `required = true` field whose when_config does not hold belongs to another
// branch, so it is not required there (merge-config and validate-config agree).
func TestFieldRequiredForFollowsWhenConfig(t *testing.T) {
	recipe, err := validateRecipeSrc(t, "[config.provider]\nrequired = false\ntype = \"string\"\n"+
		"enum = [\"linear\", \"trello\"]\n\n"+
		"[config.board]\nrequired = true\ntype = \"string\"\nwhen_config = { provider = \"trello\" }\n")
	if err != nil {
		t.Fatal(err)
	}
	if !recipe.FieldRequiredFor("board", map[string]any{"provider": "trello"}) {
		t.Errorf("FieldRequiredFor(board, provider=trello) = false, want true")
	}
	if recipe.FieldRequiredFor("board", map[string]any{"provider": "linear"}) {
		t.Errorf("FieldRequiredFor(board, provider=linear) = true, want false")
	}
}
