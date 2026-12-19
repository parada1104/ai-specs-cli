package sync

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"syscall"

	assets "ai-specs.dev/ai-specs"
	"ai-specs.dev/ai-specs/internal/lock"
	"ai-specs.dev/ai-specs/internal/projectcache"
	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/worktree-gate/shared"
)

const RecipeCommandKind = "recipe-command"

// AgentCommandCopyKind marks a non-recipe command file copied into an agent's
// commands directory (e.g. opencode, which consumes a synced copy instead of a
// directory symlink).
const AgentCommandCopyKind = "agent-command-copy"

const retiredCommandsFile = ".retired-commands.json"

// retiredRecipeCommandNames lists command filenames shipped by retired recipes
// that are no longer present in catalog/recipes/.
var retiredRecipeCommandNames = []string{
	"mr-create.md",
	"tdd.md",
	"trello-workflow.md",
}

type commandSync struct {
	owners map[string]string
	warned map[string]bool
}

// RecipeCommandNames uses the same declaration set for sync and doctor.
func RecipeCommandNames(root, home string) (map[string]string, error) {
	_, _, commands, err := loadPruneInputs(root, home)
	return commands, err
}

// Retired names are evidence for a warning, never authority to delete an agent file.
func StaleRecipeCommandNames(root, home string) map[string]bool {
	cache := projectcache.CacheRoot(root, home)
	var retired []string
	if raw, err := os.ReadFile(filepath.Join(cache, retiredCommandsFile)); err == nil {
		_ = json.Unmarshal(raw, &retired)
	}
	names := materializeStringSet(retired)
	for _, name := range retiredRecipeCommandNames {
		names[name] = true
	}
	for _, path := range globMDFilesSh(projectcache.CommandsDir(root, home)) {
		names[filepath.Base(path)] = true
	}
	catalog := filepath.Join(home, "catalog", "recipes")
	entries, _ := os.ReadDir(catalog)
	for _, entry := range entries {
		if recipe, err := schema.LoadRecipeToml(filepath.Join(catalog, entry.Name(), "recipe.toml")); err == nil {
			for _, command := range recipe.Commands {
				names[command.ID+".md"] = true
			}
		}
	}
	return names
}

// bundledCommandFileNames returns the set of bundled command filenames known
// to this CLI installation (embedded assets, $AI_SPECS_HOME/bundled-commands,
// and the project's flattened bundled cache).
func bundledCommandFileNames(root, home string) map[string]bool {
	names := map[string]bool{}
	if afs, err := assets.FS("bundled-commands"); err == nil {
		if entries, err := fs.ReadDir(afs, "."); err == nil {
			for _, e := range entries {
				if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") && filepath.Ext(e.Name()) == ".md" {
					names[e.Name()] = true
				}
			}
		}
	}
	for _, dir := range []string{
		filepath.Join(projectcache.AISpecsHome(home), "bundled-commands"),
		projectcache.BundledCommandsRoot(root, home),
	} {
		for _, path := range globMDFilesSh(dir) {
			names[filepath.Base(path)] = true
		}
	}
	return names
}

// isCommandCopyManagedRecord reports whether a lock record grants ownership
// over a copied command file inside an agent commands directory.
func isCommandCopyManagedRecord(rec map[string]any) bool {
	if rec == nil {
		return false
	}
	kind, _ := rec["kind"].(string)
	return kind == RecipeCommandKind || kind == AgentCommandCopyKind
}

