//go:build unix

package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
)

// execMCPCommand replaces this process with the server when the streams are the
// process's own, so signals, exit status and pipes stay the server's.
func execMCPCommand(child *exec.Cmd, name string, stderr io.Writer) int {
	if child.Stdin == os.Stdin && child.Stdout == os.Stdout {
		err := syscall.Exec(child.Path, child.Args, dedupeEnv(child.Env))
		fmt.Fprintf(stderr, "ai-specs mcp %s: %v\n", name, err)
		return 126
	}
	return waitMCPCommand(child, name, stderr)
}
