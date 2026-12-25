package sync

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/lock"
)

// retiredRecipes names recipes removed from the catalog, with what replaced
// them. Every manifest reader skips them (loadMaterializeRecipes), so the prune
// plan treats a listed one as removed and deletes its cache without any write;
// sync then drops its stale manifest segments once the prune preflight passed.
var retiredRecipes = map[string]string{
	"plan-build-flow": "ai-specs no longer grades plans or specs; your odd/ and openspec/ files are left as they are",
	"session-context": "now core: session-bootstrap, context-precedence",
	"tdd-flow":        "use [project].test_command and ai-specs verify",
}

// dropRetiredRecipes removes every [recipes.<id>] / [recipes.<id>.*] segment of
// a retired recipe, enabled or not, with the [[bindings]] entries naming it, and
// keeps the user's comments. An unreadable manifest is left alone for the later
// steps to diagnose; an entry the remover cannot cut (an inline table, a refused
// write) is reported and kept, since readers already skip it.
func dropRetiredRecipes(tomlPath string, stdout, stderr io.Writer) {
	manifest, err := config.LoadManifest(tomlPath)
	if err != nil {
		return
	}
	declared := map[string]bool{}
	if recipes, _ := manifest.Table("recipes"); recipes != nil {
		for _, id := range recipes.Keys() {
			declared[id] = true
		}
	}
	if bindings, ok := manifest.Get("bindings"); ok {
		for _, binding := range resolvedConfigBindingTables(bindings) {
			if id, ok := binding.String("recipe"); ok {
				declared[id] = true
			}
		}
	}
	var present []string
	for id := range retiredRecipes {
		if declared[id] {
			present = append(present, id)
		}
	}
	sort.Strings(present)
	for _, id := range present {
		if _, _, err := config.RemoveRetiredRecipeSegments(tomlPath, id); err != nil {
			fmt.Fprintf(stderr, "  ! recipe '%s' is retired (%s) but could not be removed from ai-specs/ai-specs.toml; delete it by hand: %s\n",
				id, retiredRecipes[id], strings.TrimSpace(err.Error()))
			continue
		}
		fmt.Fprintf(stdout, "  ✓ recipe '%s' is retired (%s); removed it from ai-specs/ai-specs.toml\n", id, retiredRecipes[id])
	}
}

// backupEditedRetiredCommand saves a retired recipe's recorded command copy the
// user edited to the project cache before it is removed, with one notice. The
// agent directory cannot keep the file: sync owns it. Unedited copies and other
// recipes' commands need no backup.
func backupEditedRetiredCommand(root, home, rel, path string, record map[string]any, out io.Writer) error {
	id, _ := record["recipe"].(string)
	recorded, _ := record["sha256"].(string)
	if _, retired := retiredRecipes[id]; !retired {
		return nil
	}
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	if current, err := lock.Sha256OfFile(path); err != nil || current == recorded {
		return err
	}
	backup, err := BackupUserFile(root, home, rel, path)
	if err != nil {
		return fmt.Errorf("cannot back up %s before removal: %w", rel, err)
	}
	fmt.Fprintf(out, "  ! removed user-modified command %s (recipe '%s' is retired)\n", rel, id)
	fmt.Fprintf(out, "    your copy is saved at %s\n", backup)
	return nil
}
