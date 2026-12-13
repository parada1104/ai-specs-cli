package gates

// The write gate's decision, as data (change-ledger-v2 T2, L5/L12): one fact
// collection per pending write, then pure rules over those facts. The refusal and
// `--explain` are both read from the one Verdict this produces, so no path of the
// caller can print one and skip the other, and no rule infers its applicability
// from where a caller returned.
//
// Two facts decide the rules, and each is collected here rather than by a rule or
// a caller:
//
//   - Workstream: a worktree that is not a change at all owes no artifact (S16),
//     so the diff-based evidence rules are skipped for it. It never exempts a rule
//     whose fact is the pending write itself (R1 on the canonical tree, R2).
//   - HasPlan/HasDelta: the artifacts that make the tier, and the exits R1 and R2
//     advertise.

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/ai-specs/internal/planledger"
	"ai-specs.dev/ai-specs/internal/tier"
)

// WriteFacts is everything one pending write is graded on. It is pure data: no
// field is re-derived by a rule, and none is supplied by the caller except the
// four observations of the event itself.
type WriteFacts struct {
	// Mode is the execution mode the write is graded in.
	Mode string
	// Change is the change the branch pairs, "" when the branch cannot be paired.
	Change string
	// Target is the repository-relative path the write would touch.
	Target string
	// DeltaPath is the repository-relative delta folder promotion would read.
	DeltaPath string
	// PlanPath is the repository-relative plan the change would carry.
	PlanPath string
	// Base is the ref the diff is graded against, "" when no ref resolves, and
	// Unborn reports a branch with no commit at all: there is nothing to compare
	// against, so an absent base is not a fact the gate failed to observe.
	Base   string
	Unborn bool
	// Production reports whether Target is product work: the one product predicate,
	// loaded once for this collection and shared with the workstream fact and the
	// divergence list.
	Production bool
	// Scope is that predicate: the planning trees and the project's own exclusions.
	Scope ProductScope
	// HasPlan and HasDelta are the change's artifacts: they make the tier and they
	// are the exits R1 and R2 name.
	HasPlan  bool
	HasDelta bool
	// HighRisk is the project's declared high-risk patterns, read at Base.
	HighRisk []string
	// Diff is the change's diff against Base, and DiffKnown reports whether git
	// answered it at all: an unknown diff is graded, never exempted.
	Diff      []planbuild.DiffEntry
	DiffKnown bool
	// PlanInDiff reports a plan this diff contributes, read from the whole diff:
	// it is R2's openspec evidence, not a path a rule may fire on.
	PlanInDiff bool
	// RiskTrailer reports a `Risk: item N` trailer in Base..HEAD (odd mode only,
	// and only when a high-risk pattern is declared). HasCommits reports whether
	// Base..HEAD contains at least one commit, and CommittedDiff holds the graded
	// paths committed in Base...HEAD so odd-mode R2 only enforces the trailer
	// once a high-risk edit is committed (never on a pending/uncommitted edit).
	RiskTrailer   bool
	HasCommits    bool
	CommittedDiff []string
	// Declared reports the standing `changes workstream` decision recorded in the plan
	// ledger, and DeclaredReason is the reason that decision carries. DeclaredErr is set
	// when the ledger could not be read at all: the grade then rests on the facts it
	// could observe, and the verdict says so instead of silently reading "no
	// declaration" out of a file nobody could open.
	Declared       bool
	DeclaredReason string
	DeclaredErr    error
	// Untracked is the product-path divergence the diff cannot see: a file the
	// branch never added. It is collected only when nothing else already says
	// "change", so a graded worktree pays no extra git call. UntrackedKnown reports
	// whether git answered that listing at all: an index nobody could read is not an
	// empty one, so the worktree stays graded instead of passing for a workstream.
	Untracked      []string
	UntrackedKnown bool
	// Workstream reports that this worktree is not a change (S16).
	Workstream bool
}

