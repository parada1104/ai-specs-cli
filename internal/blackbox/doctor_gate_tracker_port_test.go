// Ported from tests/test_doctor_worktree_gate.py and tests/test_doctor_tracker_card.py:
// the doctor rows for the worktree gate and the tracker ledger, driven through the
// real CLI against a stub installed CLI that prints a canned verdict.
package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

var docGTLine = regexp.MustCompile(`^\s*(OK|INFO|WARN|ERROR)\s+(\S+)\s+(.*)$`)

type docGTCheck struct{ Sev, Body string }

// docGTChecks returns the rendered (severity, message+guidance) rows of one check name.
func docGTChecks(stdout, name string) []docGTCheck {
	var found []docGTCheck
	for _, line := range strings.Split(stdout, "\n") {
		if m := docGTLine.FindStringSubmatch(line); m != nil && m[2] == name {
			found = append(found, docGTCheck{m[1], m[3]})
		}
	}
	return found
}

// docGTProject writes a project whose bundled cache is pre-seeded, so only the
// check under test can drive the exit code (1 iff any ERROR).
func docGTProject(t *testing.T, home, manifest string) string {
	t.Helper()
	root := filepath.Join(TempDir(t), "prj")
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'fixture'\n\n[agents]\nenabled = []\n\n"+manifest)
	WriteFile(t, filepath.Join(root, "AGENTS.md"), "# agents\n")
	bundled := filepath.Join(CacheProjectDir(t, root, home), ".bundled")
	for _, skill := range []string{"context-precedence", "harness-lifecycle", "harness-migrate", "harness-recipes", "harness-skills-deps", "session-bootstrap", "skill-creator", "skill-sync"} {
		mustMkdir(t, filepath.Join(bundled, "skills", skill))
	}
	for _, command := range []string{"rules-audit", "skills-as-rules"} {
		WriteFile(t, filepath.Join(bundled, "commands", command+".md"), "# bundled\n")
	}
	return root
}

func docGTGitInit(t *testing.T, root string) {
	t.Helper()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
}

func docGTStageCLI(t *testing.T, home, script string) string {
	t.Helper()
	path := filepath.Join(home, "dist", "ai-specs")
	mustMkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("writing CLI stub: %v", err)
	}
	return path
}

// docGTLedgerStub is an installed CLI that serves the selftest and prints stdout for --ledger.
func docGTLedgerStub(t *testing.T, home, ledgerStdout string) {
	t.Helper()
	docGTStageCLI(t, home, "#!/bin/sh\n"+
		"[ \"$1\" = worktree-gate ] || exit 2\n"+
		"if [ \"$2\" = --selftest ]; then echo ok; exit 0; fi\n"+
		"[ \"$2\" = --ledger ] || exit 2\n"+
		"cat <<'JSON'\n"+ledgerStdout+"\nJSON\nexit 0\n")
}

func docGTVerdict(t *testing.T, severity, reason, message string) string {
	t.Helper()
	payload := map[string]any{
		"capability": "tracker", "active": severity == "OK", "checkpoint": "work-start",
		"mode": "warn", "decision": "allow", "reason": reason,
		"identity": map[string]any{"common_dir": "", "branch": "", "change": nil, "key": ""},
		"item":     nil, "conflict": nil, "prompt": nil,
		"doctor": map[string]any{"severity": severity, "name": "tracker-ledger", "message": message},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func docGTWitness(t *testing.T, root string, payload map[string]any) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	WriteFile(t, filepath.Join(root, ".git", "ai-specs", "ledger", "witness.json"), string(raw))
}

// docGTSnapshot maps every path under root to its kind and content hash or link target.
func docGTSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			snap[rel] = "symlink " + target
			return err
		case d.IsDir():
			snap[rel] = "dir"
		default:
			raw, err := os.ReadFile(path)
			sum := sha256.Sum256(raw)
			snap[rel] = "file " + hex.EncodeToString(sum[:])
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return snap
}

func docGTWantRows(t *testing.T, got, want []docGTCheck) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %+v, want %+v", got, want)
	}
}

// --- worktree-gate -----------------------------------------------------------

const docGTGateManifest = "[recipes.worktree-flow]\nenabled = true\n"

const docGTGateStub = "#!/bin/sh\n" +
	"if [ \"$1\" = \"worktree-gate\" ] && [ \"$2\" = \"--selftest\" ]; then\n  echo ok\n  exit 0\nfi\nexit 1\n"

