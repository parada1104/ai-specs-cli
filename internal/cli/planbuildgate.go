package cli

// `ai-specs plan-build-gate` — the CLI-served planning gate (cli-served-recipes
// T7, S3/F3, change-ledger-v2 T2).
//
// The verb no longer authorizes a write: in both execution modes it derives the
// change tier from the artifacts that exist (none, light, standard) and refuses
// only on an objective refutation R1–R2, each naming the fact that proves it and
// the exits that resolve it. A worktree with no artifact and no product-path
// divergence is nothing to grade: it exits 0, tier none.
//
// The facts are collected once (`gates.WriteFactsFor`) and the rules over them are
// pure (`Verdict`), so this host cannot print a refusal without also knowing the
// tier and the rules behind it, and no rule decides its own applicability.
//
// One mode: a pre-tool-use event on stdin. Product work — one predicate, the graded
// paths outside odd/ and openspec/, minus the project's own
// [recipes.plan-build-flow.config] product_exclude globs — is graded at the
// `work-start` ledger checkpoint first.
//
// The canonical spec tree (odd/specs/ or openspec/specs/) is the one protected
// path in either mode, because promotion is its only writer: a hand write there
// is refused as R1 unless the paired change carries a delta. Every other write
// under the planning folders (odd/changes/, odd/tasks/, openspec/changes/) stays
// allowed; the rest of the odd tree is graded, so a project can declare one of its
// paths high-risk.
//
// Exit codes: 0 allows the write, 2 refuses it. Malformed or unrelated input
// fails open, and an absent or unreadable refutation input never becomes an
// error: no fact proves a refutation, so the write is allowed.
//
// The merge-time guardian is separate and unchanged; this host only reads the
// same refutation rules (and, in openspec, the same tier derivation).

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ai-specs.dev/ai-specs/internal/gates"
	"ai-specs.dev/ai-specs/internal/hook"
	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/ai-specs/internal/tty"
	"ai-specs.dev/worktree-gate/runner"
	shared "ai-specs.dev/worktree-gate/shared"
)

const (
	// planBuildGateName is the program label of every message. The verb replaced
	// the script of the same name, so the prefix is unchanged.
	planBuildGateName = "plan-build-gate"
	// planBuildGateCheckpoint is the checkpoint this host grades.
	planBuildGateCheckpoint = "work-start"
	// planBuildGateAskTTYEnv names an explicit interactive channel path (PTY,
	// FIFO, or file) for `work-start` ask prompts when JSON arrives on piped stdin.
	planBuildGateAskTTYEnv = "AI_SPECS_ASK_TTY"
)

var (
	planBuildGateAskTimeout       = 60 * time.Second
	planBuildGateCustomAskChannel func(stdout, stderr io.Writer) (io.ReadCloser, error)
	errPlanBuildGateAskTimeout    = errors.New("timed out waiting for interactive decision")
	errPlanBuildGateNoInteractive = errors.New("no interactive terminal channel available")
)

// planBuildGateUsage is the verb's help text, on stdout for --help/-h.
const planBuildGateUsage = `Usage: ai-specs plan-build-gate [--explain] [--format antigravity]

Pre-tool-use hook: read one hook event (JSON) on stdin and grade the write. In
openspec mode the gate infers the change tier from the artifacts that exist (no
plan and no delta = none, either one = light, both = standard); odd mode derives
no tier and never reads the plan. In both modes it refuses only when an
objective refutation is proven: R1 a canonical spec (odd/specs/ or
openspec/specs/) written without its delta, R2 a project-declared high-risk path
without the evidence the project requires (in openspec, a committed plan; in odd,
a Risk: item N (<reason>) commit trailer once a high-risk edit is committed, so
the first write on a branch is never deadlocked before a commit can exist). Every
refusal names the rule,
the fact and the exits. No plan, declaration or authorization is required for a
production write in any mode, and a worktree with no artifact and no product
change is nothing to grade.

Planning artifacts — openspec/changes/**, odd/changes/** and the plan documents
under odd/tasks/** — are never graded, and neither is agent configuration, so a
high-risk pattern that matches only a planning path has no effect. Every other
write under odd/ is graded; in openspec, R2 grades the pending target wherever
it lives, and in odd it enforces the Risk: trailer once a high-risk edit is
committed.

Product work is every graded path outside the planning trees odd/ and openspec/,
minus the project's own exclusions: [recipes.plan-build-flow.config]
product_exclude in ai-specs/ai-specs.toml, a hand-written array of path globs where
** covers any number of segments. A malformed value is reported as a note and
never applied, so the scope never changes silently.

The mode is read from [recipes.plan-build-flow.config] mode in
ai-specs/ai-specs.toml: "auto" (default), "odd" or "openspec". "auto" resolves
"odd" when the Gentle AI state directory <git-common-dir>/gentle-ai/ exists, and
"openspec" otherwise. An explicit mode wins over the inference.

Because hook JSON is piped on stdin, interactive work-start "ask" prompts never
require stdin to be a terminal: they prompt only when stdout or stderr is a
terminal (reading /dev/tty) or when AI_SPECS_ASK_TTY specifies an explicit
interactive channel, and block deterministically in headless or CI runs.

Options:
  --explain           Also report the rules that fired (and, in openspec mode,
                      the inferred tier), or that the target is not graded at all
  --format <name>     Output format: antigravity (strict protojson, always exit 0)
  --help, -h          Show this help

Exit codes:
  0  allow the write
  2  refuse the write
`

