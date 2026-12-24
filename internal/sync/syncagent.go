// syncagent.go — native port of lib/sync-agent.sh (epic [Go 07.S15]).
//
// The port mirrors the shell script's observable contract line by line:
// flag parsing and the exit-2 contract, the standalone target resolution and
// multi-target fan-out (children run nested), and the single-target body
// (materialize fallback with the RECIPE_MCP_TEMP: seam, cache derivation,
// flatten/merge, ensure_target_workspace, per-agent fan-out) with the
// recorded D3/D22/D24 semantics. Steps that already have byte-exact Go ports
// (gitignore render, brief policy, agents/mcp/hooks render, flatten,
// merge-commands, cache paths) call them directly; the recipe materializer runs
// in-process since S14c too (both the resolved-config-only seam and the
// per-target fallback), and since S17 the resolver plan comes from
// internal/target in process as well; every remaining python3 child runs with
// the same argv/cwd/env as the shell did.
//
// Shell facts reproduced deliberately (each pinned by a test or verified
// against bash under set -e): a failing command substitution inside [[ ]]
// falls through to the false branch (the brief-policy gate), while a plain
// assignment's substitution failure kills the script with the child's
// status; cp keeps an existing destination's mode and takes the source's
// mode for a new one; cp -R preserves modes and copies symlinks as links.

package sync

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	shared "ai-specs.dev/worktree-gate/shared"

	"ai-specs.dev/ai-specs/internal/lock"
	"ai-specs.dev/ai-specs/internal/projectcache"
	"ai-specs.dev/ai-specs/internal/skills"
	"ai-specs.dev/ai-specs/internal/toml"
)

// syncAgentCDLineTarget / syncAgentCDLineSource are the lines of the two
// `cd` command substitutions in lib/sync-agent.sh (108 and 110). bash reports
// those numbers in its failing-cd diagnostic; the native spine emits them
// too. Pinned by TestSyncAgentCDLineMatchesShellSource.
const (
	syncAgentCDLineTarget = 108
	syncAgentCDLineSource = 110
)

// syncAgentUsage is the byte-exact body of usage() in lib/sync-agent.sh (a
// quoted heredoc, so nothing is substituted). Pinned by
// TestSyncAgentUsageMatchesShellHeredoc.
const syncAgentUsage = `Usage: ai-specs sync-agent [path] [--all | --<agent>...] [--adopt-brief] [-v|--verbose]
       ai-specs sync-agent --source-root <root> --target <path> [--all | --<agent>...] [--adopt-brief] [-v|--verbose]

Render per-agent configs from the root manifest.

Arguments:
  path             Target path when using the legacy single-target form

Flags:
  --source-root    Root project that owns ai-specs/ai-specs.toml (default: target)
  --target         Target directory receiving derived local artifacts
  --resolved-hooks Pre-resolved runtime-hooks JSON (from recipe-materialize)
  --adopt-brief   Hand a hand-written AGENTS.md to ai-specs; refused while it has lines the generated one lacks.
                  Only the user runs it; an agent must not
  --all            All agents listed under [agents].enabled in ai-specs.toml
  --claude         Claude Code  (CLAUDE.md, .claude/skills, .mcp.json)
  --cursor         Cursor       (.cursor/mcp.json)
  --opencode       OpenCode     (opencode.json, .opencode/skills, .opencode/commands)
  --codex          Codex        (.codex/config.toml)
  --copilot        GitHub Copilot (.github/copilot-instructions.md)
  --gemini         Gemini CLI   (GEMINI.md, .gemini/skills, .gemini/settings.json)
  --pi             Pi (pi.dev)  (.pi/skills, .pi/mcp.json)
  --omp            Oh My Pi     (.omp/skills, .omp/mcp.json, .omp/commands)
  --antigravity    Antigravity  (.agents/plugins/ai-specs/)
  -v, --verbose    Print full per-step detail instead of compact summaries

If no selector is given, defaults to --all.
`

// agentOptions is the parsed sync-agent command line.
type agentOptions struct {
	target             string
	sourceRoot         string
	recipeMCP          string
	resolvedConfig     string
	resolvedHooks      string
	syncHookEvents     bool
	commands           commandSync
	adoptBrief         bool
	selectAll          bool
	selected           []string
	verbose            bool
	bootstrapOnly      bool
	explicitSourceRoot bool
	explicitTarget     bool
}

// RunAgent is the in-process entry point for the `sync-agent` verb. args[0]
// is the verb itself and is dropped, exactly like sync.Run.
func RunAgent(args []string, home string, stdin io.Reader, stdout, stderr io.Writer) int {
	rest := args
	if len(rest) > 0 {
		rest = rest[1:]
	}
	opts, code, done := parseAgentFlags(rest, stdout, stderr)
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
	s := agentStreams{out: stdout, errW: stderr}
	script := filepath.Join(home, "lib", "sync-agent.sh")

	// lib/sync-agent.sh:107-108 — TARGET_PATH defaults to pwd, then is
	// resolved through `cd ... && pwd`.
	target := opts.target
	if target == "" {
		wd, err := os.Getwd()
		if err != nil {
			return 1
		}
		target = wd
	}
	absTarget, err := resolveTarget(target)
	if err != nil {
		fmt.Fprintf(stderr, "%s: line %d: cd: %s: %s\n", script, syncAgentCDLineTarget, target, strerrorText(err))
		return 1
	}
	// lib/sync-agent.sh:109-110 — SOURCE_ROOT defaults to the RESOLVED
	// target path, then is resolved too.
	sourceRoot := opts.sourceRoot
	if sourceRoot == "" {
		sourceRoot = absTarget
	}
	absSource, err := resolveTarget(sourceRoot)
	if err != nil {
		fmt.Fprintf(stderr, "%s: line %d: cd: %s: %s\n", script, syncAgentCDLineSource, sourceRoot, strerrorText(err))
		return 1
	}

	// Standalone mode (lib/sync-agent.sh:112-172): neither flag was given
	// explicitly. With more than one resolved target the root manifest fans
	// out to per-target nested children; with 0 or 1 the shell falls through
	// keeping the ORIGINAL paths (it never adopts the resolved root for the
	// single-target body).
	if !opts.explicitSourceRoot && !opts.explicitTarget {
		planJSON, ok := r.resolvePlan(absTarget)
		if !ok {
			fmt.Fprintln(stderr, "ERROR: target resolution failed before any writes.")
			return 1
		}
		// The shell's ROOT_PATH/RESOLVED_TARGETS extraction (the two inline
		// python heredocs of lib/sync-agent.sh:121-127) dies on a malformed plan
		// (json.JSONDecodeError) and on a plan without "root" (KeyError:
		// 'root'), both BEFORE any write, with FROZEN stderr bytes. Since S17
		// the plan is produced in process, so this path is defensive only — and
		// it stays pinned by TestStandalonePlanDiagnostics.
		p, ok := extractStandalonePlan(planJSON, stderr)
		if !ok {
			return 1
		}
		if len(p.Targets) > 1 {
			return r.runAgentStandaloneFanout(p.Root, opts, p, s)
		}
	}

	// Agent-path preflight before ANY write of this run: runAgentSingle's
	// materialize fallback prunes lock deps and can write the lock, so the
	// refusal must come first (S1, T6 follow-up).
	if targets := selectedAgentsFor(filepath.Join(absSource, "ai-specs", "ai-specs.toml"), opts); len(targets) > 0 {
		if rc := preflightAgentPaths(absSource, absTarget, home, targets, stderr); rc != 0 {
			return 1
		}
	}

	child := agentOptions{
		sourceRoot:     absSource,
		target:         absTarget,
		recipeMCP:      opts.recipeMCP,
		resolvedConfig: opts.resolvedConfig,
		resolvedHooks:  opts.resolvedHooks,
		adoptBrief:     opts.adoptBrief,
		selectAll:      opts.selectAll,
		selected:       opts.selected,
		verbose:        opts.verbose,
	}
	return runAgentSingle(r, child, s, nestedFromEnv())
}

// nestedFromEnv mirrors the `[[ "${AI_SPECS_SYNC_NESTED:-0}" != "1" ]]`
// framing guards: exactly the value "1" suppresses banner and footer.
func nestedFromEnv() bool {
	return os.Getenv("AI_SPECS_SYNC_NESTED") == "1"
}

// pyJSONDecodeErrPlanBytes / pyKeyErrRootBytes are the STABLE PORTABLE
// diagnostics for the standalone plan extraction (human decision
// 2026-10-04: pinned local Python traceback constants were REJECTED — the
// interpreter/install-anchored bytes under /usr/bin/python3 3.9.6 vs
// 3.13/3.14 proved them non-portable). They preserve the oracle's FROZEN
// diagnostic meaning — exit 1, the exception-class distinction
// (JSONDecodeError vs KeyError: 'root'), no banner and no writes before the
// failure — while the traceback formatting, interpreter paths and frames
// are TOLERANT by contract (docs/go-migration-parity-contract.md).
const pyJSONDecodeErrPlanBytes = "ERROR: resolver plan is not valid JSON (json.JSONDecodeError)\n"

const pyKeyErrRootBytes = "ERROR: resolver plan is missing the \"root\" key (KeyError: 'root')\n"

// extractStandalonePlan mirrors the shell's ROOT_PATH/RESOLVED_TARGETS
// extraction from the resolver plan. A malformed body and a body without
// "root" are two distinct failure classes, each with its own STABLE PORTABLE
// diagnostic: the report is written to stderr and ok is false.
func extractStandalonePlan(planJSON []byte, stderr io.Writer) (plan, bool) {
	var rawPlan map[string]json.RawMessage
	if err := json.Unmarshal(planJSON, &rawPlan); err != nil {
		fmt.Fprint(stderr, pyJSONDecodeErrPlanBytes)
		return plan{}, false
	}
	rawRoot, ok := rawPlan["root"]
	if !ok {
		fmt.Fprint(stderr, pyKeyErrRootBytes)
		return plan{}, false
	}
	var p plan
	if err := json.Unmarshal(planJSON, &p); err != nil {
		fmt.Fprint(stderr, pyJSONDecodeErrPlanBytes)
		return plan{}, false
	}
	if p.Root == "" && string(bytes.TrimSpace(rawRoot)) == "null" {
		// json["root"] → None prints as `None`, which the shell then uses
		// verbatim as ROOT_PATH (no KeyError). Reproduced faithfully.
		p.Root = "None"
	}
	return p, true
}

