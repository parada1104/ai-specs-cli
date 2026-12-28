// Package sync is the forward-strangler port of the lib/sync.sh pipeline
// spine. It reimplements only the orchestration — flag parsing, the
// before-any-writes target resolution, the header/footer, run_step stream
// capture and the errectx discipline — while every step still execs the
// existing Python module with the same argv, cwd and environment as the shell
// implementation. Nothing in the Python layer is ported here.
package sync

import (
	"ai-specs.dev/ai-specs/internal/cliversion"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/projectcache"
	"ai-specs.dev/ai-specs/internal/target"
	"ai-specs.dev/ai-specs/internal/toml"
)

// syncUsage is the byte-exact body of usage() in lib/sync.sh (a quoted
// heredoc, so nothing is substituted).
const syncUsage = `Usage: ai-specs sync [path] [--ignore-cli-version] [--worktree-bootstrap] [--root <dir>] [-v|--verbose]

Reconcile a project's ai-specs/ with its root manifest:
  - resolve [root, ...project.subrepos]
  - vendor [[deps]] once in the root workspace
  - fan out local derived artifacts to every resolved target
  - remove retired recipe commands when ai-specs recorded their ownership

Arguments:
  path      Project root (default: current directory)

Flags:
  --root <dir>          Project root (alias for positional path)
  --worktree-bootstrap  Offline, cache-only, zero-dirty bootstrap for a linked
                        git worktree: materialize only gitignored local
                        agent/runtime outputs and env inheritance symlinks
                        without modifying tracked files or fetching deps
  --ignore-cli-version  Skip [tool] CLI version policy check (warns on stderr)
  --refresh-gates       Explicitly refresh a customized materialized hook
                        script: save exact pre-refresh bytes to a cache-only
                        immutable backup, then replace (never set by an ordinary
                        sync). Gate launchers are CLI-served, so this flag does
                        not refresh them; doctor reports a stale one
  --adopt-brief         Hand a hand-written AGENTS.md to ai-specs; refused while
                        it has lines the generated one lacks. Only the user runs
                        it; an agent must not
  -v, --verbose         Print full per-step detail instead of compact summaries
`

// syncCDLine is the line of `TARGET_PATH="$(cd "$TARGET_PATH" && pwd)"` in
// lib/sync.sh (lib/sync.sh:76). bash reports a failing `cd` with that line
// number, so the Go spine emits it too. args_test.go pins this constant to the
// shell source: drift in lib/sync.sh fails the Go test instead of silently
// breaking the byte-for-byte differential smoke test.
const syncCDLine = 76

var (
	errSyncLockTimeout = errors.New("sync lock timeout")
	syncLockWait       = 120 * time.Second
)

// options is the parsed command line.
type options struct {
	target            string
	worktreeBootstrap bool
	ignoreCliVersion  bool
	refreshGates      bool
	adoptBrief        bool
	verbose           bool
}

// LedgerLine answers the line sync prints when a project's ledger cannot be read, "" when
// there is nothing to say. The CLI sets it: only the CLI reads the ledger store (S14).
var LedgerLine func(projectRoot string) string

// Run is the in-process entry point for the `sync` verb. args[0] is the verb
// itself and is dropped, exactly like runRefreshBundled.
func Run(args []string, home string, stdin io.Reader, stdout, stderr io.Writer) int {
	rest := args
	if len(rest) > 0 {
		rest = rest[1:]
	}
	opts, code, done := parseFlags(rest, stdout, stderr)
	if done {
		return code
	}
	r := &runner{
		home:    home,
		stdin:   stdin,
		stdout:  stdout,
		stderr:  stderr,
		verbose: opts.verbose,
		env:     childEnv(home),
	}
	if opts.worktreeBootstrap {
		return r.runWorktreeBootstrap(opts)
	}
	return r.run(opts)
}

// parseFlags translates the lib/sync.sh parse loop. It returns done=true when
// the loop terminated the process (help, usage error); the caller returns code
// immediately.
func parseFlags(args []string, stdout, stderr io.Writer) (options, int, bool) {
	var opts options
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, syncUsage)
			return opts, 0, true
		case arg == "--worktree-bootstrap":
			opts.worktreeBootstrap = true
		case arg == "--root":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "ERROR: --root requires a directory argument.")
				return opts, 2, true
			}
			i++
			opts.target = args[i]
		case strings.HasPrefix(arg, "--root="):
			val := strings.TrimPrefix(arg, "--root=")
			if strings.TrimSpace(val) == "" {
				fmt.Fprintln(stderr, "ERROR: --root requires a directory argument.")
				return opts, 2, true
			}
			opts.target = val
		case arg == "--ignore-cli-version":
			opts.ignoreCliVersion = true
		case arg == "--refresh-gates":
			opts.refreshGates = true
		case arg == "--adopt-brief":
			opts.adoptBrief = true
		case arg == "-v" || arg == "--verbose":
			opts.verbose = true
		case arg == "--":
			// `shift; break` (lib/sync.sh:57): stop parsing and discard the
			// remainder. This is frozen parity, not a gap — legacy also leaves
			// TARGET_PATH empty for `sync -- <path>` and falls back to pwd
			// (lib/sync.sh:75). Pinned by TestParseFlagsDashDashParity.
			return opts, 0, false
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "ERROR: unknown flag: %s\n", arg)
			fmt.Fprintln(stderr, "Run 'ai-specs sync --help' for usage.")
			return opts, 2, true
		default:
			if opts.target == "" {
				opts.target = arg
			} else {
				fmt.Fprintf(stderr, "ERROR: unexpected positional argument: %s\n", arg)
				return opts, 2, true
			}
		}
	}
	return opts, 0, false
}

