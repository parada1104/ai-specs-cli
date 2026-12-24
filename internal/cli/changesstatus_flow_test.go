package cli

// Real-flow matrix for `changes status` (change-ledger-v2 T7, S3/S4/S12/S14/S16): the
// built CLI over a temporary repository, so the phase, the exit code, the bytes and the
// on-disk effects are the ones an agent sees.

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

// statusFlowFact is one decoded fact of the `--json` report.
type statusFlowFact struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Source string `json:"source"`
	Known  bool   `json:"known"`
	Reason string `json:"reason"`
}

// statusFlowFactNamed resolves the named fact of one decoded section.
func statusFlowFactNamed(facts []statusFlowFact, name string) *statusFlowFact {
	for i := range facts {
		if facts[i].Name == name {
			return &facts[i]
		}
	}
	return nil
}

// statusFlowRun is one step of the flow: the report and the exit the built binary gave.
func statusFlowRun(t *testing.T, bin, repo string, args ...string) (string, string, int) {
	t.Helper()
	return flowRun(t, bin, repo, "", append([]string{"changes", "status", "--root", repo}, args...)...)
}

// flowCommitManifest commits the manifest flowRepo leaves uncommitted, so the manifest
// is not itself the product divergence a test is about.
func flowCommitManifest(t *testing.T, repo string) {
	t.Helper()
	flowGit(t, repo, "add", "-A")
	flowGit(t, repo, "commit", "-q", "-m", "docs: the manifest")
	flowGit(t, repo, "checkout", "-q", "main")
	flowGit(t, repo, "merge", "-q", "--ff-only", "feat/thing")
	flowGit(t, repo, "checkout", "-q", "feat/thing")
}

// TestChangesStatusFlow walks one repository through every phase L5 item 1 names:
// workstream -> open -> merged -> cleaned, asserting the reported phase and the
// exit code at each step.
func TestChangesStatusFlow(t *testing.T) {
	bin, _ := smokeSetup(t)
	// The receipt is an environment fact and never decides a phase: a missing binary is
	// the honest answer here, and it keeps the flow hermetic.
	t.Setenv("GENTLE_AI_BIN", t.TempDir()+"/gentle-ai-absent")
	repo := flowRepo(t)
	flowCommitManifest(t, repo)

	t.Run("workstream", func(t *testing.T) {
		stdout, stderr, code := statusFlowRun(t, bin, repo)
		if code != 0 || stderr != "" {
			t.Fatalf("status = (%d, %q, %q), want a silent report", code, stdout, stderr)
		}
		for _, want := range []string{"phase:    workstream", "no product path diverges from main",
			"no product path diverging", "when product paths change, this becomes a change",
			"review:   unknown ("} {
			if !strings.Contains(stdout, want) {
				t.Errorf("report %q does not contain %q", stdout, want)
			}
		}
	})

	t.Run("open", func(t *testing.T) {
		flowWrite(t, repo, "src/app.go", "package src\n")
		flowGit(t, repo, "add", "-A")
		flowGit(t, repo, "commit", "-q", "-m", "feat: product work")

		stdout, stderr, code := statusFlowRun(t, bin, repo)
		if code != 0 || stderr != "" {
			t.Fatalf("status = (%d, %q, %q), want a silent report", code, stdout, stderr)
		}
		for _, want := range []string{"phase:    open", "product paths diverging: src/app.go"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("report %q does not contain %q", stdout, want)
			}
		}

		// The --json shape is the contract a host reads: the phase, the next step and one
		// fact list per capability, each fact naming its source and whether it is known.
		stdout, _, code = statusFlowRun(t, bin, repo, "--json")
		if code != 0 {
			t.Fatalf("status --json = %d, want the phase's exit", code)
		}
		var report map[string]json.RawMessage
		if err := json.Unmarshal([]byte(stdout), &report); err != nil {
			t.Fatalf("status --json printed %q: %v", stdout, err)
		}
		var keys []string
		for key := range report {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		wantKeys := []string{"next", "phase", "review", "target", "target_source", "tracker", "unknown", "why", "worktree"}
		if strings.Join(keys, ",") != strings.Join(wantKeys, ",") {
			t.Fatalf("--json keys = %v, want %v", keys, wantKeys)
		}
		var worktree []statusFlowFact
		if err := json.Unmarshal(report["worktree"], &worktree); err != nil {
			t.Fatalf("worktree section %q: %v", report["worktree"], err)
		}
		divergence := statusFlowFactNamed(worktree, "divergence")
		if divergence == nil || !divergence.Known || divergence.Value != "src/app.go" || divergence.Source == "" {
			t.Fatalf("divergence = %+v, want the known product path and its source", divergence)
		}
	})

	// The lifecycle row is opened and closed through the gate's own write vehicle: the
	// close is what a cleanup pass records, and it needs no worktree removal.
	gate := func(t *testing.T, checkpoint, write string) {
		t.Helper()
		if _, stderr, code := flowRun(t, bin, repo, "", "worktree-gate", "--ledger",
			"--ledger-mode", "warn", "--project-root", repo, "--checkpoint", checkpoint,
			"--write", write); code != 0 {
			t.Fatalf("worktree-gate --write %s = (%d, %q), want it recorded", write, code, stderr)
		}
	}

	t.Run("merged", func(t *testing.T) {
		// The write vehicle requires an active tracker binding.
		bindTrackerLedger(t, coverageCommon(t, repo), "feat/thing", false)
		gate(t, "work-start", `{"kind":"open"}`)
		flowGit(t, repo, "checkout", "-q", "main")
		flowGit(t, repo, "merge", "-q", "--no-ff", "-m", "merge feat/thing", "feat/thing")
		flowGit(t, repo, "checkout", "-q", "feat/thing")

		stdout, stderr, code := statusFlowRun(t, bin, repo)
		if code != 0 || stderr != "" {
			t.Fatalf("status = (%d, %q, %q), want a silent report", code, stdout, stderr)
		}
		for _, want := range []string{"phase:    merged", "the local merge proof holds",
			"next:     ai-specs worktree-cleanup"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("report %q does not contain %q", stdout, want)
			}
		}
	})

	t.Run("cleaned", func(t *testing.T) {
		gate(t, "archive-close", `{"kind":"close"}`)

		stdout, stderr, code := statusFlowRun(t, bin, repo)
		if code != 0 || stderr != "" {
			t.Fatalf("status = (%d, %q, %q), want a silent report", code, stdout, stderr)
		}
		for _, want := range []string{"phase:    cleaned", "the lifecycle row for this branch is closed",
			"tracker:  closed ", "next:     nothing"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("report %q does not contain %q", stdout, want)
			}
		}
	})
}