// A launcher stamped gate_impl=bash is the retired implementation even when the
// manifest says auto; the stamp comes from a file, not from config.
func TestDocGTWorktreeGateStampedBashIsRetiredError(t *testing.T) {
	home := IsolatedHome(t, false)
	root := docGTProject(t, home, docGTGateManifest+"[recipes.worktree-flow.config]\ngate_impl = 'auto'\n")
	WriteFile(t, filepath.Join(root, "ai-specs", "recipes", "worktree-flow", "hooks", "worktree-gate.sh"),
		"stamped_gate_impl=\"bash\"\nstamped_gate_version=\"9.9.9\"\n")

	result := RunWith(t, root, Options{Home: home}, "doctor")

	docGTWantRows(t, docGTChecks(result.Stdout, "worktree-gate"), []docGTCheck{{"ERROR",
		"gate_impl=bash is retired; set auto or go, then ai-specs sync  " +
			"(doctor is read-only; set gate_impl to auto or go, then run ai-specs sync)"}})
	if result.Code != 1 {
		t.Errorf("exit = %d, want 1 (an ERROR was rendered)\n%s", result.Code, result.Output())
	}
}

// The leftover INFO carries the rm hint, is the only INFO, and is not called stale.
func TestDocGTWorktreeGateLeftoverLegacyInfoWithRmHint(t *testing.T) {
	home := IsolatedHome(t, false)
	root := docGTProject(t, home, docGTGateManifest+"[recipes.worktree-flow.config]\ngate_impl = 'auto'\n")
	WriteFile(t, filepath.Join(root, "ai-specs", "recipes", "worktree-flow", "hooks", "worktree-gate-legacy.sh"), "inert leftover\n")
	cli := docGTStageCLI(t, home, docGTGateStub)

	result := RunWith(t, root, Options{Home: home}, "doctor")

	docGTWantRows(t, docGTChecks(result.Stdout, "worktree-gate"), []docGTCheck{
		{"INFO", "leftover worktree-gate-legacy.sh is inert and is not a governed asset  " +
			"(rm ai-specs/recipes/worktree-flow/hooks/worktree-gate-legacy.sh)"},
		{"OK", "CLI at " + cli + " serves worktree-gate; selftest passed"},
	})
	if result.Code != 0 {
		t.Errorf("exit = %d, want 0 (INFO never fails)\n%s", result.Code, result.Output())
	}
}

// The unit tests exercise the missing CLI under the default gate_impl; this pins
// the explicit gate_impl=go configuration through the real verb.
func TestDocGTWorktreeGateGoWithoutBinaryFailsOpen(t *testing.T) {
	home := IsolatedHome(t, false)
	root := docGTProject(t, home, docGTGateManifest+"[recipes.worktree-flow.config]\ngate_impl = 'go'\n")

	result := RunWith(t, root, Options{Home: home}, "doctor")

	docGTWantRows(t, docGTChecks(result.Stdout, "worktree-gate"), []docGTCheck{{"ERROR",
		"ai-specs CLI is missing or not executable at " + filepath.Join(home, "dist", "ai-specs") +
			"; the gate is failing open  (reinstall ai-specs via install.sh)"}})
	if result.Code != 1 {
		t.Errorf("exit = %d, want 1\n%s", result.Code, result.Output())
	}
}

// --- tracker-ledger ----------------------------------------------------------

const docGTTrelloManifest = "[recipes.tracker-flow]\nenabled = %s\n" +
	"[recipes.tracker-flow.config]\nboard_id = \"69ec097f13e2d38ecd89a557\"\n"

func docGTTrello(enabled string) string {
	return strings.Replace(docGTTrelloManifest, "%s", enabled, 1)
}

// docGTFixtureProject enables a custom tracker recipe with the legacy recipe disabled,
// in a git repository, so only the witness can name the recipe.
func docGTFixtureProject(t *testing.T, home, extra string) string {
	t.Helper()
	root := docGTProject(t, home, docGTTrello("false")+"[recipes.fixture-tracker]\nenabled = true\n"+extra)
	docGTGitInit(t, root)
	return root
}

func docGTBoundFixtureWitness(t *testing.T, root string) {
	t.Helper()
	docGTWitness(t, root, map[string]any{
		"v": 1, "capability": "tracker", "state": "bound",
		"recipe_id": "fixture-tracker", "candidates": []any{},
	})
}

