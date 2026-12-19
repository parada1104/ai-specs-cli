package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// verifyReceiptProject is a git repository with one commit and a manifest with the
// given [project] body, so `ai-specs verify` runs against a real HEAD.
func verifyReceiptProject(t *testing.T, projectBody string) string {
	t.Helper()
	root := TempDir(t)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	manifest := filepath.Join(root, "ai-specs", "ai-specs.toml")
	mustMkdir(t, filepath.Dir(manifest))
	if err := os.WriteFile(manifest, []byte("[project]\n"+projectBody), 0o644); err != nil {
		t.Fatal(err)
	}
	git("init", "-q")
	git("add", "-A")
	git("commit", "-q", "-m", "init")
	return root
}

// verifyReceiptHead returns the HEAD sha of root.
func verifyReceiptHead(t *testing.T, root string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// verifyReceiptFiles lists the receipt store under the repository's git dir.
func verifyReceiptFiles(root string) []string {
	entries, err := os.ReadDir(filepath.Join(root, ".git", "ai-specs", "verify"))
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// TestVerifyReceiptRefusesWithoutADeclarationAndWritesNothing pins the public
// refusal: exit 2, the exact stderr line, and no receipt on disk.
func TestVerifyReceiptRefusesWithoutADeclarationAndWritesNothing(t *testing.T) {
	root := verifyReceiptProject(t, "name = \"x\"\n")
	res := RunWith(t, root, Options{NoProjectPath: true}, "verify", "--root", root)
	if res.Code != 2 || res.Stdout != "" {
		t.Fatalf("exit = %d, stdout = %q; want 2 and empty stdout", res.Code, res.Stdout)
	}
	if res.Stderr != "ERROR: no test command declared: set [project].test_command\n" {
		t.Fatalf("stderr = %q", res.Stderr)
	}
	if files := verifyReceiptFiles(root); files != nil {
		t.Fatalf("receipt written on refusal: %v", files)
	}
}

// TestVerifyReceiptRecordsAPassingRunThatTheGateReads pins the success path through
// the binary: exit 0, one summary line, and a receipt file named for HEAD.
func TestVerifyReceiptRecordsAPassingRunThatTheGateReads(t *testing.T) {
	root := verifyReceiptProject(t, "test_command = \"true\"\n")
	head := verifyReceiptHead(t, root)
	res := RunWith(t, root, Options{NoProjectPath: true}, "verify", "--root", root)
	if res.Code != 0 || res.Stderr != "" {
		t.Fatalf("exit = %d, stderr = %q; want 0 and empty stderr", res.Code, res.Stderr)
	}
	receipt := filepath.Join(root, ".git", "ai-specs", "verify", head+".json")
	want := "verify: true (scope .): exit 0\nverify: receipt " + receipt + "\n"
	if res.Stdout != want {
		t.Fatalf("stdout = %q, want %q", res.Stdout, want)
	}
	if _, err := os.Stat(receipt); err != nil {
		t.Fatalf("receipt not written: %v", err)
	}
}

// TestVerifyReceiptFailingCommandExitsOneAndStillRecords pins the failure path: exit
// 1, the failing exit code in the summary and the receipt, and the next command runs.
func TestVerifyReceiptFailingCommandExitsOneAndStillRecords(t *testing.T) {
	root := verifyReceiptProject(t, "test_command = [\"exit 4\", \"echo still-ran\"]\n")
	res := RunWith(t, root, Options{NoProjectPath: true}, "verify", "--root", root)
	if res.Code != 1 {
		t.Fatalf("exit = %d, want 1", res.Code)
	}
	if !strings.Contains(res.Stdout, "verify: exit 4 (scope .): exit 4\n") {
		t.Fatalf("stdout = %q, want the failing summary line", res.Stdout)
	}
	if !strings.Contains(res.Output(), "still-ran") {
		t.Fatalf("output = %q, want the later command to run", res.Output())
	}
	if ok, _ := regexp.MatchString(`"exit_code": 4`, readReceipt(t, root)); !ok {
		t.Fatal("receipt does not record exit_code 4")
	}
}

func readReceipt(t *testing.T, root string) string {
	t.Helper()
	files := verifyReceiptFiles(root)
	if len(files) != 1 {
		t.Fatalf("receipt files = %v, want exactly one", files)
	}
	data, err := os.ReadFile(filepath.Join(root, ".git", "ai-specs", "verify", files[0]))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
