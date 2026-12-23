package cli

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

func waitMCPCommand(child *exec.Cmd, name string, stderr io.Writer) int {
	child.Env = dedupeEnv(child.Env)
	err := child.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit) && exit.ExitCode() >= 0:
		return exit.ExitCode()
	}
	fmt.Fprintf(stderr, "ai-specs mcp %s: %v\n", name, err)
	return 1
}

// dedupeEnv keeps the last value of each variable: exec passes duplicates
// through, and which one a program reads is up to its runtime.
func dedupeEnv(environ []string) []string {
	last := make(map[string]int, len(environ))
	for i, entry := range environ {
		name, _, _ := strings.Cut(entry, "=")
		last[name] = i
	}
	out := make([]string, 0, len(last))
	for i, entry := range environ {
		if name, _, _ := strings.Cut(entry, "="); last[name] == i {
			out = append(out, entry)
		}
	}
	return out
}
