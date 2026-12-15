package sync

// ROB-14 (T1b, S2/C1): a config field whose required_when holds over the
// effective config (declared defaults applied, manifest overlaid) is reported
// missing exactly like required = true.

import "testing"

const trackerRequiredWhenRecipe = "[config.provider]\nrequired = false\ntype = \"string\"\ndefault = \"trello\"\n\n" +
	"[config.team_key]\nrequired = false\ntype = \"string\"\nrequired_when = { provider = \"linear\" }\n"

func TestMergeConfigRequiredWhenHoldsReportsMissingLikeRequired(t *testing.T) {
	cases := []struct {
		name      string
		manifest  string
		wantError string
	}{
		{"linear without team_key is missing", mergeConfigPlanManifest("provider = \"linear\"\n"),
			"recipe 'Alpha': missing required config field 'team_key'"},
		{"linear with team_key passes", mergeConfigPlanManifest("provider = \"linear\"\nteam_key = \"ROB\"\n"), ""},
		{"trello default does not require team_key", mergeConfigPlanManifest(""), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := mergeConfigPlanned(t, mergeConfigPlanRecipe(trackerRequiredWhenRecipe), tc.manifest)
			if got.Error != tc.wantError {
				t.Fatalf("Error = %q, want %q", got.Error, tc.wantError)
			}
		})
	}
}
