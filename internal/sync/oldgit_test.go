package sync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/worktree-gate/gitpath/oldgittest"
)

// With a git older than 2.31, sync wrote the hooks to a directory in the project
// root named after the option git had echoed, and exited 0.
func TestSyncWithAnOldGit(t *testing.T) {
	home, _ := spineEnv(t)
	oldgittest.Install(t)
	project := spineProject(t, cliServedManifest)
	resolvedConfigGit(t, project, "init", "-q")
	resolvedConfigGit(t, project, "add", "-A")
	resolvedConfigGit(t, project, "-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-qm", "init")
	linked := filepath.Join(t.TempDir(), "linked")
	resolvedConfigGit(t, project, "worktree", "add", "-q", linked, "-b", "linked")

	for _, root := range []string{project, linked} {
		if rc, stdout, stderr := runCLIServedSync(t, home, root); rc != 0 {
			t.Fatalf("sync rc=%d\n%s\n%s", rc, stdout, stderr)
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if strings.Contains(entry.Name(), "path-format") {
				t.Errorf("sync created %q in %s", entry.Name(), root)
			}
		}
		for _, hook := range []string{"post-merge", "post-checkout", "pre-push"} {
			if _, err := os.Stat(filepath.Join(project, ".git", "hooks", hook)); err != nil {
				t.Errorf("after sync in %s: %v", root, err)
			}
		}
		if err := os.RemoveAll(filepath.Join(project, ".git", "hooks")); err != nil {
			t.Fatal(err)
		}
	}
	if info, ok := DetectWorktree(linked); !ok || !info.IsLinked || info.PrimaryRoot != evalSymlinksOrClean(project) {
		t.Errorf("DetectWorktree(linked) = (%+v, %v), want it linked to %s", info, ok, project)
	}
}
