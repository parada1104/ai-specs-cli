package cli

import (
	"fmt"
	"io"
	"slices"

	"ai-specs.dev/ai-specs/internal/machine"
	"ai-specs.dev/ai-specs/internal/sync"
)

// writeInitNextSteps is the one thing left to do after init: the rest of the
// setup belongs to the coding agent. It says what to type in the project's agents
// that have the global skill; any other agent runs the guide.
func writeInitNextSteps(target, home, tomlPath string, stdout io.Writer) {
	fmt.Fprintf(stdout, "\n✓ ai-specs initialized at %s\n", target)
	var ready []machine.Use
	if env, err := machine.NewEnv(home); err == nil {
		enabled := sync.EnabledAgents(tomlPath)
		uses, _ := machine.Installed(env) // a damaged setup.json is setup's to report
		for _, use := range uses {
			if slices.Contains(enabled, use.Agent) {
				ready = append(ready, use)
			}
		}
	}
	if len(ready) == 0 {
		fmt.Fprintln(stdout, "\nNext: open your agent in this folder and tell it: run `ai-specs guide init` and follow it")
		return
	}
	fmt.Fprintln(stdout, "\nNext: open your agent in this folder and type:")
	for _, use := range ready {
		fmt.Fprintf(stdout, "  %-12s %s\n", use.Agent, use.Text)
	}
}
