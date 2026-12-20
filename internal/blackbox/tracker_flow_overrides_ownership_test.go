// Blackbox pins for the override ownership carried across the trello-mcp-workflow ->
// tracker-flow move (ROB-14 T2b, L8). The moved card templates keep the lock records
// they had: the [managed."<old overrides path>"] records are re-keyed under the new
// overrides path and name tracker-flow, so a later sync recognises them as owned
// instead of warning "override metadata missing" and pruning them.
//
// The owned baseline is an older catalog text (the trello-era wording), because the
// tracker-flow templates were reworded: an unmodified owned template is then
// managed-stale and follows the normal auto update policy. A baseline equal to the
// current catalog text would take the untracked seed path, which re-records ownership
// and hides the defect, so these tests never use it.
package blackbox

import (
	"path/filepath"
	"strings"
	"testing"
)

const (
	trkOldCardRel = "ai-specs/recipes/trello-mcp-workflow/overrides/templates/card-bug.md"
	trkNewCardRel = "ai-specs/recipes/tracker-flow/templates/card-bug.md"
)

// trkCatalogCardBug is the card-bug template bytes a tracker-flow project receives
// today: the bytes sync itself writes for the migrated manifest.
func trkCatalogCardBug(t *testing.T) string {
	t.Helper()
	fresh := trkEnv(t, trkHandWritten)
	fresh.mustSync()
	return ReadFile(t, fresh.path("ai-specs", "recipes", "tracker-flow", "templates", "card-bug.md"))
}

// trkOldCardLock is the lock a trello project carried before the move: the card-bug
// record keyed by the old overrides path, owned by trello-mcp-workflow.
func trkOldCardLock(sha string) string {
	return "[managed.\"" + trkOldCardRel + "\"]\nsha256 = \"" + sha + "\"\n" +
		"recipe = \"trello-mcp-workflow\"\nsource = \"templates/card-bug.md\"\n" +
		"kind = \"template\"\npolicy = \"auto\"\n"
}

// trkMigratedWithOwnedCard builds the pre-migration state: the card-bug at the old
// overrides path with body, and the old lock record whose sha is recordedSHA.
func trkMigratedWithOwnedCard(t *testing.T, body, recordedSHA string) *rcpProsePortEnv {
	t.Helper()
	e := trkEnv(t, trkManifestHead+trkTrelloSection)
	trkOverride(t, e, "trello-mcp-workflow", body)
	WriteFile(t, e.path("ai-specs", ".ai-specs.lock"), trkOldCardLock(recordedSHA))
	return e
}

// TestTrackerFlowMigrationKeepsAnUnmodifiedTemplateOwned: an owned, unedited template
// survives the move with its ownership: the record is re-keyed to tracker-flow, no
// "override metadata missing" warning is printed on the migrating sync or the next one,
// and the template follows the normal managed-template update policy (auto): it is
// refreshed to the current catalog text.
func TestTrackerFlowMigrationKeepsAnUnmodifiedTemplateOwned(t *testing.T) {
	const older = "# the trello-era card\n"
	e := trkMigratedWithOwnedCard(t, older, trkSHA(older))

	r := e.sync()
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	if strings.Contains(r.Output(), "override metadata missing") {
		t.Errorf("sync warned about the moved template's ownership:\n%s", r.Output())
	}
	lock := ReadFile(t, e.path("ai-specs", ".ai-specs.lock"))
	if !strings.Contains(lock, "[managed.\""+trkNewCardRel+"\"]") {
		t.Errorf("lock lacks the re-keyed tracker-flow record %q:\n%s", trkNewCardRel, lock)
	}
	if strings.Contains(lock, "trello-mcp-workflow") {
		t.Errorf("lock still names trello-mcp-workflow after the move:\n%s", lock)
	}
	if got, want := ReadFile(t, e.path(filepath.FromSlash(trkNewCardRel))), trkCatalogCardBug(t); got != want {
		t.Errorf("owned unmodified template was not refreshed to the catalog text:\n%q\nwant:\n%q", got, want)
	}

	again := e.sync()
	if again.Code != 0 {
		t.Fatalf("second sync exit %d:\n%s", again.Code, again.Output())
	}
	if strings.Contains(again.Output(), "override metadata missing") {
		t.Errorf("second sync still warns about the moved template:\n%s", again.Output())
	}
}

// TestTrackerFlowMigrationKeepsAUserModifiedTemplateBytes: a template the user edited
// keeps its bytes through the move; it is not refreshed, and it keeps its ownership
// record (re-keyed), so the sync reports a user-modified override, not missing metadata.
func TestTrackerFlowMigrationKeepsAUserModifiedTemplateBytes(t *testing.T) {
	const edited = "# my bug card\n"
	e := trkMigratedWithOwnedCard(t, edited, trkSHA(trkCatalogCardBug(t)))

	r := e.sync()
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	if got := ReadFile(t, e.path(filepath.FromSlash(trkNewCardRel))); got != edited {
		t.Errorf("user-modified template bytes = %q, want %q", got, edited)
	}
	if strings.Contains(r.Output(), "override metadata missing") {
		t.Errorf("a user-modified template lost its ownership record:\n%s", r.Output())
	}
	if strings.Contains(r.Stderr, trkNewCardRel) {
		t.Errorf("user-modified user-file should be preserved silently without stderr warning:\n%s", r.Stderr)
	}
	if lock := ReadFile(t, e.path("ai-specs", ".ai-specs.lock")); !strings.Contains(lock, "[managed.\""+trkNewCardRel+"\"]") || !strings.Contains(lock, "kind = \"user-file\"") {
		t.Errorf("lock lacks re-keyed user-file record %q:\n%s", trkNewCardRel, lock)
	}
}
