package cli

// `ai-specs mcp` — the servers ai-specs starts for the agents. `run` is what the
// generated configurations call (internal/sync/mcplaunch.go); `login` and
// `logout` handle the OAuth of the HTTP servers it bridges.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"ai-specs.dev/ai-specs/internal/mcpbridge"
	syncpkg "ai-specs.dev/ai-specs/internal/sync"
)

const mcpUsage = `Usage: ai-specs mcp <subcommand> [args]

Subcommands:
  run <name> [--root <dir>]     Start one MCP server of the project over stdio, with
                                its variables loaded (agents call this; process
                                environment > ai-specs.env > ai-specs credentials)
  login <name> [--root <dir>]   Log in, in the browser, to an HTTP server that uses OAuth
  logout <name> [--root <dir>]  Forget that login
  vault-fs                      Serve the canonical vault folder
`

func runMCP(args []string, home string, stdin io.Reader, stdout, stderr io.Writer) int {
	verb := ""
	if len(args) > 0 {
		verb = args[0]
	}
	switch verb {
	case "vault-fs":
		return runVaultFSMCP(stdin, stdout, stderr)
	case "run", "login", "logout":
	case "--help", "-h", "help":
		fmt.Fprint(stdout, mcpUsage)
		return 0
	case "":
		fmt.Fprint(stderr, mcpUsage)
		return 2
	default:
		fmt.Fprintf(stderr, "ai-specs mcp: unknown subcommand '%s'\n%s", verb, mcpUsage)
		return 2
	}
	name, root, ok := parseMCPArgs(args[1:], stderr)
	if !ok {
		return 2
	}
	if name == "" {
		fmt.Fprint(stdout, mcpUsage)
		return 0
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "ai-specs mcp %s: %v\n", name, err)
		return 1
	}
	launch, err := syncpkg.ResolveMCPLaunch(root, home, name)
	if err != nil {
		return fail(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if verb == "run" {
		if launch.Command != "" {
			// Before the variables are used: the entry may mention $PATH itself.
			if completeMCPPath(launch.Command) {
				if launch, err = syncpkg.ResolveMCPLaunch(root, home, name); err != nil {
					return fail(err)
				}
			}
			return runMCPCommand(launch, root, stdin, stdout, stderr)
		}
		if err := missingMCPVariables(launch); err != nil {
			return fail(err)
		}
		bridge := &mcpbridge.Bridge{Name: name, URL: launch.URL, Headers: launch.Headers, Variables: launch.Variables, Log: stderr}
		if login := mcpOAuth(launch); login != nil {
			if launch.OAuth != nil || login.LoggedIn() {
				bridge.Auth = login
			} else {
				bridge.MayNeedLogin = true
			}
		}
		if err := bridge.Run(ctx, stdin, stdout); err != nil {
			return fail(err)
		}
		return 0
	}

	if err := missingMCPVariables(launch); err != nil {
		return fail(err)
	}
	login := mcpOAuth(launch)
	if login == nil {
		return fail(errors.New("this server does not use an OAuth login"))
	}
	if verb == "logout" {
		removed, err := login.Logout()
		if err != nil {
			return fail(err)
		}
		if !removed {
			fmt.Fprintf(stdout, "mcp %s: there was no login\n", name)
			return 0
		}
		fmt.Fprintf(stdout, "mcp %s: login removed\n", name)
		return 0
	}
	err = login.Login(ctx, func(address string) {
		fmt.Fprintf(stderr, "Opening the browser to log in to %s. If it does not open, visit:\n%s\n", name, address)
		openBrowser(address)
	})
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(stdout, "mcp %s: logged in; restart the server in your agent\n", name)
	return 0
}

// parseMCPArgs reads `<name> [--root <dir>]`; an empty name with ok means help.
func parseMCPArgs(args []string, stderr io.Writer) (name, root string, ok bool) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			return "", "", true
		case arg == "--root" && i+1 < len(args):
			i++
			root = args[i]
		case strings.HasPrefix(arg, "--root="):
			root = strings.TrimPrefix(arg, "--root=")
		case strings.HasPrefix(arg, "-") || name != "":
			fmt.Fprintf(stderr, "ai-specs mcp: unexpected argument '%s'\n%s", arg, mcpUsage)
			return "", "", false
		default:
			name = arg
		}
	}
	if name == "" {
		fmt.Fprint(stderr, mcpUsage)
		return "", "", false
	}
	if root == "" {
		root = "."
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintf(stderr, "ai-specs mcp: %v\n", err)
		return "", "", false
	}
	return name, abs, true
}

