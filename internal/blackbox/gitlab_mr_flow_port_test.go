// Ported from tests/test_gitlab_mr_flow_recipe.py (suite-go batch 14, slice T1).
// Behavior is driven through `recipe add` and `sync`; the golden and awk checks
// read the catalog surfaces directly, and run the shipped awk program.
//
// The recipe fixture (isolated home, project, add/sync) is the one the
// git-pr-flow prose port already owns: rcpProsePortNew.
package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const glmrID = "gitlab-mr-flow"

func glmrSkill(t *testing.T) string {
	t.Helper()
	return rcpProsePortCatalog(t, glmrID, "skills", "gitlab-merge-workflow", "SKILL.md")
}

func glmrCommand(t *testing.T) string {
	t.Helper()
	return rcpProsePortCatalog(t, glmrID, "commands", "mr-create.md")
}

func glmrHas(t *testing.T, surface, text string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(text, w) {
			t.Errorf("%s: missing %q", surface, w)
		}
	}
}

func glmrLacks(t *testing.T, surface, text string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(text, u) {
			t.Errorf("%s: unexpected %q", surface, u)
		}
	}
}

// glmrBefore asserts both needles exist and first appears before second.
func glmrBefore(t *testing.T, surface, text, first, second string) {
	t.Helper()
	i, j := strings.Index(text, first), strings.Index(text, second)
	if i < 0 || j <= i {
		t.Errorf("%s: %q (at %d) must appear before %q (at %d)", surface, first, i, second, j)
	}
}

// glmrLine is the text from the first occurrence of needle to the end of its line.
func glmrLine(t *testing.T, surface, text, needle string) string {
	t.Helper()
	pos := strings.Index(text, needle)
	if pos <= 0 {
		t.Fatalf("%s must contain %q", surface, needle)
	}
	rest := text[pos:]
	if nl := strings.Index(rest, "\n"); nl >= 0 {
		return rest[:nl]
	}
	return rest
}

func glmrSyncedProject(t *testing.T) *rcpProsePortEnv {
	t.Helper()
	e := rcpProsePortNew(t)
	e.add(glmrID)
	e.mustSync()
	return e
}

func glmrDual(t *testing.T, bindingRecipe string) *rcpProsePortEnv {
	t.Helper()
	e := rcpProsePortNew(t)
	e.add("git-pr-flow")
	e.add(glmrID)
	WriteFile(t, e.manifestPath(), ReadFile(t, e.manifestPath())+
		"\n[[bindings]]\ncapability = \"vcs-pr-flow\"\nrecipe = \""+bindingRecipe+"\"\n")
	e.mustSync()
	return e
}

const glmrAmbiguity = "capability ambiguity: capability.id='vcs-pr-flow' declared by git-pr-flow, gitlab-mr-flow"

// --- GitlabMrFlowRecipeTests ---

func TestGitlabMrFlowPortRecipeValidatesAndDeclaresVcsPrFlow(t *testing.T) {
	e := rcpProsePortNew(t)
	r := e.add(glmrID)
	rcpProsePortWantIn(t, r.Stdout, "Recipe 'gitlab-mr-flow' added to the manifest.")
	e.add("git-pr-flow")
	sync := e.mustSync()
	rcpProsePortWantIn(t, sync.Stderr, glmrAmbiguity)
}

func TestGitlabMrFlowPortRecipeHasNoProviderConfig(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(glmrID)
	manifest := ReadFile(t, e.manifestPath())
	_, section, ok := strings.Cut(manifest, "[recipes.gitlab-mr-flow.config]")
	if !ok {
		t.Fatalf("recipe add must write the config section for config-field recipes:\n%s", manifest)
	}
	rcpProsePortWantNotIn(t, section, "provider")
}

func TestGitlabMrFlowPortRecipeDeclaresDevelopmentBaseBranchDefault(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(glmrID)
	manifest := ReadFile(t, e.manifestPath())
	rcpProsePortWantIn(t, manifest, `base_branch = "development"`)
	rcpProsePortWantNotIn(t, manifest, `base_branch = ""  # REQUIRED`)
}