const docGTUnhosted = "work-start is unhosted: enable plan-build-flow to grade that checkpoint"

func docGTBodies(rows []docGTCheck, unhosted bool) (kept []docGTCheck) {
	for _, row := range rows {
		if strings.Contains(row.Body, "work-start is unhosted") == unhosted {
			kept = append(kept, row)
		}
	}
	return kept
}

// Doctor renders the Go finding under the check name with the A10 severities, and
// the frozen exit rule holds: INFO and WARN never fail, an ERROR does.
func TestDocGTTrackerLedgerRendersTheGoFinding(t *testing.T) {
	for _, tc := range []struct {
		name        string
		declaration bool
		disabled    bool
		severity    string
		reason      string
		message     string
		contains    []string
		wantCode    int
	}{
		{name: "bound healthy", severity: "OK"},
		{name: "unbound INFO with guidance", severity: "INFO", reason: "unbound",
			message:  "no tracker recipe bound; enable one or ignore",
			contains: []string{"no tracker recipe bound", "enable one tracker recipe or ignore"}},
		{name: "missing witness WARN", severity: "WARN", reason: "witness-missing",
			message: "witness missing; run ai-specs sync", contains: []string{"ai-specs sync"}},
		{name: "ambiguous WARN with binding guidance", severity: "WARN", reason: "ambiguous",
			message: "ambiguous tracker binding", contains: []string{`[[bindings]] capability="tracker"`}},
		{name: "declared not bound WARN", declaration: true, disabled: true, severity: "WARN",
			reason:  "declared-not-bound",
			message: "tracking is declared but no tracker recipe is bound", contains: []string{"remove the tracking declaration"}},
		{name: "conflict WARN", severity: "WARN", reason: "conflict",
			message: "conflict recorded; adjudicate at the next checkpoint", contains: []string{"adjudicate"}},
		{name: "infra ERROR", severity: "ERROR", reason: "store-corrupt",
			message: "ledger store unreadable; run ai-specs sync", wantCode: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := IsolatedHome(t, false)
			enabled := "true"
			if tc.disabled {
				enabled = "false"
			}
			root := docGTProject(t, home, docGTTrello(enabled))
			if tc.declaration {
				WriteFile(t, filepath.Join(root, "openspec", "config.yaml"), "tracking: trello\n")
			}
			docGTLedgerStub(t, home, docGTVerdict(t, tc.severity, tc.reason, tc.message))

			result := RunWith(t, root, Options{Home: home}, "doctor")

			rows := docGTChecks(result.Stdout, "tracker-ledger")
			if len(rows) != 1 {
				t.Fatalf("rows = %+v, want exactly one\n%s", rows, result.Output())
			}
			if rows[0].Sev != tc.severity {
				t.Errorf("severity = %s, want %s", rows[0].Sev, tc.severity)
			}
			for _, want := range tc.contains {
				if !strings.Contains(rows[0].Body, want) {
					t.Errorf("body %q lacks %q", rows[0].Body, want)
				}
			}
			if result.Code != tc.wantCode {
				t.Errorf("exit = %d, want %d\n%s", result.Code, tc.wantCode, result.Output())
			}
		})
	}
}

// A disabled recipe with no declaration and no witness leaves the ledger out of play.
func TestDocGTTrackerLedgerIrrelevantProjectIsSilent(t *testing.T) {
	home := IsolatedHome(t, false)
	root := docGTProject(t, home, docGTTrello("false"))
	docGTLedgerStub(t, home, docGTVerdict(t, "OK", "", ""))

	result := RunWith(t, root, Options{Home: home}, "doctor")

	docGTWantRows(t, docGTChecks(result.Stdout, "tracker-ledger"), nil)
	if result.Code != 0 {
		t.Errorf("exit = %d, want 0\n%s", result.Code, result.Output())
	}
}

