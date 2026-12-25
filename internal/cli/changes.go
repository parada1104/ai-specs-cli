package cli

// The `changes` family remainder: its usage and its unknown-subcommand answer. Each
// verb lives in its own file, and the root dispatcher has none of them of its own.

import (
	"fmt"
	"io"
	"strings"
)

// changesUsage is the family's own usage, printed on stdout for --help/-h/help
// and on stderr after the bare `changes`.
const changesUsage = `Usage: ai-specs changes <subcommand> [args]
Subcommands:
  prepush --root <repo-root>
                             Observe a push for the tracker (the pre-push hook's entry point)
  status --root <repo-root> [--json] [--explain] [--ledger worktree|tracker]
                             Report the phase and what comes next (read-only)
  next --root <repo-root> [--json]
                             Print the one next step
  target --root <repo-root> [--set <branch> [--reason <text>]]
                             Record, or override, the branch this worktree integrates into
  tracker --root <repo-root> [--checkpoint <name>]
          [--link <id> [--url <url>] [--state <state>] [--provider-json <json>]]
          [--skip] [--decide <choice>] [--close [--branch <name>] [--base <branch>] [--merged-sha <sha>]]
          [--abandon [--branch <name>] --reason <text>]
          [--coverage | --observe-pr] [--json]
                             Record the tracker answer once, or report the checkpoint
Run 'ai-specs changes prepush --help' for full options.
Run 'ai-specs changes status --help' for full options.
Run 'ai-specs changes next --help' for full options.
Run 'ai-specs changes target --help' for full options.
Run 'ai-specs changes tracker --help' for full options.
`

// optionShaped keeps a flag from being read as the value of the flag before it.
func optionShaped(arg string) bool { return strings.HasPrefix(arg, "-") && arg != "-" }

// runChangesDispatch is the family remainder: help on stdout, usage on stderr
// for the bare verb, and the unknown-subcommand pair.
func runChangesDispatch(args []string, stdout, stderr io.Writer) int {
	subcmd := ""
	if len(args) > 0 {
		subcmd = args[0]
	}
	switch subcmd {
	case "--help", "-h", "help":
		fmt.Fprint(stdout, changesUsage)
		return 0
	case "":
		fmt.Fprint(stderr, changesUsage)
		return 2
	case "archive", "finish", "workstream":
		return runRetiredPlanningVerb("changes "+subcmd, stderr)
	default:
		fmt.Fprintf(stderr, "ai-specs changes: unknown subcommand '%s'\n", subcmd)
		fmt.Fprintln(stderr, "Run 'ai-specs changes --help' for usage.")
		return 2
	}
}