// WriteFactsFor collects every fact of one pending write, once. The optional base is
// the ref the diff is graded against: the write gate omits it and keeps the project's
// base, while a reader that knows the worktree's integration target passes it here so
// every fact of the collection — the diff, the merge proof, the size of the change — is
// read against the one base.
func WriteFactsFor(repoRoot, mode, change, target string, base ...*string) WriteFacts {
	facts := WriteFacts{
		Mode:   mode,
		Change: change,
		Target: target,
		Base:   BaseRef(repoRoot, baseOption(base)),
		Unborn: !planbuild.RefExists(repoRoot, "HEAD"),
	}
	// One product predicate per root: the target, the workstream fact and every
	// consumer of the collected facts read the same scope.
	facts.Scope = LoadProductScope(repoRoot)
	facts.Production = facts.Scope.Path(target)
	if change != "" {
		facts.HasPlan = planbuild.PlanIsValidForMode(repoRoot, mode, change)
		facts.HasDelta = planbuild.HasDelta(repoRoot, mode, change)
		facts.DeltaPath = repoRelative(repoRoot,
			filepath.Join(planbuild.ChangeFolder(repoRoot, mode, change), "specs"))
		facts.PlanPath = repoRelative(repoRoot, planbuild.TasksPath(repoRoot, mode, change))
	}
	if facts.Base != "" {
		entries, ok := planbuild.DiffEntries(repoRoot, facts.Base)
		facts.DiffKnown = ok
		// Provenance and trigger scope are different questions: the change's plan is
		// evidence even though the gate never grades it, so it is read from the whole
		// diff before the graded filter decides which paths may fire a rule.
		facts.PlanInDiff = change != "" && planInDiff(change, entries)
		for _, entry := range entries {
			if GradedPath(entry.Path) {
				facts.Diff = append(facts.Diff, entry)
			}
		}
	}
	facts.HighRisk = HighRiskPaths(repoRoot, facts.Base)
	// The trailer is evidence only for a declared high-risk path, so the git call
	// that reads it costs nothing for a project that declares none.
	if mode == planbuild.ModeOdd && len(facts.HighRisk) > 0 {
		if facts.Base != "" && !facts.Unborn && validGitRef(facts.Base) {
			out, err := exec.Command("git", "-C", repoRoot, "rev-list", "-n", "1", facts.Base+"..HEAD").Output()
			facts.HasCommits = err == nil && strings.TrimSpace(string(out)) != ""
			if facts.HasCommits {
				if diffOut, diffErr := exec.Command("git", "-C", repoRoot,
					"diff", "--name-only", "-z", "--no-renames", facts.Base+"...HEAD").Output(); diffErr == nil {
					for _, rel := range strings.Split(string(diffOut), "\x00") {
						if rel != "" && GradedPath(rel) {
							facts.CommittedDiff = append(facts.CommittedDiff, rel)
						}
					}
				}
			}
		}
		facts.RiskTrailer = planbuild.CommitsWithRiskTrailer(repoRoot, facts.Base)
	}
	// The explicit decision is a fact of the worktree itself, so it is read on every
	// collection: a standing declaration silences the change evidence until it ends.
	facts.observeWorkstream(repoRoot)
	facts.Workstream = facts.isWorkstream()
	return facts
}

// Refutation is one refusal: the rule that fired and the fact that proves it,
// with the exits that resolve it.
type Refutation struct {
	Rule    string
	Message string
}

// String is the line the gate prints, so a refusal always names its rule.
func (r Refutation) String() string { return r.Rule + ": " + r.Message }

// Verdict is the one decision of a pending write.
type Verdict struct {
	// Tier is the tier the artifacts infer, never a declared one. It is openspec
	// vocabulary: odd mode derives none and leaves it empty.
	Tier string
	// Blockers are the refutations the facts prove.
	Blockers []Refutation
	// Notes report a fact the gate could not observe. A note never blocks and is
	// never silent: an unread base ref switches the diff rules off, and the operator
	// must be able to tell that from "there was nothing to grade".
	Notes []string
}

// Allowed reports whether the write passes.
func (v Verdict) Allowed() bool { return len(v.Blockers) == 0 }

// Rules names the rules that fired, in order, for `--explain`.
func (v Verdict) Rules() string {
	if len(v.Blockers) == 0 {
		return "none"
	}
	rules := make([]string, 0, len(v.Blockers))
	for _, blocker := range v.Blockers {
		if !slices.Contains(rules, blocker.Rule) {
			rules = append(rules, blocker.Rule)
		}
	}
	return strings.Join(rules, ", ")
}

// Verdict decides the pending write from its facts alone.
func (f WriteFacts) Verdict() Verdict {
	verdict := Verdict{}
	if f.Mode != planbuild.ModeOdd {
		verdict.Tier = tier.None
		if f.Change != "" {
			verdict.Tier = tier.Derive(f.HasPlan, f.HasDelta)
		}
	}
	verdict.Notes = f.notes()
	verdict.Blockers = append(f.canonicalSpecBlockers(), f.highRiskBlockers()...)
	return verdict
}

