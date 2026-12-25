package deps

// Whether gh and glab hold a credential, asked offline. The commands used print
// the token itself, so their stdout is never stored: only the exit status, or
// whether anything was written at all, is looked at.

import (
	"context"
	"io"
	"os/exec"
	"strings"
	"time"
	"unicode"
)

// LoginState is the answer of CheckLogin.
type LoginState int

// Login states. LoginNone covers tools that have no login.
const (
	LoginNone LoginState = iota
	LoggedIn
	LoggedOut
	LoginUnknown
)

// LoginCommand is the command that logs binary in, "" for tools without one.
func LoginCommand(binary string) string {
	if binary == "gh" || binary == "glab" {
		return binary + " auth login"
	}
	return ""
}

// CheckLogin asks the installed tool about its credential for projectRoot.
func CheckLogin(binary, projectRoot string) LoginState {
	switch binary {
	case "gh":
		err := runQuiet(projectRoot, io.Discard, "gh", "auth", "token")
		switch {
		case err == nil:
			return LoggedIn
		case isExit(err):
			return LoggedOut
		}
		return LoginUnknown
	case "glab":
		return glabLogin(projectRoot)
	}
	return LoginNone
}

// glabLogin looks for a token on the origin remote's host, or on glab's default
// host when there is no origin. `glab auth status` would need the network, so it
// is not used.
func glabLogin(root string) LoginState {
	host := originHost(root)
	if host == "" {
		host = capture(root, "glab", "config", "get", "host")
	}
	if host == "" {
		return LoginUnknown
	}
	state := glabHostLogin(root, host)
	if state == LoggedOut {
		if real := sshHost(root, host); real != "" && real != host {
			state = glabHostLogin(root, real)
		}
	}
	return state
}

// sshHost is the host an SSH alias of ~/.ssh/config stands for. `ssh -G` only
// prints the configuration, without connecting.
func sshHost(root, alias string) string {
	if strings.HasPrefix(alias, "-") {
		return ""
	}
	for _, line := range strings.Split(capture(root, "ssh", "-G", alias), "\n") {
		if host, ok := strings.CutPrefix(strings.TrimSpace(line), "hostname "); ok {
			return strings.TrimPrefix(host, "altssh.") // gitlab.com's SSH over port 443
		}
	}
	return ""
}

func glabHostLogin(root, host string) LoginState {
	var seen nonBlank
	if err := runQuiet(root, &seen, "glab", "config", "get", "token", "--host", host); err != nil {
		return LoginUnknown
	}
	if seen {
		return LoggedIn
	}
	if capture(root, "glab", "config", "get", "use_keyring", "--host", host) == "true" {
		return LoginUnknown // the token may sit where this command does not look
	}
	return LoggedOut
}

// nonBlank records that something other than space was written, and keeps none
// of it.
type nonBlank bool

func (n *nonBlank) Write(p []byte) (int, error) {
	for _, b := range p {
		if !unicode.IsSpace(rune(b)) {
			*n = true
		}
	}
	return len(p), nil
}

func runQuiet(dir string, stdout io.Writer, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Stdout, cmd.WaitDelay = dir, stdout, time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func isExit(err error) bool {
	_, ok := err.(*exec.ExitError)
	return ok
}

// capture returns a non-secret command's trimmed stdout, "" on any failure.
func capture(dir, name string, args ...string) string {
	var out strings.Builder
	if err := runQuiet(dir, &out, name, args...); err != nil {
		return ""
	}
	return strings.TrimSpace(out.String())
}

// originHost is the host of the project's origin remote, "" when there is none.
func originHost(root string) string {
	url := capture(root, "git", "remote", "get-url", "origin")
	if _, rest, ok := strings.Cut(url, "://"); ok {
		url = rest
	} else if !strings.Contains(url, ":") {
		return "" // a local path
	}
	host, _, _ := strings.Cut(url, "/")
	if _, after, ok := strings.Cut(host, "@"); ok {
		host = after
	}
	host, _, _ = strings.Cut(host, ":")
	return host
}
