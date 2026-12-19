package sync

import (
	"path/filepath"
	"testing"

	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/toml"
)

func TestTrackerFlowReconcileStampsByProvider(t *testing.T) {
	catalogDir := filepath.Join("..", "..", "catalog", "recipes")

	recipe, err := schema.LoadRecipeToml(filepath.Join(catalogDir, "tracker-flow", "recipe.toml"))
	if err != nil {
		t.Fatalf("LoadRecipeToml(tracker-flow): %v", err)
	}
	rawBI, ok := recipe.ConfigSchema.Extra["board_isolation"]
	if !ok {
		t.Fatal("tracker-flow missing [config.board_isolation]")
	}
	biMap, ok := toml.PlainValue(rawBI).(map[string]any)
	if !ok {
		t.Fatalf("board_isolation = %#v, want map", rawBI)
	}
	when, ok := toml.PlainValue(biMap["when_config"]).(map[string]any)
	if !ok || when["provider"] != "trello" {
		t.Fatalf("board_isolation.when_config = %#v, want {provider: trello}", biMap["when_config"])
	}

	cases := []struct {
		provider    string
		wantScope   string
		wantProp    string
		wantDefault string
		wantVal     string
	}{
		{"trello", "board_id", "list", "default_list", "In Progress"},
		{"linear", "team_key", "state", "default_state", "In Progress"},
		{"jinna", "project", "status", "default_status", "In progress"},
	}
	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			manifest, err := toml.Parse([]byte("[recipes.tracker-flow]\nenabled = true\n[recipes.tracker-flow.config]\nprovider = \"" + tc.provider + "\"\n"))
			if err != nil {
				t.Fatal(err)
			}
			entries := PlanReconcileStampsForManifest(catalogDir, []string{"tracker-flow"}, manifest)
			if len(entries) != 1 {
				t.Fatalf("entries = %d, want 1", len(entries))
			}
			stamp := entries[0].Stamp
			rec, ok := stamp["reconcile"].(map[string]any)
			if !ok {
				t.Fatalf("stamp.reconcile = %#v, want map", stamp["reconcile"])
			}
			if rec["scope_field"] != tc.wantScope {
				t.Fatalf("scope_field = %v, want %q", rec["scope_field"], tc.wantScope)
			}
			exps, _ := rec["expectations"].([]any)
			if len(exps) != 3 {
				t.Fatalf("expectations = %#v, want 3 events", exps)
			}
			first, _ := exps[0].(map[string]any)
			if first["property"] != tc.wantProp || first["config_field"] != tc.wantDefault {
				t.Fatalf("delivery expectation = %#v, want property=%q config_field=%q", first, tc.wantProp, tc.wantDefault)
			}
			if stamp[tc.wantDefault] != tc.wantVal {
				t.Fatalf("stamp[%q] = %#v, want %q", tc.wantDefault, stamp[tc.wantDefault], tc.wantVal)
			}
		})
	}
}