// inspectLegacyCommandsDir classifies every direct entry inside an existing
// real agent commands directory into removable (provably managed/retired/bundled/
// catalog/byte-identical-local) vs unrecognized (user-authored files or
// subdirectories that must never be deleted silently).
func inspectLegacyCommandsDir(root, home, dir string, lk *lock.Lock, known, bundled map[string]bool, isCopy bool) (removable, unrecognized []string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	localDir := filepath.Join(root, "ai-specs", "commands")
	mergedDir := projectcache.MergedCommandsDir(root, home)
	cacheCmdsDir := projectcache.CommandsDir(root, home)
	for _, entry := range entries {
		name := entry.Name()
		full := filepath.Join(dir, name)
		info, statErr := os.Lstat(full)
		if statErr != nil {
			return nil, nil, statErr
		}
		rel, relErr := filepath.Rel(root, full)
		if relErr == nil {
			rel = filepath.ToSlash(rel)
		}
		// Recorded managed command copy (recipe or agent-copy).
		if relErr == nil && lk != nil && lk.Managed[rel] != nil && !info.IsDir() {
			if isCommandCopyManagedRecord(lk.Managed[rel]) {
				removable = append(removable, name)
				continue
			}
			// Owned by a different lock kind (e.g. a recipe template): preserve in
			// copy mode, refuse directory replacement in symlink mode.
			if !isCopy {
				unrecognized = append(unrecognized, name)
			}
			continue
		}
		// Symlink inside a legacy dir: removable only if it targets a known
		// ai-specs commands source.
		if info.Mode()&os.ModeSymlink != 0 {
			target, rerr := os.Readlink(full)
			if rerr == nil {
				if !filepath.IsAbs(target) {
					target = filepath.Join(dir, target)
				}
				resolved := projectcache.ResolvePath(target)
				if resolved == projectcache.ResolvePath(filepath.Join(mergedDir, name)) ||
					resolved == projectcache.ResolvePath(filepath.Join(localDir, name)) ||
					resolved == projectcache.ResolvePath(filepath.Join(cacheCmdsDir, name)) {
					removable = append(removable, name)
					continue
				}
			}
			unrecognized = append(unrecognized, name)
			continue
		}
		if !info.Mode().IsRegular() {
			unrecognized = append(unrecognized, name)
			continue
		}
		if known[name] || bundled[name] {
			removable = append(removable, name)
			continue
		}
		// Byte-identical (normalized CRLF/LF) to ai-specs/commands/<name> or
		// merged-commands/<name> is safe to drop during migration.
		if fileHash, herr := lock.Sha256OfFile(full); herr == nil {
			matched := false
			for _, candidate := range []string{
				filepath.Join(localDir, name),
				filepath.Join(mergedDir, name),
			} {
				if isRegularFilePath(candidate) {
					if candHash, cerr := lock.Sha256OfFile(candidate); cerr == nil && candHash == fileHash {
						matched = true
						break
					}
				}
			}
			if matched {
				removable = append(removable, name)
				continue
			}
		}
		unrecognized = append(unrecognized, name)
	}
	sort.Strings(removable)
	sort.Strings(unrecognized)
	return removable, unrecognized, nil
}

// formatUnrecognizedCommandsError builds the actionable refusal message when a
// legacy real agent commands directory holds unrecognized user-authored files.
func formatUnrecognizedCommandsError(rel string, unrecognized []string, isCopy bool) string {
	action := "replace " + rel + " with a symlink"
	if isCopy {
		action = "sync " + rel
	}
	return fmt.Sprintf("refuse to %s: unrecognized file(s) found (%s) — move them to ai-specs/commands/ and re-run ai-specs sync",
		action, strings.Join(unrecognized, ", "))
}

// preflightLegacyCommandsDir performs a read-only check on an existing real
// agent commands directory before any write happens.
func preflightLegacyCommandsDir(root, home, path string, isCopy bool, errW io.Writer) int {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) || err != nil {
		return 0
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return 0
	}
	if !info.IsDir() {
		fmt.Fprintf(errW, "    ✗ refuse to overwrite non-symlink: %s — move or delete it so ai-specs can manage commands\n", path)
		return 1
	}
	lockPath := filepath.Join(root, bundledLockRel)
	lk, err := lock.LoadLock(lockPath)
	if err != nil {
		fmt.Fprintf(errW, "    ✗ cannot read lock %s: %v\n", lockPath, err)
		return 1
	}
	known := StaleRecipeCommandNames(root, home)
	bundled := bundledCommandFileNames(root, home)
	_, unrecognized, err := inspectLegacyCommandsDir(root, home, path, lk, known, bundled, isCopy)
	if err != nil {
		fmt.Fprintf(errW, "    ✗ cannot inspect %s: %v\n", path, err)
		return 1
	}
	if len(unrecognized) > 0 {
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			rel = path
		}
		fmt.Fprintf(errW, "    ✗ %s\n", formatUnrecognizedCommandsError(filepath.ToSlash(rel), unrecognized, isCopy))
		return 1
	}
	return 0
}

