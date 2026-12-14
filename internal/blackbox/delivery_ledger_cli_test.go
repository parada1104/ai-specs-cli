package blackbox

// E2E for `ai-specs delivery record|show` (ROB-6 S2, C3) through the built binary. Every
// repository is a t.TempDir; HOME and AI_SPECS_HOME point at temp dirs, so the user's
// ~/.ai-specs is never touched.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	dlvBBShaA = "0123456789abcdef0123456789abcdef01234567"
	dlvBBShaB = "fedcba9876543210fedcba9876543210fedcba98"
)

// dlvBBRepo is a fresh repository with one commit.
func dlvBBRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "development"},
		{"config", "user.email", "delivery@example.invalid"},
		{"config", "user.name", "delivery"},
		{"commit", "-q", "--allow-empty", "-m", "base"},
	} {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return root
}

// dlvBBRun runs the built CLI from dir and returns its exit code and streams.
func dlvBBRun(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	home := t.TempDir()
	cmd := exec.Command(binary, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HOME="+home, "AI_SPECS_HOME="+home)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("running %v: %v", args, err)
	}
	return code, stdout.String(), stderr.String()
}

// dlvBBState is the repository's ledger file, or absent.
func dlvBBState(t *testing.T, root string) (string, bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, ".git", "ai-specs", "ledger", "state.json"))
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data), true
}

// TestDeliveryLedgerCLIRecordsAndShowsThroughTheBinary is the S2/C3 happy path end to
// end: record through the process boundary, then read the record back.
func TestDeliveryLedgerCLIRecordsAndShowsThroughTheBinary(t *testing.T) {
	root := dlvBBRepo(t)
	code, stdout, stderr := dlvBBRun(t, root, "delivery", "record", "--root", root, "--branch", "feat/x",
		"--pr-url", "https://github.com/acme/app/pull/7", "--provider", "github",
		"--base", "development", "--approved-sha", dlvBBShaA, "--merged-sha", dlvBBShaB)
	if code != 0 || stdout != "delivery: recorded feat/x\n" || stderr != "" {
		t.Fatalf("record = (%d, %q, %q)", code, stdout, stderr)
	}
	code, stdout, stderr = dlvBBRun(t, root, "delivery", "show", "--root", root, "--branch", "feat/x", "--json")
	if code != 0 || stderr != "" || !strings.Contains(stdout, `"merged_sha":"`+dlvBBShaB+`"`) {
		t.Fatalf("show --json = (%d, %q, %q)", code, stdout, stderr)
	}
	if state, ok := dlvBBState(t, root); !ok || !strings.Contains(state, `"delivery"`) {
		t.Fatalf("state.json lacks the delivery section (exists=%v): %s", ok, state)
	}
}

// TestDeliveryLedgerCLIRejectionLeavesStateUntouched pins the fail-closed contract through
// the binary: a rejected write exits 2 with the exact message and leaves state.json
// byte-for-byte unchanged.
func TestDeliveryLedgerCLIRejectionLeavesStateUntouched(t *testing.T) {
	root := dlvBBRepo(t)
	if code, _, stderr := dlvBBRun(t, root, "delivery", "record", "--root", root, "--branch", "feat/x", "--provider", "github"); code != 0 {
		t.Fatalf("seed = (%d, %q)", code, stderr)
	}
	before, existed := dlvBBState(t, root)
	if !existed {
		t.Fatal("seed did not write state.json")
	}

	code, stdout, stderr := dlvBBRun(t, root, "delivery", "record", "--root", root, "--branch", "feat/x",
		"--provider", "codeberg")
	want := "ERROR: --provider must be one of github, gitlab, bitbucket\n" +
		"Run 'ai-specs delivery record --help' for usage.\n"
	if code != 2 || stdout != "" || stderr != want {
		t.Fatalf("rejected record = (%d, %q, %q), want (2, \"\", %q)", code, stdout, stderr, want)
	}
	if after, _ := dlvBBState(t, root); after != before {
		t.Fatalf("a rejected record changed state.json:\nbefore=%s\nafter=%s", before, after)
	}
}

// TestDeliveryLedgerCLIShowOfAnAbsentRecordExitsNonZero pins the read contract through the
// binary: an absent record is a non-zero exit with a clear message.
func TestDeliveryLedgerCLIShowOfAnAbsentRecordExitsNonZero(t *testing.T) {
	root := dlvBBRepo(t)
	code, stdout, stderr := dlvBBRun(t, root, "delivery", "show", "--root", root, "--branch", "feat/none")
	if code != 1 || stdout != "" || stderr != "delivery show: no delivery record for branch feat/none\n" {
		t.Fatalf("absent show = (%d, %q, %q)", code, stdout, stderr)
	}
}
