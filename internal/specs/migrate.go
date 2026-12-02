package specs

// migrate-to-odd (specs-migrate-to-odd T1, S1-S6): moves canonical spec domains
// from openspec/specs/<domain> to odd/specs/<domain> as a pure rename. The bytes
// are never read or edited; references to the old path are only reported.

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ai-specs.dev/ai-specs/internal/planbuild"
)

// Per-domain outcomes of a migration.
const (
	StatusMoved           = "moved"
	StatusAlreadyMigrated = "already-migrated"
	StatusConflict        = "conflict"
)

const (
	migrateSourceRel = "openspec/specs"
	migrateTargetRel = "odd/specs"
	// Bounds of the informational reference scan.
	refScanMaxFiles = 50000
	refScanMaxBytes = 4 << 20
)

// DomainOutcome is the single result of one domain.
type DomainOutcome struct {
	Domain string
	Status string
}

// MigrationReport lists the outcomes (sorted by domain) and, after a real run,
// the remaining `openspec/specs` references as "<path>: <count>" notes.
type MigrationReport struct {
	Domains    []DomainOutcome
	References []string
}

// MigrateDomains migrates the selected domains (all source domains when domains
// is empty). Every domain is classified first and nothing moves when any is a
// conflict; the report still carries the outcomes next to the error. A name in
// domains is valid when it is a domain of either tree, so an already-migrated
// domain can be selected to see it reported.
func MigrateDomains(root string, domains []string, dryRun bool) (MigrationReport, error) {
	var report MigrationReport
	if _, err := os.Stat(planbuild.ManifestPathFor(root)); err != nil {
		return report, fmt.Errorf("not an ai-specs project: no %s manifest under %s; run 'ai-specs init' first", planbuild.ManifestRelPath, filepath.Base(root))
	}
	if mode := planbuild.ResolveRepo(root); mode != planbuild.ModeOdd {
		return report, fmt.Errorf(`project mode is %q: set [recipes.%s.config] mode = "odd" in %s first, because moving the canonical tree while the mode reads openspec would desync the parity source`, mode, planbuild.RecipeID, planbuild.ManifestRelPath)
	}

	source := filepath.Join(root, filepath.FromSlash(migrateSourceRel))
	target := filepath.Join(root, filepath.FromSlash(migrateTargetRel))
	sourceDomains := listDomains(source)

	selected := sourceDomains
	if len(domains) > 0 {
		inTarget := map[string]bool{}
		for _, d := range listDomains(target) {
			inTarget[d] = true
		}
		inSource := map[string]bool{}
		for _, d := range sourceDomains {
			inSource[d] = true
		}
		selected = nil
		seen := map[string]bool{}
		for _, d := range domains {
			if d == "" || d == ".." || strings.ContainsAny(d, `/\`) || strings.Contains(d, "..") {
				return report, fmt.Errorf("invalid domain name %q", d)
			}
			if !inSource[d] && !inTarget[d] {
				return report, fmt.Errorf("domain %q is not a domain of %s or %s", d, migrateSourceRel, migrateTargetRel)
			}
			if !seen[d] {
				seen[d] = true
				selected = append(selected, d)
			}
		}
		sort.Strings(selected)
	}

	var conflicts []string
	for _, d := range selected {
		_, srcErr := os.Stat(filepath.Join(source, d))
		_, dstErr := os.Stat(filepath.Join(target, d))
		status := StatusMoved
		switch {
		case srcErr == nil && dstErr == nil:
			status = StatusConflict
			conflicts = append(conflicts, d)
		case srcErr != nil:
			status = StatusAlreadyMigrated
		}
		report.Domains = append(report.Domains, DomainOutcome{Domain: d, Status: status})
	}
	if len(conflicts) > 0 {
		return report, fmt.Errorf("conflict: %s exist under both %s and %s; nothing was moved", strings.Join(conflicts, ", "), migrateSourceRel, migrateTargetRel)
	}
	if dryRun {
		return report, nil
	}

	for _, o := range report.Domains {
		if o.Status != StatusMoved {
			continue
		}
		if err := os.MkdirAll(target, 0o755); err != nil {
			return report, err
		}
		if err := os.Rename(filepath.Join(source, o.Domain), filepath.Join(target, o.Domain)); err != nil {
			return report, fmt.Errorf("move %s: %w", o.Domain, err)
		}
	}
	report.References = remainingReferences(root)
	return report, nil
}

// listDomains returns the sorted direct subdirectories of dir holding spec.md.
func listDomains(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if info, err := os.Stat(filepath.Join(dir, e.Name(), "spec.md")); err == nil && info.Mode().IsRegular() {
			out = append(out, e.Name())
		}
	}
	return out
}

// remainingReferences counts the literal `openspec/specs` per text file, as
// sorted "<repo-relative-path>: <count>" notes. It skips .git, the openspec
// archive and nested repositories/worktrees (a directory with its own .git), and
// stops at refScanMaxFiles files; files above refScanMaxBytes are skipped.
func remainingReferences(root string) []string {
	needle := []byte(migrateSourceRel)
	var notes []string
	files := 0
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "." {
				return nil
			}
			if d.Name() == ".git" || rel == "openspec/changes/archive" {
				return filepath.SkipDir
			}
			if _, gitErr := os.Lstat(filepath.Join(path, ".git")); gitErr == nil {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if files++; files > refScanMaxFiles {
			return filepath.SkipAll
		}
		f, openErr := os.Open(path)
		if openErr != nil {
			return nil
		}
		// Closed per file, never deferred: the walk visits up to refScanMaxFiles.
		if info, statErr := f.Stat(); statErr != nil || info.Size() > refScanMaxBytes {
			_ = f.Close()
			return nil
		}
		data, readErr := io.ReadAll(f)
		_ = f.Close()
		if readErr != nil || bytes.IndexByte(data[:min(len(data), 8192)], 0) >= 0 {
			return nil
		}
		if n := bytes.Count(data, needle); n > 0 {
			notes = append(notes, fmt.Sprintf("%s: %d", rel, n))
		}
		return nil
	})
	sort.Strings(notes)
	return notes
}
