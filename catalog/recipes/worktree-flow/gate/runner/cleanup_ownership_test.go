package runner

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Ownership tests: cleanup may only destroy work done in this clone's worktrees that
// the base already has. Every test uses a real local bare remote.

func ownershipRepo(t *testing.T) (root, remote string) {
	t.Helper()
	hideGhFromPath(t)
	root = makeCleanupRepo(t)
	commitCleanupFile(t, root, ".gitignore", "ai-specs.env\nai-specs/\n.worktrees/\n", "ignore")
	remote = filepath.Join(t.TempDir(), "origin.git")
	cleanupGitTest(t, root, "init", "-q", "--bare", "-b", "main", remote)
	cleanupGitTest(t, root, "remote", "add", "origin", remote)
	cleanupGitTest(t, root, "push", "-q", "-u", "origin", "main")
	return root, remote
}

// ownedWorktree is a worktree-flow branch with its own published commit.
func ownedWorktree(t *testing.T, root, branch string) string {
	t.Helper()
	wt := addCleanupWorktree(t, root, branch)
	commitCleanupFile(t, wt, filepath.Base(branch)+".txt", branch+"\n", branch)
	cleanupGitTest(t, wt, "push", "-q", "-u", "origin", branch)
	return wt
}

// publishedBranch is a branch with its own published commit and no worktree.
func publishedBranch(t *testing.T, root, branch string) {
	t.Helper()
	cleanupGitTest(t, root, "checkout", "-q", "-b", branch)
	commitCleanupFile(t, root, filepath.Base(branch)+".txt", branch+"\n", branch)
	cleanupGitTest(t, root, "push", "-q", "-u", "origin", branch)
	cleanupGitTest(t, root, "checkout", "-q", "main")
}

func mergeAndPush(t *testing.T, root, branch string) {
	t.Helper()
	cleanupGitTest(t, root, "merge", "-q", "--no-ff", "-m", "merge "+branch, branch)
	cleanupGitTest(t, root, "push", "-q", "origin", "main")
}

// colleague commits on branch from another clone and pushes it.
func colleague(t *testing.T, remote, branch, file string) string {
	t.Helper()
	other := filepath.Join(t.TempDir(), "other")
	cleanupGitTest(t, filepath.Dir(other), "clone", "-q", remote, other)
	cleanupGitTest(t, other, "checkout", "-q", branch)
	commitCleanupFile(t, other, file, "theirs\n", "theirs "+file)
	cleanupGitTest(t, other, "push", "-q", "origin", branch)
	return cleanupGitTest(t, other, "rev-parse", "HEAD")
}

func runOwnershipCleanup(t *testing.T, root string, dryRun bool) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", dryRun, nil)
	code := runCleanup(root, cfg, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func cleanupOK(t *testing.T, root string) string {
	t.Helper()
	code, stdout, stderr := runOwnershipCleanup(t, root, false)
	if code != 0 {
		t.Fatalf("cleanup exit=%d stderr=%q stdout=%q", code, stderr, stdout)
	}
	return stdout
}

func remoteTip(t *testing.T, remote, branch string) string {
	t.Helper()
	return cleanupGitTest(t, remote, "for-each-ref", "--format=%(objectname)", "refs/heads/"+branch)
}

func hasLocalBranch(t *testing.T, root, branch string) bool {
	t.Helper()
	return cleanupGitTest(t, root, "for-each-ref", "--format=%(objectname)", "refs/heads/"+branch) != ""
}

func wantOutput(t *testing.T, out, want string) {
	t.Helper()
	if !strings.Contains(out, want) {
		t.Errorf("output lacks %q:\n%s", want, out)
	}
}

func wantGone(t *testing.T, root, remote, wt, branch string) {
	t.Helper()
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Errorf("worktree %s survived: %v", branch, err)
	}
	if hasLocalBranch(t, root, branch) {
		t.Errorf("local branch %s survived", branch)
	}
	if got := remoteTip(t, remote, branch); got != "" {
		t.Errorf("remote branch %s survived at %s", branch, got)
	}
}

func TestCleanupKeepsAnotherPersonsCommitsOnABranchWithoutWorktree(t *testing.T) {
	root, remote := ownershipRepo(t)
	publishedBranch(t, root, "release/2.0")
	mergeAndPush(t, root, "release/2.0")
	theirs := colleague(t, remote, "release/2.0", "hotfix.txt")

	cleanupOK(t, root)
	if got := remoteTip(t, remote, "release/2.0"); got != theirs {
		t.Fatalf("remote tip = %q, want the colleague's %s", got, theirs)
	}
}

func TestCleanupKeepsAnotherPersonsCommitsOnAWorktreeBranch(t *testing.T) {
	root, remote := ownershipRepo(t)
	wt := ownedWorktree(t, root, "feat-shared")
	mergeAndPush(t, root, "feat-shared")
	theirs := colleague(t, remote, "feat-shared", "hotfix.txt")

	out := cleanupOK(t, root)
	if got := remoteTip(t, remote, "feat-shared"); got != theirs {
		t.Fatalf("remote tip = %q, want the colleague's %s", got, theirs)
	}
	wantOutput(t, out, "kept origin/feat-shared and local feat-shared (remote tip is not the commit that was checked)")
	if !hasLocalBranch(t, root, "feat-shared") {
		t.Error("the local branch is the retry handle and must survive")
	}
	if strings.Contains(out, "removed feat-shared") {
		t.Errorf("a kept branch was reported removed: %s", out)
	}
	if strings.Count(out, "kept origin/feat-shared") != 1 {
		t.Errorf("the branch was graded twice in one pass: %s", out)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Errorf("merged worktree survived: %v", err)
	}
}

