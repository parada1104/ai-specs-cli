// ROB-9: plan-build-flow under a real pseudo-terminal, run from a superproject and
// from a linked worktree of a real Git submodule. The worktree is a session inside
// the submodule, so the CLI must read the central manifest (odd mode) and grade the
// worktree's own odd/ tree, whether --root is relative or absolute.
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

// subrepoPTYFixture is a superproject under artifact_scope = "subrepo" and mode =
// "odd" with apps/api and apps/web as real submodules, and a linked worktree of
// apps/api on feat/thing under .worktrees/. The worktree carries the change's delta
// and a product edit; apps/api's own checkout and apps/web both hold the plan.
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
			"[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\nmode = \"odd\"\n")
	subrepoPTYGit(t, super, "init", "-q", "-b", "main")
	subrepoPTYGit(t, super, "add", "-A")
	subrepoPTYGit(t, super, "commit", "-q", "-m", "base")
	subrepoPTYGit(t, super, "submodule", "add", "-q", filepath.Join(base, "api-src"), "apps/api")
	subrepoPTYGit(t, super, "submodule", "add", "-q", filepath.Join(base, "web-src"), "apps/web")
	subrepoPTYGit(t, super, "commit", "-q", "-m", "submodules")

	worktree = filepath.Join(super, ".worktrees", "apps-api-thing")
	subrepoPTYGit(t, filepath.Join(super, "apps", "api"), "worktree", "add", "-q", worktree, "-b", "feat/thing")
	WriteFile(t, filepath.Join(worktree, "odd", "changes", "thing", "specs", "cap", "spec.md"), "# cap\n")
	WriteFile(t, filepath.Join(worktree, "src", "new.go"), "package src\n")
	WriteFile(t, filepath.Join(super, "apps", "api", "odd", "tasks", "thing.md"), "# thing\n")
	WriteFile(t, filepath.Join(super, "apps", "web", "odd", "tasks", "thing.md"), "# thing\n")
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
			"plan:     delta only, refutations: none",
			"sibling subrepo apps/web (odd/tasks/thing.md)",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: output does not carry %q:\n%s", name, want, out)
			}
		}
		for _, banned := range []string{"tier", "sibling subrepo apps/api"} {
			if strings.Contains(out, banned) {
				t.Errorf("%s: output carries %q (openspec mode or the session's own repo):\n%s", name, banned, out)
			}
		}
	}
}

func TestSubrepoWorktreePTYPlanBuildGate(t *testing.T) {
	_, worktree := subrepoPTYFixture(t)
	event := func(path string) string {
		target := filepath.Join(worktree, filepath.FromSlash(path))
		return `{"tool_name":"Write","cwd":"` + worktree + `","tool_input":{"file_path":"` + target + `"}}`
	}
	// The event is typed on the terminal and ended with Ctrl-D, as a hook host would
	// hand it over stdin.
	typed := func(path string) []PTYStage {
		return []PTYStage{{Payload: event(path) + "\n\x04"}}
	}

	got := subrepoPTYRun(t, worktree, typed("odd/specs/cap/spec.md"), "plan-build-gate", "--explain")
	if got.Code != 0 || !strings.Contains(got.Output, "plan-build-gate: refutations none") || strings.Contains(got.Output, "tier") {
		t.Fatalf("canonical write with its odd delta = (%d, %q), want an odd-mode pass", got.Code, got.Output)
	}

	if err := os.RemoveAll(filepath.Join(worktree, "odd", "changes")); err != nil {
		t.Fatal(err)
	}
	got = subrepoPTYRun(t, worktree, typed("odd/specs/cap/spec.md"), "plan-build-gate")
	if got.Code != 2 || !strings.Contains(got.Output, "R1:") || !strings.Contains(got.Output, "odd/changes/thing/specs/") {
		t.Fatalf("canonical write without a delta = (%d, %q), want exit 2 naming R1 and odd/changes/thing/specs/", got.Code, got.Output)
	}
	if _, err := os.Stat(filepath.Join(worktree, "odd", "specs", "cap", "spec.md")); !os.IsNotExist(err) {
		t.Fatalf("refused target stat err = %v, want it absent", err)
	}
}
