package cli

// ROB-9 real-flow scenarios against the built binary: plan-build-flow run from a
// superproject and from a linked worktree of a real Git submodule, with relative
// and absolute --root values. The worktree is a session inside the submodule, so
// it must read the central manifest (odd mode) and its own odd/ tree.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
// submodules under artifact_scope = "subrepo" and mode = "odd", plus two linked
// worktrees of apps/api on feat/thing: one under the superproject and one
// outside it. It returns the superproject, apps/web and both worktrees.
func subrepoWorktreeFlow(t *testing.T) (super, web, inner, outer string) {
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
			"subrepos = [\"apps/api\", \"apps/web\"]\nartifact_scope = \"subrepo\"\n\n"+
			"[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\nmode = \"odd\"\n")
	subrepoGit(t, super, "init", "-q", "-b", "main")
	subrepoGit(t, super, "add", "-A")
	subrepoGit(t, super, "commit", "-q", "-m", "base")
	subrepoGit(t, super, "submodule", "add", "-q", filepath.Join(base, "api-src"), "apps/api")
	subrepoGit(t, super, "submodule", "add", "-q", filepath.Join(base, "web-src"), "apps/web")
	subrepoGit(t, super, "commit", "-q", "-m", "submodules")

	api := filepath.Join(super, "apps", "api")
	web = filepath.Join(super, "apps", "web")
	inner = filepath.Join(super, ".worktrees", "apps-api-thing")
	outer = filepath.Join(base, "outside-thing")
	subrepoGit(t, api, "worktree", "add", "-q", inner, "-b", "feat/thing")
	subrepoGit(t, api, "worktree", "add", "-q", "--detach", outer)
	subrepoGit(t, outer, "checkout", "-q", "-b", "feat/other")
	return super, web, inner, outer
}

// subrepoPlanFacts decodes the plan facts of `changes status --json` by name.
func subrepoPlanFacts(t *testing.T, out string) map[string]string {
	t.Helper()
	var report struct {
		Plan []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"plan"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("json %q: %v", out, err)
	}
	facts := map[string]string{}
	for _, fact := range report.Plan {
		facts[fact.Name] = fact.Value
	}
	return facts
}

func TestSubrepoWorktreeFlow(t *testing.T) {
	bin, _ := smokeSetup(t)

	t.Run("a worktree of a submodule reads the central odd mode", func(t *testing.T) {
		_, _, inner, outer := subrepoWorktreeFlow(t)
		for session, change := range map[string]string{inner: "thing", outer: "other"} {
			flowWrite(t, session, "odd/changes/"+change+"/specs/cap/spec.md", "# cap\n")
			flowWrite(t, session, "src/new.go", "package src\n")
			out, stderr, code := flowRun(t, bin, session, "", "changes", "status", "--root", session, "--json")
			facts := subrepoPlanFacts(t, out)
			if _, tiered := facts["tier"]; tiered {
				t.Fatalf("%s: plan facts %v carry an openspec tier, want odd mode (stderr %q, exit %d)", session, facts, stderr, code)
			}
			if facts["delta"] != "odd/changes/"+change+"/specs" {
				t.Fatalf("%s: delta = %q, want the worktree's own odd/changes/%s/specs", session, facts["delta"], change)
			}
		}
	})

	t.Run("the gate in a worktree finds the delta in its own odd tree", func(t *testing.T) {
		_, _, inner, _ := subrepoWorktreeFlow(t)
		flowWrite(t, inner, "odd/changes/thing/specs/cap/spec.md", "# cap\n")
		target := filepath.Join(inner, "odd", "specs", "cap", "spec.md")
		stdout, stderr, code := flowRun(t, bin, inner, flowEvent(inner, target), "plan-build-gate", "--explain")
		if code != 0 || stdout != "" || stderr != "plan-build-gate: refutations none\n" {
			t.Fatalf("gate = (%d, %q, %q), want an odd-mode pass with the delta present", code, stdout, stderr)
		}

		missing := filepath.Join(inner, "odd", "specs", "other", "spec.md")
		_ = os.RemoveAll(filepath.Join(inner, "odd", "changes"))
		_, stderr, code = flowRun(t, bin, inner, flowEvent(inner, missing), "plan-build-gate")
		if code != 2 || !strings.Contains(stderr, "R1:") || !strings.Contains(stderr, "odd/changes/thing/specs/") {
			t.Fatalf("gate = (%d, %q), want exit 2 naming R1 and odd/changes/thing/specs/", code, stderr)
		}
	})

	t.Run("a worktree inside a foreign project keeps its owner's odd gate", func(t *testing.T) {
		super, _, _, _ := subrepoWorktreeFlow(t)
		foreign := filepath.Join(filepath.Dir(super), "project-b")
		flowWrite(t, foreign, "ai-specs/ai-specs.toml",
			"[project]\nname = \"project-b\"\n\n[recipes.plan-build-flow]\nenabled = true\n\n"+
				"[recipes.plan-build-flow.config]\nmode = \"openspec\"\n")
		session := filepath.Join(foreign, "worktrees", "api-foreign")
		subrepoGit(t, filepath.Join(super, "apps", "api"), "worktree", "add", "-q", session, "-b", "feat/foreign")

		target := filepath.Join(session, "odd", "specs", "cap", "spec.md")
		_, stderr, code := flowRun(t, bin, session, flowEvent(session, target), "plan-build-gate")
		if code != 2 || !strings.Contains(stderr, "R1:") || !strings.Contains(stderr, "odd/changes/foreign/specs/") {
			t.Fatalf("gate = (%d, %q), want project A's odd gate: exit 2 naming R1 and odd/changes/foreign/specs/", code, stderr)
		}
	})

	t.Run("relative and absolute --root agree from the superproject and the worktree", func(t *testing.T) {
		super, _, inner, _ := subrepoWorktreeFlow(t)
		flowWrite(t, inner, "odd/changes/thing/specs/cap/spec.md", "# cap\n")
		absolute, _, absCode := flowRun(t, bin, inner, "", "changes", "status", "--root", inner, "--json")
		for name, run := range map[string][2]string{
			"from the superproject": {super, filepath.Join(".worktrees", "apps-api-thing")},
			"from the worktree":     {inner, "."},
			"from a worktree child": {filepath.Join(inner, "odd"), ".."},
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

	t.Run("siblings from a worktree skip the session's own subrepo", func(t *testing.T) {
		super, web, inner, _ := subrepoWorktreeFlow(t)
		flowWrite(t, filepath.Join(super, "apps", "api"), "odd/tasks/thing.md", "# thing\n")
		flowWrite(t, web, "odd/tasks/thing.md", "# thing\n")
		_, stderr, _ := flowRun(t, bin, inner, "", "changes", "status", "--root", inner)
		if !strings.Contains(stderr, "sibling subrepo apps/web (odd/tasks/thing.md)") {
			t.Fatalf("stderr = %q, want a note naming apps/web", stderr)
		}
		if strings.Contains(stderr, "sibling subrepo apps/api") {
			t.Fatalf("stderr %q names the session's own subrepo as a sibling", stderr)
		}
	})
}
