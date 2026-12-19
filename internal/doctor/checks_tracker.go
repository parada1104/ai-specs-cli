package doctor

// Native port of doctor._check_tracker_ledger and its acquisition helpers
// (ledger_bridge witness read and the literal recipe fallback). Read-only:
// subprocesses are git probes and the installed CLI's --ledger verdict query.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/worktree-gate/shared"
)

// legacyTrackerRecipeID mirrors ledger_bridge.LEGACY_RECIPE_ID.
const legacyTrackerRecipeID = "tracker-flow"

// trackerCommonDir mirrors doctor._tracker_common_dir (and
// ledger_bridge._git_common_dir): the owning repo's Git common dir, or "" when
// it cannot be resolved.
func trackerCommonDir(root string) string {
	out, code, ok := runGitCapture(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if !ok || code != 0 {
		return ""
	}
	raw := strings.TrimSpace(out)
	if raw == "" {
		return ""
	}
	candidate := raw
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(root, candidate)
	}
	return resolvePy(candidate)
}

// trackerWitnessPath mirrors doctor._tracker_witness_path.
func trackerWitnessPath(common string) string {
	if common == "" {
		return ""
	}
	return filepath.Join(common, "ai-specs", "ledger", "witness.json")
}

// trackerDeclared mirrors doctor._tracker_declared: a config read, not a grade. The
// declaration lives where the mode keeps it: the manifest's [tracking] table in odd,
// openspec/config.yaml otherwise.
func trackerDeclared(root string) bool {
	if planbuild.ResolveRepo(root) == planbuild.ModeOdd {
		return planbuild.ManifestTrackingDeclared(root)
	}
	for _, name := range []string{"config.yaml", "config.yml"} {
		candidate := filepath.Join(root, "openspec", name)
		if !isFile(candidate) {
			continue
		}
		raw, err := os.ReadFile(candidate)
		if err != nil {
			continue
		}
		for _, line := range pySplitLines(string(raw)) {
			if strings.HasPrefix(strings.TrimLeftFunc(line, unicode.IsSpace), "tracking:") {
				return true
			}
		}
	}
	return false
}

// trackerRecipeID reads the witness-bound recipe id via the single authoritative
// ledger.ReadBinding reader (through shared.ReadTrackerBinding), falling back to
// legacyTrackerRecipeID when the witness is missing, corrupt, wrong-version,
// wrong-capability, or id-less.
func trackerRecipeID(root string) string {
	common := trackerCommonDir(root)
	if common == "" {
		return legacyTrackerRecipeID
	}
	if bound := strings.TrimSpace(shared.ReadTrackerBinding(common).RecipeID); bound != "" {
		return bound
	}
	return legacyTrackerRecipeID
}

// trackerRecipeEnabled mirrors doctor._tracker_recipe_enabled.
func (d *Doctor) trackerRecipeEnabled(recipeID string) bool {
	if recipeID == "" {
		return false
	}
	data := d.manifestData()
	if data == nil {
		return false
	}
	recipes, ok := data.Table("recipes")
	if !ok || recipes == nil {
		return false
	}
	entry, ok := recipes.Table(recipeID)
	if !ok || entry == nil {
		return false
	}
	enabled, isBool := entry.Bool("enabled")
	return isBool && enabled
}

// trackerWitnessState reads the validated tracker witness state via
// shared.ReadTrackerBinding (validating v==1 and capability=="tracker").
// Returns "" when the witness is missing, corrupt, or invalid.
func trackerWitnessState(root string) string {
	common := trackerCommonDir(root)
	if common == "" {
		return ""
	}
	binding := shared.ReadTrackerBinding(common)
	if binding.Reason == "witness-missing" {
		return ""
	}
	return binding.State
}

