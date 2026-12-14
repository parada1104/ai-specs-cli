package verifyreceipt

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/testcmd"
)

// gitRepo is a temp repository with one commit; it returns the root and HEAD.
func gitRepo(t *testing.T) (string, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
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
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "a.txt")
	run("commit", "-q", "-m", "init")
	return root, run("rev-parse", "HEAD")
}

var declared = []testcmd.Command{{Scope: ".", Cmd: "go test ./..."}, {Scope: "web", Cmd: "npm test"}}

func receiptsFor(head string, exits ...int) []Receipt {
	out := make([]Receipt, 0, len(exits))
	for i, exit := range exits {
		out = append(out, Receipt{Kind: "test", Scope: declared[i].Scope, Cmd: declared[i].Cmd,
			ExitCode: exit, HeadSHA: head})
	}
	return out
}

// TestWriteIsDeterministicAtTheGitCommonDir pins the store: one JSON file per
// HEAD under <git-common-dir>/ai-specs/verify/, with no timestamps, so the same
// inputs produce byte-identical files.
func TestWriteIsDeterministicAtTheGitCommonDir(t *testing.T) {
	root, head := gitRepo(t)
	path, err := Write(root, head, receiptsFor(head, 0, 0))
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	want := filepath.Join(root, ".git", "ai-specs", "verify", head+".json")
	if path != want {
		t.Fatalf("path = %s, want %s", path, want)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON := `{
  "head_sha": "` + head + `",
  "receipts": [
    {
      "kind": "test",
      "scope": ".",
      "cmd": "go test ./...",
      "exit_code": 0,
      "head_sha": "` + head + `"
    },
    {
      "kind": "test",
      "scope": "web",
      "cmd": "npm test",
      "exit_code": 0,
      "head_sha": "` + head + `"
    }
  ]
}
`
	if string(got) != wantJSON {
		t.Fatalf("receipt bytes:\n%s\nwant:\n%s", got, wantJSON)
	}
	if _, err := Write(root, head, receiptsFor(head, 0, 0)); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(path)
	if !bytes.Equal(got, again) {
		t.Fatal("a second identical write changed the bytes")
	}
}

func TestCheckPassesOnlyWhenEveryEntryExitsZeroAndTheListMatches(t *testing.T) {
	root, head := gitRepo(t)
	if _, err := Write(root, head, receiptsFor(head, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if v := Check(root, declared); !v.OK || v.Reason != "" {
		t.Fatalf("Check = %+v, want OK", v)
	}
}

func TestCheckReportsEachPreciseReason(t *testing.T) {
	root, head := gitRepo(t)

	if v := Check(root, declared); v.OK || v.Reason != "missing receipt for "+head {
		t.Fatalf("missing: Check = %+v, want reason %q", v, "missing receipt for "+head)
	}

	if _, err := Write(root, head, receiptsFor(head, 0, 1)); err != nil {
		t.Fatal(err)
	}
	if v := Check(root, declared); v.OK || v.Reason != "failing `npm test` exit 1 (in web)" {
		t.Fatalf("failing: Check = %+v", v)
	}

	if _, err := Write(root, head, receiptsFor(head, 0, 0)); err != nil {
		t.Fatal(err)
	}
	changed := []testcmd.Command{{Scope: ".", Cmd: "go test ./..."}, {Scope: "web", Cmd: "pnpm test"}}
	if v := Check(root, changed); v.OK || v.Reason != "stale: declared commands changed since the receipt for "+head {
		t.Fatalf("stale: Check = %+v", v)
	}
}

func TestCheckRefusesWithoutADeclaration(t *testing.T) {
	root, _ := gitRepo(t)
	if v := Check(root, nil); v.OK || v.Reason != "no test command declared: set [project].test_command" {
		t.Fatalf("Check = %+v", v)
	}
}

// TestRunExecutesEveryCommandInItsScopeAndKeepsGoing pins the runner: commands
// run with sh -c in their scope directory, a failure does not stop the rest, and
// each exit code is recorded.
func TestRunExecutesEveryCommandInItsScopeAndKeepsGoing(t *testing.T) {
	root, head := gitRepo(t)
	if err := os.MkdirAll(filepath.Join(root, "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmds := []testcmd.Command{
		{Scope: ".", Cmd: "exit 3"},
		{Scope: "web", Cmd: "pwd"},
	}
	var stdout, stderr bytes.Buffer
	receipts := Run(root, head, cmds, &stdout, &stderr)
	if len(receipts) != 2 || receipts[0].ExitCode != 3 || receipts[1].ExitCode != 0 {
		t.Fatalf("receipts = %+v, want exit 3 then 0", receipts)
	}
	if receipts[0].HeadSHA != head || receipts[0].Kind != "test" || receipts[0].Scope != "." {
		t.Fatalf("first receipt = %+v", receipts[0])
	}
	want := filepath.Join(root, "web") + "\n"
	if stdout.String() != want {
		t.Fatalf("stdout = %q, want %q (the scope directory)", stdout.String(), want)
	}
}

// TestCheckRejectsMalformedReceiptEntries: an entry with no exit_code, another
// HEAD's sha, or a foreign kind certifies nothing.
func TestCheckRejectsMalformedReceiptEntries(t *testing.T) {
	root, head := gitRepo(t)
	want := []testcmd.Command{{Scope: ".", Cmd: "true"}}
	if err := os.MkdirAll(Dir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"omitted exit_code": `{"head_sha":"` + head + `","receipts":[{"kind":"test","scope":".","cmd":"true","head_sha":"` + head + `"}]}`,
		"entry head_sha":    `{"head_sha":"` + head + `","receipts":[{"kind":"test","scope":".","cmd":"true","exit_code":0,"head_sha":"` + strings.Repeat("0", 40) + `"}]}`,
		"unexpected kind":   `{"head_sha":"` + head + `","receipts":[{"kind":"other","scope":".","cmd":"true","exit_code":0,"head_sha":"` + head + `"}]}`,
	}
	for name, body := range cases {
		if err := os.WriteFile(Path(root, head), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if v := Check(root, want); v.OK || !strings.Contains(v.Reason, "malformed") {
			t.Errorf("%s: verdict %+v, want a malformed refusal", name, v)
		}
	}
}
