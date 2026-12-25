package cli

import (
	"fmt"
	"io"
	"slices"
)

// planBuildGateUsage is the verb's help text.
const planBuildGateUsage = `Usage: ai-specs plan-build-gate [--format antigravity]

Does nothing and exits 0. The plan-build-flow recipe is retired; the verb stays for the
projects whose installed hooks still call it. Run 'ai-specs sync' in the project to
remove those hooks.

Options:
  --format <name>  Output format: antigravity (prints an allow decision)
  --help, -h       Show this help
`

// runPlanBuildGate allows every write. A project that has not synced since the recipe
// was retired still runs this as a pre-tool-use hook, where any other exit code would
// block its agent, so no argument is refused either.
func runPlanBuildGate(args []string, stdin io.Reader, stdout io.Writer) int {
	if slices.Contains(args, "--help") || slices.Contains(args, "-h") {
		fmt.Fprint(stdout, planBuildGateUsage)
		return 0
	}
	// The host writes the event before it reads the answer: leaving it unread could
	// close the pipe under it.
	_, _ = io.Copy(io.Discard, stdin)
	if format, _, err := extractHookFormat(args); err == nil && format == "antigravity" {
		return writeAntigravityDecision(stdout, "allow", "")
	}
	return 0
}

// runRetiredPlanningVerb answers a verb that left with the plan-build-flow recipe: a
// project whose instructions predate the retirement still names them.
func runRetiredPlanningVerb(verb string, stderr io.Writer) int {
	fmt.Fprintf(stderr, "ai-specs %s: retired with the plan-build-flow recipe; nothing replaces it. "+
		"Run 'ai-specs sync' to refresh the project's instructions.\n", verb)
	return 2
}
