// Blackbox pins for ROB-14 C3/S5: `sync` migrates a retired [recipes.trello-mcp-workflow]
// section to [recipes.tracker-flow] with provider = "trello", renames its bindings, moves
// the project-owned overrides tree, and never moves a Trello board to Linear. Every
// assertion reads the observable outcome: exit code, the notice lines, the resulting
// ai-specs.toml bytes, the overrides bytes and the untouched bytes on refusal.
//
// Manifest bytes after a successful migration are checked differentially: the same
// manifest written by hand with the new id, run through the same sync, must produce the
// same bytes. sync itself adds the tracker-flow recipe's defaults to any tracker-flow
// manifest (with or without a migration), so an exact literal would pin that unrelated
// behaviour; the differential pins only what the migration is responsible for.
package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const trkManifestRel = "ai-specs/ai-specs.toml"

// trkManifestHead is the unrelated content every fixture carries.
const trkManifestHead = "# project comment\n" +
	"[project]\nname = 'fixture'\n\n[agents]\nenabled = ['claude']\n\n" +
	"# recipe comment\n"

// trkTrelloSection is a realistic trello section: board id, a list override and a
// sub-table, with the id bare so the rewrite is exercised.
const trkTrelloSection = "[recipes.trello-mcp-workflow]\nenabled = true\n" +
	"[recipes.trello-mcp-workflow.config]\nboard_id = '69ec097f13e2d38ecd89a557'\ndefault_list = 'Doing'\n"

// trkHandWritten is the same project written by hand with the new id: what a
// migrated trello section must be indistinguishable from.
const trkHandWritten = trkManifestHead + "[recipes.tracker-flow]\nenabled = true\n" +
	"[recipes.tracker-flow.config]\nprovider = \"trello\"\nboard_id = '69ec097f13e2d38ecd89a557'\ndefault_list = 'Doing'\n"

// trkNotice is the one line sync prints for a completed manifest migration.
func trkNotice() string {
	return `  ✓ migrated [recipes.trello-mcp-workflow] to [recipes.tracker-flow] (provider = "trello") in ` + trkManifestRel
}

// trkMovedNotice is the one line sync prints when the overrides tree moves.
const trkMovedNotice = "  ✓ moved ai-specs/recipes/trello-mcp-workflow/overrides to ai-specs/recipes/tracker-flow/overrides"

// trkKeptNotice is the stderr notice when both overrides trees exist.
const trkKeptNotice = "  ! kept ai-specs/recipes/trello-mcp-workflow/overrides: " +
	"ai-specs/recipes/tracker-flow/overrides already exists; merge them by hand"

func trkEnv(t *testing.T, manifest string) *rcpProsePortEnv {
	t.Helper()
	e := rcpProsePortNew(t)
	WriteFile(t, e.manifestPath(), manifest)
	return e
}

func trkBytes(t *testing.T, e *rcpProsePortEnv) string {
	t.Helper()
	return ReadFile(t, e.manifestPath())
}

