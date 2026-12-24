// Recipe-level port tests for the unified vcs-flow recipe (ROB-6, C1/C3).
// The per-provider adapter content lives in bitbucket_pr_flow_port_test.go and
// gitlab_mr_flow_port_test.go; this file pins the manifest contract, the
// provider enum, conditional CLI deps, the brief, materialization and the shared
// skill. Behavior runs through `recipe add`, `sync` and `baseline-brief`; the
// golden checks read the catalog surfaces directly.
package blackbox

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

const vfpID = "vcs-flow"

// vfpProviders are the values of the `provider` config key.
var vfpProviders = []string{"github", "gitlab", "bitbucket"}

func vfpSkill(t *testing.T) string {
	t.Helper()
	return rcpProsePortCatalog(t, vfpID, "skills", "vcs-merge-workflow", "SKILL.md")
}

func vfpAdapter(t *testing.T, provider string) string {
	t.Helper()
	return rcpProsePortCatalog(t, vfpID, "skills", "vcs-merge-workflow", "adapters", provider+".md")
}

func vfpCommand(t *testing.T) string {
	t.Helper()
	return rcpProsePortCatalog(t, vfpID, "commands", "pr-create.md")
}

func vfpReadme(t *testing.T) string {
	t.Helper()
	return rcpProsePortCatalog(t, vfpID, "README.md")
}

var vfpFence = regexp.MustCompile("(?s)```(?:bash|sh)\n(.*?)```")

// vfpActiveLines returns the non-blank, non-comment lines of fenced bash/sh blocks.
func vfpActiveLines(text string) []string {
	var lines []string
	for _, m := range vfpFence.FindAllStringSubmatch(text, -1) {
		for _, raw := range strings.Split(m[1], "\n") {
			s := strings.TrimSpace(raw)
			if s == "" || strings.HasPrefix(s, "#") {
				continue
			}
			lines = append(lines, s)
		}
	}
	return lines
}

// vfpSynced adds vcs-flow and syncs it with the given provider and no owner check.
func vfpSynced(t *testing.T, provider string) *rcpProsePortEnv {
	t.Helper()
	e := rcpProsePortNew(t)
	e.add(vfpID)
	if provider != "github" {
		// recipe add already writes the github default; swap its value rather than
		// appending a duplicate key.
		e.setConfig(`provider = "github"`, `provider = "`+provider+`"`)
	}
	e.mustSync()
	return e
}

// --- manifest and provider enum ---

func TestVcsFlowPortRecipeValidatesAndDeclaresVcsPrFlow(t *testing.T) {
	e := rcpProsePortNew(t)
	r := e.add(vfpID)
	rcpProsePortWantIn(t, r.Stdout, "Recipe 'vcs-flow' added to the manifest.", "- skills: vcs-merge-workflow", "- commands: pr-create")
	rcpProsePortWantExit(t, e.mustSync(), 0)
}

func TestVcsFlowPortManifestWritesProviderGithubAndBaseMainDefaults(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(vfpID)
	manifest := ReadFile(t, e.manifestPath())
	_, section, ok := strings.Cut(manifest, "[recipes.vcs-flow.config]")
	if !ok {
		t.Fatalf("recipe add must write the config section:\n%s", manifest)
	}
	rcpProsePortWantIn(t, section, `provider = "github"`, `base_branch = "main"`)
}

func TestVcsFlowPortSyncAcceptsEachProvider(t *testing.T) {
	for _, provider := range vfpProviders {
		t.Run(provider, func(t *testing.T) {
			e := vfpSynced(t, provider)
			manifest := ReadFile(t, e.manifestPath())
			rcpProsePortWantIn(t, manifest, `provider = "`+provider+`"`)
		})
	}
}

// validate-config (the on-sync hook) and the enum both reject an unknown provider.
func TestVcsFlowPortSyncRejectsUnknownProvider(t *testing.T) {
	e := vfpSynced(t, "github")
	e.setConfig(`provider = "github"`, `provider = "svn"`)
	r := e.sync()
	if r.Code == 0 {
		t.Fatalf("sync must reject provider = \"svn\":\n%s", r.Output())
	}
	rcpProsePortWantIn(t, r.Stderr, "provider")
	if !strings.Contains(r.Stderr, "svn") {
		t.Errorf("error must name the rejected value:\n%s", r.Stderr)
	}
}

func TestVcsFlowPortRecipeDeclaresValidateConfigHookAndProviderRegex(t *testing.T) {
	raw := rcpProsePortCatalog(t, vfpID, "recipe.toml")
	rcpProsePortWantIn(t, raw, `action = "validate-config"`, `validation.regex = '^(github|gitlab|bitbucket)$'`,
		`enum = ["github", "gitlab", "bitbucket"]`, `default = "github"`)
}

// --- conditional CLI deps ---

