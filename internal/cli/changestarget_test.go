package cli

// `ai-specs changes target --root <repo-root> [--set <branch> [--reason <text>]]
// [--json]` (change-ledger-v2 T8b.2, S1): the integration target of this worktree as a
// recorded fact of the worktree ledger. The inference comes from the branch the
// worktree was cut from, the override wins over it, and the project's toml stays the
// default for a branch with no record.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// targetFixture is a repository whose branches carry where they were cut from:
// development is the project base, epic/x sits on it, and feat/child was created from
// epic/x — git's own reflog is the inference source.
func targetFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	gitTest(t, root, "init", "-q", "-b", "development")
	gitTest(t, root, "config", "user.email", "target@example.invalid")
	gitTest(t, root, "config", "user.name", "target")
	flowWrite(t, root, "ai-specs/ai-specs.toml",
		"[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\nmode = \"odd\"\n")
	flowWrite(t, root, "README.md", "base\n")
	gitTest(t, root, "add", "-A")
	gitTest(t, root, "commit", "-q", "-m", "base")
	gitTest(t, root, "branch", "epic/x")
	gitTest(t, root, "branch", "feat/child", "epic/x")
	gitTest(t, root, "checkout", "-q", "feat/child")
	return root
}

// targetLedger is the worktree ledger's file inside the fixture's git dir.
func targetLedger(root string) string {
	return filepath.Join(root, ".git", "ai-specs", "ledger", "state.json")
}

// targetRun runs one step of the verb in-process.
func targetRun(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	return runChangesCLI(t, append([]string{"changes", "target", "--root", root}, args...)...)
}

// targetJSON decodes the verb's --json report.
func targetJSON(t *testing.T, stdout string) map[string]any {
	t.Helper()
	var report map[string]any
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("--json printed %q: %v", stdout, err)
	}
	return report
}