func missingMCPVariables(launch syncpkg.MCPLaunch) error {
	if len(launch.Missing) == 0 {
		return nil
	}
	return fmt.Errorf("%s has no value; set it in ai-specs.env or with: ai-specs credentials set %s",
		strings.Join(launch.Missing, ", "), launch.Missing[0])
}

// mcpOAuth is the login of an HTTP entry, or nil when it authenticates with
// headers or runs a command.
func mcpOAuth(launch syncpkg.MCPLaunch) *mcpbridge.OAuth { return launch.Login() }

// runMCPCommand starts a local server with its variables in the environment. A
// variable without a value is left out, so the server reports it in its own words.
func runMCPCommand(launch syncpkg.MCPLaunch, root string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(launch.Exposed) > 0 {
		fmt.Fprintf(stderr, "ai-specs mcp %s: %s holds a credential and would be readable in the process list; not started. Pass it in env instead of args\n",
			launch.Name, strings.Join(launch.Exposed, ", "))
		return 1
	}
	if len(launch.Missing) > 0 {
		fmt.Fprintf(stderr, "ai-specs mcp %s: %v\n", launch.Name, missingMCPVariables(launch))
	}
	environ := os.Environ()
	for name, value := range launch.Env {
		environ = append(environ, name+"="+value)
	}
	command := launch.Command
	if !strings.ContainsRune(command, os.PathSeparator) {
		found, err := exec.LookPath(command)
		if err != nil {
			fmt.Fprintf(stderr, "ai-specs mcp %s: %s is not installed or not on PATH\n", launch.Name, command)
			return 127
		}
		command = found
	} else {
		if !filepath.IsAbs(command) {
			command = filepath.Join(root, command)
		}
		if _, err := os.Stat(command); err != nil {
			fmt.Fprintf(stderr, "ai-specs mcp %s: %s does not exist\n", launch.Name, command)
			return 127
		}
	}
	child := exec.Command(command, launch.Args...)
	child.Env = environ
	child.Stdin, child.Stdout, child.Stderr = stdin, stdout, stderr
	return execMCPCommand(child, launch.Name, stderr)
}

// completeMCPPath gives this process the PATH of the user's login shell when its own
// is the system's or lacks the command, and reports whether it did. An agent opened
// from the Dock has the system PATH only: the command may be there (sh) or have a
// path, and still call something that is not.
func completeMCPPath(command string) bool {
	if !systemPathOnly() {
		if strings.ContainsRune(command, os.PathSeparator) {
			return false
		}
		if _, err := exec.LookPath(command); err == nil {
			return false
		}
	}
	path := loginShellPath()
	return path != "" && os.Setenv("PATH", path) == nil
}

// systemPathOnly reports a PATH without any directory of the user's.
func systemPathOnly() bool {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		switch dir {
		case "", "/usr/bin", "/bin", "/usr/sbin", "/sbin":
		default:
			return false
		}
	}
	return true
}

// loginShellPath asks the user's login shell for its PATH, the way IDEs do.
func loginShellPath() string {
	shell := os.Getenv("SHELL")
	if shell == "" || runtime.GOOS == "windows" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const mark = "__ai_specs_path__"
	out, err := exec.CommandContext(ctx, shell, "-ilc", "printf '"+mark+"%s"+mark+"' \"$PATH\"").Output()
	if err != nil {
		return ""
	}
	parts := strings.Split(string(out), mark)
	if len(parts) < 3 {
		return ""
	}
	return parts[1]
}

func openBrowser(address string) {
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	if path, err := exec.LookPath(opener); err == nil {
		cmd := exec.Command(path, address)
		if cmd.Start() == nil {
			go func() { _ = cmd.Wait() }()
		}
	}
}
