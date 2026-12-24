package cli

// The Engram half of `ai-specs setup`: one question for the whole machine, then
// Engram's own installer in each chosen agent. ai-specs adds no text and no hooks.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ai-specs.dev/ai-specs/internal/deps"
	"ai-specs.dev/ai-specs/internal/engram"
	"ai-specs.dev/ai-specs/internal/machine"
	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/tui"
)

const memoryConsent = `
Engram memory (optional). In the agents you choose:
  - Engram installs its own integration for your user. It works in every
    repository, with or without ai-specs.
  - Your prompts and what the agent learns are saved in a database on this
    machine (~/.engram). ai-specs does not share it through git.
  - Claude Code saves memories without asking each time. It still asks before
    it deletes memories or merges projects.
  - Engram edits the configuration of those agents, and adds a sub-agent status
    line to OpenCode. ai-specs copies the files first and keeps what was yours.
  - Engram is installed if it is missing, and jq if the agent's hooks need it.
`

func memoryHost(env machine.Env) engram.Host {
	return engram.Host{Home: env.UserHome, Getenv: env.Getenv}
}

// pickMemoryAgents offers the detected agents that lack Engram's integration. An
// agent that has it is left alone.
func pickMemoryAgents(env machine.Env, keys tui.KeySource, stdout io.Writer) []string {
	host := memoryHost(env)
	var choices []tui.Choice
	var ready []string
	for _, agent := range machine.Agents() {
		memory, ok := engram.Find(agent.ID)
		if !ok || !env.Detected(agent) {
			continue
		}
		status := host.Inspect(memory)
		if status.Ready() {
			ready = append(ready, agent.ID)
			continue
		}
		title := agent.ID
		if status.Installed {
			title = fmt.Sprintf("%-12s incomplete, lacks %s", agent.ID, strings.Join(status.Missing, ", "))
		}
		choices = append(choices, tui.Choice{Title: title, Value: agent.ID})
	}
	if len(ready) > 0 {
		fmt.Fprintf(stdout, "\nEngram memory is already set up in %s; left as it is.\n", strings.Join(ready, ", "))
	}
	if len(choices) == 0 {
		return nil
	}
	fmt.Fprint(stdout, memoryConsent)
	chosen, _ := tui.MultiSelect(stdout, keys, "Agents that get Engram memory (space toggles, enter confirms):", choices, make([]bool, len(choices)))
	return chosen
}

// setupMemory runs Engram's installer in the chosen agents that need it, and says
// what is left to the user.
func setupMemory(env machine.Env, chosen []string, stdout, stderr io.Writer) error {
	host := memoryHost(env)
	var pending []engram.Agent
	for _, id := range chosen {
		agent, _ := engram.Find(id)
		if host.Inspect(agent).Ready() {
			fmt.Fprintf(stdout, "Engram memory is already set up in %s; left as it is.\n", id)
			continue
		}
		pending = append(pending, agent)
	}
	var failed []error
	if len(pending) > 0 {
		userBin, offPath, restore := withUserBin()
		defer restore()
		binary, err := memoryTools(env, pending, stdout, stderr)
		if err != nil {
			return err
		}
		// Ctrl-C reaches the installer too; this process stays to put the files back.
		interrupt := make(chan os.Signal, 1)
		signal.Notify(interrupt, os.Interrupt)
		defer signal.Stop(interrupt)
		backup := filepath.Join(env.AIHome, "memory-backup", time.Now().Format("20060102-150405"))
		var done []string
		for _, agent := range pending {
			if len(interrupt) > 0 {
				failed = append(failed, errors.New("interrupted, so "+agent.ID+" and any agent after it were not set up"))
				break
			}
			guard, err := host.Guard(agent, filepath.Join(backup, agent.ID))
			if err != nil {
				failed = append(failed, fmt.Errorf("%s: Engram was not run: %w", agent.ID, err))
				continue
			}
			before := host.Inspect(agent)
			hadServer := before.Installed && !slices.Contains(before.Missing, engram.MCPServer)
			fmt.Fprintf(stdout, "\nRunning: engram %s\n", strings.Join(agent.Setup, " "))
			err = runEngram(binary, agent.Setup, stdout, stderr)
			kept, restoreErr := guard.Restore()
			for _, what := range kept {
				fmt.Fprintf(stdout, "Kept as you had it: %s\n", what)
			}
			if guard.Backup != "" {
				fmt.Fprintf(stdout, "Your files from before are in %s\n", guard.Backup)
			}
			err = errors.Join(err, restoreErr)
			if missing := host.Inspect(agent).Missing; err == nil && len(missing) > 0 {
				err = fmt.Errorf("it finished without %s", strings.Join(missing, ", "))
			}
			if err != nil {
				failed = append(failed, fmt.Errorf("engram %s: %w", strings.Join(agent.Setup, " "), err))
				if agent.ID == "claude" && hadServer {
					fmt.Fprintln(stderr, "Engram does not replace an engram server that is not the one it expects. To let it add its own: claude mcp remove engram --scope user, then ai-specs setup")
				}
				continue
			}
			done = append(done, agent.ID)
		}
		if len(done) > 0 {
			fmt.Fprintf(stdout, "\nEngram memory is set up in %s. Restart them if they were open.\n", strings.Join(done, ", "))
		}
		if offPath && filepath.Dir(binary) == userBin {
			fmt.Fprintf(stderr, "Warning: Engram's hooks fail until it is on PATH; %s\n", deps.PathAdvice(userBin))
		}
		if slices.Contains(done, "codex") {
			fmt.Fprintln(stdout, "Codex does not run Engram's hooks until you approve them: open Codex and type /hooks.")
		}
	}
	for _, id := range chosen {
		agent, _ := engram.Find(id)
		for _, duplicate := range host.Inspect(agent).Duplicates {
			fmt.Fprintf(stderr, "Warning: %s. To keep one: %s\n", duplicate.What, duplicate.Fix)
		}
	}
	return errors.Join(failed...)
}