// A bound witness keeps the ledger visible even with the recipe disabled: the Go
// finding plus the unhosted work-start INFO.
func TestDocGTTrackerLedgerWitnessKeepsItVisible(t *testing.T) {
	home := IsolatedHome(t, false)
	root := docGTProject(t, home, docGTTrello("false"))
	docGTGitInit(t, root)
	docGTWitness(t, root, map[string]any{"v": 1, "capability": "tracker", "state": "bound", "recipe_id": "tracker-flow"})
	docGTLedgerStub(t, home, docGTVerdict(t, "OK", "", ""))

	result := RunWith(t, root, Options{Home: home}, "doctor")

	rows := docGTChecks(result.Stdout, "tracker-ledger")
	if got := len(docGTBodies(rows, false)); got != 1 || docGTBodies(rows, false)[0].Sev != "OK" {
		t.Errorf("want one OK finding, rows = %+v", rows)
	}
	docGTWantRows(t, docGTBodies(rows, true), []docGTCheck{{"INFO",
		docGTUnhosted + "  (enable the plan-build-flow recipe, or grade work-start with an explicit --write)"}})
	if result.Code != 0 {
		t.Errorf("exit = %d, want 0\n%s", result.Code, result.Output())
	}
}

// With the witness bound to a custom recipe and the legacy recipe disabled, the
// ledger stays in play and the finding is rendered once next to one unhosted INFO.
func TestDocGTTrackerLedgerResolvesTheRecipeIDFromTheWitness(t *testing.T) {
	home := IsolatedHome(t, false)
	root := docGTFixtureProject(t, home, "")
	docGTBoundFixtureWitness(t, root)
	docGTLedgerStub(t, home, docGTVerdict(t, "OK", "", ""))

	result := RunWith(t, root, Options{Home: home}, "doctor")

	rows := docGTChecks(result.Stdout, "tracker-ledger")
	if findings := docGTBodies(rows, false); len(findings) != 1 || findings[0].Sev != "OK" {
		t.Errorf("want exactly one OK finding, rows = %+v", rows)
	}
	if got := len(docGTBodies(rows, true)); got != 1 {
		t.Errorf("want exactly one unhosted INFO, rows = %+v", rows)
	}
	if result.Code != 0 {
		t.Errorf("exit = %d, want 0\n%s", result.Code, result.Output())
	}
}

// Without a witness the legacy recipe id is the relevance fallback; it is disabled
// here, so nothing renders. This also shows that the "no unhosted INFO without a
// bound witness" Python case never reached the ledger (see the case map).
func TestDocGTTrackerLedgerFallsBackToTheLegacyRecipeID(t *testing.T) {
	home := IsolatedHome(t, false)
	root := docGTFixtureProject(t, home, "")
	docGTLedgerStub(t, home, docGTVerdict(t, "OK", "", ""))

	result := RunWith(t, root, Options{Home: home}, "doctor")

	docGTWantRows(t, docGTChecks(result.Stdout, "tracker-ledger"), nil)
	if result.Code != 0 {
		t.Errorf("exit = %d, want 0\n%s", result.Code, result.Output())
	}
}

// plan-build-flow hosts work-start, so enabling it removes the unhosted INFO.
func TestDocGTTrackerLedgerNoUnhostedInfoWhenPlanBuildFlowIsEnabled(t *testing.T) {
	home := IsolatedHome(t, false)
	root := docGTFixtureProject(t, home, "[recipes.plan-build-flow]\nenabled = true\n")
	docGTBoundFixtureWitness(t, root)
	docGTLedgerStub(t, home, docGTVerdict(t, "OK", "", ""))

	result := RunWith(t, root, Options{Home: home}, "doctor")

	rows := docGTChecks(result.Stdout, "tracker-ledger")
	if got := docGTBodies(rows, true); len(got) != 0 {
		t.Errorf("unhosted INFO rendered with plan-build-flow enabled: %+v", got)
	}
	if findings := docGTBodies(rows, false); len(findings) != 1 || findings[0].Sev != "OK" {
		t.Errorf("want exactly one OK finding, rows = %+v", rows)
	}
	if result.Code != 0 {
		t.Errorf("exit = %d, want 0\n%s", result.Code, result.Output())
	}
}

