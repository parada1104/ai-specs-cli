package cli

// `ai-specs setup`: the machine layer. It chooses the coding agents that get
// the global "ai-specs" skill; internal/machine owns the files.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"ai-specs.dev/ai-specs/internal/machine"
	"ai-specs.dev/ai-specs/internal/tui"
)

const setupUsage = `Usage: ai-specs setup
       ai-specs setup --agents <name,...>|none
       ai-specs setup --list

Install one global "ai-specs" skill in the coding agents you choose. This is
separate from [agents].enabled of a project.

  (no flags)   Choose in a list (needs a terminal); run it again to change it
  --agents     Set the exact choice without a terminal; "none" removes all
  --list       Show every agent, its path and the state of its copy
  --refresh    Renew the copies nobody edited (upgrade and install.sh use it)
  --help       Show this help

Agents: %s
`

func runSetup(args []string, home string, stdin io.Reader, stdout, stderr io.Writer) int {
	valid := strings.Join(machine.IDs(), ", ")
	var list, refresh bool
	var names *string
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "-h" || arg == "--help":
			fmt.Fprintf(stdout, setupUsage, valid)
			return 0
		case arg == "--list":
			list = true
		case arg == "--refresh":
			refresh = true
		case arg == "--agents" && i+1 < len(args):
			i++
			names = &args[i]
		case strings.HasPrefix(arg, "--agents="):
			value := strings.TrimPrefix(arg, "--agents=")
			names = &value
		default:
			fmt.Fprintf(stderr, "ERROR: unexpected argument: %s\n", arg)
			fmt.Fprintln(stderr, "Run 'ai-specs setup --help' for usage.")
			return 2
		}
	}
	if list && refresh || names != nil && (list || refresh) {
		fmt.Fprintln(stderr, "ERROR: use only one of --agents, --list and --refresh.")
		return 2
	}
	var chosen []string
	if names != nil && *names != "none" {
		for _, name := range strings.Split(*names, ",") {
			name = strings.TrimSpace(name)
			if !slices.Contains(machine.IDs(), name) {
				fmt.Fprintf(stderr, "ERROR: unknown agent '%s'. Valid: %s, or none.\n", name, valid)
				return 2
			}
			chosen = append(chosen, name)
		}
	}
	interactive := names == nil && !list && !refresh
	if interactive && !isTTY(stdin, stdout) {
		fmt.Fprintf(stderr, "ERROR: there is no terminal to choose in. Use: ai-specs setup --agents <name,...>|none\nAgents: %s\n", valid)
		return 2
	}

	fail := func(err error) int {
		fmt.Fprintf(stderr, "ERROR: %v\n", err)
		return 1
	}
	env, err := machine.NewEnv(home)
	if err != nil {
		return fail(err)
	}
	switch {
	case list:
		rows, err := machine.List(env)
		if err != nil {
			return fail(err)
		}
		printSetupList(rows, stdout)
		return 0
	case refresh:
		if err := machine.Refresh(env, stdout, stderr); err != nil {
			return fail(err)
		}
		return 0
	case interactive:
		err := askSetup(env, stdin, stdout, stderr)
		if errors.Is(err, errSetupInterrupted) {
			fmt.Fprintf(stderr, "%v.\n", err)
			return exitInterrupted
		}
		if err != nil {
			return fail(err)
		}
		return 0
	}
	if err := applySetup(env, chosen, stdout, stderr); err != nil {
		return fail(err)
	}
	return 0
}

// exitInterrupted is the shell's exit code for Ctrl-C.
const exitInterrupted = 130

// errSetupInterrupted: Ctrl-C is not an answer, so the question stays open.
var errSetupInterrupted = errors.New("Interrupted, nothing changed")

// setupWait is how long the list waits for a key. An agent can run a command in a
// simulated terminal with nobody behind it, and that must not hang.
var setupWait = time.Minute

// askSetup opens the list and applies the answer.
func askSetup(env machine.Env, stdin io.Reader, stdout, stderr io.Writer) error {
	file, ok := stdin.(*os.File)
	if !ok {
		return fmt.Errorf("cannot read the terminal")
	}
	terminal, err := tui.NewTerminalFor(file, setupWait)
	if err != nil {
		return err
	}
	chosen, picked, err := pickSetupAgents(env, terminal, stdout)
	terminal.Close()
	switch {
	case err != nil:
		return err
	case picked:
		return applySetup(env, chosen, stdout, stderr)
	case terminal.Interrupted():
		return errSetupInterrupted
	case terminal.TimedOut():
		fmt.Fprintln(stdout, "No answer, so nothing changed. Choose the agents any time with: ai-specs setup")
		return nil
	}
	fmt.Fprintln(stdout, "Nothing changed. Choose the agents any time with: ai-specs setup")
	if !env.AnyDetected() {
		return nil // there was nothing to answer
	}
	return machine.Decline(env)
}

// applySetup installs the skill in exactly the chosen agents and says how to use it.
func applySetup(env machine.Env, chosen []string, stdout, stderr io.Writer) error {
	err := machine.Apply(env, chosen, stdout, stderr)
	uses, usesErr := machine.Installed(env)
	if usesErr == nil && len(uses) > 0 {
		fmt.Fprintln(stdout, "\nTo set up or reconfigure a project, open your agent in its folder and type\n(restart the agent if it was open):")
		for _, use := range uses {
			fmt.Fprintf(stdout, "  %-12s %s\n", use.Agent, use.Text)
		}
	}
	if err == nil && len(chosen) == 0 {
		fmt.Fprintln(stdout, "No agent has the ai-specs skill. Choose them any time with: ai-specs setup")
	}
	return err
}

// pickSetupAgents offers the detected agents and the ones already chosen.
// picked is false when the user cancelled or there was nothing to offer.
func pickSetupAgents(env machine.Env, keys tui.KeySource, stdout io.Writer) (chosen []string, picked bool, err error) {
	state, _, err := machine.Load(env)
	if err != nil {
		return nil, false, err
	}
	var choices []tui.Choice
	var checked []bool
	for _, agent := range machine.Agents() {
		selected := slices.Contains(state.Agents, agent.ID)
		if !selected && !env.Detected(agent) {
			continue
		}
		folder := env.Folder(agent)
		if rest, ok := strings.CutPrefix(folder, env.UserHome+string(os.PathSeparator)); ok {
			folder = "~/" + rest
		}
		choices = append(choices, tui.Choice{Title: fmt.Sprintf("%-12s %s", agent.ID, folder), Value: agent.ID})
		checked = append(checked, selected)
	}
	if len(choices) == 0 {
		fmt.Fprintf(stdout, "No coding agent found on this machine. Name one: ai-specs setup --agents <name,...>\nAgents: %s\n", strings.Join(machine.IDs(), ", "))
		return nil, false, nil
	}
	chosen, picked = tui.MultiSelect(stdout, keys, "Agents that get the ai-specs skill (space toggles, enter confirms):", choices, checked)
	return chosen, picked, nil
}

func printSetupList(rows []machine.Status, stdout io.Writer) {
	yes := map[bool]string{true: "yes", false: "no"}
	table := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "AGENT\tSELECTED\tDETECTED\tSTATE\tPATH")
	for _, row := range rows {
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", row.Agent, yes[row.Selected], yes[row.Detected], row.State, row.Path)
	}
	table.Flush()
}
