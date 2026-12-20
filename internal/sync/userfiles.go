package sync

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/lock"
	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/toml"
)

// UserFileKind is the [managed.*] lock kind recorded for [[provides.user_files]].
const UserFileKind = "user-file"

// UserFileState classifies a declared user file on disk against its lock record.
const (
	UserFileCurrent   = "current"
	UserFileModified  = "modified"
	UserFileMissing   = "missing"
	UserFileUntracked = "untracked"
)

// UserFileInfo describes one declared [[provides.user_files]] entry for CLI
// inspection and doctor reporting.
type UserFileInfo struct {
	RecipeID    string
	Source      string
	Target      string
	Description string
	Active      bool
	State       string
}

// BackupUserFile saves a user file's exact bytes into the immutable project
// cache backup directory, preserving the original file extension (e.g. .md,
// .yml, .json) instead of appending .sh, and returns the saved backup path.
func BackupUserFile(root, home, rel, filePath string) (string, error) {
	ext := strings.ToLower(path.Ext(strings.TrimSpace(rel)))
	if ext == "" {
		ext = ".bak"
	}
	return backupFileWithExt(root, home, rel, filePath, ext)
}

// ClassifyUserFile classifies a user file target on disk against its lock
// entry. Missing returns UserFileMissing; a symlink, directory, or unreadable
// file returns UserFileModified; a tracked file matching its recorded sha256
// returns UserFileCurrent; a tracked file differing from its recorded sha256
// returns UserFileModified; an untracked regular file returns UserFileUntracked.
func ClassifyUserFile(dest string, record map[string]any) string {
	info, err := os.Lstat(dest)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return UserFileMissing
	}
	if err != nil || !info.Mode().IsRegular() {
		return UserFileModified
	}
	recordedSHA, _ := record["sha256"].(string)
	recordedSHA = strings.TrimSpace(recordedSHA)
	if recordedSHA == "" {
		return UserFileUntracked
	}
	diskSHA, err := lock.Sha256OfFile(dest)
	if err != nil || diskSHA != recordedSHA {
		return UserFileModified
	}
	return UserFileCurrent
}

// WriteUserFileAtomic writes data to dest atomically with mode 0644 (ignoring
// umask via explicit Chmod before rename).
func WriteUserFileAtomic(dest string, data []byte) error {
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".user-file-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, dest)
}

// validateUserFileEntry enforces the content-only guardrails during sync and
// reset (same rules as schema validation).
func validateUserFileEntry(recipeID, recipeDir string, uf *schema.UserFileRef) (string, error) {
	ctx := "[provides.user_files]"
	if err := schema.ValidateUserFileSource(uf.Source, recipeDir, ctx); err != nil {
		return "", err
	}
	return schema.ValidateUserFileTarget(recipeID, uf.Target, ctx)
}

// setUserFileLockRecord writes a user-file provenance record without policy.
func setUserFileLockRecord(lk *lock.Lock, target, sha, recipeID, source string) {
	kind := UserFileKind
	if lk.Managed == nil {
		lk.Managed = map[string]map[string]any{}
	}
	lk.Managed[target] = map[string]any{
		"sha256": sha,
		"recipe": recipeID,
		"source": source,
		"kind":   kind,
	}
}

