package sync

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
)

// retiredRecipes names catalog recipes folded into the core, with what replaced
// them. Every manifest reader skips them (loadMaterializeRecipes), so the prune
// plan treats a listed one as removed and deletes its cache without any write;
// sync then drops its stale manifest segments once the prune preflight passed.
var retiredRecipes = map[string]string{
	"session-context": "now core: session-bootstrap, context-precedence",
}

// dropRetiredRecipes removes every [recipes.<id>] / [recipes.<id>.*] segment of
// a retired recipe, enabled or not. An unreadable manifest is left alone for
// the later steps to diagnose; an entry the remover cannot cut (an inline
// table, a refused write) is reported and kept, since readers already skip it.
func dropRetiredRecipes(tomlPath string, stdout, stderr io.Writer) {
	manifest, err := config.LoadManifest(tomlPath)
	if err != nil {
		return
	}
	recipes, _ := manifest.Table("recipes")
	if recipes == nil {
		return
	}
	var present []string
	for _, id := range recipes.Keys() {
		if _, ok := retiredRecipes[id]; ok {
			present = append(present, id)
		}
	}
	sort.Strings(present)
	for _, id := range present {
		if _, _, err := config.RemoveRecipeSegments(tomlPath, id); err != nil {
			fmt.Fprintf(stderr, "  ! recipe '%s' is retired (%s) but could not be removed from ai-specs/ai-specs.toml; delete it by hand: %s\n",
				id, retiredRecipes[id], strings.TrimSpace(err.Error()))
			continue
		}
		fmt.Fprintf(stdout, "  ✓ recipe '%s' is retired (%s); removed it from ai-specs/ai-specs.toml\n", id, retiredRecipes[id])
	}
}