func TestGitlabMrFlowPortRecipeDeclaresValidateConfigHook(t *testing.T) {
	e := rcpProsePortNew(t)
	hookcheck := "gitlab-mr-flow-hookcheck"
	toml := rcpProsePortCatalog(t, glmrID, "recipe.toml")
	modified := strings.Replace(toml, `id = "gitlab-mr-flow"`, `id = "`+hookcheck+`"`, 1) +
		"\n[config.mandatory_field]\nrequired = true\ntype = \"string\"\nhelp_text = \"test required field\"\n"
	dir := PopulateCatalog(t, e.home, hookcheck, modified)
	// Link the real recipe's assets so the only delta is the required config field.
	for _, asset := range []string{"skills", "commands", "README.md"} {
		if err := os.Symlink(filepath.Join(repoRoot, "catalog", "recipes", glmrID, asset), filepath.Join(dir, asset)); err != nil {
			t.Fatal(err)
		}
	}
	base := "[project]\nname = 'fixture'\n\n[agents]\nenabled = ['claude']\n\n[recipes." + hookcheck + "]\nenabled = true\n"
	WriteFile(t, e.manifestPath(), base)
	failed := e.sync()
	if failed.Code == 0 {
		t.Error("on-sync validate-config hook must reject a missing required field")
	}
	rcpProsePortWantIn(t, failed.Stderr, "missing required config field 'mandatory_field'")
	WriteFile(t, e.manifestPath(), base+"\n[recipes."+hookcheck+".config]\nmandatory_field = \"present\"\n")
	if ok := e.sync(); ok.Code != 0 {
		t.Errorf("satisfied validate-config hook must pass: exit %d\n%s", ok.Code, ok.Output())
	}
}

func TestGitlabMrFlowPortRecipeDeclaresBundledSkill(t *testing.T) {
	r := rcpProsePortNew(t).add(glmrID)
	rcpProsePortWantIn(t, r.Stdout, "The next sync will materialize:", "- skills: gitlab-merge-workflow")
}

func TestGitlabMrFlowPortRecipeDeclaresMrCreateCommand(t *testing.T) {
	r := rcpProsePortNew(t).add(glmrID)
	rcpProsePortWantIn(t, r.Stdout, "- commands: mr-create")
}

func TestGitlabMrFlowPortRecipeDeclaresReadmeDoc(t *testing.T) {
	r := rcpProsePortNew(t).add(glmrID)
	rcpProsePortWantIn(t, r.Stdout, "- doc: README.md → ai-specs/recipes/gitlab-mr-flow/README.md")
}

