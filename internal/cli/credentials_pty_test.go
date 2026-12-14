//go:build darwin || linux

// ROB-3 R2 item 1: `ai-specs credentials set` decides hidden input from stdin alone.
// These tests drive the real verb with a pseudo-terminal as stdin and stdout/stderr
// redirected to files, and check that the typed value never comes back on the
// terminal and that a terminal which cannot be hidden stores nothing.

package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"ai-specs.dev/ai-specs/internal/credentials"
	"ai-specs.dev/ai-specs/internal/tui"
)

// hiddenPrompt is the marker the masked prompt draws on stderr for TOKEN.
const hiddenPrompt = "value for TOKEN"

// Pseudo-terminal ioctls per platform. internal/blackbox has the same sequence, but
// its helper lives in a _test package this one cannot import.
const (
	tiocsptlck = 0x40045431 // linux: unlock the slave
	tiocgptn   = 0x80045430 // linux: slave index

	tiocptygrant = 0x20007454 // darwin: grant access to the slave
	tiocptyunlk  = 0x20007452 // darwin: unlock the slave
	tiocptygname = 0x40807453 // darwin: slave name
)

func ptyIoctl(fd uintptr, req uintptr, arg unsafe.Pointer) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg)); errno != 0 {
		return errno
	}
	return nil
}

// openTestPTY returns a connected master/slave pseudo-terminal pair.
func openTestPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	fd := master.Fd()
	var path string
	if runtime.GOOS == "darwin" {
		var nameBuf [128]byte
		if err := ptyIoctl(fd, tiocptygrant, nil); err == nil {
			err = ptyIoctl(fd, tiocptyunlk, nil)
			if err == nil {
				err = ptyIoctl(fd, tiocptygname, unsafe.Pointer(&nameBuf[0]))
			}
			if err != nil {
				master.Close()
				t.Skipf("pty setup: %v", err)
			}
		} else {
			master.Close()
			t.Skipf("pty setup: %v", err)
		}
		name := nameBuf[:]
		if i := bytes.IndexByte(name, 0); i >= 0 {
			name = name[:i]
		}
		path = string(name)
	} else {
		var unlock int32
		var index uint32
		if err := ptyIoctl(fd, tiocsptlck, unsafe.Pointer(&unlock)); err != nil {
			master.Close()
			t.Skipf("pty setup: %v", err)
		}
		if err := ptyIoctl(fd, tiocgptn, unsafe.Pointer(&index)); err != nil {
			master.Close()
			t.Skipf("pty setup: %v", err)
		}
		path = fmt.Sprintf("/dev/pts/%d", index)
	}
	slave, err = os.OpenFile(path, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		master.Close()
		t.Fatalf("opening the pty slave %s: %v", path, err)
	}
	t.Cleanup(func() {
		_ = slave.Close()
		_ = master.Close()
	})
	return master, slave
}

// hiddenSetRun is one `credentials set TOKEN` run whose stdin is a pseudo-terminal.
type hiddenSetRun struct {
	rc     int
	stdout string
	stderr string
	screen string // every byte the terminal sent back to the operator, echo included
}

// runSetOnPTY runs the verb with a pseudo-terminal as stdin, types typed on it once
// the prompt shows, and captures the terminal output and both redirected streams.
func runSetOnPTY(t *testing.T, typed string) hiddenSetRun {
	t.Helper()
	master, slave := openTestPTY(t)
	dir := t.TempDir()
	stdout, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		t.Fatal(err)
	}

	var screen bytes.Buffer
	screenDone := make(chan struct{})
	go func() {
		defer close(screenDone)
		buf := make([]byte, 4096)
		for {
			n, readErr := master.Read(buf)
			screen.Write(buf[:n])
			if readErr != nil {
				return
			}
		}
	}()

	var rc int
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		rc = runCredentialsDispatch([]string{"set", "TOKEN"}, slave, stdout, stderr)
	}()

	// Keys typed before the terminal is taken over would be echoed by the kernel, and
	// the prompt is drawn only after raw mode is on, so wait for it (bounded).
	waitForPrompt(stderr.Name(), finished)
	if typed != "" {
		if _, err := master.Write([]byte(typed + "\r")); err != nil {
			t.Fatalf("typing on the pty: %v", err)
		}
	}
	time.Sleep(200 * time.Millisecond)
	// Ctrl-D ends a canonical-mode read, so a regression reports instead of hanging.
	if _, err := master.Write([]byte{4}); err != nil {
		t.Fatalf("sending EOF on the pty: %v", err)
	}
	select {
	case <-finished:
	case <-time.After(10 * time.Second):
		t.Fatal("credentials set did not return")
	}

	_ = slave.Close()
	select {
	case <-screenDone:
	case <-time.After(2 * time.Second):
	}
	_ = master.Close()
	_ = stdout.Close()
	_ = stderr.Close()
	outData, err := os.ReadFile(stdout.Name())
	if err != nil {
		t.Fatal(err)
	}
	errData, err := os.ReadFile(stderr.Name())
	if err != nil {
		t.Fatal(err)
	}
	return hiddenSetRun{rc: rc, stdout: string(outData), stderr: string(errData), screen: screen.String()}
}

