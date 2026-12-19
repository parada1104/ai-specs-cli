// Ported from tests/test_ledger_mode_config.py (slice 13E): the static contracts on the
// tracker-flow recipe, its docs, and the provider-neutral Tracker-domain core.
//
// Not ported, pinned by live Go tests (the stub-CLI cases drove the retired
// tracker-card-gate.sh transport; sync never materializes it, see
// internal/sync/trackergate_test.go):
//   - test_tracker_host_forwards_the_raw_stamped_hint,
//     test_tracker_host_forwards_the_same_raw_hint_as_the_path_host,
//     test_tracker_path_forwards_the_raw_stamped_off_hint,
//     test_env_override_is_not_interpreted_by_the_host,
//     test_host_stamps_reach_the_predicate_without_running_mode_policy:
//     internal/cli/trackercardgate_test.go TestTrackerCardGateReadsGateModeFromSnapshot
//     (the hint comes from the snapshot) and the mode-resolution tests in the gate module.
//   - test_tracker_hosts_report_advisory_verdicts: internal/cli/trackercardgate_test.go:190
//     (apply-start), :232 (pre-merge) and :358 (pr-review), each exit 0 with the block on stderr.
//   - test_all_tracker_hosts_allow_on_the_same_verdict: trackercardgate_test.go:208
//     (a satisfied checkpoint is silent, exit 0).
//   - test_tracker_host_carries_no_shell_mode_policy and the shell half of
//     test_no_hardcoded_recipe_lookup_remains_at_any_host_site /
//     test_hosts_add_no_tracker_predicate: greps of the retired script text; the
//     predicate half (gates.go) and the doctor recipe_id half are ported below.
//   - the declared default and enum of ledger_mode: internal/sync/mergeconfig_test.go:798.
package blackbox

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

func ledModePortRecipeDir() string {
	return filepath.Join(repoRoot, "catalog", "recipes", "tracker-flow")
}

func ledModePortRecipe(t *testing.T) *toml.Table {
	t.Helper()
	tbl, err := toml.Parse([]byte(ReadFile(t, filepath.Join(ledModePortRecipeDir(), "recipe.toml"))))
	if err != nil {
		t.Fatalf("parsing recipe.toml: %v", err)
	}
	config, ok := tbl.Table("config")
	if !ok {
		t.Fatal("recipe.toml has no [config] table")
	}
	return config
}

// Planning gate is CLI-served: the catalog ships no script, and docs no longer claim the residue.
func TestLedModePortPlanBuildGateShipsNoCatalogScript(t *testing.T) {
	script := filepath.Join(repoRoot, "catalog", "recipes", "plan-build-flow", "hooks", "plan-build-gate.sh")
	if _, err := os.Stat(script); !os.IsNotExist(err) {
		t.Fatalf("the CLI-served planning gate must ship no catalog script (stat err = %v)", err)
	}
	docs := ReadFile(t, filepath.Join(repoRoot, "docs", "capabilities.md"))
	for _, want := range []string{"plan-build", "work-start"} {
		if !strings.Contains(docs, want) {
			t.Errorf("docs/capabilities.md lacks %q", want)
		}
	}
	if stale := "resolves its config through the legacy literal"; strings.Contains(docs, stale) {
		t.Errorf("docs/capabilities.md still claims the closed residue %q", stale)
	}
}

// The doctor ledger check reads the witness-bound recipe_id via the single
// authoritative shared.ReadTrackerBinding reader (delegating to ledger.ReadBinding).
func TestLedModePortDoctorReadsTheWitnessBoundRecipeID(t *testing.T) {
	text := ReadFile(t, filepath.Join(repoRoot, "internal", "doctor", "checks_tracker.go"))
	if !strings.Contains(text, "shared.ReadTrackerBinding") {
		t.Error("internal/doctor/checks_tracker.go does not read the witness binding via shared.ReadTrackerBinding")
	}
}