// L8-1: one product predicate. A change that only touches internal/ is a change
// (open), not a workstream, and the report names the diverging path — the folder
// list that ignored internal/ and cmd/ is gone.
func TestChangesStatusFlowCountsInternalAsProduct(t *testing.T) {
	bin, _ := smokeSetup(t)
	t.Setenv("GENTLE_AI_BIN", t.TempDir()+"/gentle-ai-absent")
	repo := flowRepo(t)
	flowCommitManifest(t, repo)
	flowWrite(t, repo, "internal/gates/gates.go", "package gates\n")
	flowGit(t, repo, "add", "-A")
	flowGit(t, repo, "commit", "-q", "-m", "feat: internal work")

	stdout, stderr, code := statusFlowRun(t, bin, repo)
	if code != 0 || stderr != "" {
		t.Fatalf("status = (%d, %q, %q), want a silent report", code, stdout, stderr)
	}
	for _, want := range []string{"phase:    open", "product paths diverging: internal/gates/gates.go"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("report %q does not contain %q", stdout, want)
		}
	}
	if strings.Contains(stdout, "phase:    workstream") {
		t.Errorf("report %q calls a change to internal/ a workstream", stdout)
	}
}

// The project's own product_exclude globs narrow that same predicate. [project] is
// read first; the retired recipe's section still answers for a project not yet synced.
func TestChangesStatusFlowAppliesTheProductExclude(t *testing.T) {
	bin, _ := smokeSetup(t)
	t.Setenv("GENTLE_AI_BIN", t.TempDir()+"/gentle-ai-absent")
	const retired = "[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\nproduct_exclude = "
	for _, tc := range []struct{ name, manifest, phase string }{
		{"in [project]", "[project]\nproduct_exclude = [\"internal/**\"]\n", "workstream"},
		{"in the retired recipe", retired + "[\"internal/**\"]\n", "workstream"},
		{"[project] wins", "[project]\nproduct_exclude = [\"vendor/**\"]\n\n" + retired + "[\"internal/**\"]\n", "open"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := flowRepo(t)
			flowWrite(t, repo, "ai-specs/ai-specs.toml", tc.manifest)
			flowCommitManifest(t, repo)
			flowWrite(t, repo, "internal/gates/gates.go", "package gates\n")
			flowGit(t, repo, "add", "-A")
			flowGit(t, repo, "commit", "-q", "-m", "feat: internal work")

			stdout, stderr, code := statusFlowRun(t, bin, repo)
			if code != 0 || stderr != "" || !strings.Contains(stdout, "phase:    "+tc.phase) {
				t.Fatalf("status = (%d, %q, %q), want the %s phase", code, stdout, stderr, tc.phase)
			}
		})
	}
}

// L8-2: a checkout on the integration branch is the integration line itself, not a
// workstream and not a change: it reports the phase, exits 0 and names the cleanup.
func TestChangesStatusFlowReportsTheIntegrationBranch(t *testing.T) {
	bin, _ := smokeSetup(t)
	t.Setenv("GENTLE_AI_BIN", t.TempDir()+"/gentle-ai-absent")
	repo := flowRepo(t)
	flowGit(t, repo, "checkout", "-q", "main")

	stdout, stderr, code := statusFlowRun(t, bin, repo)
	if code != 0 || stderr != "" {
		t.Fatalf("status = (%d, %q, %q), want a silent report", code, stdout, stderr)
	}
	for _, want := range []string{"phase:    integration", "integration branch",
		"next:     ai-specs worktree-cleanup"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("report %q does not contain %q", stdout, want)
		}
	}
	if strings.Contains(stdout, "phase:    workstream") {
		t.Errorf("report %q calls the integration branch a workstream", stdout)
	}
}