// S1: the inference is recorded, and a second run reads the recorded decision instead
// of inferring or recording again.
func TestChangesTargetRecordsTheInference(t *testing.T) {
	root := targetFixture(t)

	code, stdout, stderr := targetRun(t, root)
	if code != 0 || stderr != "" {
		t.Fatalf("target = (%d, %q, %q), want a silent report", code, stdout, stderr)
	}
	if stdout != "target: epic/x (inferred from epic/x)\n" {
		t.Fatalf("stdout = %q, want the recorded inference", stdout)
	}
	data, err := os.ReadFile(targetLedger(root))
	if err != nil {
		t.Fatalf("the inference was not recorded: %v", err)
	}
	var file struct {
		Worktree struct {
			Targets []struct {
				Branch, Target, Source, From, Closed string
			} `json:"targets"`
		} `json:"worktree"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("ledger %q: %v", data, err)
	}
	if len(file.Worktree.Targets) != 1 {
		t.Fatalf("targets = %+v, want the one inference", file.Worktree.Targets)
	}
	if got := file.Worktree.Targets[0]; got.Branch != "feat/child" || got.Target != "epic/x" ||
		got.Source != "inferred" || got.Closed != "" {
		t.Fatalf("target row = %+v, want the open inference of feat/child", got)
	}

	// Idempotence: the recorded decision answers, and nothing is recorded again.
	code, stdout, stderr = targetRun(t, root, "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("target --json = (%d, %q, %q), want a silent report", code, stdout, stderr)
	}
	report := targetJSON(t, stdout)
	if report["branch"] != "feat/child" || report["target"] != "epic/x" ||
		report["source"] != "inferred" || report["from"] != "epic/x" || report["recorded"] != false {
		t.Fatalf("json = %v, want the recorded inference and recorded=false", report)
	}
}

// S1: with nothing inferable and nothing recorded, the project's toml stays the
// default and nothing is written.
func TestChangesTargetFallsBackToTheProjectDefault(t *testing.T) {
	root := targetFixture(t)
	// A branch cut from HEAD names no branch, so no target can be inferred.
	gitTest(t, root, "checkout", "-q", "-b", "feat/from-head", "HEAD")

	code, stdout, stderr := targetRun(t, root)
	if code != 0 || stderr != "" {
		t.Fatalf("target = (%d, %q, %q), want a silent report", code, stdout, stderr)
	}
	if stdout != "target: development (project default)\n" {
		t.Fatalf("stdout = %q, want the project default", stdout)
	}
	if _, err := os.Stat(targetLedger(root)); !os.IsNotExist(err) {
		t.Fatalf("ledger exists (%v) for a run that recorded nothing", err)
	}

	_, stdout, _ = targetRun(t, root, "--json")
	if report := targetJSON(t, stdout); report["source"] != "project default" || report["recorded"] != false {
		t.Fatalf("json = %v, want the project default and recorded=false", report)
	}
}

// S1/T8b.2: the explicit override is recorded and wins over the inference, with its
// reason; the toml is never rewritten.
func TestChangesTargetSetRecordsTheOverrideAndWins(t *testing.T) {
	root := targetFixture(t)
	manifest := filepath.Join(root, "ai-specs", "ai-specs.toml")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := targetRun(t, root, "--set", "development", "--reason", "the epic integrates")
	if code != 0 || stderr != "" {
		t.Fatalf("target --set = (%d, %q, %q), want a silent record", code, stdout, stderr)
	}
	if stdout != "target: development (override)\n" {
		t.Fatalf("stdout = %q, want the recorded override", stdout)
	}
	after, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("the manifest changed: %q -> %q", before, after)
	}

	// The override outranks the inference, and the override's own form is accepted.
	_, stdout, stderr = targetRun(t, root, "--json")
	if stderr != "" {
		t.Fatalf("stderr = %q, want silence", stderr)
	}
	report := targetJSON(t, stdout)
	if report["target"] != "development" || report["source"] != "override" ||
		report["reason"] != "the epic integrates" || report["recorded"] != false {
		t.Fatalf("json = %v, want the override to answer", report)
	}

	code, stdout, stderr = targetRun(t, root, "--set=epic/x")
	if code != 0 || stdout != "target: epic/x (override)\n" {
		t.Fatalf("target --set= = (%d, %q, %q), want the second override recorded", code, stdout, stderr)
	}
}

// S1: every refusal is loud and leaves the ledger byte-identical — a rejected
// override never records anything.
func TestChangesTargetSetRefusalsLeaveTheLedgerUntouched(t *testing.T) {
	root := targetFixture(t)
	if code, _, stderr := targetRun(t, root); code != 0 {
		t.Fatalf("seeding the inference: exit %d, %q", code, stderr)
	}
	ledgerBefore := statusAdminTree(t, root)

	t.Run("detached HEAD", func(t *testing.T) {
		gitTest(t, root, "checkout", "-q", "--detach")
		defer gitTest(t, root, "checkout", "-q", "feat/child")
		code, stdout, stderr := targetRun(t, root, "--set", "development")
		if code != 2 || stdout != "" {
			t.Fatalf("target --set = (%d, %q), want the refusal exit", code, stdout)
		}
		if !strings.Contains(stderr, "detached") {
			t.Fatalf("stderr = %q, want the detached-HEAD refusal", stderr)
		}
	})

	t.Run("the current branch", func(t *testing.T) {
		code, stdout, stderr := targetRun(t, root, "--set", "feat/child")
		if code != 2 || stdout != "" {
			t.Fatalf("target --set = (%d, %q), want the refusal exit", code, stdout)
		}
		if !strings.Contains(stderr, "current branch") {
			t.Fatalf("stderr = %q, want the self-target refusal", stderr)
		}
	})

	t.Run("a branch that does not resolve", func(t *testing.T) {
		code, stdout, stderr := targetRun(t, root, "--set", "no/such")
		if code != 2 || stdout != "" {
			t.Fatalf("target --set = (%d, %q), want the refusal exit", code, stdout)
		}
		if !strings.Contains(stderr, "no local or remote-tracking branch") {
			t.Fatalf("stderr = %q, want the unknown-branch refusal", stderr)
		}
	})

	if !reflect.DeepEqual(statusAdminTree(t, root), ledgerBefore) {
		t.Fatal("a refused override changed the ledger")
	}

	// A remote-tracking branch resolves, so it is accepted.
	gitTest(t, root, "update-ref", "refs/remotes/origin/epic/y", "HEAD")
	if code, stdout, stderr := targetRun(t, root, "--set", "origin/epic/y"); code != 0 {
		t.Fatalf("target --set origin/epic/y = (%d, %q, %q), want it accepted", code, stdout, stderr)
	} else if !strings.Contains(stdout, "target: origin/epic/y (override)") {
		t.Fatalf("stdout = %q, want the remote-qualified ref recorded as given", stdout)
	}
}

// The verb's own argument contract: --reason belongs to --set, and no value may be
// silently defaulted.
func TestChangesTargetArgumentErrors(t *testing.T) {
	root := targetFixture(t)
	for _, tc := range []struct {
		name, want string
		args       []string
	}{
		{name: "reason without set", args: []string{"--reason", "x"}, want: "--reason belongs to --set"},
		{name: "empty set", args: []string{"--set="}, want: "ERROR: --set requires a non-empty value"},
		{name: "set without a value", args: []string{"--set"}, want: "ERROR: --set requires a value"},
		{name: "empty reason", args: []string{"--set", "development", "--reason="},
			want: "ERROR: --reason requires a non-empty value"},
		{name: "unknown flag", args: []string{"--nope"}, want: "ERROR: unknown flag: --nope"},
		{name: "positional", args: []string{"thing"}, want: "ERROR: unexpected positional argument: thing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := targetRun(t, root, tc.args...)
			if code != 2 || stdout != "" {
				t.Fatalf("target %v = (%d, %q), want a usage error", tc.args, code, stdout)
			}
			if !strings.Contains(stderr, tc.want) {
				t.Fatalf("stderr = %q, want %q", stderr, tc.want)
			}
		})
	}

	code, stdout, stderr := targetRun(t, root, "--help")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "Usage: ai-specs changes target") {
		t.Fatalf("--help = (%d, %q, %q), want the verb's usage", code, stdout, stderr)
	}
	// The family announces the verb, and the dispatcher routes it.
	if code, stdout, _ := runChangesCLI(t, "changes", "help"); code != 0 ||
		!strings.Contains(stdout, "target --root <repo-root>") {
		t.Fatalf("family usage does not announce the verb: (%d, %q)", code, stdout)
	}
	if got := Route([]string{"changes", "target"}).kind; got != routeChangesTarget {
		t.Fatalf("route = %v, want routeChangesTarget", got)
	}
}
