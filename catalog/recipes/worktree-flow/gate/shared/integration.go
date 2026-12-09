package shared

import "strings"

// IntegrationBranch is the integration line the project declares,
// [recipes.worktree-flow.config] integration_branch in ai-specs/ai-specs.toml, ""
// when it declares none or the manifest is unreadable. It mirrors the CLI's
// gates.IntegrationBranch. shortcut: it reads the manifest at projectRoot only, so
// a subrepo-scoped project's central manifest is not consulted; upgrade with oddMode.
func IntegrationBranch(projectRoot string) string {
	manifest := readManifest(projectRoot)
	if manifest == nil {
		return ""
	}
	recipes, ok := manifest.Table("recipes")
	if !ok {
		return ""
	}
	recipe, ok := recipes.Table("worktree-flow")
	if !ok {
		return ""
	}
	config, ok := recipe.Table("config")
	if !ok {
		return ""
	}
	value, _ := config.String("integration_branch")
	return strings.TrimSpace(value)
}
