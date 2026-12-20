package doctor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// isStrictlyInside reports whether target is strictly inside base (not equal to
// base and not escaping via ".."). Both paths are expected to be cleaned.
func isStrictlyInside(base, target string) bool {
	if !isRelativeTo(base, target) {
		return false
	}
	rel, err := filepath.Rel(base, target)
	return err == nil && rel != "."
}

// hasParentSegment reports whether raw contains any ".." path component before
// lexical cleaning collapses pairs such as "sublink/../outside.md".
func hasParentSegment(raw string) bool {
	normalized := strings.ReplaceAll(raw, `\`, "/")
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// checkVCSPrTemplate validates [recipes.vcs-flow.config].pr_template when set
// to a non-empty string. Emits nothing when vcs-flow is absent/disabled or
// when pr_template is unset or empty so default configs remain untouched.
func (d *Doctor) checkVCSPrTemplate() {
	d.validateRecipeTemplatePath("vcs-flow", "pr_template", "pr-template")
}

// checkTrackerItemTemplate validates [recipes.tracker-flow.config].item_template
// when set to a non-empty string. Emits nothing when tracker-flow is
// absent/disabled or when item_template is unset or empty so default configs
// remain untouched.
func (d *Doctor) checkTrackerItemTemplate() {
	d.validateRecipeTemplatePath("tracker-flow", "item_template", "item-template")
}

// validateRecipeTemplatePath validates [recipes.<recipeID>.config].<configKey>
// when set to a non-empty string, enforcing symlink-safe containment strictly
// inside the project root and regular-file existence.
func (d *Doctor) validateRecipeTemplatePath(recipeID, configKey, checkName string) {
	if !isFile(d.manifestPath()) {
		return
	}
	data := d.manifestData()
	if data == nil {
		return
	}
	recipes, ok := data.Table("recipes")
	if !ok || recipes == nil {
		return
	}
	recipe, ok := recipes.Table(recipeID)
	if !ok || recipe == nil {
		return
	}
	enabled, isBool := recipe.Bool("enabled")
	if !isBool || !enabled {
		return
	}
	cfg, ok := recipe.Table("config")
	if !ok || cfg == nil {
		return
	}
	raw, exists := cfg.Get(configKey)
	if !exists {
		return
	}
	val, isStr := raw.(string)
	if !isStr {
		d.add(WARN, checkName,
			fmt.Sprintf("%s must be a string path inside the project root", configKey),
			fmt.Sprintf("set [recipes.%s.config].%s to a regular file inside the repository", recipeID, configKey))
		return
	}
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return
	}
	if hasParentSegment(trimmed) {
		d.add(WARN, checkName,
			fmt.Sprintf("%s %q escapes project root", configKey, trimmed),
			fmt.Sprintf("set [recipes.%s.config].%s to a regular file inside the repository", recipeID, configKey))
		return
	}

	var resolved string
	if filepath.IsAbs(trimmed) {
		// Resolve symlinks before containment so a symlinked project root
		// (e.g. macOS /var -> /private/var) matches doctor.New's resolved d.Root.
		resolved = resolvePy(trimmed)
		if !isStrictlyInside(d.Root, resolved) {
			d.add(WARN, checkName,
				fmt.Sprintf("%s %q escapes project root", configKey, trimmed),
				fmt.Sprintf("set [recipes.%s.config].%s to a regular file inside the repository", recipeID, configKey))
			return
		}
	} else {
		joined := filepath.Join(d.Root, filepath.FromSlash(trimmed))
		if !isStrictlyInside(d.Root, joined) {
			d.add(WARN, checkName,
				fmt.Sprintf("%s %q escapes project root", configKey, trimmed),
				fmt.Sprintf("set [recipes.%s.config].%s to a regular file inside the repository", recipeID, configKey))
			return
		}
		resolved = resolvePy(joined)
		if !isStrictlyInside(d.Root, resolved) {
			d.add(WARN, checkName,
				fmt.Sprintf("%s %q resolves outside project root", configKey, trimmed),
				fmt.Sprintf("set [recipes.%s.config].%s to a regular file inside the repository", recipeID, configKey))
			return
		}
	}

	info, err := os.Stat(resolved)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			d.add(WARN, checkName,
				fmt.Sprintf("%s %q does not exist", configKey, trimmed),
				fmt.Sprintf("create the file or unset [recipes.%s.config].%s", recipeID, configKey))
			return
		}
		d.add(WARN, checkName,
			fmt.Sprintf("%s %q cannot be inspected: %v", configKey, trimmed, err),
			fmt.Sprintf("check permissions or unset [recipes.%s.config].%s", recipeID, configKey))
		return
	}
	if !info.Mode().IsRegular() {
		d.add(WARN, checkName,
			fmt.Sprintf("%s %q is not a regular file", configKey, trimmed),
			fmt.Sprintf("set [recipes.%s.config].%s to a regular file inside the repository", recipeID, configKey))
		return
	}
	d.add(OK, checkName, fmt.Sprintf("%s %s", configKey, relTo(d.Root, resolved)))
}