func TestCleanupNeverDeletesBranchesThatHadNoWorktree(t *testing.T) {
	root, remote := ownershipRepo(t)
	publishedBranch(t, root, "release/1.0")
	mergeAndPush(t, root, "release/1.0")
	cleanupGitTest(t, root, "checkout", "-q", "-b", "my-idea")
	commitCleanupFile(t, root, "idea.txt", "idea\n", "idea")
	cleanupGitTest(t, root, "checkout", "-q", "main")
	mergeAndPush(t, root, "my-idea")
	published := remoteTip(t, remote, "release/1.0")

	for _, dryRun := range []bool{true, false} {
		code, out, stderr := runOwnershipCleanup(t, root, dryRun)
		if code != 0 {
			t.Fatalf("dryRun=%v exit=%d stderr=%q", dryRun, code, stderr)
		}
		if strings.Contains(out, "would remove") || strings.Contains(out, "removed ") {
			t.Errorf("dryRun=%v offered a branch for deletion: %s", dryRun, out)
		}
		wantOutput(t, out, "kept merged branches without a worktree under .worktrees: ")
	}
	if got := remoteTip(t, remote, "release/1.0"); got != published {
		t.Errorf("origin/release/1.0 = %q, want %s", got, published)
	}
	for _, branch := range []string{"release/1.0", "my-idea"} {
		if !hasLocalBranch(t, root, branch) {
			t.Errorf("local branch %s was deleted", branch)
		}
	}
}

func TestCleanupKeepsRemoteUntilTheBaseIsPublished(t *testing.T) {
	root, remote := ownershipRepo(t)
	wt := ownedWorktree(t, root, "feat-local-merge")
	tip := remoteTip(t, remote, "feat-local-merge")
	cleanupGitTest(t, root, "merge", "-q", "--no-ff", "-m", "merge", "feat-local-merge")

	out := cleanupOK(t, root)
	if got := remoteTip(t, remote, "feat-local-merge"); got != tip {
		t.Fatalf("remote tip = %q, want %s: the base was never pushed", got, tip)
	}
	wantOutput(t, out, "kept origin/feat-local-merge and local feat-local-merge (not integrated in origin/main yet)")
	if !hasLocalBranch(t, root, "feat-local-merge") {
		t.Fatal("local branch must survive for the retry")
	}

	cleanupGitTest(t, root, "push", "-q", "origin", "main")
	out = cleanupOK(t, root)
	wantOutput(t, out, "removed feat-local-merge")
	wantGone(t, root, remote, wt, "feat-local-merge")
}

func TestCleanupKeepsRemoteWhenTheRemoteBaseIsNotFetched(t *testing.T) {
	root, remote := ownershipRepo(t)
	wt := ownedWorktree(t, root, "feat-behind")
	mergeAndPush(t, root, "feat-behind")
	colleague(t, remote, "main", "later.txt")

	out := cleanupOK(t, root)
	wantOutput(t, out, "kept origin/feat-behind and local feat-behind (origin/main has commits not fetched here)")
	if remoteTip(t, remote, "feat-behind") == "" {
		t.Fatal("remote branch was deleted on an unverifiable base")
	}
	// The pass ends by syncing the base, so the next one can decide.
	cleanupOK(t, root)
	wantGone(t, root, remote, wt, "feat-behind")
}

func TestCleanupPreservesAFreshWorktree(t *testing.T) {
	root, _ := ownershipRepo(t)
	wt := addCleanupWorktree(t, root, "agent")
	env := filepath.Join(wt, "ai-specs.env")
	if err := os.WriteFile(env, []byte("TOKEN=invented\n"), 0600); err != nil {
		t.Fatal(err)
	}
	commitCleanupFile(t, root, "other.txt", "other\n", "base moves on")
	cleanupGitTest(t, root, "push", "-q", "origin", "main")

	out := cleanupOK(t, root)
	wantOutput(t, out, "skipped agent (no commits of its own)")
	if _, err := os.Stat(env); err != nil {
		t.Fatalf("the fresh worktree and its ignored file are gone: %v", err)
	}
}

func TestCleanupPreservesAFreshWorktreeCutFromAMergedBranch(t *testing.T) {
	root, _ := ownershipRepo(t)
	publishedBranch(t, root, "feat-parent")
	wt := filepath.Join(root, ".worktrees", "child")
	cleanupGitTest(t, root, "worktree", "add", "-q", "-b", "child", wt, "feat-parent")
	mergeAndPush(t, root, "feat-parent")

	out := cleanupOK(t, root)
	wantOutput(t, out, "skipped child (no commits of its own)")
	if _, err := os.Stat(wt); err != nil {
		t.Fatalf("child worktree was removed: %v", err)
	}
}