// runAgentStandaloneFanout is lib/sync-agent.sh's multi-target branch: the
// public-root banner, the --resolved-config-only seam, then one nested child
// per resolved target, stopping on the first failure.
func (r *runner) runAgentStandaloneFanout(root string, opts agentOptions, p plan, s agentStreams) int {
	fmt.Fprintln(s.out, "")
	fmt.Fprintln(s.out, "ai-specs sync-agent")
	fmt.Fprintf(s.out, "  source root: %s\n", root)
	fmt.Fprintf(s.out, "  planning:    %s\n", root)
	paths := make([]string, len(p.Targets))
	for i, t := range p.Targets {
		paths[i] = t.Path
	}
	fmt.Fprintf(s.out, "  targets:     %s\n", strings.Join(paths, " "))
	fmt.Fprintln(s.out, "  mode:        public root fan-out (declared-only)")
	fmt.Fprintln(s.out, "")

	// Agent-path preflight for every target, before the first write of any of
	// them (the children repeat it; they would run after this target's own
	// writes otherwise).
	fanoutAgents := selectedAgentsFor(filepath.Join(root, "ai-specs", "ai-specs.toml"), opts)
	for _, resolvedTarget := range paths {
		if rc := preflightAgentPaths(root, resolvedTarget, r.home, fanoutAgents, s.errW); rc != 0 {
			return 1
		}
	}

	// Resolved-config for subrepo AGENTS.md enrichment: deliberately
	// copy-free/hook-free/lock-free (--resolved-config-only), merged onto the
	// script's stdout by the shell's `2>&1` (one fd, kernel write order).
	resolvedConfigTemp, mkErrText, ok := r.mktempCapture("-t", "ai-specs-resolved-config-XXXXXX")
	if !ok {
		fmt.Fprint(s.errW, mkErrText)
		return 1
	}
	defer removeIfSet(resolvedConfigTemp)
	// GO-07 S14c: the resolved-config-only mode runs in-process. Its stderr is
	// merged onto s.out exactly like the shell's `2>&1`, and a failure keeps the
	// caller's own advisory warning on s.errW.
	if err := BuildResolvedConfigOnly(ResolvedConfigOnlyRequest{
		ProjectRoot: root,
		AISpecsHome: r.home,
		Out:         resolvedConfigTemp,
		Stdout:      s.out,
		Stderr:      s.out,
	}); err != nil {
		fmt.Fprintln(s.errW, "WARNING: resolved-config generation failed; subrepo AGENTS.md will be rendered without structured fields.")
	}

	forward := agentOptions{
		sourceRoot:     root,
		recipeMCP:      "", // every standalone child materializes itself
		resolvedConfig: resolvedConfigTemp,
		adoptBrief:     opts.adoptBrief,
		selectAll:      opts.selectAll,
		selected:       opts.selected,
		verbose:        opts.verbose,
	}
	// lib/sync-agent.sh:156-161 — --resolved-config is forwarded only when
	// the temp exists; mktemp already created the file, so a failed
	// materialize still forwards the empty file, exactly like the shell.
	if !isRegularFilePath(resolvedConfigTemp) {
		forward.resolvedConfig = ""
	}
	for _, resolvedTarget := range paths {
		child := forward
		child.target = resolvedTarget
		fmt.Fprintf(s.out, "  syncing %s\n", resolvedTarget)
		if rc := runAgentSingle(r, child, s, true); rc != 0 {
			fmt.Fprintf(s.errW, "ERROR: sync-agent failed for target: %s\n", resolvedTarget)
			fmt.Fprintln(s.errW, "       Stopped on first failure; no overall success reported.")
			return 1
		}
	}
	fmt.Fprintln(s.out, "")
	fmt.Fprintln(s.out, "✓ sync-agent complete")
	return 0
}

// agentStreams are the output streams of one agent-runner invocation. They
// differ from r.stdout/r.stderr when the fan-out runs as a captured parent
// step (the sync spine) rather than at the top level.
type agentStreams struct {
	out  io.Writer
	errW io.Writer
}

// agentRun is one resolved single-target run: the shell's script-level
// variables between the flag loop and the final footer.
type agentRun struct {
	r      *runner
	out    io.Writer
	errW   io.Writer
	nested bool // AI_SPECS_SYNC_NESTED=1: banner/footer suppressed

	sourceRoot string
	targetPath string
	tomlPath   string

	recipeMCP string
	// recipeMCPTemp is the file materialize wrote the recipe-MCP document to
	// when no --recipe-mcp was given. It is read later in runBody and removed
	// on the way out, like the capture temp above it.
	recipeMCPTemp  string
	resolvedConfig string
	resolvedHooks  string
	syncHookEvents bool
	commands       commandSync
	adoptBrief     bool
	verbose        bool
	bootstrapOnly  bool
	selectAll      bool
	selected       []string

	enabledAgents       []string
	unknownAgents       int // reported, never aborts the loop; ends the run nonzero
	mcpCount            int
	skillsSource        string
	commandsSource      string
	resolvedSkillsDir   string
	mergedCommandsDir   string
	blockedInstructions []string
}

// runAgentSingle executes one single-target run: the shell's body from the
// manifest guard to the footer. nested suppresses the framing.
func runAgentSingle(r *runner, opts agentOptions, s agentStreams, nested bool) int {
	a, rc := buildAgentRun(r, opts, s, nested)
	if rc != 0 {
		return rc
	}
	return a.runBody()
}

// buildAgentRun performs everything the shell does before the D24 gate:
// manifest guard, materialize fallback, cache derivation with the flatten and
// merge steps, and enabled-agent resolution.
func buildAgentRun(r *runner, opts agentOptions, s agentStreams, nested bool) (*agentRun, int) {
	a := &agentRun{
		r:              r,
		out:            s.out,
		errW:           s.errW,
		nested:         nested,
		sourceRoot:     opts.sourceRoot,
		targetPath:     opts.target,
		tomlPath:       filepath.Join(opts.sourceRoot, "ai-specs", "ai-specs.toml"),
		recipeMCP:      opts.recipeMCP,
		resolvedConfig: opts.resolvedConfig,
		resolvedHooks:  opts.resolvedHooks,
		syncHookEvents: opts.syncHookEvents,
		commands:       opts.commands,
		adoptBrief:     opts.adoptBrief,
		verbose:        opts.verbose,
		bootstrapOnly:  opts.bootstrapOnly,
		selectAll:      opts.selectAll,
		selected:       opts.selected,
	}

	// Guard before any recipe/flatten work (lib/sync-agent.sh:178-186): an
	// uninitialized project gets the init hint, not a materialize error.
	if !isRegularFilePath(a.tomlPath) {
		fmt.Fprintf(s.errW, "ERROR: %s not found. Run 'ai-specs init %s' first.\n", a.tomlPath, a.sourceRoot)
		return nil, 1
	}

	// Cache containment before the materialize fallback's first write (S1): a
	// redirected `.recipe` or `resolved-skills` must refuse with nothing written,
	// including the skill copies the fallback would prune.
	if rc := cachePreflight(a.sourceRoot, r.home, s.errW); rc != 0 {
		return nil, rc
	}

	// Materialize fallback (lib/sync-agent.sh:191-202): when --recipe-mcp is
	// absent, run materialize now with both streams captured to one temp file
	// and parse RECIPE_MCP_TEMP: out of it. Failure prints the full output
	// minus the marker line and exits 1. A mktemp failure replays mktemp's
	// OWN stderr (the oracle's `$(mktemp ...)` lets the child's stderr pass
	// through before the set -e death) and exits 1.
	if a.recipeMCP == "" {
		outPath, mkErrText, ok := r.mktempCapture("-t", "ai-specs-materialize-XXXXXX")
		if !ok {
			fmt.Fprint(s.errW, mkErrText)
			return nil, 1
		}
		defer removeIfSet(outPath)
		// GO-07 S16: the recipe-MCP temp path comes from the materializer's
		// return value, not from grepping the merged capture for the marker
		// (the marker line itself is still printed, because the coexisting shell
		// route greps it).
		recipeMCPTemp, rc := r.materializeMerged(a.sourceRoot, outPath)
		if rc != 0 {
			fmt.Fprintln(s.errW, "ERROR: recipe materialize failed")
			replayExceptMarker(s.errW, outPath)
			return nil, 1
		}
		a.recipeMCP = recipeMCPTemp
		a.recipeMCPTemp = recipeMCPTemp
	}

	// Cache derivation (lib/sync-agent.sh:291-296). The shell's command
	// substitution dies with the child's rc on failure; ensure_cache errors
	// propagate the same way.
	resolvedSkills, rc := deriveCachePath(r, s.errW, a.sourceRoot, projectcache.ResolvedSkillsDir)
	if rc != 0 {
		return nil, rc
	}
	a.resolvedSkillsDir = resolvedSkills
	if rc := r.runStepW(s.out, s.errW, "flatten resolved skills", func(out, errW io.Writer) int {
		return skills.Flatten(a.sourceRoot, resolvedSkills, r.home, out, errW)
	}); rc != 0 {
		return nil, rc
	}
	cacheRoot, rc := deriveCachePath(r, s.errW, a.sourceRoot, projectcache.CacheRoot)
	if rc != 0 {
		return nil, rc
	}
	merged := filepath.Join(cacheRoot, "merged-commands")
	a.mergedCommandsDir = merged
	if rc := r.runStepW(s.out, s.errW, "merge commands", func(out, errW io.Writer) int {
		n, err := projectcache.MergeCommands(a.sourceRoot, merged, r.home, out, errW)
		if err != nil {
			fmt.Fprintf(errW, "error: %s\n", err)
			return 1
		}
		fmt.Fprintf(out, "  ✓ merged %d command file(s) → %s\n", n, merged)
		return 0
	}); rc != 0 {
		return nil, rc
	}

	enabled, rc := readEnabledAgents(a.tomlPath, s.errW)
	if rc != 0 {
		return nil, rc
	}
	a.enabledAgents = enabled
	return a, 0
}

// deriveCachePath mirrors `$(python3 project-cache.py ROOT path KIND)`:
// ensure_cache first (its failure is Python's uncaught RuntimeError, rc 1),
// then the derived path.
func deriveCachePath(r *runner, errW io.Writer, projectRoot string, fn func(root, cliHome string) string) (string, int) {
	if _, err := projectcache.EnsureCache(projectRoot, r.home); err != nil {
		fmt.Fprintf(errW, "error: %s\n", err)
		return "", 1
	}
	return fn(projectRoot, r.home), 0
}

