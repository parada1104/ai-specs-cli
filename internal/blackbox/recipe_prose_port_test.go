// Ported from tests/test_worktree_flow_recipe.py and tests/test_git_pr_flow_recipe.py
// (slice 12F). Behavior is driven through `recipe add` and `sync`; the prose and
// golden checks read the catalog surfaces directly.
//
// Not ported, pinned elsewhere with the same assertions: the three rendered brief
// policies (worktree_flow `test_rendered_brief_states_{always,ask,off}`) are
// TestFragModePortAlwaysModeBriefRequiresDedicatedWorktree,
// TestFragModePortAskModeBriefUsesUserMediatedDestinations and
// TestFragModePortOffModeBriefDefersToUserDirection.
//
// The package has no TOML parser: where Python re-parsed recipe.toml the port
// asserts the exact table text with a regexp.
package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	rcpProsePortWorktreeFlow  = "worktree-flow"
	rcpProsePortGitPRFlow     = "vcs-flow"
	rcpProsePortUnconditional = "Create a dedicated worktree for changes that write artifacts or modify code."
)

type rcpProsePortEnv struct {
	t    *testing.T
	base string
	home string
	root string
}

func rcpProsePortNew(t *testing.T) *rcpProsePortEnv {
	t.Helper()
	base := TempDir(t)
	e := &rcpProsePortEnv{t: t, base: base, home: isolatedHomeIn(t, base, true), root: filepath.Join(base, "proj")}
	rcpProsePortManifest(t, e.root)
	return e
}

// rcpProsePortManifest is a minimal initialized project (manifest + harness dirs).
func rcpProsePortManifest(t *testing.T, root string) {
	t.Helper()
	mustMkdir(t, filepath.Join(root, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(root, "ai-specs", "commands"))
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'fixture'\n\n[agents]\nenabled = ['claude']\n")
}

func (e *rcpProsePortEnv) run(root string, args ...string) Result {
	e.t.Helper()
	return RunWith(e.t, root, Options{Home: e.home, TmpDir: e.base}, args...)
}

func (e *rcpProsePortEnv) add(id string) Result {
	e.t.Helper()
	r := e.run(e.root, "recipe", "add", id)
	if r.Code != 0 {
		e.t.Fatalf("recipe add %s exit %d: %s", id, r.Code, r.Output())
	}
	return r
}

func (e *rcpProsePortEnv) sync() Result {
	e.t.Helper()
	return e.run(e.root, "sync")
}

func (e *rcpProsePortEnv) mustSync() Result {
	e.t.Helper()
	r := e.sync()
	if r.Code != 0 {
		e.t.Fatalf("sync exit %d: %s", r.Code, r.Output())
	}
	return r
}

func (e *rcpProsePortEnv) manifestPath() string {
	return filepath.Join(e.root, "ai-specs", "ai-specs.toml")
}

// setConfig overrides a recipe default that `recipe add` wrote in the manifest.
func (e *rcpProsePortEnv) setConfig(old, replacement string) {
	e.t.Helper()
	text := ReadFile(e.t, e.manifestPath())
	if !strings.Contains(text, old) {
		e.t.Fatalf("manifest has no %q:\n%s", old, text)
	}
	WriteFile(e.t, e.manifestPath(), strings.Replace(text, old, replacement, 1))
}

func (e *rcpProsePortEnv) cache() string { return CacheProjectDir(e.t, e.root, e.home) }

func (e *rcpProsePortEnv) path(parts ...string) string {
	return filepath.Join(append([]string{e.root}, parts...)...)
}

func (e *rcpProsePortEnv) postMergeHook() string { return e.path(".git", "hooks", "post-merge") }

func (e *rcpProsePortEnv) gateLauncher() string {
	return e.path("ai-specs", "recipes", rcpProsePortWorktreeFlow, "hooks", "worktree-gate.sh")
}

func (e *rcpProsePortEnv) cleanupOverride() string {
	return e.path("ai-specs", "recipes", rcpProsePortWorktreeFlow, "overrides", "bin", "worktree-cleanup.sh")
}

// snapshot reads one key of the per-project runtime snapshot of the last sync.
func (e *rcpProsePortEnv) snapshot(key string) string {
	e.t.Helper()
	text := ReadFile(e.t, filepath.Join(e.cache(), "runtime.toml"))
	m := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + `\s*=\s*['"]([^'"]*)['"]`).FindStringSubmatch(text)
	if m == nil {
		e.t.Fatalf("runtime.toml has no %s:\n%s", key, text)
	}
	return m[1]
}

