package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"ai-specs.dev/worktree-gate/ledger"
)

func seedOpenRowAndTarget(t *testing.T, common, branch, target string) {
	t.Helper()
	loc := ledger.LedgerAt(common)
	file, _, err := loc.Load()
	if err != nil {
		t.Fatal(err)
	}
	view := file.View()
	ident := ledger.ItemIdentity{CommonDir: common, Branch: branch}
	if _, _, err := view.OpenIfAbsent(ident, "tracker-flow", time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	view.Worktree.Targets = append(view.Worktree.Targets, ledger.WorktreeTarget{
		CommonDir: common, Branch: branch, Target: target, Source: ledger.TargetOverride, At: "2026-12-10T00:00:00Z",
	})
	file.Worktree, file.Tracker = view.Worktree, view.Tracker
	if _, err := loc.Save(file, ledger.SectionWorktree, ledger.SectionTracker); err != nil {
		t.Fatal(err)
	}
}

func targetIsOpen(t *testing.T, common, branch string) bool {
	t.Helper()
	file, _, err := ledger.LedgerAt(common).Load()
	if err != nil {
		t.Fatal(err)
	}
	_, ok := file.Worktree.TargetFor(common, branch)
	return ok
}

func TestChangesTrackerCloseSucceedsOnSquashMergeAndRetiresTargets(t *testing.T) {
	repo, common, base := verifierRepo(t)
	gitTest(t, repo, "checkout", "-q", "-b", "feat/squash", base)
	verifierWrite(t, repo, "cmd/squash/main.go", "package main\nfunc main() {}\n")
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "squash work")
	gitTest(t, repo, "checkout", "-q", base)
	gitTest(t, repo, "merge", "-q", "--squash", "feat/squash")
	gitTest(t, repo, "commit", "-qm", "squash merge feat/squash")
	seedOpenRowAndTarget(t, common, "feat/squash", base)

	code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--branch", "feat/squash", "--close")
	if code != 0 || stdout != "recorded: close\n" || stderr != "" {
		t.Fatalf("squash close = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "recorded: close\n", "")
	}
	if got := worktreeRowStatus(t, common, "feat/squash"); got != ledger.StatusClosed {
		t.Fatalf("status = %q, want closed", got)
	}
	if targetIsOpen(t, common, "feat/squash") {
		t.Fatal("target must be retired on close")
	}
}

func TestChangesTrackerCloseSucceedsOnRebaseMergeAndRetiresTargets(t *testing.T) {
	repo, common, base := verifierRepo(t)
	gitTest(t, repo, "checkout", "-q", "-b", "feat/rebase", base)
	verifierWrite(t, repo, "cmd/rebase/a.go", "package rebase\nvar A = 1\n")
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "rebase commit A")
	tipA := strings.TrimSpace(worktreeGateGit(repo, "rev-parse", "HEAD"))
	gitTest(t, repo, "checkout", "-q", base)
	verifierWrite(t, repo, "cmd/base/b.go", "package base\nvar B = 2\n")
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "base moves ahead")
	gitTest(t, repo, "cherry-pick", tipA)
	seedOpenRowAndTarget(t, common, "feat/rebase", base)

	code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--branch", "feat/rebase", "--close")
	if code != 0 || stdout != "recorded: close\n" || stderr != "" {
		t.Fatalf("rebase close = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "recorded: close\n", "")
	}
	if got := worktreeRowStatus(t, common, "feat/rebase"); got != ledger.StatusClosed {
		t.Fatalf("status = %q, want closed", got)
	}
	if targetIsOpen(t, common, "feat/rebase") {
		t.Fatal("target must be retired on close")
	}
}

