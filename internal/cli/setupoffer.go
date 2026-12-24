package cli

// Whoever upgrades from 1.0.1 or older never saw the setup list: that upgrade does
// not run the binary it installs. So the first command on a terminal asks, once.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"ai-specs.dev/ai-specs/internal/machine"
)

type setupOffer int

const (
	offerNothing setupOffer = iota
	offerList               // open the list, then go on with the command
	offerHint               // nobody to answer: one line, and the question stays open
)

// agentVars are set by coding agents in the commands they run. A missing one is not
// serious: the list closes by itself.
var agentVars = []string{"AI_AGENT", "CLAUDECODE", "CODEX_THREAD_ID", "COPILOT_CLI", "CURSOR_AGENT", "GEMINI_CLI", "OPENCODE"}

// decideSetupOffer allows only commands a person types. Hooks, gates, MCP servers and
// anything whose output is parsed must never get here.
func decideSetupOffer(kind routeKind, args []string, home string, terminal bool) setupOffer {
	hint := false
	switch kind {
	case routeSync, routeInit, routeDoctor:
		hint = true
	case routeUpgrade, routeHub, routeConfigureRecipes, routeRecipeAdd, routeRecipeRemove, routeRecipeList:
	default:
		return offerNothing
	}
	if os.Getenv("AI_SPECS_NO_SETUP") == "1" || machine.Answered(home) || !standardHome(home) ||
		slices.ContainsFunc(args, func(arg string) bool {
			return slices.Contains([]string{"-h", "--help", "--json", "--dry-run", "--worktree-bootstrap"}, arg)
		}) {
		return offerNothing
	}
	env, err := machine.NewEnv(home)
	if err != nil || !env.AnyDetected() {
		return offerNothing
	}
	if terminal && !slices.ContainsFunc(agentVars, func(name string) bool { return os.Getenv(name) != "" }) {
		return offerList
	}
	if hint {
		return offerHint
	}
	return offerNothing
}

// standardHome reports whether home is the installation `upgrade` updates, and not a
// checkout of someone who develops ai-specs.
func standardHome(home string) bool {
	user, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	a, errA := os.Stat(home)
	b, errB := os.Stat(filepath.Join(user, ".ai-specs"))
	return errA == nil && errB == nil && os.SameFile(a, b)
}

// offerSetup never changes the result of the command that follows. It returns false
// when the user pressed Ctrl-C, which stops that command too.
func offerSetup(kind routeKind, args []string, home string, stdin io.Reader, stdout, stderr io.Writer) bool {
	switch decideSetupOffer(kind, args, home, isTTY(stdin, stdout)) {
	case offerHint:
		fmt.Fprintln(stderr, "  · No agent on this machine has the global ai-specs skill. The user chooses which ones get it: ai-specs setup")
	case offerList:
		fmt.Fprintln(stdout, "New in ai-specs: a global skill to set up or reconfigure any project from your coding agent.")
		env, err := machine.NewEnv(home)
		if err == nil {
			err = askSetup(env, stdin, stdout, stderr)
		}
		if errors.Is(err, errSetupInterrupted) {
			fmt.Fprintf(stderr, "%v; %s did not run.\n", err, "ai-specs "+strings.Join(args, " "))
			return false
		}
		if err != nil {
			fmt.Fprintf(stderr, "Warning: %v. Run: ai-specs setup\n", err)
		}
		fmt.Fprintln(stdout)
	}
	return true
}
