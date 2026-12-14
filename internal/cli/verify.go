package cli

// `ai-specs verify --root <r> [--json]` (ROB-10 T3): runs every declared test
// command at HEAD and records the result as the HEAD receipt the pre-merge gates
// read. It refuses, writing nothing, when there is nothing to certify: no
// declaration, an invalid declaration, no git HEAD, or tracked changes.

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/testcmd"
	"ai-specs.dev/ai-specs/internal/verifyreceipt"
)

const verifyUsage = `Usage: ai-specs verify --root <repo-root> [--json]

Run every declared test command ([project].test_command, and the subrepo
[project.test_commands]) with sh -c in its scope directory, and record each exit
code as the receipt for HEAD under <git-common-dir>/ai-specs/verify/<head>.json.
The pre-merge gates read that receipt in place of the change's own evidence rows.

A receipt certifies a committed HEAD, so the command refuses, writing nothing,
when the repository has no HEAD or tracked changes are uncommitted.

Options:
  --root <path>   Repository root whose manifest declares the commands. Required
  --json          Print the receipt JSON on stdout; command output goes to stderr

Exit: 0 when every command exits 0, 1 when any fails (the receipt is still
written), 2 for a usage error or a refusal (nothing written).
`

// runVerify is the verb's own grammar and reporting.
func runVerify(args []string, stdout, stderr io.Writer) int {
	root := ""
	asJSON := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			fmt.Fprint(stdout, verifyUsage)
			return 0
		case arg == "--root":
			if i+1 >= len(args) {
				return verifyRefuse(stderr, "ERROR: --root requires a value")
			}
			i++
			root = args[i]
		case strings.HasPrefix(arg, "--root="):
			root = strings.TrimPrefix(arg, "--root=")
		case arg == "--json":
			asJSON = true
		case strings.HasPrefix(arg, "-"):
			return verifyRefuse(stderr, "ERROR: unknown flag: "+arg)
		default:
			return verifyRefuse(stderr, "ERROR: unexpected positional argument: "+arg)
		}
	}
	if root == "" {
		return verifyRefuse(stderr, "ERROR: --root is required (the repository root)")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return verifyRefuse(stderr, "ERROR: "+err.Error())
	}

	cmds, err := testcmd.ResolveAt(abs)
	var missing *config.ManifestNotFoundError
	switch {
	case errors.As(err, &missing):
		cmds = nil
	case err != nil:
		return verifyRefuse(stderr, "ERROR: invalid test command declaration: "+err.Error())
	}
	if len(cmds) == 0 {
		return verifyRefuse(stderr, "ERROR: no test command declared: set [project].test_command")
	}

	head, err := verifyreceipt.Head(abs)
	if err != nil {
		return verifyRefuse(stderr, "ERROR: cannot certify HEAD: "+err.Error())
	}
	if msg := verifyCleanHead(abs, head); msg != "" {
		return verifyRefuse(stderr, msg)
	}

	// --json keeps stdout for the receipt alone: command output moves to stderr.
	commandOut := stdout
	if asJSON {
		commandOut = stderr
	}
	receipts := make([]verifyreceipt.Receipt, 0, len(cmds))
	for _, cmd := range cmds {
		receipts = append(receipts, verifyreceipt.Run(abs, head, []testcmd.Command{cmd}, commandOut, stderr)...)
		if msg := verifyCleanHead(abs, head); msg != "" {
			return verifyRefuse(stderr, msg)
		}
	}
	path, err := verifyreceipt.Write(abs, head, receipts)
	if err != nil {
		return verifyRefuse(stderr, "ERROR: cannot write the verify receipt: "+err.Error())
	}

	if asJSON {
		data, err := verifyreceipt.Encode(head, receipts)
		if err != nil {
			return verifyRefuse(stderr, "ERROR: "+err.Error())
		}
		stdout.Write(data)
	} else {
		for _, receipt := range receipts {
			fmt.Fprintf(stdout, "verify: %s (scope %s): exit %d\n", receipt.Cmd, receipt.Scope, receipt.ExitCode)
		}
		fmt.Fprintf(stdout, "verify: receipt %s\n", path)
	}
	if failed := verifyreceipt.Failed(receipts); failed > 0 {
		fmt.Fprintf(stderr, "verify: %d of %d command(s) failed\n", failed, len(receipts))
		return 1
	}
	return 0
}

// verifyCleanHead confirms HEAD still matches expectedHead and no tracked files
// are dirty. Returns an error message on mismatch or dirty worktree, else "".
func verifyCleanHead(abs, expectedHead string) string {
	curHead, err := verifyreceipt.Head(abs)
	if err != nil {
		return "ERROR: cannot certify HEAD: " + err.Error()
	}
	if curHead != expectedHead {
		return fmt.Sprintf("ERROR: HEAD changed during verify: started at %s, now %s", expectedHead, curHead)
	}
	dirty, err := exec.Command("git", "-C", abs, "status", "--porcelain", "--untracked-files=no").Output()
	if err != nil {
		return "ERROR: cannot read the worktree status: " + err.Error()
	}
	if strings.TrimSpace(string(dirty)) != "" {
		return "ERROR: the worktree has tracked changes: commit them first, because " +
			"a receipt certifies HEAD and a dirty tree cannot be certified"
	}
	return ""
}

// verifyRefuse is the verb's refusal: a message on stderr and exit 2.
func verifyRefuse(stderr io.Writer, message string) int {
	fmt.Fprintln(stderr, message)
	return 2
}