func TestVcsFlowPortRecipeDepsAreConditionalOnProvider(t *testing.T) {
	doc, err := toml.Parse([]byte(rcpProsePortCatalog(t, vfpID, "recipe.toml")))
	if err != nil {
		t.Fatalf("recipe.toml: %v", err)
	}
	deps, _ := doc.Table("deps")
	clis, _ := deps.Tables("cli")
	want := map[string]string{"gh": "github", "glab": "gitlab", "jq": "gitlab"}
	got := map[string]string{}
	for _, cli := range clis {
		binary, _ := cli.String("binary")
		if binary == "git" {
			continue // every provider needs git
		}
		when, ok := cli.Table("when_config")
		if !ok {
			t.Errorf("dep %s must declare when_config", binary)
			continue
		}
		provider, _ := when.String("provider")
		got[binary] = provider
	}
	for binary, provider := range want {
		if got[binary] != provider {
			t.Errorf("dep %s when_config.provider = %q, want %q", binary, got[binary], provider)
		}
	}
	if len(got) != len(want) {
		t.Errorf("deps = %v, want exactly %v", got, want)
	}
}

func TestVcsFlowPortBitbucketProvidesAtlassianRemoteMCPv2(t *testing.T) {
	doc, err := toml.Parse([]byte(rcpProsePortCatalog(t, vfpID, "recipe.toml")))
	if err != nil {
		t.Fatal(err)
	}
	provides, _ := doc.Table("provides")
	mcps, _ := provides.Tables("mcp")
	if len(mcps) != 1 {
		t.Fatalf("provides.mcp count = %d, want 1 (bitbucket)", len(mcps))
	}
	mcp := mcps[0]
	if id, _ := mcp.String("id"); id != "bitbucket" {
		t.Errorf("mcp.id = %q, want bitbucket", id)
	}
	if typ, _ := mcp.String("type"); typ != "http" {
		t.Errorf("mcp.type = %q, want http", typ)
	}
	if url, _ := mcp.String("url"); url != "https://mcp.atlassian.com/v2/mcp" {
		t.Errorf("mcp.url = %q, want https://mcp.atlassian.com/v2/mcp", url)
	}
	if timeout, _ := mcp.Int64("timeout"); timeout != 30000 {
		t.Errorf("mcp.timeout = %d, want 30000", timeout)
	}
	if _, hasOAuth := mcp.Get("oauth"); hasOAuth {
		t.Errorf("pure OAuth 2.1 DCR preset must not carry an oauth block")
	}
	when, ok := mcp.Table("when_config")
	if !ok {
		t.Fatalf("bitbucket MCP preset must declare when_config")
	}
	if p, _ := when.String("provider"); p != "bitbucket" {
		t.Errorf("when_config.provider = %q, want bitbucket", p)
	}
}

// --- brief ---