// runPlanBuildGate grades one pre-tool-use event from stdin.
func runPlanBuildGate(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	format, rest, fmtErr := extractHookFormat(args)
	if fmtErr != nil {
		fmt.Fprintf(stderr, "%s: %v\n", planBuildGateName, fmtErr)
		return 2
	}
	antigravity := format == "antigravity"
	explain := false
	for _, arg := range rest {
		switch arg {
		case "--help", "-h":
			fmt.Fprint(stdout, planBuildGateUsage)
			return 0
		case "--explain":
			explain = true
		default:
			fmt.Fprintf(stderr, "%s: unexpected argument '%s'\n", planBuildGateName, arg)
			fmt.Fprintf(stderr, "Run 'ai-specs %s --help' for usage.\n", planBuildGateName)
			return 2
		}
	}
	allow := func() int {
		if antigravity {
			return writeAntigravityDecision(stdout, "allow", "")
		}
		return 0
	}
	event, err := io.ReadAll(stdin)
	if err != nil {
		return allow()
	}
	cwd, err := os.Getwd()
	if err != nil {
		return allow()
	}
	run := planBuildGateRun{explain: explain, antigravity: antigravity, stdout: stdout, stderr: stderr,
		ledgerGraded: map[string]bool{}, noted: map[string]bool{}}
	// A patch writes several files: the first refused one refuses the call.
	for _, target := range hook.NormalizeTargets(event, cwd) {
		decision, reason := run.grade(target)
		if decision == "allow" {
			continue
		}
		if antigravity {
			return writeAntigravityDecision(stdout, decision, reason)
		}
		return 2
	}
	return allow()
}

// planBuildGateRun is what the targets of one event share.
type planBuildGateRun struct {
	explain, antigravity bool
	stdout, stderr       io.Writer
	ledgerGraded         map[string]bool // repository roots whose work-start was graded
	noted                map[string]bool // notes already printed
}