// migrateLegacyCommandsDir removes known/retired/bundled/catalog commands from
// an existing real agent commands directory, drops their lock records, and (when
// removeDir is true) removes the now-empty real directory so it can be replaced
// with a symlink. It re-verifies no unrecognized files exist immediately before
// deleting anything.
func migrateLegacyCommandsDir(root, home, dir string, removeDir bool, out, errW io.Writer) int {
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) {
		return 0
	}
	if err != nil {
		fmt.Fprintf(errW, "    ✗ cannot inspect %s: %v\n", dir, err)
		return 1
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return 0
	}
	if !info.IsDir() {
		fmt.Fprintf(errW, "    ✗ refuse to overwrite non-symlink: %s\n", dir)
		return 1
	}
	lockPath := filepath.Join(root, bundledLockRel)
	lk, err := lock.LoadLock(lockPath)
	if err != nil {
		fmt.Fprintf(errW, "    ✗ cannot read lock %s: %v\n", lockPath, err)
		return 1
	}
	known := StaleRecipeCommandNames(root, home)
	bundled := bundledCommandFileNames(root, home)
	removable, unrecognized, err := inspectLegacyCommandsDir(root, home, dir, lk, known, bundled, !removeDir)
	if err != nil {
		fmt.Fprintf(errW, "    ✗ cannot inspect %s: %v\n", dir, err)
		return 1
	}
	relDir, rerr := filepath.Rel(root, dir)
	if rerr != nil {
		relDir = dir
	}
	relDir = filepath.ToSlash(relDir)
	if len(unrecognized) > 0 {
		fmt.Fprintf(errW, "    ✗ %s\n", formatUnrecognizedCommandsError(relDir, unrecognized, !removeDir))
		return 1
	}
	lockChanged := false
	for _, name := range removable {
		full := filepath.Join(dir, name)
		if err := agentWriteGuard(root, full, false); err != nil {
			fmt.Fprintf(errW, "    ✗ %s\n", err)
			return 1
		}
		if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
			printChildErr(errW, "rm", err)
			return 1
		}
		relFile := filepath.ToSlash(filepath.Join(relDir, name))
		if lk.Managed[relFile] != nil && isCommandCopyManagedRecord(lk.Managed[relFile]) {
			delete(lk.Managed, relFile)
			lockChanged = true
		}
	}
	if lockChanged {
		if err := lock.WriteLock(lockPath, lk); err != nil {
			fmt.Fprintln(errW, err)
			return 1
		}
	}
	if removeDir {
		if err := os.Remove(dir); err != nil && !os.IsNotExist(err) {
			printChildErr(errW, "rm", err)
			return 1
		}
		if len(removable) > 0 {
			fmt.Fprintf(out, "    ✓ migrated legacy %s/ (%d managed/retired file(s) removed)\n", relDir, len(removable))
		}
	}
	return 0
}

func StaleRecipeCommandWarning(rel string) string {
	return rel + " looks like a stale ai-specs command but has no ownership record; delete it if you did not write it"
}

type commandRemoval struct {
	base, path, rel, hash string
	info                  os.FileInfo
	record                map[string]any
}

func (c *commandRemoval) stat() (os.FileInfo, string, error) {
	if exists, err := pruneFile(c.base, c.path); err != nil || !exists {
		return nil, "", err
	}
	info, err := os.Lstat(c.path)
	if err != nil {
		return nil, "", err
	}
	hash, err := lock.Sha256OfFile(c.path)
	return info, hash, err
}

