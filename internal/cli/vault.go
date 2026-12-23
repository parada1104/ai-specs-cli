package cli

// `ai-specs vault` — the canonical vault through the official `obsidian` command.
// It fixes the two things an agent must not guess, the vault (personal, resolved
// on this machine) and the project's folder (shared, vault_scope), and reports a
// failure as a failure. Anything else the CLI does is `obsidian` itself.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/obsidian"
	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/sync"
)

const (
	vaultRecipeID = "vault-canonical-store"
	vaultUsage    = `Usage: ai-specs vault <command> [--root <dir>]

Read and write this project's notes in your Obsidian vault through the official
Obsidian command line interface. The Obsidian app must be open.

Commands:
  status [--json]              Check the app, the CLI, the vault and the project folder
  use <vault name>             Choose the vault on this machine (kept out of git)
  search <query> [--limit <n>] Print matching lines as <note>:<line>: <text>,
                               from at most <n> notes
  list [<subfolder>]           List notes
  read <note>                  Print a note
  create <note>                Create a note from standard input; never overwrites

Note paths are relative to the project folder: vault_scope under
[recipes.vault-canonical-store.config] in ai-specs/ai-specs.toml.

Options:
  --root <dir>  Project root (default: the nearest parent with ai-specs/ai-specs.toml)
  --help, -h    Show this help
`
)

type vaultArgs struct {
	verb  string
	root  string
	rest  []string
	limit int
	json  bool
}

var errVaultHelp = errors.New("help")

func parseVaultArgs(args []string) (vaultArgs, error) {
	var out vaultArgs
	value := func(i *int, flag string) (string, error) {
		*i++
		if *i >= len(args) {
			return "", fmt.Errorf("%s needs a value", flag)
		}
		return args[*i], nil
	}
	var positional []string
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--help" || arg == "-h":
			return out, errVaultHelp
		case arg == "--json":
			out.json = true
		case arg == "--root":
			v, err := value(&i, arg)
			if err != nil {
				return out, err
			}
			out.root = v
		case arg == "--limit":
			v, err := value(&i, arg)
			if err != nil {
				return out, err
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				return out, fmt.Errorf("--limit needs a positive number, got %q", v)
			}
			out.limit = n
		case arg == "--":
			positional = append(positional, args[i+1:]...)
			i = len(args)
		case strings.HasPrefix(arg, "--"):
			return out, fmt.Errorf("unknown flag: %s", arg)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) == 0 {
		return out, errVaultHelp
	}
	out.verb, out.rest = positional[0], positional[1:]
	if out.json && out.verb != "status" {
		return out, errors.New("--json belongs to status")
	}
	if out.limit != 0 && out.verb != "search" {
		return out, errors.New("--limit belongs to search")
	}
	arity := func(min, max int, what string) error {
		if len(out.rest) < min || len(out.rest) > max {
			return fmt.Errorf("%s takes %s", out.verb, what)
		}
		return nil
	}
	switch out.verb {
	case "help":
		return out, errVaultHelp
	case "status":
		return out, arity(0, 0, "no arguments")
	case "use":
		return out, arity(1, 1, "one vault name; quote a name with spaces")
	case "search":
		return out, arity(1, 1, "one query; quote a query with spaces")
	case "list":
		return out, arity(0, 1, "at most one subfolder")
	case "read", "create":
		return out, arity(1, 1, "one note path; quote a path with spaces")
	}
	return out, fmt.Errorf("unknown vault command: %s", out.verb)
}

func runVault(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runVaultWith(obsidian.DefaultHost(), args, stdin, stdout, stderr)
}

func runVaultWith(host obsidian.Host, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	parsed, err := parseVaultArgs(args)
	if errors.Is(err, errVaultHelp) {
		fmt.Fprint(stdout, vaultUsage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "ERROR: %v\nRun 'ai-specs vault --help' for usage.\n", err)
		return 2
	}
	root, scope, err := vaultProject(parsed.root)
	if err != nil {
		return vaultFail(stderr, err)
	}
	switch parsed.verb {
	case "status":
		return vaultStatus(host, root, scope, parsed.json, stdout)
	case "use":
		return vaultUse(host, root, parsed.rest[0], stdout, stderr)
	}

	folder, err := openVaultFolder(host, root, scope)
	if err != nil {
		return vaultFail(stderr, err)
	}
	switch parsed.verb {
	case "search", "list":
		var lines []string
		if parsed.verb == "search" {
			lines, err = folder.Search(parsed.rest[0], parsed.limit)
		} else {
			lines, err = folder.List(strings.Join(parsed.rest, ""))
		}
		if err != nil {
			return vaultFail(stderr, err)
		}
		if len(lines) == 0 {
			fmt.Fprintln(stderr, "No notes found.")
		}
		for _, line := range lines {
			fmt.Fprintln(stdout, line)
		}
	case "read":
		text, err := folder.Read(parsed.rest[0])
		if err != nil {
			return vaultFail(stderr, err)
		}
		fmt.Fprint(stdout, text)
	case "create":
		if f, ok := stdin.(*os.File); ok && isTerminalFile(f) {
			return vaultFail(stderr, errors.New("pipe the note's text into this command, e.g. ai-specs vault create decisiones/2026-01-31-title.md < note.md"))
		}
		content, err := io.ReadAll(stdin)
		if err != nil {
			return vaultFail(stderr, err)
		}
		if len(strings.TrimSpace(string(content))) == 0 {
			return vaultFail(stderr, errors.New("standard input is empty; no note was created"))
		}
		rel, err := folder.Create(parsed.rest[0], content)
		if err != nil {
			return vaultFail(stderr, err)
		}
		fmt.Fprintf(stdout, "Created: %s\n", rel)
	}
	return 0
}