// memoryTools installs what is missing and returns the engram to run. A copy that is
// there but too old is the user's to update.
func memoryTools(env machine.Env, pending []engram.Agent, stdout, stderr io.Writer) (string, error) {
	needs := []*schema.CliDep{&engram.Binary}
	if slices.ContainsFunc(pending, func(a engram.Agent) bool { return a.NeedsJQ }) {
		needs = append(needs, &engram.JQ)
	}
	yes := func(string, bool) (bool, bool) { return true, true }
	for _, dep := range needs {
		result := deps.CheckOne(dep, "", env.AIHome)
		if deps.StateOf(result) == deps.StateMissing {
			plan, err := deps.ResolvePlan(deps.RequestFor(dep), env.AIHome)
			if err != nil {
				return "", err
			}
			if !plan.Installable() {
				return "", fmt.Errorf("%s is missing: %s. Then run: ai-specs setup", dep.Binary, plan.Display)
			}
			request := deps.GateRequest{Home: env.AIHome, Out: stderr, Stdin: os.Stdin, Stdout: stdout, Prompt: yes}
			if err := deps.Offer(request, []deps.Plan{plan}); err != nil {
				return "", err
			}
			result = deps.CheckOne(dep, "", env.AIHome)
		}
		switch state := deps.StateOf(result); state {
		case deps.StateOK:
		case deps.StateTooOld:
			plan, err := deps.ResolvePlan(deps.RequestFor(dep), env.AIHome)
			if err != nil {
				return "", err
			}
			how := plan.Display
			if plan.Installable() {
				how = "run ai-specs deps install " + dep.Binary
			}
			return "", fmt.Errorf("your %s is %s and %s or newer is needed: %s. Then run: ai-specs setup",
				dep.Binary, result.Version, dep.MinVersion, how)
		default:
			return "", fmt.Errorf("%s is %s; Engram memory was not set up", dep.Binary, state)
		}
	}
	return exec.LookPath(engram.Binary.Binary)
}

// withUserBin puts the user's bin directory, where ai-specs installs engram and jq, at
// the end of this process's PATH. missing says the user's own PATH lacks it.
func withUserBin() (dir string, missing bool, restore func()) {
	dir, err := deps.UserBinDir()
	if err != nil || deps.OnPath(dir) {
		return dir, false, func() {}
	}
	path := os.Getenv("PATH")
	os.Setenv("PATH", path+string(os.PathListSeparator)+dir)
	return dir, true, func() { os.Setenv("PATH", path) }
}

// runEngram gives the installer no input, so it cannot stop to ask.
func runEngram(binary string, args []string, stdout, stderr io.Writer) error {
	cmd := exec.Command(binary, args...)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return cmd.Run()
}
