package cli

// `changes prepush` is the entry point of the managed pre-push hook. It never blocks.

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/project"
)

const changesPrepushUsage = `Usage: ai-specs changes prepush --root <repo-root>

The pre-push hook's entry point. When the managed hook invokes it, stdin carries the
pushed refs and the verb runs a read-only advisory tracker grade for the pushed change
branch (skipping workstreams and the integration branch). It never opens a ledger row,
fabricates a provider item or records an opt-out, and it never blocks a push.

Options:
  --root <path>   Repository root (never the process cwd). Required
  --json          Print an empty JSON list; kept for existing hooks
  --strict, --change <name>
                  Accepted for existing hooks; they change nothing
`

// runChangesPrepush observes the push for the tracker when the managed hook calls it.
func runChangesPrepush(home string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	usageError := func(message string) int {
		fmt.Fprintln(stderr, message)
		fmt.Fprintln(stderr, "Run 'ai-specs changes prepush --help' for usage.")
		return 2
	}
	root := ""
	asJSON := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			fmt.Fprint(stdout, changesPrepushUsage)
			return 0
		case arg == "--root" || arg == "--change":
			if i+1 >= len(args) {
				return usageError("ERROR: " + arg + " requires a value")
			}
			i++
			if arg == "--root" {
				root = args[i]
			}
		case strings.HasPrefix(arg, "--root="):
			root = strings.TrimPrefix(arg, "--root=")
		case arg == "--json":
			asJSON = true
		case arg == "--strict" || strings.HasPrefix(arg, "--change="):
		case strings.HasPrefix(arg, "-"):
			return usageError(fmt.Sprintf("ERROR: unknown flag '%s'", arg))
		default:
			return usageError("ERROR: changes prepush takes no positional argument")
		}
	}
	if root == "" {
		return usageError("ERROR: --root is required")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintf(stderr, "changes prepush: %s\n", err)
		return 1
	}
	if os.Getenv("WORKTREE_FLOW_PRE_PUSH_RUNNING") == "1" {
		prepushObserveTracker(home, abs, stdin, stderr)
	}
	if asJSON {
		fmt.Fprintln(stdout, "[]")
	}
	return 0
}

// prepushObserveTracker runs a read-only advisory tracker grade when the hook's
// stdin shows the checked-out change branch being pushed to a branch ref. It
// skips workstreams and the declared integration branch and never opens a ledger row.
func prepushObserveTracker(home, root string, stdin io.Reader, stderr io.Writer) {
	branch := project.Branch(root)
	if branch == "" || stdin == nil {
		return
	}
	if trackerGateIsIntegration(root) || trackerGateWorkstream(root) {
		return
	}
	head, ok := coverageGit(root, "rev-parse", "--verify", "HEAD")
	if !ok {
		return
	}
	head = strings.TrimSpace(head)
	scanner := bufio.NewScanner(stdin)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 {
			continue
		}
		localRef, localOID, remoteRef := fields[0], fields[1], fields[2]
		if !strings.HasPrefix(remoteRef, "refs/heads/") || localOID != head {
			continue
		}
		if localRef != "HEAD" && localRef != "@" && localRef != "refs/heads/"+branch {
			continue
		}
		trackerGateGrade(home, "pr-review", root, "", strings.NewReader(""), io.Discard, stderr)
		return
	}
}
