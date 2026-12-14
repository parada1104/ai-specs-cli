package gates

import (
	"os"
	"path/filepath"
	"testing"
)

// The archive folder name never decides the grammar, but the folder must hold
// something of the change: an empty one proves nothing (R2).
func TestEmptyArchiveFolderDoesNotSatisfyTheRequirement(t *testing.T) {
	for _, name := range []string{"2026-01-02-empty-change", "empty-change"} {
		t.Run(name, func(t *testing.T) {
			root := newRepo(t)
			mkdirAll(t, filepath.Join(root, "openspec", "changes", "archive", name))
			result := CheckPremerge(root, "empty-change", tierOpt("light"))
			if result.OK {
				t.Fatal("an empty archive folder must not satisfy the requirement")
			}
			assertBlockerContains(t, result, "is empty: an archive must hold the change's plan (tasks.md) or its delta")
		})
	}
}

func TestPassesWhenArchivedWithCanonicalDatedName(t *testing.T) {
	root := newRepo(t)
	slug := "dated-change"
	archived := archiveWith(t, root, slug, "Depth: standard\n", archiveOpts{
		proposal: true, spec: true, report: repoString(standardReport),
		archiveName: "2026-08-16-" + slug,
	})
	certifyRoot(t, root)
	result := CheckPremerge(root, slug, tierOpt("standard"))
	if !result.OK {
		t.Fatalf("result = %+v, want OK", result)
	}
	if result.ArchivePath != archived {
		t.Fatalf("archive path = %q, want %q", result.ArchivePath, archived)
	}
}

func TestUndatedArchiveRemainsLegacyCompatible(t *testing.T) {
	root := newRepo(t)
	archived := archiveWith(t, root, "legacy-change", "Depth: light\n", archiveOpts{proposal: true})
	result := CheckPremerge(root, "legacy-change", tierOpt("light"))
	if !result.OK || result.ArchivePath != archived {
		t.Fatalf("result = %+v, want OK at %q", result, archived)
	}
}

func TestMultipleDatedArchivesBlockAsAmbiguous(t *testing.T) {
	root := newRepo(t)
	slug := "ambiguous-change"
	for _, name := range []string{"2026-08-15-" + slug, "2026-08-16-" + slug} {
		archiveWith(t, root, slug, "Depth: light\n", archiveOpts{proposal: true, archiveName: name})
	}
	result := CheckPremerge(root, slug, tierOpt("light"))
	if result.OK {
		t.Fatal("two dated archives must block")
	}
	assertBlockerContains(t, result, "ambiguous", "2026-08-15-"+slug, "2026-08-16-"+slug)
}

func TestDatedAndUndatedArchivesBlockAsAmbiguous(t *testing.T) {
	root := newRepo(t)
	slug := "mixed-change"
	archiveWith(t, root, slug, "Depth: light\n", archiveOpts{proposal: true})
	archiveWith(t, root, slug, "Depth: light\n", archiveOpts{proposal: true, archiveName: "2026-08-16-" + slug})
	result := CheckPremerge(root, slug, tierOpt("light"))
	if result.OK {
		t.Fatal("dated plus undated must block")
	}
	assertBlockerContains(t, result, "ambiguous")
}

func TestDatedArchiveRequiresValidCalendarDate(t *testing.T) {
	root := newRepo(t)
	slug := "invalid-date-change"
	archiveWith(t, root, slug, "Depth: light\n", archiveOpts{
		proposal: true, archiveName: "2026-02-30-" + slug,
	})
	result := CheckPremerge(root, slug, tierOpt("light"))
	if result.OK {
		t.Fatal("an impossible date prefix must block")
	}
	assertBlockerContains(t, result, "archive", "invalid dated archive candidate", "valid iso calendar date")
}

func TestDatedNearMatchIsRejected(t *testing.T) {
	root := newRepo(t)
	slug := "near-match-change"
	candidate := archiveWith(t, root, slug, "Depth: light\n", archiveOpts{
		proposal: true, archiveName: "2026-08-16-" + slug + "-extra",
	})
	result := CheckPremerge(root, slug, tierOpt("light"))
	if result.OK {
		t.Fatal("a near-match name must block")
	}
	assertBlockerContains(t, result, "near-match", filepath.Base(candidate))
}

func TestBlocksWhenDatedArchiveIsSymlinkToExternalDir(t *testing.T) {
	root := newRepo(t)
	slug := "symlink-change"
	external := filepath.Join(root, "outside-planning-tree")
	mkdirAll(t, external)
	writeFile(t, filepath.Join(external, "tasks.md"), "Depth: light\n")
	writeFile(t, filepath.Join(external, "proposal.md"), "# proposal\n")
	if err := os.Symlink(external, filepath.Join(root, "openspec", "changes", "archive", "2026-08-16-"+slug)); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	result := CheckPremerge(root, slug, tierOpt("light"))
	if result.OK {
		t.Fatal("a dated archive symlink must block")
	}
	assertBlockerContains(t, result, "symlink", slug)
}

func TestBlocksWhenLegacyArchiveIsSymlinkToExternalDir(t *testing.T) {
	root := newRepo(t)
	slug := "legacy-symlink-change"
	external := filepath.Join(root, "outside-planning-tree")
	mkdirAll(t, external)
	writeFile(t, filepath.Join(external, "tasks.md"), "Depth: light\n")
	writeFile(t, filepath.Join(external, "proposal.md"), "# proposal\n")
	if err := os.Symlink(external, filepath.Join(root, "openspec", "changes", "archive", slug)); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	result := CheckPremerge(root, slug, tierOpt("light"))
	if result.OK {
		t.Fatal("a legacy archive symlink must block")
	}
	assertBlockerContains(t, result, "symlink")
}

