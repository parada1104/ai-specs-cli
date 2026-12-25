package cli

// Real-flow scenarios against the built binary: `changes status`/`next` run from a
// superproject and from a linked worktree of a real Git submodule, with relative
// and absolute --root values. The worktree is a session inside the submodule, so
// under artifact_scope = "subrepo" it must read the central manifest.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// subrepoGit is flowGit with an isolated identity and the file protocol allowed,
// which `git submodule add` from a local path needs.
func subrepoGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "protocol.file.allow=always", "-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=flow", "GIT_AUTHOR_EMAIL=flow@example.invalid",
		"GIT_COMMITTER_NAME=flow", "GIT_COMMITTER_EMAIL=flow@example.invalid",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// subrepoWorktreeFlow builds a superproject with apps/api and apps/web as real
// submodules under artifact_scope = "subrepo", plus two linked
// worktrees of apps/api on feat/thing: one under the superproject and one
// outside it. It returns the superproject, apps/web and both worktrees.
func subrepoWorktreeFlow(t *testing.T) (super, inner, outer string) {
	t.Helper()
	base := t.TempDir()
	for _, name := range []string{"api-src", "web-src"} {
		source := filepath.Join(base, name)
		flowWrite(t, source, "src/app.go", "package src\n")
		subrepoGit(t, source, "init", "-q", "-b", "main")
		subrepoGit(t, source, "add", "-A")
		subrepoGit(t, source, "commit", "-q", "-m", "base")
	}
	super = filepath.Join(base, "super")
	flowWrite(t, super, "ai-specs/ai-specs.toml",
		"[project]\nname = \"workspace\"\nrepo_topology = \"monorepo-submodules\"\n"+
			"subrepos = [\"apps/api\", \"apps/web\"]\nartifact_scope = \"subrepo\"\n"+
			"product_exclude = [\"generated/**\"]\n")
	subrepoGit(t, super, "init", "-q", "-b", "main")
	subrepoGit(t, super, "add", "-A")
	subrepoGit(t, super, "commit", "-q", "-m", "base")
	subrepoGit(t, super, "submodule", "add", "-q", filepath.Join(base, "api-src"), "apps/api")
	subrepoGit(t, super, "submodule", "add", "-q", filepath.Join(base, "web-src"), "apps/web")
	subrepoGit(t, super, "commit", "-q", "-m", "submodules")

	api := filepath.Join(super, "apps", "api")
	inner = filepath.Join(super, ".worktrees", "apps-api-thing")
	outer = filepath.Join(base, "outside-thing")
	subrepoGit(t, api, "worktree", "add", "-q", inner, "-b", "feat/thing")
	subrepoGit(t, api, "worktree", "add", "-q", "--detach", outer)
	subrepoGit(t, outer, "checkout", "-q", "-b", "feat/other")
	return super, inner, outer
}

// subrepoPhase is the phase `changes status` reports for one session.
func subrepoPhase(t *testing.T, bin, session string) string {
	t.Helper()
	out, stderr, code := flowRun(t, bin, session, "", "changes", "status", "--root", session, "--json")
	var report struct {
		Phase string `json:"phase"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil || code != 0 {
		t.Fatalf("status = (%d, %q, %q): %v", code, out, stderr, err)
	}
	return report.Phase
}

func TestSubrepoWorktreeFlow(t *testing.T) {
	bin, _ := smokeSetup(t)
	t.Setenv("GENTLE_AI_BIN", t.TempDir()+"/gentle-ai-absent")

	t.Run("a worktree of a submodule reads the central product_exclude", func(t *testing.T) {
		_, inner, outer := subrepoWorktreeFlow(t)
		for _, session := range []string{inner, outer} {
			flowWrite(t, session, "generated/out.go", "package generated\n")
			if got := subrepoPhase(t, bin, session); got != statusWorkstream {
				t.Fatalf("%s: phase = %q, want the excluded tree to owe nothing", session, got)
			}
			flowWrite(t, session, "src/new.go", "package src\n")
			if got := subrepoPhase(t, bin, session); got != statusOpen {
				t.Fatalf("%s: phase = %q, want a change", session, got)
			}
		}
	})

	t.Run("a worktree inside a foreign project keeps its owner's manifest", func(t *testing.T) {
		super, _, _ := subrepoWorktreeFlow(t)
		foreign := filepath.Join(filepath.Dir(super), "project-b")
		flowWrite(t, foreign, "ai-specs/ai-specs.toml",
			"[project]\nname = \"project-b\"\nproduct_exclude = [\"src/**\"]\n")
		session := filepath.Join(foreign, "worktrees", "api-foreign")
		subrepoGit(t, filepath.Join(super, "apps", "api"), "worktree", "add", "-q", session, "-b", "feat/foreign")

		flowWrite(t, session, "generated/out.go", "package generated\n")
		if got := subrepoPhase(t, bin, session); got != statusWorkstream {
			t.Fatalf("phase = %q, want the owner's exclusion applied", got)
		}
		flowWrite(t, session, "src/new.go", "package src\n")
		if got := subrepoPhase(t, bin, session); got != statusOpen {
			t.Fatalf("phase = %q, want the foreign exclusion ignored", got)
		}
	})

	t.Run("relative and absolute --root agree from the superproject and the worktree", func(t *testing.T) {
		super, inner, _ := subrepoWorktreeFlow(t)
		flowWrite(t, inner, "src/new.go", "package src\n")
		flowWrite(t, inner, "docs/note.md", "# note\n")
		absolute, _, absCode := flowRun(t, bin, inner, "", "changes", "status", "--root", inner, "--json")
		for name, run := range map[string][2]string{
			"from the superproject": {super, filepath.Join(".worktrees", "apps-api-thing")},
			"from the worktree":     {inner, "."},
			"from a worktree child": {filepath.Join(inner, "docs"), ".."},
		} {
			out, stderr, code := flowRun(t, bin, run[0], "", "changes", "status", "--root", run[1], "--json")
			if code != absCode || out != absolute {
				t.Fatalf("%s: (%d, %q, stderr %q), want the absolute (%d, %q)", name, code, out, stderr, absCode, absolute)
			}
		}
		for _, verb := range [][]string{{"changes", "next"}, {"changes", "status"}} {
			_, _, absNext := flowRun(t, bin, inner, "", append(verb, "--root", inner)...)
			_, stderr, relNext := flowRun(t, bin, super, "", append(verb, "--root", filepath.Join(".worktrees", "apps-api-thing"))...)
			if relNext != absNext {
				t.Fatalf("%v relative exit %d (stderr %q), want %d", verb, relNext, stderr, absNext)
			}
		}
	})
}
