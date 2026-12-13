package gates

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"ai-specs.dev/ai-specs/internal/planbuild"
)

var (
	datedArchiveRe          = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})-(.+)$`)
	malformedDatedArchiveRe = regexp.MustCompile(`^(\d{1,4}-\d{1,2}-\d{1,2})-(.+)$`)
	nearMatchVersionRe      = regexp.MustCompile(`^(?:v\d+|r\d+|\d+)$`)
)

// isNearMatchSuffix reports whether suffix is a variant/qualifier of slug
// (e.g. foo-v2, foo-extra) rather than a distinct slug that merely shares a
// prefix (e.g. sync-lock when slug is sync).
func isNearMatchSuffix(suffix, slug string) bool {
	if !strings.HasPrefix(suffix, slug+"-") {
		return false
	}
	rest := strings.TrimPrefix(suffix, slug+"-")
	if nearMatchVersionRe.MatchString(rest) {
		return true
	}
	switch rest {
	case "extra", "bis", "copy", "backup", "bak", "old", "new", "tmp", "temp", "wip", "draft", "retry", "final", "dup", "duplicate":
		return true
	}
	return false
}

// resolveArchive resolves one exact dated archive, or the exact undated legacy
// fallback, under the given planning tree ("openspec" or "odd"). Symlinked roots
// and candidates are rejected outright: is_dir() follows symlinks, so a dated
// archive symlink to content outside the planning tree could otherwise have its
// external files satisfy artifact/verification gates. A candidate only satisfies
// the requirement when it holds something of the change — its delta
// (specs/**/*.md) or a copy of its plan (tasks.md): an empty folder proves
// nothing, dated or not.
//
// The second result reports whether any archive entry for the slug exists at
// all, even one rejected below: an archive that exists is still graded, so an
// empty one cannot pass as "no archive owed" (S21).
func resolveArchive(archiveRoot, slug, tree string) (string, bool, []string) {
	missing := fmt.Sprintf("missing archive at %s/changes/archive/%s/ or a valid dated "+
		"archive named YYYY-MM-DD-%s/", tree, slug, slug)
	var symlinkBlockers []string
	if isSymlink(archiveRoot) {
		symlinkBlockers = append(symlinkBlockers, fmt.Sprintf(
			"archive root %s is a symlink and is rejected — the archive tree must be a real "+
				"directory inside the planning tree", archiveRoot))
	}
	if !isDir(archiveRoot) {
		if len(symlinkBlockers) > 0 {
			return "", false, symlinkBlockers
		}
		return "", false, []string{missing}
	}

	var dated, invalidDates, nearMatches []string
	legacy := filepath.Join(archiveRoot, slug)
	if isSymlink(legacy) {
		symlinkBlockers = append(symlinkBlockers, fmt.Sprintf(
			"archive candidate %s is a symlink and is rejected — an archive must be a real "+
				"directory inside the planning tree", legacy))
	}

	entries, err := os.ReadDir(archiveRoot) // ReadDir sorts by name, like sorted(iterdir())
	if err != nil {
		return "", false, symlinkBlockers
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == slug {
			continue
		}
		candidate := filepath.Join(archiveRoot, name)
		if isSymlink(candidate) {
			if match := datedArchiveRe.FindStringSubmatch(name); match != nil {
				suffix := match[2]
				// Scope dated symlink blockers to the requested slug, mirroring the
				// real-directory candidates: an unrelated dated symlink must not
				// poison resolution for this slug.
				if suffix == slug || isNearMatchSuffix(suffix, slug) {
					symlinkBlockers = append(symlinkBlockers, fmt.Sprintf(
						"archive candidate %s is a symlink and is rejected — an archive must "+
							"be a real directory inside the planning tree", candidate))
				}
			}
			continue
		}
		if !isDir(candidate) {
			continue
		}
		match := datedArchiveRe.FindStringSubmatch(name)
		if match == nil {
			if malformed := malformedDatedArchiveRe.FindStringSubmatch(name); malformed != nil && malformed[2] == slug {
				invalidDates = append(invalidDates, candidate)
			}
			continue
		}
		suffix := match[2]
		switch {
		case suffix == slug:
			if validArchiveDate(match[1]) {
				dated = append(dated, candidate)
			} else {
				invalidDates = append(invalidDates, candidate)
			}
		case isNearMatchSuffix(suffix, slug):
			nearMatches = append(nearMatches, candidate)
		}
	}

	sort.Strings(dated)
	var blockers []string
	for _, candidate := range invalidDates {
		blockers = append(blockers, fmt.Sprintf(
			"invalid dated archive candidate %s — date prefix must be a valid ISO calendar date",
			candidate))
	}
	for _, candidate := range nearMatches {
		blockers = append(blockers, fmt.Sprintf(
			"near-match archive candidate %s does not exactly match YYYY-MM-DD-%s",
			candidate, slug))
	}

	// present counts every candidate for the slug, including the ones the date and
	// content rules reject: the verdict must still name what is wrong with them.
	present := len(dated) > 0 || len(invalidDates) > 0 || len(nearMatches) > 0 || isDir(legacy)

	legacyIsDir := isDir(legacy)
	// The undated fallback is an openspec compatibility path only: an ODD archive
	// must be dated (C5).
	if tree == "odd" && legacyIsDir {
		blockers = append(blockers, fmt.Sprintf(
			"undated archive %s is not acceptable in odd mode: an ODD archive must be dated, "+
				"rename it to a folder named YYYY-MM-DD-%s", legacy, slug))
		legacyIsDir = false
	}
	if len(dated) > 1 || (len(dated) > 0 && legacyIsDir) {
		candidates := dated
		if legacyIsDir {
			candidates = append(candidates, legacy)
		}
		blockers = append(blockers, fmt.Sprintf("ambiguous archives for slug '%s': %s",
			slug, strings.Join(candidates, ", ")))
	}

	if len(symlinkBlockers) > 0 {
		return "", present, append(symlinkBlockers, blockers...)
	}
	if len(blockers) > 0 {
		return "", present, blockers
	}
	if len(dated) == 1 {
		return archiveWithContent(dated[0], present)
	}
	if legacyIsDir {
		return archiveWithContent(legacy, present)
	}
	return "", present, []string{missing}
}

// archiveWithContent accepts one archive candidate only when it holds something
// of the change it claims to archive.
func archiveWithContent(candidate string, present bool) (string, bool, []string) {
	if archiveHoldsChange(candidate) {
		return candidate, present, nil
	}
	return "", present, []string{fmt.Sprintf(
		"archive candidate %s is empty: an archive must hold the change's plan (tasks.md) or "+
			"its delta (specs/**/*.md)", candidate)}
}

// archiveHoldsChange reports whether an archive folder holds something of the
// change: its delta (specs/**/*.md), a copy of its plan (tasks.md) or the
// archived.md marker `changes archive` writes for a delta-less change.
func archiveHoldsChange(folder string) bool {
	return isFile(filepath.Join(folder, "tasks.md")) ||
		archiveMarkerPresent(folder) || hasSpecDelta(folder)
}

// archiveMarkerPresent accepts archived.md as proof the folder holds the change
// when the file has content. Nothing parses it: the manifest is a human record,
// never a rule input.
func archiveMarkerPresent(folder string) bool {
	info, err := os.Stat(filepath.Join(folder, planbuild.ArchiveManifestName))
	return err == nil && info.Size() > 0
}

// validArchiveDate is the exact YYYY-MM-DD form plus the calendar date.
func validArchiveDate(value string) bool {
	if !dateRe.MatchString(value) {
		return false
	}
	_, err := time.Parse("2006-01-02", value)
	return err == nil
}