// readEnabledAgents mirrors ENABLED_JSON + the json → print loop: every
// element of [agents].enabled in manifest order, empty strings dropped.
func readEnabledAgents(tomlPath string, errW io.Writer) ([]string, int) {
	data, err := os.ReadFile(tomlPath)
	if err != nil {
		fmt.Fprintf(errW, "error: %s\n", err)
		return nil, 1
	}
	manifest, err := toml.Parse(data)
	if err != nil {
		// The shell's ENABLED_JSON substitution dies rc 1 on a toml-read
		// failure; the port keeps the status and prints one error line.
		fmt.Fprintf(errW, "error: %s\n", err)
		return nil, 1
	}
	agents, _ := manifest.Table("agents")
	var raw any
	if agents != nil {
		raw, _ = agents.Get("enabled")
	}
	if _, isList := raw.([]any); raw != nil && !isList {
		fmt.Fprintln(errW, "error: [agents].enabled must be a list of agent names")
		return nil, 1
	}
	return normalizedStringList(raw), 0
}

// normalizedStringList mirrors toml-read.py's _normalize_string_list
// (lib/_internal/toml-read.py:47-58), which read_agents applies to
// [agents].enabled: keep only STRIPPED non-empty strings; non-string items
// are dropped, never repr'd. The canonical Go port lives in
// internal/config (normalizedStringList); it is unexported, so the exact
// semantics are reproduced here rather than widening that package's
// surface.
//
// The value is then printed by the shell (`print(a)` per element) and read
// back through `while IFS= read -r` (lib/sync-agent.sh:391-394), so an
// element's EMBEDDED newlines split it into several agent entries; only
// non-empty lines survive the `[[ -n "$agent" ]]` guard, and \r is retained
// inside a piece (read splits on \n only). Measured RED probes:
// "\u001cclaude" strips to claude (Python isspace includes the information
// separators U+001C–U+001F; Go unicode.IsSpace does not), and "a\nb" yields
// agents a and b. Internal blank lines, a trailing newline and a CR are all
// verified against the while-read oracle (TestAgentsReadLoopSplitting).
func normalizedStringList(raw any) []string {
	out := []string{}
	for _, item := range plainList(raw) {
		s, ok := item.(string)
		if !ok {
			continue
		}
		s = pyStrStrip(s)
		for _, piece := range strings.Split(s, "\n") {
			if piece != "" {
				out = append(out, piece)
			}
		}
	}
	return out
}

// pyStrStrip mirrors Python str.strip() with no arguments: every character
// where str.isspace() is true. Python's isspace INCLUDES U+001C–U+001F
// (information separators); Go's unicode.IsSpace does not, so the predicate
// adds them explicitly. Measured oracle: "\u001cclaude" → "claude".
func pyStrStrip(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || (r >= 0x001C && r <= 0x001F)
	})
}

// plainList mirrors doctor's asPlainList: the TOML array forms a plain list.
func plainList(raw any) []any {
	switch x := raw.(type) {
	case []any:
		return x
	}
	return nil
}

// runBody is the shell body from the agent-selection guard to the footer
// (lib/sync-agent.sh:394-551).
func (a *agentRun) runBody() int {
	// The recipe-MCP temp is read further down (syncMCP) and dies with this run.
	defer removeIfSet(a.recipeMCPTemp)

	// Agent selection: --all or no selector → [agents].enabled; otherwise the
	// explicit selectors.
	targets := a.selected
	if a.selectAll || len(a.selected) == 0 {
		targets = a.enabledAgents
	}

	// Agent-path preflight (S1, parity contract §4): a real directory or file
	// where an agent's skills symlink belongs is a hard error, never removed,
	// and no agent destination may be reached through a symlinked ancestor.
	// Checked for every agent of this run BEFORE any target write, so a nested
	// or direct run is safe even when the early entry-point preflight is
	// bypassed (sync spine child runs).
	if rc := preflightAgentPaths(a.sourceRoot, a.targetPath, a.r.home, targets, a.errW); rc != 0 {
		return rc
	}

	// D24 (lib/sync-agent.sh:403-410): ensure the target workspace BEFORE
	// reporting success, so a subrepo still receives its artifacts and a root
	// workspace missing AGENTS.md fails instead of exiting 0.
	if len(targets) == 0 {
		if rc := a.ensureTargetWorkspace(a.out, a.errW); rc != 0 {
			return rc
		}
		fmt.Fprintln(a.errW, "WARNING: no agents to sync. Set [agents].enabled in ai-specs.toml.")
		return 0
	}

	// MCP_COUNT (lib/sync-agent.sh:412-425): manifest [mcp.*] keys plus the
	// recipe-mcp JSON top-level entries, purely for the banner and the mcp
	// gate. The shell's inline python dies rc 1 on a malformed manifest.
	count, err := a.mcpServerCount()
	if err != nil {
		// The oracle's inline python dies with an uncaught traceback (rc 1);
		// the port prints the stable portable class-correct diagnostic
		// (contract: recipe-mcp fatal-error framing — formatting/frames
		// TOLERANT, class distinction and exit 1 FROZEN).
		fmt.Fprintln(a.errW, err.Error())
		return 1
	}
	a.mcpCount = count

	if !a.nested {
		fmt.Fprintln(a.out, "")
		fmt.Fprintln(a.out, "ai-specs sync-agent")
		fmt.Fprintf(a.out, "  source root: %s\n", a.sourceRoot)
		fmt.Fprintf(a.out, "  target:      %s\n", a.targetPath)
		fmt.Fprintf(a.out, "  agents:      %s\n", strings.Join(targets, " "))
		enabled := "(none)"
		if len(a.enabledAgents) > 0 {
			enabled = strings.Join(a.enabledAgents, " ")
		}
		fmt.Fprintf(a.out, "  enabled:     %s\n", enabled)
		fmt.Fprintf(a.out, "  mcp:         %d server(s)\n", a.mcpCount)
		fmt.Fprintln(a.out, "")
		fmt.Fprintln(a.out, "  derived artifacts: AGENTS.md, ai-specs/.gitignore, ai-specs/skills/**, ai-specs/commands/**, agent-configs")
	}

	if rc := a.ensureTargetWorkspace(a.out, a.errW); rc != 0 {
		return rc
	}

	// For the root workspace agents consume from the cache flatten + merged
	// commands; other targets consume from their mirrored artifacts.
	if a.targetPath == a.sourceRoot {
		a.skillsSource = a.resolvedSkillsDir
		a.commandsSource = a.mergedCommandsDir
	} else {
		a.skillsSource = filepath.Join(a.targetPath, "ai-specs", "skills")
		a.commandsSource = filepath.Join(a.targetPath, "ai-specs", "commands")
	}

	for _, agent := range targets {
		agentName := agent
		if rc := a.r.runStepW(a.out, a.errW, agentName, func(out, errW io.Writer) int {
			return a.syncOneAgent(agentName, out, errW)
		}); rc != 0 {
			return rc
		}
	}
	if len(a.blockedInstructions) > 0 {
		fmt.Fprintf(a.errW, "ERROR: %d agent instruction file(s) were left untouched (%s); the other agents were synced.\n", len(a.blockedInstructions), strings.Join(a.blockedInstructions, ","))
		return 1
	}

	if a.unknownAgents > 0 {
		fmt.Fprintf(a.errW, "ERROR: %d unknown agent(s) in the agent list; the others were synced.\n", a.unknownAgents)
		return 1
	}

	if !a.nested {
		fmt.Fprintln(a.out, "")
		fmt.Fprintln(a.out, "✓ sync-agent complete")
	}
	return 0
}

// mcpServerCount is the inline python heredoc of lib/sync-agent.sh:412-425:
// len([mcp.*] keys) + len(recipe-mcp JSON top level). A missing or malformed
// recipe-mcp JSON counts as empty (FileNotFoundError / JSONDecodeError).
func (a *agentRun) mcpServerCount() (int, error) {
	data, err := os.ReadFile(a.tomlPath)
	if err != nil {
		// Manifest fatal path: the ESTABLISHED contract (outside the
		// recipe-mcp tolerance) keeps the `error: ` prefix (MC2 pin).
		return 0, fmt.Errorf("error: %s", err)
	}
	manifest, err := toml.Parse(data)
	if err != nil {
		return 0, fmt.Errorf("error: %s", err)
	}
	count := 0
	if mcp, ok := manifest.Table("mcp"); ok {
		count += len(mcp.Keys())
	}
	if a.recipeMCP != "" {
		raw, rerr := os.ReadFile(a.recipeMCP)
		if rerr != nil {
			if os.IsNotExist(rerr) {
				return count, nil // FileNotFoundError → pass
			}
			// Other read errors are UNCAUGHT in the oracle (script dies rc 1).
			// Portable class-correct diagnostic (final bounded round F3): the
			// Python exception class is named, no interpreter paths/frames.
			return 0, fmt.Errorf("ERROR: recipe-mcp read failed (%s): %s", mcpReadClass(rerr), a.recipeMCP)
		}
		var v any
		if jerr := json.Unmarshal(raw, &v); jerr != nil {
			return count, nil // JSONDecodeError (malformed/empty) → pass
		}
		switch x := v.(type) {
		case map[string]any:
			count += len(x)
		case []any:
			count += len(x) // measured RED: "[1,2]" → 2 server(s)
		case string:
			count += utf8.RuneCountInString(x) // Python len(str): code points; "abc" → 3
		default:
			// number/bool/null: len() raises TypeError, uncaught → death rc 1
			// (measured RED: "123" → traceback, rc 1). Class-correct portable
			// diagnostic (F3) — the previous text ("object of unsized type")
			// was invented without meaning.
			return 0, fmt.Errorf("ERROR: recipe-mcp JSON has no len (TypeError)")
		}
	}
	return count, nil
}

// mcpReadClass maps a recipe-mcp read error to the Python exception class the
// oracle would raise for it (open() semantics, maintainer closure MC1):
// EISDIR → IsADirectoryError, ENOTDIR → NotADirectoryError, EACCES and EPERM
// → PermissionError, otherwise OSError.
func mcpReadClass(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch errno {
		case syscall.EISDIR:
			return "IsADirectoryError"
		case syscall.ENOTDIR:
			return "NotADirectoryError"
		case syscall.EACCES, syscall.EPERM:
			return "PermissionError"
		}
	}
	return "OSError"
}