// grade returns the decision for one target; anything but "allow" refuses the
// call. reason carries the text only for antigravity: otherwise it is already on
// stderr.
func (run *planBuildGateRun) grade(target hook.Target) (decision, reason string) {
	explain, antigravity, stdout, stderr := run.explain, run.antigravity, run.stdout, run.stderr
	if target.Path == "" || target.Probe == "" {
		return "allow", ""
	}
	// The target repository is authoritative: no work tree means nothing to gate.
	if worktreeGateGit(target.Probe, "rev-parse", "--is-inside-work-tree") != "true" {
		return "allow", ""
	}
	toplevel := worktreeGateGit(target.Probe, "rev-parse", "--show-toplevel")
	if toplevel == "" {
		return "allow", ""
	}
	repoRoot := shared.RealPath(toplevel)
	abs := target.Path
	if !planBuildGateUnder(repoRoot, abs) {
		return "allow", ""
	}
	rel := planBuildGateRel(repoRoot, abs)
	// The execution mode is resolved once.
	mode := planbuild.Resolve(repoRoot, planBuildGateCommonDir(target.Probe))
	// Planning artifacts and agent configuration are never graded; the canonical spec
	// tree always is. A planning write never owes the work-start checkpoint either
	// (Cody, T2 L10): it is not product work.
	if !gates.GradedPath(rel) {
		planBuildGateNotGraded(explain, stderr)
		return "allow", ""
	}
	// Under artifact_scope = subrepo the superproject owes no ODD artifact: the
	// change lives in its subrepo, so transversal config and docs work there needs
	// no plan and no change. Its own planning tree stays graded, so the exemption
	// never grows an artifact the policy puts elsewhere (S7).
	if planbuild.ResolveScope(repoRoot).Superproject && !planBuildGatePlanningTree(rel, mode) {
		planBuildGateSuperprojectExempt(explain, stderr)
		return "allow", ""
	}
	change := ""
	if name, ok := planbuild.ChangeFromBranch(planbuild.Branch(target.Probe)); ok {
		change = name
	}
	// One fact collection per write.
	facts := gates.WriteFactsFor(repoRoot, mode, change, rel)
	// The refusal and --explain are one verdict: no path prints one and skips the
	// other, and no rule decides its own applicability.
	verdict := facts.Verdict()
	tool := target.Tool
	if tool == "" {
		tool = "edit"
	}
	if explain {
		// Odd derives no tier, so its explanation names the refutations alone.
		tierPart := ""
		if verdict.Tier != "" {
			tierPart = "tier " + verdict.Tier + "; "
		}
		fmt.Fprintf(stderr, "%s: %srefutations %s\n", planBuildGateName, tierPart, verdict.Rules())
	}
	for _, note := range verdict.Notes {
		if run.noted[note] {
			continue
		}
		run.noted[note] = true
		fmt.Fprintf(stderr, "%s: note: %s\n", planBuildGateName, note)
	}
	// Work-start fires before the first production write, and its block keeps
	// precedence over the refutations below. It belongs to the repository, so one
	// call never asks twice.
	if facts.Production && !run.ledgerGraded[repoRoot] {
		run.ledgerGraded[repoRoot] = true
		var ledgerBuf bytes.Buffer
		ledgerW := stderr
		if antigravity {
			ledgerW = &ledgerBuf
		}
		ledgerDecision, ledgerOK := planBuildGateGradeLedgerWithDecision(repoRoot, stdout, ledgerW, antigravity)
		if !ledgerOK {
			return ledgerDecision, ledgerBuf.String()
		}
	}
	var blockBuf bytes.Buffer
	for _, blocker := range verdict.Blockers {
		msg := fmt.Sprintf("%s: refusing to %s '%s' — %s\n", planBuildGateName, tool, rel, blocker)
		if antigravity {
			blockBuf.WriteString(msg)
		} else {
			fmt.Fprint(stderr, msg)
		}
	}
	if !verdict.Allowed() {
		return "deny", blockBuf.String()
	}
	return "allow", ""
}

// planBuildGateNotGraded allows a write the gate never grades, and says so when it
// was asked to explain, so an exempt write is never confused with an event the
// hook did not evaluate.
func planBuildGateNotGraded(explain bool, stderr io.Writer) int {
	if explain {
		fmt.Fprintf(stderr, "%s: not graded — the target is agent configuration or a "+
			"planning artifact, so no rule applies\n", planBuildGateName)
	}
	return 0
}

// planBuildGateSuperprojectExempt allows a write the superproject policy never
// grades, and says why when it was asked to explain.
func planBuildGateSuperprojectExempt(explain bool, stderr io.Writer) int {
	if explain {
		fmt.Fprintf(stderr, "%s: not graded — %s declares artifact_scope = \"%s\", so the "+
			"superproject owes no change artifact and the change lives in its subrepo (S7)\n",
			planBuildGateName, planbuild.ManifestRelPath, planbuild.ArtifactScopeSubrepo)
	}
	return 0
}

// planBuildGatePlanningTree reports a path inside the planning tree of the mode.
func planBuildGatePlanningTree(rel, mode string) bool {
	tree := "openspec"
	if mode == planbuild.ModeOdd {
		tree = "odd"
	}
	return rel == tree || strings.HasPrefix(rel, tree+"/")
}

// planBuildGateCommonDir resolves git's common directory against the probe
// directory, through the one helper the promoter shares.
func planBuildGateCommonDir(probeDir string) string {
	return planbuild.CommonDir(probeDir)
}

// planBuildGateUnder reports whether path is container or below it. Component
// aware, so a lookalike sibling never matches.
func planBuildGateUnder(container, path string) bool {
	if path == container {
		return true
	}
	return strings.HasPrefix(path, container+string(filepath.Separator))
}

// planBuildGateRel is the shell host's `"${abs#"$repo_root"/}"` with its `.`
// fallback for the repository root itself.
func planBuildGateRel(root, abs string) string {
	if abs == root {
		return "."
	}
	return strings.TrimPrefix(abs, root+string(filepath.Separator))
}

// --- Ledger work-start checkpoint -------------------------------------------

// planBuildGateGradeLedger grades `work-start` in process and returns whether
// the write may continue. It prints the same lines and takes the same blocking
// decision as the shell host; a missing verdict allows, as the host's empty
// output did. No mode flag is forwarded: Go resolves env, the witness-bound
// recipe config and the warn default.
func planBuildGateGradeLedger(repoRoot string, stdout, stderr io.Writer) bool {
	_, ok := planBuildGateGradeLedgerWithDecision(repoRoot, stdout, stderr, false)
	return ok
}

