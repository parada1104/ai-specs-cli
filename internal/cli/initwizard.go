package cli

// The two questions `init` asks on a terminal: the project name and the agents
// the project uses. Everything that needs to understand the repository is left
// to the coding agent (`ai-specs guide init`).

import (
	"io"
	"os"
	"path/filepath"
	"slices"

	"ai-specs.dev/ai-specs/internal/sync"
	"ai-specs.dev/ai-specs/internal/tui"
)

// initDefaultAgents is what a run that asks nothing enables without --agents.
var initDefaultAgents = []string{"claude", "cursor", "opencode"}

// initAgentSigns are the paths that show a repository already uses an agent.
// Only the repository counts, never what is installed on the machine.
var initAgentSigns = map[string][]string{
	"claude":      {".claude", "CLAUDE.md"},
	"cursor":      {".cursor", ".cursorrules"},
	"opencode":    {"opencode.json", ".opencode"},
	"codex":       {".codex"},
	"copilot":     {".github/copilot-instructions.md"},
	"gemini":      {".gemini", "GEMINI.md"},
	"pi":          {".pi"},
	"omp":         {".omp"},
	"antigravity": {".agents/plugins"},
}

// detectInitAgents lists the supported agents the repository shows signs of.
func detectInitAgents(target string) []string {
	var found []string
	for _, agent := range sync.SupportedAgents {
		if slices.ContainsFunc(initAgentSigns[agent], func(sign string) bool {
			_, err := os.Lstat(filepath.Join(target, sign))
			return err == nil
		}) {
			found = append(found, agent)
		}
	}
	return found
}

// initWizardOpener yields the wizard's key source over the given streams plus
// a closer that restores the terminal, or a non-zero rc meaning "the TUI is
// unavailable" before any prompt is drawn.
type initWizardOpener func(stdin io.Reader, stdout io.Writer) (tui.KeySource, func(), int)

// openInitWizardKeys is the production opener: a raw-mode terminal, refused
// silently when the streams are not one.
func openInitWizardKeys(stdin io.Reader, stdout io.Writer) (tui.KeySource, func(), int) {
	if !isTTY(stdin, stdout) {
		return nil, nil, 3
	}
	file, ok := stdin.(*os.File)
	if !ok {
		return nil, nil, 3
	}
	term, err := tui.NewTerminal(file)
	if err != nil {
		return nil, nil, 3
	}
	return term, term.Close, 0
}

// askInit fills the answers the flags did not give; --tui asks both, with the
// flag values prefilled. ok is false when the user cancels.
func askInit(opts initOptions, target string, keys tui.KeySource, out io.Writer) (initOptions, bool) {
	force := opts.tuiMode == "on"
	if force || !opts.nameExplicit {
		name, ok := tui.Text(out, keys, "Project name:", opts.name)
		if !ok {
			return opts, false
		}
		if name != "" {
			opts.name = name
		}
	}
	if force || opts.agents == nil {
		preset := opts.agents
		if preset == nil {
			preset = detectInitAgents(target)
		}
		choices := make([]tui.Choice, len(sync.SupportedAgents))
		checked := make([]bool, len(sync.SupportedAgents))
		for i, agent := range sync.SupportedAgents {
			choices[i] = tui.Choice{Title: agent, Value: agent}
			checked[i] = slices.Contains(preset, agent)
		}
		picked, ok := tui.MultiSelect(out, keys, "Select the agents this project uses:", choices, checked)
		if !ok {
			return opts, false
		}
		// Non-nil even when empty: "none" is an answer, not the default.
		opts.agents = append([]string{}, picked...)
	}
	return opts, true
}
