// Ported from tests/test_agents_render_brief_fragments.py (slice 10M, lines 542-1088):
// brief-mode validation, the MCP description override, VCS fragment isolation, the
// repo topology line, the gate-mode brief and the end-to-end render cases. Every test
// drives `sync` through the process boundary against an isolated catalog.
package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// fragModePortSection is one [provides.brief] section; items are plain strings.
type fragModePortSection struct {
	name  string
	items []string
}

// fragModePortRecipe builds a minimal catalog recipe.toml.
func fragModePortRecipe(id string, caps []string, sections ...fragModePortSection) string {
	var b strings.Builder
	b.WriteString("[recipe]\nid = " + strconv.Quote(id) + "\nname = " + strconv.Quote(id) +
		"\ndescription = " + strconv.Quote("test recipe "+id) + "\nversion = \"1.0.0\"\n")
	for _, c := range caps {
		b.WriteString("\n[[capabilities]]\nid = " + strconv.Quote(c) + "\n")
	}
	if len(sections) > 0 {
		b.WriteString("\n[provides.brief]\n")
		for _, s := range sections {
			quoted := make([]string, len(s.items))
			for i, item := range s.items {
				quoted[i] = strconv.Quote(item)
			}
			b.WriteString(s.name + " = [" + strings.Join(quoted, ", ") + "]\n")
		}
	}
	return b.String()
}

func fragModePortRules(items ...string) fragModePortSection {
	return fragModePortSection{name: "workflow_rules", items: items}
}

type fragModePortEnv struct {
	t       *testing.T
	project string
	home    string
}

func fragModePortNew(t *testing.T) *fragModePortEnv {
	t.Helper()
	return &fragModePortEnv{t: t, project: TempProject(t, "fragmodeport", "claude"), home: IsolatedHome(t, true)}
}

func (e *fragModePortEnv) manifest(body string) {
	e.t.Helper()
	WriteFile(e.t, filepath.Join(e.project, "ai-specs", "ai-specs.toml"), body)
}

// seed writes one catalog recipe as a REAL directory. The home catalog starts as a
// symlink to the repository catalog and each recipe as a symlink into it, so both
// are materialized first: a write through either would edit the repository.
func (e *fragModePortEnv) seed(id, toml string) {
	e.t.Helper()
	catalog := filepath.Join(e.home, "catalog")
	if target, err := os.Readlink(catalog); err == nil {
		if err := os.Remove(catalog); err != nil {
			e.t.Fatalf("unlinking catalog: %v", err)
		}
		mustMkdir(e.t, catalog)
		entries, err := os.ReadDir(target)
		if err != nil {
			e.t.Fatalf("reading catalog %s: %v", target, err)
		}
		for _, entry := range entries {
			src, dst := filepath.Join(target, entry.Name()), filepath.Join(catalog, entry.Name())
			if entry.Name() != "recipes" {
				if err := os.Symlink(src, dst); err != nil {
					e.t.Fatalf("linking %s: %v", dst, err)
				}
				continue
			}
			mustMkdir(e.t, dst)
			recipes, err := os.ReadDir(src)
			if err != nil {
				e.t.Fatalf("reading recipes %s: %v", src, err)
			}
			for _, r := range recipes {
				if err := os.Symlink(filepath.Join(src, r.Name()), filepath.Join(dst, r.Name())); err != nil {
					e.t.Fatalf("linking recipe %s: %v", r.Name(), err)
				}
			}
		}
	}
	rdir := filepath.Join(catalog, "recipes", id)
	if info, err := os.Lstat(rdir); err == nil && info.Mode()&os.ModeSymlink != 0 {
		if err := os.Remove(rdir); err != nil {
			e.t.Fatalf("unlinking recipe %s: %v", id, err)
		}
	}
	PopulateCatalog(e.t, e.home, id, toml)
}

func (e *fragModePortEnv) sync() Result {
	e.t.Helper()
	return RunWith(e.t, e.project, Options{Home: e.home}, "sync")
}

// mustSync fails the test unless sync exits 0.
func (e *fragModePortEnv) mustSync() {
	e.t.Helper()
	if r := e.sync(); r.Code != 0 {
		e.t.Fatalf("sync exit = %d, want 0:\n%s", r.Code, r.Output())
	}
}

