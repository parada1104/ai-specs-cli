package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"ai-specs.dev/ai-specs/internal/lock"
)

// TrackerRecipeID is the one tracker recipe; its provider is a config key.
const TrackerRecipeID = "tracker-flow"

// trackerRetiredRecipes maps the retired trello recipe id to the provider it named.
// jinna-mcp-recipe is a standalone MCP recipe and is deliberately not listed.
var trackerRetiredRecipes = []retiredProviderRecipe{
	{"trello-mcp-workflow", "trello", nil},
}

// MigrateTrackerRecipe rewrites [recipes.trello-mcp-workflow] to
// [recipes.tracker-flow] with provider = "trello", every other key verbatim. See
// MigrateVCSRecipe for the fail-closed rules.
func MigrateTrackerRecipe(manifestPath string) (oldID, provider string, err error) {
	return migrateProviderRecipe(manifestPath, TrackerRecipeID, trackerRetiredRecipes)
}

// ErrOverridesBothExist reports that the old overrides tree and the new one both
// exist, so nothing moved. Callers keep both trees and tell the user to merge them.
var ErrOverridesBothExist = errors.New("overrides already exist under the new recipe id")

// MigrateRetiredRecipeOverrides moves the project-owned overrides tree
// ai-specs/recipes/<oldID>/overrides to ai-specs/recipes/<newID>/overrides. It is
// a no-op when the old tree is absent. A symlink at the old or new overrides dir,
// the recipe dirs above them, or the path between them is refused before anything
// moves. When the new tree already exists nothing moves and ErrOverridesBothExist
// is returned.
//
// The lock's [managed."<old overrides path>/..."] records are re-keyed under the new
// path with recipe = newID and their sha256, source, kind and policy kept, so the
// moved templates keep their ownership. The lock is read before the rename (an
// unreadable lock refuses the move) and written only after it. If the lock write
// fails, the rename (and a newly created newID recipe dir) is rolled back so the
// overrides tree and lock remain consistent, returning moved = false with the error.
func MigrateRetiredRecipeOverrides(root, oldID, newID string) (bool, error) {
	oldRecipe := filepath.Join(root, "ai-specs", "recipes", oldID)
	newRecipe := filepath.Join(root, "ai-specs", "recipes", newID)
	oldDir := filepath.Join(oldRecipe, "overrides")
	newDir := filepath.Join(newRecipe, "overrides")

	if _, err := os.Lstat(oldDir); err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return false, nil
		}
		return false, err
	}
	for _, p := range []string{
		filepath.Join(root, "ai-specs"),
		filepath.Join(root, "ai-specs", "recipes"),
		oldRecipe, oldDir, newRecipe, newDir,
	} {
		fi, err := os.Lstat(p)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
				continue
			}
			return false, err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return false, fmt.Errorf("%s is a symlink; move the overrides by hand", p)
		}
	}
	if _, err := os.Lstat(newDir); err == nil {
		return false, ErrOverridesBothExist
	}
	lockPath := filepath.Join(root, "ai-specs", ".ai-specs.lock")
	lk, err := lock.LoadLock(lockPath)
	if err != nil {
		return false, fmt.Errorf("cannot read %s: %w; nothing was moved", lockPath, err)
	}
	_, newRecipeErr := os.Lstat(newRecipe)
	createdNewRecipe := errors.Is(newRecipeErr, fs.ErrNotExist)
	if err := os.MkdirAll(newRecipe, 0o755); err != nil {
		return false, err
	}
	if err := os.Rename(oldDir, newDir); err != nil {
		if createdNewRecipe {
			_ = os.Remove(newRecipe)
		}
		return false, err
	}
	if !rekeyOverrideRecords(lk, oldID, newID) {
		return true, nil
	}
	if err := lock.WriteLock(lockPath, lk); err != nil {
		if rbErr := os.Rename(newDir, oldDir); rbErr != nil {
			return true, fmt.Errorf("moved the overrides but cannot update %s: %w (and rollback failed: %v); the moved templates have no ownership record until the lock is fixed", lockPath, err, rbErr)
		}
		if createdNewRecipe {
			_ = os.Remove(newRecipe)
		}
		return false, fmt.Errorf("cannot update %s: %w; overrides move was rolled back", lockPath, err)
	}
	return true, nil
}

// rekeyOverrideRecords moves every managed record under ai-specs/recipes/<oldID>/overrides/
// to the same suffix under the new id, with recipe set to newID. It reports whether any
// record moved.
func rekeyOverrideRecords(lk *lock.Lock, oldID, newID string) bool {
	oldPrefix := "ai-specs/recipes/" + oldID + "/overrides/"
	newPrefix := "ai-specs/recipes/" + newID + "/overrides/"
	var keys []string
	for key := range lk.Managed {
		if strings.HasPrefix(key, oldPrefix) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		record := map[string]any{}
		for field, value := range lk.Managed[key] {
			record[field] = value
		}
		record["recipe"] = newID
		delete(lk.Managed, key)
		lk.Managed[newPrefix+strings.TrimPrefix(key, oldPrefix)] = record
	}
	return len(keys) > 0
}