func TestVcsFlowPortBriefRulesAreProviderNeutralAndKeepCleanup(t *testing.T) {
	e := vfpSynced(t, "github")
	agents := ReadFile(t, e.path("AGENTS.md"))
	rcpProsePortWantIn(t, agents, "use the bound provider's CLI or MCP for all PR/MR operations")
	rcpProsePortWantNotIn(t, agents, "VCS/PR provider: GitHub (gh CLI)", "VCS/PR provider: Bitbucket (bb CLI)", "VCS/PR provider: GitLab (glab CLI)")
	var ffOnly, cleanup bool
	for _, line := range strings.Split(agents, "\n") {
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

// --- materialization ---

func TestVcsFlowPortMaterializeShipsSkillWithEveryAdapter(t *testing.T) {
	e := vfpSynced(t, "gitlab")
	skill := e.skill(vfpID, "vcs-merge-workflow")
	rcpProsePortWantFile(t, skill, "bundled skill")
	for _, provider := range vfpProviders {
		rcpProsePortWantFile(t, filepath.Join(filepath.Dir(skill), "adapters", provider+".md"), "adapter "+provider)
	}
	rcpProsePortWantFile(t, filepath.Join(e.cache(), "commands", "pr-create.md"), "command pr-create")
	rcpProsePortWantMissing(t, e.path("ai-specs", "recipes", vfpID, "README.md"), "the recipe doc stays in the catalog")
}

func TestVcsFlowPortMaterializeNoLongerWritesOldRecipeIds(t *testing.T) {
	e := vfpSynced(t, "github")
	for _, old := range []string{"git-pr-flow", "gitlab-mr-flow", "bitbucket-pr-flow"} {
		rcpProsePortWantMissing(t, e.skill(old, "git-merge-workflow"), "retired recipe "+old)
	}
}

// --- shared skill ---

func TestVcsFlowPortSkillDeclaresProviderAndAdapterSelection(t *testing.T) {
	skill := vfpSkill(t)
	rcpProsePortWantIn(t, skill, "[recipes.vcs-flow.config]", "`provider`", "default `github`",
		"adapters/github.md", "adapters/gitlab.md", "adapters/bitbucket.md")
}

func TestVcsFlowPortSkillValidatesProviderBeforeAnyCall(t *testing.T) {
	skill := vfpSkill(t)
	rcpProsePortWantIn(t, skill, `unknown vcs-flow provider`)
	rcpProsePortWantNotIn(t, skill, "{config.provider}", "{config.expected_owner}", "{config.auto_switch_account}")
}

func TestVcsFlowPortSkillCarriesDeliveryLedgerHooks(t *testing.T) {
	skill := vfpSkill(t)
	for _, flag := range []string{
		"ai-specs delivery record", "--pr-url", "--provider", "--base",
		"--approved-sha", "--merged-sha",
	} {
		if !strings.Contains(skill, flag) {
			t.Errorf("SKILL.md must record delivery evidence with %q", flag)
		}
	}
}

func TestVcsFlowPortSkillCleanupRunsFromMainRepoRootBeforeBaseSync(t *testing.T) {
	skill := vfpSkill(t)
	rcpProsePortWantIn(t, skill, "The base sync is deliberately LAST", "ai-specs worktree-cleanup", "cd <main-repo-root>")
	rcpProsePortWantNotIn(t, skill, "worktree-cleanup.sh")
}

func TestVcsFlowPortSkillOwnsNoPlanBuildArtifacts(t *testing.T) {
	skill := vfpSkill(t)
	rcpProsePortWantIn(t, skill, "Artifact ownership", "imposes no\nplanning-artifact precondition")
	rcpProsePortWantNotIn(t, skill, "openspec/changes/<slug>/", "archive and record SDD/OpenSpec artifacts", "premerge_guardian.py")
}

func TestVcsFlowPortSkillInvokesTrackerCardGateBeforeMerge(t *testing.T) {
	skill := vfpSkill(t)
	rcpProsePortWantIn(t, skill, "ai-specs tracker-card-gate", "--root <planning-root>", "--checkpoint pre-merge")
	rcpProsePortWantNotIn(t, skill, "tracker-card-gate.sh", "tracker_ledger_host.py")
}

func TestVcsFlowPortSkillNeverAutoMergesOrDeletesProtectedHeads(t *testing.T) {
	skill := vfpSkill(t)
	rcpProsePortWantIn(t, skill, "Head branch class", "Protected heads", "release/v")
	rcpProsePortWantNotIn(t, strings.ToLower(skill), "auto-merge")
}

// --- live surfaces: no PHP bb-cli, no forbidden bb verbs ---

func TestVcsFlowPortLiveSurfacesCarryNoPhpBbCliOrTypescriptPackageClaims(t *testing.T) {
	surfaces := map[string]string{
		"recipe.toml":        rcpProsePortCatalog(t, vfpID, "recipe.toml"),
		"README.md":          vfpReadme(t),
		"pr-create.md":       vfpCommand(t),
		"SKILL.md":           vfpSkill(t),
		"adapters/bitbucket": vfpAdapter(t, "bitbucket"),
	}
	for name, text := range surfaces {
		t.Run(name, func(t *testing.T) {
			rcpProsePortWantNotIn(t, text, "paulvanderlei", "bb auth status", "bb auth save", "brew install bb-cli", "not PHP bb-cli", "PHP bb-cli", "bb pr show")
			if bbprBrewsBareBBText(text) {
				t.Errorf("%s must not propose brew install bb", name)
			}
		})
	}
}

// bbprBrewsBareBBText reports `brew install bb` not followed by `-cli` (RE2 has no lookahead).
func bbprBrewsBareBBText(text string) bool {
	re := regexp.MustCompile(`brew install bb\b`)
	for _, loc := range re.FindAllStringIndex(text, -1) {
		if !strings.HasPrefix(text[loc[1]:], "-cli") {
			return true
		}
	}
	return false
}

// --- github adapter ---

func TestVcsFlowPortGithubAdapterUsesGhWithPinnedApprovalAndOwnerParsing(t *testing.T) {
	adapter := vfpAdapter(t, "github")
	rcpProsePortWantIn(t, adapter, "gh auth status", "gh pr create --base", "--match-head-commit",
		"headRefOid", "mergeCommit", "delete_branch_on_merge", "Active account: true", `[ -n "$REMOTE" ]`)
	rcpProsePortWantNotIn(t, adapter, "return 1")
}

func TestVcsFlowPortGithubAdapterAccountMatchIsGatedOnExpectedOwner(t *testing.T) {
	adapter := vfpAdapter(t, "github")
	rcpProsePortWantIn(t, adapter, `if [ -n "$EXPECTED_OWNER" ]; then`)
	rcpProsePortWantNotIn(t, adapter, "{config.expected_owner}", "{config.auto_switch_account}")
}

// Sanity: every adapter guards remote; github/gitlab check their CLI and bitbucket checks Remote MCP v2.
func TestVcsFlowPortEveryAdapterGuardsRemoteAndNamesItsTransport(t *testing.T) {
	cli := map[string]string{"github": "gh", "gitlab": "glab"}
	for provider, binary := range cli {
		t.Run(provider, func(t *testing.T) {
			adapter := vfpAdapter(t, provider)
			rcpProsePortWantIn(t, adapter, `[ -n "$REMOTE" ]`, "command -v "+binary)
		})
	}
	t.Run("bitbucket", func(t *testing.T) {
		adapter := vfpAdapter(t, "bitbucket")
		rcpProsePortWantIn(t, adapter, `[ -n "$REMOTE" ]`, "https://mcp.atlassian.com/v2/mcp", "listBitbucketWorkspaces")
		rcpProsePortWantNotIn(t, adapter, "command -v bb")
	})
}