func (e *rcpProsePortEnv) skill(recipe, skill string) string {
	return filepath.Join(e.cache(), ".recipe", recipe, "skills", skill, "SKILL.md")
}

func rcpProsePortWantFile(t *testing.T, path, why string) {
	t.Helper()
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		t.Errorf("%s: %s is not a regular file (err=%v)", why, path, err)
	}
}

func rcpProsePortWantMissing(t *testing.T, path, why string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s: %s exists (err=%v)", why, path, err)
	}
}

func rcpProsePortWantIn(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q in:\n%s", w, text)
		}
	}
}

func rcpProsePortWantNotIn(t *testing.T, text string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(text, u) {
			t.Errorf("unexpected %q in:\n%s", u, text)
		}
	}
}

func rcpProsePortWantMatch(t *testing.T, pattern, text string) {
	t.Helper()
	if !regexp.MustCompile(pattern).MatchString(text) {
		t.Errorf("no match for /%s/ in:\n%s", pattern, text)
	}
}

func rcpProsePortWantExit(t *testing.T, r Result, want int) {
	t.Helper()
	if r.Code != want {
		t.Fatalf("exit = %d, want %d\n%s", r.Code, want, r.Output())
	}
}

func rcpProsePortCatalog(t *testing.T, parts ...string) string {
	t.Helper()
	return ReadFile(t, filepath.Join(append([]string{repoRoot, "catalog", "recipes"}, parts...)...))
}

func rcpProsePortFlow(text string) string { return strings.Join(strings.Fields(text), " ") }

// --- test_worktree_flow_recipe.py: WorktreeFlowRecipeTests ---

func TestRcpProsePortWorktreeRecipeValidatesAndDeclaresIsolation(t *testing.T) {
	e := rcpProsePortNew(t)
	r := e.add(rcpProsePortWorktreeFlow)
	rcpProsePortWantIn(t, r.Stdout, "Recipe 'worktree-flow' added to the manifest.")
	raw := rcpProsePortCatalog(t, rcpProsePortWorktreeFlow, "recipe.toml")
	rcpProsePortWantMatch(t, `(?m)^\[recipe\]\nid = "worktree-flow"$`, raw)
	rcpProsePortWantMatch(t, `(?m)^\[\[capabilities\]\]\nid = "worktree-isolation"$`, raw)
}

func TestRcpProsePortWorktreeSyncDefaultsGateModeToAlways(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortWorktreeFlow)
	e.mustSync()
	rcpProsePortWantMissing(t, e.gateLauncher(), "no gate launcher is materialized")
	if got := e.snapshot("gate_mode"); got != "always" {
		t.Errorf("gate_mode = %q, want always", got)
	}
}

func TestRcpProsePortWorktreeSyncRecordsGateModeInTheSnapshot(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortWorktreeFlow)
	e.setConfig(`gate_mode = "always"`, `gate_mode = "ask"`)
	e.mustSync()
	if got := e.snapshot("gate_mode"); got != "ask" {
		t.Errorf("gate_mode = %q, want ask", got)
	}
}

func TestRcpProsePortWorktreeSyncRejectsInvalidEnumValues(t *testing.T) {
	for _, tc := range []struct{ name, old, bad, value, enum string }{
		{"gate_mode", `gate_mode = "always"`, `gate_mode = "bogus"`, "bogus", `always.*ask.*off|always \| ask \| off`},
		{"repo_topology", `[recipes.worktree-flow.config]`, "[recipes.worktree-flow.config]\nrepo_topology = \"nested\"", "nested",
			`auto.*standalone.*monorepo-apps.*monorepo-submodules|auto \| standalone \| monorepo-apps \| monorepo-submodules`},
		{"gate_scope", `gate_scope = "auto"`, `gate_scope = "super-repo"`, "super-repo", `auto \| superrepo \| subrepo`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := rcpProsePortNew(t)
			e.add(rcpProsePortWorktreeFlow)
			e.setConfig(tc.old, tc.bad)
			r := e.sync()
			rcpProsePortWantExit(t, r, 1)
			rcpProsePortWantIn(t, r.Output(), tc.value)
			rcpProsePortWantMatch(t, tc.enum, r.Output())
		})
	}
}