func TestUnrelatedDatedSymlinkDoesNotPoisonRequestedSlug(t *testing.T) {
	root := newRepo(t)
	slug := "target-change"
	archived := archiveWith(t, root, slug, "Depth: light\n", archiveOpts{
		proposal: true, archiveName: "2026-08-16-" + slug,
	})
	external := filepath.Join(root, "outside-planning-tree")
	mkdirAll(t, external)
	writeFile(t, filepath.Join(external, "tasks.md"), "Depth: light\n")
	writeFile(t, filepath.Join(external, "proposal.md"), "# proposal\n")
	if err := os.Symlink(external, filepath.Join(root, "openspec", "changes", "archive", "2026-08-16-other-change")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	result := CheckPremerge(root, slug, tierOpt("light"))
	if !result.OK || result.ArchivePath != archived {
		t.Fatalf("result = %+v, want OK at %q", result, archived)
	}
}

func TestBlocksWhenArchiveRootIsASymlink(t *testing.T) {
	root := newRepo(t)
	outside := filepath.Join(root, "outside-archive")
	mkdirAll(t, filepath.Join(outside, "done"))
	writeFile(t, filepath.Join(outside, "done", "tasks.md"), "Depth: light\n")
	writeFile(t, filepath.Join(outside, "done", "proposal.md"), "# proposal\n")
	archiveRoot := filepath.Join(root, "openspec", "changes", "archive")
	if err := os.Remove(archiveRoot); err != nil {
		t.Fatalf("remove archive root: %v", err)
	}
	if err := os.Symlink(outside, archiveRoot); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	result := CheckPremerge(root, "done", tierOpt("light"))
	if result.OK {
		t.Fatal("a symlinked archive root must block")
	}
	assertBlockerContains(t, result, "archive root", "symlink")
}

// The missing-archive rule is pinned on a change that exists: an active folder
// with no archive at all still blocks and names both accepted forms. A change
// with no artifact at all is the `none` declaration of S16 (refute_test.go).
func TestMissingArchiveNamesBothAcceptedForms(t *testing.T) {
	root := newRepo(t)
	activeWith(t, root, "nowhere", "Depth: light\n", archiveOpts{})
	result := CheckPremerge(root, "nowhere", tierOpt("light"))
	if result.OK {
		t.Fatal("expected a missing-archive blocker")
	}
	assertBlockerContains(t, result,
		"missing archive at openspec/changes/archive/nowhere/ or a valid dated archive named YYYY-MM-DD-nowhere/")
}

func TestDistinctPrefixedArchiveDoesNotBlockFutureSlug(t *testing.T) {
	t.Run("openspec none-tier branch sync with prior 2026-05-01-sync-lock", func(t *testing.T) {
		root := newRepo(t)
		archiveWith(t, root, "sync-lock", "Depth: light\n", archiveOpts{
			proposal: true, archiveName: "2026-05-01-sync-lock",
		})
		result := CheckPremerge(root, "sync", nil)
		if !result.OK {
			t.Fatalf("distinct archive 2026-05-01-sync-lock must not block slug sync: %+v", result)
		}
	})

	t.Run("openspec dated sync alongside prior 2026-05-01-sync-lock", func(t *testing.T) {
		root := newRepo(t)
		archiveWith(t, root, "sync-lock", "Depth: light\n", archiveOpts{
			proposal: true, archiveName: "2026-05-01-sync-lock",
		})
		archived := archiveWith(t, root, "sync", "Depth: light\n", archiveOpts{
			proposal: true, archiveName: "2026-06-01-sync",
		})
		result := CheckPremerge(root, "sync", tierOpt("light"))
		if !result.OK || result.ArchivePath != archived {
			t.Fatalf("result = %+v, want OK at %q", result, archived)
		}
	})

	t.Run("odd branch sync with prior 2026-05-01-sync-lock", func(t *testing.T) {
		root := oddRepo(t)
		oddArchiveDir := filepath.Join(root, "odd", "changes", "archive", "2026-05-01-sync-lock")
		mkdirAll(t, oddArchiveDir)
		writeFile(t, filepath.Join(oddArchiveDir, "archived.md"), "change: sync-lock\ndate: 2026-05-01\n")
		result := CheckPremergeOdd(root, "sync")
		if !result.OK {
			t.Fatalf("distinct odd archive 2026-05-01-sync-lock must not block slug sync: %+v", result)
		}
	})
}

func TestMalformedDateWithSingleDigitMonthDayIsRejected(t *testing.T) {
	root := newRepo(t)
	slug := "foo"
	archiveWith(t, root, slug, "Depth: light\n", archiveOpts{
		proposal: true, archiveName: "2026-5-1-" + slug,
	})
	result := CheckPremerge(root, slug, tierOpt("light"))
	if result.OK {
		t.Fatal("a malformed date prefix 2026-5-1- must block")
	}
	assertBlockerContains(t, result, "invalid dated archive candidate", "valid iso calendar date")
}

func TestVersionedNearMatchIsRejected(t *testing.T) {
	root := newRepo(t)
	slug := "foo"
	candidate := archiveWith(t, root, slug, "Depth: light\n", archiveOpts{
		proposal: true, archiveName: "2026-05-01-" + slug + "-v2",
	})
	result := CheckPremerge(root, slug, tierOpt("light"))
	if result.OK {
		t.Fatal("a -v2 near-match name must block")
	}
	assertBlockerContains(t, result, "near-match", filepath.Base(candidate))
}
