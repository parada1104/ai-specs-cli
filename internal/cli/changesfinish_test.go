package cli

import (
	"strings"
	"testing"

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