func TestCleanupPreservesAFastForwardedFreshWorktree(t *testing.T) {
	root, _ := ownershipRepo(t)
	wt := addCleanupWorktree(t, root, "catching-up")
	commitCleanupFile(t, root, "other.txt", "other\n", "base moves on")
	cleanupGitTest(t, wt, "merge", "-q", "--ff-only", "main")
	cleanupGitTest(t, root, "push", "-q", "origin", "main")

	out := cleanupOK(t, root)
	wantOutput(t, out, "skipped catching-up (no commits of its own)")
	if _, err := os.Stat(wt); err != nil {
		t.Fatalf("worktree was removed: %v", err)
	}
}

// A merged branch goes whoever created it.
func TestCleanupDeletesAMergedBranchSomeoneElseCreated(t *testing.T) {
	root, remote := ownershipRepo(t)
	other := filepath.Join(t.TempDir(), "other")
	cleanupGitTest(t, root, "clone", "-q", remote, other)
	cleanupGitTest(t, other, "checkout", "-q", "-b", "theirs")
	commitCleanupFile(t, other, "theirs.txt", "theirs\n", "theirs")
	cleanupGitTest(t, other, "push", "-q", "origin", "theirs")
	cleanupGitTest(t, root, "fetch", "-q", "origin")
	wt := filepath.Join(root, ".worktrees", "theirs")
	cleanupGitTest(t, root, "worktree", "add", "-q", "-b", "theirs", wt, "origin/theirs")
	commitCleanupFile(t, wt, "mine.txt", "mine\n", "mine on top")
	cleanupGitTest(t, wt, "push", "-q", "origin", "theirs")
	mergeAndPush(t, root, "theirs")

	cleanupOK(t, root)
	wantGone(t, root, remote, wt, "theirs")
}

// squashAndPush integrates branch as a hosting provider's squash merge does.
func squashAndPush(t *testing.T, root, branch string) {
	t.Helper()
	cleanupGitTest(t, root, "merge", "-q", "--squash", branch)
	cleanupGitTest(t, root, "commit", "-qm", branch+" (#1)")
	cleanupGitTest(t, root, "push", "-q", "origin", "main")
}

// Someone else's later commit on the branch: the remote tip goes once the remote
// base has that very commit, and stays until then.
func TestCleanupDeletesTheRemoteTipTheBaseContains(t *testing.T) {
	root, remote := ownershipRepo(t)
	wt := ownedWorktree(t, root, "feat-pair")
	mergeAndPush(t, root, "feat-pair")
	theirs := colleague(t, remote, "feat-pair", "hotfix.txt")
	cleanupGitTest(t, root, "fetch", "-q", "origin")

	out := cleanupOK(t, root)
	wantOutput(t, out, "kept origin/feat-pair and local feat-pair (remote tip is not the commit that was checked)")
	if got := remoteTip(t, remote, "feat-pair"); got != theirs {
		t.Fatalf("remote tip = %q, want the colleague's %s", got, theirs)
	}

	host := filepath.Join(t.TempDir(), "host")
	cleanupGitTest(t, root, "clone", "-q", remote, host)
	cleanupGitTest(t, host, "merge", "-q", "--no-ff", "--no-edit", "origin/feat-pair")
	cleanupGitTest(t, host, "push", "-q", "origin", "main")
	cleanupGitTest(t, root, "pull", "-q", "--ff-only", "origin", "main")
	cleanupOK(t, root)
	wantGone(t, root, remote, wt, "feat-pair")
}

// After a squash the base has the content and not the commits, and comparing content
// cannot see a commit that only takes work back. Someone else's push then keeps the
// branch, fetched or already pulled into the worktree.
func TestCleanupKeepsAColleaguesCommitThatUndoesSquashedWork(t *testing.T) {
	for name, undo := range map[string]func(t *testing.T, clone string){
		"removes an added file": func(t *testing.T, clone string) {
			cleanupGitTest(t, clone, "rm", "-q", "extra.txt")
			cleanupGitTest(t, clone, "commit", "-qm", "drop extra")
		},
		"restores an edited file": func(t *testing.T, clone string) {
			cleanupGitTest(t, clone, "checkout", "-q", "origin/main~1", "--", "base.txt")
			cleanupGitTest(t, clone, "commit", "-qm", "restore base")
		},
		"undoes its own change": func(t *testing.T, clone string) {
			commitCleanupFile(t, clone, "try.txt", "try\n", "try")
			cleanupGitTest(t, clone, "revert", "--no-edit", "HEAD")
		},
	} {
		for _, pulled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, pulled=%v", name, pulled), func(t *testing.T) {
				root, remote := ownershipRepo(t)
				commitCleanupFile(t, root, "base.txt", "one\n", "base")
				cleanupGitTest(t, root, "push", "-q", "origin", "main")
				wt := ownedWorktree(t, root, "feat")
				commitCleanupFile(t, wt, "extra.txt", "extra\n", "extra")
				commitCleanupFile(t, wt, "base.txt", "two\n", "edit base")
				cleanupGitTest(t, wt, "push", "-q", "origin", "feat")
				squashAndPush(t, root, "feat")

				clone := filepath.Join(t.TempDir(), "clone")
				cleanupGitTest(t, root, "clone", "-q", "-b", "feat", remote, clone)
				undo(t, clone)
				cleanupGitTest(t, clone, "push", "-q", "origin", "feat")
				theirs := remoteTip(t, remote, "feat")
				cleanupGitTest(t, root, "fetch", "-q", "origin")
				if pulled {
					cleanupGitTest(t, wt, "merge", "-q", "--ff-only", "origin/feat")
				}

				out := cleanupOK(t, root)
				if got := remoteTip(t, remote, "feat"); got != theirs {
					t.Fatalf("remote tip = %q, want the colleague's %s\n%s", got, theirs, out)
				}
			})
		}
	}
}

