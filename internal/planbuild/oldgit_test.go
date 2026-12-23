package planbuild

import (
	"os/exec"
	"path/filepath"
	"testing"

	"ai-specs.dev/worktree-gate/gitpath/oldgittest"
)

// A submodule keeps its repository under the superproject's .git/modules, and git
// may emit that path relative to the submodule.
func TestSubmoduleSuperprojectWithAnOldGit(t *testing.T) {
	oldgittest.Install(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	lib, super := filepath.Join(dir, "lib"), filepath.Join(dir, "super")
	for _, args := range [][]string{
		{"init", "-q", lib},
		{"-C", lib, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init"},
		{"init", "-q", super},
		{"-C", super, "-c", "protocol.file.allow=always", "submodule", "add", "-q", lib, "sub"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if got := submoduleSuperproject(filepath.Join(super, "sub")); got != super {
		t.Fatalf("submoduleSuperproject = %q, want %q", got, super)
	}
}
