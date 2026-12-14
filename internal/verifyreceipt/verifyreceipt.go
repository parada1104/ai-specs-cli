// Package verifyreceipt is the verify receipt store: `ai-specs verify` runs the
// declared test commands (testcmd) at HEAD and records each exit code in
// <git-common-dir>/ai-specs/verify/<head_sha>.json. The pre-merge gates read the
// receipt for HEAD instead of grading self-reported `## Verification` rows.
//
// The file carries no timestamps, so the same inputs produce the same bytes, and
// it is written atomically (temp file plus rename).
package verifyreceipt

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/testcmd"
	shared "ai-specs.dev/worktree-gate/shared"
)

// KindTest is the only receipt kind: a declared test command.
const KindTest = "test"

// Receipt is one command's recorded result at one HEAD.
type Receipt struct {
	Kind     string `json:"kind"`
	Scope    string `json:"scope"`
	Cmd      string `json:"cmd"`
	ExitCode int    `json:"exit_code"`
	HeadSHA  string `json:"head_sha"`
}

// File is the on-disk receipt for one HEAD.
type File struct {
	HeadSHA  string    `json:"head_sha"`
	Receipts []Receipt `json:"receipts"`
}

// Verdict is the gate's answer: OK, or the precise reason it is not.
type Verdict struct {
	OK     bool
	Reason string
}

// Head resolves HEAD of the repository at root. It fails outside a repository and
// in a repository without a commit, which cannot be certified.
func Head(root string) (string, error) {
	if shared.GitCommonDir(root) == "" {
		return "", errors.New("not a git repository")
	}
	out, err := exec.Command("git", "-C", root, "rev-parse", "--verify", "HEAD").Output()
	if err != nil {
		return "", errors.New("no HEAD commit")
	}
	return strings.TrimSpace(string(out)), nil
}

// Dir is the receipt directory of the repository at root.
func Dir(root string) string {
	return filepath.Join(shared.GitCommonDir(root), "ai-specs", "verify")
}

// Path is the receipt file for one HEAD of the repository at root.
func Path(root, head string) string {
	return filepath.Join(Dir(root), head+".json")
}

// Write records the receipts for head and returns the file path. The bytes depend
// only on the inputs, and the file replaces any earlier one atomically.
func Write(root, head string, receipts []Receipt) (string, error) {
	data, err := json.MarshalIndent(File{HeadSHA: head, Receipts: receipts}, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	dir := Dir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".verify-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	path := Path(root, head)
	if err := os.Rename(tmp.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}

// Check grades the receipt for HEAD against the declared commands. It passes only
// when the file exists for HEAD, its (scope, cmd) list equals the declared list in
// order, and every entry exits 0.
func Check(root string, want []testcmd.Command) Verdict {
	if len(want) == 0 {
		return Verdict{Reason: "no test command declared: set [project].test_command"}
	}
	head, err := Head(root)
	if err != nil {
		return Verdict{Reason: "cannot certify HEAD: " + err.Error()}
	}
	data, err := os.ReadFile(Path(root, head))
	if errors.Is(err, os.ErrNotExist) {
		return Verdict{Reason: "missing receipt for " + head}
	}
	if err != nil {
		return Verdict{Reason: "unreadable receipt for " + head + ": " + err.Error()}
	}
	var file File
	if err := json.Unmarshal(data, &file); err != nil || file.HeadSHA != head || !wellFormed(data, head) {
		return Verdict{Reason: "missing receipt for " + head + " (the file for it is malformed)"}
	}
	if !sameCommands(file.Receipts, want) {
		return Verdict{Reason: "stale: declared commands changed since the receipt for " + head}
	}
	for _, receipt := range file.Receipts {
		if receipt.ExitCode != 0 {
			return Verdict{Reason: fmt.Sprintf("failing `%s` exit %d%s",
				receipt.Cmd, receipt.ExitCode, inScope(receipt.Scope))}
		}
	}
	return Verdict{OK: true}
}

// wellFormed requires every entry to carry an explicit exit_code, this HEAD's
// sha and the test kind, so a partial entry never reads as a passing exit 0.
func wellFormed(data []byte, head string) bool {
	var raw struct {
		Receipts []struct {
			Kind     string `json:"kind"`
			ExitCode *int   `json:"exit_code"`
			HeadSHA  string `json:"head_sha"`
		} `json:"receipts"`
	}
	if json.Unmarshal(data, &raw) != nil {
		return false
	}
	for _, entry := range raw.Receipts {
		if entry.ExitCode == nil || entry.HeadSHA != head || entry.Kind != KindTest {
			return false
		}
	}
	return true
}

// sameCommands compares the receipts' (scope, cmd) list with the declared one.
func sameCommands(receipts []Receipt, want []testcmd.Command) bool {
	if len(receipts) != len(want) {
		return false
	}
	for i := range want {
		if receipts[i].Scope != want[i].Scope || receipts[i].Cmd != want[i].Cmd {
			return false
		}
	}
	return true
}

// inScope names a non-root scope in a failure reason.
func inScope(scope string) string {
	if scope == testcmd.RootScope {
		return ""
	}
	return " (in " + scope + ")"
}

// Run executes every command with sh -c in its scope directory, streaming its
// output to stdout and stderr, and returns one receipt per command in order. A
// failure does not stop the rest. A command that cannot start records exit 127.
func Run(root, head string, cmds []testcmd.Command, stdout, stderr io.Writer) []Receipt {
	receipts := make([]Receipt, 0, len(cmds))
	for _, command := range cmds {
		dir := root
		if command.Scope != testcmd.RootScope {
			dir = filepath.Join(root, command.Scope)
		}
		cmd := exec.Command("sh", "-c", command.Cmd)
		cmd.Dir = dir
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				code = exitErr.ExitCode()
			} else {
				fmt.Fprintf(stderr, "verify: cannot run %q in %s: %v\n", command.Cmd, dir, err)
				code = 127
			}
		}
		receipts = append(receipts, Receipt{Kind: KindTest, Scope: command.Scope,
			Cmd: command.Cmd, ExitCode: code, HeadSHA: head})
	}
	return receipts
}

// Failed counts the receipts whose command did not exit 0.
func Failed(receipts []Receipt) int {
	failed := 0
	for _, receipt := range receipts {
		if receipt.ExitCode != 0 {
			failed++
		}
	}
	return failed
}

// Encode is the receipt file's bytes for stdout (--json).
func Encode(head string, receipts []Receipt) ([]byte, error) {
	var buf bytes.Buffer
	data, err := json.MarshalIndent(File{HeadSHA: head, Receipts: receipts}, "", "  ")
	if err != nil {
		return nil, err
	}
	buf.Write(data)
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}
