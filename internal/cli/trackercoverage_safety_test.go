package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/worktree-gate/ledger"
)

func TestCoverageDoesNotTreatUnknownMergeBaseAsNoObligation(t *testing.T) {
	repo := coverageRepo(t)
	gitTest(t, repo, "checkout", "--orphan", "feat/unrelated")
	if err := os.WriteFile(filepath.Join(repo, "other"), []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "unrelated history")
	gitTest(t, repo, "checkout", "-q", "main")
	code, out, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--coverage")
	if code != 0 || stderr != "" || !strings.Contains(out, "unknown: feat/unrelated") || strings.Contains(out, "no-obligation: feat/unrelated") {
		t.Fatalf("coverage = (%d, %q, %q), expected unknown for unprovable history", code, out, stderr)
	}
}

func TestCoverageDoesNotSuggestLinkingWrongCheckout(t *testing.T) {
	repo := coverageRepo(t)
	coverageBranch(t, repo, "feat/missing", "cmd/missing/main.go")
	code, out, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--coverage")
	if code != 0 || stderr != "" || !strings.Contains(out, "missing: feat/missing") || strings.Contains(out, "--root "+sharedRealPath(repo)+" --checkpoint") {
		t.Fatalf("coverage = (%d, %q, %q), expected guidance to use the matching worktree", code, out, stderr)
	}
}

// The planning trees are not product work, the branch's own plan included.
func TestCoverageOwesNothingForAPlanningOnlyBranch(t *testing.T) {
	repo := coverageRepo(t)
	coverageBranch(t, repo, "feat/planned", "odd/tasks/planned.md",
		"odd/changes/planned/specs/cap/spec.md", "openspec/changes/planned/tasks.md")
	code, out, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--coverage")
	if code != 0 || stderr != "" || !strings.Contains(out, "no-obligation: feat/planned") {
		t.Fatalf("coverage = (%d, %q, %q), expected no obligation for a plan", code, out, stderr)
	}
}

func TestCoverageDoesNotTreatMergedHistoryAsNoObligation(t *testing.T) {
	repo := coverageRepo(t)
	coverageBranch(t, repo, "feat/merged", "cmd/merged/main.go")
	gitTest(t, repo, "merge", "-q", "--ff-only", "feat/merged")
	code, out, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--coverage")
	if code != 0 || stderr != "" || !strings.Contains(out, "unknown: feat/merged") {
		t.Fatalf("coverage = (%d, %q, %q), expected unknown when integration contains the branch", code, out, stderr)
	}
}

func TestCoverageDoesNotTreatCheckpointOptOutAsLifecycleSkip(t *testing.T) {
	repo := coverageRepo(t)
	coverageBranch(t, repo, "feat/scoped", "cmd/scoped/main.go")
	common := coverageCommon(t, repo)
	coverageSeed(t, common, func(v *ledger.View) {
		v.Tracker.OptOuts = append(v.Tracker.OptOuts, ledger.ScopedOptOut{Key: ledger.IdentityKey(common, "feat/scoped", ""), Checkpoint: "pre-merge", Choice: "continue"})
	})
	code, out, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--coverage")
	if code != 0 || stderr != "" || strings.Contains(out, "skip: feat/scoped") {
		t.Fatalf("coverage = (%d, %q, %q), checkpoint-only opt-out must not be a lifecycle skip", code, out, stderr)
	}
}

func TestCoverageDoesNotTreatUncommittedProductAsNoObligation(t *testing.T) {
	repo := coverageRepo(t)
	coverageBranch(t, repo, "feat/uncommitted", "odd/tasks/unrelated.md")
	gitTest(t, repo, "checkout", "-q", "feat/uncommitted")
	if err := os.MkdirAll(filepath.Join(repo, "cmd", "app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "cmd", "app", "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	code, out, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--coverage")
	if code != 0 || stderr != "" || strings.Contains(out, "no-obligation: feat/uncommitted") {
		t.Fatalf("coverage = (%d, %q, %q), cannot dismiss uncommitted work", code, out, stderr)
	}
}

func TestCoverageDoesNotIgnoreOtherWorktreeChanges(t *testing.T) {
	repo := coverageRepo(t)
	other := filepath.Join(t.TempDir(), "linked")
	gitTest(t, repo, "worktree", "add", "-qb", "feat/other", other)
	if err := os.MkdirAll(filepath.Join(other, "odd", "tasks"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "odd", "tasks", "unrelated.md"), []byte("# unrelated\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, other, "add", "-A")
	gitTest(t, other, "commit", "-qm", "planning")
	if err := os.MkdirAll(filepath.Join(other, "cmd", "app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "cmd", "app", "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	code, out, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--coverage")
	if code != 0 || stderr != "" || strings.Contains(out, "no-obligation: feat/other") {
		t.Fatalf("coverage = (%d, %q, %q), cannot dismiss uncommitted work in another worktree", code, out, stderr)
	}
}

func TestTrackerCloseRefusesLiveUnmergedBranch(t *testing.T) {
	repo := coverageRepo(t)
	coverageBranch(t, repo, "feat/live", "cmd/live/main.go")
	common := coverageCommon(t, repo)
	bindTrackerLedger(t, common, "main", false)
	seedOpenRowsForBranches(t, common, "feat/live")
	before := readLedgerBytes(t, common)
	code, out, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--branch", "feat/live", "--close")
	if code == 0 || out != "" || stderr == "" || string(before) != string(readLedgerBytes(t, common)) {
		t.Fatalf("unmerged close = (%d, %q, %q), expected refusal without store changes", code, out, stderr)
	}
}
