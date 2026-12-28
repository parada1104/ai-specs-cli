package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBaseSyncDuringALocalMerge runs the cleanup where Git runs it: inside post-merge of a
// `git merge --no-ff`, when MERGE_HEAD still exists and a pull is refused.
func TestBaseSyncDuringALocalMerge(t *testing.T) {
	root, _ := ownershipRepo(t)
	wt := ownedWorktree(t, root, "feat-local-merge")
	probe := filepath.Join(root, ".git", "saw-merge-head")
	hook := "#!/bin/sh\ngit rev-parse --verify --quiet MERGE_HEAD >'" + probe + "'\n" +
		"GO_BASESYNC_ROOT='" + root + "' '" + os.Args[0] + "' -test.run='^TestBaseSyncHookProcess$' >'" + probe + ".out' 2>&1\n"
	if err := os.WriteFile(filepath.Join(root, ".git", "hooks", "post-merge"), []byte(hook), 0o700); err != nil {
		t.Fatal(err)
	}
	cleanupGitTest(t, root, "merge", "-q", "--no-ff", "-m", "merge", "feat-local-merge")

	if seen, _ := os.ReadFile(probe); len(bytes.TrimSpace(seen)) == 0 {
		t.Fatal("the hook ran without MERGE_HEAD, so this test proves nothing")
	}
	raw, err := os.ReadFile(probe + ".out")
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	if !strings.Contains(out, "cleanup exit=0") || !strings.Contains(out, "skipped base sync main (git has not concluded the merge yet") {
		t.Fatalf("cleanup in the hook = %s", out)
	}
	if strings.Contains(out, "failed") {
		t.Fatalf("a good merge reports a failure: %s", out)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatalf("the merged worktree was not removed: %v\n%s", err, out)
	}
}

// TestBaseSyncHookProcess is the cleanup process the hook above starts, not a test.
func TestBaseSyncHookProcess(t *testing.T) {
	root := os.Getenv("GO_BASESYNC_ROOT")
	if root == "" {
		t.Skip("runs only inside the post-merge hook of TestBaseSyncDuringALocalMerge")
	}
	var out bytes.Buffer
	code := runCleanup(root, newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil), &out, &out)
	os.Stdout.WriteString(out.String())
	if code == 0 {
		os.Stdout.WriteString("cleanup exit=0\n")
	}
}

// Any other pull failure still fails, and says what git said.
func TestBaseSyncFailureShowsWhatGitSaid(t *testing.T) {
	root, remote := ownershipRepo(t)
	tree := cleanupGitTest(t, root, "rev-parse", "HEAD^{tree}")
	theirs := cleanupGitTest(t, remote, "commit-tree", tree, "-p", cleanupGitTest(t, root, "rev-parse", "HEAD"), "-m", "theirs")
	cleanupGitTest(t, remote, "update-ref", "refs/heads/main", theirs)
	commitCleanupFile(t, root, "ours.txt", "ours\n", "ours")
	t.Setenv("LC_ALL", "C")

	var stdout, stderr bytes.Buffer
	code := runCleanup(root, newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil), &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "final base sync origin/main failed: exit status 128: ") ||
		!strings.Contains(stderr.String(), "Not possible to fast-forward") {
		t.Fatalf("diverged base = (%d, %q), want git's own reason", code, stderr.String())
	}
	if strings.Contains(stderr.String(), "hint:") {
		t.Fatalf("stderr = %q, want no git hints", stderr.String())
	}
}