func TestChangesTrackerCloseStaleWithMergedSHA(t *testing.T) {
	repo, common, base := verifierRepo(t)
	gitTest(t, repo, "checkout", "-q", base)
	verifierWrite(t, repo, "cmd/stale/main.go", "package main\n")
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "landed commit")
	landedSHA := strings.TrimSpace(worktreeGateGit(repo, "rev-parse", "HEAD"))
	gitTest(t, repo, "checkout", "-q", "-b", "feat/side", base)
	verifierWrite(t, repo, "cmd/side/main.go", "package main\n")
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "unmerged commit")
	unmergedSHA := strings.TrimSpace(worktreeGateGit(repo, "rev-parse", "HEAD"))
	gitTest(t, repo, "checkout", "-q", base)
	seedOpenRowAndTarget(t, common, "feat/stale-sha", base)

	before := readLedgerBytes(t, common)
	for _, bad := range []string{"deadbeefdeadbeefdeadbeefdeadbeefdeadbeef", unmergedSHA} {
		code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--branch", "feat/stale-sha", "--close", "--merged-sha", bad)
		if code != 2 || stdout != "" || stderr == "" {
			t.Fatalf("bad --merged-sha %s = (%d, %q, %q), want refusal exit 2", bad, code, stdout, stderr)
		}
		if !bytes.Equal(before, readLedgerBytes(t, common)) {
			t.Fatalf("refused --merged-sha %s mutated store", bad)
		}
	}

	code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--branch", "feat/stale-sha", "--close", "--merged-sha", landedSHA)
	if code != 0 || stdout != "recorded: close\n" || stderr != "" {
		t.Fatalf("valid --merged-sha close = (%d, %q, %q), want (0, recorded: close, \"\")", code, stdout, stderr)
	}
	if got := worktreeRowStatus(t, common, "feat/stale-sha"); got != ledger.StatusClosed {
		t.Fatalf("status = %q, want closed", got)
	}
	if targetIsOpen(t, common, "feat/stale-sha") {
		t.Fatal("target must be retired on stale close")
	}
	file, _, err := ledger.LedgerAt(common).Load()
	if err != nil {
		t.Fatal(err)
	}
	foundProof := false
	for _, item := range file.Worktree.Items {
		if item.Identity.Branch == "feat/stale-sha" {
			for _, d := range item.Decisions {
				if d.Kind == ledger.DecisionClose && strings.Contains(d.Note, landedSHA) {
					foundProof = true
				}
			}
		}
	}
	if !foundProof {
		t.Fatalf("expected close decision to record merged_sha %s", landedSHA)
	}
}

func TestChangesTrackerCloseStaleFromDeliveryRecord(t *testing.T) {
	repo, common, base := verifierRepo(t)
	gitTest(t, repo, "checkout", "-q", base)
	verifierWrite(t, repo, "cmd/deliv/main.go", "package main\n")
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "squash landed")
	landedSHA := strings.TrimSpace(worktreeGateGit(repo, "rev-parse", "HEAD"))
	seedOpenRowAndTarget(t, common, "feat/stale-deliv", base)
	if _, err := ledger.RecordDelivery(ledger.LedgerAt(common), "feat/stale-deliv", ledger.DeliveryUpdate{
		MergedSHA: landedSHA, BaseBranch: base,
	}, time.Now()); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--branch", "feat/stale-deliv", "--close")
	if code != 0 || stdout != "recorded: close\n" || stderr != "" {
		t.Fatalf("stale delivery close = (%d, %q, %q), want (0, recorded: close, \"\")", code, stdout, stderr)
	}
	if got := worktreeRowStatus(t, common, "feat/stale-deliv"); got != ledger.StatusClosed {
		t.Fatalf("status = %q, want closed", got)
	}
	if targetIsOpen(t, common, "feat/stale-deliv") {
		t.Fatal("target must be retired on stale delivery close")
	}
}