// stepMode resolves the per-step strangler flag GO_SYNC_STEP_<NAME>, defaulting
// to "python". NAME is the step's canonical name uppercased with every
// non-alphanumeric byte replaced by "_": "gitignore" → GO_SYNC_STEP_GITIGNORE,
// "gitignore-root" → GO_SYNC_STEP_GITIGNORE_ROOT. S1 has no Go step, so any
// value other than "python" is refused loudly rather than silently ignored.
func stepMode(name string) string {
	if v, ok := os.LookupEnv(stepKey(name)); ok && v != "" {
		return v
	}
	return "python"
}

// stepKey is the environment variable name for a step's strangler flag.
func stepKey(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return "GO_SYNC_STEP_" + strings.ToUpper(b.String())
}

// plan is the subset of the resolver plan the spine consumes. Target
// resolution itself is owned by internal/target and is never reimplemented
// here.
type plan struct {
	Root         string `json:"root"`
	PlanningRoot string `json:"planning_root"`
	Topology     struct {
		Resolved string `json:"resolved"`
		Via      string `json:"via"`
		Source   string `json:"source"`
	} `json:"topology"`
	Targets []struct {
		Path string `json:"path"`
		Kind string `json:"kind"`
		Rel  string `json:"rel"`
	} `json:"targets"`
}

// targetPaths resolves the paths sync writes to: the root and each declared subrepo.
func (r *runner) targetPaths(root string) ([]string, bool) {
	planJSON, ok := r.resolvePlan(root)
	if !ok {
		return nil, false
	}
	var p plan
	if err := json.Unmarshal(planJSON, &p); err != nil {
		return nil, false
	}
	paths := make([]string, len(p.Targets))
	for i, t := range p.Targets {
		paths[i] = t.Path
	}
	return paths, true
}