// trackerLedgerInPlay determines ledger relevance; unlike the Python original
// doctor._tracker_ledger_in_play, the unbound-witness rule intentionally excludes
// witnesses recording that no tracker is configured. It reads configuration and
// any existing witness and never grades a link section.
func (d *Doctor) trackerLedgerInPlay() bool {
	recipeID := trackerRecipeID(d.Root)
	if recipeID != "" && d.trackerRecipeEnabled(recipeID) {
		return true
	}
	if trackerDeclared(d.Root) {
		return true
	}
	witness := trackerWitnessPath(trackerCommonDir(d.Root))
	if witness == "" || !isFile(witness) {
		return false
	}
	// `sync` writes a witness even when no tracker exists; an "unbound" one
	// records exactly that, so there is nothing for the ledger to grade.
	return trackerWitnessState(d.Root) != "unbound"
}

// trackerLedgerGuidance mirrors doctor._tracker_ledger_guidance: a
// presentation-only action hint keyed off the Go reason.
func trackerLedgerGuidance(reason string, severity Severity) string {
	if severity == ERROR {
		return "run ai-specs sync"
	}
	switch reason {
	case "witness-missing":
		return "ai-specs sync"
	case "ambiguous":
		return `add [[bindings]] capability="tracker"`
	case "declared-not-bound":
		return "enable the provider recipe or remove the tracking declaration"
	case "conflict":
		return "adjudicate at the next checkpoint"
	case "unbound":
		return "enable one tracker recipe or ignore"
	}
	return ""
}

// trackerLedgerCLI is the installed CLI used for the worktree-gate ledger
// verdict, or empty when that executable is unavailable.
func (d *Doctor) trackerLedgerCLI() string {
	binary := installedCLIPath(d.Home)
	if !isExecutable(binary) {
		return ""
	}
	return binary
}

// --- the check ---------------------------------------------------------------

// ledgerSeverity mirrors Severity(str(finding.get("severity") or "OK")) with
// the ValueError fallback to ERROR.
func ledgerSeverity(value any) Severity {
	var text string
	switch x := value.(type) {
	case nil:
		text = "OK"
	case string:
		if x == "" {
			text = "OK"
		} else {
			text = x
		}
	case bool:
		if !x {
			text = "OK"
		} else {
			text = pyStrValue(x)
		}
	default:
		text = pyStrValue(value)
	}
	switch text {
	case "OK":
		return OK
	case "INFO":
		return INFO
	case "WARN":
		return WARN
	case "ERROR":
		return ERROR
	}
	return ERROR
}

// ledgerText mirrors str(value or "") for the finding message / payload reason.
func ledgerText(value any) string {
	switch x := value.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if !x {
			return ""
		}
		return pyStrValue(x)
	default:
		return pyStrValue(value)
	}
}

// runTrackerLedger invokes the installed CLI's non-blocking warn verdict and
// returns the `doctor` finding. ok is false when stdout was not the expected
// machine-readable object (the legacy exception / non-dict branch).
func runTrackerLedger(binary, root string) (finding map[string]any, reason string, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "worktree-gate",
		"--ledger", "--checkpoint", "work-start", "--ledger-mode", "warn",
		"--project-root", root)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = io.Discard
	_ = cmd.Run() // the legacy parses stdout regardless of the exit code
	if ctx.Err() != nil {
		return nil, "", false
	}
	var payload map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		return nil, "", false
	}
	if payload == nil {
		return nil, "", false
	}
	finding, isMap := payload["doctor"].(map[string]any)
	if !isMap {
		return nil, "", false
	}
	return finding, ledgerText(payload["reason"]), true
}

