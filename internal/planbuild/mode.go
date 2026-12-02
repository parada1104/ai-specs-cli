package planbuild

// Plan Build execution modes (plan-build-odd-companion S1/S2/S10): exactly one
// mode per repository decides which planning tree the gate reads. The mode is
// declared in the project manifest and never waives the plan precondition.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
)

const (
	// ModeAuto infers the mode from the Gentle AI state directory.
	ModeAuto = "auto"
	// ModeOdd keeps planning artifacts under odd/.
	ModeOdd = "odd"
	// ModeOpenspec is the OpenSpec-centered default flow.
	ModeOpenspec = "openspec"
	// RecipeID is the recipe whose config carries the mode.
	RecipeID = "plan-build-flow"
	// ConfigKey is the manifest key holding the declared mode.
	ConfigKey       = "mode"
	ManifestRelPath = "ai-specs/ai-specs.toml"
)

// ManifestPath is the repository-wide project manifest convention.
func ManifestPath(root string) string {
	return filepath.Join(root, filepath.FromSlash(ManifestRelPath))
}

// Decide resolves the pure part of the mode: an explicit odd/openspec wins,
// anything else is auto, and auto follows the Gentle AI state probe.
func Decide(declared string, gentleAIState bool) string {
	switch declared {
	case ModeOdd, ModeOpenspec:
		return declared
	}
	if gentleAIState {
		return ModeOdd
	}
	return ModeOpenspec
}

// Resolve reads the declared mode from the manifest and infers auto from the
// Gentle AI state directory inside the Git common directory. Every unusable
// input (missing manifest, load error, absent key, non-string value, empty
// common dir) falls back to auto.
func Resolve(root, gitCommonDir string) string {
	declared := ""
	if manifest, err := config.LoadManifest(ManifestPathFor(root)); err == nil {
		if _, _, cfg := config.RecipeConfigState(manifest, RecipeID); cfg != nil {
			if value, ok := config.LookupNestedConfig(cfg, ConfigKey); ok {
				if s, isString := value.(string); isString {
					declared = s
				}
			}
		}
	}
	return Decide(declared, gentleAIState(gitCommonDir))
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

// ResolveRepo is Resolve with the repository's own common directory.
func ResolveRepo(root string) string {
	return Resolve(root, CommonDir(root))
}

// gentleAIState reports whether the Gentle AI state directory exists: the
// project-scoped signal the shell and the CLI both create.
func gentleAIState(gitCommonDir string) bool {
	if gitCommonDir == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(gitCommonDir, "gentle-ai"))
	return err == nil && info.IsDir()
}

// TrackingSection is the manifest table that declares the project's tracker in
// odd mode, where openspec/config.yaml no longer carries the declaration.
const TrackingSection = "tracking"

// ManifestTrackingDeclared reports whether the project manifest declares a
// tracker through a [tracking] table. A config read, not a grade.
func ManifestTrackingDeclared(root string) bool {
	manifest, err := config.LoadManifest(ManifestPathFor(root))
	if err != nil {
		return false
	}
	_, ok := manifest.Table(TrackingSection)
	return ok
}