// ensureTargetWorkspace is lib/sync-agent.sh:357-386.
func (a *agentRun) ensureTargetWorkspace(out, errW io.Writer) int {
	targetAgentsMD := filepath.Join(a.targetPath, "AGENTS.md")
	if a.targetPath == a.sourceRoot {
		if !isRegularFilePath(targetAgentsMD) {
			if a.bootstrapOnly {
				return 0
			}
			fmt.Fprintf(errW, "ERROR: %s not found. Run 'ai-specs init %s' first.\n", targetAgentsMD, a.targetPath)
			return 1
		}
		return 0
	}

	targetAiSpecs := filepath.Join(a.targetPath, "ai-specs")
	// Containment before the first write of the mirror (T6d): `sub-ai-specs`
	// may be a symlink; the mirror must never land outside the target.
	if err := projectWriteGuard(a.targetPath, targetAiSpecs, true); err != nil {
		fmt.Fprintf(errW, "    ✗ %s\n", err)
		return 1
	}
	// `mkdir -p "$TARGET_AI_SPECS"` runs bare at top level (set -e): the
	// mkdir binary prints its coreutils shape — an occupied leaf is File
	// exists — and the script dies rc 1 (measured RED probe P4).
	if err := mkdirPMirror(targetAiSpecs); err != nil {
		printChildErr(errW, "mkdir", err)
		return 1
	}
	// Subrepo/fan-out side-output: the gitignore render goes through run_step
	// like every other step so compact mode filters its ✓ line.
	if rc := a.r.runStepW(out, errW, "ai-specs/.gitignore", func(stepOut, stepErr io.Writer) int {
		return RenderAiSpecsGitignore(a.tomlPath, filepath.Join(targetAiSpecs, ".gitignore"), stepOut)
	}); rc != 0 {
		return rc
	}
	// Artifact scope (S6): under the subrepo policy the target owns its odd/ tree,
	// so the session that runs there never has to create it or reach the superproject.
	if artifactScopeIsSubrepo(a.tomlPath) {
		if rc := a.r.runStepW(out, errW, "odd/", func(stepOut, stepErr io.Writer) int {
			return ensureOddScaffold(a.targetPath, stepOut, stepErr)
		}); rc != 0 {
			return rc
		}
	}
	if rc := mirrorDirectory(a.targetPath, a.resolvedSkillsDir, filepath.Join(targetAiSpecs, "skills"), errW); rc != 0 {
		return rc
	}
	if rc := mirrorDirectory(a.targetPath, a.mergedCommandsDir, filepath.Join(targetAiSpecs, "commands"), errW); rc != 0 {
		return rc
	}

	// Brief policy gate (lib/sync-agent.sh:371). A failing command
	// substitution inside [[ ]] falls through to the false branch under set
	// -e (verified against bash), so a policy error lands in the else path.
	enabled, err := EvaluateBriefRender(a.tomlPath)
	if err != nil {
		fmt.Fprintf(errW, "error: %v\n", err)
		enabled = false
	}
	if enabled {
		opts := RenderAgentsOptions{PreserveIfRuntimeBrief: true, AdoptBrief: a.adoptBrief}
		if a.resolvedConfig != "" && isRegularFilePath(a.resolvedConfig) {
			opts.ResolvedConfigPath = a.resolvedConfig
		}
		// The shell calls agents-render.py directly (not through run_step):
		// its output is unfiltered in both compact and verbose mode.
		_, _, rc := RenderAgentsFile(a.tomlPath, targetAgentsMD, opts, out, errW)
		return rc
	}
	if !isRegularFilePath(targetAgentsMD) {
		fmt.Fprintf(errW, "ERROR: %s not found and brief.render = false.\n", targetAgentsMD)
		fmt.Fprintln(errW, "       Create AGENTS.md manually or set [brief].render = true.")
		return 1
	}
	fmt.Fprintln(out, "    ℹ skipped AGENTS.md (brief.render = false)")
	return 0
}

// agentPathFields are the platform rows that name a destination sync writes for
// an agent, relative to the run's target.
var agentPathFields = []string{
	"instructions_path", "skills_dir", "mcp_config_path", "commands_dir", "runtime_hooks_target",
}

// symlinkedAncestorOutside reports the first symlinked ancestor of dest below
// targetPath that does not fully resolve inside root (the MAIN project root, so
// a declared subrepo's links to root-owned directories are allowed) or inside
// targetPath itself (an external declared target). A link that cannot be
// resolved (dangling, loop) counts as outside: if in doubt, refuse. T6b.
func symlinkedAncestorOutside(root, targetPath, dest string) (string, bool) {
	rel, err := filepath.Rel(targetPath, dest)
	if err != nil {
		return dest, false
	}
	dir := filepath.Dir(rel)
	if dir == "." {
		return "", false
	}
	cur := targetPath
	for _, part := range strings.Split(dir, string(filepath.Separator)) {
		if part == "." || part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		info, statErr := os.Lstat(cur)
		if statErr != nil || info.Mode()&os.ModeSymlink == 0 {
			continue
		}
		resolved, rerr := filepath.EvalSymlinks(cur)
		if rerr != nil {
			return cur, true
		}
		// Compare against the RESOLVED roots: the platform's temp/home paths are
		// themselves reached through symlinks (/var → /private/var).
		rootReal := projectcache.ResolvePath(root)
		if !shared.TemplatePathContained(rootReal, resolved) &&
			!shared.TemplatePathContained(projectcache.ResolvePath(targetPath), resolved) {
			return cur, true
		}
		// Inside the root is not enough: an agent parent may not resolve into the
		// reconciled project tree or the repository (T6c follow-up).
		for _, tree := range protectedTrees {
			if shared.TemplatePathContained(filepath.Join(rootReal, tree), resolved) {
				return cur, true
			}
		}
	}
	return "", false
}

// preflightAgentPaths is the ONE ownership check `sync` and `sync-agent` share
// before their first write (S1, parity contract §4): a real directory or file
// where an agent's skills symlink belongs is a hard error (never removed), an
// existing real agent commands directory is checked for unrecognized user files
// before migration, and no agent destination may be reached through a symlinked
// ancestor below the project root — otherwise the write would land outside the
// project. A symlink at the skills/commands path itself is legal (correct,
// stale or dangling: it is relinked), so only ANCESTORS are refused.
func preflightAgentPaths(root, targetPath, home string, targets []string, errW io.Writer) int {
	for _, agent := range targets {
		if _, ok := platformGet(agent, "native"); !ok {
			continue // counted by the per-agent loop
		}
		for _, field := range agentPathFields {
			rel, _ := platformGet(agent, field)
			if rel == "" {
				continue
			}
			path := filepath.Join(targetPath, rel)
			if field == "skills_dir" {
				if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink == 0 {
					fmt.Fprintf(errW, "    ✗ refuse to overwrite non-symlink: %s — move what is yours to ai-specs/skills/, then delete it so ai-specs can create the symlink\n", path)
					return 1
				}
			}
			if ancestor, bad := symlinkedAncestorOutside(root, targetPath, path); bad {
				fmt.Fprintf(errW, "    ✗ ancestor path is a symlink: %s — replace it with a real directory so ai-specs can write inside the project\n", ancestor)
				return 1
			}
			// The listed destination is not the whole story: the write follows
			// its leaf or a generated child. Guard the resolved location too.
			followLeaf := field != "skills_dir" && field != "instructions_path" && field != "commands_dir"
			if field == "commands_dir" && agentPlatformMatrix[agent].commandsCopy {
				// Copy-mode commands (opencode): only refuse if it's a symlink escaping root.
				followLeaf = true
			}
			if err := agentWriteGuard(root, path, followLeaf); err != nil {
				fmt.Fprintf(errW, "    ✗ %s\n", err)
				return 1
			}
			if field == "commands_dir" {
				if rc := preflightLegacyCommandsDir(root, home, path, agentPlatformMatrix[agent].commandsCopy, errW); rc != 0 {
					return 1
				}
			}
		}
	}
	return 0
}

// selectedAgentsFor resolves the agents a preflight must cover before the run
// body exists: the explicit selectors, else [agents].enabled. A manifest it
// cannot read yields nil so the unchanged later step reports that failure.
func selectedAgentsFor(tomlPath string, opts agentOptions) []string {
	if !opts.selectAll && len(opts.selected) > 0 {
		return opts.selected
	}
	enabled, rc := readEnabledAgents(tomlPath, io.Discard)
	if rc != 0 {
		return nil
	}
	return enabled
}

