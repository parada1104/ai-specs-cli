package cli

import (
	"fmt"
	"io"
)

// writeInitNextSteps is the one thing left to do after init: the rest of the
// setup belongs to the coding agent.
func writeInitNextSteps(target string, stdout io.Writer) {
	fmt.Fprintf(stdout, "\n✓ ai-specs initialized at %s\n", target)
	fmt.Fprintln(stdout, "\nNext: open your agent in this folder and tell it: run `ai-specs guide init` and follow it")
}
