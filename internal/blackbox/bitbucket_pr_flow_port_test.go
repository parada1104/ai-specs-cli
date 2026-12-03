// Ported from tests/test_bitbucket_pr_flow_recipe.py (suite-go batch 14, slice T1).
// Behavior is driven through `recipe add`, `sync` and `baseline-brief`; the golden
// checks read the catalog surfaces directly and parse recipe.toml with internal/toml.
//
// The recipe fixture (isolated home, project, add/sync) is the one the
// git-pr-flow prose port already owns: rcpProsePortNew.
package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

const bbprID = "bitbucket-pr-flow"

func bbprSkill(t *testing.T) string {
	t.Helper()
	return rcpProsePortCatalog(t, bbprID, "skills", "bitbucket-merge-workflow", "SKILL.md")
}

func bbprCommand(t *testing.T) string {
	t.Helper()
	return rcpProsePortCatalog(t, bbprID, "commands", "bb-pr-create.md")
}

func bbprHas(t *testing.T, surface, text string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(text, w) {
			t.Errorf("%s: missing %q", surface, w)
		}
	}
}

func bbprLacks(t *testing.T, surface, text string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(text, u) {
			t.Errorf("%s: unexpected %q", surface, u)
		}
	}
}

// bbprBefore asserts both needles exist and first appears before second.
func bbprBefore(t *testing.T, surface, text, first, second string) {
	t.Helper()
	i, j := strings.Index(text, first), strings.Index(text, second)
	if i < 0 || j <= i {
		t.Errorf("%s: %q (at %d) must appear before %q (at %d)", surface, first, i, second, j)
	}
}

