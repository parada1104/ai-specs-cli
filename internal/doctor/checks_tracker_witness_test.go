package doctor

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// gitRootWithWitness returns a git project whose ledger witness records the
// given state, the way `ai-specs sync` writes it (even with no tracker at all).
func gitRootWithWitness(t *testing.T, state string) string {
	t.Helper()
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git init unavailable: %v: %s", err, out)
	}
	recipeID := ""
	if state == "bound" {
		recipeID = "tracker-flow"
	}
	writeFile(t, filepath.Join(root, ".git", "ai-specs", "ledger", "witness.json"),
		`{"candidates":[],"capability":"tracker","recipe_id":"`+recipeID+`","state":"`+state+`","v":1,"written_at":"2026-11-14T07:01:50Z"}`)
	t.Setenv("WORKTREE_GATE_BIN", "")
	return root
}

// An unbound witness records that no tracker is configured: there is nothing to
// grade, so a project without a gate must not be reported as failing open.
func TestTrackerLedgerUnboundWitnessIsNotInPlay(t *testing.T) {
	d := New(gitRootWithWitness(t, "unbound"), t.TempDir())
	d.checkTrackerLedger()
	assertChecks(t, d, []Check{})
}

// A bound witness keeps the ledger in play: a missing installed CLI is still an ERROR.
func TestTrackerLedgerBoundWitnessStaysInPlay(t *testing.T) {
	d := New(gitRootWithWitness(t, "bound"), t.TempDir())
	d.checkTrackerLedger()
	assertChecks(t, d, []Check{
		{INFO, "tracker-ledger",
			"work-start is unhosted: enable plan-build-flow to grade that checkpoint",
			"enable the plan-build-flow recipe, or grade work-start with an explicit --write"},
		{ERROR, "tracker-ledger",
			"ai-specs CLI is missing or not executable; the tracker ledger is failing open",
			"reinstall ai-specs via install.sh"},
	})
}

// An ambiguous witness (several tracker candidates) also keeps it in play.
func TestTrackerLedgerAmbiguousWitnessStaysInPlay(t *testing.T) {
	d := New(gitRootWithWitness(t, "ambiguous"), t.TempDir())
	d.checkTrackerLedger()
	assertChecks(t, d, []Check{
		{ERROR, "tracker-ledger",
			"ai-specs CLI is missing or not executable; the tracker ledger is failing open",
			"reinstall ai-specs via install.sh"},
	})
}

// incidentWitness is the byte-for-byte witness the 2026-12-03 sync left in the real repo.
const incidentWitness = `{"candidates":[],"capability":"tracker","recipe_id":"","state":"unbound","v":1,"written_at":"2026-12-03T05:30:15Z"}`

const (
	trelloEnabledManifest  = "[recipes.tracker-flow]\nenabled = true\n"
	trelloDisabledManifest = "[recipes.tracker-flow]\nenabled = false\n"
	// S3: a manifest that declares a tracker while the witness records unbound is an
	// outage, never the silent "no tracker" answer.
	unboundWarn         = "manifest enables tracker-flow but the tracker witness records unbound, so the ledger records nothing"
	declaredUnboundWarn = "manifest declares a tracker but the tracker witness records unbound, so the ledger records nothing"
)

func TestTrackerLedgerWarnsWhenManifestDeclaresTrackerButWitnessIsUnbound(t *testing.T) {
	cases := []struct {
		name     string
		manifest string
		want     []Check
	}{
		{"recipe enabled", trelloEnabledManifest,
			[]Check{{WARN, "tracker-ledger", unboundWarn, "run ai-specs sync"}}},
		{"odd tracking declared", residualOddManifest + "\n[tracking]\ntracker = \"trello\"\n",
			[]Check{{WARN, "tracker-ledger", declaredUnboundWarn, "run ai-specs sync"}}},
		{"recipe disabled, nothing declared", trelloDisabledManifest, []Check{}},
		{"no manifest", "", []Check{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := gitRootWithWitness(t, "unbound")
			writeFile(t, filepath.Join(root, ".git", "ai-specs", "ledger", "witness.json"), incidentWitness)
			if tc.manifest != "" {
				writeManifest(t, root, tc.manifest)
			}
			// No installed CLI: the WARN must not depend on the gate verdict.
			d := New(root, t.TempDir())
			d.checkTrackerLedger()
			assertChecks(t, d, tc.want)
		})
	}
}

// A bound witness with the recipe enabled raises no unbound WARN.
func TestTrackerLedgerBoundWitnessWithRecipeEnabledAddsNoUnboundWarn(t *testing.T) {
	root := gitRootWithWitness(t, "bound")
	writeFile(t, filepath.Join(root, ".git", "ai-specs", "ledger", "witness.json"),
		`{"candidates":[],"capability":"tracker","recipe_id":"tracker-flow","state":"bound","v":1,"written_at":"2026-12-03T05:30:15Z"}`)
	writeManifest(t, root, trelloEnabledManifest)
	d := New(root, t.TempDir())
	d.checkTrackerLedger()
	for _, c := range d.Checks {
		if c.Severity == WARN {
			t.Fatalf("bound witness produced a WARN: %+v", c)
		}
	}
}

func TestTrackerWitnessStateValidatesVersionAndCapability(t *testing.T) {
	cases := []struct {
		name    string
		witness string
		want    string
	}{
		{"valid bound", `{"v":1,"capability":"tracker","state":"bound","recipe_id":"tracker-flow","candidates":[]}`, "bound"},
		{"valid unbound", `{"v":1,"capability":"tracker","state":"unbound","recipe_id":"","candidates":[]}`, "unbound"},
		{"wrong version rejected", `{"v":2,"capability":"tracker","state":"bound","recipe_id":"tracker-flow","candidates":[]}`, ""},
		{"wrong capability rejected", `{"v":1,"capability":"other","state":"bound","recipe_id":"tracker-flow","candidates":[]}`, ""},
		{"bound without recipe rejected", `{"v":1,"capability":"tracker","state":"bound","recipe_id":"","candidates":[]}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := docGTWitnessRoot(t, docGTFixtureManifest, tc.witness)
			if got := trackerWitnessState(root); got != tc.want {
				t.Fatalf("trackerWitnessState = %q, want %q", got, tc.want)
			}
		})
	}
}
