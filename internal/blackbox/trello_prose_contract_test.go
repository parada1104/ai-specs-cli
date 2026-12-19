// ROB-9 T4 / ROB-14 T1b: prose contracts for the Trello provider. These rules now
// live in the tracker-flow Trello adapter (skills/tracker-flow/adapters/trello.md);
// the shared skill stays provider-neutral. Helpers are in tracker_flow_prose_test.go.
package blackbox

import (
	"regexp"
	"strings"
	"testing"
)

// Stateless Atlassian MCP: session board resolution replaces the old stateful
// trello_set_active_board guard.
func TestTrelloAdapterUsesStatelessSessionBoardResolution(t *testing.T) {
	adapter := tfpFile(t, "skills", "tracker-flow", "adapters", "trello.md")
	resStart := strings.Index(adapter, "### Session Board Resolution")
	resEnd := strings.Index(adapter, "### Card Board Validation")
	if resStart < 0 || resEnd < resStart {
		t.Fatalf("trello.md section markers moved: resolution=%d..%d", resStart, resEnd)
	}
	resolution := adapter[resStart:resEnd]
	tfpContains(t, "trello.md session board resolution", resolution,
		`trelloReadBoard(action="get", boardId=<configured board_id>)`,
		`trelloReadList(action="list_by_board", boardId=<boardARI>)`,
		`listsHasMore`)
	tfpLacks(t, "trello.md", adapter,
		"trello_set_active_board", "trello_get_active_board_info",
		"MAY only be called", "explicit session setup", "bootstrap only", "Required once per session")
}

// Board isolation: the forbidden tools and restricted actions are named explicitly.
func TestTrelloAdapterForbidsCrossBoardTools(t *testing.T) {
	adapter := tfpFile(t, "skills", "tracker-flow", "adapters", "trello.md")
	tfpContains(t, "trello.md", adapter,
		"### Forbidden Tools",
		"`trelloReadWorkspace`", "`trelloReadInbox`", "`trelloWriteInbox`", "`trelloReadPlanner`", "`trelloWritePlanner`",
		"**Forbidden**",
		"### Restricted Tools",
		"`trelloReadBoard`", "`trelloSearch`", "`trelloWriteBoard`", "`trelloWriteCard`",
		"### Card Board Validation",
		`trelloReadCard(action="get"`,
		"boardIds: [<boardARI>]",
		"shortLink",
		"ari:cloud:trello::board/workspace/")
}

// S4 list mapping: lists are named through the configured review_list (default
// Review) and done_list, never a hardcoded "In Review".
func TestTrelloAdapterListsAreConfiguredNotHardcoded(t *testing.T) {
	adapter := tfpFile(t, "skills", "tracker-flow", "adapters", "trello.md")
	tfpLacks(t, "trello.md", adapter, "In Review")
	tfpContains(t, "trello.md", adapter, "`review_list`", "`done_list`", "`published_list`")
}

// The Trello reconcile mapping stays trello-shaped and declared in the recipe.
var trelloPinnedReconcileExpectation = regexp.MustCompile(`config_field = "review_list"`)

func TestTrelloAdapterReconcileMappingIsDeclared(t *testing.T) {
	adapter := tfpFile(t, "skills", "tracker-flow", "adapters", "trello.md")
	tfpContains(t, "trello.md", adapter, "[recipes.tracker-flow.config.reconcile]", "scope_field = \"board_id\"")
	if !trelloPinnedReconcileExpectation.MatchString(tfpFile(t, "recipe.toml")) {
		t.Errorf("recipe.toml [config.reconcile] must keep the trello review expectation")
	}
}

// The Trello item kind and its link shape are stated by the adapter.
func TestTrelloAdapterStatesItsItemKind(t *testing.T) {
	adapter := tfpFile(t, "skills", "tracker-flow", "adapters", "trello.md")
	tfpContains(t, "trello.md", adapter, "Trello **card**", "`## Tracker`", "trello.com/c/")
}
