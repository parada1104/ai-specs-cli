package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/sync"
)

const briefUsage = `Usage: ai-specs brief check [path]

Show who maintains AGENTS.md and which of its lines are only there: the ones that
ai-specs.toml and the enabled recipes would not generate. Writes nothing.

Exit status: 0 nothing would be lost, 1 some lines are only in AGENTS.md, 2 error.
`

// runBrief serves the `brief` family; check is its only verb.
func runBrief(args []string, home string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, briefUsage)
		return 2
	}
	if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, briefUsage)
		return 0
	}
	if args[0] != "check" {
		fmt.Fprintf(stderr, "ai-specs brief: unknown subcommand '%s'\n%s", args[0], briefUsage)
		return 2
	}
	root := "."
	for i, arg := range args[1:] {
		switch {
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, briefUsage)
			return 0
		case strings.HasPrefix(arg, "-") || i > 0:
			fmt.Fprintf(stderr, "ai-specs brief check: unexpected argument: %s\n", arg)
			return 2
		default:
			root = arg
		}
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintf(stderr, "ERROR: %v\n", err)
		return 2
	}
	return sync.CheckBrief(abs, home, stdout, stderr)
}
