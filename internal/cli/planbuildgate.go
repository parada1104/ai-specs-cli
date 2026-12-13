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
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/gates"
	"ai-specs.dev/ai-specs/internal/hook"
	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/worktree-gate/runner"
	shared "ai-specs.dev/worktree-gate/shared"
)

const (
	// planBuildGateName is the program label of every message. The verb replaced
	// the script of the same name, so the prefix is unchanged.
	planBuildGateName = "plan-build-gate"
	// planBuildGateCheckpoint is the checkpoint this host grades.
	planBuildGateCheckpoint = "work-start"
)

// planBuildGateUsage is the verb's help text, on stdout for --help/-h.
const planBuildGateUsage = `Usage: ai-specs plan-build-gate [--explain]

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

Options:
  --explain           Also report the rules that fired (and, in openspec mode,
                      the inferred tier), or that the target is not graded at all
  --help, -h          Show this help

Exit codes:
  0  allow the write
  2  refuse the write
`

// runPlanBuildGate grades one pre-tool-use event from stdin.
func runPlanBuildGate(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	explain := false
	for _, arg := range args {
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
	event, err := io.ReadAll(stdin)
	if err != nil {
		return 0
	}
	cwd, err := os.Getwd()
	if err != nil {
		return 0
	}
	target, ok := hook.NormalizeEvent(event, cwd)
	if !ok || target.Path == "" || target.Probe == "" {
		return 0
	}
	// The target repository is authoritative: no work tree means nothing to gate.
	if worktreeGateGit(target.Probe, "rev-parse", "--is-inside-work-tree") != "true" {
		return 0
	}
	toplevel := worktreeGateGit(target.Probe, "rev-parse", "--show-toplevel")
	if toplevel == "" {
		return 0
	}
	repoRoot := shared.RealPath(toplevel)
	abs := target.Path
	if !planBuildGateUnder(repoRoot, abs) {
		return 0
	}
	rel := planBuildGateRel(repoRoot, abs)
	// The execution mode is resolved once.
	mode := planbuild.Resolve(repoRoot, planBuildGateCommonDir(target.Probe))
	// Planning artifacts and agent configuration are never graded; the canonical spec
	// tree always is. A planning write never owes the work-start checkpoint either
	// (Cody, T2 L10): it is not product work.
	if !gates.GradedPath(rel) {
		return planBuildGateNotGraded(explain, stderr)
	}
	// Under artifact_scope = subrepo the superproject owes no ODD artifact: the
	// change lives in its subrepo, so transversal config and docs work there needs
	// no plan and no change. Its own planning tree stays graded, so the exemption
	// never grows an artifact the policy puts elsewhere (S7).
	if planbuild.ResolveScope(repoRoot).Superproject && !planBuildGatePlanningTree(rel, mode) {
		return planBuildGateSuperprojectExempt(explain, stderr)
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
		fmt.Fprintf(stderr, "%s: note: %s\n", planBuildGateName, note)
	}
	// Work-start fires before the first production write, and its block keeps
	// precedence over the refutations below.
	if facts.Production && !planBuildGateGradeLedger(repoRoot, stdin, stdout, stderr) {
		return 2
	}
	for _, blocker := range verdict.Blockers {
		fmt.Fprintf(stderr, "%s: refusing to %s '%s' — %s\n", planBuildGateName, tool, rel, blocker)
	}
	if !verdict.Allowed() {
		return 2
	}
	return 0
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
func planBuildGateGradeLedger(repoRoot string, stdin io.Reader, stdout, stderr io.Writer) bool {
	var out bytes.Buffer
	rc := runner.Run(planBuildGateLedgerArgs(repoRoot), strings.NewReader(""), &out, io.Discard, "unknown")
	verdict := out.String()
	if verdict == "" {
		return true
	}
	decision := planBuildGateField(verdict, "decision")
	if decision == "" {
		return true
	}
	reason := planBuildGateField(verdict, "reason")
	active := planBuildGateField(verdict, "active")
	if rc == 2 || decision == "block" {
		fmt.Fprintf(stderr, "%s: blocked at %s — %s\n",
			planBuildGateName, planBuildGateCheckpoint, planBuildGateOr(reason, "missing tracked item"))
		return false
	}
	if decision == "ask" && reason == "identity_unavailable" {
		// No identity means no durable key for a checkpoint-scoped answer: report
		// and proceed without inferring a decision.
		fmt.Fprintf(stderr, "%s: %s cannot be keyed (identity_unavailable); "+
			"reporting and proceeding without recording a decision.\n", planBuildGateName, planBuildGateCheckpoint)
		return true
	}
	if decision == "ask" {
		return planBuildGateAsk(repoRoot, verdict, stdin, stdout, stderr)
	}
	if active == "1" && decision != "allow" {
		fmt.Fprintf(stderr, "%s: %s at %s — %s\n",
			planBuildGateName, decision, planBuildGateCheckpoint, planBuildGateOr(reason, "no primary item"))
	}
	return true
}

// planBuildGateLedgerArgs is the predicate call the shell host made through the
// installed CLI.
func planBuildGateLedgerArgs(repoRoot string) []string {
	return []string{"--ledger", "--checkpoint", planBuildGateCheckpoint, "--project-root", repoRoot}
}

// planBuildGateAsk offers the human opt-out for an ask verdict. Unlike the
// Tracker gate this host blocks: no terminal, a refused answer or a failed
// record all refuse the write.
func planBuildGateAsk(repoRoot, verdict string, stdin io.Reader, stdout, stderr io.Writer) bool {
	for _, side := range []string{"local", "remote", "code", "git"} {
		value := planBuildGateField(verdict, "prompt.evidence."+side)
		fmt.Fprintf(stderr, "  %s: %s\n", side, planBuildGateOr(value, "(unavailable)"))
	}
	fmt.Fprintf(stderr, "  choices: %s\n", planBuildGateField(verdict, "prompt.choices"))
	if !isTTY(stdin, stdout) {
		fmt.Fprintf(stderr, "%s: %s needs a decision but no terminal is available; "+
			"no opt-out was recorded; blocking.\n", planBuildGateName, planBuildGateCheckpoint)
		return false
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %s needs a decision but no terminal is available; "+
			"no opt-out was recorded; blocking.\n", planBuildGateName, planBuildGateCheckpoint)
		return false
	}
	defer tty.Close()
	fmt.Fprintf(stderr, "%s: opt out of the %s checkpoint? [y/N] ", planBuildGateName, planBuildGateCheckpoint)
	answer, _ := bufio.NewReader(tty).ReadString('\n')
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
