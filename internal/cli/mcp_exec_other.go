//go:build !unix

package cli

import (
	"io"
	"os/exec"
)

func execMCPCommand(child *exec.Cmd, name string, stderr io.Writer) int {
	return waitMCPCommand(child, name, stderr)
}
