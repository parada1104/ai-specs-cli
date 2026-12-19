package cli

// `ai-specs changes tracker --coverage` (ledger-profunda): the reconciliation
// check that distinguishes link / skip / no-obligation / missing per local branch,
// flags stale open rows whose branch is gone, and reports the advisory ceiling.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-specs.dev/worktree-gate/ledger"
)

// coverageCommon is the store-owning common dir the CLI resolves for repo.
func coverageCommon(t *testing.T, repo string) string {
	t.Helper()
	ident := ledger.DeriveIdentity(ledger.IdentityOptions{Dir: repo})
	if ident.CommonDir == "" {
		t.Fatalf("no git common dir for %s", repo)
	}
	return ident.CommonDir
}

// coverageRepo builds a repository whose declared integration branch is main.
func coverageRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitTest(t, dir, "init", "-q", "-b", "main")
	gitTest(t, dir, "config", "user.email", "t@example.invalid")
	gitTest(t, dir, "config", "user.name", "t")
	if err := os.MkdirAll(filepath.Join(dir, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\nintegration_branch = \"main\"\n"
	if err := os.WriteFile(filepath.Join(dir, "ai-specs", "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, dir, "add", "-A")
	gitTest(t, dir, "commit", "-qm", "init")
	return dir
}

// coverageBranch creates a branch with one commit touching the given paths.
func coverageBranch(t *testing.T, root, branch string, paths ...string) {
	t.Helper()
	gitTest(t, root, "checkout", "-q", "-b", branch, "main")
	for _, rel := range paths {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gitTest(t, root, "add", "-A")
	gitTest(t, root, "commit", "-qm", "work on "+branch)
	gitTest(t, root, "checkout", "-q", "main")
}

// coverageSeed composes one store with the given mutations.
func coverageSeed(t *testing.T, common string, mutate func(*ledger.View)) {
	t.Helper()
	file := ledger.EmptyLedger()
	view := file.View()
	mutate(&view)
	file.Worktree, file.Tracker = view.Worktree, view.Tracker
	if _, err := ledger.StoreAt(ledger.StorePath(common)).Save(file, ledger.SectionWorktree, ledger.SectionTracker, ledger.SectionPlan); err != nil {
		t.Fatal(err)
	}
}

// coverageOpen opens one lifecycle row; itemID links it when non-empty.
func coverageOpen(t *testing.T, v *ledger.View, common, branch, itemID string) {
	t.Helper()
	ident := ledger.ItemIdentity{CommonDir: common, Branch: branch}
	if _, _, err := v.OpenIfAbsent(ident, "tracker-flow", time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if itemID != "" {
		v.Tracker.Items[len(v.Tracker.Items)-1].ItemID = itemID
	}
}

// S2: the reconciliation distinguishes link / skip / no-obligation / missing and
// flags a stale open row whose branch is gone, each with actionable output.
func TestChangesTrackerCoverageClassifiesEveryStateAndFlagsStaleRows(t *testing.T) {
	repo := coverageRepo(t)
	common := coverageCommon(t, repo)
	coverageBranch(t, repo, "feat/linked", "cmd/linked/main.go")
	coverageBranch(t, repo, "feat/skipped", "cmd/skipped/main.go")
	coverageBranch(t, repo, "feat/plan-only", "odd/tasks/unrelated.md")
	coverageBranch(t, repo, "feat/missing", "cmd/missing/main.go")
	coverageSeed(t, common, func(v *ledger.View) {
		coverageOpen(t, v, common, "feat/linked", "card-linked")
		v.Tracker.OptOuts = append(v.Tracker.OptOuts, ledger.ScopedOptOut{
			Key: ledger.IdentityKey(common, "feat/skipped", ""), Checkpoint: "pre-merge",
			Scope: ledger.ScopeLifecycle, Choice: "skip", At: "2026-12-10T00:00:00Z"})
		coverageOpen(t, v, common, "feat/gone", "")
	})
	root, ok := trackerGateResolveRepo("", repo)
	if !ok {
		t.Fatalf("cannot resolve %s", repo)
	}
	home := t.TempDir()

	code, stdout, stderr := runChangesTrackerCLI(t, home, "tracker", "--root", repo, "--coverage")
	want := strings.Join([]string{
		"link: feat/linked",
		"missing: feat/missing — from the matching branch worktree, run ai-specs changes tracker --root <worktree> --link <item-id> or --skip",
		"no-obligation: feat/plan-only",
		"skip: feat/skipped",
		"stale: feat/gone — verify merge independently before any close: ai-specs changes tracker --root " + trackerGateQuote(root) + " --branch 'feat/gone' --close --merged-sha <sha> (or --abandon --reason '<reason>')",
		"empty-state: 2 open row(s) with empty state (feat/gone, feat/linked)",
		"missing-provider: 2 open row(s) without tracker_provider (feat/gone, feat/linked)",
		"coverage: link=1 skip=1 no-obligation=1 missing=1 unknown=0",
	}, "\n") + "\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("coverage = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, want, "")
	}

	code, stdout, stderr = runChangesTrackerCLI(t, home, "tracker", "--root", repo, "--coverage", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("coverage --json = (%d, %q, %q), want a silent success", code, stdout, stderr)
	}
	var report trackerCoverageReport
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &report); err != nil {
		t.Fatalf("coverage --json = %q: %v", stdout, err)
	}
	if report.Ceiling {
		t.Fatal("a small store must not report the ceiling")
	}
	states := map[string]string{}
	for _, unit := range report.Units {
		states[unit.Branch] = unit.State
	}
	for branch, want := range map[string]string{
		"feat/linked": coverageLink, "feat/skipped": coverageSkip,
		"feat/plan-only": coverageNoObligation, "feat/missing": coverageMissing,
	} {
		if states[branch] != want {
			t.Fatalf("state[%s] = %q, want %q (%+v)", branch, states[branch], want, report.Units)
		}
	}
	if len(report.Stale) != 1 || report.Stale[0].Branch != "feat/gone" ||
		!strings.Contains(report.Stale[0].Action, "--branch 'feat/gone' --close") {
		t.Fatalf("stale = %+v, want the one actionable feat/gone row", report.Stale)
	}
}

func TestChangesTrackerCoverageBranchTagCollision(t *testing.T) {
	repo := coverageRepo(t)
	common := coverageCommon(t, repo)
	coverageBranch(t, repo, "feat/linked", "cmd/linked/main.go")
	coverageSeed(t, common, func(v *ledger.View) { coverageOpen(t, v, common, "feat/linked", "card") })
	gitTest(t, repo, "tag", "feat/linked", "main")
	before := readLedgerBytes(t, common)
	code, out, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--coverage")
	want := "link: feat/linked\nempty-state: 1 open row(s) with empty state (feat/linked)\nmissing-provider: 1 open row(s) without tracker_provider (feat/linked)\ncoverage: link=1 skip=0 no-obligation=0 missing=0 unknown=0\n"
	if code != 0 || out != want || stderr != "" || string(before) != string(readLedgerBytes(t, common)) {
		t.Fatalf("coverage=(%d,%q,%q), want linked branch and unchanged ledger", code, out, stderr)
	}
}

// S6: a store over the advisory ceiling is visibly reported; rows are never
// deleted. A closed row for a gone branch is history, not stale.
func TestChangesTrackerCoverageWarnsTheAdvisoryCeiling(t *testing.T) {
	repo := coverageRepo(t)
	common := coverageCommon(t, repo)
	coverageSeed(t, common, func(v *ledger.View) {
		for i := 0; i < 33; i++ {
			coverageOpen(t, v, common, "feat/row-"+strconv.Itoa(i), "card-"+strconv.Itoa(i))
			row := &v.Worktree.Items[len(v.Worktree.Items)-1]
			row.Status = ledger.StatusClosed
		}
	})
	home := t.TempDir()

	code, stdout, stderr := runChangesTrackerCLI(t, home, "tracker", "--root", repo, "--coverage")
	want := "ceiling: exceeded — run ai-specs changes tracker --compact to archive closed rows and targets\n" +
		"coverage: link=0 skip=0 no-obligation=0 missing=0 unknown=0\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("coverage = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, want, "")
	}
}