func TestChangesTrackerCloseStaleEpicBaseAndMergedSHA(t *testing.T) {
	repo, common, base := verifierRepo(t)
	gitTest(t, repo, "checkout", "-q", "-b", "epic/v1.0.0", base)
	verifierWrite(t, repo, "cmd/epic/main.go", "package main\n")
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "squash landed into epic")
	epicLandedSHA := strings.TrimSpace(worktreeGateGit(repo, "rev-parse", "HEAD"))

	gitTest(t, repo, "checkout", "-q", "-b", "feat/side", base)
	verifierWrite(t, repo, "cmd/side/main.go", "package main\n")
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "unmerged commit")
	unmergedSHA := strings.TrimSpace(worktreeGateGit(repo, "rev-parse", "HEAD"))
	gitTest(t, repo, "checkout", "-q", base)

	seedOpenRowAndTarget(t, common, "feat/epic-explicit", base)
	before := readLedgerBytes(t, common)
	// Without --base, ancestry against default base rejects the epic commit.
	if code, _, _ := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--branch", "feat/epic-explicit", "--close", "--merged-sha", epicLandedSHA); code != 2 {
		t.Fatalf("expected refusal against default base, got exit %d", code)
	}
	// Unmerged commit is still refused even when --base epic/v1.0.0 is provided.
	if code, _, _ := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--branch", "feat/epic-explicit", "--close", "--base", "epic/v1.0.0", "--merged-sha", unmergedSHA); code != 2 {
		t.Fatalf("expected refusal for unmerged commit against epic base, got exit %d", code)
	}
	// Nonexistent --base fails closed.
	if code, _, _ := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--branch", "feat/epic-explicit", "--close", "--base", "epic/missing", "--merged-sha", epicLandedSHA); code != 2 {
		t.Fatalf("expected refusal for nonexistent --base, got exit %d", code)
	}
	if !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatal("refused close attempts must not mutate store")
	}
	// Explicit --base epic/v1.0.0 succeeds for the commit landed on the epic branch.
	if code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--branch", "feat/epic-explicit", "--close", "--base", "epic/v1.0.0", "--merged-sha", epicLandedSHA); code != 0 || stdout != "recorded: close\n" || stderr != "" {
		t.Fatalf("explicit epic --base close = (%d, %q, %q), want (0, recorded: close, \"\")", code, stdout, stderr)
	}

	// Recorded delivery.BaseBranch also resolves epic ancestry automatically.
	seedOpenRowAndTarget(t, common, "feat/epic-recorded", base)
	if _, err := ledger.RecordDelivery(ledger.LedgerAt(common), "feat/epic-recorded", ledger.DeliveryUpdate{
		MergedSHA: epicLandedSHA, BaseBranch: "epic/v1.0.0",
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--branch", "feat/epic-recorded", "--close", "--merged-sha", epicLandedSHA); code != 0 || stdout != "recorded: close\n" || stderr != "" {
		t.Fatalf("recorded delivery base close = (%d, %q, %q), want (0, recorded: close, \"\")", code, stdout, stderr)
	}

	// Usage errors for --base.
	if code, _, _ := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--base", "epic/v1.0.0"); code != 2 {
		t.Fatalf("expected exit 2 when --base used without --close, got %d", code)
	}
	if code, _, _ := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--branch", "feat/x", "--close", "--base", " "); code != 2 {
		t.Fatalf("expected exit 2 for empty --base, got %d", code)
	}
}

