package sync

// CLI-served recipe docs (cli-served-recipes T5, S1; v1.0.0 B1).
//
// A recipe README is repository documentation, not project material: the
// catalog keeps catalog/recipes/<id>/README.md, and sync neither writes it into
// ai-specs/recipes/<id>/ nor leaves an older copy there. Lock-recorded copies
// are always removed (with a notice when modified); unrecorded copies are
// removed when they belong to a retired recipe ID or match the catalog README
// bytes, while unknown user-authored content under an active recipe stays.
// tdd-flow is stricter: only bytes ai-specs shipped are removed, so an edited
// copy stays as the user's file. Empty retired recipe directories and emptied
// ai-specs/recipes/ parents are pruned too, without ever touching overrides/ or
// unrelated user files.

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"ai-specs.dev/ai-specs/internal/lock"
)

// retiredRecipeDirIDs lists retired recipe directory names under
// ai-specs/recipes/ whose README.md and empty directories are auto-cleaned on sync.
var retiredRecipeDirIDs = []string{
	"bitbucket-pr-flow",
	"git-pr-flow",
	"gitlab-mr-flow",
	"jinna-mcp-recipe",
	"session-context",
	"tdd-flow",
	"trello-mcp-workflow",
}

// shippedRetiredREADMEs lists, for a retired recipe whose edited README stays in
// the project, the sha256 of every README the catalog ever shipped for it. Other
// retired ids lose their README whatever its bytes.
var shippedRetiredREADMEs = map[string][]string{
	"tdd-flow": {
		"0c81e80e0a230a8371bba51f9a9d04d26caa693e832a77f6851625f1f840354c", // 1.0.0
		"42da5ae505c080415ad6220e145fcbbab9be3f05e4ae799be01261eaaa71df22", // 2.0.0
	},
}

// keepsEditedREADME reports whether the README at path is not provably one the
// catalog shipped, for a retired recipe that leaves user edits in place.
func keepsEditedREADME(id, path string) bool {
	shipped, ok := shippedRetiredREADMEs[id]
	if !ok {
		return false
	}
	digest, err := lock.Sha256OfFile(path)
	return err != nil || !slices.Contains(shipped, digest)
}

func isRetiredRecipeDirID(id string) bool {
	return slices.Contains(retiredRecipeDirIDs, id)
}

// recipeREADMEServesCLI reports whether a recipe's declared doc target is the
// README inside its own ai-specs/recipes/<id> directory (the CLI serves it).
func recipeREADMEServesCLI(recipeID, target string) bool {
	return posixAsPosix(target) == "ai-specs/recipes/"+recipeID+"/README.md"
}

// recipeREADMERecord reports whether a managed lock record names one of those
// targets, in a spelling the project tree can hold.
func recipeREADMERecord(rel string, record map[string]any) bool {
	recipe, _ := record["recipe"].(string)
	if kind, _ := record["kind"].(string); kind != "doc" || !fs.ValidPath(rel) || strings.Contains(rel, `\`) {
		return false
	}
	return recipeREADMEServesCLI(recipe, rel)
}

// retireRecipeREADMEDocs removes the recipe README copies older syncs recorded,
// removes unrecorded READMEs for retired recipe IDs or catalog-identical copies,
// and cleans up empty retired recipe directories (and empty ai-specs/recipes/).
// It runs on every sync, after materialization, so nothing regenerates them.
func retireRecipeREADMEDocs(root, home, lockPath string, out io.Writer) error {
	lk, err := lock.LoadLock(lockPath)
	if err != nil {
		return err
	}
	recipesBase := filepath.Join(root, "ai-specs", "recipes")
	var doomed []string
	for rel, record := range lk.Managed {
		if recipeREADMERecord(rel, record) {
			doomed = append(doomed, rel)
		}
	}
	lockChanged := false
	if len(doomed) > 0 {
		slices.Sort(doomed)
		for _, rel := range doomed {
			path := filepath.Join(root, filepath.FromSlash(rel))
			if err := projectWriteGuard(root, path, false); err != nil {
				return err
			}
			recorded, _ := lk.Managed[rel]["sha256"].(string)
			current, hashErr := lock.Sha256OfFile(path)
			id, _ := lk.Managed[rel]["recipe"].(string)
			if hashErr == nil && current != recorded && keepsEditedREADME(id, path) {
				// Dropping the record hands the file over: no later prune owns it.
				fmt.Fprintf(out, "  ! kept user-modified %s (recipe '%s' is retired; delete it if you no longer need it)\n", rel, id)
				delete(lk.Managed, rel)
				lockChanged = true
				continue
			}
			if recorded == "" || hashErr == nil && current != recorded {
				fmt.Fprintf(out, "  ✓ removed user-modified recipe README %s (ai-specs keeps recipe docs in its catalog)\n", rel)
			}
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
			if err := removeEmptiedParents(recipesBase, path); err != nil {
				return err
			}
			delete(lk.Managed, rel)
			lockChanged = true
		}
	}
	if lockChanged {
		if err := lock.WriteLock(lockPath, lk); err != nil {
			return err
		}
	}
	// Pre-lock / unrecorded README cleanup and empty retired dir sweep.
	entries, err := os.ReadDir(recipesBase)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		id := entry.Name()
		dir := filepath.Join(recipesBase, id)
		info, lerr := os.Lstat(dir)
		if lerr != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		readmePath := filepath.Join(dir, "README.md")
		rInfo, rerr := os.Lstat(readmePath)
		if rerr == nil && rInfo.Mode().IsRegular() {
			rel := "ai-specs/recipes/" + id + "/README.md"
			remove := false
			reason := ""
			if isRetiredRecipeDirID(id) {
				remove = !keepsEditedREADME(id, readmePath)
				reason = "retired"
			} else if home != "" {
				catalogREADME := filepath.Join(home, "catalog", "recipes", id, "README.md")
				if isRegularFilePath(catalogREADME) {
					catHash, cerr := lock.Sha256OfFile(catalogREADME)
					curHash, herr := lock.Sha256OfFile(readmePath)
					if cerr == nil && herr == nil && catHash == curHash {
						remove = true
						reason = "catalog"
					}
				}
			}
			if remove {
				if err := projectWriteGuard(root, readmePath, false); err != nil {
					return err
				}
				if err := os.Remove(readmePath); err != nil && !os.IsNotExist(err) {
					return err
				}
				fmt.Fprintf(out, "  ✓ removed %s recipe README %s (ai-specs keeps recipe docs in its catalog)\n", reason, rel)
				if err := removeEmptiedParents(recipesBase, readmePath); err != nil {
					return err
				}
			}
		}
		if isRetiredRecipeDirID(id) {
			if err := projectWriteGuard(root, dir, false); err != nil {
				return err
			}
			if err := removeEmptiedParents(recipesBase, filepath.Join(dir, "entry")); err != nil {
				return err
			}
		}
	}
	// If ai-specs/recipes/ itself is now completely empty, remove it.
	if info, lerr := os.Lstat(recipesBase); lerr == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		if err := os.Remove(recipesBase); err != nil && !os.IsNotExist(err) {
			// Non-empty (e.g. overrides/templates/* preserved) is expected.
			return nil
		}
	}
	return nil
}