func TestRcpProsePortWorktreeAddWritesNoDeprecatedTopologyKey(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortWorktreeFlow)
	rcpProsePortWantNotIn(t, ReadFile(t, e.manifestPath()), "repo_topology")
	r := e.mustSync()
	rcpProsePortWantNotIn(t, r.Output(), "repo_topology is deprecated")
}

func TestRcpProsePortWorktreeMaterializesSkillAndCommandsButNoScripts(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortWorktreeFlow)
	e.mustSync()
	rcpProsePortWantFile(t, e.skill(rcpProsePortWorktreeFlow, rcpProsePortWorktreeFlow), "bundled skill should materialize")
	for _, cmd := range []string{"worktree-new", "worktree-clean"} {
		rcpProsePortWantFile(t, filepath.Join(e.cache(), "commands", cmd+".md"), "command "+cmd+" should materialize")
	}
	rcpProsePortWantMissing(t, e.cleanupOverride(), "cleanup is served by the CLI verb, not a script")
	rcpProsePortWantMissing(t, e.gateLauncher(), "the gate launcher is not materialized")
}

func TestRcpProsePortWorktreeSyncDefaultsRepoTopologyToAuto(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortWorktreeFlow)
	e.mustSync()
	if got := e.snapshot("repo_topology"); got != "auto" {
		t.Errorf("repo_topology = %q, want auto", got)
	}
	// The second half of test_sync_materializes_with_default_topology.
	rcpProsePortWantFile(t, e.skill(rcpProsePortWorktreeFlow, rcpProsePortWorktreeFlow), "skill should materialize with default topology")
	for _, cmd := range []string{"worktree-new", "worktree-clean"} {
		rcpProsePortWantFile(t, filepath.Join(e.cache(), "commands", cmd+".md"), "command "+cmd+" should materialize")
	}
	rcpProsePortWantMissing(t, e.cleanupOverride(), "cleanup is served by the CLI verb, not a script")
}

func TestRcpProsePortWorktreeGateScopeDefaultsToAutoAndIsIndependent(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortWorktreeFlow)
	e.setConfig(`[recipes.worktree-flow.config]`, "[recipes.worktree-flow.config]\nrepo_topology = \"monorepo-submodules\"")
	e.mustSync()
	for key, want := range map[string]string{"gate_scope": "auto", "gate_mode": "always", "repo_topology": "monorepo-submodules"} {
		if got := e.snapshot(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestRcpProsePortWorktreeGateScopeReachesTheSnapshot(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortWorktreeFlow)
	e.setConfig(`gate_scope = "auto"`, `gate_scope = "superrepo"`)
	e.mustSync()
	for key, want := range map[string]string{"gate_scope": "superrepo", "repo_topology": "auto"} {
		if got := e.snapshot(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestRcpProsePortWorktreeUnrecordedGateLauncherIsLeftAlone(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortWorktreeFlow)
	e.mustSync()
	WriteFile(t, e.gateLauncher(), "custom legacy hook\n")
	r := e.mustSync()
	if _, err := os.Lstat(e.gateLauncher()); !os.IsNotExist(err) {
		t.Errorf("retired unrecorded launcher survived sync: %v", err)
	}
	if !strings.Contains(r.Stderr, "your copy is saved at ") {
		t.Errorf("stderr missing backup notice: %q", r.Stderr)
	}
}

func TestRcpProsePortWorktreeSyncMaterializesPostMergeHook(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortWorktreeFlow)
	e.mustSync()
	info, err := os.Stat(e.postMergeHook())
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("managed post-merge hook should materialize: %v", err)
	}
	if info.Mode()&0o111 == 0 {
		t.Errorf("post-merge hook must be executable for Git, mode %v", info.Mode())
	}
	content := ReadFile(t, e.postMergeHook())
	// One CLI call, no policy of its own.
	rcpProsePortWantIn(t, content, `exec "$cli" worktree-cleanup`, "|| exit 0")
	rcpProsePortWantNotIn(t, content, "__WORKTREE_")
}

// A missing CLI never breaks an already-merged merge. A present CLI without a
// sync snapshot exits 2 by design: worktree-cleanup is fail-closed.
func TestRcpProsePortWorktreePostMergeHookFailsOpenWithoutACLI(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortWorktreeFlow)
	e.mustSync()
	emptyHome := filepath.Join(e.base, "no-cli-home")
	mustMkdir(t, emptyHome)
	cmd := exec.Command("sh", e.postMergeHook())
	cmd.Dir = e.root
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + emptyHome, "AI_SPECS_HOME=" + emptyHome}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("hook must fail open and never break the merge: %v\n%s", err, out)
	}
}

