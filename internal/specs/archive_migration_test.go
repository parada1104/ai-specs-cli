package specs

// One-off, idempotent migration of the archives that still carry a copy of
// their promoted delta. It is a test rather than a verb because it runs once per
// repository and must be reviewable as a diff:
//
//	AI_SPECS_MIGRATE_ARCHIVES=1 go test ./internal/specs -run TestMigrateArchives
//
// The manifest is built from the archived delta itself and the promotion
// evidence the canonical spec can prove, so a migration cannot invent either.

import (
	"os"
	"path/filepath"

	"testing"

	"ai-specs.dev/ai-specs/internal/planbuild"
)

func TestMigrateArchives(t *testing.T) {
	if os.Getenv("AI_SPECS_MIGRATE_ARCHIVES") == "" {
		t.Skip("set AI_SPECS_MIGRATE_ARCHIVES=1 to convert the legacy archives into manifests")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	base := planbuild.ArchiveBase(root, planbuild.ModeOdd)
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatal(err)
	}
	migrated, skipped := 0, 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		folder := filepath.Join(base, entry.Name())
		if _, err := os.Stat(filepath.Join(folder, "specs")); err != nil {
			skipped++
			continue
		}
		// <YYYY-MM-DD>-<slug>: the date is the first ten characters.
		slug := entry.Name()[len("YYYY-MM-DD-"):]
		date := entry.Name()[:10]
		manifest, blockers := ArchiveManifestFor(root, folder, planbuild.ModeOdd, slug, date)
		if len(blockers) > 0 || len(manifest.Domains) == 0 {
			t.Logf("left untouched (cannot reconstruct with certainty): %s %v", entry.Name(), blockers)
			skipped++
			continue
		}
		if err := planbuild.WriteArchiveManifest(folder, manifest); err != nil {
			t.Fatalf("%s: %v", entry.Name(), err)
		}
		if err := os.RemoveAll(filepath.Join(folder, "specs")); err != nil {
			t.Fatalf("%s: %v", entry.Name(), err)
		}
		migrated++
	}
	t.Logf("archives: migrated %d, left untouched %d", migrated, skipped)
}

// A migrated archive no longer carries the delta copy, so parity has nothing to
// re-grade: the manifest is the record and history is never re-judged.
func TestMigratedManifestArchiveProducesNoParityBlockers(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(planbuild.ArchiveBase(root, planbuild.ModeOdd), "2026-01-02-thing")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := planbuild.WriteArchiveManifest(folder, planbuild.ArchiveManifest{
		Slug: "thing", Date: "2026-01-02",
		Domains: []planbuild.ArchiveDomain{{Domain: "cap", Modified: []string{"A retired rule"}}},
	}); err != nil {
		t.Fatal(err)
	}
	if blockers := CheckFolderParityForMode(root, folder, planbuild.ModeOdd); len(blockers) != 0 {
		t.Fatalf("blockers = %q, want none for a manifest archive", blockers)
	}
}