func planBuildGateGradeLedgerWithDecision(repoRoot string, stdout, stderr io.Writer, nonInteractiveProtoJSON bool) (string, bool) {
	var out bytes.Buffer
	rc := runner.Run(planBuildGateLedgerArgs(repoRoot), strings.NewReader(""), &out, io.Discard, "unknown")
	verdict := out.String()
	if verdict == "" {
		return "allow", true
	}
	decision := planBuildGateField(verdict, "decision")
	if decision == "" {
		return "allow", true
	}
	reason := planBuildGateField(verdict, "reason")
	active := planBuildGateField(verdict, "active")
	if rc == 2 || decision == "block" {
		fmt.Fprintf(stderr, "%s: blocked at %s — %s\n",
			planBuildGateName, planBuildGateCheckpoint, planBuildGateOr(reason, "missing tracked item"))
		return "deny", false
	}
	if decision == "ask" && reason == "identity_unavailable" {
		// No identity means no durable key for a checkpoint-scoped answer: report
		// and proceed without inferring a decision.
		fmt.Fprintf(stderr, "%s: %s cannot be keyed (identity_unavailable); "+
			"reporting and proceeding without recording a decision.\n", planBuildGateName, planBuildGateCheckpoint)
		return "allow", true
	}
	if decision == "ask" {
		if nonInteractiveProtoJSON {
			fmt.Fprintf(stderr, "%s: %s needs a decision — %s\n",
				planBuildGateName, planBuildGateCheckpoint, planBuildGateOr(reason, "no primary item"))
			return "ask", false
		}
		if planBuildGateAsk(repoRoot, verdict, stdout, stderr) {
			return "allow", true
		}
		return "deny", false
	}
	if active == "1" && decision != "allow" {
		fmt.Fprintf(stderr, "%s: %s at %s — %s\n",
			planBuildGateName, decision, planBuildGateCheckpoint, planBuildGateOr(reason, "no primary item"))
	}
	return "allow", true
}

// planBuildGateLedgerArgs is the predicate call the shell host made through the
// installed CLI.
func planBuildGateLedgerArgs(repoRoot string) []string {
	return []string{"--ledger", "--checkpoint", planBuildGateCheckpoint, "--project-root", repoRoot}
}

func isPlanBuildGateTruthyEnv(key string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	return v != "" && v != "0" && v != "false" && v != "no" && v != "off"
}

func isPlanBuildGateNonInteractive() bool {
	return isPlanBuildGateTruthyEnv("CI") || isPlanBuildGateTruthyEnv("AI_SPECS_NONINTERACTIVE")
}

func planBuildGateHasInteractiveCandidate(stdout, stderr io.Writer) bool {
	if isPlanBuildGateNonInteractive() {
		return false
	}
	if planBuildGateCustomAskChannel != nil {
		return true
	}
	if strings.TrimSpace(os.Getenv(planBuildGateAskTTYEnv)) != "" {
		return true
	}
	return tty.IsTerminal(stdout) || tty.IsTerminal(stderr)
}

func openPlanBuildGateAskChannel(stdout, stderr io.Writer) (io.ReadCloser, error) {
	if isPlanBuildGateNonInteractive() {
		return nil, errPlanBuildGateNoInteractive
	}
	if planBuildGateCustomAskChannel != nil {
		return planBuildGateCustomAskChannel(stdout, stderr)
	}
	if explicit := strings.TrimSpace(os.Getenv(planBuildGateAskTTYEnv)); explicit != "" {
		return os.Open(explicit)
	}
	if !tty.IsTerminal(stdout) && !tty.IsTerminal(stderr) {
		return nil, errPlanBuildGateNoInteractive
	}
	return os.OpenFile("/dev/tty", os.O_RDWR, 0)
}

func readPlanBuildGateAskAnswer(opener func() (io.ReadCloser, error), timeout time.Duration) (string, bool, error) {
	type readResult struct {
		opened bool
		answer string
		err    error
	}
	done := make(chan readResult, 1)
	var (
		mu     sync.Mutex
		ch     io.ReadCloser
		closed bool
	)
	go func() {
		opened, err := opener()
		if err != nil {
			done <- readResult{opened: false, err: err}
			return
		}
		mu.Lock()
		if closed {
			mu.Unlock()
			_ = opened.Close()
			return
		}
		ch = opened
		mu.Unlock()
		answer, readErr := bufio.NewReader(opened).ReadString('\n')
		_ = opened.Close()
		done <- readResult{opened: true, answer: answer, err: readErr}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case res := <-done:
		return res.answer, res.opened, res.err
	case <-timer.C:
		mu.Lock()
		closed = true
		opened := ch
		mu.Unlock()
		if opened != nil {
			_ = opened.Close()
		}
		return "", opened != nil, errPlanBuildGateAskTimeout
	}
}