// syncOneAgent is lib/sync-agent.sh:448-542.
func (a *agentRun) syncOneAgent(agent string, out, errW io.Writer) int {
	if _, ok := platformGet(agent, "native"); !ok {
		fmt.Fprintf(errW, "  ✗ unknown agent: %s\n", agent)
		a.unknownAgents++
		return 0
	}

	isEnabled := false
	for _, e := range a.enabledAgents {
		if e == agent {
			isEnabled = true
			break
		}
	}
	if !isEnabled {
		fmt.Fprintf(out, "  ! %s not in [agents].enabled — syncing anyway\n", agent)
	}

	// Antigravity plugin manifest: emit plugin.json and track in lock.
	if agent == "antigravity" {
		if !a.bootstrapOnly || IsGitIgnored(a.targetPath, AntigravityPluginJSONRel) {
			if rc := a.syncAntigravityPluginJSON(out, errW); rc != 0 {
				return rc
			}
		}
	}

	// Instructions: a RELATIVE symlink to the target AGENTS.md.
	links := map[string]bool{}
	if instr, _ := platformGet(agent, "instructions_path"); instr != "" {
		agentsPath := filepath.Join(a.targetPath, "AGENTS.md")
		if a.bootstrapOnly && (!IsGitIgnored(a.targetPath, instr) || !isRegularFilePath(agentsPath)) {
			// Zero-dirty bootstrap: never create a non-ignored or dangling instruction link.
		} else {
			instrPath := filepath.Join(a.targetPath, instr)
			if rc, refused, created := makeRelativeSymlinkWithRefusal(a.sourceRoot, agentsPath, instrPath, out, errW); rc != 0 {
				if refused {
					fmt.Fprintf(errW, "    → %s\n", InstructionFileRemedy(a.targetPath, instr))
					a.blockedInstructions = append(a.blockedInstructions, agent)
					return 0
				}
				return rc
			} else if created {
				links[instrPath] = true
			}
		}
	}

	// Skills: an ABSOLUTE symlink to the cache-backed resolved skills. A real
	// directory or file here is refused (never overwritten, parity contract
	// §4), already caught by the preflight; only a symlink reaches this point,
	// where writeSymlinkWithRefusal relinks a stale or dangling one in place.
	if skillsDir, _ := platformGet(agent, "skills_dir"); skillsDir != "" {
		if a.bootstrapOnly && !IsGitIgnored(a.targetPath, skillsDir) {
			// Zero-dirty bootstrap: skip non-ignored skills target.
		} else {
			skillsLink := filepath.Join(a.targetPath, skillsDir)
			rc, created := makeSkillsSymlink(a.sourceRoot, a.skillsSource, skillsLink, out, errW)
			if rc != 0 {
				return rc
			}
			if created {
				links[skillsLink] = true
			}
		}
	}
	// S4 (B-001): only a link sync itself created or replaced is recorded as
	// ai-specs-owned; an existing link that already matched stays the user's.
	if err := a.recordLinks(links); err != nil {
		fmt.Fprintln(errW, err)
		return 1
	}

	// MCP: rendered per server (S5) whenever the manifest declares servers; with
	// none left, the recorded managed servers are still pruned.
	mcpPath, _ := platformGet(agent, "mcp_config_path")
	mcpKey, _ := platformGet(agent, "mcp_key")
	if mcpPath != "" && mcpKey != "" {
		if a.bootstrapOnly && !IsGitIgnored(a.targetPath, mcpPath) {
			// Zero-dirty bootstrap: skip non-ignored MCP config target.
		} else if rc := a.syncMCP(agent, mcpPath, mcpKey, out, errW); rc != 0 {
			return rc
		}
	}

	// Commands: directory symlink to merged-commands (claude, cursor, omp), or
	// clean synced directory copy (opencode). Safe migration removes known/retired
	// files from legacy real dirs and refuses if unrecognized user files exist.
	if cmdDir, _ := platformGet(agent, "commands_dir"); cmdDir != "" && isDirPath(a.commandsSource) {
		if a.bootstrapOnly && !IsGitIgnored(a.targetPath, cmdDir) {
			// Zero-dirty bootstrap: skip non-ignored commands target.
		} else {
			cmdPath := filepath.Join(a.targetPath, cmdDir)
			if agentPlatformMatrix[agent].commandsCopy {
				if rc := a.syncCommandsCopy(cmdDir, out, errW); rc != 0 {
					return rc
				}
			} else {
				rc, created := a.syncCommandsSymlink(cmdDir, out, errW)
				if rc != 0 {
					return rc
				}
				if created {
					if err := a.recordLinks(map[string]bool{cmdPath: true}); err != nil {
						fmt.Fprintln(errW, err)
						return 1
					}
				}
			}
		}
	}

	// Runtime hooks: only when --resolved-hooks was passed AND the file
	// exists (D22: standalone runs render no hooks). A render failure used to be
	// swallowed by the shell's `if python3 ...; then echo ✓; fi`; a REFUSAL now
	// fails the run (T6d): silently exiting 0 would report success after a write
	// did not happen.
	if hooksTarget, _ := platformGet(agent, "runtime_hooks_target"); hooksTarget != "" && a.resolvedHooks != "" && isRegularFilePath(a.resolvedHooks) {
		if a.bootstrapOnly && !IsGitIgnored(a.targetPath, hooksTarget) {
			// Zero-dirty bootstrap: skip non-ignored runtime hooks target.
		} else {
			shims := map[string]string{}
			if rc := renderHooksRecording(a.resolvedHooks, agent, a.targetPath, a.sourceRoot, errW, a.syncHookEvents, shims); rc != 0 {
				return rc
			}
			if err := a.recordHookShims(shims); err != nil {
				fmt.Fprintln(errW, err)
				return 1
			}
			fmt.Fprintf(out, "    ✓ runtime hooks %s\n", hooksTarget)
		}
	}
	return 0
}

// syncAntigravityPluginJSON emits .agents/plugins/ai-specs/plugin.json and
// records it in ai-specs/.ai-specs.lock so retiring "antigravity" cleanly
// removes it without touching user files under .agents/.
func (a *agentRun) syncAntigravityPluginJSON(out, errW io.Writer) int {
	pluginPath := filepath.Join(a.targetPath, filepath.FromSlash(AntigravityPluginJSONRel))
	if err := agentWriteGuard(a.sourceRoot, pluginPath, true); err != nil {
		fmt.Fprintf(errW, "    ✗ %s\n", err)
		return 1
	}
	if err := mkdirPMirror(filepath.Dir(pluginPath)); err != nil {
		printChildErr(errW, "mkdir", err)
		return 1
	}
	const content = "{\"name\": \"ai-specs\", \"version\": \"1.0.0\"}\n"
	existing, readErr := os.ReadFile(pluginPath)
	if readErr != nil || string(existing) != content {
		if err := os.WriteFile(pluginPath, []byte(content), 0o644); err != nil {
			fmt.Fprintf(errW, "    ✗ write %s: %v\n", pluginPath, err)
			return 1
		}
		fmt.Fprintf(out, "    ✓ plugin manifest %s\n", AntigravityPluginJSONRel)
	}
	if a.bootstrapOnly {
		return 0
	}
	rel, err := filepath.Rel(a.sourceRoot, pluginPath)
	if err != nil {
		fmt.Fprintln(errW, err)
		return 1
	}
	rel = filepath.ToSlash(rel)
	hash := lock.Sha256Bytes([]byte(content))
	lockPath := filepath.Join(a.sourceRoot, bundledLockRel)
	kind := AgentPluginKind
	if err := applyLockRecord(lockPath, func(lk *lock.Lock) {
		lock.SetManagedOverride(lk, rel, hash, nil, nil, &kind, nil)
	}); err != nil {
		fmt.Fprintln(errW, err)
		return 1
	}
	return 0
}

// recordHookShims keeps the lock's shim ownership record in step with what this
// agent just wrote (S3): the record is what licenses deleting a shim later, even
// after an edit.
func (a *agentRun) recordHookShims(shims map[string]string) error {
	if a.bootstrapOnly || len(shims) == 0 {
		return nil
	}
	lockPath := filepath.Join(a.sourceRoot, bundledLockRel)
	lk, err := lock.LoadLock(lockPath)
	if err != nil {
		return err
	}
	changed := false
	for path, owner := range shims {
		rel, err := filepath.Rel(a.sourceRoot, path)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		if lk.Hooks[rel] == owner {
			continue
		}
		lock.SetHookShim(lk, rel, owner)
		changed = true
	}
	if !changed {
		return nil
	}
	return lock.WriteLock(lockPath, lk)
}

// recordLinks records, project-relatively, the links this agent run created or
// replaced (S4). A link that already matched is never recorded, so a user-made
// CLAUDE.md → AGENTS.md stays user-owned.
func (a *agentRun) recordLinks(links map[string]bool) error {
	if a.bootstrapOnly || len(links) == 0 {
		return nil
	}
	lockPath := filepath.Join(a.sourceRoot, bundledLockRel)
	return applyLockRecord(lockPath, func(lk *lock.Lock) {
		for path := range links {
			rel, err := filepath.Rel(a.sourceRoot, path)
			if err != nil {
				continue
			}
			lock.SetLink(lk, filepath.ToSlash(rel), lock.LinkMarker)
		}
	})
}

// syncMCP renders one agent's MCP config with the lock's per-target server
// ownership (S5), then records what ai-specs now manages there. Without a
// readable ownership record nothing recorded is removed, so a lock failure
// stops before touching the target.
func (a *agentRun) syncMCP(agent, mcpPath, mcpKey string, out, errW io.Writer) int {
	target := filepath.Join(a.targetPath, mcpPath)
	lockPath := filepath.Join(a.sourceRoot, bundledLockRel)
	rel, relErr := filepath.Rel(a.sourceRoot, target)
	rel = filepath.ToSlash(rel)
	var owned []string
	var record map[string]any
	recorded := false
	blockSHA := ""
	if relErr == nil {
		lk, err := lock.LoadLock(lockPath)
		if err != nil {
			fmt.Fprintln(errW, err)
			return 1
		}
		record, recorded = lk.MCP[rel]
		blockSHA = lk.MCPBlock[rel]
		for name := range record {
			owned = append(owned, name)
		}
	}
	// Nothing declared, nothing recorded and no target to inspect: the legacy
	// notice, and the record is left untouched (a marker entry survives).
	if a.mcpCount == 0 && len(owned) == 0 && (recorded || !mcpIsFile(target)) {
		fmt.Fprintln(out, "    ℹ mcp skipped (no [mcp.*] in manifest)")
		return 0
	}
	res := MCPResult{}
	opts := RenderMCPOptions{RecipeMCPPath: a.recipeMCP, Owned: owned, Recorded: recorded, BlockSHA: blockSHA,
		ExcludeManifestServers: gatewayManagedManifestFile(a.tomlPath), Result: &res, Home: a.r.home}
	if rc := RenderMCPFile(a.tomlPath, agent, target, mcpKey, opts, out, errW); rc != 0 {
		return rc
	}
	if a.mcpCount == 0 && len(owned) == 0 && !res.Noticed && !res.Wrote && len(res.Preserved) == 0 {
		fmt.Fprintln(out, "    ℹ mcp skipped (no [mcp.*] in manifest)")
	}
	// The marker means "the user has been told about the servers ai-specs does
	// not manage here", so it survives as long as such a server remains —
	// unrecorded or preserved in a name collision.
	userServers := len(res.Unrecorded) > 0 || len(res.Preserved) > 0
	notice := res.Noticed || (recorded && userServers)
	if a.bootstrapOnly || relErr != nil || (mcpOwnershipEqual(record, recorded, res.Managed, notice) && blockSHA == res.BlockSHA) {
		return 0
	}
	if err := applyLockRecord(lockPath, func(lk *lock.Lock) {
		lock.SetMCPOwnership(lk, rel, res.Managed, notice)
		lock.SetMCPBlockHash(lk, rel, res.BlockSHA)
	}); err != nil {
		fmt.Fprintln(errW, err)
		return 1
	}
	return 0
}