func isTerminalFile(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func vaultFail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "ERROR: %v\n", err)
	return 1
}

// vaultProject resolves the project that governs start (the working directory by
// default) and its vault_scope.
func vaultProject(start string) (root, scope string, err error) {
	if start == "" {
		start = "."
	}
	root, ok := planbuild.ProjectRoot(start)
	if !ok {
		return "", "", fmt.Errorf("no ai-specs project at %s; run: ai-specs init", start)
	}
	manifest, err := config.LoadManifest(filepath.Join(root, "ai-specs", "ai-specs.toml"))
	if err != nil {
		return "", "", err
	}
	_, enabled, cfg := config.RecipeConfigState(manifest, vaultRecipeID)
	if !enabled {
		return "", "", fmt.Errorf("the %s recipe is not enabled here; run: ai-specs recipe add %s", vaultRecipeID, vaultRecipeID)
	}
	if cfg != nil {
		scope, _ = cfg.String("vault_scope")
	}
	return root, scope, nil
}

func openVault(host obsidian.Host, root string) (*obsidian.Vault, *obsidian.Client, error) {
	name, err := obsidian.VaultName(root)
	if err != nil {
		return nil, nil, err
	}
	client, problem := host.Connect()
	if problem != nil {
		return nil, nil, problem
	}
	vault, err := client.Open(name)
	return vault, client, err
}

func openVaultFolder(host obsidian.Host, root, scope string) (*obsidian.Folder, error) {
	clean, err := obsidian.CleanFolder(scope)
	if err != nil {
		return nil, err
	}
	vault, _, err := openVault(host, root)
	if err != nil {
		return nil, err
	}
	return vault.Folder(clean), nil
}

type vaultReport struct {
	State   obsidian.State `json:"state"`
	Vault   string         `json:"vault,omitempty"`
	Path    string         `json:"path,omitempty"`
	Folder  string         `json:"folder,omitempty"`
	Message string         `json:"message,omitempty"`
	Next    string         `json:"next,omitempty"`
}

func vaultStatus(host obsidian.Host, root, scope string, asJSON bool, stdout io.Writer) int {
	report := vaultReport{State: obsidian.Ready}
	report.Vault, _ = obsidian.VaultName(root)
	fail := func(err error) {
		var problem *obsidian.Problem
		if errors.As(err, &problem) {
			report.State, report.Message, report.Next = problem.State, problem.Message, problem.Next
			return
		}
		report.State, report.Message = "error", err.Error()
	}
	if vault, client, err := openVault(host, root); err != nil {
		fail(err)
	} else {
		report.Vault, report.Path = vault.Name, vault.Dir
		if clean, err := obsidian.CleanFolder(scope); err != nil {
			fail(err)
		} else {
			report.Folder = clean
			switch {
			case !vault.Folder(clean).Exists():
				report.Message = "The project folder does not exist yet; the first note creates it."
			case !client.OnPath:
				report.Message = "`ai-specs vault` works, but shells do not find the `obsidian` command itself."
				report.Next = "Turn the Command line interface setting off and on again in Obsidian (Settings → General), then open a new terminal."
			}
		}
	}
	if asJSON {
		raw, _ := json.Marshal(report)
		fmt.Fprintln(stdout, string(raw))
	} else {
		fmt.Fprintf(stdout, "state:   %s\n", report.State)
		for _, row := range [][2]string{{"vault", report.Vault}, {"path", report.Path}, {"folder", report.Folder}, {"note", report.Message}, {"next", report.Next}} {
			if row[1] != "" {
				fmt.Fprintf(stdout, "%-8s %s\n", row[0]+":", row[1])
			}
		}
	}
	if report.State != obsidian.Ready {
		return 1
	}
	return 0
}

// vaultUse stores the name. It is checked against Obsidian when the CLI answers;
// otherwise it is kept, so the vault can be chosen before the CLI is set up.
func vaultUse(host obsidian.Host, root, name string, stdout, stderr io.Writer) int {
	name = strings.TrimSpace(name)
	var unchecked error
	if client, problem := host.Connect(); problem != nil {
		unchecked = problem
	} else if names, err := client.Vaults(); err != nil {
		unchecked = err
	} else if known, err := matchVault(names, name); err != nil {
		return vaultFail(stderr, err)
	} else {
		name = known
	}
	if err := obsidian.SaveVaultName(root, name); err != nil {
		return vaultFail(stderr, err)
	}
	fmt.Fprintf(stdout, "This project uses the vault %q on this machine.\n", name)
	if unchecked != nil {
		fmt.Fprintf(stdout, "Not checked yet: %v\n", unchecked)
	}
	return 0
}

