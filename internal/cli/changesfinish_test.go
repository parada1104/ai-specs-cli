package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-specs.dev/ai-specs/internal/planbuild"
)

// prepush reports a promoted-but-active change and names the local verb.
func TestChangesPrepushNamesTheArchiveStep(t *testing.T) {
	root := changesOddRepo(t)
	changesOddChange(t, root, "thing")

	code, stdout, stderr := runChangesCLI(t, "changes", "prepush", "--root", root, "--change", "thing")
	if code != 0 || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q; want 0/empty (advisory)", code, stderr)
	}
	for _, want := range []string{"changes finish", "thing"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout = %q, want it to mention %q", stdout, want)
		}
	}
}

// --strict turns the same finding into a failure for a project that wants it.
func TestChangesPrepushStrictExitsOne(t *testing.T) {
	root := changesOddRepo(t)
	changesOddChange(t, root, "thing")
	if code, _, _ := runChangesCLI(t, "changes", "prepush", "--root", root, "--change", "thing", "--strict"); code != 1 {
		t.Fatalf("exit = %d, want 1 under --strict", code)
	}
}

// A branch with nothing to archive reports ok and never blocks.
func TestChangesPrepushCleanBranchIsOk(t *testing.T) {
	root := changesOddRepo(t)
	if code, stdout, _ := runChangesCLI(t, "changes", "prepush", "--root", root); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	} else if !strings.Contains(stdout, "ok") {
		t.Fatalf("stdout = %q, want an ok report", stdout)
	}
}

func TestChangesPrepushDirectDoesNotReadOpenStdin(t *testing.T) {
	bin, _ := smokeSetup(t)
	repo := coverageRepo(t)
	t.Setenv("WORKTREE_FLOW_PRE_PUSH_RUNNING", "")
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "changes", "prepush", "--root", repo)
	cmd.Stdin = read
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if err != nil || stdout.String() != "changes prepush: ok — nothing to archive before this push\n" || stderr.String() != "" {
		t.Fatalf("direct prepush err=%v context=%v stdout=%q stderr=%q", err, ctx.Err(), stdout.String(), stderr.String())
	}
}

// finish promotes, verifies and archives in one step, and its own premerge
// grading passes because an archived change is closed.
func TestChangesFinishArchivesAndGrades(t *testing.T) {
	root := changesOddRepo(t)
	changesOddChange(t, root, "thing")

	code, stdout, stderr := runChangesCLI(t, "changes", "finish", "thing", "--root", root, "--date", "2026-01-02")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "ready for its pull request") {
		t.Errorf("stdout = %q, want the ready-for-PR line", stdout)
	}
	if !strings.Contains(stdout, "premerge-guardian") {
		t.Errorf("stdout = %q, want the premerge verdict", stdout)
	}
	archive := planbuild.ArchiveBase(root, planbuild.ModeOdd) + "/2026-01-02-thing"
	if _, ok := planbuild.ReadArchiveManifest(archive); !ok {
		t.Fatal("the archive must carry the manifest")
	}
	if code, _, _ := runChangesCLI(t, "changes", "prepush", "--root", root, "--change", "thing"); code != 0 {
		t.Fatalf("after finish the branch owes nothing")
	}
}

// A fix after the archive is refused under the same name, and the refusal's
// way out works.
func TestChangesFinishRefusalNamesTheWayToAddAFix(t *testing.T) {
	root := changesOddRepo(t)
	changesOddChange(t, root, "thing")
	if code, _, stderr := runChangesCLI(t, "changes", "finish", "thing", "--root", root, "--date", "2026-01-02"); code != 0 {
		t.Fatalf("first finish: exit = %d, stderr = %q", code, stderr)
	}
	folder := planbuild.ChangeFolder(root, planbuild.ModeOdd, "thing")
	changesWrite(t, filepath.Join(folder, "specs", "capability", "spec.md"),
		strings.ReplaceAll(changesDelta, "Archive rule", "Review fix"))

	code, _, stderr := runChangesCLI(t, "changes", "finish", "thing", "--root", root, "--date", "2026-01-03")
	if code != 1 || !strings.Contains(stderr, "odd/changes/thing-r1-fixes") ||
		!strings.Contains(stderr, "ai-specs changes finish thing-r1-fixes --root .") {
		t.Fatalf("exit = %d, stderr = %q; want the way out", code, stderr)
	}
	if err := os.Rename(folder, planbuild.ChangeFolder(root, planbuild.ModeOdd, "thing-r1-fixes")); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runChangesCLI(t, "changes", "finish", "thing-r1-fixes", "--root", root, "--date", "2026-01-03"); code != 0 {
		t.Fatalf("finish after the rename: exit = %d, stderr = %q", code, stderr)
	}
	if got := nextFixName(planbuild.ArchiveBase(root, planbuild.ModeOdd), "thing-r1-fixes"); got != "thing-r2-fixes" {
		t.Errorf("a fix of the fix is named %q, want thing-r2-fixes", got)
	}
}

