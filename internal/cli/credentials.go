package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"ai-specs.dev/ai-specs/internal/credentials"
	"ai-specs.dev/ai-specs/internal/tty"
	"ai-specs.dev/ai-specs/internal/tui"
)

const credentialsUsage = `Usage: ai-specs credentials <subcommand> [args]

Global encrypted secret store shared by every project: one flat set of
environment-variable names. A value is used only when neither the process
environment nor the project's ai-specs.env sets the same name
(process env > ai-specs.env > credentials).

Subcommands:
  set <NAME>     Store a value, read from a hidden prompt (TTY) or stdin
  get <NAME>     Print the stored value
  unset <NAME>   Remove a stored value
  list           Print the stored names (never the values)

Store: $AI_SPECS_HOME/credentials (default ~/.ai-specs/credentials), AES-256-GCM
with a local key file beside it (protects against accidental disclosure, not
against someone who can read your files).
`

func runCredentialsDispatch(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	subcmd := ""
	if len(args) > 0 {
		subcmd = args[0]
	}
	switch subcmd {
	case "--help", "-h", "help":
		fmt.Fprint(stdout, credentialsUsage)
		return 0
	case "":
		fmt.Fprint(stderr, credentialsUsage)
		return 2
	}
	store := credentials.Store{Dir: credentials.DefaultDir()}
	if store.Dir == "" {
		// Without a home the store would resolve to the working directory.
		fmt.Fprintln(stderr, "ai-specs credentials: no home directory for the store (set AI_SPECS_HOME or HOME)")
		return 1
	}
	switch subcmd {
	case "set":
		if len(args) != 2 {
			fmt.Fprintln(stderr, "Usage: ai-specs credentials set <NAME>   (the value is read from a hidden prompt or stdin, never from arguments)")
			return 2
		}
		return runCredentialsSet(store, args[1], stdin, stdout, stderr)
	case "get", "unset":
		if len(args) != 2 {
			fmt.Fprintf(stderr, "Usage: ai-specs credentials %s <NAME>\n", subcmd)
			return 2
		}
		name := args[1]
		if !credentials.ValidName(name) {
			fmt.Fprintf(stderr, "ai-specs credentials: invalid name %q (want [A-Za-z_][A-Za-z0-9_]*)\n", name)
			return 2
		}
		if subcmd == "unset" {
			removed, err := store.Unset(name)
			if err != nil {
				fmt.Fprintln(stderr, "ai-specs "+err.Error())
				return 1
			}
			if !removed {
				fmt.Fprintf(stderr, "ai-specs credentials: %s is not set\n", name)
				return 1
			}
			fmt.Fprintf(stdout, "credentials: unset %s\n", name)
			return 0
		}
		values, err := store.Values()
		if err != nil {
			fmt.Fprintln(stderr, "ai-specs "+err.Error())
			return 1
		}
		value, ok := values[name]
		if !ok {
			fmt.Fprintf(stderr, "ai-specs credentials: %s is not set\n", name)
			return 1
		}
		fmt.Fprintln(stdout, value)
		return 0
	case "list":
		if len(args) != 1 {
			fmt.Fprintln(stderr, "Usage: ai-specs credentials list")
			return 2
		}
		st := store.Status()
		if st.Err != nil {
			fmt.Fprintln(stderr, "ai-specs "+st.Err.Error())
			return 1
		}
		for _, name := range st.Names {
			fmt.Fprintln(stdout, name)
		}
		return 0
	default:
		fmt.Fprintf(stderr, "ai-specs credentials: unknown subcommand '%s'\n", subcmd)
		return 2
	}
}

func runCredentialsSet(store credentials.Store, name string, stdin io.Reader, stdout, stderr io.Writer) int {
	if !credentials.ValidName(name) {
		fmt.Fprintf(stderr, "ai-specs credentials: invalid name %q (want [A-Za-z_][A-Za-z0-9_]*)\n", name)
		return 2
	}
	value, ok, err := readSecret(stdin, stderr, name)
	if err != nil {
		fmt.Fprintf(stderr, "ai-specs credentials: %v (nothing stored)\n", err)
		return 1
	}
	if !ok {
		fmt.Fprintln(stderr, "ai-specs credentials: cancelled (nothing stored)")
		return 1
	}
	if strings.TrimSpace(value) == "" {
		fmt.Fprintf(stderr, "ai-specs credentials: empty value for %s (nothing stored)\n", name)
		return 2
	}
	if err := store.Set(name, value); err != nil {
		fmt.Fprintln(stderr, "ai-specs "+err.Error())
		return 1
	}
	fmt.Fprintf(stdout, "credentials: set %s\n", name)
	return 0
}

// readSecret asks with a masked prompt when stdin itself is a terminal, and otherwise
// reads stdin up to EOF, dropping one trailing newline so `echo value |` works. The
// decision is stdin alone. A terminal that cannot be hidden fails closed: nothing is
// read or stored, so the value is never typed with the echo on.
func readSecret(stdin io.Reader, prompts io.Writer, name string) (string, bool, error) {
	if tty.IsTerminal(stdin) {
		terminal, err := newHiddenTerminal(stdin.(*os.File))
		if err != nil {
			return "", false, fmt.Errorf("cannot hide input on this terminal: %v", err)
		}
		defer terminal.Close()
		value, ok := tui.Password(prompts, terminal, "value for "+name, "hidden input; stored encrypted")
		return value, ok, nil
	}
	raw, err := io.ReadAll(stdin)
	if err != nil {
		return "", false, nil
	}
	value := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
	return value, true, nil
}
