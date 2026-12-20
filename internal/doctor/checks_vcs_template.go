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
	vcs, ok := recipes.Table("vcs-flow")
	if !ok || vcs == nil {
		return
	}
	enabled, isBool := vcs.Bool("enabled")
	if !isBool || !enabled {
		return
	}
	cfg, ok := vcs.Table("config")
	if !ok || cfg == nil {
		return
	}
	raw, exists := cfg.Get("pr_template")
	if !exists {
		return
	}
	val, isStr := raw.(string)
	if !isStr {
		d.add(WARN, "pr-template",
			"pr_template must be a string path inside the project root",
			"set [recipes.vcs-flow.config].pr_template to a regular file inside the repository")
		return
	}
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return
	}
	if hasParentSegment(trimmed) {
		d.add(WARN, "pr-template",
			fmt.Sprintf("pr_template %q escapes project root", trimmed),
			"set [recipes.vcs-flow.config].pr_template to a regular file inside the repository")
		return
	}

	var resolved string
	if filepath.IsAbs(trimmed) {
		// Resolve symlinks before containment so a symlinked project root
		// (e.g. macOS /var -> /private/var) matches doctor.New's resolved d.Root.
		resolved = resolvePy(trimmed)
		if !isStrictlyInside(d.Root, resolved) {
			d.add(WARN, "pr-template",
				fmt.Sprintf("pr_template %q escapes project root", trimmed),
				"set [recipes.vcs-flow.config].pr_template to a regular file inside the repository")
			return
		}
	} else {
		joined := filepath.Join(d.Root, filepath.FromSlash(trimmed))
		if !isStrictlyInside(d.Root, joined) {
			d.add(WARN, "pr-template",
				fmt.Sprintf("pr_template %q escapes project root", trimmed),
				"set [recipes.vcs-flow.config].pr_template to a regular file inside the repository")
			return
		}
		resolved = resolvePy(joined)
		if !isStrictlyInside(d.Root, resolved) {
			d.add(WARN, "pr-template",
				fmt.Sprintf("pr_template %q resolves outside project root", trimmed),
				"set [recipes.vcs-flow.config].pr_template to a regular file inside the repository")
			return
		}
	}

	info, err := os.Stat(resolved)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			d.add(WARN, "pr-template",
				fmt.Sprintf("pr_template %q does not exist", trimmed),
				"create the file or unset [recipes.vcs-flow.config].pr_template")
			return
		}
		d.add(WARN, "pr-template",
			fmt.Sprintf("pr_template %q cannot be inspected: %v", trimmed, err),
			"check permissions or unset [recipes.vcs-flow.config].pr_template")
		return
	}
	if !info.Mode().IsRegular() {
		d.add(WARN, "pr-template",
			fmt.Sprintf("pr_template %q is not a regular file", trimmed),
			"set [recipes.vcs-flow.config].pr_template to a regular file inside the repository")
		return
	}
	d.add(OK, "pr-template", fmt.Sprintf("pr_template %s", relTo(d.Root, resolved)))
}
