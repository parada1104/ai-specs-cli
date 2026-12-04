package gates

// R-c: an embedded asset tree changes together with its checksum file. The
// committed digests are the release trust root and only the release build
// verifies them, so the gate cannot recompute them offline; it grades the
// pairing the repository already states instead: the asset change and the
// regenerated sums file live in the same diff.

import (
	"fmt"
	"os/exec"
	"path"
	"slices"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/ai-specs/internal/toml"
)

// assetSumsRule reads [recipes.plan-build-flow.config] asset_sums (string) and
// asset_roots (array of strings) from ai-specs/ai-specs.toml at the trusted base
// revision, like HighRiskPaths. Any other shape, or an empty key, yields no rule.
func assetSumsRule(root, base string) (sumsFile string, assetRoots []string) {
	text, ok := planbuild.FileAt(root, base, planbuild.ManifestRelPath)
	if !ok {
		return "", nil
	}
	manifest, err := toml.Parse([]byte(text))
	if err != nil {
		return "", nil
	}
	_, _, cfg := config.RecipeConfigState(manifest, planbuild.RecipeID)
	sums, _ := config.LookupNestedConfig(cfg, "asset_sums")
	sumsFile, _ = sums.(string)
	rawRoots, _ := config.LookupNestedConfig(cfg, "asset_roots")
	items, _ := rawRoots.([]any)
	for _, item := range items {
		if assetRoot, isString := item.(string); isString && assetRoot != "" {
			assetRoots = append(assetRoots, strings.Trim(assetRoot, "/"))
		}
	}
	if sumsFile == "" || len(assetRoots) == 0 {
		return "", nil
	}
	return sumsFile, assetRoots
}

// baseModuleDirs lists the directories under assetRoot that carry a go.mod in the
// revision the diff starts from (`git merge-base base HEAD`). The name is compared
// as a git tree path, so it is case-sensitive on every filesystem, and neither the
// working tree nor this diff can add one. Any git failure yields no directory, so
// nothing is exempted.
func baseModuleDirs(repoRoot, base, assetRoot string) map[string]bool {
	dirs := map[string]bool{}
	if strings.HasPrefix(base, "-") {
		return dirs
	}
	mergeBase, err := exec.Command("git", "-C", repoRoot, "merge-base", base, "HEAD").Output()
	if err != nil {
		return dirs
	}
	tree, err := exec.Command("git", "-C", repoRoot, "ls-tree", "-r", "--name-only", "-z",
		strings.TrimSpace(string(mergeBase)), "--", assetRoot).Output()
	if err != nil {
		return dirs
	}
	for _, name := range strings.Split(string(tree), "\x00") {
		if path.Base(name) == "go.mod" {
			dirs[path.Dir(name)] = true
		}
	}
	return dirs
}

// inNestedModule reports whether a directory below assetRoot, down to the file's
// own, is in moduleDirs: go:embed excludes nested Go modules, so such a file never
// reaches the binary and has no digest. A path with a `..` segment is never exempt.
func inNestedModule(moduleDirs map[string]bool, assetRoot, file string) bool {
	if file == assetRoot || slices.Contains(strings.Split(file, "/"), "..") {
		return false
	}
	for dir := path.Dir(file); dir != assetRoot && dir != "."; dir = path.Dir(dir) {
		if moduleDirs[dir] {
			return true
		}
	}
	return false
}

// assetSumsRefutation is R-c: the diff changes a path under a declared asset
// root while it neither adds nor modifies the declared sums file.
func assetSumsRefutation(repoRoot, base string, diff []planbuild.DiffEntry, rule string) []string {
	sumsFile, assetRoots := assetSumsRule(repoRoot, base)
	if sumsFile == "" {
		return nil
	}
	for _, entry := range diff {
		if entry.Path == sumsFile && entry.Adds() {
			return nil
		}
	}
	moduleDirs := map[string]map[string]bool{}
	for _, assetRoot := range assetRoots {
		moduleDirs[assetRoot] = baseModuleDirs(repoRoot, base, assetRoot)
	}
	// A go.mod the diff adds or deletes changes which files go:embed sees, so it is
	// an asset change itself and its directory stops being exempt for this diff.
	for _, entry := range diff {
		if path.Base(entry.Path) == "go.mod" && entry.Status != "M" {
			for _, dirs := range moduleDirs {
				delete(dirs, path.Dir(entry.Path))
			}
		}
	}
	first, count := firstMatch(diff, func(entry planbuild.DiffEntry) bool {
		for _, assetRoot := range assetRoots {
			if entry.Path == assetRoot || strings.HasPrefix(entry.Path, assetRoot+"/") {
				if path.Base(entry.Path) == "go.mod" && entry.Status != "M" {
					return true
				}
				return !inNestedModule(moduleDirs[assetRoot], assetRoot, entry.Path)
			}
		}
		return false
	})
	if first == "" {
		return nil
	}
	return []string{fmt.Sprintf("%s: the branch changes the embedded asset `%s`%s but not `%s`, declared by "+
		"the project in ai-specs/ai-specs.toml — the digests are the release trust root and only the "+
		"release build verifies them. Regenerate `%s` from the release build and commit it in the same "+
		"commit as the asset change (the header of that file names the exact commands).",
		rule, first, andMore(count), sumsFile, sumsFile)}
}