// mcpOwnershipEqual reports whether the lock already holds exactly the record a
// render implies — the managed servers with their rendered hashes, or the bare
// upgrade-notice marker — so an unchanged sync writes no lock.
func mcpOwnershipEqual(record map[string]any, recorded bool, managed map[string]string, notice bool) bool {
	if len(managed) == 0 {
		// An empty record is either absent (nothing to remember) or the marker;
		// a record that still names removed servers is always rewritten.
		return len(record) == 0 && recorded == notice
	}
	if !recorded || len(record) != len(managed) {
		return false
	}
	for name, hash := range managed {
		if s, ok := record[name].(string); !ok || s != hash {
			return false
		}
	}
	return true
}

// syncCommandsSymlink safely migrates any legacy real commands directory
// (refusing if unrecognized user files exist) and links cmdDir directly to the
// project's merged-commands cache (or ai-specs/commands for subrepo mirrors).
func (a *agentRun) syncCommandsSymlink(cmdDir string, out, errW io.Writer) (int, bool) {
	dest := filepath.Join(a.targetPath, cmdDir)
	if rc := migrateLegacyCommandsDir(a.sourceRoot, a.r.home, dest, true, nil, out, errW); rc != 0 {
		return rc, false
	}
	return makeSkillsSymlink(a.sourceRoot, a.commandsSource, dest, out, errW)
}

// syncCommandsCopy keeps an agent commands directory (opencode) as a clean
// synced copy of merged-commands, migrating known/retired files safely and
// pruning stale managed entries without touching unrecognized user files.
func (a *agentRun) syncCommandsCopy(cmdDir string, out, errW io.Writer) int {
	dest := filepath.Join(a.targetPath, cmdDir)
	// Writes go INTO the commands dir, so the dir's own leaf is followed: a
	// `commands` symlink that resolves outside the project refuses here (T6c).
	if err := agentWriteGuard(a.sourceRoot, dest, true); err != nil {
		fmt.Fprintf(errW, "    ✗ %s\n", err)
		return 1
	}
	liveSources := globMDFilesSh(a.commandsSource)
	liveNames := map[string]bool{}
	for _, src := range liveSources {
		liveNames[filepath.Base(src)] = true
	}
	if rc := migrateLegacyCommandsDir(a.sourceRoot, a.r.home, dest, false, liveNames, out, errW); rc != 0 {
		return rc
	}
	if err := mkdirPMirror(dest); err != nil {
		printChildErr(errW, "mkdir", err)
		return 1
	}
	lockPath := filepath.Join(a.sourceRoot, bundledLockRel)
	lk, err := lock.LoadLock(lockPath)
	if err != nil {
		fmt.Fprintln(errW, err)
		return 1
	}
	copied := 0
	live := map[string]bool{}
	type copiedEntry struct {
		rel, kind, recipe, hash string
	}
	var updates []copiedEntry
	for _, src := range liveSources {
		name := filepath.Base(src)
		targetFile := filepath.Join(dest, name)
		if err := agentWriteGuard(a.sourceRoot, targetFile, false); err != nil {
			fmt.Fprintf(errW, "    ✗ %s\n", err)
			return 1
		}
		rel, _ := filepath.Rel(a.sourceRoot, targetFile)
		rel = filepath.ToSlash(rel)
		if info, statErr := os.Lstat(targetFile); statErr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				if err := os.Remove(targetFile); err != nil {
					printChildErr(errW, "rm", err)
					return 1
				}
			} else if !info.Mode().IsRegular() {
				if rc := removeTree(targetFile, errW); rc != 0 {
					return rc
				}
			} else if lk.Managed[rel] == nil && !isCanonicalCommandCopy(a.sourceRoot, a.r.home, name, targetFile) {
				// Preserve divergent unrecorded live command copies (e.g.
				// user-modified .opencode/commands/<name>) before overwriting.
				backup, berr := BackupUserFile(a.sourceRoot, a.r.home, rel, targetFile)
				if berr != nil {
					fmt.Fprintf(errW, "    ✗ kept user-modified legacy command %s: cannot back it up before overwrite: %v\n", rel, berr)
					return 1
				}
				if backup != "" {
					fmt.Fprintf(errW, "    ! backed up user-modified legacy command %s before sync\n", rel)
					fmt.Fprintf(errW, "      your copy is saved at %s\n", backup)
				}
			}
		}
		if err := copyFileCp(src, targetFile); err != nil {
			printChildErr(errW, "cp", err)
			return 1
		}
		live[name] = true
		copied++
		hash, herr := lock.Sha256OfFile(targetFile)
		if herr != nil {
			fmt.Fprintln(errW, herr)
			return 1
		}
		recipe := a.commands.owners[name]
		kind := AgentCommandCopyKind
		if recipe != "" && !isRegularFilePath(filepath.Join(a.sourceRoot, "ai-specs", "commands", name)) {
			kind = RecipeCommandKind
		} else {
			recipe = ""
		}
		updates = append(updates, copiedEntry{rel: rel, kind: kind, recipe: recipe, hash: hash})
	}
	// Prune any previously managed copy in dest that is no longer live.
	var dropped []string
	destRel, _ := filepath.Rel(a.sourceRoot, dest)
	destRel = filepath.ToSlash(destRel)
	for rel, rec := range lk.Managed {
		if !isCommandCopyManagedRecord(rec) {
			continue
		}
		if filepath.ToSlash(filepath.Dir(rel)) != destRel {
			continue
		}
		if live[filepath.Base(rel)] {
			continue
		}
		path := filepath.Join(a.sourceRoot, filepath.FromSlash(rel))
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			printChildErr(errW, "rm", err)
			return 1
		}
		dropped = append(dropped, rel)
	}
	if !a.bootstrapOnly && (len(updates) > 0 || len(dropped) > 0) {
		if err := applyLockRecord(lockPath, func(lk *lock.Lock) {
			for _, rel := range dropped {
				delete(lk.Managed, rel)
			}
			for _, u := range updates {
				var recipePtr *string
				if u.recipe != "" {
					r := u.recipe
					recipePtr = &r
				}
				k := u.kind
				delete(lk.Managed, u.rel)
				lock.SetManagedOverride(lk, u.rel, u.hash, recipePtr, nil, &k, nil)
			}
		}); err != nil {
			fmt.Fprintln(errW, err)
			return 1
		}
	}
	for _, name := range globStarNames(dest) {
		full := filepath.Join(dest, name)
		info, err := os.Stat(full)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if !live[name] && !a.commands.warned[full] {
			fmt.Fprintf(errW, "    ! preserved non-managed file %s/%s (move it to ai-specs/commands/ to manage it)\n", cmdDir, name)
		}
	}
	if copied > 0 {
		fmt.Fprintf(out, "    ✓ commands     %s/ (%d file(s))\n", cmdDir, copied)
	}
	return 0
}

// platformInfo is one platform.sh row.
type platformInfo struct {
	instructionsPath   string
	skillsDir          string
	mcpConfigPath      string
	mcpKey             string
	native             string
	commandsDir        string
	commandsCopy       bool
	runtimeHooksTarget string
}

// agentPlatformMatrix is lib/_internal/platform.sh's agent→paths/keys table.
// Pinned field-by-field against the shell source by
// TestAgentPlatformMatchesPlatformSh; do not mutate without the shell file.
var agentPlatformMatrix = map[string]platformInfo{
	"claude": {
		instructionsPath:   "CLAUDE.md",
		skillsDir:          ".claude/skills",
		mcpConfigPath:      ".mcp.json",
		mcpKey:             "mcpServers",
		native:             "false",
		commandsDir:        ".claude/commands",
		runtimeHooksTarget: ".claude/settings.json",
	},
	"cursor": {
		instructionsPath:   "",
		skillsDir:          ".cursor/skills",
		mcpConfigPath:      ".cursor/mcp.json",
		mcpKey:             "mcpServers",
		native:             "true",
		commandsDir:        ".cursor/commands",
		runtimeHooksTarget: ".cursor/hooks.json",
	},
	"opencode": {
		instructionsPath:   "",
		skillsDir:          ".opencode/skills",
		mcpConfigPath:      "opencode.json",
		mcpKey:             "mcp",
		native:             "true",
		commandsDir:        ".opencode/commands",
		commandsCopy:       true,
		runtimeHooksTarget: ".opencode/plugin",
	},
	"codex": {
		instructionsPath:   "",
		skillsDir:          "",
		mcpConfigPath:      ".codex/config.toml",
		mcpKey:             "mcp_servers",
		native:             "true",
		commandsDir:        "",
		runtimeHooksTarget: "",
	},
	"copilot": {
		instructionsPath:   ".github/copilot-instructions.md",
		skillsDir:          "",
		mcpConfigPath:      "",
		mcpKey:             "",
		native:             "true",
		commandsDir:        "",
		runtimeHooksTarget: "",
	},
	"gemini": {
		instructionsPath:   "GEMINI.md",
		skillsDir:          ".gemini/skills",
		mcpConfigPath:      ".gemini/settings.json",
		mcpKey:             "mcpServers",
		native:             "false",
		commandsDir:        "",
		runtimeHooksTarget: "",
	},
	"pi": {
		instructionsPath:   "",
		skillsDir:          ".pi/skills",
		mcpConfigPath:      ".pi/mcp.json",
		mcpKey:             "mcpServers",
		native:             "true",
		commandsDir:        "",
		runtimeHooksTarget: ".pi/extensions",
	},
	"omp": {
		instructionsPath:   ".omp/AGENTS.md",
		skillsDir:          ".omp/skills",
		mcpConfigPath:      ".omp/mcp.json",
		mcpKey:             "mcpServers",
		native:             "true",
		commandsDir:        ".omp/commands",
		runtimeHooksTarget: ".omp/extensions",
	},
	"antigravity": {
		instructionsPath:   "",
		skillsDir:          ".agents/plugins/ai-specs/skills",
		mcpConfigPath:      ".agents/plugins/ai-specs/mcp_config.json",
		mcpKey:             "mcpServers",
		native:             "true",
		commandsDir:        "",
		runtimeHooksTarget: ".agents/plugins/ai-specs/hooks.json",
	},
}

// SupportedAgents lists the agent names [agents].enabled accepts, in the order
// pickers show them.
var SupportedAgents = []string{"claude", "cursor", "opencode", "codex", "copilot", "gemini", "pi", "omp", "antigravity"}

