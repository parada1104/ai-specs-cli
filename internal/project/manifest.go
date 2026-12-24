// Package project answers the questions every recipe asks about a repository: which
// manifest governs it, which branch and base it is on, and which of its paths are
// product work. It owns no workflow.
package project

import (
	"os/exec"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
)

// ManifestRelPath is the repository-relative path of the project manifest.
const ManifestRelPath = "ai-specs/ai-specs.toml"

// ManifestPath is the repository-wide project manifest convention.
func ManifestPath(root string) string {
	return filepath.Join(root, filepath.FromSlash(ManifestRelPath))
}

// CommonDir resolves the repository's Git common directory. git reports it
// relative to the repository (`.git` for a main checkout), so a relative answer
// is joined onto root.
func CommonDir(root string) string {
	out, err := exec.Command("git", "-C", root, "rev-parse", "--git-common-dir").Output()
	if err != nil {
		return ""
	}
	common := strings.TrimSpace(string(out))
	if common == "" || filepath.IsAbs(common) {
		return common
	}
	return filepath.Join(root, common)
}

// TrackingDeclared reports whether the project manifest declares a tracker through a
// [tracking] table. A config read, not a grade.
func TrackingDeclared(root string) bool {
	manifest, err := config.LoadManifest(ManifestPathFor(root))
	if err != nil {
		return false
	}
	_, ok := manifest.Table("tracking")
	return ok
}
