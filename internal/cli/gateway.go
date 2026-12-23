package cli

// `ai-specs gateway up` — the guided MetaMCP install (odd/tasks/metamcp-guided-install.md
// T3). The wizard and the doctor point at this one verb, so the offer, the command
// and the fix a warning names can never drift apart.

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"ai-specs.dev/ai-specs/internal/gateway"
	"ai-specs.dev/ai-specs/internal/tui"
)

const gatewayUsage = `Usage: ai-specs gateway <subcommand> [args]

Subcommands:
  up [--root <dir>] [--yes] [--no-sync] [--recreate]
                             Install and start the MetaMCP gateway the mcp-gateway
                             recipe talks to, when it is not running yet; with
                             --recreate, reinstall and restart a live gateway
  down                       Stop the gateway of runtime = "local"
Run 'ai-specs gateway up --help' for full options.
`

const gatewayUpUsage = `Usage: ai-specs gateway up [--root <dir>] [--yes] [--no-sync] [--recreate]

Bring the MetaMCP gateway of the managed mcp-gateway recipe into a working state.
When nothing answers at the configured local URL, install and start a CLI-managed
MetaMCP (the pinned image, or [recipes.mcp-gateway.config] image when set, which is
used when present locally and pulled otherwise; its own compose file under
<AI_SPECS_HOME>/metamcp/), create
the administrator and the endpoint API key. The administrator email and password go
to the global ai-specs credentials store (names only are reported), and the endpoint
API key goes to ai-specs.env. A gateway that already answers is left untouched, unless
--recreate is given: then every validation runs again (refusing without writing
the compose on any failure) and the compose is regenerated and restarted with
docker compose up -d -- the named pgdata volume and the persisted compose
secrets are kept, so only changed services are recreated.

With [recipes.mcp-gateway.config] runtime = "local", MetaMCP is built from the
pinned commit of https://github.com/parada1104/metamcp under
<AI_SPECS_HOME>/metamcp/local/ and run on this host. You provide Node 20.19+,
pnpm 10, git and a running Postgres 13+, with its URL in METAMCP_DATABASE_URL
("ai-specs credentials set METAMCP_DATABASE_URL"); nothing is installed for you.
--recreate rebuilds and restarts it. It does not start by itself after a restart
of the machine: run "ai-specs gateway up" again. Stop it with "ai-specs gateway down".

Options:
  --root <dir>   Project root (default: the current directory)
  --yes          Install and run the first sync without asking
  --no-sync      Do not offer the first sync
  --recreate     Regenerate the compose and restart the gateway even when it
                 already answers (same validations first; a refusal leaves
                 the compose untouched)
  --help, -h     Show this help
`

// runGatewayDispatch serves the gateway family.
func runGatewayDispatch(args []string, home string, stdin io.Reader, stdout, stderr io.Writer) int {
	subcmd := ""
	if len(args) > 0 {
		subcmd = args[0]
	}
	switch subcmd {
	case "up":
		return runGatewayUp(args[1:], home, stdin, stdout, stderr)
	case "down":
		return runGatewayDown(args[1:], home, stdout, stderr)
	case "--help", "-h", "help":
		fmt.Fprint(stdout, gatewayUsage)
		return 0
	case "":
		fmt.Fprint(stderr, gatewayUsage)
		return 2
	default:
		fmt.Fprintf(stderr, "ai-specs gateway: unknown subcommand '%s'\n", subcmd)
		fmt.Fprintln(stderr, "Run 'ai-specs gateway --help' for usage.")
		return 2
	}
}

// runGatewayDown stops the local gateway. A container gateway is docker's.
func runGatewayDown(args []string, home string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		if args[0] == "--help" || args[0] == "-h" {
			fmt.Fprintln(stdout, "Usage: ai-specs gateway down")
			return 0
		}
		fmt.Fprintln(stderr, "Usage: ai-specs gateway down")
		return 2
	}
	opts := gateway.Options{Home: home}
	stopped, err := gateway.Down(opts)
	if err != nil {
		fmt.Fprintln(stderr, "ERROR: "+err.Error())
		return 1
	}
	if stopped {
		fmt.Fprintln(stdout, "gateway: stopped the local MetaMCP")
		return 0
	}
	fmt.Fprintln(stdout, "gateway: no local MetaMCP is running")
	if path := gateway.ContainerComposePath(opts); path != "" {
		fmt.Fprintf(stdout, "to stop the container gateway: docker compose -f %s -p ai-specs-metamcp stop\n", path)
	}
	return 0
}

