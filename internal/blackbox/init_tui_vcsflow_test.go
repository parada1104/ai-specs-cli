// `ai-specs init --tui` over vcs-flow (ROB-6 S3): vcs-flow's CLI deps follow the
// provider answered in the wizard, so the gate must run after the answers. The
// fixture is the real catalog manifest; PATH holds only `sh`, so the missing
// tools are exactly the provider's.
package blackbox

import (
	"path/filepath"
	"strings"
	"testing"
)

// initTuiPTYVcsFlowRun drives init over a catalog that holds only the real vcs-flow recipe.
func initTuiPTYVcsFlowRun(t *testing.T, stages []PTYStage) (PTYResult, initTuiPTYWorkspace) {
	t.Helper()
	w := initTuiPTYNew(t, false, "demo-proj", map[string]string{
		"vcs-flow": ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "vcs-flow", "recipe.toml")),
	})
	res := RunPTY(t, PTYSpec{
		Argv: []string{binary, "init", "--tui", "--name", "demo", w.project},
		Dir:  w.project, Home: w.home, TmpDir: w.tmp,
		Env:    map[string]string{"PATH": recipeAddTTYShOnlyPath(t)},
		Stages: stages, Timeout: initTuiPTYTimeout,
	})
	return res, w
}

// vcsFlowInitAnswers answers the wizard in sorted key order (auto_switch_account,
// base_branch, expected_owner, pr_template, provider) with defaults, the provider keys last.
func vcsFlowInitAnswers(providerKeys string) []PTYStage {
	return []PTYStage{
		{Marker: initTuiPTYName, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYTopo, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYAgents, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYRecipes, Payload: initTuiPTYSpace + initTuiPTYEnter},
		{Marker: "Configure vcs-flow now", Payload: initTuiPTYEnter},
		{Marker: "vcs-flow.auto_switch_account", Payload: initTuiPTYEnter},
		{Marker: "vcs-flow.base_branch", Payload: initTuiPTYEnter},
		{Marker: "vcs-flow.expected_owner", Payload: initTuiPTYEnter},
		{Marker: "vcs-flow.pr_template", Payload: initTuiPTYEnter},
		{Marker: "vcs-flow.provider", Payload: providerKeys},
	}
}

// ROB-6 S3 (init): a gitlab pick is gated on glab and jq only, never on gh.
func TestInitTuiPTYVcsFlowGitlabPickNeverAsksAboutGh(t *testing.T) {
	stages := append(vcsFlowInitAnswers(initTuiPTYDown+initTuiPTYEnter), recipeAddTTYDeclineInstalls("glab", "jq")...) // github -> gitlab
	stages = append(stages,
		PTYStage{Marker: "Configure anyway", Payload: "n\n"},
		PTYStage{Marker: initTuiPTYConfirm, Payload: initTuiPTYEnter})
	res, _ := initTuiPTYVcsFlowRun(t, stages)

	initTuiPTYWantExit(t, res, 0)
	after := initTuiPTYStrip(res.Output)
	if i := strings.Index(after, "vcs-flow.provider"); i >= 0 {
		after = after[i:]
	}
	if strings.Contains(after, "gh") {
		t.Errorf("gitlab pick mentions gh after the provider answer:\n%q", after)
	}
	initTuiPTYWantContains(t, res, "2 required CLI tool(s) missing. Configure anyway?",
		"Skipped vcs-flow (CLI deps not ready)")
}

// The github default keeps gating gh: the answer is taken first, then the gate names gh.
func TestInitTuiPTYVcsFlowGithubDefaultStillGatesGh(t *testing.T) {
	stages := append(vcsFlowInitAnswers(initTuiPTYEnter), recipeAddTTYDeclineInstalls("gh")...) // keep github
	stages = append(stages,
		PTYStage{Marker: "Configure anyway", Payload: "n\n"},
		PTYStage{Marker: initTuiPTYConfirm, Payload: initTuiPTYEnter})
	res, _ := initTuiPTYVcsFlowRun(t, stages)

	initTuiPTYWantExit(t, res, 0)
	panel := initTuiPTYStrip(res.Output)
	if i := strings.Index(panel, "vcs-flow.provider"); i >= 0 {
		panel = panel[i:]
	}
	if i := strings.Index(panel, "Configure anyway"); i >= 0 {
		panel = panel[:i]
	}
	if !strings.Contains(panel, "gh") {
		t.Errorf("github default did not gate gh:\n%q", panel)
	}
	initTuiPTYWantContains(t, res, "1 required CLI tool(s) missing. Configure anyway?",
		"Skipped vcs-flow (CLI deps not ready)")
}

// A recipe whose deps do not depend on config keeps the legacy order: its CLI-dep
// gate runs before its fields check, so a declined gate never reaches "Configure now?".
func TestInitTuiPTYNonConditionalRecipeGatesBeforeItsFieldsCheck(t *testing.T) {
	w := initTuiPTYNew(t, false, "demo-proj", map[string]string{
		"gated-dep": initTuiPTYRecipe("gated-dep", "Gated Dep",
			"[[deps.cli]]\nbinary = \"zzz-definitely-missing-binary\"\npurpose = \"gate order\"\nrequired = true\n"+
				"[config.base_branch]\nrequired = false\ntype = \"string\"\ndefault = \"main\"\n"),
	})
	res := w.runNamed(t, []PTYStage{
		{Marker: initTuiPTYName, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYTopo, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYAgents, Payload: initTuiPTYEnter},
		{Marker: initTuiPTYRecipes, Payload: initTuiPTYSpace + initTuiPTYEnter},
		{Marker: "Configure anyway", Payload: initTuiPTYEnter}, // default No: skip
		{Marker: initTuiPTYConfirm, Payload: initTuiPTYEnter},
	})

	initTuiPTYWantExit(t, res, 0)
	initTuiPTYWantContains(t, res, "Configure anyway", "Skipped gated-dep (CLI deps not ready)")
	initTuiPTYWantAbsent(t, res, "Configure gated-dep now")
}