// Doctor is a consumer: it issues no write, bound witness or not.
func TestDocGTTrackerLedgerDoctorIssuesNoWrites(t *testing.T) {
	t.Run("bound witness", func(t *testing.T) {
		home := IsolatedHome(t, false)
		root := docGTFixtureProject(t, home, "")
		docGTBoundFixtureWitness(t, root)
		docGTLedgerStub(t, home, docGTVerdict(t, "OK", "", ""))
		before := docGTSnapshot(t, root)

		RunWith(t, root, Options{Home: home}, "doctor")

		if after := docGTSnapshot(t, root); !reflect.DeepEqual(before, after) {
			t.Errorf("doctor changed the project tree:\nbefore %v\nafter  %v", before, after)
		}
	})
	t.Run("change without a card", func(t *testing.T) {
		home := IsolatedHome(t, false)
		root := docGTProject(t, home, docGTTrello("true"))
		WriteFile(t, filepath.Join(root, "openspec", "changes", "no-card", "proposal.md"), "# p\n")
		docGTLedgerStub(t, home, docGTVerdict(t, "WARN", "witness-missing", "witness missing; run ai-specs sync"))
		before := docGTSnapshot(t, root)

		RunWith(t, root, Options{Home: home}, "doctor")

		if after := docGTSnapshot(t, root); !reflect.DeepEqual(before, after) {
			t.Errorf("doctor changed the project tree:\nbefore %v\nafter  %v", before, after)
		}
	})
}

// A legacy `## Tracker` section never changes the verdict: doctor stopped grading it.
func TestDocGTTrackerLedgerLegacyLinkSectionIsNotGraded(t *testing.T) {
	home := IsolatedHome(t, false)
	root := docGTProject(t, home, docGTTrello("true"))
	for slug, body := range map[string]string{
		"bad":  "# proposal\n",
		"good": "## Tracker\n\n- **card_id**: `6a622e6ad8dd4cefb8c09b81`\n",
	} {
		WriteFile(t, filepath.Join(root, "openspec", "changes", slug, "proposal.md"), body)
	}
	docGTLedgerStub(t, home, docGTVerdict(t, "WARN", "witness-missing", "witness missing; run ai-specs sync"))

	result := RunWith(t, root, Options{Home: home}, "doctor")

	rows := docGTChecks(result.Stdout, "tracker-ledger")
	if len(rows) != 1 {
		t.Fatalf("rows = %+v, want exactly one", rows)
	}
	for _, banned := range []string{"## Tracker", "link section"} {
		if strings.Contains(rows[0].Body, banned) {
			t.Errorf("row body mentions %q: %q", banned, rows[0].Body)
		}
	}
	if result.Code != 0 {
		t.Errorf("exit = %d, want 0\n%s", result.Code, result.Output())
	}
}

// D15: the runtime brief sources never grow a static `tracker-ledger` dormancy line.
func TestDocGTRuntimeBriefSourcesAddNoDormancyLine(t *testing.T) {
	sources := []string{filepath.Join(repoRoot, "internal", "sync", "agentsrender.go")}
	err := filepath.WalkDir(filepath.Join(repoRoot, "catalog", "recipes"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == "recipe.toml" {
			sources = append(sources, path)
		}
		return err
	})
	if err != nil {
		t.Fatalf("walking catalog recipes: %v", err)
	}
	if len(sources) < 2 {
		t.Fatalf("found no recipe.toml under catalog/recipes: the scan would be vacuous")
	}
	if agents := filepath.Join(repoRoot, "AGENTS.md"); fileExists(agents) {
		sources = append(sources, agents)
	}
	for _, path := range sources {
		if strings.Contains(ReadFile(t, path), "tracker-ledger") {
			t.Errorf("%s mentions tracker-ledger", path)
		}
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// S3: the manifest enables the tracker while the witness records unbound (the
// 2026-12-03 incident bytes): doctor warns, with sync guidance, instead of relaying the
// gate's INFO "no tracker recipe bound". Exit stays 0: a WARN never fails.
func TestDocGTTrackerLedgerWarnsOnUnboundWitnessWithEnabledRecipe(t *testing.T) {
	home := IsolatedHome(t, false)
	root := docGTProject(t, home, docGTTrello("true"))
	docGTGitInit(t, root)
	docGTWitness(t, root, map[string]any{"v": 1, "capability": "tracker", "state": "unbound",
		"recipe_id": "", "candidates": []string{}, "written_at": "2026-12-03T05:30:15Z"})
	docGTLedgerStub(t, home, docGTVerdict(t, "INFO", "unbound", "no tracker recipe bound; enable one or ignore"))

	result := RunWith(t, root, Options{Home: home}, "doctor")

	docGTWantRows(t, docGTChecks(result.Stdout, "tracker-ledger"), []docGTCheck{{"WARN",
		"manifest enables tracker-flow but the tracker witness records unbound, so the ledger records nothing  (run ai-specs sync)"}})
	if result.Code != 0 {
		t.Errorf("exit = %d, want 0\n%s", result.Code, result.Output())
	}
}
