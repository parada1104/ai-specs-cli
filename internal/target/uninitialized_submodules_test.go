package target

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// setupSuperrepoWithWorktree creates a superrepo with a registered submodule
// "sub" and a fresh git worktree where "sub" is uninitialized ('-' prefix in
// `git submodule status`). Returns (super, worktree).
func setupSuperrepoWithWorktree(t *testing.T) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	child := filepath.Join(tmp, "child")
	super := filepath.Join(tmp, "super")
	wt := filepath.Join(tmp, "wt")

	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, "lib.txt"), []byte("c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, child, "init", "-q", ".")
	gitRun(t, child, "add", "-A")
	gitRun(t, child, "commit", "-q", "-m", "child init")

	if err := os.MkdirAll(super, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(super, "README.md"), []byte("s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, super, "init", "-q", ".")
	gitRun(t, super, "add", "-A")
	gitRun(t, super, "commit", "-q", "-m", "super init")
	gitRun(t, super, "-c", "protocol.file.allow=always", "submodule", "add", child, "sub")
	gitRun(t, super, "add", "-A")
	gitRun(t, super, "commit", "-q", "-m", "add sub")

	gitRun(t, super, "worktree", "add", "-q", "-b", "feat/wt", wt)
	return super, wt
}

func TestUninitializedSubmoduleWorktreeTopologyAuto(t *testing.T) {
	_, wt := setupSuperrepoWithWorktree(t)

	res := resolveRepoTopology(wt, "auto")
	if res.Resolved != "monorepo-submodules" {
		t.Fatalf("resolveRepoTopology(wt, auto).Resolved = %q, want %q", res.Resolved, "monorepo-submodules")
	}
	if res.Via != "auto" {
		t.Errorf("Via = %q, want %q", res.Via, "auto")
	}
	if !res.GitmodulesPresent {
		t.Errorf("GitmodulesPresent = false, want true")
	}
	if len(res.Submodules) != 0 {
		t.Errorf("Submodules = %v, want empty (uninitialized)", res.Submodules)
	}

	pt := ProjectRepoTopology(wt, nil)
	if pt.Resolved != "monorepo-submodules" {
		t.Fatalf("ProjectRepoTopology(wt, nil).Resolved = %q, want %q", pt.Resolved, "monorepo-submodules")
	}
}

func TestUninitializedSubmoduleSubrepoOmittedWithWarning(t *testing.T) {
	_, wt := setupSuperrepoWithWorktree(t)

	// Add an initialized/regular subrepo alongside the uninitialized submodule.
	buildTree(t, wt, tree{
		manifest: "[project]\nname = \"super\"\nsubrepos = [\"sub\", \"apps/api\"]\n",
		dirs:     []string{"apps/api"},
	})

	res := runGoCLI(t, wt)
	if res.code != 0 {
		t.Fatalf("Run(%s) code = %d, want 0; stderr = %s", wt, res.code, res.stderr)
	}
	if !strings.Contains(res.stderr, "WARN:") || !strings.Contains(res.stderr, "sub") {
		t.Errorf("stderr = %q, want warning mentioning uninitialized submodule %q", res.stderr, "sub")
	}

	var plan struct {
		Topology struct {
			Resolved string `json:"resolved"`
			Via      string `json:"via"`
		} `json:"topology"`
		Fanout  []string `json:"fanout_targets"`
		Targets []struct {
			Name string `json:"name"`
			Rel  string `json:"rel"`
			Kind string `json:"kind"`
		} `json:"targets"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &plan); err != nil {
		t.Fatalf("decode plan JSON: %v\nstdout: %s", err, res.stdout)
	}
	if plan.Topology.Resolved != "monorepo-submodules" {
		t.Errorf("topology.resolved = %q, want monorepo-submodules", plan.Topology.Resolved)
	}
	if !slices.Equal(plan.Fanout, []string{"apps/api"}) {
		t.Errorf("fanout_targets = %v, want [apps/api] (uninitialized sub must be omitted)", plan.Fanout)
	}
	for _, tgt := range plan.Targets {
		if tgt.Rel == "sub" {
			t.Errorf("targets still includes uninitialized submodule %q: %+v", "sub", plan.Targets)
		}
	}
}

func TestUninitializedSubmoduleDoesNotMaskMissingNonSubmodule(t *testing.T) {
	_, wt := setupSuperrepoWithWorktree(t)

	buildTree(t, wt, tree{
		manifest: "[project]\nname = \"super\"\nsubrepos = [\"sub\", \"ghost\"]\n",
	})

	res := runGoCLI(t, wt)
	if res.code != 1 {
		t.Fatalf("Run(%s) code = %d, want 1; stdout = %s", wt, res.code, res.stdout)
	}
	if !strings.Contains(res.stderr, `"path": "ghost"`) || !strings.Contains(res.stderr, `"reason": "directory does not exist"`) {
		t.Errorf("stderr = %q, want ResolutionError for ghost", res.stderr)
	}
}