// materializeUserFileArtifact materializes one active [[provides.user_files]]
// entry with mode 0644 and non-clobbering not_exists semantics.
func materializeUserFileArtifact(req materializeArtifactRequest, recipeDir, lockPath string, uf *schema.UserFileRef) (string, error) {
	target, err := validateUserFileEntry(req.Recipe.ID, recipeDir, uf)
	if err != nil {
		return "", err
	}
	src := filepath.Join(recipeDir, filepath.FromSlash(uf.Source))
	dest := filepath.Join(req.ProjectRoot, filepath.FromSlash(target))

	srcInfo, err := os.Stat(src)
	if err != nil || !srcInfo.Mode().IsRegular() {
		return "", fmt.Errorf("user_file source not found: %s", src)
	}
	if err := projectWriteGuard(req.ProjectRoot, dest, true); err != nil {
		return "", err
	}
	srcBytes, err := os.ReadFile(src)
	if err != nil {
		return "", fmt.Errorf("read user_file source %s: %w", src, err)
	}
	srcSHA := lock.Sha256Bytes(srcBytes)

	lk, err := lock.LoadLock(lockPath)
	if err != nil {
		return "", err
	}
	record := lk.Managed[target]
	recordedSHA, _ := record["sha256"].(string)
	recordedSHA = strings.TrimSpace(recordedSHA)

	info, lerr := os.Lstat(dest)
	if lerr != nil && !errors.Is(lerr, fs.ErrNotExist) && !errors.Is(lerr, syscall.ENOTDIR) {
		return "", lerr
	}
	if lerr == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			warnf(req.Stderr, "preserving non-regular user-file target %s without assigning ownership", target)
			return target, nil
		}
		diskBytes, err := os.ReadFile(dest)
		if err != nil {
			return "", err
		}
		diskSHA := lock.Sha256Bytes(diskBytes)

		switch {
		case recordedSHA != "" && diskSHA == recordedSHA:
			if diskSHA == srcSHA {
				// Current; backfill provenance metadata if incomplete without rewriting.
				recRecipe, _ := record["recipe"].(string)
				recSource, _ := record["source"].(string)
				recKind, _ := record["kind"].(string)
				if recRecipe != req.Recipe.ID || recSource != uf.Source || recKind != UserFileKind {
					if err := applyLockRecord(lockPath, func(l *lock.Lock) {
						setUserFileLockRecord(l, target, srcSHA, req.Recipe.ID, uf.Source)
					}); err != nil {
						return "", err
					}
				}
				fmt.Fprintf(req.Stdout, "    · user-file current %s\n", target)
				return target, nil
			}
			// Unmodified relative to lock baseline, and catalog updated -> refresh cleanly.
			if err := WriteUserFileAtomic(dest, srcBytes); err != nil {
				return "", err
			}
			if err := applyLockRecord(lockPath, func(l *lock.Lock) {
				setUserFileLockRecord(l, target, srcSHA, req.Recipe.ID, uf.Source)
			}); err != nil {
				return "", err
			}
			fmt.Fprintf(req.Stdout, "  \u2139 refreshed user-file %s\n", target)
			fmt.Fprintf(req.Stdout, "    ✓ user-file %s\n", target)
			return target, nil

		case recordedSHA != "" && diskSHA != recordedSHA:
			// User-modified: preserve silently without clobbering.
			fmt.Fprintf(req.Stdout, "    · user-file preserved (modified) %s\n", target)
			return target, nil

		default:
			// Untracked on disk.
			if diskSHA == srcSHA {
				// Byte-identical to source: backfill lock provenance without rewriting.
				if err := applyLockRecord(lockPath, func(l *lock.Lock) {
					setUserFileLockRecord(l, target, diskSHA, req.Recipe.ID, uf.Source)
				}); err != nil {
					return "", err
				}
				fmt.Fprintf(req.Stdout, "    · user-file tracked (identical) %s\n", target)
				return target, nil
			}
			// Untracked with different content: preserve silently without clobbering.
			fmt.Fprintf(req.Stdout, "    · user-file preserved (untracked) %s\n", target)
			return target, nil
		}
	}

	// Target absent: materialize with mode 0644 and record lock provenance.
	if err := WriteUserFileAtomic(dest, srcBytes); err != nil {
		return "", err
	}
	if err := applyLockRecord(lockPath, func(l *lock.Lock) {
		setUserFileLockRecord(l, target, srcSHA, req.Recipe.ID, uf.Source)
	}); err != nil {
		return "", err
	}
	fmt.Fprintf(req.Stdout, "    ✓ user-file %s\n", target)
	return target, nil
}