func (e *fragModePortEnv) agentsPath() string { return filepath.Join(e.project, "AGENTS.md") }

func (e *fragModePortEnv) agents() string {
	if data, err := os.ReadFile(e.agentsPath()); err == nil {
		return string(data)
	}
	return ""
}

// fragModePortSectionText returns the body of one `## title` section, or "".
func fragModePortSectionText(text, title string) string {
	marker := "## " + title + "\n"
	start := strings.Index(text, marker)
	if start < 0 {
		return ""
	}
	tail := text[start+len(marker):]
	if end := strings.Index(tail, "\n## "); end >= 0 {
		return tail[:end]
	}
	return tail
}

func fragModePortWantIn(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func fragModePortWantNotIn(t *testing.T, text string, unwanted ...string) {
	t.Helper()
	for _, bad := range unwanted {
		if strings.Contains(text, bad) {
			t.Errorf("unexpected %q in:\n%s", bad, text)
		}
	}
}

// ---------------------------------------------------------------------------
// ValidateBriefModesTests

func fragModePortSyncBrief(t *testing.T, briefBody string) Result {
	t.Helper()
	e := fragModePortNew(t)
	e.manifest("[project]\nname = 'p'\n\n[agents]\nenabled = ['claude']\n\n" + briefBody)
	return e.sync()
}

func TestFragModePortValidModesAreAccepted(t *testing.T) {
	for _, mode := range []string{"append", "replace"} {
		t.Run(mode, func(t *testing.T) {
			if r := fragModePortSyncBrief(t, "[brief]\nworkflow_rules_mode = '"+mode+"'\n"); r.Code != 0 {
				t.Fatalf("exit = %d, want 0:\n%s", r.Code, r.Output())
			}
		})
	}
}

func TestFragModePortUnknownModeFailsNamingTheKey(t *testing.T) {
	r := fragModePortSyncBrief(t, "[brief]\nworkflow_rules_mode = 'merge'\n")
	if r.Code == 0 {
		t.Fatalf("exit = 0, want non-zero:\n%s", r.Output())
	}
	fragModePortWantIn(t, r.Stderr, "workflow_rules_mode")
}

func TestFragModePortUnknownModeErrorMentionsValidValues(t *testing.T) {
	r := fragModePortSyncBrief(t, "[brief]\ncontext_sources_mode = 'upsert'\n")
	if r.Code == 0 {
		t.Fatalf("exit = 0, want non-zero:\n%s", r.Output())
	}
	if !strings.Contains(r.Stderr, "append") && !strings.Contains(r.Stderr, "replace") {
		t.Errorf("stderr names neither valid value: %q", r.Stderr)
	}
}

func TestFragModePortBriefWithoutModeKeysOrEmptyIsAccepted(t *testing.T) {
	for name, body := range map[string]string{
		"no mode keys": "[brief]\nworkflow_rules = ['rule.']\n",
		"empty brief":  "",
	} {
		t.Run(name, func(t *testing.T) {
			if r := fragModePortSyncBrief(t, body); r.Code != 0 {
				t.Fatalf("exit = %d, want 0:\n%s", r.Code, r.Output())
			}
		})
	}
}

// ---------------------------------------------------------------------------
// McpDescriptionsOverrideFillsGapTests

type fragModePortDesc struct{ server, text string }

// fragModePortSyncMcp mirrors _sync_mcp: recipes seed [provides.brief].mcp_descriptions,
// the manifest optionally overrides, and the ## Runtime MCPs section is returned.
func fragModePortSyncMcp(t *testing.T, recipes map[string][]fragModePortDesc, order []string,
	override map[string]string, servers map[string]string, serverOrder []string) string {
	t.Helper()
	e := fragModePortNew(t)
	for _, id := range order {
		var items []string
		for _, d := range recipes[id] {
			items = append(items, "{ key = "+strconv.Quote(d.server)+", text = "+strconv.Quote(d.text)+" }")
		}
		toml := fragModePortRecipe(id, nil)
		toml += "\n[provides.brief]\nmcp_descriptions = [" + strings.Join(items, ", ") + "]\n"
		e.seed(id, toml)
	}
	var b strings.Builder
	b.WriteString("[project]\nname = 'p'\n\n[agents]\nenabled = ['claude']\n")
	if len(override) > 0 {
		b.WriteString("[brief.mcp_descriptions]\n")
		for server, desc := range override {
			b.WriteString(server + " = " + strconv.Quote(desc) + "\n")
		}
	}
	for _, server := range serverOrder {
		b.WriteString("\n[mcp." + server + "]\n" + servers[server])
	}
	for _, id := range order {
		b.WriteString("\n[recipes." + id + "]\nenabled = true\n")
	}
	e.manifest(b.String())
	e.mustSync()
	return fragModePortSectionText(e.agents(), "Runtime MCPs")
}

const fragModePortNpx = "command = 'npx'\nargs = ['-y', '@t/m']\n"

func TestFragModePortMcpProjectOverrideWins(t *testing.T) {
	section := fragModePortSyncMcp(t,
		map[string][]fragModePortDesc{"recipe-a": {{"trello", "Recipe default."}}}, []string{"recipe-a"},
		map[string]string{"trello": "Project override."},
		map[string]string{"trello": fragModePortNpx}, []string{"trello"})
	fragModePortWantIn(t, section, "Project override.")
	fragModePortWantNotIn(t, section, "Recipe default.")
}

func TestFragModePortMcpRecipeFillsGap(t *testing.T) {
	section := fragModePortSyncMcp(t,
		map[string][]fragModePortDesc{"recipe-a": {{"trello", "Recipe default."}}}, []string{"recipe-a"},
		nil, map[string]string{"trello": fragModePortNpx}, []string{"trello"})
	fragModePortWantIn(t, section, "Recipe default.")
}

func TestFragModePortMcpWithoutDescriptionsDoesNotCrash(t *testing.T) {
	section := fragModePortSyncMcp(t, nil, nil, nil,
		map[string]string{"vault": "command = 'npx'\nargs = ['-y', '@v']\n"}, []string{"vault"})
	fragModePortWantIn(t, section, "vault")
}

func TestFragModePortMcpMultiRecipeNonOverlappingKeys(t *testing.T) {
	section := fragModePortSyncMcp(t,
		map[string][]fragModePortDesc{
			"recipe-a": {{"trello", "Trello desc."}},
			"recipe-b": {{"engram", "Engram desc."}},
		}, []string{"recipe-a", "recipe-b"}, nil,
		map[string]string{
			"trello": "command = 'npx'\nargs = ['-y', '@t']\n",
			"engram": "command = 'npx'\nargs = ['-y', '@e']\n",
		}, []string{"trello", "engram"})
	fragModePortWantIn(t, section, "Trello desc.", "Engram desc.")
}

func TestFragModePortMcpOverrideDoesNotAffectOtherServers(t *testing.T) {
	section := fragModePortSyncMcp(t,
		map[string][]fragModePortDesc{
			"recipe-a": {{"trello", "Recipe trello."}, {"engram", "Recipe engram."}},
		}, []string{"recipe-a"},
		map[string]string{"trello": "Project trello."},
		map[string]string{
			"trello": "command = 'npx'\nargs = ['-y', '@t']\n",
			"engram": "command = 'npx'\nargs = ['-y', '@e']\n",
		}, []string{"trello", "engram"})
	fragModePortWantIn(t, section, "Project trello.", "Recipe engram.")
	fragModePortWantNotIn(t, section, "Recipe trello.")
}

// ---------------------------------------------------------------------------
// EndToEndRenderTests

func TestFragModePortRuntimeBriefMarkerSuppressesRegeneration(t *testing.T) {
	e := fragModePortNew(t)
	e.seed("wf", fragModePortRecipe("wf", nil, fragModePortRules("New fragment.")))
	e.manifest("[project]\nname = 'test'\n\n[recipes.wf]\nenabled = true\n")
	existing := "# Existing\n<!-- ai-specs:runtime-brief -->\nHand-written content.\n"
	WriteFile(t, e.agentsPath(), existing)
	e.mustSync()
	if got := e.agents(); got != existing {
		t.Errorf("AGENTS.md rewritten:\n%s", got)
	}
}

func TestFragModePortIdempotentRenderWithFragments(t *testing.T) {
	e := fragModePortNew(t)
	e.seed("wf", fragModePortRecipe("wf", nil,
		fragModePortRules("Do not push to `{config.integration_branch}` without a PR.")))
	e.manifest("[project]\nname = 'test'\n\n[brief]\n\n" +
		"[recipes.wf]\nenabled = true\n[recipes.wf.config]\nintegration_branch = 'main'\n")
	e.mustSync()
	first := e.agents()
	e.mustSync()
	if second := e.agents(); first != second {
		t.Errorf("second sync changed AGENTS.md:\n--- first\n%s\n--- second\n%s", first, second)
	}
}

func TestFragModePortEmptyBriefPopulatedByRecipeFragments(t *testing.T) {
	e := fragModePortNew(t)
	e.seed("wf", fragModePortRecipe("wf", nil, fragModePortRules("Create a worktree.", "Do not merge directly.")))
	e.manifest("[project]\nname = 'test'\n\n" +
		"[brief]\nintro = 'Test project.'\npurpose = 'For testing.'\n\n[recipes.wf]\nenabled = true\n")
	e.mustSync()
	fragModePortWantIn(t, e.agents(), "Create a worktree.", "Do not merge directly.")
}

func TestFragModePortNoFragmentsBackwardCompat(t *testing.T) {
	e := fragModePortNew(t)
	e.seed("wf", fragModePortRecipe("wf", nil))
	e.manifest("[project]\nname = 'test'\n\n[brief]\nworkflow_rules = ['Static rule.']\n\n[recipes.wf]\nenabled = true\n")
	e.mustSync()
	fragModePortWantIn(t, e.agents(), "Static rule.")
}

func TestFragModePortReplaceModeInFullRender(t *testing.T) {
	e := fragModePortNew(t)
	e.seed("wf", fragModePortRecipe("wf", nil, fragModePortRules("Recipe rule — should not appear.")))
	e.manifest("[project]\nname = 'test'\n\n" +
		"[brief]\nworkflow_rules_mode = 'replace'\nworkflow_rules = ['Only this rule.']\n\n[recipes.wf]\nenabled = true\n")
	e.mustSync()
	agents := e.agents()
	fragModePortWantIn(t, agents, "Only this rule.")
	fragModePortWantNotIn(t, agents, "Recipe rule — should not appear.")
}

func TestFragModePortInvalidModeFailsFullRender(t *testing.T) {
	e := fragModePortNew(t)
	e.manifest("[project]\nname = 'test'\n\n[brief]\nworkflow_rules_mode = 'invalid_mode'\n")
	if r := e.sync(); r.Code == 0 {
		t.Fatalf("exit = 0, want non-zero:\n%s", r.Output())
	}
}

// ---------------------------------------------------------------------------
// B6RegressionTests

func TestFragModePortMarkerSuppressesRegenerationWithRecipeFragments(t *testing.T) {
	e := fragModePortNew(t)
	e.seed("worktree-flow", fragModePortRecipe("worktree-flow", nil, fragModePortRules(
		"Create worktree for every change.",
		"Do not push to `{config.integration_branch}` without a PR.")))
	e.seed("tdd-flow", fragModePortRecipe("tdd-flow", nil,
		fragModePortRules("Write failing tests first."),
		fragModePortSection{"useful_commands", []string{"Run tests: `{config.test_command}`"}}))
	e.manifest("[project]\nname = 'test'\n\n[brief]\nintro = 'Intro.'\npurpose = 'Purpose.'\n\n" +
		"[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\nintegration_branch = 'main'\n\n" +
		"[recipes.tdd-flow]\nenabled = true\n[recipes.tdd-flow.config]\ntest_command = './tests/run.sh'\n")
	handManaged := "# Hand-Managed Brief\n<!-- ai-specs:runtime-brief -->\n" +
		"This content is hand-written and MUST NOT be replaced.\n"
	WriteFile(t, e.agentsPath(), handManaged)
	e.mustSync()
	if got := e.agents(); got != handManaged {
		t.Errorf("AGENTS.md rewritten:\n%s", got)
	}
}

func TestFragModePortIdempotencyWithConfigSubstitution(t *testing.T) {
	e := fragModePortNew(t)
	e.seed("worktree-flow", fragModePortRecipe("worktree-flow", nil, fragModePortRules(
		"Create worktree. Branch: `{config.integration_branch}`.", "Preserve unrelated changes.")))
	e.seed("git-pr-flow", fragModePortRecipe("git-pr-flow", nil,
		fragModePortRules("Use GitHub PRs to merge into `{config.base_branch}`.")))
	e.manifest("[project]\nname = 'test'\n\n[brief]\nintro = 'Test project.'\npurpose = 'Testing.'\n\n" +
		"[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\nintegration_branch = 'main'\n\n" +
		"[recipes.git-pr-flow]\nenabled = true\n[recipes.git-pr-flow.config]\nbase_branch = 'main'\n")
	e.mustSync()
	first := e.agents()
	e.mustSync()
	if second := e.agents(); first != second {
		t.Errorf("render is not idempotent:\n--- first\n%s\n--- second\n%s", first, second)
	}
}

func TestFragModePortMinimalBriefWithConfigKeySubstitution(t *testing.T) {
	e := fragModePortNew(t)
	// tdd-flow no longer ships fragments (C3); the generic {config.KEY} substitution is
	// pinned on a neutral recipe instead.
	e.seed("run-flow", fragModePortRecipe("run-flow", nil,
		fragModePortRules("Write failing tests first.", "Run the suite before committing."),
		fragModePortSection{"useful_commands", []string{"Run tests: `{config.test_command}`"}}))
	e.manifest("[project]\nname = 'test'\n\n[brief]\nintro = 'Test intro.'\npurpose = 'Test purpose.'\n\n" +
		"[recipes.run-flow]\nenabled = true\n[recipes.run-flow.config]\ntest_command = './tests/run.sh'\n")
	e.mustSync()
	agents := e.agents()
	fragModePortWantIn(t, agents, "./tests/run.sh", "Write failing tests first.",
		"Run the suite before committing.", "Run tests: `./tests/run.sh`")
	fragModePortWantNotIn(t, agents, "{config.test_command}")
}

func TestFragModePortRecipeWithoutProvidesBriefDoesNotBreakRender(t *testing.T) {
	e := fragModePortNew(t)
	e.seed("no-brief-recipe", fragModePortRecipe("no-brief-recipe", nil))
	e.seed("with-brief-recipe", fragModePortRecipe("with-brief-recipe", nil, fragModePortRules("Recipe rule.")))
	e.manifest("[project]\nname = 'test'\n\n[brief]\nworkflow_rules = ['Static manifest rule.']\n\n" +
		"[recipes.no-brief-recipe]\nenabled = true\n\n[recipes.with-brief-recipe]\nenabled = true\n")
	e.mustSync()
	agents := e.agents()
	fragModePortWantIn(t, agents, "Recipe rule.", "Static manifest rule.")
	if n := strings.Count(agents, "Static manifest rule."); n != 1 {
		t.Errorf("manifest rule appears %d times, want 1:\n%s", n, agents)
	}
}

func TestFragModePortExactStringDedupIdempotency(t *testing.T) {
	e := fragModePortNew(t)
	for _, id := range []string{"recipe-a", "recipe-b"} {
		e.seed(id, fragModePortRecipe(id, nil, fragModePortRules("Shared rule.")))
	}
	e.manifest("[project]\nname = 'test'\n\n[brief]\n\n[recipes.recipe-a]\nenabled = true\n\n[recipes.recipe-b]\nenabled = true\n")
	e.mustSync()
	first := e.agents()
	e.mustSync()
	if second := e.agents(); first != second {
		t.Errorf("not idempotent:\n--- first\n%s\n--- second\n%s", first, second)
	}
	if n := strings.Count(first, "Shared rule."); n != 1 {
		t.Errorf("shared rule appears %d times, want 1:\n%s", n, first)
	}
}

// ---------------------------------------------------------------------------
// VcsFragmentIsolationTests

// fragModePortEnable mirrors _enable and returns the ## Workflow Rules section.
func fragModePortEnable(e *fragModePortEnv, binding string, ids ...string) string {
	e.t.Helper()
	body := "[project]\nname = 'p'\n\n[agents]\nenabled = ['claude']\n"
	for _, id := range ids {
		body += "\n[recipes." + id + "]\nenabled = true\n"
	}
	if binding != "" {
		body += "\n[[bindings]]\ncapability = 'vcs-pr-flow'\nrecipe = '" + binding + "'\n"
	}
	e.manifest(body)
	e.mustSync()
	return fragModePortSectionText(e.agents(), "Workflow Rules")
}

// S6/S3: the per-provider siblings are retired; the one vcs-flow recipe is
// provider-neutral, so its workflow_rules are contributed whenever it is enabled
// and no retired id reaches the brief.
func TestFragModePortVcsFlowRulesAreProviderNeutral(t *testing.T) {
	e := fragModePortNew(t)
	e.seed("vcs-flow", fragModePortRecipe("vcs-flow", []string{"vcs-pr-flow"},
		fragModePortRules("Use the bound provider CLI for PR/MR operations.")))
	e.seed("worktree-flow", fragModePortRecipe("worktree-flow", nil, fragModePortRules("Create a worktree for every change.")))
	section := fragModePortEnable(e, "vcs-flow", "vcs-flow", "worktree-flow")
	fragModePortWantIn(t, section, "Use the bound provider CLI for PR/MR operations.", "Create a worktree for every change.")
	fragModePortWantNotIn(t, section, "Use GitHub PRs to merge.", "Use GitLab MRs to merge.", "Use Bitbucket PRs to merge.")
}

// With no VCS binding, an enabled vcs-flow still contributes its neutral rules.
func TestFragModePortNoVcsBindingKeepsVcsFlowRules(t *testing.T) {
	e := fragModePortNew(t)
	e.seed("vcs-flow", fragModePortRecipe("vcs-flow", []string{"vcs-pr-flow"},
		fragModePortRules("Use the bound provider CLI for PR/MR operations.")))
	e.seed("worktree-flow", fragModePortRecipe("worktree-flow", nil, fragModePortRules("Create a worktree for every change.")))
	section := fragModePortEnable(e, "", "vcs-flow", "worktree-flow")
	fragModePortWantIn(t, section, "Use the bound provider CLI for PR/MR operations.", "Create a worktree for every change.")
}

func TestFragModePortBoundCustomRecipeContributesOwnFragments(t *testing.T) {
	e := fragModePortNew(t)
	e.seed("my-custom-vcs", fragModePortRecipe("my-custom-vcs", []string{"vcs-pr-flow"},
		fragModePortRules("Use custom VCS flow.")))
	e.seed("git-pr-flow", fragModePortRecipe("git-pr-flow", []string{"vcs-pr-flow"},
		fragModePortRules("Use GitHub PRs to merge.")))
	e.seed("worktree-flow", fragModePortRecipe("worktree-flow", nil, fragModePortRules("Create a worktree.")))
	section := fragModePortEnable(e, "my-custom-vcs", "my-custom-vcs", "git-pr-flow", "worktree-flow")
	fragModePortWantIn(t, section, "Use custom VCS flow.", "Create a worktree.")
	fragModePortWantNotIn(t, section, "Use GitHub PRs to merge.")
}

// ---------------------------------------------------------------------------
// RepoTopologyBriefTests

// fragModePortGit runs git hermetically in dir.
func fragModePortGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, out)
	}
}

