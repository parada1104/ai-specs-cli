package project

import (
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
)

const (
	// worktreeRecipeID declares the integration branch, and vcsRecipeID the base
	// branch pull requests target.
	worktreeRecipeID = "worktree-flow"
	vcsRecipeID      = "vcs-flow"
)

// IntegrationBranch is the integration branch declared in
// [recipes.worktree-flow.config], "" when the project declares none.
func IntegrationBranch(root string) string {
	manifest, err := config.LoadManifest(ManifestPathFor(root))
	if err != nil {
		return ""
	}
	_, _, cfg := config.RecipeConfigState(manifest, worktreeRecipeID)
	value, ok := config.LookupNestedConfig(cfg, "integration_branch")
	if !ok {
		return ""
	}
	declared, _ := value.(string)
	return strings.TrimSpace(declared)
}

// BaseRef resolves the ref a branch is compared against: the project's
// [recipes.vcs-flow.config] base_branch (default development), then main and master,
// each tried as origin/<name> first. "" when none resolves in root.
func BaseRef(root string) string {
	base := "development"
	if manifest, err := config.LoadManifest(ManifestPathFor(root)); err == nil {
		if _, _, cfg := config.RecipeConfigState(manifest, vcsRecipeID); cfg != nil {
			if value, ok := config.LookupNestedConfig(cfg, "base_branch"); ok {
				if declared, isString := value.(string); isString && declared != "" {
					base = declared
				}
			}
		}
	}
	for _, name := range []string{base, "main", "master"} {
		for _, candidate := range []string{"origin/" + name, name} {
			if RefExists(root, candidate) {
				return candidate
			}
		}
	}
	return ""
}
