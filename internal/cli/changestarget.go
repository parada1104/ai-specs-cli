package cli

// `ai-specs changes target --root <repo-root> [--set <branch> [--reason <text>]]
// [--json]` (change-ledger-v2 T8b.2, S1).
//
// The integration target is a recorded fact of the worktree ledger, never a guess made
// when something is about to be removed: the branch a worktree's branch integrates
// into, inferred from the branch it was cut from, overridden only by this verb, and
// left to the project's toml when the branch has no record. `/worktree-new` runs it
// right after `git worktree add`, so an epic's branches integrate into the epic
// instead of into the line the epic itself integrates into.
//
// Without `--set` the verb is idempotent: the recorded decision answers, the inference
// is recorded once when git recorded where the branch was cut from, and nothing is
// written when neither exists. With `--set` the override replaces any differing open
// decision, and every refusal happens before the store is touched.

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"ai-specs.dev/ai-specs/internal/gates"
	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/ai-specs/internal/planledger"
	"ai-specs.dev/worktree-gate/ledger"
)

// targetProjectDefault is the source of a target the project's toml answers: no
// decision was recorded for this branch, so the resolved base ref is the default.
const targetProjectDefault = "project default"

// changesTargetUsage is the verb's own usage.
const changesTargetUsage = `Usage: ai-specs changes target --root <repo-root> [--set <branch> [--reason <text>]] [--json]

Record where this worktree's branch integrates: the branch its changes merge into,
read by 'changes status'/'next', the local merge proof and 'worktree-cleanup'.

Without --set the inference is recorded when the branch was cut from another branch —
git's own reflog entry is the source, so a branch created from epic/x integrates into
epic/x — and a branch with nothing inferable keeps the project's base_branch as its
default, with nothing written. Repeating the verb is a no-op once a decision exists.

--set records the explicit override, which wins over the inference and replaces any
differing decision for this branch. The project's toml is never rewritten: it stays
the default for every branch with no record.

Options:
  --root <path>       Resolved repository root. Required.
  --set <branch>      Record <branch> as this worktree's integration target, refusing
                      a detached HEAD, the current branch, and a name that is not a
                      local or remote-tracking branch. Name a remote-tracking branch
                      with its remote: origin/epic/x.
  --reason <text>     Why the override; belongs to --set. A text starting with '-'
                      needs the --reason=<text> form.
  --json              Print one JSON object: branch, target, source, from, reason and
                      whether this run recorded anything.
  --help, -h          Show this help
`

// changesTargetArgs is the verb's parsed request.
type changesTargetArgs struct {
	root      string
	set       string
	setGiven  bool
	reason    string
	reasonSet bool
	asJSON    bool
}

// parseChangesTarget is the verb's argument contract, in the family's shape.
func parseChangesTarget(args []string, stdout, stderr io.Writer) (changesTargetArgs, int, bool) {
	request := changesTargetArgs{}
	usageError := func(message string) (changesTargetArgs, int, bool) {
		fmt.Fprintln(stderr, message)
		fmt.Fprintln(stderr, "Run 'ai-specs changes target --help' for usage.")
		return request, 2, true
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			fmt.Fprint(stdout, changesTargetUsage)
			return request, 0, true
		case arg == "--root":
			if i+1 >= len(args) || optionShaped(args[i+1]) {
				return usageError("ERROR: --root requires a value")
			}
			i++
			request.root = args[i]
		case strings.HasPrefix(arg, "--root="):
			request.root = strings.TrimPrefix(arg, "--root=")
		case arg == "--set":
			if i+1 >= len(args) || optionShaped(args[i+1]) {
				return usageError("ERROR: --set requires a value")
			}
			request.setGiven = true
			i++
			request.set = args[i]
		case strings.HasPrefix(arg, "--set="):
			request.setGiven = true
			request.set = strings.TrimPrefix(arg, "--set=")
		case arg == "--reason":
			if i+1 >= len(args) || optionShaped(args[i+1]) {
				return usageError("ERROR: --reason requires a value")
			}
			request.reasonSet = true
			i++
			request.reason = args[i]
		case strings.HasPrefix(arg, "--reason="):
			request.reasonSet = true
			request.reason = strings.TrimPrefix(arg, "--reason=")
		case arg == "--json":
			request.asJSON = true
		case strings.HasPrefix(arg, "-"):
			return usageError("ERROR: unknown flag: " + arg)
		default:
			return usageError("ERROR: unexpected positional argument: " + arg)
		}
	}
	if request.root == "" {
		return usageError("ERROR: missing required option: --root")
	}
	// An empty value is a supplied value, never an omitted one: defaulting it would
	// record a decision nobody wrote, or name a branch nobody chose.
	if request.setGiven && request.set == "" {
		return usageError("ERROR: --set requires a non-empty value")
	}
	if request.reasonSet && request.reason == "" {
		return usageError("ERROR: --reason requires a non-empty value")
	}
	if request.reasonSet && !request.setGiven {
		return usageError("ERROR: --reason belongs to --set: a reason explains one override")
	}
	return request, 0, false
}

