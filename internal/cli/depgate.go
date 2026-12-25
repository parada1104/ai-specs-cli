package cli

// The CLI-dep gate's CLI half: internal/deps owns the gate, this wires it to
// the terminal for `recipe add` and `configure-recipes`. Neither holds a
// raw-mode window when it gates, so the adapter opens one for the gate's own
// questions and suspends it around every install child (a brew/apt child may
// prompt for a password and needs a cooked terminal).

import (
	"errors"
	"fmt"
	"io"
	"os"

	"ai-specs.dev/ai-specs/internal/deps"
	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/tui"
)

// wizardDepGate runs the CLI-dep gate (internal/deps.Gate) for one already-read
// recipe.
type wizardDepGate func(recipe *schema.Recipe) wizardDepGateOutcome

// wizardDepGateOutcome is how one gate run answered:
//
//	Proceed — configure the recipe;
//	!Proceed — the `Configure anyway?` confirm was declined: each caller
//	           prints its own line and moves on;
//	Err     — the gate could not run (no terminal).
type wizardDepGateOutcome struct {
	Proceed bool
	Err     error
}

// gateOutcome folds deps.Gate's answer into the callers' vocabulary.
func gateOutcome(ok bool, err error) wizardDepGateOutcome {
	if err != nil {
		return wizardDepGateOutcome{Err: err}
	}
	return wizardDepGateOutcome{Proceed: ok}
}

// gateRequest is the part both adapters share: the recipe the caller already
// read, the console (stderr — every panel and offer line), the offer's TTY
// guard, and the streams an install child inherits. The probe, the package
// runner and the provider install keep their production defaults.
func gateRequest(home string, stdin io.Reader, stdout, stderr io.Writer, recipe *schema.Recipe, values map[string]any) deps.GateRequest {
	out := stderr
	if out == nil {
		out = io.Discard
	}
	return deps.GateRequest{
		Recipe: recipe,
		Home:   home,
		Out:    out,
		TTY:    isTTY(stdin, stdout),
		Stdin:  stdin,
		Stdout: stdout,
		Config: values,
	}
}

// recipeDepGate opens a window for the gate's questions and closes it on the way
// out — the same per-prompt takeover the sibling confirms use.
func recipeDepGate(home string, stdin io.Reader, stdout, stderr io.Writer, recipe *schema.Recipe, values map[string]any) wizardDepGateOutcome {
	if vaultCLIOnly(recipe, values) {
		return wizardDepGateOutcome{Proceed: true}
	}
	file, ok := stdin.(*os.File)
	if !ok {
		return wizardDepGateOutcome{Err: errors.New("the CLI-dep gate needs a terminal stdin")}
	}
	terminal, err := tui.NewTerminal(file)
	if err != nil {
		return wizardDepGateOutcome{Err: fmt.Errorf("the CLI-dep gate cannot open the terminal: %v", err)}
	}
	defer terminal.Close()
	request := gateRequest(home, stdin, stdout, stderr, recipe, values)
	request.Suspend = terminal.Suspend
	request.Resume = terminal.Resume
	request.Prompt = func(message string, def bool) (bool, bool) {
		return tui.Confirm(stdout, terminal, message, def)
	}
	return gateOutcome(deps.Gate(request))
}
