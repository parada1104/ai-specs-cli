package cli

// `changes status`/`changes next` read the recorded integration target as their base
// (change-ledger-v2 T8b.3, S1): a branch cut from epic/x is graded against epic/x, so
// the epic's own work is not part of its diff, and the report says which target
// answered. Without a record the project's toml stays the default.

import (
	"encoding/json"
	"strings"
	"testing"
)

// targetBaseFixture is the epic layout: development carries the project base, epic/x
// carries a product change over the CLI's line threshold, and feat/child was cut from
// epic/x with a small commit of its own — so the base decides whether R3 fires.
// `extra` is appended to [recipes.plan-build-flow.config].
func targetBaseFixture(t *testing.T, extra string) string {
	t.Helper()
	root := t.TempDir()
	gitTest(t, root, "init", "-q", "-b", "development")
	gitTest(t, root, "config", "user.email", "target@example.invalid")
	gitTest(t, root, "config", "user.name", "target")
	flowWrite(t, root, "ai-specs/ai-specs.toml",
		"[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\nmode = \"openspec\"\n"+extra)
	flowWrite(t, root, "README.md", "base\n")
	gitTest(t, root, "add", "-A")
	gitTest(t, root, "commit", "-q", "-m", "base")
	gitTest(t, root, "checkout", "-q", "-b", "epic/x")
	flowWrite(t, root, "internal/gates/big.go", strings.Repeat("line\n", 1200))
	gitTest(t, root, "add", "-A")
	gitTest(t, root, "commit", "-q", "-m", "feat: the epic's work")
	gitTest(t, root, "checkout", "-q", "-b", "feat/child", "epic/x")
	flowWrite(t, root, "internal/gates/small.go", strings.Repeat("line\n", 5))
	gitTest(t, root, "add", "-A")
	gitTest(t, root, "commit", "-q", "-m", "feat: the child's work")
	return root
}

// statusTargetReport is the part of the `--json` report the target adds.
type statusTargetReport struct {
	Target       string   `json:"target"`
	TargetSource string   `json:"target_source"`
	Blockers     []string `json:"blockers"`
	Advice       []string `json:"advice"`
}

// S1: the project default is the base until a target is recorded, and the recorded
// inference is the base afterwards — the epic's work leaves this branch's diff.
func TestChangesStatusReadsTheRecordedTarget(t *testing.T) {
	root := targetBaseFixture(t, "")

	code, stdout, stderr := runChangesCLI(t, "changes", "status", "--root", root)
	if code != 0 || stderr != "" {
		t.Fatalf("status = (%d, %q, %q), want a silent report", code, stdout, stderr)
	}
	for _, want := range []string{"base development", "target:   development (project default)",
		"advice:   R3:"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("report %q does not contain %q", stdout, want)
		}
	}

	if code, _, stderr := runChangesCLI(t, "changes", "target", "--root", root); code != 0 {
		t.Fatalf("changes target = %d (%q), want the inference recorded", code, stderr)
	}
	code, stdout, stderr = runChangesCLI(t, "changes", "status", "--root", root)
	if code != 0 || stderr != "" {
		t.Fatalf("status = (%d, %q, %q), want a silent report", code, stdout, stderr)
	}
	for _, want := range []string{"base epic/x", "target:   epic/x (inferred)"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("report %q does not contain %q", stdout, want)
		}
	}
	// The epic's 1200 lines are no longer this branch's diff, so R3 has nothing to say.
	if strings.Contains(stdout, "advice:") || strings.Contains(stdout, "blocked:") {
		t.Fatalf("report %q grades the epic's work as the child's", stdout)
	}

	code, stdout, stderr = runChangesCLI(t, "changes", "status", "--root", root, "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("status --json = (%d, %q), want a silent report", code, stderr)
	}
	var report statusTargetReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("status --json printed %q: %v", stdout, err)
	}
	if report.Target != "epic/x" || report.TargetSource != "inferred" {
		t.Fatalf("json target = (%q, %q), want the recorded inference", report.Target, report.TargetSource)
	}

	// The override wins over the inference, in both verbs.
	if code, _, stderr := runChangesCLI(t, "changes", "target", "--root", root,
		"--set", "development", "--reason", "integrate with the trunk"); code != 0 {
		t.Fatalf("changes target --set = %d (%q)", code, stderr)
	}
	_, stdout, _ = runChangesCLI(t, "changes", "status", "--root", root)
	if !strings.Contains(stdout, "target:   development (override)") || !strings.Contains(stdout, "base development") {
		t.Fatalf("report %q does not read the override as its base", stdout)
	}
	_, stdout, _ = runChangesCLI(t, "changes", "status", "--root", root, "--json")
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("status --json printed %q: %v", stdout, err)
	}
	if report.Target != "development" || report.TargetSource != "override" {
		t.Fatalf("json target = (%q, %q), want the override", report.Target, report.TargetSource)
	}
}

// S1: `changes next` prints the same target it bases its answer on.
func TestChangesNextPrintsTheRecordedTarget(t *testing.T) {
	root := targetBaseFixture(t, "")
	if code, _, stderr := runChangesCLI(t, "changes", "target", "--root", root); code != 0 {
		t.Fatalf("changes target = %d (%q)", code, stderr)
	}
	code, stdout, stderr := runChangesCLI(t, "changes", "next", "--root", root)
	if code != 0 || stderr != "" {
		t.Fatalf("next = (%d, %q, %q), want a silent report", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "target: epic/x (inferred)") {
		t.Fatalf("next %q does not print the target it used", stdout)
	}
	if code, _, _ := runChangesCLI(t, "changes", "status", "--root", root); code != 0 {
		t.Fatalf("status = %d, want the same facts", code)
	}
}

// S6: openspec keeps reporting its tier in the plan line, and the explain names it.
func TestChangesStatusKeepsTheTierInOpenspec(t *testing.T) {
	root := targetBaseFixture(t, "")
	code, stdout, stderr := runChangesCLI(t, "changes", "status", "--root", root)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "plan:     none (no artifacts), refutations: ") {
		t.Fatalf("status = (%d, %q, %q), want the openspec tier in the plan line", code, stdout, stderr)
	}
	_, _, explain := runChangesCLI(t, "changes", "status", "--root", root, "--explain")
	if !strings.Contains(explain, "changes status: plan.tier = none") {
		t.Fatalf("explain %q does not name the openspec tier", explain)
	}
}
