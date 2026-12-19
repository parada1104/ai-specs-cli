// ROB-15 fix, terminal half: the recipe add tree for tracker-flow asks only the
// chosen provider's fields, requires linear's team_key, and the next sync exits 0.
package blackbox

import (
	"strings"
	"testing"
)

// On a terminal: the ROB-15 tree asks the provider, gates npx, asks only that
// provider's fields, and the next sync exits 0.
func TestTrackerFlowAddTTYThenSyncNonTrelloProviders(t *testing.T) {
	for _, tc := range []struct {
		provider, keys string
		fields         []PTYStage
		want, notAsked []string
	}{
		{
			provider: "linear", keys: "j\r", // trello -> linear
			fields: []PTYStage{
				{Marker: "Configure anyway?", Payload: "y\r"}, // npx is absent from the hermetic PATH
				{Marker: "tracker-flow.default_state", Payload: "\r"},
				{Marker: "tracker-flow.done_state", Payload: "\r"},
				{Marker: "tracker-flow.gate_mode", Payload: "\r"},
				{Marker: "tracker-flow.ledger_mode", Payload: "\r"},
				{Marker: "tracker-flow.review_state", Payload: "\r"},
				{Marker: "tracker-flow.team_key (required", Payload: "\r"}, // empty is rejected...
				{Marker: "This field is required.", Payload: "ROB\r"},      // ...then answered
			},
			want:     []string{`team_key = "ROB"`, `provider = "linear"`},
			notAsked: []string{"board_id", "default_list", "done_list", "epic_list", "published_list", "review_list", "tracker-flow.project", "default_status", "review_status", "done_status"},
		},
		{
			provider: "jinna", keys: "jj\r", // trello -> linear -> jinna
			fields: []PTYStage{
				{Marker: "tracker-flow.default_status", Payload: "\r"},
				{Marker: "tracker-flow.done_status", Payload: "\r"},
				{Marker: "tracker-flow.gate_mode", Payload: "\r"},
				{Marker: "tracker-flow.ledger_mode", Payload: "\r"},
				{Marker: "tracker-flow.project", Payload: "\r"},
				{Marker: "tracker-flow.review_status", Payload: "\r"},
			},
			want:     []string{`provider = "jinna"`},
			notAsked: []string{"board_id", "default_list", "done_list", "epic_list", "published_list", "review_list", "team_key", "default_state", "review_state", "done_state"},
		},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			e := rcpProsePortNew(t)
			stages := append([]PTYStage{
				{Marker: "Configure now?", Payload: "\r"},
				{Marker: "tracker-flow.provider", Payload: tc.keys},
			}, tc.fields...)
			res := recipeAddTTYRunPath(t, e.root, "tracker-flow", e.home, recipeAddTTYShOnlyPath(t), stages)
			recipeAddTTYWantExit(t, res, 0)

			after := recipeAddTTYAfter(res.Output, "tracker-flow.provider")
			for _, field := range tc.notAsked {
				if strings.Contains(after, field) {
					t.Errorf("%s tree asked %q:\n%q", tc.provider, field, after)
				}
			}
			recipeAddWantContains(t, "manifest", ReadFile(t, e.manifestPath()), tc.want...)
			trackerFlowWantSyncOK(t, e.sync())
		})
	}
}