func TestRcpProsePortWorktreeSyncPreservesAnExistingUserPostMergeHook(t *testing.T) {
	e := rcpProsePortNew(t)
	WriteFile(t, e.postMergeHook(), "#!/bin/sh\necho user hook\n")
	e.add(rcpProsePortWorktreeFlow)
	r := e.mustSync()
	if got := ReadFile(t, e.postMergeHook()); got != "#!/bin/sh\necho user hook\n" {
		t.Errorf("user post-merge hook changed: %q", got)
	}
	rcpProsePortWantIn(t, r.Stderr, "preserved .git/hooks/post-merge")
}

func TestRcpProsePortWorktreePostMergeHookCarriesNoConfigAndTheSnapshotDoes(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortWorktreeFlow)
	e.setConfig(`worktrees_dir = ".worktrees"`, `worktrees_dir = "custom-wt"`)
	e.setConfig(`integration_branch = "main"`, `integration_branch = "trunk"`)
	e.setConfig(`[recipes.worktree-flow.config]`, "[recipes.worktree-flow.config]\nrepo_topology = \"monorepo-submodules\"")
	e.mustSync()
	content := ReadFile(t, e.postMergeHook())
	rcpProsePortWantNotIn(t, content, "__WORKTREE_", "custom-wt")
	for key, want := range map[string]string{"worktrees_dir": "custom-wt", "integration_branch": "trunk", "repo_topology": "monorepo-submodules"} {
		if got := e.snapshot(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestRcpProsePortWorktreePostMergeHookAndSnapshotCarryCatalogDefaults(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortWorktreeFlow)
	e.mustSync()
	rcpProsePortWantNotIn(t, ReadFile(t, e.postMergeHook()), "__WORKTREE_")
	for key, want := range map[string]string{"worktrees_dir": ".worktrees", "integration_branch": "main", "repo_topology": "auto"} {
		if got := e.snapshot(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func rcpProsePortGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// A linked worktree's `.git` is a gitfile: the hook must land in the shared hooks dir.
func TestRcpProsePortWorktreePostMergeHookMaterializesInLinkedWorktree(t *testing.T) {
	e := rcpProsePortNew(t)
	hold := TempDir(t)
	main := filepath.Join(hold, "main")
	mustMkdir(t, main)
	rcpProsePortGit(t, main, "init", "-q")
	WriteFile(t, filepath.Join(main, "README.md"), "main\n")
	rcpProsePortGit(t, main, "add", "-A")
	rcpProsePortGit(t, main, "commit", "-qm", "init")
	rcpProsePortGit(t, main, "checkout", "-q", "-B", "main")
	wt := filepath.Join(hold, "wt")
	rcpProsePortGit(t, main, "worktree", "add", "-q", "-b", "feat", wt)

	rcpProsePortManifest(t, wt)
	if r := e.run(wt, "recipe", "add", rcpProsePortWorktreeFlow); r.Code != 0 {
		t.Fatalf("recipe add exit %d: %s", r.Code, r.Output())
	}
	if r := e.run(wt, "sync"); r.Code != 0 {
		t.Fatalf("sync exit %d: %s", r.Code, r.Output())
	}
	hook := filepath.Join(main, ".git", "hooks", "post-merge")
	info, err := os.Stat(hook)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("hook must materialize in the shared git dir: %v", err)
	}
	if info.Mode()&0o111 == 0 {
		t.Errorf("hook is not executable, mode %v", info.Mode())
	}
}

func TestRcpProsePortWorktreePostMergeHookExecsTheCleanupVerb(t *testing.T) {
	e := rcpProsePortNew(t)
	rcpProsePortGit(t, e.base, "init", "-q", e.root)
	e.add(rcpProsePortWorktreeFlow)
	e.setConfig(`worktrees_dir = ".worktrees"`, `worktrees_dir = "custom-wt"`)
	e.setConfig(`integration_branch = "main"`, `integration_branch = "trunk"`)
	e.mustSync()
	rcpProsePortWantMissing(t, e.cleanupOverride(), "the cleanup override is retired")
	rcpProsePortWantIn(t, ReadFile(t, e.postMergeHook()), `exec "$cli" worktree-cleanup`)
}

// --- test_worktree_flow_recipe.py: WorktreeFlowGoldenContentTests ---

func TestRcpProsePortWorktreeSkillMentionsSDDArtifactPhases(t *testing.T) {
	rcpProsePortWantIn(t, rcpProsePortCatalog(t, "worktree-flow", "skills", "worktree-flow", "SKILL.md"), "SDD artifact phases")
}

func TestRcpProsePortWorktreeRepoTopologyConfigIsDocumentedAsDeprecatedAlias(t *testing.T) {
	text := rcpProsePortCatalog(t, "worktree-flow", "recipe.toml")
	rcpProsePortWantIn(t, text, "[config.repo_topology]", "[project].repo_topology")
	rcpProsePortWantIn(t, strings.ToLower(text), "deprecated")
}

func TestRcpProsePortWorktreeNewDocumentsTheSubmoduleCreateContract(t *testing.T) {
	text := rcpProsePortCatalog(t, "worktree-flow", "commands", "worktree-new.md")
	rcpProsePortWantIn(t, text, "git -C", "worktrees_dir", "<subrepo>-<slug>", "show-toplevel", "submodule update --init")
	rcpProsePortWantIn(t, strings.ToLower(text), "longest")
}

func TestRcpProsePortWorktreeNewRequiresAnExplicitSubrepoFromTheSuperrepo(t *testing.T) {
	text := rcpProsePortCatalog(t, "worktree-flow", "commands", "worktree-new.md")
	lower := strings.ToLower(text)
	rcpProsePortWantIn(t, text, "explicit", "git worktree add")
	rcpProsePortWantIn(t, strings.ReplaceAll(lower, "hard error", "hard-error"), "hard-error")
	rcpProsePortWantIn(t, lower, "not infer")
}

func TestRcpProsePortWorktreeNewDocumentsOwnerVersusPlanningRoot(t *testing.T) {
	text := rcpProsePortCatalog(t, "worktree-flow", "commands", "worktree-new.md")
	rcpProsePortWantIn(t, text, "superproject")
	rcpProsePortWantIn(t, strings.ToLower(text), "planning root", "owner", "planning")
}

func TestRcpProsePortWorktreeNewIsGeneratedMarkdownNotAnExecutableHelper(t *testing.T) {
	text := rcpProsePortCatalog(t, "worktree-flow", "commands", "worktree-new.md")
	rcpProsePortWantNotIn(t, text, "#!/")
	rcpProsePortWantMissing(t, filepath.Join(repoRoot, "catalog", "recipes", "worktree-flow", "bin", "worktree-new"),
		"no executable /worktree-new helper may be added")
}

func TestRcpProsePortWorktreeSkillDocumentsRequestContextAndNoHelper(t *testing.T) {
	skill := rcpProsePortCatalog(t, "worktree-flow", "skills", "worktree-flow", "SKILL.md")
	rcpProsePortWantIn(t, skill, "resolve_request_context", "planning_root", "explicit")
	rcpProsePortWantNotIn(t, skill, "bin/worktree-new")
}

func TestRcpProsePortWorktreeBriefWorkflowRulesRequireAWhichRepoCheck(t *testing.T) {
	raw := rcpProsePortCatalog(t, "worktree-flow", "recipe.toml")
	m := regexp.MustCompile(`(?s)\[provides\.brief\]\s*workflow_rules = \[(.*?)\n\]`).FindStringSubmatch(raw)
	if m == nil {
		t.Fatal("recipe.toml has no [provides.brief] workflow_rules")
	}
	rcpProsePortWantIn(t, strings.ToLower(m[1]), "which")
	rcpProsePortWantIn(t, m[1], "show-toplevel", "monorepo-submodules")
}

func TestRcpProsePortWorktreeSkillCreateBlockMatchesTheWorktreeNewContract(t *testing.T) {
	skill := rcpProsePortCatalog(t, "worktree-flow", "skills", "worktree-flow", "SKILL.md")
	rcpProsePortWantIn(t, skill, `git -C "$super_root" rev-parse --show-toplevel`, "<worktrees_dir>")
	// A hardcoded ".worktrees/<subrepo>" create path recreates the original bug.
	rcpProsePortWantNotIn(t, skill, "$super_abs/.worktrees/", "git worktree add .worktrees/")
}

func TestRcpProsePortWorktreeRecipeBriefFragmentIsConfigAware(t *testing.T) {
	raw := rcpProsePortCatalog(t, "worktree-flow", "recipe.toml")
	rcpProsePortWantIn(t, raw, "{config.gate_mode}")
	rcpProsePortWantNotIn(t, raw, rcpProsePortUnconditional, "WORKTREE_GATE_MODE=off")
}

func TestRcpProsePortProjectManifestRuntimeFlowHasNoUnconditionalWorktreeRule(t *testing.T) {
	text := ReadFile(t, filepath.Join(repoRoot, "ai-specs", "ai-specs.toml"))
	rcpProsePortWantNotIn(t, text, "Artifact phases and implementation phases run in a dedicated worktree when they write files.")
}

func TestRcpProsePortWorktreeRecipeRegistersTheManagedPostMergeTemplate(t *testing.T) {
	raw := rcpProsePortCatalog(t, "worktree-flow", "recipe.toml")
	for _, block := range strings.Split(raw, "[[provides.templates]]")[1:] {
		if !strings.Contains(block, `target = ".git/hooks/post-merge"`) {
			continue
		}
		rcpProsePortWantIn(t, block, `source = "templates/post-merge.sh"`, `condition = "not_exists"`)
		return
	}
	t.Fatal(`no [[provides.templates]] targets ".git/hooks/post-merge"`)
}

// --- test_git_pr_flow_recipe.py: GitPrFlowRecipeTests ---

// The provider is a config key of the unified recipe (C1), defaulting to github.
func TestRcpProsePortGitPRFlowHasProviderConfigDefaultingToGithub(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortGitPRFlow)
	manifest := ReadFile(t, e.manifestPath())
	_, section, ok := strings.Cut(manifest, "[recipes.vcs-flow.config]")
	if !ok {
		t.Fatalf("recipe add must write the config section for config-field recipes:\n%s", manifest)
	}
	rcpProsePortWantIn(t, section, `provider = "github"`)
}

func TestRcpProsePortGitPRFlowValidatesAndDeclaresTheCapability(t *testing.T) {
	e := rcpProsePortNew(t)
	r := e.add(rcpProsePortGitPRFlow)
	rcpProsePortWantIn(t, r.Stdout, "Recipe 'vcs-flow' added to the manifest.", "- skills: vcs-merge-workflow", "- commands: pr-create")
	e.mustSync()
}

func TestRcpProsePortGitPRFlowBriefSurfacesPostMergeSyncAndCleanup(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortGitPRFlow)
	e.mustSync()
	var ffOnly, cleanup bool
	for _, line := range strings.Split(ReadFile(t, e.path("AGENTS.md")), "\n") {
		lower := strings.ToLower(line)
		ffOnly = ffOnly || strings.Contains(lower, "ff-only")
		cleanup = cleanup || (strings.Contains(lower, "worktree") && strings.Contains(lower, "merged"))
	}
	if !ffOnly {
		t.Error("post-merge base-sync workflow_rule missing (git pull --ff-only)")
	}
	if !cleanup {
		t.Error("post-merge cleanup workflow_rule missing")
	}
}

func TestRcpProsePortGitPRFlowMaterializesSkillAndCommandButNoDoc(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortGitPRFlow)
	e.mustSync()
	rcpProsePortWantFile(t, e.skill(rcpProsePortGitPRFlow, "vcs-merge-workflow"), "bundled skill")
	rcpProsePortWantFile(t, filepath.Join(e.cache(), "commands", "pr-create.md"), "command pr-create")
	rcpProsePortWantMissing(t, e.path("ai-specs", "recipes", rcpProsePortGitPRFlow, "README.md"), "the recipe doc stays in the catalog")
}

