package doctor

import (
	"os/exec"
	"path/filepath"
	"testing"

	"ai-specs.dev/worktree-gate/gitpath/oldgittest"
)

func TestTrackerCommonDirWithAnOldGit(t *testing.T) {
	oldgittest.Install(t)
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if got, want := trackerCommonDir(repo), filepath.Join(repo, ".git"); got != want {
		t.Fatalf("trackerCommonDir = %q, want %q", got, want)
	}
}