// matchVault finds the one vault a name stands for. Obsidian ignores case and
// picks by itself between equal names, so a name that fits two vaults is refused:
// notes would otherwise land in whichever it chose.
func matchVault(names []string, name string) (string, error) {
	var exact, folded []string
	for _, known := range names {
		if known == name {
			exact = append(exact, known)
		}
		if strings.EqualFold(known, name) {
			folded = append(folded, known)
		}
	}
	switch {
	case len(folded) == 0:
		return "", fmt.Errorf("Obsidian has no vault named %q. Known vaults: %s", name, strings.Join(names, ", "))
	case len(folded) > 1:
		return "", fmt.Errorf("Obsidian has several vaults named %q; rename one of them in Obsidian first", name)
	case len(exact) == 1:
		return exact[0], nil
	}
	return folded[0], nil
}

// vaultCLIOnly reports a recipe config whose only missing tool can be Obsidian's
// own. Its folder and vault are worth storing before the CLI is turned on, and the
// vault step explains what is missing, so the generic dependency gate stays out.
func vaultCLIOnly(loaded *schema.Recipe, values map[string]any) bool {
	if loaded.ID != vaultRecipeID {
		return false
	}
	for _, dep := range loaded.CliDepsFor(values) {
		if dep.Binary != "obsidian" {
			return false
		}
	}
	return true
}

// vaultStepApplies reports a project whose notes go through the CLI.
func vaultStepApplies(root string) bool {
	manifest, err := config.LoadManifest(filepath.Join(root, "ai-specs", "ai-specs.toml"))
	if err != nil {
		return false
	}
	_, enabled, _ := config.RecipeConfigState(manifest, vaultRecipeID)
	return enabled && !sync.VaultMCPOn(root, manifest)
}

// runVaultStep is the recipe tail's vault question. The folder was already asked
// as recipe config; the vault name is personal, so it never enters the manifest.
func runVaultStep(host obsidian.Host, root string, prompts wizardPrompts, stdout io.Writer) {
	const later = "  → choose your Obsidian vault with: ai-specs vault use \"<vault name>\""
	current, _ := obsidian.VaultName(root)
	if prompts == nil {
		if current == "" {
			fmt.Fprintln(stdout, later)
		}
		return
	}

	var names []string
	var err error
	if client, problem := host.Connect(); problem != nil {
		err = problem
	} else {
		names, err = client.Vaults()
	}
	if err != nil {
		fmt.Fprintf(stdout, "  ! %s\n", strings.ReplaceAll(err.Error(), "\n", "\n    "))
	}
	name, ok := "", false
	switch {
	case len(names) == 0:
		name, ok = prompts.Text("Obsidian vault name (leave empty to choose it later)", current, nil)
	case len(names) == 1 && (current == "" || current == names[0]):
		name, ok = names[0], true
	default:
		// A vault chosen before stays on offer, and stays the default, even when
		// Obsidian does not list it now.
		choices, initial := names, names[0]
		if current != "" {
			initial = current
			if !slices.Contains(names, current) {
				choices = append([]string{current}, names...)
			}
		}
		name, ok = prompts.Select("Which Obsidian vault holds this project's notes?", choices, initial)
	}
	if !ok && current != "" {
		return
	}
	if ok && name != current && len(names) > 0 {
		if _, err := matchVault(names, name); err != nil {
			fmt.Fprintf(stdout, "  ! %v\n", err)
			return
		}
	}
	if !ok || strings.TrimSpace(name) == "" {
		fmt.Fprintln(stdout, later)
		return
	}
	if err := obsidian.SaveVaultName(root, name); err != nil {
		fmt.Fprintf(stdout, "  ! could not store the vault name: %v\n", err)
		return
	}
	fmt.Fprintf(stdout, "  ✓ vault %q (stored on this machine only)\n", strings.TrimSpace(name))
}

// offerVaultStep opens the terminal for runVaultStep, or prints its one-line
// guidance off a terminal. It does nothing unless the project uses the CLI path.
func offerVaultStep(root string, open recipeAddWizardOpener, stdin io.Reader, stdout io.Writer, ttyNow bool) {
	if !vaultStepApplies(root) {
		return
	}
	if ttyNow && open != nil {
		if prompts, closeKeys, rc := open(stdin, stdout); rc == 0 && prompts != nil && closeKeys != nil {
			defer closeKeys()
			runVaultStep(obsidian.DefaultHost(), root, prompts, stdout)
			return
		}
	}
	runVaultStep(obsidian.DefaultHost(), root, nil, stdout)
}