// planBuildGateAsk offers the human opt-out for an ask verdict. Unlike the
// Tracker gate this host blocks: no terminal, a refused answer, EOF, timeout, or
// a failed record all refuse the write. Because hook JSON arrives via piped
// stdin, stdin is not required to be a terminal.
func planBuildGateAsk(repoRoot, verdict string, stdout, stderr io.Writer) bool {
	for _, side := range []string{"local", "remote", "code", "git"} {
		value := planBuildGateField(verdict, "prompt.evidence."+side)
		fmt.Fprintf(stderr, "  %s: %s\n", side, planBuildGateOr(value, "(unavailable)"))
	}
	fmt.Fprintf(stderr, "  choices: %s\n", planBuildGateField(verdict, "prompt.choices"))
	if !planBuildGateHasInteractiveCandidate(stdout, stderr) {
		fmt.Fprintf(stderr, "%s: %s needs a decision but no terminal is available; "+
			"no opt-out was recorded; blocking.\n", planBuildGateName, planBuildGateCheckpoint)
		return false
	}
	if explicit := strings.TrimSpace(os.Getenv(planBuildGateAskTTYEnv)); explicit != "" && planBuildGateCustomAskChannel == nil {
		if _, err := os.Stat(explicit); err != nil {
			fmt.Fprintf(stderr, "%s: %s needs a decision but no terminal is available; "+
				"no opt-out was recorded; blocking.\n", planBuildGateName, planBuildGateCheckpoint)
			return false
		}
	}
	fmt.Fprintf(stderr, "%s: opt out of the %s checkpoint? [y/N] ", planBuildGateName, planBuildGateCheckpoint)
	answer, opened, err := readPlanBuildGateAskAnswer(func() (io.ReadCloser, error) {
		return openPlanBuildGateAskChannel(stdout, stderr)
	}, planBuildGateAskTimeout)
	if !opened && !errors.Is(err, errPlanBuildGateAskTimeout) {
		fmt.Fprintf(stderr, "\n%s: %s needs a decision but no terminal is available; "+
			"no opt-out was recorded; blocking.\n", planBuildGateName, planBuildGateCheckpoint)
		return false
	}
	if errors.Is(err, errPlanBuildGateAskTimeout) {
		fmt.Fprintf(stderr, "\n%s: timed out waiting for %s decision; "+
			"no opt-out was recorded; blocking.\n", planBuildGateName, planBuildGateCheckpoint)
		return false
	}
	if err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintf(stderr, "%s: no opt-out recorded for %s; blocking.\n", planBuildGateName, planBuildGateCheckpoint)
		return false
	}
	switch strings.TrimSpace(answer) {
	case "y", "Y", "yes", "YES", "Yes":
		decide := fmt.Sprintf(`{"checkpoint":%q,"kind":"opt-out","choice":"continue"}`, planBuildGateCheckpoint)
		rc := runner.Run(append(planBuildGateLedgerArgs(repoRoot), "--decide", decide),
			strings.NewReader(""), io.Discard, io.Discard, "unknown")
		if rc == 0 {
			fmt.Fprintf(stderr, "%s: opt-out recorded for %s; proceeding.\n", planBuildGateName, planBuildGateCheckpoint)
			return true
		}
		fmt.Fprintf(stderr, "%s: failed to record the %s opt-out; blocking.\n", planBuildGateName, planBuildGateCheckpoint)
		return false
	}
	fmt.Fprintf(stderr, "%s: no opt-out recorded for %s; blocking.\n", planBuildGateName, planBuildGateCheckpoint)
	return false
}

// planBuildGateField reads one dotted path of a JSON object with the text rules
// of `ai-specs hook field`, which the shell host used. "" on any error.
func planBuildGateField(doc, path string) string {
	decoder := json.NewDecoder(strings.NewReader(doc))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return ""
	}
	for _, key := range strings.Split(path, ".") {
		object, ok := value.(map[string]any)
		if !ok {
			return ""
		}
		next, found := object[key]
		if !found {
			return ""
		}
		value = next
	}
	return fieldText(value)
}

// planBuildGateOr returns value, or fallback when it is empty.
func planBuildGateOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
