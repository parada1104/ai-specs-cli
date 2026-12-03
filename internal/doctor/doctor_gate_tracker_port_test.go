package doctor

// Ported from tests/test_doctor_tracker_card.py: the witness-bound recipe id is an
// internal contract (trackerRecipeID / trackerLedgerInPlay), pinned here.

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func docGTWitnessRoot(t *testing.T, manifest, witness string) string {
	t.Helper()
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git init unavailable: %v: %s", err, out)
	}
	writeManifest(t, root, manifest)
	if witness != "" {
		writeFile(t, filepath.Join(root, ".git", "ai-specs", "ledger", "witness.json"), witness)
	}
	return root
}

const docGTFixtureManifest = "[recipes.trello-mcp-workflow]\nenabled = false\n[recipes.fixture-tracker]\nenabled = true\n"

func TestDocGTTrackerRecipeIDComesFromTheBoundWitness(t *testing.T) {
	root := docGTWitnessRoot(t, docGTFixtureManifest,
		`{"v":1,"capability":"tracker","state":"bound","recipe_id":"fixture-tracker","candidates":[]}`)
	if got := trackerRecipeID(root); got != "fixture-tracker" {
		t.Fatalf("trackerRecipeID = %q, want fixture-tracker", got)
	}
	d := New(root, t.TempDir())
	if !d.trackerLedgerInPlay() {
		t.Fatal("a witness bound to an enabled custom recipe must keep the ledger in play")
	}
}

// Git root, no witness file: the legacy id is the fallback and it is disabled.
func TestDocGTTrackerRecipeIDFallsBackWithoutAWitness(t *testing.T) {
	root := docGTWitnessRoot(t, docGTFixtureManifest, "")
	if got := trackerRecipeID(root); got != legacyTrackerRecipeID {
		t.Fatalf("trackerRecipeID = %q, want %q", got, legacyTrackerRecipeID)
	}
	d := New(root, t.TempDir())
	if d.trackerLedgerInPlay() {
		t.Fatal("no witness and a disabled legacy recipe must leave the ledger out of play")
	}
}