// run executes the pipeline after flags were parsed.
func (r *runner) run(opts options) int {
	target := opts.target
	if target == "" {
		wd, err := os.Getwd()
		if err != nil {
			return 1
		}
		target = wd
	}
	// `TARGET_PATH="$(cd "$TARGET_PATH" && pwd)"` (lib/sync.sh:76). The shell
	// chdirs in a subshell only; the process cwd is left untouched.
	absTarget, err := resolveTarget(target)
	if err != nil {
		fmt.Fprintf(r.stderr, "%s: line %d: cd: %s: %s\n", filepath.Join(r.home, "lib", "sync.sh"), syncCDLine, target, strerrorText(err))
		return 1
	}

	// Target resolution before any write is the whole failure contract.
	planJSON, ok := r.resolvePlan(absTarget)
	if !ok {
		fmt.Fprintln(r.stderr, "ERROR: target resolution failed before any writes.")
		return 1
	}
	var p plan
	if err := json.Unmarshal(planJSON, &p); err != nil {
		return 1
	}
	root := p.Root
	planningRoot := p.PlanningRoot
	tomlPath := filepath.Join(root, "ai-specs", "ai-specs.toml")
	aiGitignore := filepath.Join(root, "ai-specs", ".gitignore")
	if fi, statErr := os.Stat(tomlPath); statErr != nil || !fi.Mode().IsRegular() {
		fmt.Fprintf(r.stderr, "ERROR: %s not found.\n", tomlPath)
		fmt.Fprintf(r.stderr, "       Run 'ai-specs init %s' first.\n", root)
		return 1
	}

	if rc := requireProjectTable(tomlPath, r.stderr); rc != 0 {
		return rc
	}

	paths := make([]string, len(p.Targets))
	labels := make([]string, len(p.Targets))
	for i, t := range p.Targets {
		paths[i] = t.Path
		labels[i] = t.Kind + ":" + t.Rel
	}

	// Read-only preflights run BEFORE the sync lock, which itself creates the
	// CLI-home cache dir and `sync.lock`: a refusal must write nothing at all,
	// including the cache. Both checks only resolve paths, and every actual
	// write and delete is contained again at its own site under the lock, so
	// ordering them first costs no safety (T6f follow-up).
	//
	// Agent-path ownership preflight (S1, parity contract §4) for EVERY fan-out
	// target and selected agent, before the first write of any step: the child
	// runs repeat this check, but they run after the gitignore/env/lock steps,
	// so a refusal there would already have changed the project (T6 follow-up).
	fanoutAgents := selectedAgentsFor(tomlPath, agentOptions{selectAll: true})
	for _, path := range paths {
		if rc := preflightAgentPaths(root, path, r.home, fanoutAgents, r.stderr); rc != 0 {
			return 1
		}
	}

	// Project-tree containment preflight (T6d): a symlinked .gitignore, env rc
	// file, env example, AGENTS.md or target ai-specs/ mirror is refused before
	// the first step writes anything, so a refusal is write-free.
	if rc := projectTreePreflight(root, r.home, paths, r.stderr); rc != 0 {
		return rc
	}

	if opts.adoptBrief {
		if rc := adoptPreflight(root, r.home, paths, r.stderr); rc != 0 {
			return rc
		}
	}

	unlock, lockErr := acquireSyncLock(root, r.home)
	if lockErr != nil {
		if errors.Is(lockErr, errSyncLockTimeout) {
			fmt.Fprintf(r.stderr, "ERROR: another ai-specs sync is still running for %s (waited %s); try again.\n", root, syncLockWait)
		} else {
			fmt.Fprintf(r.stderr, "ERROR: cannot acquire sync lock for %s: %v\n", root, lockErr)
		}
		return 1
	}
	defer unlock()

	// CheckSync is native (T1 of U2a). Its stderr goes out as the Python shim's
	// did; any failure collapses to exit 1.
	rc, checkStderr := CheckSync(root, r.home, opts.ignoreCliVersion)
	if checkStderr != "" {
		fmt.Fprint(r.stderr, checkStderr)
	}
	if rc != 0 {
		return 1
	}

	// S6 & ROB-14 C3: retired VCS and tracker recipe sections are planned together
	// in memory before ai-specs.toml is written; if either refuses, the manifest
	// stays byte-for-byte intact. The overrides tree moves on every sync, not
	// only the one that rewrote the manifest, so a moved-but-unrewritten project
	// still converges.
	vcsMig, trkMig, err := config.MigrateVCSAndTrackerRecipes(tomlPath)
	if err != nil {
		fmt.Fprintf(r.stderr, "ERROR: cannot migrate ai-specs/ai-specs.toml: %v\n", err)
		return 1
	}
	if vcsMig.OldID != "" {
		fmt.Fprintf(r.stdout, "  ✓ migrated [recipes.%s] to [recipes.%s] (provider = \"%s\") in ai-specs/ai-specs.toml\n", vcsMig.OldID, config.VCSRecipeID, vcsMig.Provider)
	}
	if trkMig.OldID != "" {
		fmt.Fprintf(r.stdout, "  ✓ migrated [recipes.%s] to [recipes.%s] (provider = \"%s\") in ai-specs/ai-specs.toml\n", trkMig.OldID, config.TrackerRecipeID, trkMig.Provider)
	}
	moved, err := config.MigrateRetiredRecipeOverrides(root, "trello-mcp-workflow", config.TrackerRecipeID)
	switch {
	case errors.Is(err, config.ErrOverridesBothExist):
		fmt.Fprintf(r.stderr, "  ! kept ai-specs/recipes/trello-mcp-workflow/overrides: destination under ai-specs/recipes/%s/ already exists; merge them by hand\n", config.TrackerRecipeID)
	case moved:
		// A lock write failure whose rollback also failed still reports the move, then fails the sync.
		fmt.Fprintf(r.stdout, "  ✓ migrated ai-specs/recipes/trello-mcp-workflow/overrides to ai-specs/recipes/%s/\n", config.TrackerRecipeID)
		if err != nil {
			fmt.Fprintf(r.stderr, "ERROR: %v\n", err)
			return 1
		}
	case err != nil:
		fmt.Fprintf(r.stderr, "ERROR: cannot migrate ai-specs/recipes/trello-mcp-workflow/overrides to ai-specs/recipes/%s/: %v\n", config.TrackerRecipeID, err)
		return 1
	}

	// B2: migrate legacy ai-specs/recipes/<id>/overrides/templates/* into
	// ai-specs/recipes/<id>/templates/* before materialization runs, preserving
	// user edits verbatim and never overwriting conflicting destinations.
	if err := MigrateLegacyRecipeOverridesTemplates(root, filepath.Join(root, "ai-specs", ".ai-specs.lock"), r.stdout, r.stderr); err != nil {
		fmt.Fprintf(r.stderr, "ERROR: %v\n", err)
		return 1
	}

	// C2: [recipes.tdd-flow.config].test_command moves to [project].test_command;
	// a conflicting project value refuses before anything reads the manifest. The
	// recipe itself is retired: dropRetiredRecipes removes its section below.
	if action, err := config.MigrateTDDFlowTestCommand(tomlPath); err != nil {
		fmt.Fprintf(r.stderr, "ERROR: cannot migrate [recipes.tdd-flow.config].test_command: %v\n", err)
		return 1
	} else if action == "migrated" {
		fmt.Fprintln(r.stdout, "  ✓ migrated [recipes.tdd-flow.config].test_command to [project].test_command")
	} else if action == "dropped" {
		fmt.Fprintln(r.stdout, "  ✓ dropped [recipes.tdd-flow.config].test_command (equal to [project].test_command)")
	}

	// [recipes.plan-build-flow.config].product_exclude moves to [project]: the tracker
	// still reads it after dropRetiredRecipes removes the recipe's section below.
	if action, err := config.MigrateProductExclude(tomlPath); err != nil {
		fmt.Fprintf(r.stderr, "ERROR: cannot migrate [recipes.plan-build-flow.config].product_exclude: %v\n", err)
		return 1
	} else if action == "migrated" {
		fmt.Fprintln(r.stdout, "  ✓ migrated [recipes.plan-build-flow.config].product_exclude to [project].product_exclude")
	} else if action == "invalid" {
		fmt.Fprintln(r.stderr, "  ! [recipes.plan-build-flow.config].product_exclude is not a list of path globs, so it never applied; it goes away with the recipe")
	}

	// ROB-8 L3a: a retired [recipes.playwright-mcp] section becomes
	// [recipes.playwright-ui-flow] with mcp = true, or is removed when ui-flow already
	// exists and the old section was disabled; a refusal leaves the manifest untouched.
	if migrated, mcpSet, err := config.MigratePlaywrightMCPRecipe(tomlPath); err != nil {
		fmt.Fprintf(r.stderr, "ERROR: cannot migrate ai-specs/ai-specs.toml: %v\n", err)
		return 1
	} else if migrated && mcpSet {
		fmt.Fprintln(r.stdout, "  ✓ migrated [recipes.playwright-mcp] to [recipes.playwright-ui-flow] (mcp = true) in ai-specs/ai-specs.toml")
	} else if migrated {
		fmt.Fprintln(r.stdout, "  ✓ removed retired [recipes.playwright-mcp] from ai-specs/ai-specs.toml")
	}

	// B4: a retired [recipes.jinna-mcp-recipe] section folds into
	// [recipes.tracker-flow] (provider = "jinna") without clobbering existing
	// tracker-flow settings; a refusal leaves the manifest untouched.
	if migrated, setProvider, err := config.MigrateJinnaMCPRecipe(tomlPath); err != nil {
		fmt.Fprintf(r.stderr, "ERROR: cannot migrate ai-specs/ai-specs.toml: %v\n", err)
		return 1
	} else if migrated && setProvider {
		fmt.Fprintln(r.stdout, "  ✓ migrated [recipes.jinna-mcp-recipe] to [recipes.tracker-flow] (provider = \"jinna\") in ai-specs/ai-specs.toml")
	} else if migrated {
		fmt.Fprintln(r.stdout, "  ✓ removed retired [recipes.jinna-mcp-recipe] from ai-specs/ai-specs.toml (folded into [recipes.tracker-flow])")
	}

	// MetaMCP is the only mcp-gateway provider: a retired one becomes a plain
	// [mcp.*] entry before anything validates the recipe.
	if plan, err := config.MigrateGatewayRecipe(tomlPath); err != nil {
		fmt.Fprintf(r.stderr, "ERROR: cannot migrate ai-specs/ai-specs.toml: %v\n", err)
		return 1
	} else if plan != nil {
		reportGatewayMigration(r.stdout, plan)
	}

	// The vault MCP is opt-in now; a project that already used it is opted in once.
	if err := migrateVaultMCP(root, tomlPath, r.stdout); err != nil {
		fmt.Fprintf(r.stderr, "ERROR: cannot migrate ai-specs/ai-specs.toml: %v\n", err)
		return 1
	}

	fmt.Fprintln(r.stdout, "")
	fmt.Fprintln(r.stdout, "ai-specs sync")
	fmt.Fprintf(r.stdout, "  root:    %s\n", root)
	fmt.Fprintf(r.stdout, "  planning: %s\n", planningRoot)
	source := p.Topology.Source
	if source == "" {
		source = "default"
	}
	fmt.Fprintf(r.stdout, "  topology: %s (via %s; source: %s)\n", p.Topology.Resolved, p.Topology.Via, source)
	if p.Topology.Source == "legacy-recipe" {
		fmt.Fprintln(r.stderr, "  WARN: recipes.worktree-flow.config.repo_topology is deprecated; set [project].repo_topology")
	}
	fmt.Fprintf(r.stdout, "  targets: %s\n", strings.Join(labels, " "))
	fmt.Fprintln(r.stdout, "  fan-out: declared-only (project.subrepos; .gitmodules is advisory-only)")
	fmt.Fprintln(r.stdout, "  derived: AGENTS.md, ai-specs/.gitignore, ai-specs/skills/**, ai-specs/commands/**, agent-configs")
	fmt.Fprintln(r.stdout, "")

	// Strangler flags a-c: GO_SYNC_STEP_GITIGNORE and GO_SYNC_STEP_GITIGNORE_ROOT
	// selected the native Go gitignore renderers, GO_SYNC_STEP_AGENTS_RENDER the
	// native brief-render-policy + agents-render pair. All of them are native
	// since T2/T3 of U2a, so their flags no longer pick a leg; they stay
	// validated here so a bogus value is still refused loudly instead of being
	// silently ignored. "python" (the default) still execs the remaining
	// modules.
	for _, name := range [...]string{"gitignore", "gitignore-root", "agents-render"} {
		if mode := stepMode(name); mode != "python" && mode != "go" {
			fmt.Fprintf(r.stderr, "ERROR: %s=%s is not implemented in this slice\n", stepKey(name), mode)
			return 1
		}
	}
	// Plan all prunes before project writes, including bundled refresh of the lock.
	enabled, hooks, commands, inputErr := loadPruneInputs(root, r.home)
	var applyRecipePrune func(io.Writer) error
	var applyCommandPrune func(io.Writer) (map[string]bool, error)
	var applyAgentPrune func(io.Writer, io.Writer) error
	retired := map[string]bool{}
	applyRuntimePrunes := make([]func(io.Writer) error, len(paths))
	// If the inputs are invalid, leave their diagnostics to materialization.
	if inputErr == nil {
		// T7: the agents [agents].enabled no longer names are retired — their
		// links, recorded command copies, MCP records and hook wiring/shim
		// records are planned with every other prune, before the first delete
		// (internal/sync/agentprune.go).
		removed, agentApply, planErr := planRetiredAgentLeftovers(root, r.home, paths)
		if planErr != nil {
			fmt.Fprintf(r.stderr, "ERROR: cannot prune agent leftovers: %v\n", planErr)
			return 1
		}
		applyAgentPrune = agentApply
		for _, agent := range removed {
			retired[agent] = true
		}
		applyRecipePrune, err = planRecipeArtifactPrune(root, r.home, enabled, hooks)
		if err != nil {
			fmt.Fprintf(r.stderr, "ERROR: cannot prune recipe artifacts: %v\n", err)
			return 1
		}
		applyCommandPrune, err = planCommandPrune(root, r.home, paths, fanoutAgents, commands)
		if err != nil {
			fmt.Fprintf(r.stderr, "ERROR: cannot prune recipe commands: %v\n", err)
			return 1
		}
		for i, path := range paths {
			applyRuntimePrunes[i], err = planRuntimeHookPrune(root, path, hooks, retired)
			if err != nil {
				fmt.Fprintf(r.stderr, "ERROR: cannot prune runtime hooks: %v\n", err)
				return 1
			}
		}
		// The prune plan already skipped retired recipes; their stale manifest
		// segments leave only now, after the preflight passed, so a refusal
		// above, or invalid inputs that skip the plan, write nothing.
		dropRetiredRecipes(tomlPath, r.stdout, r.stderr)
	}

	if rc := r.runStep("ai-specs/.gitignore", func(out, errW io.Writer) int {
		return RenderAiSpecsGitignore(tomlPath, aiGitignore, out)
	}); rc != 0 {
		return rc
	}
	if rc := r.runStep("root .gitignore (agent block)", func(out, errW io.Writer) int {
		return RefreshRootGitignoreEmbedded(root, out, errW)
	}); rc != 0 {
		return rc
	}
	if rc := r.runStep("bundled skills + commands", func(out, errW io.Writer) int {
		return RefreshBundled(root, r.home, out, errW)
	}); rc != 0 {
		return rc
	}
	if rc := r.runStep("vendored skills", func(out, errW io.Writer) int {
		return SyncVendoredSkills(root, r.home, out, errW)
	}); rc != 0 {
		return rc
	}
	// The env step (envscaffold.go): example, missing-value warnings,
	// `Wrote <path>`.
	if rc := r.runStep("harness env (ai-specs.env.example)", func(out, errW io.Writer) int {
		return RunEnvScaffold(root, r.home, out, errW)
	}); rc != 0 {
		return rc
	}

	// Recipe capture block (lib/sync.sh L226-272). The three -t temps are
	// created BEFORE the cleanup is registered, so an early failure strands
	// them exactly like the shell (reproduce, do not improve).
	recipeMcpTemp, ok := r.mktemp("-t", "ai-specs-recipe-mcp-XXXXXX")
	if !ok {
		return r.noTempFiles()
	}
	resolvedConfigTemp, ok := r.mktemp("-t", "ai-specs-resolved-config-XXXXXX")
	if !ok {
		return r.noTempFiles()
	}
	resolvedHooksTemp, ok := r.mktemp("-t", "ai-specs-resolved-hooks-XXXXXX")
	if !ok {
		return r.noTempFiles()
	}
	// The shell's EXIT trap registers here, covering all five temps; the two
	// capture files are created after. defer runs when run returns — the whole
	// remainder of the pipeline — so the recipe temps survive the AGENTS step
	// and the fan-out, exactly like the trap.
	var recipeOutFile, recipeErrFile string
	defer func() {
		removeIfSet(recipeMcpTemp)
		removeIfSet(resolvedConfigTemp)
		removeIfSet(resolvedHooksTemp)
		removeIfSet(recipeOutFile)
		removeIfSet(recipeErrFile)
	}()

	recipeOutFile, ok = r.mktemp()
	if !ok {
		return r.noTempFiles()
	}
	recipeErrFile, ok = r.mktemp()
	if !ok {
		return r.noTempFiles()
	}

	recipeRC := 0
	var materialized MaterializeResult
	// The snapshot the recipe materialization resolves stays staged: it may only
	// go live once the whole run succeeded (R1-002/R3-001).
	var pendingSnapshot pendingRuntimeSnapshot
	if outF, err := os.Create(recipeOutFile); err != nil {
		recipeRC = 1
	} else if errF, err := os.Create(recipeErrFile); err != nil {
		outF.Close()
		recipeRC = 1
	} else {
		// GO-07 S14c: the materializer runs in-process. The two capture files
		// keep the shell's observable pair, so the failure replay and the
		// compact/verbose filtering below are untouched; GO-07 S16 takes the
		// recipe names from the return value instead of re-reading the stdout
		// capture with the shell's grep pipeline.
		var materializeErr error
		materialized, materializeErr = MaterializeRecipes(MaterializeRequest{
			ProjectRoot:       root,
			AISpecsHome:       r.home,
			RecipeMCPOut:      &recipeMcpTemp,
			ResolvedConfigOut: &resolvedConfigTemp,
			ResolvedHooksOut:  &resolvedHooksTemp,
			RefreshGates:      opts.refreshGates,
			Stdout:            outF,
			Stderr:            errF,
			SnapshotOut:       &pendingSnapshot,
		})
		if materializeErr != nil {
			recipeRC = 1
		}
		outF.Close()
		errF.Close()
	}

	// `  syncing recipes → a, b`: the names are the recipes that reached their
	// `▸ recipe <id>` line (the shell greps the partial stdout for the same set).
	if recipeNames := strings.Join(materialized.PrintedRecipeIDs, ","); recipeNames != "" {
		fmt.Fprintf(r.stdout, "  syncing recipes → %s\n", strings.ReplaceAll(recipeNames, ",", ", "))
	} else {
		fmt.Fprintln(r.stdout, "  syncing recipes")
	}

	if recipeRC != 0 {
		replayRaw(r.stdout, recipeOutFile)
		replayRaw(r.stderr, recipeErrFile)
		removeIfSet(recipeOutFile)
		removeIfSet(recipeErrFile)
		return recipeRC
	}
	printStepOutput(r.stdout, recipeOutFile, opts.verbose)
	printStepOutput(r.stderr, recipeErrFile, opts.verbose)
	removeIfSet(recipeOutFile)
	removeIfSet(recipeErrFile)

	if inputErr != nil { // Inputs changed during sync; there is no safe plan to apply.
		fmt.Fprintf(r.stderr, "ERROR: cannot plan prune: %v\n", inputErr)
		return 1
	}
	// Upgrade gap (R1-upgrade-enforcement-gap): with no previous snapshot to
	// preserve, publish the staged one BEFORE the launcher is pruned.
	publishedSnapshot := false
	if pendingSnapshot.Found {
		if _, found, _ := projectcache.ReadRuntimeSnapshot(root, r.home); !found {
			if _, err := projectcache.WriteRuntimeSnapshot(root, r.home, pendingSnapshot.Snapshot); err != nil {
				fmt.Fprintf(r.stderr, "ERROR: cannot write the runtime snapshot: %v\n", err)
				return 1
			}
			publishedSnapshot = true
		}
	}
	if err := applyRecipePrune(r.stderr); err != nil {
		fmt.Fprintf(r.stderr, "ERROR: cannot prune recipe artifacts: %v\n", err)
		return 1
	}
	if err := pruneInactiveUserFiles(root, filepath.Join(root, "ai-specs", ".ai-specs.lock"), materialized.ActiveUserFiles, r.stdout); err != nil {
		fmt.Fprintf(r.stderr, "ERROR: cannot prune inactive user files: %v\n", err)
		return 1
	}
	warned, err := applyCommandPrune(r.stderr)
	if err != nil {
		fmt.Fprintf(r.stderr, "ERROR: cannot prune recipe commands: %v\n", err)
		return 1
	}
	if err := applyAgentPrune(r.stdout, r.stderr); err != nil {
		fmt.Fprintf(r.stderr, "ERROR: cannot prune agent leftovers: %v\n", err)
		return 1
	}

	// AGENTS.md: policy gate then render, both native since T3 of U2a. D3 is
	// preserved, not fixed: the policy's failure status is ignored and the gate
	// is its verdict alone, so a manifest the policy cannot read skips the brief
	// (skip notice on stdout, `error: ...` on stderr, exit 0) instead of failing
	// the sync. The silent skip is a separate unit, scheduled after U2.
	if rc := r.runStep("AGENTS.md", func(out, errW io.Writer) int {
		return renderAgentsStep(tomlPath, filepath.Join(root, "AGENTS.md"), resolvedConfigTemp, opts.adoptBrief, out, errW)
	}); rc != 0 {
		return rc
	}

	// Fan-out: AI_SPECS_SYNC_NESTED=1 is exported from here on in the shell;
	// the native runner takes the nested flag directly. Any target failure is
	// exit 1, not the step's rc.
	for i := range paths {
		target := paths[i]
		label := labels[i]
		agentOpts := agentOptions{
			sourceRoot:     root,
			target:         target,
			selectAll:      true,
			syncHookEvents: true,
			commands:       commandSync{owners: commands, warned: warned},
			recipeMCP:      recipeMcpTemp,
			resolvedConfig: resolvedConfigTemp,
			resolvedHooks:  resolvedHooksTemp,
			adoptBrief:     opts.adoptBrief,
			verbose:        opts.verbose,
		}
		rc := r.runStep(label+" → "+target, func(out, errW io.Writer) int {
			if err := applyRuntimePrunes[i](errW); err != nil {
				fmt.Fprintf(errW, "ERROR: cannot prune runtime hooks: %v\n", err)
				return 1
			}
			return runAgentSingle(r, agentOpts, agentStreams{out: out, errW: errW}, true)
		})
		if rc != 0 {
			fmt.Fprintf(r.stderr, "ERROR: sync failed for target %s (%s). Stopped on first failure; previous writes are not rolled back.\n", target, label)
			return 1
		}
	}

	// The lock's [meta] stamp, native since T4c (cli_version.py:206-223 used to
	// run here). It prints nothing on success, exactly like the Python.
	// S9: the steps below change the lock, the snapshot and the hooks. A refused
	// snapshot removal is decided first, then every path they may touch is captured,
	// so a failure at any later step restores the exact prior state.
	retireHooks := !slices.Contains(materialized.EnabledRecipeIDs, worktreeFlowRecipeID)
	if !pendingSnapshot.Found {
		if err := projectcache.CheckRuntimeSnapshotRemovable(root, r.home); err != nil {
			fmt.Fprintf(r.stderr, "ERROR: cannot remove the runtime snapshot: %v\n", err)
			return 1
		}
	}
	journal, err := captureLateJournal(root, r.home, cliversion.LockMetaPath(root), retireHooks)
	if err != nil {
		fmt.Fprintf(r.stderr, "ERROR: cannot read the worktree-flow state: %v\n", err)
		return 1
	}
	fail := func(line string, err error) int {
		fmt.Fprintf(r.stderr, "ERROR: %s: %v\n", line, err)
		if rerr := journal.restore(); rerr != nil {
			fmt.Fprintf(r.stderr, "ERROR: cannot restore the worktree-flow state: %v\n", rerr)
		}
		return 1
	}

	if err := cliversion.StampLockMetaNow(root, r.home); err != nil {
		return fail(fmt.Sprintf("cannot stamp %s", cliversion.LockMetaPath(root)), err)
	}

	if pendingSnapshot.Found && !publishedSnapshot {
		if _, err := projectcache.WriteRuntimeSnapshot(root, r.home, pendingSnapshot.Snapshot); err != nil {
			return fail("cannot write the runtime snapshot", err)
		}
	}

	// S4: a disabled worktree-flow leaves no git hook or snapshot behind. This
	// runs only once the whole run succeeded, so a failed run keeps the gate armed.
	if retireHooks {
		if err := retireWorktreeFlowGitHooks(root, r.stdout); err != nil {
			return fail("cannot retire worktree-flow git hooks", err)
		}
	}
	if !pendingSnapshot.Found {
		if err := projectcache.RemoveRuntimeSnapshot(root, r.home); err != nil {
			return fail("cannot remove the runtime snapshot", err)
		}
	}

	if line := hostNeedsLine(HostNeeds(root, r.home), r.home); line != "" {
		fmt.Fprintln(r.stderr, line)
	}
	if line := memoryLine(root); line != "" {
		fmt.Fprintln(r.stderr, line)
	}
	if LedgerLine != nil {
		if line := LedgerLine(root); line != "" {
			fmt.Fprintln(r.stderr, line)
		}
	}

	fmt.Fprintln(r.stdout, "")
	fmt.Fprintln(r.stdout, "✓ ai-specs sync complete")
	return 0
}

