package cli

// The ask surface of `ai-specs tracker-card-gate` (change-ledger-v2 T9, S6/S7/S16):
// without a terminal an ask informs and continues, naming the commands that record
// the answer once; a disagreement prints the offered decisions and the fact-based
// recommendation; and a workstream is never asked for an item.

import (
	"strings"
	"testing"

	"ai-specs.dev/worktree-gate/ledger"
)

// S6: a needs-item ask with no terminal names the two commands that record the
// answer, with the bound provider's own noun, and writes nothing.
func TestTrackerCardGateNeedsItemAskWithoutTerminalNamesTheCommands(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	root := sharedRealPath(repo)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "warn") // an old warn stamp no longer pins: ask

	code, stdout, stderr := runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge")
	want := "  local: (unavailable)\n  remote: (unavailable)\n  code: (unavailable)\n" +
		"  git: (unavailable)\n  choices: exempt, continue\n" +
		"tracker-card-gate: needs-item at pre-merge for " + branch + ": create the tracker card, then " +
		"record it with `ai-specs changes tracker --root '" + root + "' --checkpoint pre-merge --link <item-id>`, " +
		"or record the decline with `ai-specs changes tracker --root '" + root + "' --checkpoint pre-merge --skip` " +
		"(Tracker advisory, continuing without blocking).\n"
	if code != 0 || stdout != "" || stderr != want {
		t.Fatalf("ask = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "", want)
	}
	if store := trackerLoadStore(t, common); len(store.Items) != 0 {
		t.Fatalf("an unanswered ask wrote %d rows, want 0", len(store.Items))
	}
}

// S7: a disagreement prints the four sides, the six decisions, the recommendation
// drawn from the facts and the command that records the answer. The markdown
// evidence is gone (T10), so the sides a conflict can show are the ledger's own:
// two open rows are a conflict for a human and no side is available to name one.
func TestTrackerCardGateConflictAskPrintsChoicesAndRecommendation(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	root := sharedRealPath(repo)
	bindTrackerLedger(t, common, branch, true)
	trackerAddOpenRow(t, common, branch, "card-2", "2026-09-13T13:00:00Z")
	home := t.TempDir()

	code, stdout, stderr := runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge", "demo")
	want := "  local: (unavailable)\n  remote: (unavailable)\n  code: (unavailable)\n" +
		"  git: (unavailable)\n  choices: local, remote, code, git, exempt, continue\n" +
		"  recommended: continue — no evidence side is available\n" +
		"tracker-card-gate: conflict at pre-merge: record one of the six decisions with " +
		"`ai-specs changes tracker --root '" + root + "' --checkpoint pre-merge --decide <choice>` " +
		"(Tracker advisory, continuing without blocking).\n"
	if code != 0 || stdout != "" || stderr != want {
		t.Fatalf("conflict = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "", want)
	}
}

// a worktree declared a workstream is never asked for an item, in any
// checkpoint, and nothing reaches the store.
func TestTrackerCardGateWorkstreamIsNeverAsked(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	gitTest(t, repo, "checkout", "-q", "-b", "audit/spike")
	recordWorkstream(t, repo, ledger.PlanKindWorkstream, "spike")
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "warn") // ask by default

	input := `{"tool_name":"Write","cwd":"` + repo + `","tool_input":{"file_path":"lib/app.go"}}`
	if code, stdout, stderr := runTrackerGate(t, home, repo, repo, input); code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("workstream at apply-start = (%d, %q, %q), want silence", code, stdout, stderr)
	}
	if code, stdout, stderr := runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge"); code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("workstream at pre-merge = (%d, %q, %q), want silence", code, stdout, stderr)
	}
}

// S6: `off` from TRACKER_LEDGER_MODE skips the checkpoint deliberately, so the gate
// stays silent instead of reporting a grade that could not happen; a stamped `warn`
// hint must not turn the deliberate skip into a failure.
func TestTrackerCardGateLedgerModeOffIsSilent(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "warn")
	t.Setenv("TRACKER_LEDGER_MODE", "off")

	if code, stdout, stderr := runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge"); code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("off = (%d, %q, %q), want silence", code, stdout, stderr)
	}
	if store := trackerLoadStore(t, common); len(store.Items) != 0 {
		t.Fatalf("off wrote %d rows, want 0", len(store.Items))
	}
}

// PRESERVE: the generic needs-item advisory still names the checkpoint and the
// identity, now pointing at the verb, for a change with no document at all.
func TestTrackerCardGateWarnModeStillReportsNeedsItem(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	root := sharedRealPath(repo)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	t.Setenv("TRACKER_LEDGER_MODE", "warn")
	writeTrackerSnapshot(t, repo, home, "warn")

	code, stdout, stderr := runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge")
	want := "tracker-card-gate: needs-item at pre-merge for " + branch +
		" — create the tracker card and record it with `ai-specs changes tracker --root '" + root +
		"' --checkpoint pre-merge --link <item-id>`, or record the decline with `ai-specs changes tracker --root '" + root +
		"' --checkpoint pre-merge --skip` (Tracker advisory).\n"
	if code != 0 || stdout != "" || stderr != want {
		t.Fatalf("host = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "", want)
	}
	if !strings.Contains(stderr, "--link <item-id>") || !strings.Contains(stderr, "--skip") {
		t.Fatalf("needs-item line = %q, want both recorded answers", stderr)
	}
}
