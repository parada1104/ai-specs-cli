package shared

import (
	"os/exec"
	"path/filepath"
	"testing"

	"ai-specs.dev/worktree-gate/gitpath/oldgittest"
)

func oldGitRepo(t *testing.T) (repo, linked string) {
	t.Helper()
	oldgittest.Install(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo, linked = filepath.Join(dir, "repo"), filepath.Join(dir, "linked")
	for _, args := range [][]string{
		{"init", "-q", repo},
		{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init"},
		{"-C", repo, "worktree", "add", "-q", "-b", "linked", linked},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return repo, linked
}

func TestResolveTemplateDestWithAnOldGit(t *testing.T) {
	repo, linked := oldGitRepo(t)
	want := filepath.Join(repo, ".git", "hooks", "post-merge")
	for _, root := range []string{repo, linked} {
		if got, resolved := ResolveTemplateDest(root, ".git/hooks/post-merge"); got != want || !resolved {
			t.Errorf("from %s = (%q, %v), want %q resolved by git", root, got, resolved, want)
		}
	}
}

func TestGitCommonDirWithAnOldGit(t *testing.T) {
	repo, linked := oldGitRepo(t)
	want := filepath.Join(repo, ".git")
	for _, root := range []string{repo, linked} {
		if got := GitCommonDir(root); got != want {
			t.Errorf("GitCommonDir(%s) = %q, want %q", root, got, want)
		}
	}
}