// resolveBootstrapPolicy resolves sync_on_create and inherit_env for a linked
// worktree, preferring the primary checkout's persisted runtime snapshot and
// falling back to the worktree's own snapshot or manifest [recipes.worktree-flow.config].
func (r *runner) resolveBootstrapPolicy(wt WorktreeInfo, tomlPath string) (syncOnCreate bool, inheritEnv string, err error) {
	snap, found, _ := projectcache.ReadRuntimeSnapshot(wt.PrimaryRoot, r.home)
	if !found {
		snap, found, _ = projectcache.ReadRuntimeSnapshot(wt.ProjectRoot, r.home)
	}
	if found {
		inheritEnv, err = CanonicalInheritEnv(snap.EffectiveInheritEnv())
		return snap.EffectiveSyncOnCreate(), inheritEnv, err
	}
	raw, readErr := os.ReadFile(tomlPath)
	if readErr != nil {
		return true, "ai-specs.env", nil
	}
	doc, parseErr := toml.Parse(raw)
	if parseErr != nil {
		return false, "", parseErr
	}
	syncOnCreate = true
	inheritEnv = "ai-specs.env"
	if recipes, ok := doc.Table("recipes"); ok {
		if wf, ok := recipes.Table(worktreeFlowRecipeID); ok {
			if cfg, ok := wf.Table("config"); ok {
				if v, ok := cfg.Bool("sync_on_create"); ok {
					syncOnCreate = v
				}
				if s, ok := cfg.String("inherit_env"); ok {
					inheritEnv = s
				}
			}
		}
	}
	inheritEnv, err = CanonicalInheritEnv(inheritEnv)
	return syncOnCreate, inheritEnv, err
}