// notes names the facts the collection could not observe, so a rule that could not
// run is never indistinguishable from a rule that found nothing.
func (f WriteFacts) notes() []string {
	// A declaration the scope could not read is a note like any other: the product
	// scope it would have changed is reported, never silently applied.
	notes := append([]string(nil), f.Scope.Notes...)
	if f.DeclaredErr != nil {
		// The declaration is a fact this collection could not observe. Naming the file
		// is what separates "this worktree is a change" from "the ledger the decision
		// lives in could not be read".
		notes = append(notes, fmt.Sprintf("the workstream declaration was not read: the plan "+
			"ledger could not be loaded (%v), so this worktree is graded on its artifacts alone. "+
			"Run `ai-specs changes workstream` to see the ledger's own error.", f.DeclaredErr))
	}
	switch {
	case f.Base == "" && f.Unborn:
		// A branch with no commit has nothing to compare against: silence is the
		// honest answer, not a note about a base the project never had.
		return notes
	case f.Base == "":
		return append(notes, "the diff was not graded: no base ref resolves in this root (no declared "+
			"base_branch and none of the integration branch names exists), so there is no diff to grade "+
			"and no declared high-risk pattern could be read. Fetch the base branch or declare "+
			"[recipes.git-pr-flow.config] base_branch; the pending target is still graded.")
	case !f.DiffKnown:
		return append(notes, fmt.Sprintf("the diff was not graded: `git diff` against `%s` produced no "+
			"usable answer (a shallow clone, or no such history in this root). The pending target is "+
			"still graded.", f.Base))
	}
	return notes
}

// GradedPath reports whether the write gate grades a repository-relative path.
// Agent configuration and planning artifacts are not graded — the gitignored
// `.claude` files, the change trees and the plan documents — and everything else is,
// including the canonical spec tree, which promotion writes and a hand write may not.
// It is the rule half of the scope: the pending target and the diff are both read
// through it, and ProductScope is the product half the work-start checkpoint keys off.
func GradedPath(rel string) bool {
	if AgentConfigPath(rel) {
		return false
	}
	for _, planning := range []string{"odd/changes", "odd/tasks", "openspec/changes"} {
		if rel == planning || strings.HasPrefix(rel, planning+"/") {
			return false
		}
	}
	return true
}

// AgentConfigPath reports the gitignored agent configuration the shell host always
// allowed: `<any>/.claude/settings*.json` and `<any>/.claude/hooks/*`. It is machine
// setup, so no refutation of the change may ever reach it.
func AgentConfigPath(rel string) bool {
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		if part != ".claude" || i+1 >= len(parts) {
			continue
		}
		next := parts[i+1]
		if next == "hooks" && i+2 < len(parts) {
			return true
		}
		if i+2 == len(parts) {
			if matched, err := filepath.Match("settings*.json", next); err == nil && matched {
				return true
			}
		}
	}
	return false
}

// observeWorkstream reads the two facts a diff cannot answer: the standing
// declaration in the plan ledger, and the product paths the branch never added.
// The untracked call is paid only when no other fact already says "change" (T3
// L4), and an unreadable index is not an empty one: silence keeps the worktree
// graded.
func (f *WriteFacts) observeWorkstream(repoRoot string) {
	f.Declared, f.DeclaredReason, f.DeclaredErr = planledger.Workstream(repoRoot)
	if f.DeclaredErr != nil {
		// An unreadable ledger declares nothing: the worktree stays graded, and the
		// verdict carries the reason (see notes).
		f.Declared, f.DeclaredReason = false, ""
	}
	if f.Change == "" || f.HasPlan || f.HasDelta || f.Declared || !f.DiffKnown {
		return
	}
	untracked, ok := planbuild.UntrackedPaths(repoRoot)
	f.UntrackedKnown = ok
	if !ok {
		return
	}
	for _, path := range untracked {
		if f.Scope.Path(path) {
			f.Untracked = append(f.Untracked, path)
		}
	}
}

// isWorkstream is the S16 fact: a worktree with no artifact, no product-path
// divergence and no standing declaration is not a change at all. It is
// conservative — an unpaired branch, an unanswerable diff, an unanswerable untracked
// listing, any product divergence keeps the worktree graded — and an artifact outranks
// the declaration, so no recorded decision can hide a plan or a delta.
func (f WriteFacts) isWorkstream() bool {
	if f.Change == "" || f.HasPlan || f.HasDelta {
		return false
	}
	if f.Declared {
		return true
	}
	if !f.DiffKnown || !f.UntrackedKnown {
		return false
	}
	for _, entry := range f.Diff {
		if f.Scope.Path(entry.Path) {
			return false
		}
	}
	return len(f.Untracked) == 0
}