func TestRcpProsePortGitPRFlowDoesNotStagePremergeGuardianIntoTheProject(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(rcpProsePortGitPRFlow)
	e.mustSync()
	rcpProsePortWantMissing(t, e.path("ai-specs", "bin", "premerge_guardian.py"), "no in-project guardian")
	// The VCS skill must not carry or invoke the Plan Build artifact guardian.
	rcpProsePortWantNotIn(t, ReadFile(t, e.skill(rcpProsePortGitPRFlow, "vcs-merge-workflow")),
		"premerge_guardian.py", "ai-specs/bin/premerge_guardian.py")
}

// The canonical guardian is the native `ai-specs gates premerge`; the Python copy is gone.
func TestRcpProsePortCanonicalGuardianIsTheNativeGate(t *testing.T) {
	rcpProsePortWantMissing(t, filepath.Join(repoRoot, "lib", "_internal", "premerge_guardian.py"), "the Python guardian is retired")
	rcpProsePortWantFile(t, filepath.Join(repoRoot, "internal", "gates", "gates.go"), "the native guardian")
}

// --- test_git_pr_flow_recipe.py: GitPrFlowGoldenContentTests ---

func rcpProsePortSkill(t *testing.T) string {
	t.Helper()
	return rcpProsePortCatalog(t, rcpProsePortGitPRFlow, "skills", "vcs-merge-workflow", "SKILL.md")
}