// pruneInactiveUserFiles removes unmodified kind = "user-file" targets that are
// no longer active (because their recipe was disabled, when_config no longer
// matches after a provider switch, or the entry was removed from the catalog).
// User-modified files are always preserved with a clear non-fatal notice.
func pruneInactiveUserFiles(root, lockPath string, activeUserFiles map[string]bool, out io.Writer) error {
	lk, err := lock.LoadLock(lockPath)
	if err != nil {
		return err
	}
	recipesBase := filepath.Join(root, "ai-specs", "recipes")
	var rels []string
	for rel, rec := range lk.Managed {
		if kind, _ := rec["kind"].(string); kind != UserFileKind {
			continue
		}
		if activeUserFiles[rel] {
			continue
		}
		rels = append(rels, rel)
	}
	if len(rels) == 0 {
		return nil
	}
	slices.Sort(rels)
	changed := false
	for _, rel := range rels {
		rec := lk.Managed[rel]
		if !fs.ValidPath(rel) || strings.Contains(rel, `\`) || !strings.HasPrefix(rel, "ai-specs/recipes/") {
			continue
		}
		dest := filepath.Join(root, filepath.FromSlash(rel))
		info, lerr := os.Lstat(dest)
		if errors.Is(lerr, fs.ErrNotExist) || errors.Is(lerr, syscall.ENOTDIR) {
			delete(lk.Managed, rel)
			changed = true
			continue
		}
		if lerr != nil {
			fmt.Fprintf(out, "  ! preserved user-file %s (no longer active; cannot inspect: %v)\n", rel, lerr)
			continue
		}
		if !info.Mode().IsRegular() {
			fmt.Fprintf(out, "  ! preserved non-regular user-file %s (no longer active; remove manually if unneeded)\n", rel)
			continue
		}
		if err := projectWriteGuard(root, dest, false); err != nil {
			return err
		}
		recordedSHA, _ := rec["sha256"].(string)
		recordedSHA = strings.TrimSpace(recordedSHA)
		currentSHA, hashErr := lock.Sha256OfFile(dest)
		if hashErr == nil && recordedSHA != "" && currentSHA == recordedSHA {
			if err := os.Remove(dest); err != nil && !os.IsNotExist(err) {
				return err
			}
			if err := removeEmptiedParents(recipesBase, dest); err != nil {
				return err
			}
			delete(lk.Managed, rel)
			changed = true
			fmt.Fprintf(out, "  ✓ removed inactive user-file %s\n", rel)
		} else {
			fmt.Fprintf(out, "  ! preserved modified user-file %s (no longer active; remove manually if unneeded)\n", rel)
		}
	}
	if changed {
		return lock.WriteLock(lockPath, lk)
	}
	return nil
}

// MigrateLegacyRecipeOverridesTemplates migrates existing files under
// ai-specs/recipes/<id>/overrides/templates/ to ai-specs/recipes/<id>/templates/
// on sync:
//   - user edits are preserved verbatim;
//   - .ai-specs.lock keys are re-keyed and stamped with kind = "user-file";
//   - identical existing destinations drop the redundant legacy file safely;
//   - conflicting destinations (different content or non-regular) are left
//     untouched with a clear warning (never overwritten);
//   - emptied overrides/templates/ and overrides/ directories are pruned.
func MigrateLegacyRecipeOverridesTemplates(root, lockPath string, stdout, stderr io.Writer) error {
	recipesBase := filepath.Join(root, "ai-specs", "recipes")
	if fi, err := os.Lstat(recipesBase); err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return nil
		}
		return err
	} else if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	entries, err := os.ReadDir(recipesBase)
	if err != nil {
		return err
	}
	// Quick check whether any recipe actually has overrides/templates.
	type candidate struct {
		id     string
		legacy string
	}
	var candidates []candidate
	for _, entry := range entries {
		id := entry.Name()
		// Retired recipe IDs with dedicated rename migration (e.g.
		// trello-mcp-workflow -> tracker-flow) are owned by
		// config.MigrateRetiredRecipeOverrides so a destination conflict keeps
		// the legacy tree untouched under its original path.
		if isRetiredRecipeDirID(id) {
			continue
		}
		recipeDir := filepath.Join(recipesBase, id)
		overridesDir := filepath.Join(recipeDir, "overrides")
		legacyDir := filepath.Join(overridesDir, "templates")
		rInfo, rerr := os.Lstat(recipeDir)
		if rerr != nil || !rInfo.IsDir() || rInfo.Mode()&os.ModeSymlink != 0 {
			continue
		}
		oInfo, oerr := os.Lstat(overridesDir)
		if oerr != nil {
			continue
		}
		if oInfo.Mode()&os.ModeSymlink != 0 {
			fmt.Fprintf(stderr, "  ! kept ai-specs/recipes/%s/overrides: directory is a symlink; migrate by hand\n", id)
			continue
		}
		if !oInfo.IsDir() {
			continue
		}
		lInfo, lerr := os.Lstat(legacyDir)
		if lerr != nil {
			continue
		}
		if lInfo.Mode()&os.ModeSymlink != 0 {
			fmt.Fprintf(stderr, "  ! kept ai-specs/recipes/%s/overrides/templates: directory is a symlink; migrate by hand\n", id)
			continue
		}
		if !lInfo.IsDir() {
			continue
		}
		candidates = append(candidates, candidate{id: id, legacy: legacyDir})
	}
	if len(candidates) == 0 {
		return nil
	}
	lk, err := lock.LoadLock(lockPath)
	if err != nil {
		return fmt.Errorf("cannot read %s: %w; legacy overrides/templates were not migrated", lockPath, err)
	}
	type movedRecord struct {
		oldPath string
		newPath string
		created bool
	}
	var moved []movedRecord
	var notices []string
	lockChanged := false

	for _, cand := range candidates {
		overridesDir := filepath.Join(recipesBase, cand.id, "overrides")
		newBase := filepath.Join(recipesBase, cand.id, "templates")
		if err := filepath.WalkDir(cand.legacy, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			relUnderTpl, err := filepath.Rel(cand.legacy, p)
			if err != nil {
				return err
			}
			relPosix := filepath.ToSlash(relUnderTpl)
			oldRel := "ai-specs/recipes/" + cand.id + "/overrides/templates/" + relPosix
			newRel := "ai-specs/recipes/" + cand.id + "/templates/" + relPosix
			dstPath := filepath.Join(newBase, relUnderTpl)

			if d.Type()&os.ModeSymlink != 0 || !d.Type().IsRegular() {
				fmt.Fprintf(stderr, "  ! kept %s: not a regular file; migrate by hand\n", oldRel)
				return nil
			}
			if err := projectWriteGuard(root, p, false); err != nil {
				fmt.Fprintf(stderr, "  ! kept %s: %v\n", oldRel, err)
				return nil
			}
			if err := projectWriteGuard(root, dstPath, true); err != nil {
				fmt.Fprintf(stderr, "  ! kept %s: %v\n", oldRel, err)
				return nil
			}

			if dstInfo, derr := os.Lstat(dstPath); derr == nil {
				if dstInfo.Mode().IsRegular() {
					srcSHA, serr := lock.Sha256OfFile(p)
					dstSHA, derr2 := lock.Sha256OfFile(dstPath)
					if serr == nil && derr2 == nil && srcSHA == dstSHA {
						// Byte-identical destination: persist the updated lock BEFORE
						// removing the legacy source file so a lock write failure never
						// drops provenance or strands the file.
						if oldRec, hasOld := lk.Managed[oldRel]; hasOld {
							prevNew, hadNew := lk.Managed[newRel]
							if !hadNew {
								newRec := copyLockRecord(oldRec)
								newRec["recipe"] = cand.id
								newRec["kind"] = UserFileKind
								lk.Managed[newRel] = newRec
							}
							delete(lk.Managed, oldRel)
							if werr := lock.WriteLock(lockPath, lk); werr != nil {
								lk.Managed[oldRel] = oldRec
								if !hadNew {
									delete(lk.Managed, newRel)
								} else {
									lk.Managed[newRel] = prevNew
								}
								return fmt.Errorf("cannot update %s before removing %s: %w", lockPath, oldRel, werr)
							}
							lockChanged = false
						}
						if rmErr := os.Remove(p); rmErr != nil && !os.IsNotExist(rmErr) {
							return rmErr
						}
						notices = append(notices, fmt.Sprintf("  ✓ migrated %s → %s (identical; removed legacy copy)", oldRel, newRel))
						return nil
					}
				}
				fmt.Fprintf(stderr, "  ! kept %s: %s already exists with different content; merge them by hand\n", oldRel, newRel)
				return nil
			} else if !errors.Is(derr, fs.ErrNotExist) && !errors.Is(derr, syscall.ENOTDIR) {
				return derr
			}

			if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
				return err
			}
			if err := os.Rename(p, dstPath); err != nil {
				return err
			}
			moved = append(moved, movedRecord{oldPath: p, newPath: dstPath, created: true})
			if oldRec, hasOld := lk.Managed[oldRel]; hasOld {
				newRec := copyLockRecord(oldRec)
				newRec["recipe"] = cand.id
				newRec["kind"] = UserFileKind
				delete(lk.Managed, oldRel)
				lk.Managed[newRel] = newRec
				lockChanged = true
			}
			notices = append(notices, fmt.Sprintf("  ✓ migrated %s → %s", oldRel, newRel))
			return nil
		}); err != nil {
			// Roll back files moved so far on walk error.
			for i := len(moved) - 1; i >= 0; i-- {
				_ = os.MkdirAll(filepath.Dir(moved[i].oldPath), 0o755)
				_ = os.Rename(moved[i].newPath, moved[i].oldPath)
			}
			return err
		}

		// Prune emptied subdirectories under overrides/templates/, then overrides/templates/, then overrides/.
		pruneEmptyDirsBottomUp(cand.legacy)
		_ = os.Remove(cand.legacy)
		_ = os.Remove(overridesDir)
	}

	if lockChanged {
		if err := lock.WriteLock(lockPath, lk); err != nil {
			for i := len(moved) - 1; i >= 0; i-- {
				_ = os.MkdirAll(filepath.Dir(moved[i].oldPath), 0o755)
				_ = os.Rename(moved[i].newPath, moved[i].oldPath)
				_ = removeEmptiedParents(recipesBase, moved[i].newPath)
			}
			return fmt.Errorf("cannot update %s after migrating overrides/templates: %w; migration was rolled back", lockPath, err)
		}
	}
	for _, line := range notices {
		fmt.Fprintln(stdout, line)
	}
	return nil
}

func copyLockRecord(src map[string]any) map[string]any {
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// pruneEmptyDirsBottomUp removes empty subdirectories inside dir (not dir itself).
func pruneEmptyDirsBottomUp(dir string) {
	var dirs []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != dir {
			dirs = append(dirs, p)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i])
	}
}

// ListUserFiles inspects declared [[provides.user_files]] for one enabled
// recipe (when recipeID != "") or all enabled recipes (when recipeID == "").
func ListUserFiles(root, home, recipeID string) ([]UserFileInfo, error) {
	manifestPath := materializeManifestPath(root)
	manifest, err := config.LoadManifest(manifestPath)
	if err != nil {
		return nil, err
	}
	catalogDir := filepath.Join(home, "catalog", "recipes")
	lockPath := filepath.Join(root, "ai-specs", ".ai-specs.lock")
	lk, err := lock.LoadLock(lockPath)
	if err != nil {
		return nil, err
	}
	recipes := loadMaterializeRecipes(manifest)
	foundRecipe := false
	var out []UserFileInfo
	for _, entry := range recipes {
		if !entry.Enabled {
			continue
		}
		if recipeID != "" && entry.ID != recipeID {
			continue
		}
		foundRecipe = true
		recipeDir := filepath.Join(catalogDir, entry.ID)
		loaded, err := schema.LoadRecipeToml(filepath.Join(recipeDir, "recipe.toml"))
		if err != nil {
			// When listing across all enabled recipes, tolerate an enabled recipe
			// that is absent from the catalog (or unreadable) rather than failing
			// the entire listing.
			if recipeID == "" {
				continue
			}
			return nil, err
		}
		if len(loaded.UserFiles) == 0 {
			continue
		}
		mergedCfg, err := resolvedRecipeConfigForCLI(root, manifestPath, catalogDir, entry.ID)
		if err != nil {
			// Tolerate missing runtime-required config keys (e.g. board_id) when
			// inspecting user_files: merge declared defaults with raw manifest
			// overrides so when_config evaluation still works.
			mergedCfg = bestEffortRecipeConfig(root, manifest, entry.ID, loaded)
		}
		for _, uf := range loaded.UserFiles {
			active := loaded.WhenConfigHolds(uf.WhenConfig, mergedCfg)
			dest := filepath.Join(root, filepath.FromSlash(uf.Target))
			rec := lk.Managed[uf.Target]
			var state string
			if recSource, _ := rec["source"].(string); !active && (recSource == "" || recSource != uf.Source) {
				state = UserFileMissing
			} else {
				state = ClassifyUserFile(dest, rec)
			}
			out = append(out, UserFileInfo{
				RecipeID:    entry.ID,
				Source:      uf.Source,
				Target:      uf.Target,
				Description: uf.Description,
				Active:      active,
				State:       state,
			})
		}
	}
	if recipeID != "" && !foundRecipe {
		return nil, fmt.Errorf("recipe '%s' is not enabled in ai-specs/ai-specs.toml", recipeID)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].RecipeID != out[j].RecipeID {
			return out[i].RecipeID < out[j].RecipeID
		}
		return out[i].Target < out[j].Target
	})
	return out, nil
}

// ResetUserFiles restores the catalog default file(s) for active
// [[provides.user_files]] of recipeID (all active entries, or only the entry
// matching fileFilter). Before overwriting any user-modified or untracked
// divergent file, it backs the file up via BackupUserFile and prints the exact
// backup path.
func ResetUserFiles(root, home, recipeID, fileFilter string, stdout io.Writer) error {
	if stdout == nil {
		stdout = io.Discard
	}
	manifestPath := materializeManifestPath(root)
	manifest, err := config.LoadManifest(manifestPath)
	if err != nil {
		return err
	}
	enabled := false
	for _, entry := range loadMaterializeRecipes(manifest) {
		if entry.Enabled && entry.ID == recipeID {
			enabled = true
			break
		}
	}
	if !enabled {
		return fmt.Errorf("recipe '%s' is not enabled in ai-specs/ai-specs.toml", recipeID)
	}
	catalogDir := filepath.Join(home, "catalog", "recipes")
	recipeDir := filepath.Join(catalogDir, recipeID)
	loaded, err := schema.LoadRecipeToml(filepath.Join(recipeDir, "recipe.toml"))
	if err != nil {
		return err
	}
	mergedCfg, err := resolvedRecipeConfigForCLI(root, manifestPath, catalogDir, recipeID)
	if err != nil {
		return err
	}
	active := loaded.UserFilesFor(mergedCfg)
	if len(active) == 0 {
		return fmt.Errorf("recipe '%s' has no active user_files", recipeID)
	}
	var selected []*schema.UserFileRef
	if fileFilter == "" {
		selected = active
	} else {
		normFilter := posixAsPosix(strings.TrimSpace(fileFilter))
		for _, uf := range active {
			if uf.Target == normFilter || uf.Source == normFilter || path.Base(uf.Target) == normFilter {
				selected = append(selected, uf)
			}
		}
		if len(selected) == 0 {
			names := make([]string, len(active))
			for i, uf := range active {
				names[i] = path.Base(uf.Target)
			}
			return fmt.Errorf("user_file '%s' not found among active files for recipe '%s' (available: %s)",
				fileFilter, recipeID, strings.Join(names, ", "))
		}
	}

	lockPath := filepath.Join(root, "ai-specs", ".ai-specs.lock")
	for _, uf := range selected {
		target, err := validateUserFileEntry(recipeID, recipeDir, uf)
		if err != nil {
			return err
		}
		src := filepath.Join(recipeDir, filepath.FromSlash(uf.Source))
		dest := filepath.Join(root, filepath.FromSlash(target))
		srcInfo, err := os.Stat(src)
		if err != nil || !srcInfo.Mode().IsRegular() {
			return fmt.Errorf("user_file source not found: %s", src)
		}
		if err := projectWriteGuard(root, dest, true); err != nil {
			return err
		}
		srcBytes, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		srcSHA := lock.Sha256Bytes(srcBytes)

		lk, err := lock.LoadLock(lockPath)
		if err != nil {
			return err
		}
		recordedSHA, _ := lk.Managed[target]["sha256"].(string)
		recordedSHA = strings.TrimSpace(recordedSHA)

		if info, lerr := os.Lstat(dest); lerr == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
				return fmt.Errorf("refusing to overwrite non-regular path %s", target)
			}
			diskSHA, herr := lock.Sha256OfFile(dest)
			divergent := herr != nil || (recordedSHA != "" && diskSHA != recordedSHA) || (recordedSHA == "" && diskSHA != srcSHA)
			if divergent {
				backupPath, berr := BackupUserFile(root, home, target, dest)
				if berr != nil {
					return fmt.Errorf("cannot back up %s before reset: %w", target, berr)
				}
				if backupPath != "" {
					fmt.Fprintf(stdout, "  backup saved at %s\n", backupPath)
				}
			}
		} else if !errors.Is(lerr, fs.ErrNotExist) && !errors.Is(lerr, syscall.ENOTDIR) {
			return lerr
		}

		if err := WriteUserFileAtomic(dest, srcBytes); err != nil {
			return err
		}
		if err := applyLockRecord(lockPath, func(l *lock.Lock) {
			setUserFileLockRecord(l, target, srcSHA, recipeID, uf.Source)
		}); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "  ✓ reset %s\n", target)
	}
	return nil
}

// resolvedRecipeConfigForCLI resolves a recipe's effective config (defaults +
// manifest overrides + project-owned keys) using the same merger as sync.
func resolvedRecipeConfigForCLI(root, manifestPath, catalogDir, recipeID string) (map[string]any, error) {
	merge, err := PlanMergeConfig(MergeConfigRequest{
		RecipePath:   filepath.Join(catalogDir, recipeID, "recipe.toml"),
		ManifestPath: manifestPath,
		RecipeID:     recipeID,
	})
	if err != nil {
		return nil, err
	}
	if merge.Error != "" {
		return nil, errors.New(merge.Error)
	}
	return materializeProjectOwnedConfig(root, recipeID, merge.Config), nil
}

// bestEffortRecipeConfig builds an effective config map without failing on
// missing runtime-required keys (such as board_id), for read-only inspection.
func bestEffortRecipeConfig(root string, manifest *toml.Table, recipeID string, loaded *schema.Recipe) map[string]any {
	cfg := map[string]any{}
	if loaded != nil && loaded.ConfigSchema != nil {
		for k, f := range loaded.ConfigSchema.Fields {
			if f.Default != nil {
				cfg[k] = f.Default
			}
		}
	}
	if manifest != nil {
		if recipes, ok := manifest.Table("recipes"); ok && recipes != nil {
			if rTable, ok := recipes.Table(recipeID); ok && rTable != nil {
				if cTable, ok := rTable.Table("config"); ok && cTable != nil {
					for _, k := range cTable.Keys() {
						if v, has := cTable.Get(k); has {
							cfg[k] = v
						}
					}
				}
			}
		}
	}
	return ProjectOwnedRecipeConfig(root, manifest, recipeID, cfg)
}
