package doctor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckPendingArchiveNormalizesBranchPrefix(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q", "-b", "feat/my-change").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v (%s)", err, out)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git", "gentle-ai"), 0o755); err != nil {
		t.Fatal(err)
	}
	delta := filepath.Join(root, "odd", "changes", "my-change", "specs", "cap", "spec.md")
	if err := os.MkdirAll(filepath.Dir(delta), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(delta, []byte("# delta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := filepath.Join(root, "odd", "tasks", "my-change.md")
	if err := os.MkdirAll(filepath.Dir(plan), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plan, []byte("# plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	d := New(root, t.TempDir())
	d.checkPendingArchive()
	if len(d.Checks) != 1 {
		t.Fatalf("got %d checks %+v, want 1 pending-archive WARN", len(d.Checks), d.Checks)
	}
	c := d.Checks[0]
	if c.Severity != WARN || c.Name != "pending-archive" || !strings.Contains(c.Message, "my-change") {
		t.Errorf("check = %+v, want WARN pending-archive mentioning my-change", c)
	}
}

func TestCheckPendingArchiveDetachedHeadIsIgnored(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v (%s)", err, out)
	}
	if out, err := exec.Command("git", "-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--allow-empty", "-m", "init").CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v (%s)", err, out)
	}
	if out, err := exec.Command("git", "-C", root, "checkout", "--detach", "HEAD").CombinedOutput(); err != nil {
		t.Fatalf("git checkout --detach: %v (%s)", err, out)
	}

	d := New(root, t.TempDir())
	d.checkPendingArchive()
	if len(d.Checks) != 0 {
		t.Fatalf("expected no checks on detached HEAD, got %+v", d.Checks)
	}
}