// runWorktreeBootstrap performs an offline, cache-only, zero-dirty bootstrap
// for a newly created linked git worktree:
//   - No-op (exit 0) if not a linked worktree, missing ai-specs/ai-specs.toml,
//     or sync_on_create = false.
//   - Never clones/fetches [[deps]] over the network; copies cached dep skills
//     from primaryRoot when available.
//   - Never writes or creates tracked files (AGENTS.md, ai-specs/.ai-specs.lock,
//     ai-specs/.gitignore, root .gitignore, ai-specs.env.example,
//     ai-specs/ai-specs.toml, [[provides.user_files]]).
//   - Materializes only gitignored local agent/runtime outputs and env
//     inheritance symlinks (external linked worktrees only, verified via
//     git check-ignore -q).
func (r *runner) runWorktreeBootstrap(opts options) int {
	targetDir := opts.target
	if targetDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return 0
		}
		targetDir = wd
	}
	absTarget, err := resolveTarget(targetDir)
	if err != nil {
		fmt.Fprintf(r.stderr, "worktree-bootstrap: cannot access %s: %v\n", targetDir, err)
		return 1
	}
	wt, ok := DetectWorktree(absTarget)
	if !ok || !wt.IsLinked {
		return 0
	}
	root := wt.ProjectRoot
	tomlPath := filepath.Join(root, "ai-specs", "ai-specs.toml")
	if fi, statErr := os.Stat(tomlPath); statErr != nil || !fi.Mode().IsRegular() {
		return 0
	}
	if rc := requireProjectTable(tomlPath, r.stderr); rc != 0 {
		return rc
	}
	syncOnCreate, inheritEnv, err := r.resolveBootstrapPolicy(wt, tomlPath)
	if err != nil {
		fmt.Fprintf(r.stderr, "ERROR: %v\n", err)
		return 1
	}
	if !syncOnCreate {
		return 0
	}

	unlock, lockErr := acquireSyncLock(root, r.home)
	if lockErr != nil {
		fmt.Fprintf(r.stderr, "ERROR: cannot acquire sync lock for %s: %v\n", root, lockErr)
		return 1
	}
	defer unlock()

	// Cache-only bundled skills + commands (no lock writes, no project leftovers).
	if _, err := projectcache.EnsureCache(root, r.home); err != nil {
		fmt.Fprintf(r.stderr, "ERROR: cannot prepare cache for %s: %v\n", root, err)
		return 1
	}
	if _, err := flattenBundledSkills(root, r.home); err != nil {
		fmt.Fprintf(r.stderr, "ERROR: %v\n", err)
		return 1
	}
	if _, err := flattenBundledCommands(root, r.home); err != nil {
		fmt.Fprintf(r.stderr, "ERROR: %v\n", err)
		return 1
	}

	// Offline, cache-only materialization into temporary JSON descriptors.
	recipeMcpTemp, ok := r.mktemp("-t", "ai-specs-recipe-mcp-XXXXXX")
	if !ok {
		return r.noTempFiles()
	}
	resolvedConfigTemp, ok := r.mktemp("-t", "ai-specs-resolved-config-XXXXXX")
	if !ok {
		removeIfSet(recipeMcpTemp)
		return r.noTempFiles()
	}
	resolvedHooksTemp, ok := r.mktemp("-t", "ai-specs-resolved-hooks-XXXXXX")
	if !ok {
		removeIfSet(recipeMcpTemp)
		removeIfSet(resolvedConfigTemp)
		return r.noTempFiles()
	}
	defer func() {
		removeIfSet(recipeMcpTemp)
		removeIfSet(resolvedConfigTemp)
		removeIfSet(resolvedHooksTemp)
	}()

	var pendingSnapshot pendingRuntimeSnapshot
	var matBuf, matErr bytes.Buffer
	if _, matErrVal := MaterializeRecipes(MaterializeRequest{
		ProjectRoot:       root,
		AISpecsHome:       r.home,
		RecipeMCPOut:      &recipeMcpTemp,
		ResolvedConfigOut: &resolvedConfigTemp,
		ResolvedHooksOut:  &resolvedHooksTemp,
		BootstrapOnly:     true,
		PrimaryRoot:       wt.PrimaryRoot,
		Stdout:            &matBuf,
		Stderr:            &matErr,
		SnapshotOut:       &pendingSnapshot,
	}); matErrVal != nil {
		if matErr.Len() > 0 {
			fmt.Fprint(r.stderr, matErr.String())
		} else {
			fmt.Fprintf(r.stderr, "ERROR: worktree-bootstrap materialize failed: %v\n", matErrVal)
		}
		return 1
	}

	// Copy any already-vendored in-project deps from primaryRoot into this
	// worktree's cache without touching the network or tracked files.
	copyInprojectDepSkills(root, wt.PrimaryRoot, r.home)
	agentOpts := agentOptions{
		sourceRoot:     root,
		target:         root,
		selectAll:      true,
		syncHookEvents: true,
		recipeMCP:      recipeMcpTemp,
		resolvedConfig: resolvedConfigTemp,
		resolvedHooks:  resolvedHooksTemp,
		verbose:        opts.verbose,
		bootstrapOnly:  true,
	}
	var agentOut, agentErr bytes.Buffer
	if rc := runAgentSingle(r, agentOpts, agentStreams{out: &agentOut, errW: &agentErr}, true); rc != 0 {
		if agentErr.Len() > 0 {
			fmt.Fprint(r.stderr, agentErr.String())
		}
		return 1
	}

	// Non-copying env inheritance symlinks (external linked worktrees only).
	linkedEnv, err := EnsureLinkedWorktreeEnv(wt, inheritEnv)
	if err != nil {
		fmt.Fprintf(r.stderr, "ERROR: %v\n", err)
		return 1
	}
	// Existing direnv setups keep working in worktrees outside the primary.
	if err := ensureWorktreeEnvrc(wt); err != nil {
		fmt.Fprintf(r.stderr, "ERROR: %v\n", err)
		return 1
	}

	// Cache-only runtime snapshot update (outside the repo, zero git dirt).
	if pendingSnapshot.Found {
		if _, err := projectcache.WriteRuntimeSnapshot(root, r.home, pendingSnapshot.Snapshot); err != nil {
			fmt.Fprintf(r.stderr, "ERROR: cannot write the runtime snapshot: %v\n", err)
			return 1
		}
	}

	if opts.verbose {
		fmt.Fprintf(r.stdout, "worktree-bootstrap: root=%s primary=%s nested=%v linked_env=%v\n",
			root, wt.PrimaryRoot, wt.IsNested, linkedEnv)
	}
	return 0
}

