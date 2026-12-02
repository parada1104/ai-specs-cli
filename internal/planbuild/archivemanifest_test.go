package planbuild

import "testing"

const manifestSample = `# archived: thing

- date: 2026-12-02
- promotion: abc123

## domains

### capability

- modified: Binding table syntax, Conflict scope
- removed: Old rule

### tracker-ledger

- promotion: def456
- modified: Store layout
`

func TestParseArchiveManifestReadsDomainsAndNames(t *testing.T) {
	manifest, ok := ParseArchiveManifest(manifestSample)
	if !ok {
		t.Fatal("a manifest body must parse")
	}
	if manifest.Slug != "thing" || manifest.Date != "2026-12-02" || manifest.Promotion != "abc123" {
		t.Fatalf("header = %+v", manifest)
	}
	if len(manifest.Domains) != 2 {
		t.Fatalf("domains = %d, want 2", len(manifest.Domains))
	}
	first := manifest.Domains[0]
	if first.Domain != "capability" || len(first.Modified) != 2 || len(first.Removed) != 1 {
		t.Fatalf("first domain = %+v", first)
	}
	if second := manifest.Domains[1]; second.Domain != "tracker-ledger" || second.Promotion != "def456" {
		t.Fatalf("second domain = %+v", second)
	}
}

func TestRenderRoundTripsTheManifest(t *testing.T) {
	manifest, _ := ParseArchiveManifest(manifestSample)
	again, ok := ParseArchiveManifest(manifest.Render())
	if !ok || again.Slug != manifest.Slug || len(again.Domains) != len(manifest.Domains) {
		t.Fatalf("round trip lost data: %+v", again)
	}
	if again.Domains[0].Modified[1] != "Conflict scope" {
		t.Fatalf("round trip lost a requirement name: %+v", again.Domains[0])
	}
}

// A legacy two-line marker records no domain, so it is not a manifest.
func TestParseArchiveManifestRejectsTheLegacyMarker(t *testing.T) {
	if _, ok := ParseArchiveManifest("# archived: thing\ndate: 2026-12-02\n"); ok {
		t.Fatal("the legacy marker must not parse as a manifest")
	}
}

func TestManifestCoversOnlyItsOwnDomains(t *testing.T) {
	manifest, _ := ParseArchiveManifest(manifestSample)
	if !manifest.Covers("capability") {
		t.Fatal("capability is recorded")
	}
	if manifest.Covers("skills-commands") {
		t.Fatal("an unrecorded domain must not be covered")
	}
}