func TestGitlabMrFlowPortBriefSurfacesPostMergeSyncAndCleanup(t *testing.T) {
	e := glmrSyncedProject(t)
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

func TestGitlabMrFlowPortMaterializeProducesSkill(t *testing.T) {
	e := glmrSyncedProject(t)
	rcpProsePortWantFile(t, e.skill(glmrID, "gitlab-merge-workflow"), "bundled skill")
}

func TestGitlabMrFlowPortMaterializeProducesCommand(t *testing.T) {
	e := glmrSyncedProject(t)
	rcpProsePortWantFile(t, filepath.Join(e.cache(), "commands", "mr-create.md"), "command")
}

func TestGitlabMrFlowPortMaterializeNoLongerWritesARecipeReadme(t *testing.T) {
	e := glmrSyncedProject(t)
	rcpProsePortWantMissing(t, e.path("ai-specs", "recipes", glmrID, "README.md"), "README must not be materialized")
}

func TestGitlabMrFlowPortMaterializeDoesNotTouchGithubAssets(t *testing.T) {
	e := glmrSyncedProject(t)
	rcpProsePortWantMissing(t, e.skill("git-pr-flow", "git-merge-workflow"),
		"git-pr-flow assets must not be materialized when only gitlab-mr-flow is enabled")
}

// --- GitlabMrFlowBindingTests ---

func TestGitlabMrFlowPortDualVcsPrFlowProvidersStayUnboundWithoutBinding(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add("git-pr-flow")
	e.add(glmrID)
	sync := e.sync()
	rcpProsePortWantExit(t, sync, 0)
	rcpProsePortWantIn(t, sync.Stderr, glmrAmbiguity, "Add an explicit [[bindings]] entry to resolve")
}

func TestGitlabMrFlowPortExplicitBindingSelectsGitlab(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add("git-pr-flow")
	e.add(glmrID)
	WriteFile(t, e.manifestPath(), ReadFile(t, e.manifestPath())+
		"\n[[bindings]]\ncapability = \"vcs-pr-flow\"\nrecipe = \"gitlab-mr-flow\"\n")
	sync := e.sync()
	rcpProsePortWantExit(t, sync, 0)
	rcpProsePortWantNotIn(t, sync.Stderr, "capability ambiguity: capability.id='vcs-pr-flow'")
}

// --- GitlabMrFlowGoldenContentTests: skill ---

func TestGitlabMrFlowPortSkillChecksGlabInstalled(t *testing.T) {
	glmrHas(t, "SKILL.md", glmrSkill(t), "command -v glab")
}

func TestGitlabMrFlowPortSkillChecksGlabAuth(t *testing.T) {
	glmrHas(t, "SKILL.md", glmrSkill(t), "glab auth status")
}

func TestGitlabMrFlowPortSkillUsesExplicitPush(t *testing.T) {
	glmrHas(t, "SKILL.md", glmrSkill(t), "git push -u $REMOTE")
}

func TestGitlabMrFlowPortSkillUsesGlabMrCreateWithRequiredFlags(t *testing.T) {
	glmrHas(t, "SKILL.md", glmrSkill(t), "glab mr create", "--source-branch", "--target-branch", "--title", "--description", "--yes")
}

func TestGitlabMrFlowPortSkillMergeRemovesSourceBranch(t *testing.T) {
	skill := glmrSkill(t)
	glmrHas(t, "SKILL.md", skill, "--remove-source-branch", "Head branch class", "development", "staging", "release/v")
	glmrHas(t, "SKILL.md (lowercased)", strings.ToLower(skill), "never pass --remove-source-branch")
}

func TestGitlabMrFlowPortSkillMergeUsesYesFlag(t *testing.T) {
	glmrHas(t, "merge line", glmrLine(t, "SKILL.md", glmrSkill(t), "glab mr merge"), "--yes")
}

func TestGitlabMrFlowPortSkillMergePinsApprovedSha(t *testing.T) {
	skill := glmrSkill(t)
	glmrHas(t, "SKILL.md", skill, "APPROVED_SHA", "glab mr view")
	glmrHas(t, "merge line", glmrLine(t, "SKILL.md", skill, "glab mr merge"), "--sha")
}

func TestGitlabMrFlowPortSkillWorktreeCleanupUsesAbsolutePath(t *testing.T) {
	glmrLacks(t, "SKILL.md", glmrSkill(t), "git worktree remove .worktrees/")
}

func TestGitlabMrFlowPortSkillDoesNotUseFill(t *testing.T) {
	glmrLacks(t, "SKILL.md", glmrSkill(t), "--fill")
}

func TestGitlabMrFlowPortSkillDoesNotAutoMerge(t *testing.T) {
	skill := glmrSkill(t)
	glmrLacks(t, "SKILL.md", skill, "--merge-when-pipeline-succeeds")
	glmrLacks(t, "SKILL.md (lowercased)", strings.ToLower(skill), "auto-merge")
}

// --- command ---

func TestGitlabMrFlowPortCommandChecksGlabInstalled(t *testing.T) {
	glmrHas(t, "mr-create.md", glmrCommand(t), "command -v glab")
}

func TestGitlabMrFlowPortCommandChecksGlabAuth(t *testing.T) {
	glmrHas(t, "mr-create.md", glmrCommand(t), "glab auth status")
}

// --- Plan Build ownership ---

func TestGitlabMrFlowPortSkillDoesNotRequireOpenspecChangeFolder(t *testing.T) {
	glmrLacks(t, "SKILL.md", glmrSkill(t), "openspec/changes/<slug>/")
}

func TestGitlabMrFlowPortSkillDoesNotOwnArchiveTail(t *testing.T) {
	glmrLacks(t, "SKILL.md", glmrSkill(t), "archive and record SDD/OpenSpec artifacts")
}

func TestGitlabMrFlowPortSkillDoesNotInvokePremergeGuardian(t *testing.T) {
	glmrLacks(t, "SKILL.md", glmrSkill(t), "premerge_guardian.py")
}

func TestGitlabMrFlowPortSkillPointsArtifactOwnershipAtPlanBuild(t *testing.T) {
	glmrHas(t, "SKILL.md", glmrSkill(t), "Artifact ownership", "plan-build-flow")
}

func TestGitlabMrFlowPortSkillInvokesTrackerLedgerHostBeforeMerge(t *testing.T) {
	skill := glmrSkill(t)
	glmrHas(t, "SKILL.md", skill, "ai-specs tracker-card-gate", "--root <planning-root>", "--checkpoint pre-merge")
	glmrLacks(t, "SKILL.md", skill, "tracker-card-gate.sh", "tracker_ledger_host.py", "premerge_guardian.py")
}

// --- command (create-only) ---

func TestGitlabMrFlowPortCommandUsesExplicitPush(t *testing.T) {
	glmrHas(t, "mr-create.md", glmrCommand(t), "git push -u $REMOTE")
}

func TestGitlabMrFlowPortCommandUsesGlabMrCreateWithRequiredFlags(t *testing.T) {
	glmrHas(t, "mr-create.md", glmrCommand(t), "glab mr create", "--source-branch", "--target-branch", "--title", "--description", "--yes")
}

func TestGitlabMrFlowPortCommandDoesNotIncludeMerge(t *testing.T) {
	glmrLacks(t, "mr-create.md", glmrCommand(t), "glab mr merge", "--remove-source-branch")
}

func TestGitlabMrFlowPortCommandDoesNotUseFill(t *testing.T) {
	glmrLacks(t, "mr-create.md", glmrCommand(t), "--fill")
}

func TestGitlabMrFlowPortCommandDoesNotAutoMerge(t *testing.T) {
	cmd := glmrCommand(t)
	glmrLacks(t, "mr-create.md", cmd, "--merge-when-pipeline-succeeds")
	glmrLacks(t, "mr-create.md (lowercased)", strings.ToLower(cmd), "auto-merge")
}

func TestGitlabMrFlowPortCommandPushBeforeCreateOrder(t *testing.T) {
	glmrBefore(t, "mr-create.md", glmrCommand(t), "git push -u $REMOTE", "glab mr create")
}

func TestGitlabMrFlowPortSkillPushBeforeCreateOrder(t *testing.T) {
	glmrBefore(t, "SKILL.md", glmrSkill(t), "git push -u $REMOTE", "glab mr create")
}

// --- runtime blocker messages ---

func TestGitlabMrFlowPortSkillInstallBlockerMessage(t *testing.T) {
	glmrHas(t, "SKILL.md", glmrSkill(t), "glab` is not installed", "https://gitlab.com/gitlab-org/cli")
}

func TestGitlabMrFlowPortSkillAuthBlockerMessage(t *testing.T) {
	glmrHas(t, "SKILL.md", glmrSkill(t), "glab` is not authenticated", "glab auth login")
}

func TestGitlabMrFlowPortSkillPreflightBeforePushOrder(t *testing.T) {
	skill := glmrSkill(t)
	glmrBefore(t, "SKILL.md", skill, "command -v glab", "git push -u $REMOTE")
	glmrBefore(t, "SKILL.md", skill, "glab auth status", "git push -u $REMOTE")
}

func TestGitlabMrFlowPortSkillStopsAfterMrCreateReportsUrl(t *testing.T) {
	skill := glmrSkill(t)
	glmrBefore(t, "SKILL.md", skill, "glab mr create", "STOP")
	glmrHas(t, "SKILL.md", skill, "Report the MR URL", "Do not merge")
}

func TestGitlabMrFlowPortCommandInstallBlockerMessage(t *testing.T) {
	glmrHas(t, "mr-create.md", glmrCommand(t), "glab` is not installed", "https://gitlab.com/gitlab-org/cli")
}

func TestGitlabMrFlowPortCommandAuthBlockerMessage(t *testing.T) {
	glmrHas(t, "mr-create.md", glmrCommand(t), "glab` is not authenticated", "glab auth login")
}

func TestGitlabMrFlowPortCommandPreflightBeforePushOrder(t *testing.T) {
	cmd := glmrCommand(t)
	glmrBefore(t, "mr-create.md", cmd, "command -v glab", "git push -u $REMOTE")
	glmrBefore(t, "mr-create.md", cmd, "glab auth status", "git push -u $REMOTE")
}

func TestGitlabMrFlowPortCommandStopsAfterMrCreateReportsUrl(t *testing.T) {
	cmd := glmrCommand(t)
	glmrBefore(t, "mr-create.md", cmd, "glab mr create", "STOP")
	glmrHas(t, "mr-create.md", cmd, "Report the MR URL", "Do not merge")
}

// --- jq preflight ---

func TestGitlabMrFlowPortSkillChecksJqInstalled(t *testing.T) {
	glmrHas(t, "SKILL.md", glmrSkill(t), "command -v jq")
}

func TestGitlabMrFlowPortCommandChecksJqInstalled(t *testing.T) {
	glmrHas(t, "mr-create.md", glmrCommand(t), "command -v jq")
}

func TestGitlabMrFlowPortSkillJqBlockerMessage(t *testing.T) {
	glmrHas(t, "SKILL.md", glmrSkill(t), "jq` is not installed", "https://jqlang.github.io/jq/download/")
}

func TestGitlabMrFlowPortCommandJqBlockerMessage(t *testing.T) {
	glmrHas(t, "mr-create.md", glmrCommand(t), "jq` is not installed", "https://jqlang.github.io/jq/download/")
}

func TestGitlabMrFlowPortSkillJqPreflightBeforePushOrder(t *testing.T) {
	glmrBefore(t, "SKILL.md", glmrSkill(t), "command -v jq", "git push -u $REMOTE")
}

func TestGitlabMrFlowPortCommandJqPreflightBeforePushOrder(t *testing.T) {
	glmrBefore(t, "mr-create.md", glmrCommand(t), "command -v jq", "git push -u $REMOTE")
}

// --- dynamic remote resolution ---

func TestGitlabMrFlowPortSkillUsesDynamicRemoteResolution(t *testing.T) {
	glmrHas(t, "SKILL.md", glmrSkill(t), "REMOTE=$(git remote", "git push -u $REMOTE")
}

func TestGitlabMrFlowPortCommandUsesDynamicRemoteResolution(t *testing.T) {
	glmrHas(t, "mr-create.md", glmrCommand(t), "REMOTE=$(git remote", "git push -u $REMOTE")
}

// --- GitlabMrFlowDualProviderTests ---

func glmrWantBothMaterialized(t *testing.T, e *rcpProsePortEnv) {
	t.Helper()
	cache := e.cache()
	rcpProsePortWantFile(t, e.skill(glmrID, "gitlab-merge-workflow"), "gitlab skill")
	rcpProsePortWantFile(t, filepath.Join(cache, "commands", "mr-create.md"), "gitlab command")
	rcpProsePortWantFile(t, e.skill("git-pr-flow", "git-merge-workflow"), "github skill")
	rcpProsePortWantFile(t, filepath.Join(cache, "commands", "pr-create.md"), "github command")
}

func TestGitlabMrFlowPortDualProviderGitlabBoundMaterializesBoth(t *testing.T) {
	glmrWantBothMaterialized(t, glmrDual(t, "gitlab-mr-flow"))
}

func TestGitlabMrFlowPortDualProviderGithubBoundMaterializesBoth(t *testing.T) {
	glmrWantBothMaterialized(t, glmrDual(t, "git-pr-flow"))
}

// --- GitlabMrFlowAccountExtractionTests ---
// `glab auth status` has no active-account marker, so the preflight may only
// trust the extracted login when exactly one is listed.

var glmrAwkRe = regexp.MustCompile(`awk\s+'([^']*)'`)

// glmrExtractAwk returns every single-quoted awk program in text containing anchor.
func glmrExtractAwk(t *testing.T, text, anchor string) []string {
	t.Helper()
	var found []string
	for _, m := range glmrAwkRe.FindAllStringSubmatch(text, -1) {
		if strings.Contains(m[1], anchor) {
			found = append(found, m[1])
		}
	}
	if len(found) == 0 {
		t.Fatalf("no awk snippet containing %q", anchor)
	}
	return found
}

func glmrRunAwk(t *testing.T, script, sample string) string {
	t.Helper()
	cmd := exec.Command("awk", script)
	cmd.Stdin = strings.NewReader(sample)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("awk failed: %v: %s", err, stderr.String())
	}
	return string(out)
}

