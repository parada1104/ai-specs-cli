package project

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func gitRun(t *testing.T, root string, args ...string) {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", root}, args...)...)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v (%s)", args, err, output)
	}
}

func gitOutput(t *testing.T, root string, args ...string) string {
	t.Helper()
	output, err := exec.Command("git", append([]string{"-C", root}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(output))
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// branchRepo is a repository on a branch cut from main, with files committed on main.
func branchRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	gitRun(t, root, "init", "-q", "-b", "main")
	gitRun(t, root, "config", "user.email", "test@example.invalid")
	gitRun(t, root, "config", "user.name", "test")
	writeFile(t, root, "kept.txt", "one\n")
	for rel, content := range files {
		writeFile(t, root, rel, content)
	}
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "first")
	gitRun(t, root, "checkout", "-q", "-b", "feat/thing")
	return root
}

func commitFile(t *testing.T, root, rel string) {
	t.Helper()
	writeFile(t, root, rel, "content\n")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "add "+rel)
}

func TestChangedPathsReadsCommitsAndTheWorkingTree(t *testing.T) {
	root := branchRepo(t, nil)
	commitFile(t, root, "added.txt")
	gitRun(t, root, "checkout", "-q", "main")
	commitFile(t, root, "only-on-main.txt")
	gitRun(t, root, "checkout", "-q", "feat/thing")
	writeFile(t, root, "kept.txt", "two, uncommitted\n")

	paths, ok := ChangedPaths(root, "main")
	if !ok || !slices.Equal(paths, []string{"added.txt", "kept.txt"}) {
		t.Fatalf("ChangedPaths = (%q, %v), want the branch's own two paths", paths, ok)
	}
}

// A rename reports both sides, so moving a file out of the product tree still counts.
func TestChangedPathsReportsBothSidesOfARename(t *testing.T) {
	root := branchRepo(t, nil)
	gitRun(t, root, "mv", "kept.txt", "moved.txt")
	paths, ok := ChangedPaths(root, "main")
	if !ok || !slices.Equal(paths, []string{"kept.txt", "moved.txt"}) {
		t.Fatalf("ChangedPaths = (%q, %v), want both sides of the rename", paths, ok)
	}
}

// No diff means no answer: an unknown base, an option-shaped ref and a root outside any
// repository are all false, never an empty list.
func TestChangedPathsReportsNoAnswer(t *testing.T) {
	root := branchRepo(t, nil)
	for _, tc := range []struct{ name, root, base string }{
		{"unknown base", root, "no-such-base"},
		{"option shaped base", root, "--all"},
		{"empty base", root, ""},
		{"outside a repository", t.TempDir(), "HEAD"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if paths, ok := ChangedPaths(tc.root, tc.base); ok {
				t.Fatalf("ChangedPaths = (%q, true), want false", paths)
			}
		})
	}
}
