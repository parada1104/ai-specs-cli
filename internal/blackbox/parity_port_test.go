package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// Python -> Go map for tests/test_parity_harness.py and
// tests/parity/test_harness_normalizations.py:
//
//	NormalizationTests (5)           -> TestParityNormalizations/n2_*, n1_*, n6_*
//	VendorAddCloneNormalizationTests -> TestParityNormalizations/n11_* (the legacy-traceback half retires
//	                                    with the Python vendor clone; n11_records_its_expiry is replaced by
//	                                    TestParityNormalizationRegistryIsJustified, a recapture is forbidden)
//	HarnessNormalizationTests (2)    -> TestParityNormalizations/staged_install_modes_*, doctor_gate_*
//	CorpusTests (3)                  -> TestParityCorpusShape
//	NegativeMutationTests (4)        -> TestParityNegativeControls (the identical-by-shim baseline retires
//	                                    with --self-test; the baseline is the zero-delta live run vs golden)
//	GoldenCorpusTests (11)           -> TestParityGoldenCorpus (3 file-reading cases kept; 8 mock.patch cases
//	                                    retire: see TestParityGateMode, TestParityNegativeControls and the
//	                                    corpus test, whose single live leg makes "only the Go leg runs live"
//	                                    structural)
//	GateModeTests (4)                -> TestParityGateMode (stub CLI observed through a real process)
//	GateBuildTests (3)               -> TestParityGateBuild (real build, real failure)
//	RunEntrypointTests (4)           -> deleted with run.py and --self-test; the build failing loudly is
//	                                    t.Fatal in parityGateBinary
//	S3GapCoverageTests (2)           -> TestParityS3GapCoverage
//	golden vs live, 35 x 2 modes     -> TestParityCorpusAgainstFrozenGoldens