func planCommandPrune(root, home string, paths []string, live map[string]string) (func(io.Writer) (map[string]bool, error), error) {
	home = projectcache.AISpecsHome(home)
	cache := projectcache.CacheRoot(root, home)
	commands := projectcache.CommandsDir(root, home)
	witness := filepath.Join(cache, retiredCommandsFile)
	if _, err := pruneFile(home, witness); err != nil {
		return nil, err
	}
	for _, dir := range []string{commands, filepath.Join(cache, "merged-commands")} {
		if err := shared.EnsureTemplateAncestorsReal(home, filepath.Join(dir, "entry")); err != nil {
			return nil, err
		}
		if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
			return nil, fmt.Errorf("destination is not a directory: %s", dir)
		}
	}
	entries, err := os.ReadDir(commands)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	var doomed []commandRemoval
	for _, entry := range entries {
		if name := entry.Name(); filepath.Ext(name) == ".md" && live[name] == "" {
			doomed = append(doomed, commandRemoval{base: home, path: filepath.Join(commands, name)})
		}
	}
	lockPath := filepath.Join(root, bundledLockRel)
	lk, err := lock.LoadLock(lockPath)
	if err != nil {
		return nil, err
	}
	known := StaleRecipeCommandNames(root, home)
	dirs := map[string]bool{}
	for _, target := range paths {
		for _, platform := range agentPlatformMatrix {
			if platform.commandsDir != "" {
				dirs[filepath.Join(target, platform.commandsDir)] = true
			}
		}
	}
	for _, rel := range slices.Sorted(maps.Keys(lk.Managed)) {
		rec, name, path := lk.Managed[rel], filepath.Base(rel), filepath.Join(root, rel)
		if info, lerr := os.Lstat(filepath.Dir(path)); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if rec["kind"] == RecipeCommandKind && fs.ValidPath(rel) && dirs[filepath.Dir(path)] && live[name] == "" {
			doomed = append(doomed, commandRemoval{base: root, path: path, rel: rel, record: rec})
			known[name] = true
		}
	}
	for i := range doomed {
		item := &doomed[i]
		item.info, item.hash, err = item.stat()
		if err != nil {
			return nil, err
		}
	}
	return func(w io.Writer) (map[string]bool, error) {
		fresh, err := lock.LoadLock(lockPath)
		if err != nil {
			return nil, err
		}
		var remove []string
		changed := false
		for _, item := range doomed {
			if item.rel != "" && !reflect.DeepEqual(fresh.Managed[item.rel], item.record) {
				continue // A template may have acquired this destination during materialization.
			}
			info, hash, err := item.stat()
			if err != nil {
				return nil, err
			}
			if info != nil {
				// Compare with preflight, not the lock hash: prior edits don't revoke ownership.
				if item.info == nil || !os.SameFile(info, item.info) || hash != item.hash {
					if item.rel == "" {
						return nil, fmt.Errorf("cache command changed after preflight: %s", item.path)
					}
					continue // Keep the file and its ownership record for the next sync.
				}
				remove = append(remove, item.path)
			}
			if item.rel != "" {
				delete(fresh.Managed, item.rel)
				changed = true
			}
		}
		for _, path := range remove {
			if err := os.Remove(path); err != nil {
				return nil, err
			}
		}
		if changed {
			if err := lock.WriteLock(lockPath, fresh); err != nil {
				return nil, err
			}
		}
		warned := map[string]bool{}
		for _, dir := range slices.Sorted(maps.Keys(dirs)) {
			if info, err := os.Lstat(dir); err != nil || info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			for _, path := range globMDFilesSh(dir) {
				name := filepath.Base(path)
				rel, _ := filepath.Rel(root, path)
				if known[name] && live[name] == "" && fresh.Managed[rel] == nil && !isRegularFilePath(filepath.Join(root, "ai-specs", "commands", name)) && !isRegularFilePath(filepath.Join(projectcache.BundledCommandsRoot(root, home), name)) {
					fmt.Fprintln(w, "warning: "+StaleRecipeCommandWarning(rel))
					warned[path] = true
				}
			}
		}
		if len(doomed) > 0 && len(warned) > 0 {
			raw, _ := json.Marshal(materializeSortedSet(known))
			if _, err := pruneFile(home, witness); err != nil {
				return nil, err
			}
			if err := shared.WriteTemplateContent(witness, raw, 0o644); err != nil {
				return nil, err
			}
		}
		return warned, nil
	}, nil
}
