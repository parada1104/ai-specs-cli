// Package obsidian drives the official `obsidian` command: it finds it, tells
// apart the reasons it may not work, and turns its answers into Go errors. The
// command exits 0 for almost every failure, so its output is the only signal.
package obsidian

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// State names one distinct cause.
type State string

const (
	Ready         State = "ready"
	AppMissing    State = "app-missing"
	AppWithoutCLI State = "app-without-cli"
	CLIOff        State = "cli-off"
	AppNotRunning State = "app-not-running"
	NotResponding State = "not-responding"
	VaultUnset    State = "vault-unset"
	VaultNotFound State = "vault-not-found"
	FolderUnset   State = "folder-unset"
)

// Problem is a State other than Ready with its explanation and next step.
type Problem struct {
	State   State
	Message string
	Next    string
}

func (p *Problem) Error() string { return p.Message + "\n" + p.Next }

// EnableCLI is the step only the user can take: turning the command on.
const (
	EnableCLI  = "In Obsidian open Settings → General, turn on \"Command line interface\" (under Advanced in recent versions) and accept the registration, then open a new terminal."
	installApp = "Install or update Obsidian from https://obsidian.md/download (the CLI needs installer 1.12.7 or later). ai-specs does not install it. Without a desktop app, use the optional MCP instead: mcp = true in [recipes.vault-canonical-store.config]."
)

// Host is what detection needs from the machine; tests replace it.
type Host struct {
	GOOS   string
	Home   string
	Look   func(name string) (string, error)
	Exists func(path string) bool
	// Run executes the command and returns its standard output, or an error when
	// it could not run, timed out or exited non-zero.
	Run func(timeout time.Duration, binary string, args ...string) (string, error)
}

// DefaultHost is this machine.
func DefaultHost() Host {
	home, _ := os.UserHomeDir()
	return Host{
		GOOS:   runtime.GOOS,
		Home:   home,
		Look:   exec.LookPath,
		Exists: func(path string) bool { _, err := os.Stat(path); return err == nil },
		Run:    run,
	}
}

func run(timeout time.Duration, binary string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return stdout.String(), ctx.Err()
	}
	if err != nil {
		return stdout.String() + stderr.String(), err
	}
	return stdout.String(), nil
}

// Find locates the command without running anything. onPath is false when only
// the copy inside the app was found: ai-specs can use it, a shell cannot.
func (h Host) Find() (binary string, onPath bool, problem *Problem) {
	if found, err := h.Look("obsidian"); err == nil {
		cli, guiOnly := h.cliBeside(found)
		if !guiOnly {
			return cli, true, nil
		}
		return "", false, withoutCLI()
	}
	appSeen := false
	for _, dir := range h.appDirs() {
		if !h.Exists(dir) {
			continue
		}
		appSeen = true
		if cli := filepath.Join(dir, "obsidian-cli"); h.Exists(cli) {
			return cli, false, nil
		}
	}
	if h.GOOS == "linux" {
		// The registration copies the command here; an AppImage leaves no other
		// trace than its settings directory.
		if cli := filepath.Join(h.Home, ".local", "bin", "obsidian"); h.Exists(cli) {
			return cli, false, nil
		}
		if !appSeen && h.Exists(filepath.Join(h.Home, ".config", "obsidian")) {
			return "", false, &Problem{CLIOff, "Obsidian has been used here, but its `obsidian` command is not registered.", EnableCLI}
		}
	}
	if appSeen {
		return "", false, withoutCLI()
	}
	return "", false, &Problem{AppMissing, "The Obsidian desktop app was not found.", installApp}
}

func withoutCLI() *Problem {
	return &Problem{AppWithoutCLI, "This Obsidian installation has no command line interface.",
		"Download the latest installer from https://obsidian.md/download and install it over the current app (1.12.7 or later; the in-app update does not replace the installer)."}
}

// cliBeside maps a PATH hit to the command to run. Linux packages put the
// desktop binary itself on PATH as `obsidian`: running it starts the app, so the
// console command shipped next to it is used instead. guiOnly means there is none.
// Outside the app's own directory a neighbour named obsidian-cli proves nothing:
// it can be the unrelated npm package.
func (h Host) cliBeside(found string) (cli string, guiOnly bool) {
	real := found
	if resolved, err := filepath.EvalSymlinks(found); err == nil {
		real = resolved
	}
	dir := filepath.Dir(real)
	// On macOS an old PATH entry can still name the app's own directory, where the
	// disk ignores case and `obsidian` is the desktop binary.
	inApp := h.GOOS == "darwin" && strings.HasSuffix(filepath.ToSlash(dir), ".app/Contents/MacOS")
	if !inApp && !h.Exists(filepath.Join(dir, "resources", "obsidian.asar")) {
		return found, false
	}
	if beside := filepath.Join(dir, "obsidian-cli"); h.Exists(beside) {
		return beside, false
	}
	return "", true
}

