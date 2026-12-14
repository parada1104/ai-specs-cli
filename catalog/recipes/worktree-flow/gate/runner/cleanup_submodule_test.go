package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// addCleanupSubmodule commits apps/<name> as a submodule of the main checkout,
// so every linked worktree branched from main carries the gitlink.
func addCleanupSubmodule(t *testing.T, root, name string) string {
	t.Helper()
	remote := makeRemoteModule(t)
	cleanupGitTest(t, root, "-c", "protocol.file.allow=always", "submodule", "add", "-q", remote, "apps/"+name)
	return filepath.Join(root, "apps", name)
}

// makeCleanupRepoWithSubmodule is a main checkout with one initialized submodule.
func makeCleanupRepoWithSubmodule(t *testing.T) string {
	t.Helper()
	root := makeCleanupRepo(t)
	addCleanupSubmodule(t, root, "api")
	cleanupGitTest(t, root, "commit", "-qm", "add module")
	return root
}

// mergedSubmoduleWorktree is a linked worktree whose checkout has its submodule
// initialized (detached HEAD, the git default), merged into the main checkout.
func mergedSubmoduleWorktree(t *testing.T, root, branch string) string {
	t.Helper()
	wt := addCleanupWorktree(t, root, branch)
	cleanupGitTest(t, wt, "-c", "protocol.file.allow=always", "submodule", "update", "--init", "-q")
	if err := os.WriteFile(filepath.Join(wt, branch+".txt"), []byte("work\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cleanupGitTest(t, wt, "add", ".")
	cleanupGitTest(t, wt, "commit", "-qm", branch)
	cleanupGitTest(t, root, "merge", "-q", "--no-ff", "-m", "merge "+branch, branch)
	return wt
}

// TestCleanupRemovesMergedWorktreeWithCleanSubmodule covers ROB-5 T2(a) and
// S2: git refuses a plain `worktree remove` of a checkout that holds
// submodules, so the proven-clean worktree is removed with --force and its
// `.git/worktrees/<name>` (including modules/) does not survive.
func TestCleanupRemovesMergedWorktreeWithCleanSubmodule(t *testing.T) {
	root := makeCleanupRepoWithSubmodule(t)
	wt := mergedSubmoduleWorktree(t, root, "feat-sub")

	failingGhOnPath(t)
	var stdout, stderr bytes.Buffer
	dry := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", true, nil)
	if code := runCleanup(root, dry, &stdout, &stderr); code != 0 {
		t.Fatalf("dry run exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "would remove feat-sub") {
		t.Fatalf("merged clean submodule worktree not eligible: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	live := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil)
	code := runCleanup(root, live, &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), "removed feat-sub") {
		t.Fatalf("removal exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatalf("worktree survived removal: %v", err)
	}
	if got := cleanupGitTest(t, root, "branch", "--format=%(refname:short)", "--list", "feat-sub"); got != "" {
		t.Fatalf("branch survived removal: %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, ".git", "worktrees", "feat-sub")); !os.IsNotExist(err) {
		t.Fatalf(".git/worktrees/feat-sub (with its modules/) survived removal: %v", err)
	}
}

// TestCleanupPreservesMergedWorktreeWithUnintegratedSubmoduleWork covers ROB-5
// T2(a) negatives: a submodule whose work exists only in that checkout keeps the
// whole candidate as `dirty`, and every file and commit survives.
func TestCleanupPreservesMergedWorktreeWithUnintegratedSubmoduleWork(t *testing.T) {
	cases := map[string]func(t *testing.T, sub string){
		"untracked file": func(t *testing.T, sub string) {
			if err := os.WriteFile(filepath.Join(sub, "scratch.txt"), []byte("keep\n"), 0600); err != nil {
				t.Fatal(err)
			}
		},
		"modified tracked file": func(t *testing.T, sub string) {
			if err := os.WriteFile(filepath.Join(sub, "README.md"), []byte("edited\n"), 0600); err != nil {
				t.Fatal(err)
			}
		},
		"unpushed commit on detached HEAD": func(t *testing.T, sub string) {
			cleanupGitTest(t, sub, "commit", "-q", "--allow-empty", "-m", "local only")
		},
		// HEAD sits on a pushed commit, so `git status` in the superproject shows
		// nothing; only the local branch proves the work is unpushed.
		"unpushed local branch with detached HEAD on a pushed commit": func(t *testing.T, sub string) {
			sha := cleanupGitTest(t, sub, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "wip")
			cleanupGitTest(t, sub, "update-ref", "refs/heads/wip", sha)
		},
		"stash entry": func(t *testing.T, sub string) {
			sha := cleanupGitTest(t, sub, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "stash")
			cleanupGitTest(t, sub, "update-ref", "refs/stash", sha)
		},
	}
	for name, dirty := range cases {
		t.Run(name, func(t *testing.T) {
			root := makeCleanupRepoWithSubmodule(t)
			wt := mergedSubmoduleWorktree(t, root, "feat-sub")
			sub := filepath.Join(wt, "apps", "api")
			dirty(t, sub)

			failingGhOnPath(t)
			var stdout, stderr bytes.Buffer
			cfg := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil)
			code := runCleanup(root, cfg, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("cleanup exit=%d stderr=%s", code, stderr.String())
			}
			if !strings.Contains(stdout.String(), "skipped feat-sub (dirty)") {
				t.Fatalf("submodule work was not preserved as dirty: %q", stdout.String())
			}
			assertCleanupPreserved(t, root, wt, "feat-sub")
			if _, err := os.Stat(filepath.Join(sub, ".git")); err != nil {
				t.Fatalf("submodule checkout was removed: %v", err)
			}
		})
	}
}

// TestCleanupSkipsBaseSyncForDetachedSubmodule covers ROB-5 T2(b): the final
// base sync of a detached-HEAD submodule pass is skipped with a status line
// instead of failing the whole run.
func TestCleanupSkipsBaseSyncForDetachedSubmodule(t *testing.T) {
	root := makeCleanupRepoWithSubmodule(t)
	sub := filepath.Join(root, "apps", "api")
	cleanupGitTest(t, sub, "update-ref", "--no-deref", "HEAD", cleanupGitTest(t, sub, "rev-parse", "HEAD"))

	failingGhOnPath(t)
	var stdout, stderr bytes.Buffer
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "monorepo-submodules", false, nil)
	if code := runCleanup(root, cfg, &stdout, &stderr); code != 0 {
		t.Fatalf("detached submodule failed the run: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "skipped base sync main (detached HEAD)") {
		t.Fatalf("detached submodule base sync not reported as skipped: %q", stdout.String())
	}
}

// TestCleanupBaseSyncStillRefusesOtherCheckedOutBranch is the negative for
// ROB-5 T2(b): a submodule checked out on a different branch still errors.
func TestCleanupBaseSyncStillRefusesOtherCheckedOutBranch(t *testing.T) {
	root := makeCleanupRepoWithSubmodule(t)
	sub := filepath.Join(root, "apps", "api")
	cleanupGitTest(t, sub, "branch", "other")
	cleanupGitTest(t, sub, "symbolic-ref", "HEAD", "refs/heads/other")

	failingGhOnPath(t)
	var stdout, stderr bytes.Buffer
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "monorepo-submodules", false, nil)
	if code := runCleanup(root, cfg, &stdout, &stderr); code != 2 {
		t.Fatalf("other checked-out branch exit=%d, want 2; stdout=%q", code, stdout.String())
	}
	if !strings.Contains(stderr.String(), `base branch "main" is not checked out`) {
		t.Fatalf("missing refusal for other checked-out branch: %q", stderr.String())
	}
}

// failingGhOnPath shadows gh with a stub that always fails, so provider evidence
// is absent. Unlike hideGhFromPath it keeps PATH intact: `git submodule` is a
// shell script and needs sh, sed and basename on PATH.
func failingGhOnPath(t *testing.T) {
	t.Helper()
	installFakeGh(t, "exit 1")
}
