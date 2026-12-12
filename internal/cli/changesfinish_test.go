package cli

import (
	"context"
	"os"
	"os/exec"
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
