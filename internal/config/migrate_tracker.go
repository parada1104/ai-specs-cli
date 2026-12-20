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

// MigrateRetiredRecipeOverrides moves a retired recipe's project-owned files
// into the replacement recipe:
//   - ai-specs/recipes/<oldID>/overrides/templates -> ai-specs/recipes/<newID>/templates
//     (with lock records re-keyed and kind = "user-file")
//   - any remaining ai-specs/recipes/<oldID>/overrides -> ai-specs/recipes/<newID>/overrides
//     (preserving existing kind/policy and updating recipe = newID)
//
// It is a no-op when the old overrides tree is absent. A symlink at any
// involved directory refuses the move before anything changes. When the
// destination tree already exists nothing moves and ErrOverridesBothExist is
// returned. The lock is read before any rename and written only after; if the
// lock write fails, all renames (and a newly created newID recipe dir) are
// rolled back.
func MigrateRetiredRecipeOverrides(root, oldID, newID string) (bool, error) {
	oldRecipe := filepath.Join(root, "ai-specs", "recipes", oldID)
	newRecipe := filepath.Join(root, "ai-specs", "recipes", newID)
	oldDir := filepath.Join(oldRecipe, "overrides")
	oldTemplates := filepath.Join(oldDir, "templates")
	newDir := filepath.Join(newRecipe, "overrides")
	newTemplates := filepath.Join(newRecipe, "templates")

	if _, err := os.Lstat(oldDir); err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return false, nil
		}
		return false, err
	}
	for _, p := range []string{
		filepath.Join(root, "ai-specs"),
		filepath.Join(root, "ai-specs", "recipes"),
		oldRecipe, oldDir, oldTemplates, newRecipe, newDir, newTemplates,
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
	oldEntries, err := os.ReadDir(oldDir)
	if err != nil {
		return false, err
	}
	hasTemplates := false
	hasOther := false
	if fi, lerr := os.Lstat(oldTemplates); lerr == nil && fi.IsDir() {
		hasTemplates = true
		for _, entry := range oldEntries {
			if entry.Name() != "templates" {
				hasOther = true
				break
			}
		}
	} else {
		hasOther = true
	}
	if hasTemplates {
		if _, err := os.Lstat(newTemplates); err == nil {
			return false, ErrOverridesBothExist
		}
	}
	if hasOther {
		if _, err := os.Lstat(newDir); err == nil {
			return false, ErrOverridesBothExist
		}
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
	cleanupNewRecipe := func() {
		if createdNewRecipe {
			_ = os.Remove(newRecipe)
		}
	}
	movedTemplates := false
	movedOther := false
	if hasTemplates {
		if err := os.Rename(oldTemplates, newTemplates); err != nil {
			cleanupNewRecipe()
			return false, err
		}
		movedTemplates = true
		if !hasOther {
			_ = os.Remove(oldDir)
		}
	}
	if hasOther {
		if err := os.Rename(oldDir, newDir); err != nil {
			if movedTemplates {
				_ = os.MkdirAll(oldDir, 0o755)
				_ = os.Rename(newTemplates, oldTemplates)
			}
			cleanupNewRecipe()
			return false, err
		}
		movedOther = true
	}
	if !rekeyOverrideRecords(lk, oldID, newID) {
		return true, nil
	}
	if err := lock.WriteLock(lockPath, lk); err != nil {
		var rbErrs []error
		if movedOther {
			if rbErr := os.Rename(newDir, oldDir); rbErr != nil {
				rbErrs = append(rbErrs, rbErr)
			}
		}
		if movedTemplates {
			if !movedOther {
				_ = os.MkdirAll(oldDir, 0o755)
			}
			if rbErr := os.Rename(newTemplates, oldTemplates); rbErr != nil {
				rbErrs = append(rbErrs, rbErr)
			}
		}
		if len(rbErrs) > 0 {
			return true, fmt.Errorf("moved the overrides but cannot update %s: %w (and rollback failed: %v); the moved templates have no ownership record until the lock is fixed", lockPath, err, errors.Join(rbErrs...))
		}
		cleanupNewRecipe()
		return false, fmt.Errorf("cannot update %s: %w; overrides move was rolled back", lockPath, err)
	}
	return true, nil
}

// rekeyOverrideRecords moves managed records under ai-specs/recipes/<oldID>/overrides/:
//   - overrides/templates/... -> ai-specs/recipes/<newID>/templates/... (recipe = newID, kind = "user-file")
//   - any other overrides/... -> ai-specs/recipes/<newID>/overrides/... (recipe = newID)
//
// It reports whether any record moved.
func rekeyOverrideRecords(lk *lock.Lock, oldID, newID string) bool {
	oldTplPrefix := "ai-specs/recipes/" + oldID + "/overrides/templates/"
	newTplPrefix := "ai-specs/recipes/" + newID + "/templates/"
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
		if strings.HasPrefix(key, oldTplPrefix) {
			record["kind"] = "user-file"
			lk.Managed[newTplPrefix+strings.TrimPrefix(key, oldTplPrefix)] = record
		} else {
			lk.Managed[newPrefix+strings.TrimPrefix(key, oldPrefix)] = record
		}
	}
	return len(keys) > 0
}