func TestChangesTrackerAbandonClosesRowAuditably(t *testing.T) {
	repo, common, base := verifierRepo(t)
	seedOpenRowAndTarget(t, common, "feat/orphan", base)
	before := readLedgerBytes(t, common)

	// Missing --reason must fail closed.
	code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--branch", "feat/orphan", "--abandon")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "--reason") || !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatalf("abandon without reason = (%d, %q, %q), want exit 2 without write", code, stdout, stderr)
	}

	code, stdout, stderr = runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--branch", "feat/orphan", "--abandon", "--reason", "superseded by new work")
	if code != 0 || stdout != "recorded: abandon\n" || stderr != "" {
		t.Fatalf("abandon = (%d, %q, %q), want (0, recorded: abandon, \"\")", code, stdout, stderr)
	}
	if got := worktreeRowStatus(t, common, "feat/orphan"); got != ledger.StatusClosed {
		t.Fatalf("status = %q, want closed", got)
	}
	if targetIsOpen(t, common, "feat/orphan") {
		t.Fatal("target must be retired on abandon")
	}
	file, _, err := ledger.LedgerAt(common).Load()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range file.Worktree.Items {
		if item.Identity.Branch == "feat/orphan" {
			for _, d := range item.Decisions {
				if d.Kind == ledger.DecisionClose && d.Choice == "abandon" && d.Note == "superseded by new work" {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatalf("expected abandon close decision with reason recorded: %+v", file.Worktree.Items)
	}
}

func TestChangesTrackerCloseBranchReusePreservesRow(t *testing.T) {
	repo, common, base := verifierRepo(t)
	gitTest(t, repo, "checkout", "-q", "-b", "feat/reuse", base)
	verifierWrite(t, repo, "cmd/reuse/a.go", "package reuse\nvar A = 1\n")
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "round 1")
	tipA := strings.TrimSpace(worktreeGateGit(repo, "rev-parse", "HEAD"))
	gitTest(t, repo, "checkout", "-q", base)
	gitTest(t, repo, "merge", "-q", "--squash", "feat/reuse")
	gitTest(t, repo, "commit", "-qm", "squash round 1")
	mergeA := strings.TrimSpace(worktreeGateGit(repo, "rev-parse", "HEAD"))

	seedOpenRowAndTarget(t, common, "feat/reuse", base)
	if _, err := ledger.RecordDelivery(ledger.LedgerAt(common), "feat/reuse", ledger.DeliveryUpdate{
		ApprovedHeadSHA: tipA, MergedSHA: mergeA, BaseBranch: base,
	}, time.Now()); err != nil {
		t.Fatal(err)
	}

	// Reuse branch with new tip B (diverged from approved tip A).
	gitTest(t, repo, "checkout", "-q", "feat/reuse")
	verifierWrite(t, repo, "cmd/reuse/b.go", "package reuse\nvar B = 2\n")
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "round 2")
	gitTest(t, repo, "checkout", "-q", base)

	before := readLedgerBytes(t, common)
	for _, extra := range [][]string{{}, {"--merged-sha", mergeA}} {
		args := append([]string{"tracker", "--root", repo, "--branch", "feat/reuse", "--close"}, extra...)
		code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(), args...)
		if code != 2 || stdout != "" || stderr == "" {
			t.Fatalf("reused branch close %v = (%d, %q, %q), want refusal exit 2", extra, code, stdout, stderr)
		}
		if !bytes.Equal(before, readLedgerBytes(t, common)) {
			t.Fatalf("reused branch close %v mutated store", extra)
		}
	}
	if got := worktreeRowStatus(t, common, "feat/reuse"); got != ledger.StatusOpen {
		t.Fatalf("status = %q, want open", got)
	}
}

func TestChangesTrackerCoverageStaleActionDependsOnDeliveryProof(t *testing.T) {
	repo := coverageRepo(t)
	common := coverageCommon(t, repo)
	verifierWrite(t, repo, "cmd/landed/main.go", "package main\n")
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "landed")
	landedSHA := strings.TrimSpace(worktreeGateGit(repo, "rev-parse", "HEAD"))
	coverageSeed(t, common, func(v *ledger.View) {
		coverageOpen(t, v, common, "feat/proven-stale", "card-1")
		coverageOpen(t, v, common, "feat/unproven-stale", "card-2")
	})
	if _, err := ledger.RecordDelivery(ledger.LedgerAt(common), "feat/proven-stale", ledger.DeliveryUpdate{
		MergedSHA: landedSHA, BaseBranch: "main",
	}, time.Now()); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--coverage", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("coverage = (%d, %q, %q)", code, stdout, stderr)
	}
	var report trackerCoverageReport
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &report); err != nil {
		t.Fatalf("json parse: %v (%q)", err, stdout)
	}
	actions := map[string]string{}
	for _, u := range report.Stale {
		actions[u.Branch] = u.Action
	}
	if strings.Contains(actions["feat/proven-stale"], "--merged-sha") {
		t.Fatalf("proven stale row should suggest plain --close, got %q", actions["feat/proven-stale"])
	}
	if !strings.Contains(actions["feat/proven-stale"], "--branch 'feat/proven-stale' --close") {
		t.Fatalf("proven stale action = %q", actions["feat/proven-stale"])
	}
	if !strings.Contains(actions["feat/unproven-stale"], "--merged-sha <sha>") || !strings.Contains(actions["feat/unproven-stale"], "--abandon --reason") {
		t.Fatalf("unproven stale action must offer --merged-sha and --abandon, got %q", actions["feat/unproven-stale"])
	}
}