// checkTrackerLedger is doctor._check_tracker_ledger.
func (d *Doctor) checkTrackerLedger() {
	if !d.trackerLedgerInPlay() {
		return
	}
	if trackerWitnessState(d.Root) == "bound" && !d.trackerRecipeEnabled("plan-build-flow") {
		// L5: work-start stays hosted by plan-build-flow. Where that recipe is
		// not enabled the checkpoint is unhosted while the other four keep
		// grading; doctor reports the limitation and issues no write.
		d.add(INFO, "tracker-ledger",
			"work-start is unhosted: enable plan-build-flow to grade that checkpoint",
			"enable the plan-build-flow recipe, or grade work-start with an explicit --write")
	}
	if trackerWitnessState(d.Root) == "unbound" {
		// In play with an unbound witness means the manifest declares a tracker (the
		// witness rule above excludes unbound): the ledger records nothing. That is an
		// outage, not the gate's INFO "no tracker bound", so it is a WARN.
		subject := "manifest declares a tracker"
		if recipeID := trackerRecipeID(d.Root); d.trackerRecipeEnabled(recipeID) {
			subject = "manifest enables " + recipeID
		}
		d.add(WARN, "tracker-ledger",
			subject+" but the tracker witness records unbound, so the ledger records nothing",
			"run ai-specs sync")
		return
	}
	binary := d.trackerLedgerCLI()
	if binary == "" {
		d.add(ERROR, "tracker-ledger",
			"ai-specs CLI is missing or not executable; the tracker ledger is failing open",
			"reinstall ai-specs via install.sh")
		return
	}
	finding, reason, ok := runTrackerLedger(binary, d.Root)
	if !ok {
		d.add(ERROR, "tracker-ledger",
			"tracker ledger verdict was not machine-readable; failing open",
			"run ai-specs upgrade")
		return
	}
	severity := ledgerSeverity(finding["severity"])
	message := ledgerText(finding["message"])
	if message == "" {
		message = "tracker-ledger: " + reason
	}
	d.add(severity, "tracker-ledger", message, trackerLedgerGuidance(reason, severity))
	d.checkTrackerCoverageHealth(binary)
}

type doctorCoverageReport struct {
	Stale []struct {
		Branch string `json:"branch"`
	} `json:"stale"`
	Ceiling         bool     `json:"ceiling"`
	EmptyState      []string `json:"empty_state"`
	MissingProvider []string `json:"missing_provider"`
	DeliveryCount   int      `json:"delivery_count"`
}

func runTrackerCoverage(binary, root string) (doctorCoverageReport, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "changes", "tracker", "--root", root, "--coverage", "--json")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil || ctx.Err() != nil {
		return doctorCoverageReport{}, false
	}
	var report doctorCoverageReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		return doctorCoverageReport{}, false
	}
	return report, true
}

func (d *Doctor) checkTrackerCoverageHealth(binary string) {
	cov, ok := runTrackerCoverage(binary, d.Root)
	if !ok {
		return
	}
	if cov.Ceiling {
		d.add(WARN, "tracker-ledger",
			"tracker ledger exceeds advisory ceiling (MaxItems=32 or MaxStoreBytes=64KB)",
			"run ai-specs changes tracker --compact")
	}
	if len(cov.Stale) > 0 {
		names := make([]string, 0, len(cov.Stale))
		for _, s := range cov.Stale {
			names = append(names, s.Branch)
		}
		if len(names) > 5 {
			names = append(names[:5], fmt.Sprintf("+%d more", len(names)-5))
		}
		d.add(WARN, "tracker-ledger",
			fmt.Sprintf("%d stale open ledger row(s) whose local branch is gone: %s", len(cov.Stale), strings.Join(names, ", ")),
			"run ai-specs changes tracker --root . --coverage")
		if cov.DeliveryCount == 0 {
			d.add(INFO, "tracker-ledger",
				"delivery section is empty while stale open ledger row(s) exist",
				"run ai-specs delivery sync after creating PR/MRs")
		}
	}
	if len(cov.EmptyState) > 0 {
		d.add(INFO, "tracker-ledger",
			fmt.Sprintf("%d open tracker row(s) have empty state: %s", len(cov.EmptyState), strings.Join(cov.EmptyState, ", ")),
			"re-link with ai-specs changes tracker --link <id> --state <state>")
	}
	if len(cov.MissingProvider) > 0 {
		d.add(INFO, "tracker-ledger",
			fmt.Sprintf("%d open tracker row(s) are missing tracker_provider: %s", len(cov.MissingProvider), strings.Join(cov.MissingProvider, ", ")),
			"re-link with ai-specs changes tracker --link <id> after ai-specs sync")
	}
}
