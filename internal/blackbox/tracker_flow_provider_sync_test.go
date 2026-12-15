// ROB-15 fix: `recipe add tracker-flow` with a non-trello provider must leave a
// manifest the next `sync` accepts. `recipe add` writes trello's initial values
// (board_id = "" among them); before the fix the validate-config hook matched
// that stale empty board_id against trello's 24-hex pattern and sync exited 1
// even for linear with team_key = "ROB".
package blackbox

import (
	"strings"
	"testing"
)

const trackerFlowBoardIDError = "field 'board_id' value '' does not match required pattern"

func trackerFlowWantSyncOK(t *testing.T, r Result) {
	t.Helper()
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	if strings.Contains(r.Output(), trackerFlowBoardIDError) {
		t.Fatalf("sync still validates the stale trello board_id:\n%s", r.Output())
	}
}

// Without a terminal: `recipe add` then `recipe configure --set` then `sync`.
func TestTrackerFlowAddConfigureSyncNonTrelloProviders(t *testing.T) {
	for _, tc := range []struct {
		provider string
		sets     []string
	}{
		{"linear", []string{"--set", "provider=linear", "--set", "team_key=ROB"}},
		{"jinna", []string{"--set", "provider=jinna"}},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			e := rcpProsePortNew(t)
			e.add("tracker-flow")
			if !strings.Contains(ReadFile(t, e.manifestPath()), `board_id = ""`) {
				t.Fatalf("precondition: recipe add no longer writes the trello board_id placeholder:\n%s",
					ReadFile(t, e.manifestPath()))
			}
			args := append([]string{"recipe", "configure", "tracker-flow"}, tc.sets...)
			if r := e.run(e.root, args...); r.Code != 0 {
				t.Fatalf("recipe configure exit %d: %s", r.Code, r.Output())
			}
			trackerFlowWantSyncOK(t, e.sync())
		})
	}
}

// Trello keeps its guard: an empty board_id still fails sync for provider trello.
func TestTrackerFlowAddSyncTrelloStillRequiresBoardID(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add("tracker-flow")
	r := e.sync()
	if r.Code == 0 || !strings.Contains(r.Output(), trackerFlowBoardIDError) {
		t.Fatalf("trello with an empty board_id: exit %d, want the board_id pattern error:\n%s", r.Code, r.Output())
	}
}
