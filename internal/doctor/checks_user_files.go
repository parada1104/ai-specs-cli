package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/sync"
)

// checkUserFiles reports cleanly on [[provides.user_files]] (0 ERROR / 0 WARN
// for current or modified user files) and emits a WARN if any legacy
// ai-specs/recipes/<id>/overrides/ directory remains unmigrated.
func (d *Doctor) checkUserFiles() {
	recipesBase := filepath.Join(d.Root, "ai-specs", "recipes")
	if entries, err := os.ReadDir(recipesBase); err == nil {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		sort.Strings(names)
		for _, id := range names {
			overridesPath := filepath.Join(recipesBase, id, "overrides")
			if _, lerr := os.Lstat(overridesPath); lerr == nil {
				rel := "ai-specs/recipes/" + id + "/overrides/"
				d.add(WARN, "legacy-override",
					fmt.Sprintf("legacy overrides directory %s remains unmigrated", rel),
					"run 'ai-specs sync' to migrate overrides/templates/ or remove unused overrides/")
			}
		}
	}

	catalog := filepath.Join(d.Home, "catalog", "recipes")
	if !isDir(catalog) || !isFile(d.manifestPath()) {
		return
	}
	data := d.manifestData()
	if data == nil {
		return
	}
	recipes, ok := data.Table("recipes")
	if !ok || recipes == nil {
		return
	}
	managed := d.loadManagedOverrides()
	total, current, modified, missing, untracked := 0, 0, 0, 0, 0
	for _, rid := range recipes.Keys() {
		entry, ok := recipes.Table(rid)
		if !ok || entry == nil {
			continue
		}
		enabled, isBool := entry.Bool("enabled")
		if !isBool || !enabled {
			continue
		}
		recipeToml := filepath.Join(catalog, rid, "recipe.toml")
		if !isFile(recipeToml) {
			continue
		}
		recipe, err := schema.LoadRecipeToml(recipeToml)
		if err != nil || len(recipe.UserFiles) == 0 {
			continue
		}
		cfgTable, _ := entry.Table("config")
		mergedCfg := projectOwnedRecipeConfig(d.Root, data, rid, cfgTable)
		for _, uf := range recipe.UserFilesFor(mergedCfg) {
			total++
			dest := pyJoin(d.Root, uf.Target)
			switch sync.ClassifyUserFile(dest, managed[posixAsPosix(uf.Target)]) {
			case sync.UserFileCurrent:
				current++
			case sync.UserFileModified:
				modified++
			case sync.UserFileMissing:
				missing++
			case sync.UserFileUntracked:
				untracked++
			}
		}
	}
	if total > 0 {
		detail := fmt.Sprintf("%d current, %d modified", current, modified)
		if missing > 0 {
			detail += fmt.Sprintf(", %d missing", missing)
		}
		if untracked > 0 {
			detail += fmt.Sprintf(", %d untracked", untracked)
		}
		d.add(OK, "user-files",
			fmt.Sprintf("%d active user file(s) (%s)", total, detail))
	}
}
