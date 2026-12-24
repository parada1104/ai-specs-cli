// `changes status` under a real pseudo-terminal, run from a superproject and from a
// linked worktree of a real Git submodule. The worktree is a session inside the
// submodule, so the CLI must read the central manifest and report the worktree's own
// branch, whether --root is relative or absolute.
package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const subrepoPTYTimeout = 45 * time.Second

func subrepoPTYGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "protocol.file.allow=always", "-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=pty", "GIT_AUTHOR_EMAIL=pty@example.invalid",
		"GIT_COMMITTER_NAME=pty", "GIT_COMMITTER_EMAIL=pty@example.invalid",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// subrepoPTYFixture is a superproject under artifact_scope = "subrepo" with apps/api and
// apps/web as real submodules, and a linked worktree of apps/api on feat/thing under
// .worktrees/ with a product edit. The central manifest names the integration branch.
func subrepoPTYFixture(t *testing.T) (super, worktree string) {
	t.Helper()
	base := TempDir(t)
	for _, name := range []string{"api-src", "web-src"} {
		source := filepath.Join(base, name)
		WriteFile(t, filepath.Join(source, "src", "app.go"), "package src\n")
		subrepoPTYGit(t, source, "init", "-q", "-b", "main")
		subrepoPTYGit(t, source, "add", "-A")
		subrepoPTYGit(t, source, "commit", "-q", "-m", "base")
	}
	super = filepath.Join(base, "super")
	WriteFile(t, filepath.Join(super, "ai-specs", "ai-specs.toml"),
		"[project]\nname = \"workspace\"\nrepo_topology = \"monorepo-submodules\"\n"+
			"subrepos = [\"apps/api\", \"apps/web\"]\nartifact_scope = \"subrepo\"\n\n"+
			"[recipes.worktree-flow]\nenabled = true\n\n[recipes.worktree-flow.config]\nintegration_branch = \"main\"\n")
	subrepoPTYGit(t, super, "init", "-q", "-b", "main")
	subrepoPTYGit(t, super, "add", "-A")
	subrepoPTYGit(t, super, "commit", "-q", "-m", "base")
	subrepoPTYGit(t, super, "submodule", "add", "-q", filepath.Join(base, "api-src"), "apps/api")
	subrepoPTYGit(t, super, "submodule", "add", "-q", filepath.Join(base, "web-src"), "apps/web")
	subrepoPTYGit(t, super, "commit", "-q", "-m", "submodules")

	worktree = filepath.Join(super, ".worktrees", "apps-api-thing")
	subrepoPTYGit(t, filepath.Join(super, "apps", "api"), "worktree", "add", "-q", worktree, "-b", "feat/thing")
	WriteFile(t, filepath.Join(worktree, "src", "new.go"), "package src\n")
	return super, worktree
}

func subrepoPTYRun(t *testing.T, dir string, stages []PTYStage, args ...string) PTYResult {
	t.Helper()
	return RunPTY(t, PTYSpec{
		Argv:    append([]string{binary}, args...),
		Dir:     dir,
		Stages:  stages,
		Timeout: subrepoPTYTimeout,
	})
}

func TestSubrepoWorktreePTYChangesStatus(t *testing.T) {
	super, worktree := subrepoPTYFixture(t)
	for name, run := range map[string][2]string{
		"from the worktree":     {worktree, "."},
		"from the superproject": {super, filepath.Join(".worktrees", "apps-api-thing")},
	} {
		got := subrepoPTYRun(t, run[0], nil, "changes", "status", "--root", run[1])
		out := strings.ReplaceAll(got.Output, "\r\n", "\n")
		for _, want := range []string{
			"worktree: feat/thing",
			"phase:    open",
			"target:   origin/main (project default)",
			"src/new.go",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: output does not carry %q:\n%s", name, want, out)
			}
		}
	}
}