// The ledger core is a provider-neutral Tracker domain port.
func TestLedModePortProductionGoLedgerHasNoProviderVocabulary(t *testing.T) {
	gate := filepath.Join(repoRoot, "catalog", "recipes", "worktree-flow", "gate")
	var production []string
	err := filepath.WalkDir(gate, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".go") && !strings.HasSuffix(d.Name(), "_test.go") {
			// vcs_probe.go is the read-only VCS host CLI adapter (gh/glab/bb), not the Tracker-domain core.
			if filepath.Base(path) == "vcs_probe.go" {
				return nil
			}
			production = append(production, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the gate sources: %v", err)
	}
	sort.Strings(production)
	if len(production) == 0 {
		t.Fatal("expected the production Go gate sources")
	}
	for _, path := range production {
		text := strings.ToLower(ReadFile(t, path))
		for _, token := range []string{"trello", "jira", "linear", "bitbucket", "gitlab", "github"} {
			if strings.Contains(text, token) {
				t.Errorf("%s promotes provider vocabulary %q into the Tracker-domain core", path, token)
			}
		}
	}
}

// The reconcile mapping is declarative adapter data and carries no policy.
func TestLedModePortReconcileMappingIsAdapterDataNotPolicy(t *testing.T) {
	mapping, ok := ledModePortRecipe(t).Table("reconcile")
	if !ok {
		t.Fatal("recipe.toml has no [config.reconcile] table")
	}
	keys := mapping.Keys()
	sort.Strings(keys)
	if got, want := strings.Join(keys, ","), "expectations,max_age_seconds,scope_field"; got != want {
		t.Errorf("the adapter mapping surface = %s, want exactly %s", got, want)
	}
	for _, policy := range []string{"ledger_mode", "gate_mode"} {
		if _, present := mapping.Get(policy); present {
			t.Errorf("Tracker-domain policy %q must stay out of the adapter mapping", policy)
		}
	}
	expectations, ok := mapping.Tables("expectations")
	if !ok {
		t.Fatal("[config.reconcile] has no expectations")
	}
	events := map[string]bool{}
	for _, entry := range expectations {
		event, _ := entry.String("event")
		events[event] = true
	}
	if len(events) != 3 || !events["delivery"] || !events["review"] || !events["merge"] {
		t.Errorf("expectation events = %v, want exactly delivery, review, merge", events)
	}
}

// The adapter boundary is stated in the recipe README, recipe.toml and the capabilities doc.
func TestLedModePortAdapterBoundaryIsDocumented(t *testing.T) {
	dir := ledModePortRecipeDir()
	readme := ReadFile(t, filepath.Join(dir, "README.md"))
	capabilities := ReadFile(t, filepath.Join(repoRoot, "docs", "capabilities.md"))
	for _, c := range []struct{ name, text, want string }{
		{"recipe README.md", readme, "Tracker-domain"},
		{"recipe README.md", readme, "adapter"},
		{"recipe.toml", ReadFile(t, filepath.Join(dir, "recipe.toml")), "adapter"},
		{"docs/capabilities.md", capabilities, "Tracker-domain port"},
		{"docs/capabilities.md", capabilities, "adapter"},
	} {
		if !strings.Contains(c.text, c.want) {
			t.Errorf("%s lacks %q", c.name, c.want)
		}
	}
}

// The guardian adds no Tracker predicate (acquisition/JSON bridge only).
func TestLedModePortGatesAddNoTrackerPredicate(t *testing.T) {
	text := ReadFile(t, filepath.Join(repoRoot, "internal", "gates", "gates.go"))
	for _, token := range []string{"is_valid_link", "RECOGNIZED", "card_id", "## Tracker"} {
		if strings.Contains(text, token) {
			t.Errorf("internal/gates/gates.go re-introduced a predicate token %q", token)
		}
	}
}

// The recipe registers ledger_mode with its help text.
func TestLedModePortRecipeRegistersLedgerModeHelpText(t *testing.T) {
	field, ok := ledModePortRecipe(t).Table("ledger_mode")
	if !ok {
		t.Fatal("recipe.toml [config] has no ledger_mode")
	}
	if help, _ := field.String("help_text"); strings.TrimSpace(help) == "" {
		t.Error("[config.ledger_mode] has no help_text")
	}
}
