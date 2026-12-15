// ROB-9 T4 / ROB-14 T1b: prose contracts for the Trello provider. These rules now
// live in the tracker-flow Trello adapter (skills/tracker-flow/adapters/trello.md);
// the shared skill stays provider-neutral. Helpers are in tracker_flow_prose_test.go.
package blackbox

import (
	"regexp"
	"strings"
	"testing"
)

// S4 (board guard): the board guard is the single owner of trello_set_active_board.
// Bootstrap and the other capabilities never call it directly.
func TestTrelloAdapterBoardGuardIsSoleOwnerOfSetActiveBoard(t *testing.T) {
	adapter := tfpFile(t, "skills", "tracker-flow", "adapters", "trello.md")
	guardStart := strings.Index(adapter, "### Board Guard")
	guardEnd := strings.Index(adapter, "### Card idBoard Validation")
	bootstrapStart := strings.Index(adapter, "- **Session bootstrap.**")
	bootstrapEnd := strings.Index(adapter, "- **Item link.**")
	if guardStart < 0 || guardEnd < guardStart || bootstrapStart < 0 || bootstrapEnd < bootstrapStart {
		t.Fatalf("trello.md section markers moved: guard=%d..%d bootstrap=%d..%d",
			guardStart, guardEnd, bootstrapStart, bootstrapEnd)
	}
	guard := adapter[guardStart:guardEnd]
	tfpContains(t, "trello.md board guard", guard, "trello_set_active_board(board_id)")
	tfpLacks(t, "trello.md bootstrap", adapter[bootstrapStart:bootstrapEnd], "trello_set_active_board(")
	tfpLacks(t, "trello.md", adapter, "MAY only be called", "explicit session setup", "bootstrap only", "Required once per session")
	if got, inGuard := strings.Count(adapter, "trello_set_active_board("), strings.Count(guard, "trello_set_active_board("); got != inGuard {
		t.Errorf("trello.md calls trello_set_active_board( %d times, %d inside the board guard: only the guard may call it", got, inGuard)
	}
}

// Board isolation: the forbidden tools are named as forbidden, never as usable.
func TestTrelloAdapterForbidsCrossBoardTools(t *testing.T) {
	adapter := tfpFile(t, "skills", "tracker-flow", "adapters", "trello.md")
	tfpContains(t, "trello.md", adapter,
		"### Forbidden Tools", "`trello_get_my_cards`", "`trello_list_boards`", "**Forbidden**",
		"### Restricted Tools", "`trello_set_active_board`", "**Restricted**", "24-hex")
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