func TestRcpProsePortGitSkillDoesNotRequireAnOpenspecChangeFolder(t *testing.T) {
	rcpProsePortWantNotIn(t, rcpProsePortSkill(t), "openspec/changes/<slug>/")
}

func TestRcpProsePortGitSkillDoesNotOwnTheArchiveTail(t *testing.T) {
	rcpProsePortWantNotIn(t, rcpProsePortSkill(t), "archive and record SDD/OpenSpec artifacts")
}

func TestRcpProsePortGitSkillDoesNotInvokeThePremergeGuardian(t *testing.T) {
	rcpProsePortWantNotIn(t, rcpProsePortSkill(t), "premerge_guardian.py")
}

func TestRcpProsePortGitSkillPointsArtifactOwnershipAtPlanBuild(t *testing.T) {
	rcpProsePortWantIn(t, rcpProsePortSkill(t), "Artifact ownership", "plan-build-flow")
}

func TestRcpProsePortGitSkillInvokesTheTrackerCardGateBeforeMerge(t *testing.T) {
	skill := rcpProsePortSkill(t)
	rcpProsePortWantIn(t, skill, "ai-specs tracker-card-gate", "--root <planning-root>", "--checkpoint pre-merge")
	rcpProsePortWantNotIn(t, skill, "tracker-card-gate.sh", "tracker_ledger_host.py", "premerge_guardian.py")
}

