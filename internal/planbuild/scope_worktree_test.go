package planbuild

// ROB-9: a linked worktree of a submodule is a session inside that submodule, so
// it must discover the central manifest exactly like the submodule's own checkout,
// whether the worktree sits under the superproject or outside it.

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// scopeGit runs git in dir with a fixed identity and fails the test on error.
func scopeGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "protocol.file.allow=always"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// scopeSubmoduleFixture builds a real superproject with apps/api as a Git
// submodule and two linked worktrees of that submodule: one under the
// superproject, one outside it. It returns super, api, the inner and the outer
// worktree.
func scopeSubmoduleFixture(t *testing.T, manifest string) (string, string, string, string) {
	t.Helper()
	base := t.TempDir()
	source := filepath.Join(base, "api-src")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	scopeGit(t, source, "init", "-q", "-b", "main")
	scopeGit(t, source, "commit", "-q", "--allow-empty", "-m", "init")

	super := scopeRepo(t, filepath.Join(base, "super"), manifest)
	scopeGit(t, super, "init", "-q", "-b", "main")
	scopeGit(t, super, "add", ".")
	scopeGit(t, super, "commit", "-q", "-m", "init")
	scopeGit(t, super, "submodule", "add", "-q", source, "apps/api")
	scopeGit(t, super, "commit", "-q", "-m", "submodule")

	api := filepath.Join(super, "apps", "api")
	inner := filepath.Join(super, ".worktrees", "apps-api-feat-x")
	outer := filepath.Join(base, "outside-wt")
	scopeGit(t, api, "worktree", "add", "-q", inner, "-b", "feat-x")
	scopeGit(t, api, "worktree", "add", "-q", outer, "-b", "feat-y")
	return super, api, inner, outer
}

const worktreeSuperManifest = "[project]\nname = \"workspace\"\nrepo_topology = \"monorepo-submodules\"\n" +
	"subrepos = [\"apps/api\"]\nartifact_scope = \"subrepo\"\n\n" +
	"[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\nmode = \"odd\"\n"

func TestResolveScopeSubmoduleWorktreeFindsTheCentralManifest(t *testing.T) {
	super, api, inner, outer := scopeSubmoduleFixture(t, worktreeSuperManifest)
	for name, session := range map[string]string{"checkout": api, "inner worktree": inner, "outer worktree": outer} {
		got := ResolveScope(session)
		if !got.Subrepo || got.Artifact != ArtifactScopeSubrepo || got.Superproject {
			t.Fatalf("%s: scope = %#v, want a subrepo session", name, got)
		}
		if !samePath(got.ManifestRoot, super) {
			t.Fatalf("%s: manifest root = %q, want the superproject %q", name, got.ManifestRoot, super)
		}
		if !samePath(got.ArtifactRoot, session) {
			t.Fatalf("%s: artifact root = %q, want the session repository %q", name, got.ArtifactRoot, session)
		}
		if mode := ResolveRepo(session); mode != ModeOdd {
			t.Fatalf("%s: mode = %q, want the central odd mode", name, mode)
		}
	}
}

func TestResolveScopeSubmoduleWorktreeKeepsTheSuperprojectSession(t *testing.T) {
	super, _, _, _ := scopeSubmoduleFixture(t, worktreeSuperManifest)
	got := ResolveScope(super)
	if got.Subrepo || !got.Superproject || !samePath(got.ManifestRoot, super) {
		t.Fatalf("scope = %#v, want the superproject session", got)
	}
}

func TestResolveScopeSubmoduleWorktreeUnderRootPolicyStaysLocal(t *testing.T) {
	_, _, inner, _ := scopeSubmoduleFixture(t, "[project]\nname = \"workspace\"\nsubrepos = [\"apps/api\"]\n")
	got := ResolveScope(inner)
	if got.Subrepo || got.Artifact != ArtifactScopeRoot || !samePath(got.ManifestRoot, inner) {
		t.Fatalf("scope = %#v, want the pre-existing root behavior", got)
	}
}

// R1 (PR #792): a linked worktree of project A's submodule placed inside project
// B, which carries its own manifest, still belongs to A. The foreign ancestor
// must never hide the Git owner of the submodule.
func TestResolveScopeSubmoduleWorktreeInsideAForeignProjectKeepsTheGitOwner(t *testing.T) {
	super, api, _, _ := scopeSubmoduleFixture(t, worktreeSuperManifest)
	foreign := scopeRepo(t, filepath.Join(filepath.Dir(super), "project-b"),
		"[project]\nname = \"project-b\"\n\n[recipes.plan-build-flow]\nenabled = true\n\n"+
			"[recipes.plan-build-flow.config]\nmode = \"openspec\"\n")
	session := filepath.Join(foreign, "worktrees", "api-feat-z")
	scopeGit(t, api, "worktree", "add", "-q", session, "-b", "feat-z")

	got := ResolveScope(session)
	if !got.Subrepo || got.Artifact != ArtifactScopeSubrepo || got.Superproject {
		t.Fatalf("scope = %#v, want a subrepo session of project A", got)
	}
	if !samePath(got.ManifestRoot, super) {
		t.Fatalf("manifest root = %q, want project A %q, not the foreign %q", got.ManifestRoot, super, foreign)
	}
	if !samePath(got.ArtifactRoot, session) {
		t.Fatalf("artifact root = %q, want the session repository %q", got.ArtifactRoot, session)
	}
	if mode := ResolveRepo(session); mode != ModeOdd {
		t.Fatalf("mode = %q, want project A's odd mode", mode)
	}
}

// A nested submodule (super -> apps/mid -> libs/leaf) whose closer superproject
// mid carries a manifest keeps resolving mid, even though the outermost super
// also holds one: preferring the Git owner never skips the closer owner.
func TestResolveScopeNestedSubmoduleKeepsTheCloserOwner(t *testing.T) {
	base := t.TempDir()
	leafSource := filepath.Join(base, "leaf-src")
	if err := os.MkdirAll(leafSource, 0o755); err != nil {
		t.Fatal(err)
	}
	scopeGit(t, leafSource, "init", "-q", "-b", "main")
	scopeGit(t, leafSource, "commit", "-q", "--allow-empty", "-m", "init")

	midSource := scopeRepo(t, filepath.Join(base, "mid-src"),
		"[project]\nname = \"mid\"\nsubrepos = [\"libs/leaf\"]\nartifact_scope = \"subrepo\"\n")
	scopeGit(t, midSource, "init", "-q", "-b", "main")
	scopeGit(t, midSource, "add", ".")
	scopeGit(t, midSource, "commit", "-q", "-m", "init")
	scopeGit(t, midSource, "submodule", "add", "-q", leafSource, "libs/leaf")
	scopeGit(t, midSource, "commit", "-q", "-m", "submodule")

	super := scopeRepo(t, filepath.Join(base, "super"), worktreeSuperManifest)
	scopeGit(t, super, "init", "-q", "-b", "main")
	scopeGit(t, super, "add", ".")
	scopeGit(t, super, "commit", "-q", "-m", "init")
	scopeGit(t, super, "submodule", "add", "-q", midSource, "apps/mid")
	scopeGit(t, super, "submodule", "update", "-q", "--init", "--recursive")
	scopeGit(t, super, "commit", "-q", "-m", "submodule")

	mid := filepath.Join(super, "apps", "mid")
	leaf := filepath.Join(mid, "libs", "leaf")
	got := ResolveScope(leaf)
	if !got.Subrepo || !samePath(got.ManifestRoot, mid) {
		t.Fatalf("scope = %#v, want a subrepo session governed by the closer owner %q", got, mid)
	}
}
