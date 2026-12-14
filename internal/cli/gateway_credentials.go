package cli

// S4 (odd/tasks/rob-3-global-credentials.md): recipe add and configure-recipes ask
// for the MetaMCP administrator email and password when managed mode needs them,
// and keep the non-blank answers in the global credentials store. Only the names
// are ever printed.

import (
	"fmt"
	"io"
	"strings"

	"ai-specs.dev/ai-specs/internal/credentials"
	"ai-specs.dev/ai-specs/internal/sync"
	"ai-specs.dev/ai-specs/internal/tui"
)

// gatewayAdminAsker is the prompt seam: production wires the terminal, a test
// scripts the answers. name is the variable the answer is stored under.
type gatewayAdminAsker interface {
	// Text asks for a visible value; ok is false when the prompt was cancelled.
	Text(name, label string) (string, bool)
	// Password asks for a hidden value.
	Password(name, label string) (string, bool)
}

// tuiGatewayAdminAsker answers the prompts on the operator's terminal.
type tuiGatewayAdminAsker struct {
	out  io.Writer
	keys tui.KeySource
}

func (a tuiGatewayAdminAsker) Text(name, label string) (string, bool) {
	return tui.TextRaw(a.out, a.keys, fmt.Sprintf("%s (%s), blank to skip:", label, name), "")
}

func (a tuiGatewayAdminAsker) Password(name, label string) (string, bool) {
	return tui.Password(a.out, a.keys, fmt.Sprintf("%s (%s)", label, name),
		"hidden input; stored encrypted; blank to skip")
}

// collectGatewayAdmin asks for each administrator variable that nothing resolves
// yet (process env, ai-specs.env or the store), stores the non-blank answers and
// returns the names it stored. A nil ask (no terminal) prints the exact command
// per unresolved name instead. Endpoint mode does nothing.
func collectGatewayAdmin(root string, ask gatewayAdminAsker, store credentials.Store, stdout io.Writer) ([]string, error) {
	cfg := sync.GatewayManagedConfigFor(root)
	if !cfg.Active {
		return nil, nil
	}
	fields := []struct {
		name, label string
		secret      bool
	}{
		{cfg.EmailEnv, "MetaMCP administrator email", false},
		{cfg.PasswordEnv, "MetaMCP administrator password", true},
	}
	var stored []string
	for _, field := range fields {
		if sync.GatewayEnvValue(root, field.name) != "" {
			continue
		}
		if ask == nil {
			fmt.Fprintf(stdout, "  next: ai-specs credentials set %s   (gateway up creates a default when it is unset)\n", field.name)
			continue
		}
		var answer string
		var ok bool
		if field.secret {
			answer, ok = ask.Password(field.name, field.label)
		} else {
			answer, ok = ask.Text(field.name, field.label)
		}
		// Only the email is trimmed; a secret keeps its spaces, which are part of it.
		value := answer
		if !field.secret {
			value = strings.TrimSpace(answer)
		}
		if !ok || strings.TrimSpace(answer) == "" {
			continue
		}
		if store.Dir == "" {
			return stored, fmt.Errorf("no home directory for the ai-specs credentials store (set AI_SPECS_HOME)")
		}
		if err := store.Set(field.name, value); err != nil {
			return stored, err
		}
		stored = append(stored, field.name)
		fmt.Fprintf(stdout, "  stored %s in ai-specs credentials\n", field.name)
	}
	return stored, nil
}

// runGatewayAdminStep is the recipe tail's administrator step. It asks on a
// terminal when ttyNow and a real terminal is open, and prints the commands
// otherwise. A failure is reported on one line and never stops the flow.
func runGatewayAdminStep(root string, stdin io.Reader, stdout io.Writer, ttyNow bool) {
	var ask gatewayAdminAsker
	if ttyNow {
		if terminal := openGatewayTerminal(stdin); terminal != nil {
			defer terminal.Close()
			ask = tuiGatewayAdminAsker{out: stdout, keys: terminal}
		}
	}
	store := credentials.Store{Dir: credentials.DefaultDir()}
	if _, err := collectGatewayAdmin(root, ask, store, stdout); err != nil {
		fmt.Fprintf(stdout, "  ! could not store the MetaMCP administrator credentials: %v\n", err)
	}
}