func TestRcpProsePortGitSkillRequiresTheNativePostMergeCleanupSequence(t *testing.T) {
	skill := rcpProsePortSkill(t)
	rcpProsePortWantIn(t, skill, "ai-specs worktree-cleanup", "git pull --ff-only", "base sync is deliberately LAST")
	rcpProsePortWantNotIn(t, skill, "worktree-cleanup.sh")
}

// The prose order must match what the Go command does: the remote branch goes
// before the local one so an unreachable remote leaves a retry handle, and the
// base sync runs last. Asserting presence alone cannot catch a reorder.
func TestRcpProsePortGitSkillDocumentsTheImplementedCleanupOrder(t *testing.T) {
	skill := rcpProsePortSkill(t)
	owns := strings.Index(skill, "The cleanup command owns, in this order,")
	if owns <= 0 {
		t.Fatal("cleanup ownership sentence is missing")
	}
	end := min(owns+400, len(skill))
	sentence := rcpProsePortFlow(skill[owns:end])
	prev := -1
	for _, step := range []string{"merged-worktree removal", "remote branch deletion", "local branch removal"} {
		pos := strings.Index(sentence, step)
		if pos < 0 {
			t.Fatalf("cleanup step not documented: %s", step)
		}
		if pos < prev {
			t.Fatalf("documented cleanup order does not match the implementation at %q", step)
		}
		prev = pos
	}
	if strings.Index(skill, "local branch removal") >= strings.Index(skill, "git pull --ff-only") {
		t.Error("base sync must be documented after branch cleanup")
	}
}

func TestRcpProsePortGitSkillRejectsPathPresenceAsMergeEvidence(t *testing.T) {
	skill := rcpProsePortSkill(t)
	rcpProsePortWantNotIn(t, skill, "path-presence proof")
	rcpProsePortWantIn(t, skill, "A same-named path existing on the base is not evidence")
}

func TestRcpProsePortGitSkillNeverRecommendsDeleteBranch(t *testing.T) {
	skill := rcpProsePortSkill(t)
	rcpProsePortWantNotIn(t, skill, "--delete-branch")
	// The rule survives a reflow: asserted on whitespace-collapsed text.
	rcpProsePortWantIn(t, rcpProsePortFlow(skill),
		"without asking the hosting provider to delete",
		"Do not use hosting-provider source-branch deletion for this layout")
}

func TestRcpProsePortGitSkillClassifiesProtectedHeads(t *testing.T) {
	rcpProsePortWantIn(t, rcpProsePortSkill(t), "Head branch class", "development", "staging", "Protected heads")
}