func TestCleanupMatchesRemoteRefNamesExactly(t *testing.T) {
	root, remote := ownershipRepo(t)
	wt := addCleanupWorktree(t, root, "topic")
	commitCleanupFile(t, wt, "topic.txt", "topic\n", "topic")
	cleanupGitTest(t, root, "merge", "-q", "--no-ff", "-m", "merge", "topic")
	cleanupGitTest(t, root, "push", "-q", "origin", "main", "main:refs/heads/foo/topic")
	namesake := remoteTip(t, remote, "foo/topic")

	out := cleanupOK(t, root)
	wantOutput(t, out, "remote origin/topic already absent")
	wantGone(t, root, remote, wt, "topic")
	if got := remoteTip(t, remote, "foo/topic"); got != namesake {
		t.Fatalf("origin/foo/topic = %q, want %s", got, namesake)
	}
}

func TestBaseSyncMatchesRemoteRefNamesExactly(t *testing.T) {
	root, remote := ownershipRepo(t)
	cleanupGitTest(t, root, "push", "-q", "origin", "main:refs/heads/foo/main")
	cleanupGitTest(t, remote, "symbolic-ref", "HEAD", "refs/heads/foo/main")
	cleanupGitTest(t, root, "push", "-q", "origin", "--delete", "main")

	out := cleanupOK(t, root)
	wantOutput(t, out, "skipped base sync main (remote ref absent)")
}

func TestCleanupLeaseRefusesAPushMadeAfterTheVerdict(t *testing.T) {
	root, remote := ownershipRepo(t)
	ownedWorktree(t, root, "feat-race")
	mergeAndPush(t, root, "feat-race")
	tip := remoteTip(t, remote, "feat-race")
	racer := cleanupGitTest(t, remote, "commit-tree", tip+"^{tree}", "-p", tip, "-m", "racer")

	// A git that moves the remote ref the instant before the deleting push.
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	wrapper := "#!/bin/sh\nfor a in \"$@\"; do case \"$a\" in :refs/heads/feat-race|--delete)\n" +
		"'" + realGit + "' -C '" + remote + "' update-ref refs/heads/feat-race " + racer + ";; esac; done\n" +
		"exec '" + realGit + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	code, out, _ := runOwnershipCleanup(t, root, false)
	if got := remoteTip(t, remote, "feat-race"); got != racer {
		t.Fatalf("remote tip = %q, want the concurrent push %s\n%s", got, racer, out)
	}
	if code == 0 {
		t.Errorf("a refused deletion exited 0: %s", out)
	}
	if !hasLocalBranch(t, root, "feat-race") {
		t.Error("local branch must survive a refused deletion")
	}
}

func TestCleanupDeletesAfterASquashOrAMergeOnTheRemote(t *testing.T) {
	for _, flow := range []string{"--squash", "--no-ff"} {
		t.Run(flow, func(t *testing.T) {
			root, remote := ownershipRepo(t)
			wt := ownedWorktree(t, root, "feat-pr")
			other := filepath.Join(t.TempDir(), "host")
			cleanupGitTest(t, root, "clone", "-q", remote, other)
			cleanupGitTest(t, other, "merge", "-q", flow, "--no-edit", "origin/feat-pr")
			if flow == "--squash" {
				cleanupGitTest(t, other, "commit", "-qm", "feat-pr (#1)")
			}
			cleanupGitTest(t, other, "push", "-q", "origin", "main")
			cleanupGitTest(t, root, "pull", "-q", "--ff-only", "origin", "main")

			out := cleanupOK(t, root)
			wantOutput(t, out, "verified remote origin/feat-pr absent")
			wantOutput(t, out, "removed feat-pr")
			wantGone(t, root, remote, wt, "feat-pr")
		})
	}
}