// waitForPrompt returns once the prompt marker is on the stderr file, the run has
// finished, or three seconds have passed.
func waitForPrompt(path string, finished <-chan struct{}) {
	deadline := time.After(3 * time.Second)
	for {
		if data, _ := os.ReadFile(path); bytes.Contains(data, []byte(hiddenPrompt)) {
			return
		}
		select {
		case <-finished:
			return
		case <-deadline:
			return
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// Item 1a: stdin is a terminal and stdout is redirected to a file. The typed value
// must not be echoed, must not reach stdout or stderr, and must be stored.
func TestCredentialsSetOverPTYNeverEchoesTheValue(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AI_SPECS_HOME", home)
	secret := "test-placeholder-never-printed-" + t.Name()

	run := runSetOnPTY(t, secret)

	if run.rc != 0 {
		t.Fatalf("rc = %d, want 0; stderr = %q", run.rc, run.stderr)
	}
	if strings.Contains(run.screen, secret) {
		t.Fatalf("the terminal echoed the typed value (%d bytes of output)", len(run.screen))
	}
	if strings.Contains(run.stdout, secret) || strings.Contains(run.stderr, secret) {
		t.Fatal("the typed value reached stdout or stderr")
	}
	if !strings.Contains(run.stderr, hiddenPrompt) {
		t.Fatalf("the prompt did not go to stderr: %q", run.stderr)
	}
	if run.stdout != "credentials: set TOKEN\n" {
		t.Fatalf("stdout = %q, want the set confirmation", run.stdout)
	}
	values, err := credentials.Store{Dir: filepath.Join(home, "credentials")}.Values()
	if err != nil || values["TOKEN"] != secret {
		t.Fatalf("store holds %d bytes for TOKEN (err %v), want the typed value", len(values["TOKEN"]), err)
	}
}

// Item 1b: stdin is a terminal but it cannot be hidden. The verb fails closed: a
// clear error, nothing read or stored, and no store directory created.
func TestCredentialsSetFailsClosedWhenHidingFails(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AI_SPECS_HOME", home)
	saved := newHiddenTerminal
	newHiddenTerminal = func(*os.File) (*tui.Terminal, error) {
		return nil, errors.New("raw mode refused")
	}
	t.Cleanup(func() { newHiddenTerminal = saved })
	secret := "test-placeholder-never-printed-" + t.Name()

	run := runSetOnPTY(t, secret)

	if run.rc != 1 {
		t.Fatalf("rc = %d, want 1; stderr = %q", run.rc, run.stderr)
	}
	if !strings.Contains(run.stderr, "cannot hide input on this terminal: raw mode refused (nothing stored)") {
		t.Fatalf("stderr = %q, want the fail-closed error", run.stderr)
	}
	// The terminal still echoes keys the test types after the verb gave up (the kernel,
	// not the verb, owns that echo), so only what the verb itself writes is checked.
	if run.stdout != "" || strings.Contains(run.stderr, secret) {
		t.Fatal("the failed run printed the value or wrote to stdout")
	}
	if _, err := os.Stat(filepath.Join(home, "credentials")); !os.IsNotExist(err) {
		t.Fatalf("the store directory was created: %v", err)
	}
}