func TestRcpProsePortGitSkillPreflightChecksDeleteBranchOnMerge(t *testing.T) {
	// The GitHub-only preflight lives in the GitHub adapter, not the shared skill.
	rcpProsePortWantIn(t, rcpProsePortCatalog(t, rcpProsePortGitPRFlow, "skills", "vcs-merge-workflow", "adapters", "github.md"), "delete_branch_on_merge",
		"gh api -X PATCH repos/$REPO -f delete_branch_on_merge=false")
}

func TestRcpProsePortGitSkillPrefersReleaseHeadForMain(t *testing.T) {
	rcpProsePortWantIn(t, rcpProsePortSkill(t), "release/v")
}

// --- test_git_pr_flow_recipe.py: GitPrFlowAccountExtractionTests ---

var rcpProsePortAwkRe = regexp.MustCompile(`(?s)awk\s+'([^']*)'`)

const rcpProsePortAwkAnchor = "Active account: true"

// rcpProsePortAwk returns every single-quoted awk program in text containing the anchor.
func rcpProsePortAwk(t *testing.T, text string) []string {
	t.Helper()
	var found []string
	for _, m := range rcpProsePortAwkRe.FindAllStringSubmatch(text, -1) {
		if strings.Contains(m[1], rcpProsePortAwkAnchor) {
			found = append(found, m[1])
		}
	}
	if len(found) == 0 {
		t.Fatalf("no awk snippet containing %q", rcpProsePortAwkAnchor)
	}
	return found
}

func rcpProsePortNormalize(script string) string {
	lines := strings.Split(strings.TrimSpace(script), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.Join(lines, "\n")
}

func rcpProsePortActive(t *testing.T, script, status string) string {
	t.Helper()
	cmd := exec.Command("awk", script)
	cmd.Stdin = strings.NewReader(status)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("awk failed: %v", err)
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return first
}

func rcpProsePortAccountAwk(t *testing.T) string {
	t.Helper()
	return rcpProsePortAwk(t, rcpProsePortCatalog(t, rcpProsePortGitPRFlow, "skills", "vcs-merge-workflow", "adapters", "github.md"))[0]
}

func TestRcpProsePortAccountAwkExtractsTheActiveAccount(t *testing.T) {
	awk := rcpProsePortAccountAwk(t)
	for _, tc := range []struct{ name, status, want string }{
		{"single annotated account returns clean name",
			"github.com\n  \u2713 Logged in to github.com account solo (keyring)\n  - Active account: true\n  - Git operations protocol: https\n", "solo"},
		{"unannotated login returns account",
			"github.com\n  \u2713 Logged in to github.com account solo\n  - Active account: true\n", "solo"},
		{"multi account returns the active one",
			"github.com\n  \u2713 Logged in to github.com account alice (keyring)\n  - Active account: false\n\n" +
				"  \u2713 Logged in to github.com account bob (keyring)\n  - Active account: true\n", "bob"},
		{"without active marker returns nothing",
			"github.com\n  \u2713 Logged in to github.com account alice (keyring)\n  - Active account: false\n", ""},
		{"multi host returns the first active account",
			"github.com\n  \u2713 Logged in to github.com account alice (keyring)\n  - Active account: true\n\n" +
				"ghe.example.com\n  \u2713 Logged in to ghe.example.com account bob (keyring)\n  - Active account: true\n", "alice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := rcpProsePortActive(t, awk, tc.status); got != tc.want {
				t.Errorf("active account = %q, want %q", got, tc.want)
			}
		})
	}
}

// Regression: offsets drifted with the match text; require the token following `account`.
func TestRcpProsePortAccountAwkUsesFieldExtractionNotLiteralOffsets(t *testing.T) {
	awk := rcpProsePortAccountAwk(t)
	rcpProsePortWantNotIn(t, awk, "RSTART", "RLENGTH")
	rcpProsePortWantIn(t, awk, `$i == "account"`)
}

// The command and the skill both read, then re-read after `gh auth switch`.
func TestRcpProsePortAccountAwkAllCopiesShareTheSameExtraction(t *testing.T) {
	seen := map[string]bool{}
	n := 0
	for _, text := range []string{
		rcpProsePortCatalog(t, rcpProsePortGitPRFlow, "skills", "vcs-merge-workflow", "adapters", "github.md"),
	} {
		for _, script := range rcpProsePortAwk(t, text) {
			seen[rcpProsePortNormalize(script)] = true
			n++
		}
	}
	if n < 1 {
		t.Errorf("found %d awk copies, want at least 1 in the GitHub adapter", n)
	}
	if len(seen) != 1 {
		t.Errorf("awk copies diverge: %d distinct programs", len(seen))
	}
}
