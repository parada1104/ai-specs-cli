package cli

// `ai-specs changes next --root <repo-root> [--json]` .
//
// The verb is the one-step projection of `changes status`: it collects the same facts,
// derives the same phase and prints only what a session needs to act — the next step
// and every unknown fact. The exit is `status`'s, so a caller can gate on either verb.

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// changesNextUsage is the verb's own usage.
const changesNextUsage = `Usage: ai-specs changes next --root <repo-root> [--json]

Print the one next step this worktree has and every unknown fact behind that answer. It
composes on 'ai-specs changes status' and is read-only: it writes no ledger file, no
backup, no creation token and no declaration.

Exit: 0 the next step is available; 3 a fact the answer needs is unknown. Usage errors
keep the family's 2.

Options:
  --root <path>       Resolved repository root. Required.
  --json              Print one JSON object: phase, next and unknown.
  --help, -h          Show this help
`

// changesNextArgs is the verb's parsed request.
type changesNextArgs struct {
	root   string
	asJSON bool
}

// parseChangesNext is the verb's argument contract, in the family's shape.
func parseChangesNext(args []string, stdout, stderr io.Writer) (changesNextArgs, int, bool) {
	request := changesNextArgs{}
	usageError := func(message string) (changesNextArgs, int, bool) {
		fmt.Fprintln(stderr, message)
		fmt.Fprintln(stderr, "Run 'ai-specs changes next --help' for usage.")
		return request, 2, true
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			fmt.Fprint(stdout, changesNextUsage)
			return request, 0, true
		case arg == "--root":
			if i+1 >= len(args) || optionShaped(args[i+1]) {
				return usageError("ERROR: --root requires a value")
			}
			i++
			request.root = args[i]
		case strings.HasPrefix(arg, "--root="):
			request.root = strings.TrimPrefix(arg, "--root=")
		case arg == "--json":
			request.asJSON = true
		case strings.HasPrefix(arg, "-"):
			return usageError("ERROR: unknown flag: " + arg)
		default:
			return usageError("ERROR: unexpected positional argument: " + arg)
		}
	}
	if request.root == "" {
		return usageError("ERROR: missing required option: --root")
	}
	return request, 0, false
}

// changesNextReport is the `--json` shape. Unknown is always an array, so a host never
// has to tell null from empty.
type changesNextReport struct {
	Phase   string   `json:"phase"`
	Next    string   `json:"next"`
	Unknown []string `json:"unknown"`
}

// runChangesNext collects the facts once, prints the next step and returns its exit.
func runChangesNext(args []string, stdout, stderr io.Writer) int {
	request, status, stop := parseChangesNext(args, stdout, stderr)
	if stop {
		return status
	}
	report := collectStatus(request.root, "")
	report.Next = statusNext(report)
	relayStatusNotes(report, stderr, "changes next")
	if request.asJSON {
		encoded, err := json.Marshal(changesNextReport{
			Phase: report.Phase, Next: report.Next, Unknown: report.Unknown,
		})
		if err != nil {
			fmt.Fprintf(stderr, "changes next: cannot encode the report: %s\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s\n", encoded)
		return statusExitCode(report)
	}
	fmt.Fprint(stdout, nextLines(report))
	return statusExitCode(report)
}

// nextLines is the human answer: the step, the branch it integrates into and every
// unknown fact behind it.
func nextLines(report statusReport) string {
	var out strings.Builder
	fmt.Fprintf(&out, "next: %s\n", report.Next)
	fmt.Fprintf(&out, "target: %s (%s)\n", targetValue(report.Target), report.TargetSource)
	for _, unknown := range report.Unknown {
		fmt.Fprintf(&out, "unknown: %s\n", unknown)
	}
	return out.String()
}