// targetDecision is what one checkout's branch integrates into, and where that answer
// came from. Open reports a decision recorded in the worktree ledger — a checkout with
// none is answered by the project's toml — and Recorded reports that this very run
// wrote one, so a repeated verb is distinguishable from the run that recorded it.
type targetDecision struct {
	Branch   string `json:"branch,omitempty"`
	Target   string `json:"target"`
	Source   string `json:"source"`
	From     string `json:"from,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Recorded bool   `json:"recorded"`
	Open     bool   `json:"-"`
}

// targetOf answers the decision recorded for commonDir+branch, the project default
// when the ledger holds none.
func targetOf(worktree ledger.WorktreeStore, commonDir, branch, root string) targetDecision {
	if commonDir != "" && branch != "" {
		if decision, ok := worktree.TargetFor(commonDir, branch); ok {
			return targetDecision{Branch: branch, Target: decision.Target, Source: decision.Source,
				From: decision.From, Reason: decision.Reason, Open: true}
		}
	}
	return targetDecision{Branch: branch, Target: gates.BaseRef(root, nil), Source: targetProjectDefault}
}

// targetValue is the target as a line prints it: `none` when the project default
// resolves to no ref at all, which is an answer and never a hidden empty string.
func targetValue(decision targetDecision) string {
	if decision.Target == "" {
		return "none"
	}
	return decision.Target
}

// targetSourceLabel names where the answer came from: the inference's recorded start
// point when there is one, the source otherwise.
func targetSourceLabel(decision targetDecision) string {
	if decision.Source == ledger.TargetInferred && decision.From != "" {
		return "inferred from " + decision.From
	}
	return decision.Source
}

// targetStore is the write handle on the worktree ledger of root: the same common dir
// and the same store the gate's ApplyWrite and the cleanup read. The identity is the
// read form, so a refusal never mints the checkout's creation token.
func targetStore(root string) (ledger.StoreLocation, ledger.PlanIdentity) {
	ident := ledger.PlanIdentityReadAt(root, nil)
	if ident.CommonDir == "" {
		return ledger.StoreLocation{}, ident
	}
	return ledger.LedgerAt(ident.CommonDir).WithPlanSource(planledger.File(root), ident), ident
}

// gatesTarget is the integration target recorded for the checkout at root, false when
// the branch has no recorded decision.
func gatesTarget(root string) (string, bool) {
	loaded, err := planledger.Load(root)
	if err != nil {
		return "", false
	}
	decision := targetOf(loaded.File.Worktree, loaded.Ident.CommonDir, planbuild.Branch(root), root)
	if !decision.Open || decision.Target == "" {
		return "", false
	}
	return decision.Target, true
}

// targetRefExists reports a branch the override may name: a local branch, or a
// remote-tracking one named with its remote (origin/epic/x).
func targetRefExists(root, branch string) bool {
	return planbuild.RefExists(root, "refs/heads/"+branch) ||
		planbuild.RefExists(root, "refs/remotes/"+branch)
}

// targetSetRefusal is the reason an override is refused, "" when it may be recorded.
func targetSetRefusal(root, branch, set string) string {
	switch {
	case branch == "":
		return "changes target: refusing to set the target: HEAD is detached, so no branch can " +
			"key it; check out the worktree's branch and retry\n"
	case set == branch:
		return fmt.Sprintf("changes target: refusing to set the target to %s: that is the current "+
			"branch, and a branch cannot integrate into itself\n", set)
	case !targetRefExists(root, set):
		return fmt.Sprintf("changes target: refusing to set the target to %s: no local or "+
			"remote-tracking branch of that name exists in this repository (fetch it, or name a "+
			"remote-tracking branch with its remote: origin/%s)\n", set, set)
	}
	return ""
}

// runChangesTarget records the inference or the override, and prints the answer.
func runChangesTarget(args []string, stdout, stderr io.Writer) int {
	request, status, stop := parseChangesTarget(args, stdout, stderr)
	if stop {
		return status
	}
	root := request.root
	branch := planbuild.Branch(root)
	loc, ident := targetStore(root)
	if ident.CommonDir == "" {
		fmt.Fprintf(stderr, "changes target: cannot name this checkout: --root %s is not a Git "+
			"repository or a worktree of one\n", root)
		return 1
	}

	if request.setGiven {
		if refusal := targetSetRefusal(root, branch, request.set); refusal != "" {
			fmt.Fprint(stderr, refusal)
			return 2
		}
		// A remote-tracking name is recorded as the branch it tracks, the same form an
		// inference records, so cleanup protects and proves against one spelling.
		if !planbuild.RefExists(root, "refs/heads/"+request.set) {
			if _, rest, ok := strings.Cut(request.set, "/"); ok && rest != "" && rest != branch {
				request.set = rest
			}
		}
		decision := targetDecision{Branch: branch, Target: request.set, Source: ledger.TargetOverride,
			Reason: request.reason}
		applied, report, err := ledger.RecordTarget(loc, ledger.WorktreeTarget{
			CommonDir: ident.CommonDir, Branch: branch, Target: request.set,
			Source: ledger.TargetOverride, Reason: request.reason,
		}, time.Now())
		report.Note(stderr, "changes target")
		if err != nil {
			fmt.Fprintf(stderr, "changes target: cannot record the override: %s\n", err)
			return 1
		}
		decision.Recorded, decision.Open = applied, applied
		return targetReport(stdout, stderr, request.asJSON, decision)
	}

	loaded, err := planledger.Load(root)
	if err != nil {
		fmt.Fprintf(stderr, "changes target: cannot read the ledger for %s: %s\n",
			planledger.Store(root), err)
		return 1
	}
	if decision := targetOf(loaded.File.Worktree, ident.CommonDir, branch, root); decision.Open {
		loaded.Report.Note(stderr, "changes target")
		return targetReport(stdout, stderr, request.asJSON, decision)
	}
	// No open decision: git's recorded start point of this branch is the inference.
	if target, from, ok := ledger.InferTarget(ident.CommonDir, branch); ok {
		applied, report, err := ledger.RecordTarget(loc, ledger.WorktreeTarget{
			CommonDir: ident.CommonDir, Branch: branch, Target: target,
			Source: ledger.TargetInferred, From: from,
		}, time.Now())
		report.Note(stderr, "changes target")
		if err != nil {
			fmt.Fprintf(stderr, "changes target: cannot record the inference: %s\n", err)
			return 1
		}
		return targetReport(stdout, stderr, request.asJSON, targetDecision{Branch: branch,
			Target: target, Source: ledger.TargetInferred, From: from, Recorded: applied, Open: applied})
	}
	loaded.Report.Note(stderr, "changes target")
	return targetReport(stdout, stderr, request.asJSON,
		targetDecision{Branch: branch, Target: gates.BaseRef(root, nil), Source: targetProjectDefault})
}

// targetReport prints the decision: one JSON object, or the one line the family speaks.
func targetReport(stdout, stderr io.Writer, asJSON bool, decision targetDecision) int {
	if asJSON {
		encoded, err := json.Marshal(decision)
		if err != nil {
			fmt.Fprintf(stderr, "changes target: cannot encode the report: %s\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s\n", encoded)
		return 0
	}
	fmt.Fprintf(stdout, "target: %s (%s)\n", targetValue(decision), targetSourceLabel(decision))
	return 0
}
