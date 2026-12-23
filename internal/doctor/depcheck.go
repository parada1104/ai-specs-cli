package doctor

import (
	"ai-specs.dev/ai-specs/internal/deps"
	"ai-specs.dev/ai-specs/internal/schema"
)

// doctor's dep_check.py surface. The PROBE itself is internal/deps' — doctor
// and the CLI-dep gate ask the same questions ("is this binary reachable, at
// which version"), so there is exactly one authority for the answers and this
// file keeps only what is doctor's own: the mapping from a result onto its
// frozen check, and the two helpers other doctor checks share.

// depResult is the probe's result (dep_check.DepResult field for field).
type depResult = deps.Result

// checkRecipeCLIDeps is doctor._check_recipe_cli_deps.
func (d *Doctor) checkRecipeCLIDeps() {
	d.loadManifest()
	if !d.hasRecipeTables() {
		return
	}
	results := d.collectRecipeDepResults()
	d.emitRecipeDepChecks(results)
	d.checkHostTools(results)
}

// collectRecipeDepResults is doctor._collect_recipe_dep_results: the aggregate
// of dep_check.check_project_deps for the enabled recipes.
func (d *Doctor) collectRecipeDepResults() []depResult {
	return deps.CheckProject(d.Root, d.Home)
}

// emitRecipeDepChecks maps each DepResult onto its frozen check. Extracted so
// the mapping is testable without a real PATH or catalog.
func (d *Doctor) emitRecipeDepChecks(results []depResult) {
	for _, r := range results {
		if r.RecipeID == vaultRecipeID && r.Binary == vaultCLIBinary {
			continue // checkVault tells the causes apart
		}
		switch {
		case r.OK:
			d.add(OK, "recipe-dep", r.Binary+" available for "+r.RecipeID)
		case r.Required:
			guidance := r.InstallURL
			if guidance == "" {
				guidance = "install the required CLI"
			}
			// A tool that is there but unusable is never called missing.
			problem := r.Binary + " missing/unusable for " + r.RecipeID + ": " + r.Purpose
			if state := deps.StateOf(r); state != deps.StateMissing {
				problem = r.Binary + " " + state + " for " + r.RecipeID + ": " + r.Detail
			}
			d.add(WARN, "recipe-dep", problem, guidance)
		default:
			d.add(INFO, "recipe-dep",
				"optional "+r.Binary+" not found for "+r.RecipeID+": "+r.Purpose, r.InstallURL)
		}
	}
}

// readCatalogRecipe is recipe-read.read_recipe, through the one authority: the
// env check reads a catalog recipe with the probe's own reader.
func readCatalogRecipe(home, recipeID string) (*schema.Recipe, error) {
	return deps.ReadCatalogRecipe(home, recipeID)
}

// whichBinary is shutil.which(binary) is not None, through the one authority.
func whichBinary(binary string) bool {
	return deps.Which(binary)
}
