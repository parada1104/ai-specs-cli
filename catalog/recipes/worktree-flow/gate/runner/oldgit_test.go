package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"ai-specs.dev/worktree-gate/gitpath/oldgittest"
)

// With a git older than 2.31 the common directory resolved to a path that does not
// exist, so every checkout looked like a linked worktree and main was unprotected.
func TestDecideProtectsMainWithAnOldGit(t *testing.T) {
	oldgittest.Install(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo, linked := filepath.Join(dir, "repo"), filepath.Join(dir, "linked")
	for _, args := range [][]string{
		{"init", "-q", repo},
		{"-C", repo, "symbolic-ref", "HEAD", "refs/heads/main"},
		{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init"},
		{"-C", repo, "worktree", "add", "-q", "-b", "linked", linked},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	for _, sub := range []string{"src", "a/b"} {
		if err := os.MkdirAll(filepath.Join(repo, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Git answers from src, so its relative path must not be joined to a/b/link.
	if err := os.Symlink("../../src", filepath.Join(repo, "a", "b", "link")); err != nil {
		t.Fatal(err)
	}
	protected := []string{"main"}
	for _, target := range []string{"x.go", "src/x.go", "a/b/link/x.go"} {
		if d := Decide(filepath.Join(repo, target), repo, "auto", "auto", protected); d.Allow || d.Branch != "main" {
			t.Errorf("Decide(%s) = %+v, want block(main)", target, d)
		}
	}
	if d := Decide(filepath.Join(linked, "x.go"), linked, "auto", "auto", protected); !d.Allow {
		t.Errorf("Decide in the linked worktree = %+v, want allow", d)
	}
}

// With that git, a submodule checkout inside a merged worktree looked like another
// worktree, so cleanup kept the merged worktree on every pass.
func TestCleanupRemovesAWorktreeWithASubmoduleWithAnOldGit(t *testing.T) {
	root := makeCleanupRepoWithSubmodule(t)
	wt := mergedSubmoduleWorktree(t, root, "feat-sub")
	oldgittest.Install(t)
	_, stdout, stderr := runOwnershipCleanup(t, root, false)
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Errorf("worktree survived: %v\n%s%s", err, stdout, stderr)
	}
}
