package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// PTYStage is one step of the scripted conversation with the child.
// An empty Marker fires immediately; otherwise the payload is written once the
// marker appears in the output produced after the previous stage fired.
type PTYStage struct {
	Marker  string
	Payload string
}

// PTYSpec describes one run under a pseudo-terminal.
type PTYSpec struct {
	Argv    []string
	Dir     string
	Home    string // isolated install root, passed as AI_SPECS_HOME
	TmpDir  string // TMPDIR for the child, and the parent of HOME
	Env     map[string]string
	Stages  []PTYStage
	Timeout time.Duration
}

// PTYResult is the child's exit code and everything it wrote to the terminal.
type PTYResult struct {
	Code   int
	Output string
}

// ptySettle is how long the harness waits between seeing a marker and writing
// the answer, so the child is actually blocked on the prompt rather than about
// to redraw it. The Python helper used the same 150ms.
const ptySettle = 150 * time.Millisecond

// RunPTY drives argv under a real pseudo-terminal.
//
// It mirrors tests/test_init_tui.py::_spawn_pty: the child owns the terminal as
// its controlling tty, stages fire in order, and every marker search resumes
// after the previous marker so a marker that arrived in the same chunk is still
// answered instead of being skipped.
func RunPTY(t *testing.T, spec PTYSpec) PTYResult {
	t.Helper()

	master, slave, err := openPTY()
	if err != nil {
		t.Skipf("no pseudo-terminal on this platform: %v", err)
	}
	if err := setWindowSize(slave, 40, 120); err != nil {
		_ = master.Close()
		_ = slave.Close()
		t.Fatalf("setting the pty window size: %v", err)
	}

	timeout := spec.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	cmd := exec.Command(spec.Argv[0], spec.Argv[1:]...)
	cmd.Dir = spec.Dir
	cmd.Env = ptyEnv(t, spec)
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	// The child becomes a session leader with the pty as its controlling
	// terminal, which is what the wizards and the TUI expect of an interactive
	// run. Stdin is the slave, so its descriptor in the child is 0.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}

	startErr := cmd.Start()
	_ = slave.Close()
	if startErr != nil {
		_ = master.Close()
		t.Fatalf("starting %v under a pty: %v", spec.Argv, startErr)
	}

	type chunk struct {
		data []byte
		err  error
	}
	chunks := make(chan chunk, 256)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, readErr := master.Read(buf)
			if n > 0 {
				chunks <- chunk{data: append([]byte(nil), buf[:n]...)}
			}
			if readErr != nil {
				chunks <- chunk{err: readErr}
				return
			}
		}
	}()

	waited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(waited)
	}()

	var out []byte
	deadline := time.Now().Add(timeout)
	stage := 0
	searchFrom := 0
	exited := false
	terminalClosed := false

	for {
		if time.Now().After(deadline) {
			if !exited {
				_ = cmd.Process.Kill()
				<-waited
			}
			_ = master.Close()
			t.Fatalf("pty run timed out after %s; output:\n%s", timeout, out)
		}

		// Fire every stage whose marker is already present. A stage that fires
		// moves searchFrom past its marker, which is the correction that keeps
		// a second marker delivered in the same chunk from being lost.
		for stage < len(spec.Stages) {
			current := spec.Stages[stage]
			if current.Marker == "" {
				time.Sleep(ptySettle)
				if _, writeErr := master.Write([]byte(current.Payload)); writeErr != nil {
					terminalClosed = true
					break
				}
				stage++
				searchFrom = len(out)
				continue
			}
			pos := strings.Index(string(out[searchFrom:]), current.Marker)
			if pos < 0 {
				break
			}
			time.Sleep(ptySettle)
			if _, writeErr := master.Write([]byte(current.Payload)); writeErr != nil {
				terminalClosed = true
				break
			}
			stage++
			searchFrom += pos + len(current.Marker)
		}

		if exited && terminalClosed {
			break
		}
		if terminalClosed && !exited {
			select {
			case <-waited:
				exited = true
			case <-time.After(200 * time.Millisecond):
			}
			continue
		}

		select {
		case <-waited:
			exited = true
		case c := <-chunks:
			if c.err != nil {
				terminalClosed = true
			} else {
				out = append(out, c.data...)
			}
		case <-time.After(200 * time.Millisecond):
		}

		// Once the child is gone, give the reader one short grace window to
		// deliver the tail it still holds, then stop waiting on it.
		if exited && !terminalClosed {
			select {
			case c := <-chunks:
				if c.err != nil {
					terminalClosed = true
				} else {
					out = append(out, c.data...)
				}
			case <-time.After(150 * time.Millisecond):
				terminalClosed = true
			}
		}
	}

	_ = master.Close()
	if !exited {
		_ = cmd.Process.Kill()
		<-waited
	}

	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return PTYResult{Code: code, Output: string(out)}
}

// ptyEnv builds the same hermetic environment RunWith uses, so an interactive
// run cannot reach the developer's real HOME or a shared cache.
func ptyEnv(t *testing.T, spec PTYSpec) []string {
	t.Helper()
	tmp := spec.TmpDir
	if tmp == "" {
		tmp = TempDir(t)
	}
	home := spec.Home
	if home == "" {
		home = isolatedHomeIn(t, TempDir(t), true)
	}
	homeDir := filepath.Join(tmp, "home")
	mustMkdir(t, homeDir)

	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + homeDir,
		"TMPDIR=" + tmp,
		"AI_SPECS_HOME=" + home,
		"AI_SPECS_NO_NETWORK=1",
		"LC_ALL=C",
		"LANG=C",
		"TERM=xterm-256color",
	}
	for key, value := range spec.Env {
		env = append(env, key+"="+value)
	}
	return env
}
