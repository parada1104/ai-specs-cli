package cli

// `ai-specs deps`: what the enabled recipes need from this host, and the
// opt-in install of the parts ai-specs can provide. Installing reuses the
// recipe gate's offer (internal/deps), so both show the same plans.

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"ai-specs.dev/ai-specs/internal/deps"
	"ai-specs.dev/ai-specs/internal/engram"
	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/sync"
	"ai-specs.dev/ai-specs/internal/tui"
)

const depsUsage = `Usage: ai-specs deps [--root <dir>]
       ai-specs deps install [name...] [--root <dir>] [--yes]

List the host tools the enabled recipes need, or install the ones ai-specs can
provide (gh, glab, jq, engram, chromium). Nothing is installed without a yes.
Exit status is 1 while something is missing.

Flags:
  --root <dir>  Project root (default: current directory)
  --yes         Answer yes to every install (needed without a terminal)
  --help        Show this help
`

// installableTools are the names `deps install` accepts besides "chromium".
var installableTools = []string{"gh", "glab", "jq", "engram"}

type depsOptions struct {
	install, yes bool
	root         string
	names        []string
}

func runDeps(args []string, home string, stdin io.Reader, stdout, stderr io.Writer) int {
	opts := depsOptions{root: "."}
	if len(args) > 0 && args[0] == "install" {
		opts.install, args = true, args[1:]
	}
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, depsUsage)
			return 0
		case arg == "--root" && i+1 < len(args):
			i++
			opts.root = args[i]
		case opts.install && arg == "--yes":
			opts.yes = true
		case opts.install && !strings.HasPrefix(arg, "-"):
			opts.names = append(opts.names, arg)
		default:
			fmt.Fprintf(stderr, "ERROR: unexpected argument: %s\n", arg)
			fmt.Fprintln(stderr, "Run 'ai-specs deps --help' for usage.")
			return 2
		}
	}
	root, err := filepath.Abs(opts.root)
	if err == nil {
		_, err = os.Stat(filepath.Join(root, "ai-specs", "ai-specs.toml"))
	}
	if err != nil && len(opts.names) == 0 {
		fmt.Fprintf(stderr, "ERROR: no ai-specs/ai-specs.toml under %s. Run 'ai-specs init' first.\n", root)
		return 1
	}
	opts.root = root
	needs := sync.HostNeeds(root, home)
	if opts.install {
		return installDeps(opts, needs, home, stdin, stdout, stderr)
	}
	return listDeps(needs, home, root, stdout)
}

// listDeps prints one row per need: state, who needs it, who provides it.
func listDeps(needs []deps.Need, home, root string, stdout io.Writer) int {
	if len(needs) == 0 {
		fmt.Fprintln(stdout, "The enabled recipes need no host tools.")
		return 0
	}
	code := 0
	table := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "TOOL\tSTATE\tNEEDED BY\tPROVIDED BY")
	for _, need := range needs {
		state, provider := need.State, providedBy(need, home)
		if state == deps.StateOK && need.Browser == nil {
			switch deps.CheckLogin(need.Binary, root) {
			case deps.LoggedOut:
				state, provider = "no login", "you: "+deps.LoginCommand(need.Binary)
			case deps.LoginUnknown:
				state = "ok, login not checked"
			}
		}
		if !strings.HasPrefix(state, deps.StateOK) {
			code = 1
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", need.Binary, state, strings.Join(need.Recipes, ", "), provider)
	}
	table.Flush()
	return code
}

func providedBy(need deps.Need, home string) string {
	if browser := need.Browser; browser != nil {
		if need.State != deps.StateOK && len(browser.Install) > 0 {
			return "ai-specs deps install chromium"
		}
		return browser.Detail
	}
	if need.State == deps.StateOK {
		if need.Result.ResolvedPath != "" {
			return need.Result.ResolvedPath
		}
		return "this host"
	}
	if need.Advice != "" {
		return "you: " + need.Advice
	}
	if need.State == deps.StateNotOnPath {
		return "you: " + deps.PathAdvice(filepath.Dir(need.Result.ResolvedPath))
	}
	plan, err := need.Plan(home)
	switch {
	case err != nil:
		return err.Error()
	case plan.Installable():
		return "ai-specs deps install " + need.Binary + " (" + plan.Display + ")"
	}
	return "you: " + plan.Display
}