// canonicalSpecBlockers is R1: the canonical spec tree is written by promotion,
// so a write that changes it without a delta behind it is a bypass.
func (f WriteFacts) canonicalSpecBlockers() []Refutation {
	spec, pending, ok := f.canonicalSpecFact()
	if !ok {
		return nil
	}
	// One exit for both triggers: a delta in the tree is what promotion promotes,
	// whether this branch committed it or is about to. Without it, R1's refusal
	// could only be answered by writing the delta it already has.
	if f.HasDelta {
		return nil
	}
	if pending {
		return []Refutation{{Rule: "R1", Message: CanonicalSpecRefusal(f.Mode, f.Change, spec)}}
	}
	_, count := changedCanonicalSpec(f.Diff, nil)
	return []Refutation{{Rule: "R1", Message: fmt.Sprintf(
		"the branch modifies the canonical spec `%s`%s but the change `%s` carries no delta — "+
			"changing a canonical spec without a delta is a promotion bypass. Write the delta under "+
			"`%s/` and run `ai-specs specs promote`.", spec, andMore(count), f.Change, f.DeltaPath)}}
}

// canonicalSpecFact names the canonical spec the write would change and whether it
// is the pending target (the fact of this write) rather than a committed path.
func (f WriteFacts) canonicalSpecFact() (spec string, pending, ok bool) {
	if isCanonicalSpec(f.Target) {
		return f.Target, true, true
	}
	// A committed canonical edit is graded for a change only: a workstream owes no
	// artifact (S16), so no delta could answer it.
	if f.Workstream || f.Change == "" {
		return "", false, false
	}
	changed, _ := changedCanonicalSpec(f.Diff, nil)
	return changed, false, changed != ""
}

// highRiskBlockers is R2: a path the project declares as high-risk owes the
// evidence the mode requires. In openspec, the pending target is graded wherever
// it lives so a clean branch cannot write one before its plan exists; in odd, R2
// grades committed high-risk edits (excluding workstreams) so the first write is
// never deadlocked before a commit can carry the `Risk: item N (...)` trailer.
func (f WriteFacts) highRiskBlockers() []Refutation {
	if len(f.HighRisk) == 0 {
		return nil
	}
	matches := func(rel string) bool {
		for _, pattern := range f.HighRisk {
			if matchesHighRisk(pattern, rel) {
				return true
			}
		}
		return false
	}
	if f.Mode == planbuild.ModeOdd {
		if f.RiskTrailer || !f.HasCommits || f.Workstream {
			return nil
		}
		path, count := "", 0
		for _, rel := range f.CommittedDiff {
			if !matches(rel) {
				continue
			}
			if count == 0 {
				path = rel
			}
			count++
		}
		if path == "" {
			return nil
		}
		found := fmt.Sprintf("the branch modifies the high-risk path `%s`%s, declared by the project in "+
			"ai-specs/ai-specs.toml", path, andMore(count))
		return []Refutation{{Rule: "R2", Message: found + highRiskOddExit(f.Base)}}
	}
	// The diff is evidence only for a change: a workstream owes no artifact (S16), so
	// a committed high-risk edit it cannot answer would trap every later write. The
	// pending target below is graded either way.
	path, count := "", 0
	if !f.Workstream {
		path, count = firstMatch(f.Diff, func(entry planbuild.DiffEntry) bool { return matches(entry.Path) })
	}
	if path == "" && f.Target != "" && matches(f.Target) {
		path, count = f.Target, 1
	}
	if path == "" {
		return nil
	}
	found := fmt.Sprintf("the branch modifies the high-risk path `%s`%s, declared by the project in "+
		"ai-specs/ai-specs.toml", path, andMore(count))
	// A plan from an earlier change never counts: only a plan this diff contributes
	// is evidence, or a committed plan would answer for every change.
	if f.PlanInDiff {
		return nil
	}
	if f.Change != "" {
		plan := f.PlanPath
		return []Refutation{{Rule: "R2", Message: found + fmt.Sprintf(", but the change `%s` carries no "+
			"plan — in openspec the plan is where the verification evidence of a high-risk change lives. "+
			"Write `%s` (tier light), commit it and retry.", f.Change, plan)}}
	}
	return []Refutation{{Rule: "R2", Message: found + ", but this branch pairs no change (a detached " +
		"HEAD or an unpaired branch name), so no plan of its own can carry that evidence. Run the " +
		"write from the change's branch, or provide the evidence this project requires for that path."}}
}

// highRiskOddExit is the odd-mode exit R2 advertises: the trailer, and the six
// items it names.
func highRiskOddExit(base string) string {
	return fmt.Sprintf(", but no commit of `%s..HEAD` carries a `Risk: item N (<reason>)` "+
		"trailer — the trailer is the verification evidence an ODD high-risk change must carry, and a "+
		"bare `Risk: none` does not satisfy it. N is one of: 1 data or irreversible effects that "+
		"cannot be rebuilt, 2 security, 3 contracts others already consume, 4 concurrency, "+
		"5 delivery or environment, 6 no test would catch a regression. "+
		"Add the trailer to one commit of the range and retry.", base)
}