// InstructionsPath is the project-relative instruction file sync links to
// AGENTS.md for agent, empty when the agent reads AGENTS.md itself.
func InstructionsPath(agent string) string { return agentPlatformMatrix[agent].instructionsPath }

// EnabledAgents reads [agents].enabled; nil when the manifest cannot be read.
func EnabledAgents(tomlPath string) []string {
	agents, _ := readEnabledAgents(tomlPath, io.Discard)
	return agents
}

// platformGet mirrors platform_get: the field value for a known agent, false
// for an unknown agent or field.
func platformGet(agent, field string) (string, bool) {
	p, ok := agentPlatformMatrix[agent]
	if !ok {
		return "", false
	}
	switch field {
	case "instructions_path":
		return p.instructionsPath, true
	case "skills_dir":
		return p.skillsDir, true
	case "mcp_config_path":
		return p.mcpConfigPath, true
	case "mcp_key":
		return p.mcpKey, true
	case "native":
		return p.native, true
	case "commands_dir":
		return p.commandsDir, true
	case "runtime_hooks_target":
		return p.runtimeHooksTarget, true
	}
	return "", false
}

// parseAgentFlags translates the lib/sync-agent.sh parse loop (L64-106). It
// returns done=true when the loop terminated the process (help, usage error).
func parseAgentFlags(args []string, stdout, stderr io.Writer) (agentOptions, int, bool) {
	var opts agentOptions
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--source-root":
			v, ok := argValue(args, &i)
			if !ok {
				return opts, 1, true
			}
			opts.sourceRoot = v
			opts.explicitSourceRoot = true
		case arg == "--target":
			v, ok := argValue(args, &i)
			if !ok {
				return opts, 1, true
			}
			opts.target = v
			opts.explicitTarget = true
		case arg == "--recipe-mcp":
			v, ok := argValue(args, &i)
			if !ok {
				return opts, 1, true
			}
			opts.recipeMCP = v
		case arg == "--resolved-config":
			v, ok := argValue(args, &i)
			if !ok {
				return opts, 1, true
			}
			opts.resolvedConfig = v
		case arg == "--resolved-hooks":
			v, ok := argValue(args, &i)
			if !ok {
				return opts, 1, true
			}
			opts.resolvedHooks = v
		case arg == "--adopt-brief":
			opts.adoptBrief = true
		case arg == "--all":
			opts.selectAll = true
		case len(arg) > 2 && strings.HasPrefix(arg, "--") && agentSelectorKnown(arg[2:]):
			opts.selected = append(opts.selected, arg[2:])
		case arg == "-v" || arg == "--verbose":
			opts.verbose = true
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, syncAgentUsage)
			return opts, 0, true
		case arg == "--":
			// `shift; break`: parsing stops, the remainder is discarded.
			return opts, 0, false
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "ERROR: unknown flag: %s\n", arg)
			fmt.Fprintln(stderr, "Run 'ai-specs sync-agent --help' for usage.")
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

// agentSelectorKnown reports whether name is one of the eight selector flags
// the shell's case list accepts (--claude ... --omp).
func agentSelectorKnown(name string) bool {
	_, ok := platformGet(name, "native")
	return ok
}

// argValue consumes the flag's operand ("${2:-}"; shift 2). A value-taking
// flag as the LAST argument makes `shift 2` fail under set -e: the script
// exits 1 with NO output and no writes (measured rc=1, empty stderr) — ok
// false signals that death to the caller (D20 defect class).
func argValue(args []string, i *int) (string, bool) {
	if *i+1 < len(args) {
		*i++
		return args[*i], true
	}
	return "", false
}

// ── Symlink helpers (lib/sync-agent.sh:318-355) ───────────────────────────

// makeSkillsSymlink links with an ABSOLUTE realpath target: cache-backed
// resolved skills live out of tree. The bool reports whether the link was
// created or replaced (the sole license to record it as ai-specs-owned).
func makeSkillsSymlink(projectRoot, targetAbs, linkPath string, out, errW io.Writer) (int, bool) {
	linkDir := filepath.Dir(linkPath)
	if err := agentWriteGuard(projectRoot, linkPath, false); err != nil {
		fmt.Fprintf(errW, "    ✗ %s\n", err)
		return 1, false
	}
	if err := mkdirPMirror(linkDir); err != nil {
		// `mkdir -p "$link_dir"` has no `|| return` in the oracle: the failure
		// prints coreutils-shaped stderr and the helper CONTINUES (errexit is
		// off inside run_step; the ✓ echo and rc 0 still happen).
		printChildErr(errW, "mkdir", err)
	}
	abs := projectcache.ResolvePath(targetAbs) // os.path.realpath
	rc, _, created := writeSymlinkWithRefusal(linkPath, abs, out, errW)
	return rc, created
}

// InstructionFileRemedy says how to free the path rel, a regular file where the link to
// AGENTS.md goes, without losing its text. When AGENTS.md is itself a link to that file
// there is only one copy, so "move the lines and delete it" would delete the text.
func InstructionFileRemedy(dir, rel string) string {
	agents := filepath.Join(dir, "AGENTS.md")
	if link, err := os.Lstat(agents); err == nil && link.Mode()&os.ModeSymlink != 0 {
		target, terr := os.Stat(agents)
		file, ferr := os.Stat(filepath.Join(dir, rel))
		if terr == nil && ferr == nil && os.SameFile(target, file) {
			return fmt.Sprintf("AGENTS.md is a link to it, so this is the only copy: in %s run rm AGENTS.md && mv %s AGENTS.md, then ai-specs sync", dir, rel)
		}
	}
	return "move its lines to AGENTS.md, delete it, then run ai-specs sync (step 6 of ai-specs guide init)"
}

// makeRelativeSymlinkWithRefusal links relative to the link's directory and reports hard refusal on non-symlink occupancy.
func makeRelativeSymlinkWithRefusal(projectRoot, targetAbs, linkPath string, out, errW io.Writer) (int, bool, bool) {
	linkDir := filepath.Dir(linkPath)
	if err := agentWriteGuard(projectRoot, linkPath, false); err != nil {
		fmt.Fprintf(errW, "    ✗ %s\n", err)
		return 1, false, false
	}
	if err := mkdirPMirror(linkDir); err != nil {
		printChildErr(errW, "mkdir", err)
	}
	// The link lives at the link directory's RESOLVED location (`.omp` may be a
	// symlink), so the relative target is computed between RESOLVED paths or it
	// dangles (and /var → /private/var must not leak into the link text).
	rel, err := filepath.Rel(projectcache.ResolvePath(linkDir), projectcache.ResolvePath(targetAbs))
	if err != nil {
		fmt.Fprintf(errW, "error: %s\n", err)
		return 1, false, false
	}
	return writeSymlinkWithRefusal(linkPath, rel, out, errW)
}

// writeSymlinkWithRefusal is idempotent for an existing matching link, relinks elsewhere, and refuses non-symlink occupancy. The bools report refusal and whether the link was created or replaced.
func writeSymlinkWithRefusal(linkPath, target string, out, errW io.Writer) (int, bool, bool) {
	if info, err := os.Lstat(linkPath); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			if existing, rerr := os.Readlink(linkPath); rerr == nil && existing == target {
				// Noise (keep ·): idempotent success detail; filtered in
				// compact mode.
				fmt.Fprintf(out, "    · symlink ok      %s → %s\n", linkPath, target)
				return 0, false, false
			}
			if err := os.Remove(linkPath); err != nil {
				printChildErr(errW, "rm", err)
			}
		} else if _, serr := os.Stat(linkPath); serr == nil {
			fmt.Fprintf(errW, "    ✗ refuse to overwrite non-symlink: %s\n", linkPath)
			return 1, true, false
		}
	}
	created := false
	if err := os.Symlink(target, linkPath); err != nil {
		printChildErr(errW, "ln", err)
	} else {
		created = true
	}
	fmt.Fprintf(out, "    ✓ symlink created %s → %s\n", linkPath, target)
	return 0, false, created
}

// printChildErr renders a failed child-tool error the way the named coreutils
// binary does on this platform (measured against the real mkdir/rm/ln):
// `<tool>: <path>: <strerror>`, where path is the failing component for
// mkdir -p and the destination path for rm/ln (ln prints only the linkpath).
func printChildErr(errW io.Writer, tool string, err error) {
	var le *os.LinkError
	if errors.As(err, &le) {
		fmt.Fprintf(errW, "%s: %s: %s\n", tool, le.New, strerrorText(le.Err))
		return
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		fmt.Fprintf(errW, "%s: %s: %s\n", tool, pe.Path, strerrorText(pe.Err))
		return
	}
	fmt.Fprintf(errW, "%s: %s\n", tool, strerrorText(err))
}

// mkdirPMirror reproduces `mkdir -p` (BSD, measured on this platform):
// components are processed shallow→deep; an existing non-directory is
// reported as File exists when it is the argument itself and Not a directory
// when it is an intermediate component. Symlinks to directories count as
// directories, exactly like mkdir -p.
func mkdirPMirror(path string) error {
	if path == "" {
		return nil
	}
	prefix := ""
	if filepath.IsAbs(path) {
		prefix = "/"
	}
	for _, comp := range strings.Split(path, string(filepath.Separator)) {
		if comp == "" || comp == "." {
			continue
		}
		prefix = filepath.Join(prefix, comp)
		info, err := os.Stat(prefix)
		switch {
		case err == nil:
			if info.IsDir() {
				continue
			}
			// Existing non-directory: the argument itself → File exists,
			// an intermediate component → Not a directory.
			if prefix == path {
				return &os.PathError{Op: "mkdir", Path: prefix, Err: syscall.EEXIST}
			}
			return &os.PathError{Op: "mkdir", Path: prefix, Err: syscall.ENOTDIR}
		case os.IsNotExist(err):
			if mkErr := os.Mkdir(prefix, 0o777); mkErr != nil && !os.IsExist(mkErr) {
				return &os.PathError{Op: "mkdir", Path: prefix, Err: mkErr}
			}
		default:
			return &os.PathError{Op: "mkdir", Path: prefix, Err: err}
		}
	}
	return nil
}

// ── Filesystem helpers mirroring the shell's cp/rm semantics ──────────────