func (h Host) appDirs() []string {
	if h.GOOS == "darwin" {
		return []string{
			"/Applications/Obsidian.app/Contents/MacOS",
			filepath.Join(h.Home, "Applications", "Obsidian.app", "Contents", "MacOS"),
		}
	}
	return []string{"/opt/Obsidian", "/opt/obsidian"}
}

// Client runs commands against a found binary.
type Client struct {
	host   Host
	binary string
	// OnPath reports whether a shell finds the command too.
	OnPath bool
}

// Connect finds the command. It does not contact the app.
func (h Host) Connect() (*Client, *Problem) {
	binary, onPath, problem := h.Find()
	if problem != nil {
		return nil, problem
	}
	return &Client{host: h, binary: binary, OnPath: onPath}, nil
}

const callTimeout = 20 * time.Second

// call runs one command and returns its raw output. Only the problems of the app
// itself are recognised here; what the command answered is the caller's to read.
func (c *Client) call(args ...string) (string, error) {
	out, err := c.host.Run(callTimeout, c.binary, args...)
	line := strings.TrimSpace(out)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "", &Problem{NotResponding, "Obsidian did not answer within " + callTimeout.String() + ".",
			"Bring Obsidian to the front, close any dialog waiting for an answer, and try again."}
	case strings.HasPrefix(line, "The CLI is unable to find Obsidian"):
		return "", &Problem{AppNotRunning, "The Obsidian app is not reachable: it is closed, or a sandboxed shell is blocking its local socket.",
			"Open Obsidian and try again; from a sandboxed agent, run the command outside the sandbox."}
	case strings.HasPrefix(line, "Command line interface is not enabled"):
		return "", &Problem{CLIOff, "Obsidian is running, but its command line interface is turned off.", EnableCLI}
	case err != nil:
		return "", fmt.Errorf("obsidian %s: %v: %s", strings.Join(args, " "), err, line)
	}
	return out, nil
}

// Vaults lists the names of the vaults Obsidian knows.
func (c *Client) Vaults() ([]string, error) {
	out, err := c.call("vaults")
	if err != nil {
		return nil, err
	}
	if line := strings.TrimSpace(out); strings.HasPrefix(line, "Error:") {
		return nil, errors.New(line)
	}
	var names []string
	for _, line := range strings.Split(out, "\n") {
		if name := strings.TrimSpace(line); name != "" {
			names = append(names, name)
		}
	}
	return names, nil
}

// Open resolves the vault: name, or the only vault Obsidian knows when name is
// empty. It waits for a vault Obsidian has to open first, whose commands are not
// registered yet when it answers the first call.
func (c *Client) Open(name string) (*Vault, error) {
	if name == "" {
		names, err := c.Vaults()
		if err != nil {
			return nil, err
		}
		if len(names) != 1 {
			return nil, &Problem{VaultUnset, "No Obsidian vault is chosen for this project." + known(names),
				"Choose it once with: ai-specs vault use \"<vault name>\""}
		}
		name = names[0]
	}
	v := &Vault{client: c, Name: name}
	var last string
	for attempt := 0; attempt < 10; attempt++ {
		if attempt > 0 {
			time.Sleep(openRetryDelay)
		}
		out, err := v.raw("vault", "info=path")
		if err != nil {
			return nil, err
		}
		last = strings.TrimSpace(out)
		if last == "Vault not found." {
			names, _ := c.Vaults()
			return nil, &Problem{VaultNotFound, fmt.Sprintf("Obsidian has no vault named %q.", name) + known(names),
				"Open that folder as a vault in Obsidian, or choose another with: ai-specs vault use \"<vault name>\""}
		}
		if filepath.IsAbs(last) {
			if info, err := os.Stat(last); err != nil || !info.IsDir() {
				return nil, &Problem{VaultNotFound, fmt.Sprintf("The folder of the vault %q no longer exists.", name),
					"Open the vault from its new location in Obsidian, then try again."}
			}
			v.Dir = last
			return v, nil
		}
	}
	return nil, fmt.Errorf("obsidian did not open the vault %q: %s", name, last)
}

var openRetryDelay = time.Second

func known(names []string) string {
	if len(names) == 0 {
		return " Obsidian lists no vaults."
	}
	return " Known vaults: " + strings.Join(names, ", ") + "."
}
