package runner

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"ai-specs.dev/worktree-gate/ledger"
)

func seedOpenBranchRowAndTarget(t *testing.T, root, branch, target string) string {
	t.Helper()
	common := cleanupGitTest(t, root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	loc := ledger.LedgerAt(common)
	file, _, err := loc.Load()
	if err != nil {
		t.Fatal(err)
	}
	view := file.View()
	if _, _, err := view.OpenIfAbsent(ledger.ItemIdentity{CommonDir: common, Branch: branch}, "tracker-flow", time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	view.Worktree.Targets = append(view.Worktree.Targets, ledger.WorktreeTarget{
		CommonDir: common, Branch: branch, Target: target, Source: ledger.TargetOverride, At: "2026-12-10T00:00:00Z",
	})
	file.Worktree, file.Tracker = view.Worktree, view.Tracker
	if _, err := loc.Save(file, ledger.SectionWorktree, ledger.SectionTracker); err != nil {
		t.Fatal(err)
	}
	return common
}

func TestCleanupClosesStaleRowProvenByDeliveryAndRetiresTarget(t *testing.T) {
	root := makeCleanupRepo(t)
	commitCleanupFile(t, root, "landed.txt", "done\n", "landed commit")
	landedSHA := cleanupGitTest(t, root, "rev-parse", "HEAD")
	common := seedOpenBranchRowAndTarget(t, root, "feat/stale-proven", "main")
	if _, err := ledger.RecordDelivery(ledger.LedgerAt(common), "feat/stale-proven", ledger.DeliveryUpdate{
		MergedSHA: landedSHA, BaseBranch: "main",
	}, time.Now()); err != nil {
		t.Fatal(err)
	}

	hideGhFromPath(t)
	var stdout, stderr bytes.Buffer
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil)
	if code := runCleanup(root, cfg, &stdout, &stderr); code != 0 {
		t.Fatalf("cleanup exit=%d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "closed ledger item for feat/stale-proven") {
		t.Fatalf("stdout=%q, want closed ledger item line", stdout.String())
	}
	file, _, err := ledger.LedgerAt(common).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Worktree.OpenItemsForBranch(common, "feat/stale-proven")) != 0 {
		t.Fatal("stale proven row must be closed")
	}
	if _, ok := file.Worktree.TargetFor(common, "feat/stale-proven"); ok {
		t.Fatal("stale proven row target must be retired")
	}
}

func TestCleanupReportsAndPreservesUnprovenStaleRow(t *testing.T) {
	root := makeCleanupRepo(t)
	common := seedOpenBranchRowAndTarget(t, root, "feat/stale-unproven", "main")

	hideGhFromPath(t)
	var stdout, stderr bytes.Buffer
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil)
	if code := runCleanup(root, cfg, &stdout, &stderr); code != 0 {
		t.Fatalf("cleanup exit=%d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "stale feat/stale-unproven") || !strings.Contains(stdout.String(), "--merged-sha <sha>") {
		t.Fatalf("stdout=%q, want stale report with reconcile command", stdout.String())
	}
	file, _, err := ledger.LedgerAt(common).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Worktree.OpenItemsForBranch(common, "feat/stale-unproven")) != 1 {
		t.Fatal("unproven stale row must remain open")
	}
	if _, ok := file.Worktree.TargetFor(common, "feat/stale-unproven"); !ok {
		t.Fatal("unproven stale row target must remain open")
	}
}

func TestCleanupPreservesReusedBranchRowAfterSquash(t *testing.T) {
	root, tipA, mergeA := squashMergeFixture(t)
	common := seedOpenBranchRowAndTarget(t, root, "feat-squash-pr", "main")
	if _, err := ledger.RecordDelivery(ledger.LedgerAt(common), "feat-squash-pr", ledger.DeliveryUpdate{
		ApprovedHeadSHA: tipA, MergedSHA: mergeA, BaseBranch: "main",
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	wt := root + "/.worktrees/feat-squash-pr"
	commitCleanupFile(t, wt, "round2.txt", "second\n", "reuse branch")

	hideGhFromPath(t)
	var stdout, stderr bytes.Buffer
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil)
	if code := runCleanup(root, cfg, &stdout, &stderr); code != 0 {
		t.Fatalf("cleanup exit=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "skipped feat-squash-pr (unmerged)") {
		t.Fatalf("stdout=%q, want skipped unmerged", stdout.String())
	}
	file, _, err := ledger.LedgerAt(common).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Worktree.OpenItemsForBranch(common, "feat-squash-pr")) != 1 {
		t.Fatal("reused branch open row must remain open")
	}
}