// mirrorDirectory is mirror_directory (lib/sync-agent.sh:298-308). Its bare
// `mkdir -p`/`rm -rf`/`cp -R` run at top level (set -e): failures print the
// coreutils shape and die rc 1.
func mirrorDirectory(root, src, dest string, errW io.Writer) int {
	// The mirror REPLACES dest (rm -rf + mkdir + cp -R), so a leaf link is
	// replaced unsafe-free; only the ancestors must stay inside the root (T6d).
	if err := projectWriteGuard(root, dest, false); err != nil {
		fmt.Fprintf(errW, "    ✗ %s\n", err)
		return 1
	}
	if rc := removeTree(dest, errW); rc != 0 {
		return rc
	}
	if err := mkdirPMirror(filepath.Dir(dest)); err != nil {
		printChildErr(errW, "mkdir", err)
		return 1
	}
	if isDirPath(src) {
		return copyTreeCp(src, dest, errW)
	}
	if err := mkdirPMirror(dest); err != nil {
		printChildErr(errW, "mkdir", err)
		return 1
	}
	return 0
}

// copyTreeCp mirrors `cp -R src dest`: modes preserved, symlinks copied as
// symlinks. Directories are created writable and the source mode is applied
// AFTER the contents are written — cp's measured order (a 0555 source
// mirrors successfully and the destination ends 0555). A failing final
// chmod is an error (rc 1), matching cp's failure.
func copyTreeCp(src, dest string, errW io.Writer) int {
	info, err := os.Lstat(src)
	if err != nil {
		printChildErr(errW, "cp", err)
		return 1
	}
	if info.Mode()&os.ModeSymlink != 0 {
		link, err := os.Readlink(src)
		if err != nil {
			printChildErr(errW, "cp", err)
			return 1
		}
		if err := os.Symlink(link, dest); err != nil {
			printChildErr(errW, "cp", err)
			return 1
		}
		return 0
	}
	if !info.IsDir() {
		if err := copyFileCp(src, dest); err != nil {
			printChildErr(errW, "cp", err)
			return 1
		}
		return 0
	}
	if err := os.MkdirAll(dest, 0o777); err != nil {
		printChildErr(errW, "cp", err)
		return 1
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		printChildErr(errW, "cp", err)
		return 1
	}
	for _, entry := range entries {
		if rc := copyTreeCp(filepath.Join(src, entry.Name()), filepath.Join(dest, entry.Name()), errW); rc != 0 {
			return rc
		}
	}
	if err := os.Chmod(dest, info.Mode().Perm()); err != nil {
		printChildErr(errW, "cp", err)
		return 1
	}
	return 0
}

// copyFileCp mirrors `cp src dest`: content replaced, an existing regular
// destination keeps its mode, a new one takes the source's mode (measured on
// this platform's cp).
func copyFileCp(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	mode := info.Mode().Perm()
	if fi, err := os.Lstat(dest); err == nil && fi.Mode().IsRegular() {
		mode = fi.Mode().Perm()
	}
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// removeTree mirrors `rm -rf` with rm's OWN traversal and reporting
// semantics (measured RED probe P6 + fixture delta): depth-first removal;
// every failed unlink/rmdir prints `rm: <path>: <strerror>` and removal
// CONTINUES (a child that cannot be removed still yields the parent's
// `Directory not empty` line afterwards); a missing path is ignored; the rc
// is 1 when anything failed. Call sites keep their oracle semantics (bare
// call at top level → set -e death; `|| return $?` sites → step abort).
func removeTree(path string, errW io.Writer) int {
	return removeRf(path, errW)
}

// removeTree mirrors `rm -rf` with the MEASURED BSD semantics (both shapes
// sanctioned-measured): (1) 0555 readable dir with child — the child rmdir
// fails EACCES AND the parent rmdir fails ENOTEMPTY: BOTH lines print, rc 1
// (child failures propagate but never stop the parent removal attempt);
// (2) 0333 unreadable EMPTY dir — rm does NOT report the read failure:
// it goes straight to the removal, which succeeds → SILENT rc 0. Reported
// errors are removal failures only; rc is 1 exactly when one was printed.
func removeRf(path string, errW io.Writer) int {
	rc := 0
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0 // rm -rf ignores missing operands
		}
		printChildErr(errW, "rm", err)
		return 1
	}
	if info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		// A read failure is NOT reported (measured: 0333 empty dir → silent
		// success); rm falls through to the removal attempt either way. A child
		// removal failure is printed by the child call and propagates (P6:
		// the child's EACCES line AND the parent's `Directory not empty` line
		// both print — rm continues to the parent attempt after a failure),
		// but it does NOT skip the parent's own removal attempt.
		childFailed := false
		if entries, rdErr := os.ReadDir(path); rdErr == nil {
			for _, entry := range entries {
				if rc := removeRf(filepath.Join(path, entry.Name()), errW); rc != 0 {
					childFailed = true
				}
			}
		}
		if childFailed {
			rc = 1
		}
	}
	if err := os.Remove(path); err != nil {
		printChildErr(errW, "rm", err)
		return 1
	}
	return rc
}

func isRegularFilePath(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDirPath(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// globMDFilesSh mirrors the `for src in "$COMMANDS_SOURCE"/*.md` glob: byte-
// sorted (LC_ALL=C) names ending in .md, dotfiles excluded (bash globs never
// match a leading dot), symlinks to regular files included (`[[ -f ]]`).
func globMDFilesSh(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || filepath.Ext(name) != ".md" {
			continue
		}
		full := filepath.Join(dir, name)
		if info, err := os.Stat(full); err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, full)
	}
	sort.Strings(out)
	return out
}

// globStarNames mirrors the `for extra in "$dest"/*` glob: byte-sorted
// non-hidden names.
func globStarNames(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		out = append(out, entry.Name())
	}
	sort.Strings(out)
	return out
}

// ── Child execution with the shell's stream shapes ────────────────────────

// mktempCapture runs the real mktemp binary and additionally captures its
// stderr, so a failure can replay mktemp's OWN diagnostic — the oracle's
// `$(mktemp ...)` lets the child's stderr pass through before the set -e
// death (rc 1, no other output). macOS `mktemp -t` ignores TMPDIR, so the
// live trigger is unreachable on this platform; the behavior is pinned by a
// PATH-stubbed mktemp in the unit tests (the same seam
// spine_test.go established for the S1 spine).
func (r *runner) mktempCapture(args ...string) (string, string, bool) {
	cmd := exec.Command("mktemp", args...)
	cmd.Env = r.env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", errBuf.String(), false
	}
	return strings.TrimRight(outBuf.String(), "\n"), "", true
}

// materializeMerged runs the native materializer with both streams merged into
// one file (`>"$out" 2>&1`) and returns the recipe-MCP temp path the step
// produced plus its exit status. A Python child with both streams redirected has
// a line-buffered stderr and a block-buffered stdout (measured with 3.14.7: the
// stderr lines land immediately, the stdout content at exit), so stderr is
// written through as it is produced and stdout is flushed once the step
// returns. Status: 0, 1 on a materializer failure, 126 when the capture file
// cannot be created (the shell's redirect failure).
func (r *runner) materializeMerged(projectRoot, path string) (string, int) {
	f, err := os.Create(path)
	if err != nil {
		fmt.Fprintf(r.stderr, "%s: %s\n", "ai-specs", strerrorText(err))
		return "", 126
	}
	defer f.Close()
	var stdout bytes.Buffer
	result, materializeErr := MaterializeRecipes(MaterializeRequest{
		ProjectRoot: projectRoot,
		AISpecsHome: r.home,
		Stdout:      &stdout,
		Stderr:      f,
	})
	f.Write(stdout.Bytes())
	if materializeErr != nil {
		return "", 1
	}
	return result.RecipeMCPPath, 0
}

// mapExecErr translates an exec result into a process exit code the way
// step.go's runExitCode does (same table; duplicated because the merged-fd
// child started manually and this slice must not widen step.go).
func mapExecErr(err error, errW io.Writer, name string) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if code := ee.ExitCode(); code >= 0 {
			return code
		}
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal())
		}
		return 1
	}
	if isNotFoundExec(err) {
		fmt.Fprintf(errW, "%s: command not found\n", name)
		return 127
	}
	fmt.Fprintf(errW, "%s: %s\n", name, strerrorText(err))
	return 126
}

// isNotFoundExec mirrors step.go's isNotFound.
func isNotFoundExec(err error) bool {
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return true
	}
	var errno syscall.Errno
	return errors.As(err, &errno) && errno == syscall.ENOENT
}

// replayExceptMarker is `grep -v '^RECIPE_MCP_TEMP:' file >&2 || true`.
func replayExceptMarker(w io.Writer, path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if strings.HasPrefix(line, "RECIPE_MCP_TEMP:") {
			continue
		}
		fmt.Fprintln(w, line)
	}
}

// runStepW is run_step parameterized by streams: the fan-out runs as a
// captured parent step, so the agent body's labels and captures must land on
// the parent's writers instead of the runner's process-level ones.
func (r *runner) runStepW(out, errW io.Writer, label string, step stepFunc) int {
	fmt.Fprintf(out, "  syncing %s\n", label)

	outPath, ok := r.mktemp()
	if ok {
		errPath, ok2 := r.mktemp()
		if ok2 {
			return r.runStepCapturedW(out, errW, step, outPath, errPath)
		}
		os.Remove(outPath)
	}
	fmt.Fprintln(errW, "  ! cannot create temporary files (check TMPDIR); running this step with unfiltered output")
	return step(out, errW)
}

// runStepCapturedW is runStepCaptured with explicit writers.
func (r *runner) runStepCapturedW(out, errW io.Writer, step stepFunc, outPath, errPath string) int {
	outF, err := os.Create(outPath)
	if err != nil {
		os.Remove(outPath)
		os.Remove(errPath)
		return 1
	}
	errF, err := os.Create(errPath)
	if err != nil {
		outF.Close()
		os.Remove(outPath)
		os.Remove(errPath)
		return 1
	}

	rc := step(outF, errF)
	outF.Close()
	errF.Close()

	if rc != 0 {
		replayRaw(out, outPath)
		replayRaw(errW, errPath)
		os.Remove(outPath)
		os.Remove(errPath)
		return rc
	}
	printStepOutput(out, outPath, r.verbose)
	printStepOutput(errW, errPath, r.verbose)
	os.Remove(outPath)
	os.Remove(errPath)
	return 0
}