// fragModePortSuper rebuilds make_super_with_submodule (tests/test_repo_topology.py):
// a superproject with one committed, initialized submodule at apps/api, plus the
// ai-specs tree the sync needs. It returns the superproject root.
func fragModePortSuper(t *testing.T) string {
	t.Helper()
	tmp := TempDir(t)
	super := filepath.Join(tmp, "super")
	mustMkdir(t, super)
	fragModePortGit(t, super, "init", "-q", "-b", "main")
	WriteFile(t, filepath.Join(super, "README.md"), "super\n")
	WriteFile(t, filepath.Join(super, ".gitignore"), ".worktrees/\n")
	fragModePortGit(t, super, "add", "-A")
	fragModePortGit(t, super, "commit", "-qm", "init super")

	src := filepath.Join(tmp, "primary-src")
	mustMkdir(t, src)
	fragModePortGit(t, src, "init", "-q", "-b", "main")
	WriteFile(t, filepath.Join(src, "README.md"), "primary\n")
	fragModePortGit(t, src, "add", "-A")
	fragModePortGit(t, src, "commit", "-qm", "init primary")
	bare := filepath.Join(tmp, "primary.git")
	fragModePortGit(t, tmp, "clone", "-q", "--bare", src, bare)

	fragModePortGit(t, super, "-c", "protocol.file.allow=always", "submodule", "add", bare, "apps/api")
	fragModePortGit(t, super, "commit", "-qm", "add submodule apps/api")

	mustMkdir(t, filepath.Join(super, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(super, "ai-specs", "commands"))
	return super
}

// fragModePortSyncSuper syncs the superproject with the given manifest and returns AGENTS.md.
func fragModePortSyncSuper(t *testing.T, home, manifest string) string {
	t.Helper()
	super := fragModePortSuper(t)
	WriteFile(t, filepath.Join(super, "ai-specs", "ai-specs.toml"), manifest)
	if r := RunWith(t, super, Options{Home: home}, "sync"); r.Code != 0 {
		t.Fatalf("sync exit = %d, want 0:\n%s", r.Code, r.Output())
	}
	return ReadFile(t, filepath.Join(super, "AGENTS.md"))
}

func TestFragModePortRepoTopologyLineInProjectSection(t *testing.T) {
	text := fragModePortSyncSuper(t, IsolatedHome(t, true),
		"[project]\nname = 'topo'\n\n[agents]\nenabled = ['claude']\n\n[recipes.worktree-flow]\nenabled = true\n")
	fragModePortWantIn(t, text, "- **Repo topology**: `monorepo-submodules` (via auto)")
}

func TestFragModePortRepoTopologyOmittedWhenWorktreeFlowDisabled(t *testing.T) {
	text := fragModePortSyncSuper(t, IsolatedHome(t, true),
		"[project]\nname = 'topo'\n\n[agents]\nenabled = ['claude']\n\n[recipes.worktree-flow]\nenabled = false\n")
	fragModePortWantNotIn(t, text, "Repo topology")
}

func TestFragModePortRepoTopologyFromProjectFieldWithoutWorktreeFlow(t *testing.T) {
	e := fragModePortNew(t)
	e.manifest("[project]\nname = 'topo'\nrepo_topology = 'standalone'\n\n[agents]\nenabled = ['claude']\n")
	e.mustSync()
	fragModePortWantIn(t, e.agents(), "- **Repo topology**: `standalone` (via config)")
}

func TestFragModePortProjectFieldWinsOverLegacyRecipeAliasInBrief(t *testing.T) {
	text := fragModePortSyncSuper(t, IsolatedHome(t, true),
		"[project]\nname = 'topo'\nrepo_topology = 'standalone'\n\n[agents]\nenabled = ['claude']\n\n"+
			"[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\nrepo_topology = 'monorepo-apps'\n")
	fragModePortWantIn(t, text, "- **Repo topology**: `standalone` (via config)")
	fragModePortWantNotIn(t, text, "monorepo-apps")
}

// ---------------------------------------------------------------------------
// WorktreeGateModeBriefRenderTests

// fragModePortSyncGateMode runs the REAL catalog worktree-flow recipe fragments.
func fragModePortSyncGateMode(t *testing.T, mode string) string {
	t.Helper()
	e := fragModePortNew(t)
	e.manifest("[project]\nname = 'fixture'\n\n[agents]\nenabled = ['claude']\n\n" +
		"[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\ngate_mode = '" + mode + "'\n")
	e.mustSync()
	return e.agents()
}

func TestFragModePortAskModeBriefUsesUserMediatedDestinations(t *testing.T) {
	text := fragModePortSyncGateMode(t, "ask")
	fragModePortWantIn(t, text, "`gate_mode = ask`", "ask the user to choose a destination",
		"feature branch in the current checkout", "explicit protected-branch override")
	fragModePortWantNotIn(t, text, "WORKTREE_GATE_MODE=off",
		"Create a dedicated worktree for changes that write artifacts or modify code.")
}

func TestFragModePortAlwaysModeBriefRequiresDedicatedWorktree(t *testing.T) {
	fragModePortWantIn(t, fragModePortSyncGateMode(t, "always"),
		"`gate_mode = always`", "`always` requires a dedicated worktree")
}

func TestFragModePortOffModeBriefDefersToUserDirection(t *testing.T) {
	fragModePortWantIn(t, fragModePortSyncGateMode(t, "off"), "`gate_mode = off`", "where the user directs")
}
