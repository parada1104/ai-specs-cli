package cli

// `ai-specs changes next`: the one next step of `changes status`, over real
// repositories.

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// nextFlowRun runs one `changes next` step of the flow matrix.
func nextFlowRun(t *testing.T, bin, repo string, args ...string) (string, string, int) {
	t.Helper()
	return flowRun(t, bin, repo, "", append([]string{"changes", "next", "--root", repo}, args...)...)
}

// The two verbs collect the same facts, so they name the same step.
func TestChangesNextFlowNamesTheStepStatusNames(t *testing.T) {
	bin, _ := smokeSetup(t)
	t.Setenv("GENTLE_AI_BIN", t.TempDir()+"/gentle-ai-absent")
	repo := flowRepo(t)
	flowCommitManifest(t, repo)

	check := func(want string) {
		t.Helper()
		stdout, stderr, code := nextFlowRun(t, bin, repo)
		if code != 0 || stderr != "" {
			t.Fatalf("changes next = (%d, %q, %q), want the resolved exit", code, stdout, stderr)
		}
		if want := "next: " + want + "\ntarget: main (project default)\n"; stdout != want {
			t.Errorf("next = %q, want %q", stdout, want)
		}
		if status, _, _ := statusFlowRun(t, bin, repo); !strings.Contains(status, "next:     "+want+"\n") {
			t.Errorf("status %q does not name the same step %q", status, want)
		}
	}
	check("nothing owed — when product paths change, this becomes a change")
	flowWrite(t, repo, "src/app.go", "package src\n")
	flowGit(t, repo, "add", "-A")
	flowGit(t, repo, "commit", "-q", "-m", "feat: product work")
	check("open or update the pull request into main (no local merge proof: after a squash or rebase merge, " +
		"run ai-specs worktree-cleanup)")
}

// A project that still declares the retired posture keys is advised and refused
// nothing, however large the change.
func TestChangesNextIgnoresTheRetiredPosture(t *testing.T) {
	root := workstreamRepo(t)
	flowWrite(t, root, "ai-specs/ai-specs.toml", "[recipes.plan-build-flow]\nenabled = true\n\n"+
		"[recipes.plan-build-flow.config]\nmode = \"openspec\"\nrequire = [\"merge\"]\n")
	flowWrite(t, root, "src/big.go", strings.Repeat("line\n", 1200))
	workstreamGit(t, root, "add", "-A")
	workstreamGit(t, root, "commit", "-q", "-m", "feat: a large change")

	code, stdout, stderr := runChangesCLI(t, "changes", "next", "--root", root)
	if code != 0 || stderr != "" || !strings.HasPrefix(stdout, "next: open or update the pull request into main") ||
		strings.Count(stdout, "\n") != 2 {
		t.Fatalf("next = (%d, %q, %q), want only the step and the target", code, stdout, stderr)
	}
}

// The JSON shape a host reads.
func TestChangesNextJSONShape(t *testing.T) {
	root := workstreamRepo(t)
	workstreamCommit(t, root, "src/app.go", "feat: product work")

	code, stdout, stderr := runChangesCLI(t, "changes", "next", "--root", root, "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("changes next --json = (%d, %q, %q), want the report", code, stdout, stderr)
	}
	var report map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("changes next --json printed %q: %v", stdout, err)
	}
	var keys []string
	for key := range report {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	if want := []string{"next", "phase", "unknown"}; !slices.Equal(keys, want) {
		t.Fatalf("--json keys = %v, want %v", keys, want)
	}
	if string(report["phase"]) != `"`+statusOpen+`"` || string(report["unknown"]) != "[]" {
		t.Fatalf("report = %s, want the open phase and an empty unknown list", stdout)
	}
}

// A fact git cannot answer is named and exits 3, as in `changes status`.
func TestChangesNextExitsThreeOnAnUnknownFact(t *testing.T) {
	code, stdout, _ := runChangesCLI(t, "changes", "next", "--root", t.TempDir())
	if code != 3 || !strings.Contains(stdout, "unknown: checkout: git cannot name this checkout") {
		t.Fatalf("next = (%d, %q), want the unknown checkout and exit 3", code, stdout)
	}
}

// The argument contract: usage errors keep the family's 2 and print no report, and
// `--help` prints the verb's usage.
func TestChangesNextArgumentContract(t *testing.T) {
	for _, args := range [][]string{
		{"changes", "next"},
		{"changes", "next", "--root"},
		{"changes", "next", "--root", "--json"},
		{"changes", "next", "--root", t.TempDir(), "extra"},
		{"changes", "next", "--root", t.TempDir(), "--unknown"},
	} {
		code, stdout, _ := runChangesCLI(t, args...)
		if code != 2 || stdout != "" {
			t.Errorf("%v = (%d, %q), want the usage exit and no report", args, code, stdout)
		}
	}
	code, stdout, stderr := runChangesCLI(t, "changes", "next", "--help")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "changes next") {
		t.Fatalf("--help = (%d, %q, %q), want the usage on stdout", code, stdout, stderr)
	}
	if code, stdout, _ := runChangesCLI(t, "changes", "--help"); code != 0 ||
		!strings.Contains(stdout, "next --root <repo-root>") {
		t.Fatalf("family help = (%d, %q), want it announcing the next verb", code, stdout)
	}
}
