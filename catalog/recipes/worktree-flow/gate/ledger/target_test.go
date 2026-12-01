package ledger

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func targetRepo(t *testing.T) (root, common string) {
	t.Helper()
	root = t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "-b", "development")
	run("commit", "-q", "--allow-empty", "-m", "base")
	run("branch", "epic/x")
	run("branch", "feat/child", "epic/x")
	run("update-ref", "refs/remotes/origin/epic/y", "HEAD")
	run("branch", "feat/remote-child", "origin/epic/y")
	run("branch", "feat/from-sha", "HEAD")
	return root, filepath.Join(root, ".git")
}

func TestInferTargetReadsTheRecordedStartPoint(t *testing.T) {
	_, common := targetRepo(t)
	cases := []struct {
		branch, want string
		ok           bool
	}{
		{"feat/child", "epic/x", true},
		{"feat/remote-child", "origin/epic/y", true},
		{"feat/from-sha", "", false},
		{"no/such", "", false},
	}
	for _, c := range cases {
		got, _, ok := InferTarget(common, c.branch)
		if got != c.want || ok != c.ok {
			t.Errorf("InferTarget(%q) = %q, %v; want %q, %v", c.branch, got, ok, c.want, c.ok)
		}
	}
}

func TestRecordTargetOverrideWinsAndInferenceNeverReplaces(t *testing.T) {
	_, common := targetRepo(t)
	loc := LedgerAt(common)
	now := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)

	inferred := WorktreeTarget{CommonDir: common, Branch: "feat/child", Target: "epic/x", Source: TargetInferred}
	if applied, _, err := RecordTarget(loc, inferred, now); err != nil || !applied {
		t.Fatalf("inferred record: applied=%v err=%v", applied, err)
	}
	override := WorktreeTarget{CommonDir: common, Branch: "feat/child", Target: "development", Source: TargetOverride, Reason: "hotfix"}
	if applied, _, err := RecordTarget(loc, override, now); err != nil || !applied {
		t.Fatalf("override: applied=%v err=%v", applied, err)
	}
	if applied, _, _ := RecordTarget(loc, override, now); applied {
		t.Fatal("repeating the same override must be a no-op")
	}
	if applied, _, _ := RecordTarget(loc, inferred, now); applied {
		t.Fatal("an inference must never replace an open decision")
	}
	file, _, err := loc.Load()
	if err != nil {
		t.Fatal(err)
	}
	got, ok := file.Worktree.TargetFor(common, "feat/child")
	if !ok || got.Target != "development" || got.Source != TargetOverride || got.Reason != "hotfix" {
		t.Fatalf("TargetFor = %+v, %v", got, ok)
	}
	if len(file.Worktree.Targets) != 2 || file.Worktree.Targets[0].Closed == "" {
		t.Fatalf("history must keep the closed inference: %+v", file.Worktree.Targets)
	}
}

// A name deleted and recreated outside cleanup is a new branch: the old decision no
// longer answers, and the new inference replaces it.
func TestRecreatedBranchNeverInheritsItsTarget(t *testing.T) {
	root, common := targetRepo(t)
	loc := LedgerAt(common)
	now := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	if applied, _, err := RecordTarget(loc, WorktreeTarget{CommonDir: common, Branch: "feat/child",
		Target: "epic/x", Source: TargetInferred}, now); err != nil || !applied {
		t.Fatalf("record: %v %v", applied, err)
	}
	for _, args := range [][]string{{"branch", "-D", "feat/child"}, {"commit", "-q", "--allow-empty", "-m", "next"},
		{"branch", "feat/child", "development"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	file, _, _ := loc.Load()
	if got, ok := file.Worktree.TargetFor(common, "feat/child"); ok {
		t.Fatalf("the recreated branch inherited %+v", got)
	}
	if len(file.Worktree.OpenTargets()) != 0 {
		t.Fatal("a stale decision still protects its target")
	}
	if applied, _, _ := RecordTarget(loc, WorktreeTarget{CommonDir: common, Branch: "feat/child",
		Target: "development", Source: TargetInferred}, now); !applied {
		t.Fatal("the new incarnation's inference must be recorded")
	}
	file, _, _ = loc.Load()
	if got, ok := file.Worktree.TargetFor(common, "feat/child"); !ok || got.Target != "development" {
		t.Fatalf("TargetFor = %+v, %v", got, ok)
	}
}

func TestFirstRowRecordsTheTargetAndCloseRetiresIt(t *testing.T) {
	_, common := targetRepo(t)
	loc := LedgerAt(common)
	now := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	req := ApplyWriteRequest{
		Identity:   ItemIdentity{CommonDir: common, Branch: "feat/child", Change: "c"},
		Checkpoint: CheckpointApplyStart,
		ProviderID: "local",
		Request:    WriteRequest{Kind: WriteOpen},
	}
	if out, err := ApplyWrite(loc, req, now); err != nil || !out.Applied {
		t.Fatalf("open: %+v %v", out, err)
	}
	file, _, _ := loc.Load()
	if got, ok := file.Worktree.TargetFor(common, "feat/child"); !ok || got.Target != "epic/x" || got.From != "epic/x" {
		t.Fatalf("first row must record the inferred target: %+v, %v", got, ok)
	}
	if _, _, err := CloseBranchItem(loc, common, "feat/child", CheckpointArchiveClose, now); err != nil {
		t.Fatal(err)
	}
	file, _, _ = loc.Load()
	if _, ok := file.Worktree.TargetFor(common, "feat/child"); ok {
		t.Fatal("retiring the branch must close its target")
	}
}
