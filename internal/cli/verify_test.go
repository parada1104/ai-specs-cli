package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// verifyRepo is a git repository with one commit and a manifest declaring the
// given [project] lines.
func verifyRepo(t *testing.T, projectLines string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	changesWrite(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), "[project]\n"+projectLines)
	git("add", "-A")
	git("commit", "-q", "-m", "init")
	return root
}

func verifyCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"verify"}, args...), t.TempDir(), nil, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// receiptFiles lists what the verify store holds under the repository's git dir.
func receiptFiles(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, ".git", "ai-specs", "verify"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func headOf(t *testing.T, root string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// TestVerifyRefusesWithoutADeclarationAndWritesNothing pins the usage refusal:
// no declared command is exit 2 with the fix named, and no receipt is written.
func TestVerifyRefusesWithoutADeclarationAndWritesNothing(t *testing.T) {
	root := verifyRepo(t, "name = \"x\"\n")
	code, stdout, stderr := verifyCLI(t, "--root", root)
	if code != 2 || stdout != "" {
		t.Fatalf("exit = %d, stdout = %q; want 2 and empty stdout", code, stdout)
	}
	if stderr != "ERROR: no test command declared: set [project].test_command\n" {
		t.Fatalf("stderr = %q", stderr)
	}
	if files := receiptFiles(t, root); files != nil {
		t.Fatalf("receipt written on refusal: %v", files)
	}
}

// TestVerifyRefusesAnInvalidDeclaration pins the resolver error as a refusal.
func TestVerifyRefusesAnInvalidDeclaration(t *testing.T) {
	root := verifyRepo(t, "test_command = \"\"\n")
	code, _, stderr := verifyCLI(t, "--root", root)
	if code != 2 || !strings.HasPrefix(stderr, "ERROR: invalid test command declaration: ") {
		t.Fatalf("exit = %d, stderr = %q; want 2 and the declaration error", code, stderr)
	}
	if files := receiptFiles(t, root); files != nil {
		t.Fatalf("receipt written on refusal: %v", files)
	}
}

// TestVerifyRefusesADirtyTrackedTree pins that a receipt for HEAD cannot certify
// uncommitted tracked changes.
func TestVerifyRefusesADirtyTrackedTree(t *testing.T) {
	root := verifyRepo(t, "test_command = \"true\"\n")
	changesWrite(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), "[project]\ntest_command = \"true\"\n# dirty\n")
	code, _, stderr := verifyCLI(t, "--root", root)
	if code != 2 || !strings.Contains(stderr, "tracked changes") {
		t.Fatalf("exit = %d, stderr = %q; want 2 and a tracked-changes refusal", code, stderr)
	}
	if files := receiptFiles(t, root); files != nil {
		t.Fatalf("receipt written on refusal: %v", files)
	}
}

// TestVerifyRefusesOutsideAGitRepository pins that a non-repository has no HEAD
// to bind a receipt to.
func TestVerifyRefusesOutsideAGitRepository(t *testing.T) {
	root := t.TempDir()
	changesWrite(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), "[project]\ntest_command = \"true\"\n")
	code, _, stderr := verifyCLI(t, "--root", root)
	if code != 2 || !strings.HasPrefix(stderr, "ERROR: cannot certify HEAD: ") {
		t.Fatalf("exit = %d, stderr = %q; want 2 and a HEAD refusal", code, stderr)
	}
}

// TestVerifyRecordsAPassingReceipt pins the success path: exit 0, one summary line
// per command with its exit code, the receipt path, and the exact receipt bytes.
func TestVerifyRecordsAPassingReceipt(t *testing.T) {
	root := verifyRepo(t, "test_command = \"true\"\n")
	head := headOf(t, root)
	code, stdout, stderr := verifyCLI(t, "--root", root)
	if code != 0 || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q; want 0 and empty stderr", code, stderr)
	}
	receipt := filepath.Join(root, ".git", "ai-specs", "verify", head+".json")
	wantSummary := "verify: true (scope .): exit 0\nverify: receipt " + receipt + "\n"
	if stdout != wantSummary {
		t.Fatalf("stdout = %q, want %q", stdout, wantSummary)
	}
	data, err := os.ReadFile(receipt)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON := "{\n  \"head_sha\": \"" + head + "\",\n  \"receipts\": [\n    {\n      \"kind\": \"test\",\n" +
		"      \"scope\": \".\",\n      \"cmd\": \"true\",\n      \"exit_code\": 0,\n      \"head_sha\": \"" +
		head + "\"\n    }\n  ]\n}\n"
	if string(data) != wantJSON {
		t.Fatalf("receipt = %q, want %q", data, wantJSON)
	}
}

