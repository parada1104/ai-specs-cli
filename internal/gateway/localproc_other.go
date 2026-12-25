//go:build !unix

package gateway

import (
	"errors"
	"os/exec"
)

var errLocalUnsupported = errors.New(`mcp-gateway: runtime "local" is supported on Linux and macOS only`)

func startDetached(*exec.Cmd, string) error { return errLocalUnsupported }

func localRunning(string, string) bool { return false }

func stopLocal(string) error { return nil }
