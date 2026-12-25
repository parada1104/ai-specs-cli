package project

// One product predicate: product work is every path of the repository except agent
// configuration, planning folders and the project's own exclusions. Every consumer
// reads it — the tracker gate, the coverage report and `changes status` — so no folder
// list can decide that a change touching only internal/ or cmd/ owes nothing.
//
// The exclusions are the project's declaration, not the tool's: a tree that is
// generated, vendored or otherwise not the project's own work is named in
// [project].product_exclude of ai-specs/ai-specs.toml, as path globs where `**` covers
// any number of segments.
//
// A malformed value is reported and never silently applied.

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	// ProductExcludeKey is the [project] key that narrows the product scope.
	ProductExcludeKey = "product_exclude"
	// projectSection is the manifest section carrying the project's own settings.
	projectSection = "project"
)

// ProductScope is the project's product predicate: the exclusions it declared and
// the notes naming a declaration that could not be read.
type ProductScope struct {
	// Exclude is the applied list of path globs, in declaration order.
	Exclude []string
	// Notes names every declaration that was not applied, so a malformed value is
	// never indistinguishable from an absent one.
	Notes []string
}

// LoadProductScope reads the project's exclusions from the working tree. An absent
// manifest or key declares nothing, which is an answer.
func LoadProductScope(root string) ProductScope {
	manifest, err := config.LoadManifest(ManifestPathFor(root))
	if err != nil {
		return ProductScope{}
	}
	value, ok := declaredExclusions(manifest)
	if !ok {
		return ProductScope{}
	}
	raw, isArray := value.([]any)
	if !isArray {
		return ProductScope{Notes: []string{fmt.Sprintf(
			"`%s` in %s is not an array of path globs (got %T), so none of it was applied; "+
				"the product scope is unchanged and this note is the only trace of the declaration",
			ProductExcludeKey, ManifestRelPath, value)}}
	}
	scope := ProductScope{Exclude: make([]string, 0, len(raw))}
	for index, item := range raw {
		pattern, isString := item.(string)
		switch {
		case !isString:
			scope.Notes = append(scope.Notes, fmt.Sprintf(
				"`%s` entry %d in %s is not a string, so it was not applied; the product "+
					"scope is unchanged by it", ProductExcludeKey, index, ManifestRelPath))
		case !productGlobValid(pattern):
			scope.Notes = append(scope.Notes, fmt.Sprintf(
				"`%s` entry %d in %s (%q) is not a valid path glob, so it was not applied; "+
					"the product scope is unchanged by it", ProductExcludeKey, index,
				ManifestRelPath, pattern))
		default:
			scope.Exclude = append(scope.Exclude, pattern)
		}
	}
	return scope
}

// declaredExclusions finds the declaration: [project] first, then the section of the
// retired plan-build-flow recipe, where a project that has not synced yet still has it.
func declaredExclusions(manifest *toml.Table) (any, bool) {
	if table, ok := manifest.Table(projectSection); ok && table != nil {
		if value, ok := table.Get(ProductExcludeKey); ok {
			return value, true
		}
	}
	_, _, cfg := config.RecipeConfigState(manifest, config.PlanBuildRecipeID)
	return config.LookupNestedConfig(cfg, ProductExcludeKey)
}

// Path reports whether a repository-relative path is product work here: outside agent
// configuration and the planning folders odd/ and openspec/, and matched by none of the
// project's exclusions.
func (s ProductScope) Path(rel string) bool {
	if rel == "" || rel == "." || agentConfigPath(rel) {
		return false
	}
	for _, tree := range []string{"odd", "openspec"} {
		if rel == tree || strings.HasPrefix(rel, tree+"/") {
			return false
		}
	}
	for _, pattern := range s.Exclude {
		if productGlobMatches(pattern, rel) {
			return false
		}
	}
	return true
}

// agentConfigPath reports the gitignored agent configuration:
// `<any>/.claude/settings*.json` and `<any>/.claude/hooks/*`. It is machine setup.
func agentConfigPath(rel string) bool {
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		if part != ".claude" || i+1 >= len(parts) {
			continue
		}
		next := parts[i+1]
		if next == "hooks" && i+2 < len(parts) {
			return true
		}
		if i+2 == len(parts) {
			if matched, err := filepath.Match("settings*.json", next); err == nil && matched {
				return true
			}
		}
	}
	return false
}

// productGlobValid reports whether one exclusion is a usable path glob: `**` is any
// number of segments, everything else is a shell-style match of one segment.
func productGlobValid(pattern string) bool {
	if pattern == "" {
		return false
	}
	for _, segment := range strings.Split(pattern, "/") {
		switch segment {
		case "**":
			continue
		case "":
			return false
		}
		if _, err := path.Match(segment, "x"); err != nil {
			return false
		}
	}
	return true
}

// productGlobMatches matches one repository-relative path against one exclusion.
func productGlobMatches(pattern, rel string) bool {
	return productSegmentsMatch(strings.Split(pattern, "/"), strings.Split(rel, "/"))
}

// productSegmentsMatch walks the two segment lists, letting `**` consume any number
// of them.
func productSegmentsMatch(pattern, rel []string) bool {
	if len(pattern) == 0 {
		return len(rel) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(rel); i++ {
			if productSegmentsMatch(pattern[1:], rel[i:]) {
				return true
			}
		}
		return false
	}
	if len(rel) == 0 {
		return false
	}
	matched, err := path.Match(pattern[0], rel[0])
	return err == nil && matched && productSegmentsMatch(pattern[1:], rel[1:])
}