// bbprLine is the text from the first occurrence of needle to the end of its line.
func bbprLine(t *testing.T, surface, text, needle string) string {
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

var bbprFence = regexp.MustCompile("(?s)```(?:bash|sh)\n(.*?)```")

// bbprActiveLines are the non-blank, non-comment lines of the fenced bash/sh blocks.
func bbprActiveLines(text string) []string {
	var lines []string
	for _, m := range bbprFence.FindAllStringSubmatch(text, -1) {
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

func bbprLinesWithPrefix(text, prefix string) []string {
	var out []string
	for _, ln := range bbprActiveLines(text) {
		if strings.HasPrefix(ln, prefix) {
			out = append(out, ln)
		}
	}
	return out
}

type bbprSurface struct{ name, text string }

// bbprLiveSurfaces are the six live Bitbucket surfaces, in a stable order.
func bbprLiveSurfaces(t *testing.T) []bbprSurface {
	t.Helper()
	return []bbprSurface{
		{"recipe.toml", rcpProsePortCatalog(t, bbprID, "recipe.toml")},
		{"README.md", rcpProsePortCatalog(t, bbprID, "README.md")},
		{"bb-pr-create.md", bbprCommand(t)},
		{"SKILL.md", bbprSkill(t)},
		{"docs/recipes-catalog.md", ReadFile(t, filepath.Join(repoRoot, "docs", "recipes-catalog.md"))},
		{"docs/recipe-schema.md", ReadFile(t, filepath.Join(repoRoot, "docs", "recipe-schema.md"))},
	}
}

func bbprSyncedProject(t *testing.T) *rcpProsePortEnv {
	t.Helper()
	e := rcpProsePortNew(t)
	e.add(bbprID)
	e.mustSync()
	return e
}

func bbprAddBoth(t *testing.T) *rcpProsePortEnv {
	t.Helper()
	e := rcpProsePortNew(t)
	e.add("git-pr-flow")
	e.add(bbprID)
	return e
}

func bbprBind(t *testing.T, e *rcpProsePortEnv, recipe string) {
	t.Helper()
	WriteFile(t, e.manifestPath(), ReadFile(t, e.manifestPath())+
		"\n[[bindings]]\ncapability = \"vcs-pr-flow\"\nrecipe = \""+recipe+"\"\n")
}

// bbprBindings reads the bindings map of the resolved config the native
// materialize + brief-render chain writes; cache artifacts materialize per
// enabled recipe regardless of the binding, so this is the observable the
// [[bindings]] entry actually controls.
func bbprBindings(t *testing.T, e *rcpProsePortEnv) map[string]any {
	t.Helper()
	out := filepath.Join(e.base, "resolved-config.json")
	r := e.run(e.root, "baseline-brief", "--resolved-config-out", out)
	rcpProsePortWantExit(t, r, 0)
	var cfg struct {
		Bindings map[string]any `json:"bindings"`
	}
	if err := json.Unmarshal([]byte(ReadFile(t, out)), &cfg); err != nil {
		t.Fatalf("resolved config is not JSON: %v", err)
	}
	return cfg.Bindings
}

const bbprAmbiguity = "capability ambiguity: capability.id='vcs-pr-flow' declared by bitbucket-pr-flow, git-pr-flow"

// --- BitbucketPrFlowRecipeTests ---

func TestBitbucketPrFlowPortRecipeValidatesAndDeclaresVcsPrFlow(t *testing.T) {
	e := rcpProsePortNew(t)
	r := e.add(bbprID)
	rcpProsePortWantIn(t, r.Stdout, "Recipe 'bitbucket-pr-flow' added to the manifest.")
	e.add("git-pr-flow")
	sync := e.mustSync()
	rcpProsePortWantIn(t, sync.Stderr, bbprAmbiguity)
}

func TestBitbucketPrFlowPortRecipeHasNoProviderConfig(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(bbprID)
	manifest := ReadFile(t, e.manifestPath())
	_, section, ok := strings.Cut(manifest, "[recipes.bitbucket-pr-flow.config]")
	if !ok {
		t.Fatalf("recipe add must write the config section for config-field recipes:\n%s", manifest)
	}
	rcpProsePortWantNotIn(t, section, "provider")
}

func TestBitbucketPrFlowPortRecipeDeclaresDevelopmentBaseBranchDefault(t *testing.T) {
	e := rcpProsePortNew(t)
	e.add(bbprID)
	manifest := ReadFile(t, e.manifestPath())
	rcpProsePortWantIn(t, manifest, `base_branch = "development"`)
	rcpProsePortWantNotIn(t, manifest, `base_branch = ""  # REQUIRED`)
}

func TestBitbucketPrFlowPortRecipeDeclaresValidateConfigHook(t *testing.T) {
	e := rcpProsePortNew(t)
	hookcheck := "bitbucket-pr-flow-hookcheck"
	raw := rcpProsePortCatalog(t, bbprID, "recipe.toml")
	modified := strings.Replace(raw, `id = "bitbucket-pr-flow"`, `id = "`+hookcheck+`"`, 1) +
		"\n[config.mandatory_field]\nrequired = true\ntype = \"string\"\nhelp_text = \"test required field\"\n"
	dir := PopulateCatalog(t, e.home, hookcheck, modified)
	// Link the real recipe's assets so the only delta is the required config field.
	for _, asset := range []string{"skills", "commands", "README.md"} {
		if err := os.Symlink(filepath.Join(repoRoot, "catalog", "recipes", bbprID, asset), filepath.Join(dir, asset)); err != nil {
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

func TestBitbucketPrFlowPortRecipeDeclaresBundledSkill(t *testing.T) {
	r := rcpProsePortNew(t).add(bbprID)
	rcpProsePortWantIn(t, r.Stdout, "The next sync will materialize:", "- skills: bitbucket-merge-workflow")
}

func TestBitbucketPrFlowPortRecipeDeclaresBbPrCreateCommand(t *testing.T) {
	r := rcpProsePortNew(t).add(bbprID)
	rcpProsePortWantIn(t, r.Stdout, "- commands: bb-pr-create")
}

func TestBitbucketPrFlowPortRecipeDeclaresReadmeDoc(t *testing.T) {
	r := rcpProsePortNew(t).add(bbprID)
	rcpProsePortWantIn(t, r.Stdout, "- doc: README.md → ai-specs/recipes/bitbucket-pr-flow/README.md")
}

func TestBitbucketPrFlowPortRecipeIdentifiesPhpBbCli(t *testing.T) {
	text := rcpProsePortCatalog(t, bbprID, "recipe.toml")
	doc, err := toml.Parse([]byte(text))
	if err != nil {
		t.Fatalf("recipe.toml: %v", err)
	}
	recipe, _ := doc.Table("recipe")
	version, _ := recipe.String("version")
	deps, _ := doc.Table("deps")
	clis, _ := deps.Tables("cli")
	if len(clis) == 0 {
		t.Fatal("recipe.toml declares no [[deps.cli]]")
	}
	cli := clis[0]
	if version != "1.3.0" {
		t.Errorf("recipe.version = %q, want 1.3.0", version)
	}
	for key, want := range map[string]string{
		"binary":        "bb",
		"install_url":   "https://bb-cli.github.io",
		"version_check": "bb --version",
		"min_version":   "1.4.1",
	} {
		if got, _ := cli.String(key); got != want {
			t.Errorf("deps.cli[0].%s = %q, want %q", key, got, want)
		}
	}
	if minVersion, _ := cli.String("min_version"); version == minVersion {
		t.Errorf("recipe version %s must stay distinct from host min_version %s", version, minVersion)
	}
	bbprLacks(t, "recipe.toml", text, "paulvanderlei", "@pilatos")
}

func TestBitbucketPrFlowPortBriefSurfacesPostMergeSyncAndCleanup(t *testing.T) {
	e := bbprSyncedProject(t)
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

func TestBitbucketPrFlowPortMaterializeProducesSkill(t *testing.T) {
	e := bbprSyncedProject(t)
	rcpProsePortWantFile(t, e.skill(bbprID, "bitbucket-merge-workflow"), "bundled skill")
}

func TestBitbucketPrFlowPortMaterializeProducesCommand(t *testing.T) {
	e := bbprSyncedProject(t)
	rcpProsePortWantFile(t, filepath.Join(e.cache(), "commands", "bb-pr-create.md"), "command")
}

func TestBitbucketPrFlowPortMaterializeNoLongerWritesARecipeReadme(t *testing.T) {
	e := bbprSyncedProject(t)
	rcpProsePortWantMissing(t, e.path("ai-specs", "recipes", bbprID, "README.md"), "README must not be materialized")
}

func TestBitbucketPrFlowPortMaterializeDoesNotTouchGithubAssets(t *testing.T) {
	e := bbprSyncedProject(t)
	rcpProsePortWantMissing(t, e.skill("git-pr-flow", "git-merge-workflow"),
		"git-pr-flow assets must not be materialized when only bitbucket-pr-flow is enabled")
}

// --- BitbucketPrFlowBindingTests ---

func TestBitbucketPrFlowPortDualVcsPrFlowProvidersStayUnboundWithoutBinding(t *testing.T) {
	e := bbprAddBoth(t)
	sync := e.sync()
	rcpProsePortWantExit(t, sync, 0)
	rcpProsePortWantIn(t, sync.Stderr, bbprAmbiguity, "Add an explicit [[bindings]] entry to resolve")
}

func TestBitbucketPrFlowPortExplicitBindingSelectsBitbucket(t *testing.T) {
	e := bbprAddBoth(t)
	bbprBind(t, e, bbprID)
	sync := e.sync()
	rcpProsePortWantExit(t, sync, 0)
	rcpProsePortWantNotIn(t, sync.Stderr, "capability ambiguity: capability.id='vcs-pr-flow'")
	if got := bbprBindings(t, e)["vcs-pr-flow"]; got != bbprID {
		t.Errorf("resolved binding for vcs-pr-flow = %v, want %s", got, bbprID)
	}
	// Discrimination proof: flipping the binding flips the resolved selection.
	WriteFile(t, e.manifestPath(), strings.Replace(ReadFile(t, e.manifestPath()),
		`recipe = "bitbucket-pr-flow"`, `recipe = "git-pr-flow"`, 1))
	flipped := bbprBindings(t, e)
	if got := flipped["vcs-pr-flow"]; got != "git-pr-flow" {
		t.Errorf("flipped binding for vcs-pr-flow = %v, want git-pr-flow", got)
	}
	for _, v := range flipped {
		if v == bbprID {
			t.Errorf("the flipped binding must no longer select %s: %v", bbprID, flipped)
		}
	}
}

// --- BitbucketPrFlowGoldenContentTests: skill ---

func TestBitbucketPrFlowPortSkillChecksBbInstalled(t *testing.T) {
	bbprHas(t, "SKILL.md", bbprSkill(t), "command -v bb")
}

func TestBitbucketPrFlowPortSkillChecksBbAuth(t *testing.T) {
	bbprHas(t, "SKILL.md", bbprSkill(t), "bb auth show")
}

var bbprNotPHP = regexp.MustCompile(`(?i)not PHP bb-cli`)

func TestBitbucketPrFlowPortSkillHasPositivePhpBbCliIdentityGuard(t *testing.T) {
	skill := bbprSkill(t)
	bbprHas(t, "SKILL.md", skill, "bb --version", "brew install bb-cli", "https://bb-cli.github.io")
	if !bbprNotPHP.MatchString(strings.ReplaceAll(skill, "`", "")) {
		t.Error("SKILL.md must state the host binary is not PHP bb-cli")
	}
}

func TestBitbucketPrFlowPortCommandHasPositivePhpBbCliIdentityGuard(t *testing.T) {
	cmd := bbprCommand(t)
	bbprHas(t, "bb-pr-create.md", cmd, "bb --version", "brew install bb-cli", "https://bb-cli.github.io")
	if !bbprNotPHP.MatchString(strings.ReplaceAll(cmd, "`", "")) {
		t.Error("bb-pr-create.md must state the host binary is not PHP bb-cli")
	}
}

var (
	bbprUsernameMissing = regexp.MustCompile(`(?i)(missing|empty|absent).{0,40}Username|Username.{0,40}(missing|empty|absent)`)
	bbprMultipleUser    = regexp.MustCompile(`(?i)multiple Username`)
)

func TestBitbucketPrFlowPortAgentAuthChecksEmitOnlyUsername(t *testing.T) {
	for _, s := range []bbprSurface{{"SKILL.md", bbprSkill(t)}, {"bb-pr-create.md", bbprCommand(t)}} {
		t.Run(s.name, func(t *testing.T) {
			var authLines []string
			for _, ln := range bbprActiveLines(s.text) {
				if strings.Contains(ln, "bb auth show") {
					authLines = append(authLines, ln)
				}
			}
			if len(authLines) == 0 {
				t.Fatalf("%s must capture bb auth show in an executable check", s.name)
			}
			for _, ln := range authLines {
				if ln == "bb auth show" {
					t.Errorf("%s must not print raw bb auth show output", s.name)
				}
				bbprLacks(t, s.name+" auth line", ln, "AppPassword")
			}
			if !bbprUsernameMissing.MatchString(s.text) {
				t.Errorf("%s must say a missing/empty/absent Username is a blocker", s.name)
			}
			if !bbprMultipleUser.MatchString(s.text) {
				t.Errorf("%s must say multiple Username values are a blocker", s.name)
			}
		})
	}
}

var bbprRemoteDelete = regexp.MustCompile(`git push\s+\$REMOTE\s+--delete|git push\s+--delete`)

func TestBitbucketPrFlowPortSkillDeletesFeatureRemoteBranchAfterMerge(t *testing.T) {
	skill := bbprSkill(t)
	if !bbprRemoteDelete.MatchString(skill) {
		t.Error("SKILL.md must delete the feature remote branch explicitly")
	}
	bbprHas(t, "SKILL.md", skill, "development", "staging")
	bbprHas(t, "SKILL.md (lowercased)", strings.ToLower(skill), "protected")
}

var bbprAbsHostPath = regexp.MustCompile(`(?m)(/Users/|/home/|/opt/homebrew/)`)

// bbprApplyProgress reads the archived apply-progress. It prefers the Go testdata
// copy so the file can move there (program S9) without touching this test.
func bbprApplyProgress(t *testing.T) string {
	t.Helper()
	for _, p := range []string{
		filepath.Join("testdata", "bitbucket-bb-cli-alignment-apply-progress.md"),
		filepath.Join(repoRoot, "openspec", "changes", "archive", "2026-09-07-bitbucket-bb-cli-alignment", "apply-progress.md"),
	} {
		if data, err := os.ReadFile(p); err == nil {
			return string(data)
		}
	}
	t.Fatal("missing bitbucket-bb-cli-alignment apply-progress.md (testdata copy or openspec archive)")
	return ""
}

func TestBitbucketPrFlowPortApplyProgressOmitsAbsoluteHostAndWorktreePaths(t *testing.T) {
	if m := bbprAbsHostPath.FindString(bbprApplyProgress(t)); m != "" {
		t.Errorf("apply-progress.md must not embed absolute host or Homebrew paths, found %q", m)
	}
}

func TestBitbucketPrFlowPortSkillUsesExplicitPush(t *testing.T) {
	bbprHas(t, "SKILL.md", bbprSkill(t), "git push -u $REMOTE")
}

func TestBitbucketPrFlowPortSkillUsesBbPrCreateWithRequiredFlags(t *testing.T) {
	skill := bbprSkill(t)
	bbprHas(t, "SKILL.md", skill, "bb pr create", "--title", "--description")
	create := bbprLinesWithPrefix(skill, "bb pr create")
	if len(create) == 0 {
		t.Fatal("Skill must contain an executable bb pr create example")
	}
	for _, ln := range create {
		bbprLacks(t, ln, ln, "--source", "--destination", "--body")
	}
}

func TestBitbucketPrFlowPortSkillMergeOmitsCloseSourceFlagAndProtectsHeads(t *testing.T) {
	skill := bbprSkill(t)
	bbprHas(t, "SKILL.md", skill, "Head branch class", "development", "staging", "release/v")
	bbprHas(t, "SKILL.md (lowercased)", strings.ToLower(skill), "never pass --close-source-branch")
	merge := bbprLinesWithPrefix(skill, "bb pr merge")
	if len(merge) == 0 {
		t.Fatal("Skill must contain an executable bb pr merge example")
	}
	for _, ln := range merge {
		bbprLacks(t, ln, ln, "--close-source-branch", "--strategy")
	}
}

func TestBitbucketPrFlowPortSkillMergeUsesPhpMergeMethod(t *testing.T) {
	line := bbprLine(t, "SKILL.md", bbprSkill(t), "bb pr merge")
	bbprLacks(t, "merge line", line, "--strategy squash", "--close-source-branch")
}

func TestBitbucketPrFlowPortSkillMergePinsApprovedSha(t *testing.T) {
	skill := bbprSkill(t)
	bbprHas(t, "SKILL.md", skill, "APPROVED_SHA", "CURRENT_SHA", "bb pr show")
	bbprLacks(t, "SKILL.md", skill, "bb pr view")
	lowered := strings.ToLower(skill)
	if !strings.Contains(lowered, "open verification gap") && !strings.Contains(lowered, "open-verification gap") {
		t.Error("SHA retrieval must be labeled an open verification gap")
	}
}

func TestBitbucketPrFlowPortSkillWorktreeCleanupUsesAbsolutePath(t *testing.T) {
	bbprLacks(t, "SKILL.md", bbprSkill(t), "git worktree remove .worktrees/")
}

func TestBitbucketPrFlowPortSkillDoesNotAutoMerge(t *testing.T) {
	bbprLacks(t, "SKILL.md (lowercased)", strings.ToLower(bbprSkill(t)), "auto-merge")
}

// --- command ---

func TestBitbucketPrFlowPortCommandChecksBbInstalled(t *testing.T) {
	bbprHas(t, "bb-pr-create.md", bbprCommand(t), "command -v bb")
}

func TestBitbucketPrFlowPortCommandChecksBbAuth(t *testing.T) {
	bbprHas(t, "bb-pr-create.md", bbprCommand(t), "bb auth show")
}

// --- Plan Build ownership ---

func TestBitbucketPrFlowPortSkillDoesNotRequireOpenspecChangeFolder(t *testing.T) {
	bbprLacks(t, "SKILL.md", bbprSkill(t), "openspec/changes/<slug>/")
}

func TestBitbucketPrFlowPortSkillDoesNotOwnArchiveTail(t *testing.T) {
	bbprLacks(t, "SKILL.md", bbprSkill(t), "archive and record SDD/OpenSpec artifacts")
}

func TestBitbucketPrFlowPortSkillDoesNotInvokePremergeGuardian(t *testing.T) {
	bbprLacks(t, "SKILL.md", bbprSkill(t), "premerge_guardian.py")
}

func TestBitbucketPrFlowPortSkillPointsArtifactOwnershipAtPlanBuild(t *testing.T) {
	bbprHas(t, "SKILL.md", bbprSkill(t), "Artifact ownership", "plan-build-flow")
}

func TestBitbucketPrFlowPortSkillInvokesTrackerLedgerHostBeforeMerge(t *testing.T) {
	skill := bbprSkill(t)
	bbprHas(t, "SKILL.md", skill, "ai-specs tracker-card-gate", "--root <planning-root>", "--checkpoint pre-merge")
	bbprLacks(t, "SKILL.md", skill, "tracker-card-gate.sh", "tracker_ledger_host.py", "premerge_guardian.py")
}

// --- command (create-only) ---

func TestBitbucketPrFlowPortCommandUsesExplicitPush(t *testing.T) {
	bbprHas(t, "bb-pr-create.md", bbprCommand(t), "git push -u $REMOTE")
}

func TestBitbucketPrFlowPortCommandUsesBbPrCreateWithRequiredFlags(t *testing.T) {
	cmd := bbprCommand(t)
	bbprHas(t, "bb-pr-create.md", cmd, "bb pr create", "--title", "--description")
	create := bbprLinesWithPrefix(cmd, "bb pr create")
	if len(create) == 0 {
		t.Fatal("Command must contain an executable bb pr create example")
	}
	for _, ln := range create {
		bbprLacks(t, ln, ln, "--source", "--destination", "--body")
	}
}

func TestBitbucketPrFlowPortCommandDoesNotIncludeMerge(t *testing.T) {
	bbprLacks(t, "bb-pr-create.md", bbprCommand(t), "bb pr merge", "--close-source-branch")
}

func TestBitbucketPrFlowPortCommandDoesNotAutoMerge(t *testing.T) {
	bbprLacks(t, "bb-pr-create.md (lowercased)", strings.ToLower(bbprCommand(t)), "auto-merge")
}

func TestBitbucketPrFlowPortCommandPushBeforeCreateOrder(t *testing.T) {
	bbprBefore(t, "bb-pr-create.md", bbprCommand(t), "git push -u $REMOTE", "bb pr create")
}

func TestBitbucketPrFlowPortSkillPushBeforeCreateOrder(t *testing.T) {
	bbprBefore(t, "SKILL.md", bbprSkill(t), "git push -u $REMOTE", "bb pr create")
}

// --- runtime blocker messages ---

func TestBitbucketPrFlowPortSkillInstallBlockerMessage(t *testing.T) {
	bbprHas(t, "SKILL.md", bbprSkill(t), "bb` is not installed", "https://bb-cli.github.io")
}

func TestBitbucketPrFlowPortSkillAuthBlockerMessage(t *testing.T) {
	skill := bbprSkill(t)
	bbprHas(t, "SKILL.md", skill, "bb` is not authenticated", "bb auth save")
	bbprLacks(t, "SKILL.md", skill, "bb auth login")
}

func TestBitbucketPrFlowPortSkillPreflightBeforePushOrder(t *testing.T) {
	skill := bbprSkill(t)
	bbprBefore(t, "SKILL.md", skill, "command -v bb", "git push -u $REMOTE")
	bbprBefore(t, "SKILL.md", skill, "bb auth show", "git push -u $REMOTE")
}

func TestBitbucketPrFlowPortSkillStopsAfterPrCreateReportsUrl(t *testing.T) {
	skill := bbprSkill(t)
	bbprBefore(t, "SKILL.md", skill, "bb pr create", "STOP")
	bbprHas(t, "SKILL.md", skill, "Report the PR URL", "Do not merge")
}

func TestBitbucketPrFlowPortCommandInstallBlockerMessage(t *testing.T) {
	bbprHas(t, "bb-pr-create.md", bbprCommand(t), "bb` is not installed", "https://bb-cli.github.io")
}

func TestBitbucketPrFlowPortCommandAuthBlockerMessage(t *testing.T) {
	cmd := bbprCommand(t)
	bbprHas(t, "bb-pr-create.md", cmd, "bb` is not authenticated", "bb auth save")
	bbprLacks(t, "bb-pr-create.md", cmd, "bb auth login")
}

func TestBitbucketPrFlowPortCommandPreflightBeforePushOrder(t *testing.T) {
	cmd := bbprCommand(t)
	bbprBefore(t, "bb-pr-create.md", cmd, "command -v bb", "git push -u $REMOTE")
	bbprBefore(t, "bb-pr-create.md", cmd, "bb auth show", "git push -u $REMOTE")
}

func TestBitbucketPrFlowPortCommandStopsAfterPrCreateReportsUrl(t *testing.T) {
	cmd := bbprCommand(t)
	bbprBefore(t, "bb-pr-create.md", cmd, "bb pr create", "STOP")
	bbprHas(t, "bb-pr-create.md", cmd, "Report the PR URL", "Do not merge")
}

// --- dynamic remote resolution ---

func TestBitbucketPrFlowPortSkillUsesDynamicRemoteResolution(t *testing.T) {
	bbprHas(t, "SKILL.md", bbprSkill(t), "REMOTE=$(git remote", "git push -u $REMOTE")
}

func TestBitbucketPrFlowPortCommandUsesDynamicRemoteResolution(t *testing.T) {
	bbprHas(t, "bb-pr-create.md", bbprCommand(t), "REMOTE=$(git remote", "git push -u $REMOTE")
}

// --- live surfaces ---

var bbprBrewBB = regexp.MustCompile(`brew install bb\b`)

// bbprBrewsBareBB reports `brew install bb` not followed by `-cli` (RE2 has no lookahead).
func bbprBrewsBareBB(text string) bool {
	for _, loc := range bbprBrewBB.FindAllStringIndex(text, -1) {
		if !strings.HasPrefix(text[loc[1]:], "-cli") {
			return true
		}
	}
	return false
}

func TestBitbucketPrFlowPortLiveSurfacesPhpIdentityAndForbiddenTypescript(t *testing.T) {
	for _, s := range bbprLiveSurfaces(t) {
		t.Run(s.name, func(t *testing.T) {
			bbprLacks(t, s.name, s.text, "paulvanderlei", "@pilatos", "bb auth login", "bb pr view")
			if bbprBrewsBareBB(s.text) {
				t.Errorf("%s must not propose brew install bb", s.name)
			}
		})
	}
}

func TestBitbucketPrFlowPortLiveSurfacesPhpAuthAndPrVerbs(t *testing.T) {
	byName := map[string]string{}
	for _, s := range bbprLiveSurfaces(t) {
		byName[s.name] = s.text
	}
	for _, name := range []string{"README.md", "bb-pr-create.md", "SKILL.md"} {
		t.Run(name, func(t *testing.T) {
			bbprHas(t, name, byName[name], "bb auth show", "bb auth save", "bb pr create", "bb pr show")
		})
	}
	bbprHas(t, "SKILL.md", bbprSkill(t), "bb pr merge")
}

func TestBitbucketPrFlowPortUnverifiedFlagsAbsentFromExecutableExamples(t *testing.T) {
	for _, s := range bbprLiveSurfaces(t) {
		switch s.name {
		case "recipe.toml", "docs/recipe-schema.md", "docs/recipes-catalog.md":
			continue
		}
		t.Run(s.name, func(t *testing.T) {
			for _, ln := range bbprActiveLines(s.text) {
				if strings.HasPrefix(ln, "bb pr create") {
					bbprLacks(t, ln, ln, "--source", "--destination", "--body")
				}
				if strings.HasPrefix(ln, "bb pr show") {
					bbprLacks(t, ln, ln, "--json", "--jq")
				}
				if strings.HasPrefix(ln, "bb pr merge") {
					bbprLacks(t, ln, ln, "--strategy", "--close-source-branch")
				}
				bbprLacks(t, ln, ln, "bb auth login", "bb pr view")
			}
		})
	}
}

// --- BitbucketPrFlowDualProviderTests ---

func bbprDual(t *testing.T, bindingRecipe string) *rcpProsePortEnv {
	t.Helper()
	e := bbprAddBoth(t)
	bbprBind(t, e, bindingRecipe)
	e.mustSync()
	return e
}

func bbprWantBothMaterialized(t *testing.T, e *rcpProsePortEnv) {
	t.Helper()
	cache := e.cache()
	rcpProsePortWantFile(t, e.skill(bbprID, "bitbucket-merge-workflow"), "bitbucket skill")
	rcpProsePortWantFile(t, filepath.Join(cache, "commands", "bb-pr-create.md"), "bitbucket command")
	rcpProsePortWantFile(t, e.skill("git-pr-flow", "git-merge-workflow"), "github skill")
	rcpProsePortWantFile(t, filepath.Join(cache, "commands", "pr-create.md"), "github command")
}

func TestBitbucketPrFlowPortDualProviderBitbucketBoundMaterializesBoth(t *testing.T) {
	bbprWantBothMaterialized(t, bbprDual(t, bbprID))
}

func TestBitbucketPrFlowPortDualProviderGithubBoundMaterializesBoth(t *testing.T) {
	bbprWantBothMaterialized(t, bbprDual(t, "git-pr-flow"))
}
