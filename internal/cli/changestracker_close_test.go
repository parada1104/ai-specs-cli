package cli

// `ai-specs changes tracker --close` requires proof before closing a row.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-specs.dev/worktree-gate/ledger"
)

// seedOpenRowsForBranches opens one lifecycle row per branch in one store write.
func seedOpenRowsForBranches(t *testing.T, common string, branches ...string) {
	t.Helper()
	file := ledger.EmptyLedger()
	view := file.View()
	for _, branch := range branches {
		ident := ledger.ItemIdentity{CommonDir: common, Branch: branch}
		if _, _, err := view.OpenIfAbsent(ident, "tracker-flow", time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	file.Worktree, file.Tracker = view.Worktree, view.Tracker
	if _, err := ledger.StoreAt(ledger.StorePath(common)).Save(file, ledger.SectionWorktree, ledger.SectionTracker, ledger.SectionPlan); err != nil {
		t.Fatal(err)
	}
}

// worktreeRowStatus returns the lifecycle status recorded for branch.
func worktreeRowStatus(t *testing.T, common, branch string) string {
	t.Helper()
	file, _, err := ledger.StoreAt(ledger.StorePath(common)).Load()
	if err != nil {
		t.Fatal(err)
	}
	view := file.View()
	for _, item := range view.Worktree.Items {
		if item.Identity.CommonDir == common && item.Identity.Branch == branch {
			return item.Status
		}
	}
	return ""
}

// S2: --close --branch closes a proven merged row, including in JSON mode.
func TestChangesTrackerCloseClosesMergedBranchRow(t *testing.T) {
	repo, common, base := verifierRepo(t)
	gitTest(t, repo, "branch", "feat/gone", base)
	gitTest(t, repo, "branch", "feat/gone-json", base)
	seedOpenRowsForBranches(t, common, "feat/gone", "feat/gone-json")
	home := t.TempDir()

	code, stdout, stderr := runChangesTrackerCLI(t, home,
		"tracker", "--root", repo, "--branch", "feat/gone", "--close")
	want := "recorded: close\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("close = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, want, "")
	}
	if got := worktreeRowStatus(t, common, "feat/gone"); got != ledger.StatusClosed {
		t.Fatalf("row status = %q, want %q", got, ledger.StatusClosed)
	}

	code, stdout, stderr = runChangesTrackerCLI(t, home,
		"tracker", "--root", repo, "--branch", "feat/gone-json", "--close", "--json")
	want = `{"recorded":"close","branch":"feat/gone-json"}` + "\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("close --json = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, want, "")
	}
}

// A deleted local and remote branch is not evidence that its changes were merged.
func TestChangesTrackerCloseRefusesDeletedUnmergedBranch(t *testing.T) {
	repo, common, base := verifierRepo(t)
	trackerAddOpenRow(t, common, "feat/probe", "card-1", "2026-09-13T13:00:00Z")
	remote := filepath.Join(t.TempDir(), "remote.git")
	gitTest(t, repo, "init", "--bare", "-q", remote)
	gitTest(t, repo, "remote", "add", "origin", remote)
	gitTest(t, repo, "-c", "core.hooksPath=/dev/null", "push", "-q", "origin", "feat/probe")
	gitTest(t, repo, "-c", "core.hooksPath=/dev/null", "push", "-q", "origin", ":refs/heads/feat/probe")
	gitTest(t, repo, "checkout", "-q", base)
	gitTest(t, repo, "branch", "-D", "feat/probe")
	before := readLedgerBytes(t, common)
	code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--close", "--branch", "feat/probe")
	if code != 2 || stdout != "" ||
		!strings.Contains(stderr, "changes tracker: branch is not proven merged; refusing close") ||
		!strings.Contains(stderr, "--close --merged-sha <sha>") ||
		!strings.Contains(stderr, "--abandon --reason '<motivo>'") {
		t.Fatalf("close = (%d, %q, %q), want unproven merge refusal with reconciliation commands", code, stdout, stderr)
	}
	if after := readLedgerBytes(t, common); string(before) != string(after) {
		t.Fatal("refused close must leave the store byte-identical")
	}
}

// S2 negative control: --close with no open row records nothing and writes nothing.
func TestChangesTrackerCloseWithNoOpenRowRecordsNothing(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	before := readLedgerBytes(t, common)

	code, stdout, stderr := runChangesTrackerCLI(t, home,
		"tracker", "--root", repo, "--branch", "feat/nothing", "--close")
	want := "recorded: nothing\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("close = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, want, "")
	}
	if after := readLedgerBytes(t, common); string(before) != string(after) {
		t.Fatal("a no-op close must leave the store byte-identical")
	}
}

// S2 negative control: the integration branch is refused, mirroring --link/--skip.
func TestChangesTrackerCloseRefusesTheIntegrationBranch(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	manifest := "[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\nintegration_branch = \"" + branch + "\"\n"
	if err := os.MkdirAll(filepath.Join(repo, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "ai-specs", "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	before := readLedgerBytes(t, common)

	code, stdout, stderr := runChangesTrackerCLI(t, home,
		"tracker", "--root", repo, "--close")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "refusing to --close on the integration branch") {
		t.Fatalf("close on integration = (%d, %q, %q), want refusal", code, stdout, stderr)
	}
	if after := readLedgerBytes(t, common); string(before) != string(after) {
		t.Fatal("a refused close must leave the store byte-identical")
	}
}
