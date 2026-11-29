package cli

// T7.4 (S3, S14): the ledger's StoreReport is a note, never an error. The gate
// prints it before its own diagnostics, so the wrapper must relay it to the
// command's stderr and report the real error line, not the first stderr line.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"ai-specs.dev/worktree-gate/ledger"
)

// writeTrackerLedgerPredecessor writes the pre-split v1 tracker file with one
// row the ledger file does not have, so every read of the store reports it as
// an absorbed row. The row's identity belongs to another branch, so it is a
// note and never a row that satisfies the graded checkpoint.
func writeTrackerLedgerPredecessor(t *testing.T, common string) string {
	t.Helper()
	path := ledger.TrackerStorePath(common)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]any{
		"v": 1,
		"items": []map[string]any{{
			"id":          "legacy-row",
			"identity":    map[string]string{"common_dir": common, "branch": "legacy-branch"},
			"item_id":     "card-legacy",
			"provider_id": "trello-mcp-workflow",
			"decisions":   []any{},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A store note must never stand in for the grade's own line: with a non-empty
// store report the note is relayed first and the verb's actionable line follows
// it, because an empty verdict is not a pass and the note is not one either.
func TestTrackerCardGateRelaysAStoreNoteBesideItsOwnLine(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "warn")
	t.Setenv("TRACKER_LEDGER_MODE", "warn")
	predecessor := writeTrackerLedgerPredecessor(t, common)

	input := `{"tool_name":"Write","cwd":"` + repo + `","tool_input":{"file_path":"lib/app.go"}}`
	code, stdout, stderr := runTrackerGate(t, home, repo, repo, input)

	root := sharedRealPath(repo)
	want := "worktree-gate: 1 ledger row(s) from " + predecessor +
		" are part of this answer; the next write carries them into the ledger file\n" +
		"tracker-card-gate: needs-item at apply-start for " + branch +
		" — create the tracker card and record it with `ai-specs changes tracker --root '" + root +
		"' --checkpoint apply-start --link <item-id>`, or record the decline with `ai-specs changes tracker --root '" + root +
		"' --checkpoint apply-start --skip` (Tracker advisory).\n"
	if code != 0 || stdout != "" || stderr != want {
		t.Fatalf("gate = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "", want)
	}
}