func TestParityNormalizations(t *testing.T) {
	helpLegacy := "ai-specs — declarative per-project AI agent config\n" +
		"  hub [path] Interactive status + command menu (also bare " +
		"some injected\nmulti-line hub status output\n" +
		"\n  help Show this help\nRepo: x\n"
	helpGo := "ai-specs — declarative per-project AI agent config\n" +
		"  hub [path] Interactive status + command menu (also bare `ai-specs`;\n" +
		"               can rewrite ai-specs.toml and run commands)\n" +
		"  help Show this help\nRepo: x\n"

	t.Run("n2_help_cmdsubst_collapses_volatile_region", func(t *testing.T) {
		legacy := parityApply("stdout", helpLegacy, parityCtx{})
		goOut := parityApply("stdout", helpGo, parityCtx{})
		if legacy != goOut {
			t.Fatalf("collapsed legacy %q != collapsed go %q", legacy, goOut)
		}
		if !strings.Contains(legacy, "<HELP_CMD_SUBST>") {
			t.Fatalf("marker missing: %q", legacy)
		}
	})
	t.Run("n2_leaves_unanchored_text_unchanged", func(t *testing.T) {
		text := "regular output\nwithout the hub prefix\n"
		if got := parityApply("stdout", text, parityCtx{}); got != text {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("n1_temp_paths_replaced", func(t *testing.T) {
		ctx := parityCtx{projectRoot: "/tmp/parity-xyz/project", home: "/tmp/parity-xyz/home", scratch: "/tmp/parity-xyz"}
		text := "root=/tmp/parity-xyz/project home=/tmp/parity-xyz/home scratch=/tmp/parity-xyz " +
			"and a /private/var/folders/xx/x alias\nkeep: ai-specs.toml\n"
		want := "root=<TEMP> home=<TEMP> scratch=<TEMP> and a <TEMP> alias\nkeep: ai-specs.toml\n"
		if got := parityApply("stdout", text, ctx); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	})
	t.Run("n6_help_stderr_replaced_unconditionally", func(t *testing.T) {
		for _, text := range []string{"  ! GO_X_FALLBACK: blah\n", ""} {
			if got := parityApply("stderr", text, parityCtx{argv: []string{"help"}}); got != "<HELP_CMD_SUBST_STDERR>\n" {
				t.Fatalf("stderr %q -> %q", text, got)
			}
		}
	})
	t.Run("n6_other_verbs_and_no_argv_pass_through", func(t *testing.T) {
		text := "  ! GO_X_FALLBACK: blah\n"
		if got := parityApply("stderr", text, parityCtx{argv: []string{"doctor"}}); got != text {
			t.Fatalf("doctor: %q", got)
		}
		if got := parityApply("stderr", text, parityCtx{}); got != text {
			t.Fatalf("no argv: %q", got)
		}
	})

	cloneGo := "fatal: repository 'A' does not exist\n  ✗ exit status 128\n"
	cloneWant := "fatal: repository 'A' does not exist\n"
	t.Run("n11_add_dep_status_line_normalizes_to_fatal_line", func(t *testing.T) {
		if got := parityApply("stderr", cloneGo, parityCtx{argv: []string{"add-dep", "/x"}}); got != cloneWant {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("n11_skills_add_is_normalized_too", func(t *testing.T) {
		if got := parityApply("stderr", cloneGo, parityCtx{argv: []string{"skills", "add", "/x"}}); got != cloneWant {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("n11_other_verbs_are_not_touched", func(t *testing.T) {
		if got := parityApply("stderr", cloneGo, parityCtx{argv: []string{"doctor"}}); got != cloneGo {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("n11_different_fatal_lines_still_diverge", func(t *testing.T) {
		ctx := parityCtx{argv: []string{"add-dep", "/x"}}
		a := parityApply("stderr", cloneGo, ctx)
		b := parityApply("stderr", strings.ReplaceAll(cloneGo, "'A'", "'B'"), ctx)
		if a == b {
			t.Fatalf("different fatal lines normalized equal: %q", a)
		}
	})

	t.Run("staged_install_modes_do_not_follow_checkout_permissions", func(t *testing.T) {
		base := parityScratch(t)
		source := filepath.Join(base, "checkout")
		commands := filepath.Join(source, "bundled-commands")
		doc := filepath.Join(commands, "demo.md")
		launcher := filepath.Join(source, "bin", "ai-specs")
		WriteFile(t, doc, "# demo\n")
		WriteFile(t, launcher, "#!/bin/sh\n")
		parityChmod(t, commands, 0o700)
		parityChmod(t, doc, 0o600)
		parityChmod(t, launcher, 0o700)

		home := parityStageHome(t, source, filepath.Join(base, "scratch"))
		tree := paritySnapshot(t, home, parityCtx{})
		for rel, want := range map[string]parityEntry{
			"bundled-commands":         {kind: "dir", mode: "0o755"},
			"bundled-commands/demo.md": {kind: "file", mode: "0o644"},
			"bin/ai-specs":             {kind: "file", mode: "0o755"},
		} {
			if got := tree[rel]; got.kind != want.kind || got.mode != want.mode {
				t.Errorf("%s: got (%s, %s) want (%s, %s)", rel, got.kind, got.mode, want.kind, want.mode)
			}
		}
		if got := ReadFile(t, filepath.Join(home, "bundled-commands", "demo.md")); got != "# demo\n" {
			t.Errorf("staged content %q", got)
		}
		if info, err := os.Stat(doc); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("source doc mode changed: %v %v", info, err)
		}
	})

	t.Run("doctor_gate_normalizes_only_the_version_of_a_cached_binary", func(t *testing.T) {
		line := "  OK     worktree-gate    Go binary {v} at " +
			"<TEMP>/cache/bin/worktree-gate/{v}/darwin-arm64/worktree-gate; " +
			"selftest passed (cache <CACHE_KB> KiB)\n"
		adjacent := "  OK     another-check    Go binary 0.25.2 at <TEMP>/another-check\n"
		for _, version := range []string{"0.25.0", "0.25.2"} {
			got := parityApply("stdout", strings.ReplaceAll(line, "{v}", version)+adjacent, parityCtx{argv: []string{"doctor"}})
			if want := strings.ReplaceAll(line, "{v}", "<CLI_VERSION>") + adjacent; got != want {
				t.Errorf("version %s: got %q want %q", version, got, want)
			}
		}
		syncText := strings.ReplaceAll(line, "{v}", "0.25.2")
		if got := parityApply("stdout", syncText, parityCtx{argv: []string{"sync"}}); got != syncText {
			t.Errorf("sync verb must not be touched: %q", got)
		}
	})
}

func TestParityTreeSymlinkMode(t *testing.T) {
	delta := func(g, l parityEntry) []string {
		return parityTreeDelta(map[string]parityEntry{"CLAUDE.md": g}, map[string]parityEntry{"CLAUDE.md": l})
	}
	t.Run("symlink_mode_only_difference_is_not_a_delta", func(t *testing.T) {
		if d := delta(parityEntry{"symlink", "0o755", "AGENTS.md"}, parityEntry{"symlink", "0o777", "AGENTS.md"}); len(d) != 0 {
			t.Fatalf("unexpected deltas: %v", d)
		}
	})
	t.Run("symlink_target_difference_is_still_a_delta", func(t *testing.T) {
		if d := delta(parityEntry{"symlink", "0o755", "AGENTS.md"}, parityEntry{"symlink", "0o777", "OTHER.md"}); len(d) == 0 {
			t.Fatal("target change not reported")
		}
	})
	t.Run("file_mode_difference_is_still_a_delta", func(t *testing.T) {
		if d := delta(parityEntry{"file", "0o755", "abc"}, parityEntry{"file", "0o777", "abc"}); len(d) == 0 {
			t.Fatal("file mode change not reported")
		}
	})
}

func TestParityNormalizationRegistryIsJustified(t *testing.T) {
	seen := map[string]bool{}
	for _, n := range parityNorms {
		if seen[n.id] {
			t.Errorf("duplicate rule id %s", n.id)
		}
		seen[n.id] = true
		if strings.TrimSpace(n.justification) == "" || len(n.surfaces) == 0 || n.fn == nil {
			t.Errorf("rule %s lacks a justification, a surface or a function", n.id)
		}
	}
}

func TestParityCorpusShape(t *testing.T) {
	if len(parityCorpus) != 35 {
		t.Errorf("corpus has %d fixtures, want 35", len(parityCorpus))
	}
	names := map[string]bool{}
	for _, fx := range parityCorpus {
		if names[fx.name] {
			t.Errorf("duplicate fixture name %s", fx.name)
		}
		names[fx.name] = true
		if len(fx.steps) == 0 || fx.setup == nil {
			t.Errorf("%s: no steps or no setup", fx.name)
		}
		for _, step := range fx.steps {
			if len(step.argv) == 0 {
				t.Errorf("%s: a step has no argv", fx.name)
			}
		}
	}
}

func TestParityGoldenCorpus(t *testing.T) {
	dir := parityGoldensDir()
	t.Run("every_fixture_has_a_gate_absent_golden", func(t *testing.T) {
		for _, fx := range parityCorpus {
			if path := parityGoldenPath(dir, fx.name, parityGateAbsent); !parityFileExists(path) {
				t.Errorf("missing golden %s", path)
			}
		}
	})
	t.Run("gate_present_goldens_exist", func(t *testing.T) {
		gdir := filepath.Join(dir, parityGatePresent)
		if info, err := os.Stat(gdir); err != nil || !info.IsDir() {
			t.Fatalf("missing goldens dir %s", gdir)
		}
		if note := filepath.Join(gdir, "NOT_CAPTURED.txt"); parityFileExists(note) {
			if strings.TrimSpace(ReadFile(t, note)) == "" {
				t.Fatal("empty NOT_CAPTURED.txt")
			}
			return
		}
		for _, fx := range parityCorpus {
			if path := parityGoldenPath(dir, fx.name, parityGatePresent); !parityFileExists(path) {
				t.Errorf("missing golden %s", path)
			}
		}
	})
	t.Run("corpus_is_35_fixtures_in_two_modes", func(t *testing.T) {
		n := 0
		_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, _ error) error {
			if d != nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".json") {
				n++
			}
			return nil
		})
		if n != 70 {
			t.Errorf("%d golden files, want 70", n)
		}
	})
	t.Run("goldens_round_trip_to_step_results", func(t *testing.T) {
		fx := parityCorpus[0]
		raw, err := parityReadGoldenFile(dir, fx.name, parityGateAbsent)
		if err != nil {
			t.Fatal(err)
		}
		leg, err := parityLoadGolden(dir, fx.name, parityGateAbsent)
		if err != nil {
			t.Fatal(err)
		}
		if raw.Fixture != fx.name || raw.GateMode != parityGateAbsent || raw.LegacyLauncher == "" {
			t.Fatalf("golden header: %+v", raw)
		}
		if len(leg.steps) != len(raw.Steps) {
			t.Fatalf("%d steps vs %d raw", len(leg.steps), len(raw.Steps))
		}
		for i, step := range leg.steps {
			item := raw.Steps[i]
			if !reflect.DeepEqual(step.argv, item.Argv) || step.rc != item.Rc ||
				step.stdout != item.Stdout || step.stderr != item.Stderr {
				t.Errorf("step %d does not round trip", i)
			}
			if !reflect.DeepEqual(parityTreeToJSON(step.tree), item.Tree) {
				t.Errorf("step %d tree does not serialize back to the golden", i)
			}
			if !reflect.DeepEqual(step.tree, parityTreeFromJSON(item.Tree)) {
				t.Errorf("step %d tree does not round trip", i)
			}
		}
	})
	t.Run("missing_golden_fails_loudly_naming_the_fixture", func(t *testing.T) {
		fx := parityCorpus[0]
		_, err := parityLoadGolden(t.TempDir(), fx.name, parityGateAbsent)
		if err == nil || !strings.Contains(err.Error(), fx.name) {
			t.Fatalf("error %v does not name %s", err, fx.name)
		}
	})
	t.Run("mutated_golden_stdout_reports_a_delta", func(t *testing.T) {
		fx := parityCorpus[0]
		real, err := parityLoadGolden(dir, fx.name, parityGateAbsent)
		if err != nil {
			t.Fatal(err)
		}
		var raw map[string]any
		if err := json.Unmarshal([]byte(ReadFile(t, parityGoldenPath(dir, fx.name, parityGateAbsent))), &raw); err != nil {
			t.Fatal(err)
		}
		// Flip one byte of the first non-empty stdout (the negative control).
		flipped := false
		for _, s := range raw["steps"].([]any) {
			step := s.(map[string]any)
			if out := step["stdout"].(string); out != "" {
				last := "X"
				if strings.HasSuffix(out, "X") {
					last = "Y"
				}
				step["stdout"] = out[:len(out)-1] + last
				flipped = true
				break
			}
		}
		if !flipped {
			t.Fatal("no non-empty stdout to mutate")
		}
		data, _ := json.Marshal(raw)
		tmp := t.TempDir()
		WriteFile(t, parityGoldenPath(tmp, fx.name, parityGateAbsent), string(data))
		mutated, err := parityLoadGolden(tmp, fx.name, parityGateAbsent)
		if err != nil {
			t.Fatal(err)
		}
		deltas := parityDiff(real, mutated)
		if len(deltas) == 0 || !strings.Contains(strings.Join(deltas, "\n"), "stdout") {
			t.Fatalf("mutated golden not flagged: %v", deltas)
		}
	})
}

func parityFileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func TestParityGateMode(t *testing.T) {
	stub := filepath.Join(TempDir(t), "stub-cli")
	WriteFile(t, stub, "#!/bin/sh\nprintf '%s' \"${WORKTREE_GATE_BIN-unset}\"\n")
	parityChmod(t, stub, 0o755)
	fx := parityFixture{name: "stub", setup: paritySetupFresh, steps: []parityStep{parityRoot("probe")}}

	t.Run("run_leg_pins_worktree_gate_bin_when_provided", func(t *testing.T) {
		leg := parityRunLeg(t, stub, fx, parityScratch(t), "/gate/worktree-gate")
		if got := leg.steps[0].stdout; got != "/gate/worktree-gate" {
			t.Fatalf("WORKTREE_GATE_BIN = %q", got)
		}
	})
	t.Run("run_leg_omits_worktree_gate_bin_when_absent", func(t *testing.T) {
		leg := parityRunLeg(t, stub, fx, parityScratch(t), "")
		if got := leg.steps[0].stdout; got != "unset" {
			t.Fatalf("WORKTREE_GATE_BIN = %q, want unset", got)
		}
	})
	t.Run("the_mode_is_labelled_and_zero_delta_in_the_report", func(t *testing.T) {
		gate := parityGateBinary(t)
		failures, report := parityRunCorpus(t, parityGoldensDir(), binary, parityCorpus[:1], parityGatePresent, gate)
		if failures != 0 {
			t.Fatalf("fresh-init in gate-present has deltas:\n%s", report)
		}
		for _, want := range []string{"gate mode: gate-present", "[legacy-vs-go | gate-present]", "fixtures: 1, failing: 0"} {
			if !strings.Contains(report, want) {
				t.Errorf("report lacks %q:\n%s", want, report)
			}
		}
	})
}

func TestParityGateBuild(t *testing.T) {
	t.Run("returns_a_working_binary_on_success", func(t *testing.T) {
		gate := parityGateBinary(t)
		if info, err := os.Stat(gate); err != nil || info.Mode()&0o111 == 0 {
			t.Fatalf("gate binary not executable: %v %v", info, err)
		}
	})
	t.Run("loud_error_on_build_failure", func(t *testing.T) {
		err := parityBuildGate("./cmd/parity-no-such-package", filepath.Join(TempDir(t), "worktree-gate"))
		if err == nil || !strings.Contains(err.Error(), "worktree-gate build failed") {
			t.Fatalf("error %v", err)
		}
	})
}

func TestParityNegativeControls(t *testing.T) {
	fx := parityCorpus[0]
	goldens := parityGoldensDir()
	run := func(t *testing.T, mutate func(*parityLeg)) []string {
		t.Helper()
		deltas, _ := parityCompare(t, goldens, binary, fx, parityGateAbsent, "", mutate)
		return deltas
	}
	// A comparator that cannot report a delta is not a comparator: every control
	// first proves the unmutated live run is clean, then proves the mutation shows.
	if deltas := run(t, nil); len(deltas) != 0 {
		t.Fatalf("baseline %s has deltas: %v", fx.name, deltas)
	}
	cases := []struct {
		name   string
		mutate func(*parityLeg)
		want   string
	}{
		{"stdout", func(l *parityLeg) {
			for i := range l.steps {
				l.steps[i].stdout += "\nINJECTED STDOUT LINE\n"
			}
		}, "stdout"},
		{"tree", func(l *parityLeg) {
			sum := sha256.Sum256([]byte("injected"))
			l.steps[len(l.steps)-1].tree["injected.txt"] = parityEntry{"file", "0o644", hex.EncodeToString(sum[:])}
		}, "injected.txt"},
		{"rc", func(l *parityLeg) { l.steps[len(l.steps)-1].rc++ }, "exit code"},
		{"stderr", func(l *parityLeg) { l.steps[0].stderr += "INJECTED" }, "stderr"},
	}
	for _, c := range cases {
		deltas := run(t, c.mutate)
		if len(deltas) == 0 || !strings.Contains(strings.Join(deltas, "\n"), c.want) {
			t.Errorf("mutating %s was not flagged (%q): %v", c.name, c.want, deltas)
		}
	}
}

type parityGapCover struct {
	fixture string
	prefix  []string
}

type parityGap struct {
	covers     []parityGapCover
	recorded   []string
	equivalent []string
}

// parityGapRegistry maps every verb the U2 gap rule names to a corpus step or
// to a recorded reason; a silent gap is a failure.
var parityGapRegistry = map[string]parityGap{
	"hub": {covers: []parityGapCover{{"hub-surface", []string{"hub"}}, {"hub-surface", []string{"hub", "--help"}}}},
	"upgrade": {
		covers: []parityGapCover{{"upgrade-surface", []string{"upgrade", "--help"}}, {"upgrade-surface", []string{"upgrade", "--bogus"}}},
		equivalent: []string{
			"upgrade --dry-run refusal (dev-channel guard, exit 2 on both legs). Driver: legacy runs lib/upgrade.sh " +
				"and names that script in the message; Go runs its own binary and names it. Equivalent by decision: " +
				"same exit code, the path names the running program. Not compared by the corpus (no normalization of product output in the harness).",
		},
	},
	"skills": {covers: []parityGapCover{
		{"skills-surface", []string{"skills"}}, {"skills-surface", []string{"skills", "list"}}, {"skills-surface", []string{"skills", "remove"}}}},
	"add-dep": {covers: []parityGapCover{
		{"vendor-add-clone-failure", []string{"add-dep"}}, {"vendor-add-clone-failure", []string{"skills", "add"}}}},
	"configure-recipes": {
		covers: []parityGapCover{
			{"configure-recipes-surface", []string{"configure-recipes", "--help"}}, {"configure-recipes-surface", []string{"configure-recipes"}}},
		recorded: []string{
			"configure-recipes on an initialized project without a TTY, with rich/questionary not vendored (exit 3 on both legs). " +
				"Contract: section 7 requires a TTY and exit 3, with no FROZEN marker on the message; no section 2 row. " +
				"Evidence: legacy ensure_deps returns 3 silently before config_wizard.py prints the TTY line, so legacy stderr is empty; " +
				"Go checks the TTY first and prints 'configure-recipes requires an interactive TTY' on stderr. Registered, no product change.",
		},
	},
	"refresh-bundled": {recorded: []string{
		"standalone refresh-bundled is the no-op of compatibility decided by Robert (D26, U2b; contract line 258): 'sync is enough'. " +
			"Go prints the embedded provenance and changes nothing; legacy flattened the cache, restamped the lock, and exited 1 in an " +
			"uninitialized project where Go exits 0. Not comparable by design; the refresh that matters runs inside sync, covered by the sync fixtures.",
	}},
	"recipe remove":    {covers: []parityGapCover{{"recipe-remove-configure", []string{"recipe", "remove"}}}},
	"recipe configure": {covers: []parityGapCover{{"recipe-remove-configure", []string{"recipe", "configure"}}}},
}

func TestParityS3GapCoverage(t *testing.T) {
	gaps := []string{"hub", "upgrade", "skills", "add-dep", "configure-recipes", "refresh-bundled", "recipe remove", "recipe configure"}
	t.Run("every_s3_gap_is_registered", func(t *testing.T) {
		got := make([]string, 0, len(parityGapRegistry))
		for g := range parityGapRegistry {
			got = append(got, g)
		}
		want := append([]string{}, gaps...)
		sort.Strings(got)
		sort.Strings(want)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("registered %v want %v", got, want)
		}
	})
	fixtures := map[string]parityFixture{}
	for _, fx := range parityCorpus {
		fixtures[fx.name] = fx
	}
	for _, gap := range gaps {
		entry := parityGapRegistry[gap]
		t.Run("covered_or_recorded/"+gap, func(t *testing.T) {
			if len(entry.covers)+len(entry.recorded)+len(entry.equivalent) == 0 {
				t.Fatalf("%s: neither covered, equivalent nor recorded", gap)
			}
			for _, c := range entry.covers {
				fx, ok := fixtures[c.fixture]
				if !ok {
					t.Fatalf("%s: fixture %s missing", gap, c.fixture)
				}
				found := false
				for _, s := range fx.steps {
					if len(s.argv) >= len(c.prefix) && reflect.DeepEqual(s.argv[:len(c.prefix)], c.prefix) {
						found = true
					}
				}
				if !found {
					t.Errorf("%s: %s has no step %v", gap, c.fixture, c.prefix)
				}
			}
			for _, r := range append(append([]string{}, entry.recorded...), entry.equivalent...) {
				if strings.TrimSpace(r) == "" {
					t.Errorf("%s: empty recorded reason", gap)
				}
			}
		})
	}
}

func parityHashDir(t *testing.T, dir string) string {
	t.Helper()
	h := sha256.New()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		h.Write([]byte(path))
		h.Write(data)
		return err
	})
	if err != nil {
		t.Fatalf("hashing %s: %v", dir, err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func TestParityCorpusAgainstFrozenGoldens(t *testing.T) {
	goldens := parityGoldensDir()
	before := parityHashDir(t, goldens)
	gate := parityGateBinary(t)
	start := time.Now()
	compared := 0
	t.Run("compare", func(t *testing.T) {
		for _, mode := range []string{parityGateAbsent, parityGatePresent} {
			gateBin := ""
			if mode == parityGatePresent {
				gateBin = gate
			}
			for _, fx := range parityCorpus {
				mode, gateBin, fx := mode, gateBin, fx
				compared++
				t.Run(mode+"/"+fx.name, func(t *testing.T) {
					t.Parallel()
					deltas, note := parityCompare(t, goldens, binary, fx, mode, gateBin, nil)
					if len(deltas) > 0 {
						t.Errorf("[%s] %s: %d delta(s):\n%s", note, fx.name, len(deltas), strings.Join(deltas, "\n"))
					}
				})
			}
		}
	})
	if after := parityHashDir(t, goldens); after != before {
		t.Errorf("the goldens changed during the run; they are frozen")
	}
	t.Logf("compared %d fixture x mode pairs (%d fixtures x 2 modes) in %s", compared, len(parityCorpus), time.Since(start).Round(time.Second))
}