// installDeps offers the selected needs one by one and reports what is left.
func installDeps(opts depsOptions, needs []deps.Need, home string, stdin io.Reader, stdout, stderr io.Writer) int {
	var tools []deps.Need
	var browsers []*deps.BrowserNeed
	named := func(name string) bool { return len(opts.names) == 0 || slices.Contains(opts.names, name) }
	listed := map[string]bool{}
	code := 0
	for _, need := range needs {
		if need.Browser != nil {
			if named("chromium") {
				listed["chromium"] = true
				if need.State != deps.StateOK {
					browsers = append(browsers, need.Browser)
				}
			}
			continue
		}
		if named(need.Binary) {
			listed[need.Binary] = true
			switch {
			case need.Advice != "":
				fmt.Fprintf(stdout, "  ! %s: %s; %s\n", need.Binary, need.State, need.Advice)
				code = 1
			case need.State == deps.StateNotOnPath:
				fmt.Fprintf(stdout, "  ! %s: %s; %s\n", need.Binary, need.Result.Detail, deps.PathAdvice(filepath.Dir(need.Result.ResolvedPath)))
				code = 1
			case need.State != deps.StateOK:
				tools = append(tools, need)
			case len(opts.names) > 0:
				fmt.Fprintf(stdout, "  ✓ %s is already installed\n", need.Binary)
			}
		}
	}
	// A named tool no recipe asks for is still installed when absent.
	for _, name := range opts.names {
		switch {
		case listed[name]:
		case !slices.Contains(installableTools, name):
			fmt.Fprintf(stderr, "  ! %s: ai-specs does not install it and no enabled recipe needs it\n", name)
			code = 1
		default:
			dep := &schema.CliDep{Binary: name, VersionCheck: name + " --version"}
			if name == engram.Binary.Binary { // setup needs a minimum version
				dep = &engram.Binary
			}
			if deps.CheckOne(dep, "", home).OK {
				fmt.Fprintf(stdout, "  ✓ %s is already installed\n", name)
				continue
			}
			tools = append(tools, deps.Need{Binary: name, State: deps.StateMissing, Dep: dep})
		}
	}
	if len(tools) == 0 && len(browsers) == 0 {
		if code == 0 && len(opts.names) == 0 {
			fmt.Fprintln(stdout, "Nothing to install.")
		}
		return code
	}

	ask, ok := depsPrompt(opts.yes, stdin, stdout, stderr)
	if !ok {
		fmt.Fprintln(stderr, "Not a terminal: nothing installed. Run: ai-specs deps install --yes")
		return 1
	}

	var plans []deps.Plan
	for _, need := range tools {
		plan, err := need.Plan(home)
		if err != nil {
			fmt.Fprintf(stderr, "  ! %s: %v\n", need.Binary, err)
			code = 1
			continue
		}
		plans = append(plans, plan)
	}
	request := deps.GateRequest{Home: home, Out: stderr, Stdin: stdin, Stdout: stdout, Prompt: ask}
	if err := deps.Offer(request, plans); err != nil {
		fmt.Fprintf(stderr, "ERROR: %v\n", err)
		return 1
	}
	for _, need := range tools {
		result := deps.CheckOne(need.Dep, "", home)
		state := deps.StateOf(result)
		if state != deps.StateOK && state != deps.StateNotOnPath {
			code = 1
		}
		if state != deps.StateOK && state != deps.StateNotOnPath {
			fmt.Fprintf(stderr, "  ! %s is still %s\n", need.Binary, state)
		} else if login := deps.LoginCommand(need.Binary); login != "" && deps.CheckLogin(need.Binary, opts.root) != deps.LoggedIn {
			fmt.Fprintf(stdout, "  next: %s\n", login)
		}
	}
	for _, browser := range browsers {
		if !installBrowser(*browser, ask, stdin, stdout, stderr) {
			code = 1
		}
	}
	return code
}

// installBrowser runs a browser's download after a yes, or prints what is left
// to the user. It reports whether the download ran and succeeded.
func installBrowser(browser deps.BrowserNeed, ask deps.GatePrompts, stdin io.Reader, stdout, stderr io.Writer) bool {
	if len(browser.Install) == 0 {
		fmt.Fprintf(stderr, "  → %s: %s\n", browser.Label, browser.Detail)
		if len(browser.MissingLibs) > 0 {
			fmt.Fprintf(stderr, "    missing: %s\n", strings.Join(browser.MissingLibs, ", "))
		}
		return false
	}
	command := strings.Join(browser.Install, " ")
	if yes, answered := ask("Download "+browser.Label+" now? ("+command+")", false); !yes || !answered {
		return false
	}
	cmd := exec.Command(browser.Install[0], browser.Install[1:]...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = browser.Dir, stdin, stdout, stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(stderr, "  ! %s failed: %v\n", command, err)
		return false
	}
	return true
}

// depsPrompt is the yes/no the offer asks: --yes answers it, otherwise it needs
// a terminal. Each question owns the raw-mode window only while it is asked.
func depsPrompt(yes bool, stdin io.Reader, stdout, stderr io.Writer) (deps.GatePrompts, bool) {
	if yes {
		return func(message string, _ bool) (bool, bool) {
			fmt.Fprintln(stderr, message+" yes (--yes)")
			return true, true
		}, true
	}
	file, ok := stdin.(*os.File)
	if !ok || !isTTY(stdin, stdout) {
		return nil, false
	}
	return func(message string, def bool) (bool, bool) {
		terminal, err := tui.NewTerminal(file)
		if err != nil {
			return false, false
		}
		defer terminal.Close()
		return tui.Confirm(stdout, terminal, message, def)
	}, true
}
