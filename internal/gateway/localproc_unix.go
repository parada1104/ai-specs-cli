//go:build unix

package gateway

// A service's pid file is also its liveness lock: the child inherits the locked
// descriptor, so the lock is held exactly while it runs. A reused pid or a
// reboot can therefore never make ai-specs signal an unrelated process.

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// startDetached starts cmd in its own session so it outlives this command.
func startDetached(cmd *exec.Cmd, pidPath string) error {
	file, err := os.OpenFile(pidPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("%s is locked by a running process: %w", pidPath, err)
	}
	cmd.ExtraFiles = []*os.File{file}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := file.Truncate(0); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(file, cmd.Process.Pid); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // reaps it if it exits while we wait
	return nil
}

func localRunning(home, name string) bool {
	file, err := os.Open(localPIDFile(home, name))
	if err != nil {
		return false
	}
	defer file.Close()
	// Closing the file releases the lock this probe may take.
	return syscall.Flock(int(file.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) != nil
}

// stopLocal ends both process groups and waits until they are gone.
func stopLocal(home string) error {
	for _, name := range localProcesses {
		if !localRunning(home, name) {
			continue
		}
		raw, err := os.ReadFile(localPIDFile(home, name))
		if err != nil {
			return err
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil || pid <= 1 {
			return fmt.Errorf("mcp-gateway: unreadable pid file %s", localPIDFile(home, name))
		}
		for _, signal := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
			_ = syscall.Kill(-pid, signal)
			for deadline := time.Now().Add(10 * time.Second); localRunning(home, name) && time.Now().Before(deadline); {
				time.Sleep(100 * time.Millisecond)
			}
			if !localRunning(home, name) {
				break
			}
		}
		if localRunning(home, name) {
			return fmt.Errorf("mcp-gateway: the %s (pid %d) did not stop", name, pid)
		}
	}
	return nil
}