// trkSyncedAs syncs a fresh project whose manifest is manifest and returns the bytes
// sync leaves behind (the hand-written reference for the differential checks).
func trkSyncedAs(t *testing.T, manifest string) string {
	t.Helper()
	e := trkEnv(t, manifest)
	if r := e.sync(); r.Code != 0 {
		t.Fatalf("reference sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	return trkBytes(t, e)
}

func trkSHA(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func trkHasLine(out, want string) bool {
	for _, line := range strings.Split(out, "\n") {
		if line == want {
			return true
		}
	}
	return false
}

// trkOverride writes one user-owned card template under the recipe's overrides tree.
func trkOverride(t *testing.T, e *rcpProsePortEnv, recipe, body string) string {
	t.Helper()
	file := e.path("ai-specs", "recipes", recipe, "overrides", "templates", "card-bug.md")
	WriteFile(t, file, body)
	return file
}

// TestTrackerFlowMigrationRewritesTheTrelloSectionAndMovesOverrides: the manifest is
// rewritten to exactly what a hand-written tracker-flow manifest syncs to, the customised
// template moves intact, and the stale trello lock record is pruned.
func TestTrackerFlowMigrationRewritesTheTrelloSectionAndMovesOverrides(t *testing.T) {
	e := trkEnv(t, trkManifestHead+trkTrelloSection)
	const card = "# my bug card\n"
	trkOverride(t, e, "trello-mcp-workflow", card)
	stale := e.path(".claude", "commands", "trello-workflow.md")
	WriteFile(t, stale, "# old trello command\n")
	lockPath := e.path("ai-specs", ".ai-specs.lock")
	WriteFile(t, lockPath, "[managed.\".claude/commands/trello-workflow.md\"]\n"+
		"sha256 = \""+trkSHA("# old trello command\n")+"\"\n"+
		"recipe = \"trello-mcp-workflow\"\nkind = \"recipe-command\"\n")

	r := e.sync()
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	if !trkHasLine(r.Stdout, trkNotice()) {
		t.Errorf("stdout missing the migration notice %q:\n%s", trkNotice(), r.Stdout)
	}
	if !trkHasLine(r.Stdout, trkMovedNotice) {
		t.Errorf("stdout missing the overrides notice %q:\n%s", trkMovedNotice, r.Stdout)
	}
	got := trkBytes(t, e)
	if want := trkSyncedAs(t, trkHandWritten); got != want {
		t.Errorf("migrated manifest syncs to different bytes than the hand-written tracker-flow:\n%s\nwant:\n%s", got, want)
	}
	for _, kept := range []string{"board_id = '69ec097f13e2d38ecd89a557'", "default_list = 'Doing'"} {
		if !strings.Contains(got, kept) {
			t.Errorf("migration lost the user key %q:\n%s", kept, got)
		}
	}
	if strings.Contains(got, "trello-mcp-workflow") {
		t.Errorf("manifest still names trello-mcp-workflow:\n%s", got)
	}
	moved := e.path("ai-specs", "recipes", "tracker-flow", "overrides", "templates", "card-bug.md")
	if data := ReadFile(t, moved); data != card {
		t.Errorf("moved template bytes = %q, want %q", data, card)
	}
	if _, err := os.Lstat(e.path("ai-specs", "recipes", "trello-mcp-workflow", "overrides")); !os.IsNotExist(err) {
		t.Errorf("old overrides tree still present (err=%v)", err)
	}
	if _, err := os.Lstat(stale); !os.IsNotExist(err) {
		t.Errorf("stale trello command survived the migration (err=%v)", err)
	}
	if strings.Contains(ReadFile(t, lockPath), "trello-mcp-workflow") {
		t.Errorf("lock still records the retired trello-mcp-workflow recipe:\n%s", ReadFile(t, lockPath))
	}
}

// TestTrackerFlowMigrationIsIdempotent: a second sync repeats no notice and changes
// neither the manifest nor the moved overrides.
func TestTrackerFlowMigrationIsIdempotent(t *testing.T) {
	e := trkEnv(t, trkManifestHead+trkTrelloSection)
	trkOverride(t, e, "trello-mcp-workflow", "# card\n")
	e.mustSync()
	migrated := trkBytes(t, e)

	r := e.sync()
	if r.Code != 0 {
		t.Fatalf("second sync exit %d:\n%s", r.Code, r.Output())
	}
	if strings.Contains(r.Stdout, "migrated [recipes.") || strings.Contains(r.Stdout, "moved ai-specs/recipes/") {
		t.Errorf("second sync repeated a migration notice:\n%s", r.Stdout)
	}
	if got := trkBytes(t, e); got != migrated {
		t.Errorf("second sync changed the manifest:\n%s", got)
	}
}

// TestTrackerFlowMigrationMovesOverridesOnEverySync: the overrides move is not tied to
// the run that rewrote the manifest. A manifest already on tracker-flow with an old
// overrides tree still moves it.
func TestTrackerFlowMigrationMovesOverridesOnEverySync(t *testing.T) {
	e := trkEnv(t, trkManifestHead+"[recipes.tracker-flow]\nenabled = true\n"+
		"[recipes.tracker-flow.config]\nprovider = 'trello'\nboard_id = '69ec097f13e2d38ecd89a557'\n")
	trkOverride(t, e, "trello-mcp-workflow", "# left behind\n")

	r := e.sync()
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	if !trkHasLine(r.Stdout, trkMovedNotice) {
		t.Errorf("stdout missing the overrides notice:\n%s", r.Stdout)
	}
	if got := ReadFile(t, e.path("ai-specs", "recipes", "tracker-flow", "overrides", "templates", "card-bug.md")); got != "# left behind\n" {
		t.Errorf("moved template bytes = %q", got)
	}
}

// TestTrackerFlowMigrationKeepsBothOverridesTreesWhenTheNewOneExists: nothing moves,
// the notice goes to stderr, sync still succeeds and both trees keep their bytes.
func TestTrackerFlowMigrationKeepsBothOverridesTreesWhenTheNewOneExists(t *testing.T) {
	e := trkEnv(t, trkManifestHead+trkTrelloSection)
	oldFile := trkOverride(t, e, "trello-mcp-workflow", "# old\n")
	newFile := trkOverride(t, e, "tracker-flow", "# new\n")

	r := e.sync()
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0 (keeping both trees is not a failure):\n%s", r.Code, r.Output())
	}
	if !trkHasLine(r.Stderr, trkKeptNotice) {
		t.Errorf("stderr missing %q:\n%s", trkKeptNotice, r.Stderr)
	}
	if strings.Contains(r.Stdout, "moved ai-specs/recipes/") {
		t.Errorf("stdout claims a move while both trees exist:\n%s", r.Stdout)
	}
	if got := ReadFile(t, oldFile); got != "# old\n" {
		t.Errorf("old template changed: %q", got)
	}
	if got := ReadFile(t, newFile); got != "# new\n" {
		t.Errorf("new template changed: %q", got)
	}
}

// TestTrackerFlowMigrationRefusesASymlinkedOverridesTree: a symlinked old overrides dir
// fails sync loudly and the tree behind the link is not moved.
func TestTrackerFlowMigrationRefusesASymlinkedOverridesTree(t *testing.T) {
	e := trkEnv(t, trkManifestHead+"[recipes.tracker-flow]\nenabled = true\n"+
		"[recipes.tracker-flow.config]\nprovider = 'trello'\nboard_id = '69ec097f13e2d38ecd89a557'\n")
	outside := TempDir(t)
	realFile := filepath.Join(outside, "templates", "card-bug.md")
	WriteFile(t, realFile, "# outside\n")
	recipe := e.path("ai-specs", "recipes", "trello-mcp-workflow")
	mustMkdir(t, recipe)
	if err := os.Symlink(outside, filepath.Join(recipe, "overrides")); err != nil {
		t.Fatal(err)
	}

	r := e.sync()
	if r.Code != 1 {
		t.Fatalf("sync exit %d, want 1:\n%s", r.Code, r.Output())
	}
	if !strings.Contains(r.Stderr, "ERROR: cannot move ai-specs/recipes/trello-mcp-workflow/overrides") {
		t.Errorf("stderr missing the refusal:\n%s", r.Stderr)
	}
	if got := ReadFile(t, realFile); got != "# outside\n" {
		t.Errorf("file behind the symlink changed: %q", got)
	}
}

// TestTrackerFlowMigrationFailsClosedWhenProviderAlreadySet: a provider key in the
// trello section conflicts with the id's provider; sync refuses and moves nothing.
func TestTrackerFlowMigrationFailsClosedWhenProviderAlreadySet(t *testing.T) {
	manifest := trkManifestHead + "[recipes.trello-mcp-workflow]\nenabled = true\n[recipes.trello-mcp-workflow.config]\nprovider = 'linear'\n"
	e := trkEnv(t, manifest)
	trkOverride(t, e, "trello-mcp-workflow", "# card\n")

	r := e.sync()
	if r.Code != 1 {
		t.Fatalf("sync exit %d, want 1:\n%s", r.Code, r.Output())
	}
	want := "ERROR: cannot migrate ai-specs/ai-specs.toml: [recipes.trello-mcp-workflow.config] already sets provider; " +
		"the provider comes from the recipe id, so remove that key by hand. ai-specs.toml was not modified."
	if !trkHasLine(r.Stderr, want) {
		t.Errorf("stderr missing %q:\n%s", want, r.Stderr)
	}
	if got := trkBytes(t, e); got != manifest {
		t.Errorf("refused migration changed the manifest:\n%s", got)
	}
	if _, err := os.Stat(e.path("ai-specs", "recipes", "trello-mcp-workflow", "overrides", "templates", "card-bug.md")); err != nil {
		t.Errorf("a refused migration moved the overrides: %v", err)
	}
}

// TestTrackerFlowMigrationFailsClosedWhenBothIDsDeclared: both ids in the manifest
// is refused with the manifest untouched.
func TestTrackerFlowMigrationFailsClosedWhenBothIDsDeclared(t *testing.T) {
	manifest := trkManifestHead + trkTrelloSection + "[recipes.tracker-flow]\nenabled = true\n"
	e := trkEnv(t, manifest)

	r := e.sync()
	if r.Code != 1 {
		t.Fatalf("sync exit %d, want 1:\n%s", r.Code, r.Output())
	}
	want := "ERROR: cannot migrate ai-specs/ai-specs.toml: declares both [recipes.trello-mcp-workflow] and [recipes.tracker-flow]; " +
		"keep one and remove the other by hand. ai-specs.toml was not modified."
	if !trkHasLine(r.Stderr, want) {
		t.Errorf("stderr missing %q:\n%s", want, r.Stderr)
	}
	if got := trkBytes(t, e); got != manifest {
		t.Errorf("refused migration changed the manifest:\n%s", got)
	}
}

// TestTrackerFlowMigrationKeepsADisabledTrelloSectionDisabled: enabled = false stays
// disabled through the rewrite, and the sync leaves the section untouched beyond the
// migration.
func TestTrackerFlowMigrationKeepsADisabledTrelloSectionDisabled(t *testing.T) {
	e := trkEnv(t, trkManifestHead+"[recipes.trello-mcp-workflow]\nenabled = false\n[recipes.trello-mcp-workflow.config]\nboard_id = '69ec097f13e2d38ecd89a557'\n")

	r := e.sync()
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	want := trkManifestHead + "[recipes.tracker-flow]\nenabled = false\n" +
		"[recipes.tracker-flow.config]\nprovider = \"trello\"\nboard_id = '69ec097f13e2d38ecd89a557'\n"
	if got := trkBytes(t, e); got != want {
		t.Errorf("ai-specs.toml after migration:\n%s\nwant:\n%s", got, want)
	}
}

// TestTrackerFlowMigrationRewritesBindingsNamingTheOldID: a tracker binding keeps
// resolving to the renamed recipe; the migrated manifest syncs exactly as the
// hand-written tracker-flow manifest with the same binding does.
func TestTrackerFlowMigrationRewritesBindingsNamingTheOldID(t *testing.T) {
	e := trkEnv(t, trkManifestHead+trkTrelloSection+"[[bindings]]\ncapability = 'tracker'\nrecipe = 'trello-mcp-workflow'\n")

	r := e.sync()
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	want := trkSyncedAs(t, trkHandWritten+"[[bindings]]\ncapability = 'tracker'\nrecipe = 'tracker-flow'\n")
	if got := trkBytes(t, e); got != want {
		t.Errorf("migrated binding manifest:\n%s\nwant:\n%s", got, want)
	}
	if strings.Contains(trkBytes(t, e), "trello-mcp-workflow") {
		t.Errorf("manifest still binds the retired id:\n%s", trkBytes(t, e))
	}
}

// TestTrackerFlowMigrationKeepsTrelloOnTrelloAndNeverRendersLinear (S5): a migrated
// trello manifest stays provider = "trello" with its board id, renders the trello MCP
// server (positive control) and renders no Linear MCP server.
func TestTrackerFlowMigrationKeepsTrelloOnTrelloAndNeverRendersLinear(t *testing.T) {
	e := trkEnv(t, trkManifestHead+trkTrelloSection)
	e.mustSync()

	got := trkBytes(t, e)
	if !strings.Contains(got, "provider = \"trello\"") || !strings.Contains(got, "board_id = '69ec097f13e2d38ecd89a557'") {
		t.Errorf("migrated manifest lost the trello provider or its board:\n%s", got)
	}
	mcp := ReadFile(t, e.path(".mcp.json"))
	if !strings.Contains(mcp, "trello") {
		t.Errorf("positive control: the trello MCP server is not rendered:\n%s", mcp)
	}
	if strings.Contains(mcp, "linear") || strings.Contains(mcp, "mcp.linear.app") {
		t.Errorf("a trello board was given a Linear MCP server:\n%s", mcp)
	}
}
