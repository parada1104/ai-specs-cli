package cli

// The `work-start` notice: the first product write of a branch with no tracker item
// is reported once and never blocks. Cases that switch branches drive the built
// binary, one process per hook event as a host runs it.

import (
	"strings"
	"testing"

	"ai-specs.dev/worktree-gate/ledger"
)

func writeEvent(repo string) string { return flowEvent(repo, "lib/app.go") }

func prCreateEvent(repo string) string {
	return `{"tool_name":"Bash","cwd":"` + repo + `","tool_input":{"command":"gh pr create --fill"}}`
}

// workStartRepo is a bound tracker ledger and a checkout on feat/a, with main as
// the declared integration branch.
func workStartRepo(t *testing.T) (repo, common string) {
	t.Helper()
	repo, common, branch := trackerGateFixtureRepo(t)
	configureAutoOpenIntegration(t, repo)
	bindTrackerLedger(t, common, branch, false)
	gitTest(t, repo, "checkout", "-q", "-b", "feat/a")
	return repo, common
}

// hookRun runs one pre-tool-use event, asserting what no mode may do: fail or
// answer on stdout.
func hookRun(t *testing.T, bin, repo, event string) string {
	t.Helper()
	stdout, stderr, code := flowRun(t, bin, repo, event, "tracker-card-gate")
	if code != 0 || stdout != "" {
		t.Fatalf("hook = (%d, %q, %q), want exit 0 and an empty stdout", code, stdout, stderr)
	}
	return stderr
}

func TestWorkStartNeverBlocksInAnyMode(t *testing.T) {
	for _, mode := range []string{"always", "ask", "warn"} {
		t.Run(mode, func(t *testing.T) {
			repo, common, branch := trackerGateFixtureRepo(t)
			bindTrackerLedger(t, common, branch, false)
			home := t.TempDir()
			writeTrackerSnapshot(t, repo, home, mode)
			for i, want := range []string{trackerWorkStartMessage(repo, branch), ""} {
				code, stdout, stderr := runTrackerGate(t, home, repo, repo, writeEvent(repo))
				if code != 0 || stdout != "" || stderr != want {
					t.Fatalf("write %d = (%d, %q, %q), want (0, \"\", %q)", i+1, code, stdout, stderr, want)
				}
			}
			if store := trackerLoadStore(t, common); len(store.Items) != 0 {
				t.Fatalf("the notice wrote %d rows, want 0", len(store.Items))
			}
		})
	}
}

func TestWorkStartIsOncePerBranch(t *testing.T) {
	bin, _ := smokeSetup(t)
	repo, _ := workStartRepo(t)
	for _, step := range []struct {
		branch  string
		notices bool
	}{
		{"feat/a", true}, {"feat/a", false}, {"feat/b", true}, {"feat/b", false}, {"feat/a", false},
	} {
		if gitOutput(t, repo, "symbolic-ref", "--short", "HEAD") != step.branch {
			if gitOutput(t, repo, "branch", "--list", step.branch) == "" {
				gitTest(t, repo, "branch", step.branch)
			}
			gitTest(t, repo, "checkout", "-q", step.branch)
		}
		want := ""
		if step.notices {
			want = trackerWorkStartMessage(repo, step.branch)
		}
		if got := hookRun(t, bin, repo, writeEvent(repo)); got != want {
			t.Fatalf("write on %s = %q, want %q", step.branch, got, want)
		}
	}
}

// The notice is about the branch, so a change folder left in the tree does not lend it
// its name.
func TestWorkStartNamesTheBranchNotALeftoverChange(t *testing.T) {
	bin, _ := smokeSetup(t)
	repo, _ := workStartRepo(t)
	flowWrite(t, repo, "openspec/changes/old-change/tasks.md", "# old\n")
	if got, want := hookRun(t, bin, repo, writeEvent(repo)), trackerWorkStartMessage(repo, "feat/a"); got != want {
		t.Fatalf("write = %q, want %q", got, want)
	}
}

// The two commands the notice names record the answer, so a branch that has one
// is not noticed.
func TestWorkStartIsSilentAfterARecordedAnswer(t *testing.T) {
	bin, _ := smokeSetup(t)
	for name, answer := range map[string][]string{
		"link": {"--link", "card-1"},
		"skip": {"--skip"},
	} {
		t.Run(name, func(t *testing.T) {
			repo, _ := workStartRepo(t)
			args := append([]string{"changes", "tracker", "--root", repo, "--checkpoint", "work-start"}, answer...)
			if stdout, stderr, code := flowRun(t, bin, repo, "", args...); code != 0 {
				t.Fatalf("%v = (%d, %q, %q), want the answer recorded", answer, code, stdout, stderr)
			}
			if got := hookRun(t, bin, repo, writeEvent(repo)); got != "" {
				t.Fatalf("write after %s = %q, want silence", name, got)
			}
		})
	}
}

func TestWorkStartIsSilentWhereNothingIsOwed(t *testing.T) {
	bin, _ := smokeSetup(t)
	for name, arrange := range map[string]func(t *testing.T, repo string){
		"integration branch": func(t *testing.T, repo string) { gitTest(t, repo, "checkout", "-q", "main") },
		"detached HEAD":      func(t *testing.T, repo string) { gitTest(t, repo, "checkout", "-q", "--detach") },
		"a workstream declared in an old plan ledger": func(t *testing.T, repo string) {
			recordWorkstream(t, repo, ledger.PlanKindWorkstream, "spike")
		},
	} {
		for _, mode := range []string{"warn", "ask", "block"} {
			t.Run(name+"/"+mode, func(t *testing.T) {
				repo, _ := workStartRepo(t)
				arrange(t, repo)
				t.Setenv("TRACKER_LEDGER_MODE", mode)
				if got := hookRun(t, bin, repo, writeEvent(repo)); strings.Contains(got, "needs-item") {
					t.Fatalf("write = %q, want no notice", got)
				}
				if config := gitOutput(t, repo, "config", "--local", "--list"); strings.Contains(config, "ai-specs-work-start") {
					t.Fatalf("config = %q, want nothing marked", config)
				}
			})
		}
	}
}

// The notice silences only itself: a conflict is still reported at apply-start.
func TestWorkStartLeavesConflictsReported(t *testing.T) {
	bin, _ := smokeSetup(t)
	repo, common := workStartRepo(t)
	hookRun(t, bin, repo, writeEvent(repo))
	trackerAddOpenRow(t, common, "feat/a", "card-1", "2026-09-13T12:00:00Z")
	trackerAddOpenRow(t, common, "feat/a", "card-2", "2026-09-13T13:00:00Z")
	if got := hookRun(t, bin, repo, writeEvent(repo)); !strings.Contains(got, "conflict") ||
		!strings.Contains(got, "apply-start") {
		t.Fatalf("write = %q, want the conflict at apply-start", got)
	}
}

func TestPRReviewStillAsksAfterTheNotice(t *testing.T) {
	bin, _ := smokeSetup(t)
	repo, _ := workStartRepo(t)
	hookRun(t, bin, repo, writeEvent(repo))
	workstreamCommit(t, repo, "lib/app.go", "feat: product work")
	if got := hookRun(t, bin, repo, prCreateEvent(repo)); !strings.Contains(got, "needs-item at pr-review for feat/a") {
		t.Fatalf("gh pr create = %q, want the pr-review question", got)
	}
}