// resolvePlan mirrors `PLAN_JSON="$(python3 lib/_internal/target-resolve.py
// <target>)"` — the shell's two call sites are lib/sync.sh:177 (the spine) and
// lib/sync-agent.sh:112 (the standalone agent plan). Since GO-07 S17 the
// resolver runs IN PROCESS: the native port owns the plan bytes, the stderr and
// the exit code, so no Go path execs target-resolve.py any more. The shell
// route keeps its own python call until the dispatcher cutover.
func (r *runner) resolvePlan(projectRoot string) ([]byte, bool) {
	// The port's diagnostics go to the writer the exec used to inherit; a nil
	// writer discards them, exactly as a nil exec stderr did.
	errW := r.stderr
	if errW == nil {
		errW = io.Discard
	}
	var buf bytes.Buffer
	if rc := target.Run([]string{projectRoot}, &buf, errW); rc != 0 {
		return nil, false
	}
	return buf.Bytes(), true
}

// resolveTarget reproduces `cd "$TARGET_PATH" && pwd` without changing the
// process cwd: it verifies the operand is a directory and returns its absolute
// cleaned path. On failure it returns the underlying stat error so the caller
// can print bash's `cd:` diagnostic.
func resolveTarget(target string) (string, error) {
	info, err := os.Stat(target)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", syscall.ENOTDIR
	}
	return filepath.Abs(target)
}