// TestVerifyRecordsAFailureAndExitsOne pins that a failing command exits 1, the
// receipt is still written with its exit code, and the other commands still run.
func TestVerifyRecordsAFailureAndExitsOne(t *testing.T) {
	root := verifyRepo(t, "test_command = [\"exit 4\", \"echo second-ran\"]\n")
	head := headOf(t, root)
	code, stdout, _ := verifyCLI(t, "--root", root)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stdout, "verify: exit 4 (scope .): exit 4\n") {
		t.Fatalf("stdout = %q, want the failing summary line", stdout)
	}
	if !strings.Contains(stdout, "second-ran") {
		t.Fatalf("stdout = %q, want the later command to run", stdout)
	}
	data, err := os.ReadFile(filepath.Join(root, ".git", "ai-specs", "verify", head+".json"))
	if err != nil {
		t.Fatalf("receipt not written: %v", err)
	}
	if !strings.Contains(string(data), "\"exit_code\": 4") {
		t.Fatalf("receipt = %s, want exit_code 4", data)
	}
}

// TestVerifyJSONPrintsOnlyTheReceipt pins --json: stdout is the receipt JSON, and
// command output moves to stderr so stdout stays machine-readable.
func TestVerifyJSONPrintsOnlyTheReceipt(t *testing.T) {
	root := verifyRepo(t, "test_command = \"echo cmd-out\"\n")
	head := headOf(t, root)
	code, stdout, stderr := verifyCLI(t, "--root", root, "--json")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	wantJSON := "{\n  \"head_sha\": \"" + head + "\",\n  \"receipts\": [\n    {\n      \"kind\": \"test\",\n" +
		"      \"scope\": \".\",\n      \"cmd\": \"echo cmd-out\",\n      \"exit_code\": 0,\n" +
		"      \"head_sha\": \"" + head + "\"\n    }\n  ]\n}\n"
	if stdout != wantJSON {
		t.Fatalf("stdout = %q, want only the receipt JSON %q", stdout, wantJSON)
	}
	if stderr != "cmd-out\n" {
		t.Fatalf("stderr = %q, want the command output \"cmd-out\\n\"", stderr)
	}
}

// TestVerifyBadUsageIsExitTwo pins the usage refusals.
func TestVerifyBadUsageIsExitTwo(t *testing.T) {
	root := verifyRepo(t, "test_command = \"true\"\n")
	for _, args := range [][]string{{}, {"--root"}, {"--root", root, "--bogus"}, {"--root", root, "extra"}} {
		code, stdout, stderr := verifyCLI(t, args...)
		if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "ERROR: ") {
			t.Fatalf("args %v: exit = %d, stdout = %q, stderr = %q; want 2 and an ERROR line", args, code, stdout, stderr)
		}
	}
	if files := receiptFiles(t, root); files != nil {
		t.Fatalf("receipt written on bad usage: %v", files)
	}
}

// TestVerifyRefusesWhenCommandDirtiesTrackedTree pins that a command modifying
// a tracked file causes verify to refuse with exit 2 and write no receipt, even
// when a subsequent command would pass.
func TestVerifyRefusesWhenCommandDirtiesTrackedTree(t *testing.T) {
	root := verifyRepo(t, "test_command = [\"echo '# dirty' >> ai-specs/ai-specs.toml\", \"echo second-should-not-certify\"]\n")
	code, stdout, stderr := verifyCLI(t, "--root", root)
	if code != 2 || !strings.Contains(stderr, "tracked changes") {
		t.Fatalf("exit = %d, stderr = %q; want 2 and tracked-changes refusal", code, stderr)
	}
	if strings.Contains(stdout, "second-should-not-certify") {
		t.Fatalf("stdout = %q; second command should not run after dirty tree", stdout)
	}
	if files := receiptFiles(t, root); files != nil {
		t.Fatalf("receipt written after command dirtied tracked tree: %v", files)
	}
}

// TestVerifyRefusesWhenCommandChangesHEAD pins that a command advancing HEAD
// causes verify to refuse with exit 2 and write no receipt for either HEAD.
func TestVerifyRefusesWhenCommandChangesHEAD(t *testing.T) {
	root := verifyRepo(t, "test_command = [\"git -c user.name=t -c user.email=t@t commit --allow-empty -q -m bump\", \"true\"]\n")
	code, _, stderr := verifyCLI(t, "--root", root)
	if code != 2 || !strings.Contains(stderr, "HEAD changed during verify") {
		t.Fatalf("exit = %d, stderr = %q; want 2 and HEAD-changed refusal", code, stderr)
	}
	if files := receiptFiles(t, root); files != nil {
		t.Fatalf("receipt written after command changed HEAD: %v", files)
	}
}
