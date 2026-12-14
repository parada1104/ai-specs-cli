package sync

import (
	"fmt"
	"io"
	"sort"

	"ai-specs.dev/ai-specs/internal/config"
)

// retiredRecipes names catalog recipes folded into the core, with what replaced
// them. Sync drops their stale manifest segments so a project that still lists
// one keeps syncing; the prune plan then treats it as disabled and removes its
// cache like any other recipe that left the manifest.
var retiredRecipes = map[string]string{
	"session-context": "now core: session-bootstrap, context-precedence",
}

// dropRetiredRecipes removes every [recipes.<id>] / [recipes.<id>.*] segment of
// a retired recipe, enabled or not. An unreadable manifest is left alone for
// the later steps to diagnose.
func dropRetiredRecipes(tomlPath string, stdout io.Writer) error {
	manifest, err := config.LoadManifest(tomlPath)
	if err != nil {
		return nil
	}
	var present []string
	for _, recipe := range loadMaterializeRecipes(manifest) {
		if _, ok := retiredRecipes[recipe.ID]; ok {
			present = append(present, recipe.ID)
		}
	}
	sort.Strings(present)
	for _, id := range present {
		if _, _, err := config.RemoveRecipeSegments(tomlPath, id); err != nil {
			return fmt.Errorf("cannot remove retired recipe '%s': %w", id, err)
		}
		fmt.Fprintf(stdout, "  ✓ recipe '%s' is retired (%s); removed it from ai-specs/ai-specs.toml\n", id, retiredRecipes[id])
	}
	return nil
}