// runGatewayUp installs the gateway when it is missing and offers the first sync.
func runGatewayUp(args []string, home string, stdin io.Reader, stdout, stderr io.Writer) int {
	root := ""
	assumeYes := false
	noSync := false
	recreate := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			fmt.Fprint(stdout, gatewayUpUsage)
			return 0
		case arg == "--yes":
			assumeYes = true
		case arg == "--no-sync":
			noSync = true
		case arg == "--recreate":
			recreate = true
		case arg == "--root":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "ERROR: --root requires a value")
				return 2
			}
			i++
			root = args[i]
		case strings.HasPrefix(arg, "--root="):
			root = strings.TrimPrefix(arg, "--root=")
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "ERROR: unknown flag: %s\n", arg)
			fmt.Fprintln(stderr, "Run 'ai-specs gateway up --help' for usage.")
			return 2
		default:
			fmt.Fprintf(stderr, "ERROR: unexpected positional argument: %s\n", arg)
			fmt.Fprintln(stderr, "Run 'ai-specs gateway up --help' for usage.")
			return 2
		}
	}
	if root == "" {
		wd, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, "ERROR: "+err.Error())
			return 1
		}
		root = wd
	}
	root, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintln(stderr, "ERROR: "+err.Error())
		return 1
	}

	info := gateway.Inspect(root)
	if info.Invalid != "" {
		fmt.Fprintf(stderr, "ai-specs gateway: %s\n", info.Invalid)
		return 1
	}
	if !info.Active {
		fmt.Fprintf(stderr, "ai-specs gateway: %s does not enable the managed gateway.\n", root)
		fmt.Fprintln(stderr, "Enable [recipes.mcp-gateway] with mode = \"managed\" and provider = \"metamcp\", then run this again.")
		return 1
	}
	if info.Reachable && !recreate {
		fmt.Fprintf(stdout, "gateway: already running at %s (nothing to do)\n", info.Base)
		return 0
	}
	if !info.Local {
		fmt.Fprintf(stderr, "ai-specs gateway: %s does not answer and it is not a local URL.\n", info.Base)
		fmt.Fprintln(stderr, "Start it where it runs, or set [recipes.mcp-gateway.config] url to a local gateway so ai-specs can install one.")
		return 1
	}
	if info.Runtime == "remote" {
		fmt.Fprintln(stderr, `ai-specs gateway: runtime "remote": ai-specs does not install a remote MetaMCP; start it where it runs`)
		return 1
	}

	opts := gateway.Options{Home: home, Out: stdout, Recreate: recreate}
	local := info.Runtime == "local"
	if local {
		// Refuse before asking, and say what the answer would do.
		if err := gateway.LocalPreflight(context.Background(), root, info, opts); err != nil {
			fmt.Fprintln(stderr, "ERROR: "+err.Error())
			return 1
		}
		fmt.Fprint(stdout, gateway.LocalPlan(info, opts))
	}

	terminal := openGatewayTerminal(stdin)
	if terminal != nil {
		defer terminal.Close()
	}
	if !assumeYes {
		if terminal == nil {
			if recreate && info.Reachable {
				fmt.Fprintf(stderr, "ai-specs gateway: gateway answers at %s; --recreate regenerates the compose and restarts it.\n", info.Base)
				fmt.Fprintln(stderr, "Run `ai-specs gateway up --yes --recreate` to recreate it.")
				return 1
			}
			fmt.Fprintf(stderr, "ai-specs gateway: nothing answers at %s.\n", info.Base)
			hint := "Run `ai-specs gateway up --yes` to install and start a local MetaMCP there."
			if recreate {
				hint = "Run `ai-specs gateway up --yes --recreate` to install and start a local MetaMCP there."
			}
			fmt.Fprintln(stderr, hint)
			return 1
		}
		if !local {
			if err := gateway.Preflight(context.Background(), info, opts); err != nil {
				fmt.Fprintln(stderr, "ERROR: "+err.Error())
				return 1
			}
		}
		prompt := fmt.Sprintf("install and start a local MetaMCP gateway at %s?", info.Base)
		if recreate && info.Reachable {
			prompt = fmt.Sprintf("regenerate the compose and recreate the gateway at %s?", info.Base)
			if local {
				prompt = fmt.Sprintf("rebuild and restart the gateway at %s?", info.Base)
			}
		}
		answer, answered := tui.Confirm(stdout, terminal, prompt, true)
		if !answered || !answer {
			fmt.Fprintln(stdout, "gateway: left as is.")
			return 1
		}
	}

	// Ctrl-C lets Up stop a first boot that has registration open.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	result, err := gateway.Up(ctx, root, info, opts)
	stop()
	if err != nil {
		fmt.Fprintln(stderr, "ERROR: "+err.Error())
		return 1
	}
	printGatewayUpResult(stdout, info, result)

	return offerFirstSync(root, home, assumeYes, noSync, terminal, stdin, stdout, stderr)
}