func TestBranchHasOwnCommits(t *testing.T) {
	root, _ := ownershipRepo(t)
	start := cleanupGitTest(t, root, "rev-parse", "HEAD")
	commitCleanupFile(t, root, "base.txt", "base\n", "base moves on")
	cleanupGitTest(t, root, "checkout", "-q", "-b", "source", start)
	commitCleanupFile(t, root, "source.txt", "source\n", "source")
	source := cleanupGitTest(t, root, "rev-parse", "HEAD")
	patch := filepath.Join(t.TempDir(), "p")
	if err := os.WriteFile(patch, []byte(cleanupGitTest(t, root, "format-patch", "-1", "--stdout")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	commit := func(name string) { commitCleanupFile(t, root, name+".txt", name+"\n", name) }
	for _, tc := range []struct {
		name, from string
		do         func()
		want       bool
	}{
		{"created", "main", func() {}, false},
		{"commit", "main", func() { commit("commit") }, true},
		{"amend", "main", func() { commit("amend"); cleanupGitTest(t, root, "commit", "-q", "--amend", "-m", "again") }, true},
		{"merge-commit", start, func() { commit("mc"); cleanupGitTest(t, root, "merge", "-q", "--no-edit", "main") }, true},
		{"fast-forward", start, func() { cleanupGitTest(t, root, "merge", "-q", "--ff-only", "main") }, false},
		{"pull", start, func() { cleanupGitTest(t, root, "pull", "-q", ".", "main") }, false},
		{"pull-merge", start, func() { commit("pm"); cleanupGitTest(t, root, "pull", "-q", "--no-rebase", "--no-edit", ".", "main") }, true},
		{"pull-rebase", start, func() { commit("pr"); cleanupGitTest(t, root, "pull", "-q", "--rebase", ".", "main") }, true},
		{"pull-rebase-nothing", start, func() { cleanupGitTest(t, root, "pull", "-q", "--rebase", ".", "main") }, false},
		{"reset", "main", func() { cleanupGitTest(t, root, "reset", "-q", "--hard", source) }, false},
		{"cherry-pick", "main", func() { cleanupGitTest(t, root, "cherry-pick", source) }, true},
		{"wip-dropped", "main", func() { commit("keep"); commit("wip"); cleanupGitTest(t, root, "reset", "-q", "--hard", "HEAD~1") }, true},
		{"amend-undone", "main", func() {
			commit("first")
			cleanupGitTest(t, root, "commit", "-q", "--amend", "-m", "worse")
			cleanupGitTest(t, root, "reset", "-q", "--hard", "HEAD@{1}")
		}, true},
		{"cherry-pick-ff", start, func() { cleanupGitTest(t, root, "cherry-pick", "--ff", source) }, false},
		{"renamed", "main", func() {
			commit("renamed")
			cleanupGitTest(t, root, "branch", "-m", "own-renamed", "tmp-renamed")
			cleanupGitTest(t, root, "branch", "-m", "tmp-renamed", "own-renamed")
		}, true},
		{"revert", "main", func() { cleanupGitTest(t, root, "revert", "--no-edit", "HEAD") }, true},
		{"am", "main", func() { cleanupGitTest(t, root, "am", "-q", patch) }, true},
		{"rebase", start, func() { commit("rebase"); cleanupGitTest(t, root, "rebase", "-q", "main") }, true},
		{"rebase-apply", start, func() { commit("apply"); cleanupGitTest(t, root, "rebase", "-q", "--apply", "main") }, true},
		{"rebase-i", start, func() {
			commit("interactive")
			cleanupGitTest(t, root, "-c", "sequence.editor=:", "rebase", "-q", "-i", "main")
		}, true},
		{"rebase-nothing", start, func() { cleanupGitTest(t, root, "rebase", "-q", "main") }, false},
		{"reset-after-commit", "main", func() { commit("dropped"); cleanupGitTest(t, root, "reset", "-q", "--hard", "HEAD~1") }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			branch := "own-" + tc.name
			cleanupGitTest(t, root, "checkout", "-q", "-b", branch, tc.from)
			tc.do()
			sha := cleanupGitTest(t, root, "rev-parse", "HEAD")
			if got := branchHasOwnCommits(root, branch, sha); got != tc.want {
				t.Errorf("branchHasOwnCommits = %v, want %v:\n%s", got, tc.want,
					cleanupGitTest(t, root, "reflog", "show", "--format=%H %gs", branch, "--"))
			}
		})
	}
	t.Run("expired reflog", func(t *testing.T) {
		cleanupGitTest(t, root, "reflog", "expire", "--expire=all", "refs/heads/own-commit")
		sha := cleanupGitTest(t, root, "rev-parse", "own-commit")
		if branchHasOwnCommits(root, "own-commit", sha) {
			t.Error("an expired reflog proves nothing")
		}
	})
}

func TestCleanupPreservesEverythingWhenTheMarkerCannotBeWritten(t *testing.T) {
	root, remote := ownershipRepo(t)
	wt := ownedWorktree(t, root, "feat-locked")
	mergeAndPush(t, root, "feat-locked")
	if err := os.WriteFile(filepath.Join(root, ".git", "config.lock"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runOwnershipCleanup(t, root, false)
	if code == 0 {
		t.Errorf("exit 0 after a failed marker: %s", out)
	}
	wantOutput(t, out, "failed feat-locked")
	if _, err := os.Stat(wt); err != nil {
		t.Errorf("worktree removed: %v", err)
	}
	if !hasLocalBranch(t, root, "feat-locked") || remoteTip(t, remote, "feat-locked") == "" {
		t.Error("a branch was deleted")
	}
}

func TestLocalBranchThatMovedIsPreserved(t *testing.T) {
	root, _ := ownershipRepo(t)
	cleanupGitTest(t, root, "checkout", "-q", "-b", "moved")
	commitCleanupFile(t, root, "a.txt", "a\n", "a")
	checked := cleanupGitTest(t, root, "rev-parse", "HEAD")
	commitCleanupFile(t, root, "b.txt", "b\n", "b")
	cleanupGitTest(t, root, "checkout", "-q", "main")
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil)
	err := removeLocalBranchCleanup(root, worktreeRecord{branch: "moved", sha: checked}, cfg, &bytes.Buffer{})
	if err == nil || !hasLocalBranch(t, root, "moved") {
		t.Fatalf("a moved branch was deleted: err=%v", err)
	}
}

func TestCleanupManifestRouteHonoursAutoRemoveMerged(t *testing.T) {
	const manifest = "[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\nauto_remove_merged = "
	for _, tc := range []struct {
		value string
		code  int
		line  string
	}{
		{"false", 0, "worktree-cleanup: auto_remove_merged = false; nothing was removed."},
		{"\"no\"", 2, "auto_remove_merged"},
	} {
		t.Run(tc.value, func(t *testing.T) {
			root, remote := ownershipRepo(t)
			wt := ownedWorktree(t, root, "feat-kept")
			mergeAndPush(t, root, "feat-kept")
			writeCleanupManifest(t, root, manifest+tc.value+"\n")
			for _, dryRun := range []bool{true, false} {
				code, stdout, stderr := runOwnershipCleanup(t, root, dryRun)
				if code != tc.code || stdout != "" || !strings.Contains(stderr, tc.line) {
					t.Errorf("dryRun=%v exit=%d stdout=%q stderr=%q", dryRun, code, stdout, stderr)
				}
			}
			if _, err := os.Stat(wt); err != nil {
				t.Errorf("worktree removed: %v", err)
			}
			if !hasLocalBranch(t, root, "feat-kept") || remoteTip(t, remote, "feat-kept") == "" {
				t.Error("a branch was deleted")
			}
		})
	}
}

// A worktree created from inside another one is invisible to its status when
// .worktrees/ is ignored, so removing the outer one would take it along.
func TestCleanupKeepsAWorktreeThatContainsAnother(t *testing.T) {
	root, _ := ownershipRepo(t)
	outer := ownedWorktree(t, root, "outer")
	inner := filepath.Join(outer, ".worktrees", "inner")
	cleanupGitTest(t, outer, "worktree", "add", "-q", "-b", "inner", inner)
	draft := filepath.Join(inner, "draft.txt")
	if err := os.WriteFile(draft, []byte("unsaved\n"), 0600); err != nil {
		t.Fatal(err)
	}
	mergeAndPush(t, root, "outer")

	out := cleanupOK(t, root)
	wantOutput(t, out, "skipped outer (contains the worktree .worktrees/inner)")
	if _, err := os.Stat(draft); err != nil {
		t.Fatalf("the inner worktree's work is gone: %v", err)
	}
}

// Reusing a merged name leaves the old commit entry on top of the branch reflog.
func TestCleanupPreservesAFreshWorktreeThatReusesAMergedBranch(t *testing.T) {
	root, _ := ownershipRepo(t)
	publishedBranch(t, root, "again")
	cleanupGitTest(t, root, "merge", "-q", "--ff-only", "again")
	cleanupGitTest(t, root, "push", "-q", "origin", "main")
	wt := filepath.Join(root, ".worktrees", "again")
	cleanupGitTest(t, root, "worktree", "add", "-q", "-B", "again", wt, "main")

	out := cleanupOK(t, root)
	wantOutput(t, out, "skipped again (no commits of its own)")
	if _, err := os.Stat(wt); err != nil {
		t.Fatalf("the fresh worktree was removed: %v", err)
	}
}

func TestCleanupChecksTheBaseOfTheBranchsOwnRemote(t *testing.T) {
	root, _ := ownershipRepo(t)
	upstream := filepath.Join(t.TempDir(), "upstream.git")
	cleanupGitTest(t, root, "init", "-q", "--bare", "-b", "main", upstream)
	cleanupGitTest(t, root, "remote", "add", "upstream", upstream)
	cleanupGitTest(t, root, "push", "-q", "upstream", "main")
	wt := addCleanupWorktree(t, root, "shared")
	commitCleanupFile(t, wt, "shared.txt", "shared\n", "shared")
	cleanupGitTest(t, wt, "push", "-q", "-u", "upstream", "shared")
	mergeAndPush(t, root, "shared")

	out := cleanupOK(t, root)
	wantOutput(t, out, "kept upstream/shared and local shared (not integrated in upstream/main yet)")
	if remoteTip(t, upstream, "shared") == "" {
		t.Fatal("upstream/shared was deleted although upstream/main lacks it")
	}
}

func TestCleanupKeepsTheRemoteWhenItPushesElsewhere(t *testing.T) {
	for name, redirect := range map[string]func(t *testing.T, root, remote, other string){
		"second url": func(t *testing.T, root, _, other string) {
			cleanupGitTest(t, root, "remote", "set-url", "--add", "origin", other)
		},
		"pushurl": func(t *testing.T, root, _, other string) {
			cleanupGitTest(t, root, "remote", "set-url", "--push", "origin", other)
		},
		"pushInsteadOf": func(t *testing.T, root, remote, other string) {
			cleanupGitTest(t, root, "config", "url."+other+".pushInsteadOf", remote)
		},
	} {
		t.Run(name, func(t *testing.T) {
			root, remote := ownershipRepo(t)
			ownedWorktree(t, root, "feat-two")
			mergeAndPush(t, root, "feat-two")
			other := filepath.Join(t.TempDir(), "other.git")
			cleanupGitTest(t, root, "clone", "-q", "--bare", remote, other)
			redirect(t, root, remote, other)

			out := cleanupOK(t, root)
			wantOutput(t, out, "(origin does not push to the one URL it reads)")
			if remoteTip(t, remote, "feat-two") == "" || remoteTip(t, other, "feat-two") == "" {
				t.Fatal("a remote branch was deleted")
			}
		})
	}
}

// Git carries a branch's config section along on rename and copy.
func TestPendingCleanupDoesNotFollowARenameOrACopy(t *testing.T) {
	root, remote := ownershipRepo(t)
	wt := ownedWorktree(t, root, "feat-marked")
	tip := cleanupGitTest(t, wt, "rev-parse", "HEAD")
	cleanupGitTest(t, root, "merge", "-q", "--no-ff", "-m", "merge", "feat-marked")
	out := cleanupOK(t, root)
	wantOutput(t, out, "removed worktree feat-marked")
	wantOutput(t, out, "kept origin/feat-marked and local feat-marked")

	cleanupGitTest(t, root, "branch", "-c", "feat-marked", "copy")
	cleanupGitTest(t, root, "branch", "-m", "feat-marked", "keep/renamed")
	cleanupGitTest(t, root, "push", "-q", "origin", "main")
	cleanupOK(t, root)
	for _, branch := range []string{"copy", "keep/renamed"} {
		if !hasLocalBranch(t, root, branch) {
			t.Errorf("%s was deleted", branch)
		}
	}
	if got := remoteTip(t, remote, "feat-marked"); got != tip {
		t.Errorf("origin/feat-marked = %q, want %s", got, tip)
	}
}

func TestATagNamedLikeTheBaseIsNotMergeProof(t *testing.T) {
	root, _ := ownershipRepo(t)
	wt := addCleanupWorktree(t, root, "tagged")
	commitCleanupFile(t, wt, "tagged.txt", "tagged\n", "tagged")
	cleanupGitTest(t, root, "tag", "main", "tagged")

	// The final base sync refuses the ambiguous name, so only the grading matters.
	_, out, _ := runOwnershipCleanup(t, root, false)
	wantOutput(t, out, "skipped tagged (unmerged)")
	if !hasLocalBranch(t, root, "tagged") {
		t.Fatal("an unmerged branch was deleted")
	}
}

func TestARetryIgnoresATagNamedLikeTheBranch(t *testing.T) {
	root, remote := ownershipRepo(t)
	wt := ownedWorktree(t, root, "feat-tag")
	cleanupGitTest(t, root, "merge", "-q", "--no-ff", "-m", "merge", "feat-tag")
	cleanupOK(t, root)
	cleanupGitTest(t, root, "tag", "feat-tag", "main")
	cleanupGitTest(t, root, "push", "-q", "origin", "main")
	cleanupOK(t, root)
	wantGone(t, root, remote, wt, "feat-tag")
}

// The user turned removal off but has not run sync yet.
func TestCleanupPolicyRouteHonoursTheManifestToo(t *testing.T) {
	root, remote := ownershipRepo(t)
	wt := ownedWorktree(t, root, "feat-off")
	mergeAndPush(t, root, "feat-off")
	policy := CleanupPolicy{WorktreesDir: ".worktrees", IntegrationBranch: "main", Topology: "standalone", AutoRemoveMerged: true}
	for body, want := range map[string]int{"false": 0, "\"false\"": 0, "= broken": 2} {
		writeCleanupManifest(t, root, "[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\nauto_remove_merged = "+body+"\n")
		var stdout, stderr bytes.Buffer
		if code := RunCleanupFromPolicy(root, policy, false, nil, &stdout, &stderr); code != want || stdout.Len() != 0 {
			t.Errorf("%s: exit=%d stdout=%q stderr=%q", body, code, stdout.String(), stderr.String())
		}
		if _, err := os.Stat(wt); err != nil {
			t.Fatalf("%s: worktree removed: %v", body, err)
		}
	}
	if remoteTip(t, remote, "feat-off") == "" {
		t.Error("remote branch deleted")
	}
}

func TestCleanupRemovesAWorktreeWhoseLastCommitWasDropped(t *testing.T) {
	root, remote := ownershipRepo(t)
	wt := ownedWorktree(t, root, "feat-wip")
	commitCleanupFile(t, wt, "wip.txt", "wip\n", "wip")
	cleanupGitTest(t, wt, "reset", "-q", "--hard", "HEAD~1")
	mergeAndPush(t, root, "feat-wip")
	cleanupOK(t, root)
	wantGone(t, root, remote, wt, "feat-wip")
}

func TestCleanupKeepsTheLocalBranchWhenOnlyThePushURLHasIt(t *testing.T) {
	root, remote := ownershipRepo(t)
	other := filepath.Join(t.TempDir(), "other.git")
	cleanupGitTest(t, root, "clone", "-q", "--bare", remote, other)
	cleanupGitTest(t, root, "remote", "set-url", "--push", "origin", other)
	ownedWorktree(t, root, "feat-elsewhere")
	mergeAndPush(t, root, "feat-elsewhere")
	out := cleanupOK(t, root)
	wantOutput(t, out, "(origin does not push to the one URL it reads)")
	if !hasLocalBranch(t, root, "feat-elsewhere") || remoteTip(t, other, "feat-elsewhere") == "" {
		t.Fatal("a branch was deleted")
	}
}

func TestSameRepositoryURL(t *testing.T) {
	for _, tc := range []struct {
		read, push string
		want       bool
	}{
		{"https://github.com/o/r.git", "git@github.com:o/r.git", true},
		{"https://user:secret@github.com/o/r", "ssh://git@github.com/o/r.git/", true},
		{"/srv/r.git", "/srv/r.git", true},
		{"https://github.com/o/r.git", "git@github.com:fork/r.git", false},
		{"https://github.com/o/r.git", "git@gitlab.com:o/r.git", false},
		{"https://host/o/r.git", "ssh://git@host:2222/o/r.git", false},
		{"/srv/r.git", "/srv/other.git", false},
		{"/srv/r", "/srv/r.git", false},
		{"file:///srv/r", "file:///srv/r.git", false},
		{"https://github.com/o/r.git\nhttps://github.com/o/r.git", "https://github.com/o/r.git", false},
		{"", "", false},
	} {
		if got := sameRepositoryURL(tc.read, tc.push); got != tc.want {
			t.Errorf("sameRepositoryURL(%q, %q) = %v, want %v", tc.read, tc.push, got, tc.want)
		}
	}
}

// A worktree of a submodule is not in the superproject's worktree list. Inside the
// candidate its files would go; anywhere else its git dir would.
func TestCleanupKeepsAWorktreeThatHoldsASubmodulesWorktree(t *testing.T) {
	for name, make := range map[string]func(t *testing.T, root, wt string) string{
		"created from the main checkout's submodule, inside": func(t *testing.T, root, wt string) string {
			inner := filepath.Join(wt, ".worktrees", "lib-x")
			cleanupGitTest(t, filepath.Join(root, "apps", "api"), "worktree", "add", "-q", "-b", "lib-x", inner)
			return inner
		},
		"created from the candidate's submodule, outside": func(t *testing.T, root, wt string) string {
			outside := filepath.Join(root, ".worktrees", "lib-y")
			cleanupGitTest(t, filepath.Join(wt, "apps", "api"), "worktree", "add", "-q", "-b", "lib-y", outside)
			return outside
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := makeCleanupRepoWithSubmodule(t)
			commitCleanupFile(t, root, ".gitignore", ".worktrees/\n", "ignore")
			wt := mergedSubmoduleWorktree(t, root, "feat-sub")
			held := make(t, root, wt)
			if err := os.WriteFile(filepath.Join(held, "draft.txt"), []byte("unsaved\n"), 0600); err != nil {
				t.Fatal(err)
			}
			_, out, _ := runOwnershipCleanup(t, root, false)
			if _, err := os.Stat(filepath.Join(held, "draft.txt")); err != nil {
				t.Errorf("the submodule worktree's work is gone: %v\n%s", err, out)
			}
			if got := cleanupGitTest(t, held, "status", "--porcelain"); !strings.Contains(got, "draft.txt") {
				t.Errorf("the submodule worktree lost its repository: %q", got)
			}
		})
	}
}

// The new worktree starts behind and only catches up with the merged commit.
func TestCleanupPreservesAReusedBranchThatCaughtUp(t *testing.T) {
	for name, args := range map[string][]string{
		"fast-forward":   {"merge", "-q", "--ff-only", "main"},
		"pull":           {"pull", "-q", "--ff-only", ".", "main"},
		"rebase":         {"rebase", "-q", "main"},
		"rebase --apply": {"rebase", "-q", "--apply", "main"},
		"cherry-pick":    {"cherry-pick", "--ff", "main"},
	} {
		t.Run(name, func(t *testing.T) {
			root, _ := ownershipRepo(t)
			start := cleanupGitTest(t, root, "rev-parse", "HEAD")
			publishedBranch(t, root, "again")
			cleanupGitTest(t, root, "merge", "-q", "--ff-only", "again")
			cleanupGitTest(t, root, "push", "-q", "origin", "main")
			wt := filepath.Join(root, ".worktrees", "again")
			cleanupGitTest(t, root, "worktree", "add", "-q", "-B", "again", wt, start)
			cleanupGitTest(t, wt, args...)

			cleanupOK(t, root)
			if _, err := os.Stat(wt); err != nil {
				t.Fatalf("the fresh worktree was removed: %v\n%s", err, cleanupGitTest(t, root, "reflog", "show", "again", "--"))
			}
		})
	}
}