// Positional <change> wins over --change, matching the documented precedence.
func TestChangesFinishPositionalWinsOverFlag(t *testing.T) {
	root := changesOddRepo(t)
	changesWrite(t, filepath.Join(root, "odd", "tasks", "winner.md"), changesPlan)
	changesWrite(t, filepath.Join(root, "odd", "changes", "winner", "specs", "cap-winner", "spec.md"), changesDelta)
	changesWrite(t, filepath.Join(root, "odd", "tasks", "loser.md"), changesPlan)
	changesWrite(t, filepath.Join(root, "odd", "changes", "loser", "specs", "cap-loser", "spec.md"), changesDelta)

	code, _, stderr := runChangesCLI(t, "changes", "finish", "winner", "--change", "loser", "--root", root, "--date", "2026-01-02")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	winnerArchive := filepath.Join(planbuild.ArchiveBase(root, planbuild.ModeOdd), "2026-01-02-winner")
	if _, ok := planbuild.ReadArchiveManifest(winnerArchive); !ok {
		t.Fatal("positional <change> winner must be archived")
	}
	if _, err := os.Stat(planbuild.ChangeFolder(root, planbuild.ModeOdd, "loser")); err != nil {
		t.Fatalf("--change loser must remain active when positional winner is given: %v", err)
	}
}

// In odd mode, explicit --change (and resolved change) is respected by runGatesPremerge
// even when the checked-out branch is not the change's branch (e.g. main).
func TestChangesFinishRespectsExplicitChangeInOddModeOnMainBranch(t *testing.T) {
	root := changesOddRepo(t)
	changesOddChange(t, root, "thing")

	code, stdout, stderr := runChangesCLI(t, "changes", "finish", "--change", "thing", "--root", root, "--date", "2026-01-02")
	if code != 0 {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "OK (change thing)") {
		t.Errorf("stdout = %q, want premerge-guardian verdict naming 'OK (change thing)'", stdout)
	}
}

// Branch-shaped change names (feat/foo -> foo) are normalized via ChangeFromBranch.
func TestChangesFinishNormalizesBranchPrefix(t *testing.T) {
	root := changesOddRepo(t)
	changesOddChange(t, root, "foo")

	code, _, stderr := runChangesCLI(t, "changes", "finish", "--change", "feat/foo", "--root", root, "--date", "2026-01-02")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	archive := filepath.Join(planbuild.ArchiveBase(root, planbuild.ModeOdd), "2026-01-02-foo")
	if _, ok := planbuild.ReadArchiveManifest(archive); !ok {
		t.Fatal("feat/foo must normalize to foo and archive 2026-01-02-foo")
	}
}

// In openspec mode, pre-archive validation runs BEFORE promoting/archiving,
// so a failing pre-archive check leaves canonical specs and the active change
// folder untouched.
func TestChangesFinishOpenspecPrearchiveFailureDoesNotMutate(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v (%s)", err, out)
	}
	folder := filepath.Join(root, "openspec", "changes", "broken")
	// Standard change (has delta) but missing verify-report.md and ## Verification,
	// so CheckPrearchive fails.
	changesWrite(t, filepath.Join(folder, "tasks.md"), "## Specs\n\n- S1: sample\n\n## Tasks\n\n- [x] T1: done\n")
	changesWrite(t, filepath.Join(folder, "specs", "capability", "spec.md"), changesDelta)

	code, _, stderr := runChangesCLI(t, "changes", "finish", "broken", "--root", root, "--date", "2026-01-02")
	if code == 0 {
		t.Fatal("expected non-zero exit when pre-archive fails")
	}
	if !strings.Contains(stderr, "BLOCKED") {
		t.Errorf("stderr = %q, want BLOCKED", stderr)
	}
	canonical := filepath.Join(root, "openspec", "specs", "capability", "spec.md")
	if _, err := os.Stat(canonical); !os.IsNotExist(err) {
		t.Fatalf("canonical spec %s must NOT be created when pre-archive fails", canonical)
	}
	if _, err := os.Stat(folder); err != nil {
		t.Fatalf("active change folder %s must remain untouched when pre-archive fails: %v", folder, err)
	}
}