// printGatewayUpResult reports what a guided run did. It names variables and
// paths only, never a value.
func printGatewayUpResult(stdout io.Writer, info gateway.Info, result gateway.Result) {
	if result.LocalDir != "" {
		fmt.Fprintf(stdout, "gateway: running on this host from %s (log %s)\n", result.LocalDir, result.LogPath)
		fmt.Fprintln(stdout, "gateway: after a restart of this machine run `ai-specs gateway up` again; stop it with `ai-specs gateway down`")
	} else if result.Recreated {
		fmt.Fprintf(stdout, "gateway: recreated and started (%s)\n", result.ComposePath)
	} else if result.Installed {
		fmt.Fprintf(stdout, "gateway: installed and started (%s)\n", result.ComposePath)
	}
	if result.Bootstrapped {
		fmt.Fprintln(stdout, "gateway: administrator session ready")
	}
	if len(result.StoredCredentials) > 0 {
		fmt.Fprintf(stdout, "gateway: stored %s in ai-specs credentials (%s)\n",
			strings.Join(result.StoredCredentials, ", "), result.CredentialsDir)
	}
	if info.AuthEnv != "" && result.EnvPath != "" {
		if result.EnvWrote {
			fmt.Fprintf(stdout, "gateway: wrote the endpoint API key (%s) to %s\n", info.AuthEnv, result.EnvPath)
		} else {
			fmt.Fprintf(stdout, "gateway: the endpoint API key is already set in %s (kept)\n", result.EnvPath)
		}
	}
	fmt.Fprintf(stdout, "gateway: endpoint %s\n", result.EndpointURL)
}

// offerFirstSync closes the guided flow: it runs the sync when the operator says
// so (or --yes), and otherwise prints the exact command. A project without a TTY
// always gets the printed command.
func offerFirstSync(root, home string, assumeYes, noSync bool, terminal *tui.Terminal,
	stdin io.Reader, stdout, stderr io.Writer) int {
	if noSync || (terminal == nil && !assumeYes) {
		fmt.Fprintf(stdout, "next: ai-specs sync %s\n", root)
		return 0
	}
	runSync := assumeYes
	if terminal != nil && !assumeYes {
		answer, answered := tui.Confirm(stdout, terminal, "run the first sync now?", true)
		runSync = answered && answer
	}
	if !runSync {
		fmt.Fprintf(stdout, "next: ai-specs sync %s\n", root)
		return 0
	}
	return Run([]string{"sync", root}, home, stdin, stdout, stderr)
}

// openGatewayTerminal returns the raw-mode terminal the prompts need, or nil when
// there is no terminal to ask.
func openGatewayTerminal(stdin io.Reader) *tui.Terminal {
	file, ok := stdin.(*os.File)
	if !ok || !isTTY(stdin, os.Stdout) {
		return nil
	}
	terminal, err := tui.NewTerminal(file)
	if err != nil {
		return nil
	}
	return terminal
}

// offerGatewayUp is the wizard's tail: after a recipe is configured, a project
// that just enabled the managed gateway is offered the same verb. Without a TTY,
// only the suggested command is printed.
func offerGatewayUp(root, home string, stdin io.Reader, stdout, stderr io.Writer) {
	info := gateway.Inspect(root)
	if !info.Active {
		return
	}
	if info.Reachable {
		fmt.Fprintf(stdout, "  gateway already running at %s\n", info.Base)
		return
	}
	if info.Runtime == "remote" {
		fmt.Fprintln(stdout, "  note: runtime is remote; start the gateway where it runs")
		return
	}
	if !info.Local {
		fmt.Fprintln(stdout, "  note: the configured gateway is remote; start it where it runs")
		return
	}
	fmt.Fprintf(stdout, "  the managed gateway is not running at %s\n", info.Base)
	if openGatewayTerminal(stdin) == nil {
		fmt.Fprintf(stdout, "  next: ai-specs gateway up --root %s\n", root)
		return
	}
	rc := runGatewayUp([]string{"--root", root}, home, stdin, stdout, stderr)
	if rc != 0 {
		fmt.Fprintf(stdout, "  next: ai-specs gateway up --root %s\n", root)
	}
}