func glmrNormalizeAwk(script string) string {
	lines := strings.Split(strings.TrimSpace(script), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.Join(lines, "\n")
}

const glmrAnchor = "Logged in to .* as"

func glmrActive(t *testing.T, status string) string {
	t.Helper()
	return strings.TrimSpace(glmrRunAwk(t, glmrExtractAwk(t, glmrCommand(t), glmrAnchor)[0], status))
}

func TestGitlabMrFlowPortSingleAnnotatedLoginReturnsAccount(t *testing.T) {
	status := "gitlab.com\n" +
		"  \u2713 Logged in to gitlab.com as solo (/home/u/.config/glab-cli/config.yml)\n"
	if got := glmrActive(t, status); got != "solo" {
		t.Errorf("active account = %q, want solo", got)
	}
}

func TestGitlabMrFlowPortMultipleLoginsReturnEmpty(t *testing.T) {
	status := "gitlab.com\n" +
		"  \u2713 Logged in to gitlab.com as alice (/home/u/.config/glab-cli/config.yml)\n" +
		"  \u2713 Logged in to gitlab.com as bob (/home/u/.config/glab-cli/config.yml)\n"
	if got := glmrActive(t, status); got != "" {
		t.Errorf("active account = %q, want empty", got)
	}
}

func TestGitlabMrFlowPortMultipleHostsReturnEmpty(t *testing.T) {
	status := "gitlab.com\n" +
		"  \u2713 Logged in to gitlab.com as alice (/home/u/.config/glab-cli/config.yml)\n" +
		"gitlab.example.com\n" +
		"  \u2713 Logged in to gitlab.example.com as bob (/home/u/config.yml)\n"
	if got := glmrActive(t, status); got != "" {
		t.Errorf("active account = %q, want empty", got)
	}
}

func TestGitlabMrFlowPortUnrelatedStatusLinesAreIgnored(t *testing.T) {
	status := "gitlab.com\n" +
		"  \u2713 Logged in to gitlab.com as solo (/home/u/config.yml)\n" +
		"  \u2713 API calls found at https://gitlab.com/api/v4\n"
	if got := glmrActive(t, status); got != "solo" {
		t.Errorf("active account = %q, want solo", got)
	}
}

func TestGitlabMrFlowPortRequiresExactlyOneLoginInAwk(t *testing.T) {
	awk := glmrExtractAwk(t, glmrCommand(t), glmrAnchor)[0]
	glmrLacks(t, "awk", awk, "RSTART", "RLENGTH")
	glmrHas(t, "awk", awk, "END", "n == 1")
}

func TestGitlabMrFlowPortAllCopiesShareTheSameExtraction(t *testing.T) {
	seen := map[string]bool{}
	var scripts []string
	for _, text := range []string{glmrCommand(t), glmrSkill(t)} {
		for _, s := range glmrExtractAwk(t, text, glmrAnchor) {
			scripts = append(scripts, glmrNormalizeAwk(s))
			seen[glmrNormalizeAwk(s)] = true
		}
	}
	if len(scripts) < 2 {
		t.Errorf("want at least 2 awk copies, got %d", len(scripts))
	}
	if len(seen) != 1 {
		t.Errorf("awk copies diverge (%d distinct): %q", len(seen), scripts)
	}
}
