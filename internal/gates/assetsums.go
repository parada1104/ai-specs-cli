package gates

// R-c: an embedded asset tree changes together with its checksum file. The
// committed digests are the release trust root and only the release build
// verifies them, so the gate cannot recompute them offline; it grades the
// pairing the repository already states instead: the asset change and the
// regenerated sums file live in the same diff.

import (
	"fmt"
	"os"
	"path/filepath"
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

// inNestedModule reports whether a directory below assetRoot, down to the
// file's own, holds a go.mod: go:embed excludes nested Go modules, so such a
// file never reaches the binary and has no digest. It reads the working tree.
func inNestedModule(repoRoot, assetRoot, path string) bool {
	if path == assetRoot {
		return false
	}
	for dir := filepath.Dir(path); dir != assetRoot && dir != "."; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(dir), "go.mod")); err == nil {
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
	first, count := firstMatch(diff, func(entry planbuild.DiffEntry) bool {
		for _, assetRoot := range assetRoots {
			if entry.Path == assetRoot || strings.HasPrefix(entry.Path, assetRoot+"/") {
				return !inNestedModule(repoRoot, assetRoot, entry.Path)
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