// strerrorText renders a filesystem error the way bash's `cd` does: strerror(3)
// wording with its first letter capitalized. Go's syscall.Errno.String() is the
// same wording in lowercase, so the explicit table exists only to pin the
// common cases and to capitalize everything else.
func strerrorText(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch errno {
		case syscall.ENOENT:
			return "No such file or directory"
		case syscall.ENOTDIR:
			return "Not a directory"
		case syscall.EACCES:
			return "Permission denied"
		case syscall.ELOOP:
			return "Too many levels of symbolic links"
		case syscall.ENAMETOOLONG:
			return "File name too long"
		}
		return capitalizeFirst(errno.Error())
	}
	return capitalizeFirst(err.Error())
}

// capitalizeFirst uppercases the first rune of s, leaving the rest untouched.
func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

// requireProjectTable refuses, before any write, a manifest without a [project]
// table: an empty file is valid TOML but not a project.
func requireProjectTable(tomlPath string, errW io.Writer) int {
	data, err := os.ReadFile(tomlPath)
	if err != nil {
		fmt.Fprintf(errW, "error: %s\n", err)
		return 1
	}
	manifest, err := toml.Parse(data)
	if err != nil {
		fmt.Fprintf(errW, "error: %s\n", err)
		return 1
	}
	if _, ok := manifest.Table("project"); !ok {
		fmt.Fprintf(errW, "ERROR: %s has no [project] table.\n", tomlPath)
		return 1
	}
	return 0
}
