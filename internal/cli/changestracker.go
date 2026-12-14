package cli

// `ai-specs changes tracker --root <repo-root> [--checkpoint <name>]
// [--link <item-id> [--url <url>]] [--skip] [--decide <choice>] [--json]`
// (change-ledger-v2 T9, S6/S7).
//
// The tracker answer is a recorded fact of the tracker ledger, never a text in a
// markdown file: the agent creates the provider's card/item and this verb records
// its id, or records the decline, or records one of the six reconciliation
// decisions. The provider call never happens here; the CLI only writes the answer
// once and reports the checkpoint it grades, with the same fact-based
// recommendation the gate prints.
//
// A worktree that is not a change owes nothing (S16): the verb reports that and
// records nothing.

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"ai-specs.dev/ai-specs/internal/gates"
	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/worktree-gate/ledger"
	"ai-specs.dev/worktree-gate/shared"
)

// changesTrackerUsage is the verb's own usage.
const changesTrackerUsage = `Usage: ai-specs changes tracker --root <repo-root> [--checkpoint <name>]
                            [--link <item-id> [--url <url>]] [--skip]
                            [--decide <choice>] [--close [--branch <name>]]
                            [--coverage | --observe-pr] [--json]

Record the tracker answer for this worktree's change, or report the tracker
checkpoint. The verb takes at most one action and then reports the provider, the
effective mode, the item, the verdict and, on a disagreement, the offered
decisions with the fact-based recommendation. The provider's card/item is created
by the agent; the CLI only records the answer, once. A workstream and the declared
integration branch owe nothing: the report says "owed: nothing" and records nothing;
on the declared integration branch every action is refused (exit 2), because a row
there would never close.

Actions:
  --link <item-id>    Record the provider item the agent created for this change,
                      binding it to the branch's lifecycle row.
  --skip              Record the decline (a lifecycle opt-out): later checkpoints
                      of this lifecycle are not asked again.
  --decide <choice>   Record one reconciliation decision for --checkpoint:
                      local, remote, code, git, exempt or continue.
  --close             Close the open lifecycle row for --branch (default: the
                      current branch) only when its local tip is proven merged.
  --coverage          Reconcile every local branch and open row against the
                      store: link / skip / no-obligation / missing, plus stale
                      rows and the advisory ceiling. Read-only.
  --observe-pr        Record a local lifecycle row for proven change work at a
                      pre-push event, without fabricating a card or opt-out.

Options:
  --root <path>       Resolved repository root. Required.
  --checkpoint <name> One of work-start, apply-start, pr-review, pre-merge
                      (default) or archive-close.
  --url <url>         The provider item's URL; belongs to --link.
  --branch <name>     Branch whose row --close targets; belongs to --close.
  --json              Print one JSON object: provider, mode, item, url, decision,
                      reason, recorded, decisions and recommended.
  --help, -h          Show this help
`

// changesTrackerArgs is the verb's parsed request.
type changesTrackerArgs struct {
	root          string
	checkpoint    string
	checkpointSet bool
	link          string
	linkSet       bool
	url           string
	urlSet        bool
	skip          bool
	decide        string
	decideSet     bool
	close         bool
	branch        string
	branchSet     bool
	coverage      bool
	observePR     bool
	asJSON        bool
}

// parseChangesTracker is the verb's argument contract, in the family's shape: at
// most one action, and every refusal before the store is touched.
func parseChangesTracker(args []string, stdout, stderr io.Writer) (changesTrackerArgs, int, bool) {
	request := changesTrackerArgs{checkpoint: ledger.CheckpointPreMerge}
	usageError := func(message string) (changesTrackerArgs, int, bool) {
		fmt.Fprintln(stderr, message)
		fmt.Fprintln(stderr, "Run 'ai-specs changes tracker --help' for usage.")
		return request, 2, true
	}
	action := ""
	claim := func(name string) bool {
		if action == "" {
			action = name
			return true
		}
		fmt.Fprintf(stderr, "ERROR: %s cannot be combined with %s\n", action, name)
		fmt.Fprintln(stderr, "Run 'ai-specs changes tracker --help' for usage.")
		return false
	}
	value := func(i int, flag string) (string, bool) {
		if i+1 >= len(args) || optionShaped(args[i+1]) {
			fmt.Fprintf(stderr, "ERROR: %s requires a value\n", flag)
			fmt.Fprintln(stderr, "Run 'ai-specs changes tracker --help' for usage.")
			return "", true
		}
		return args[i+1], false
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			fmt.Fprint(stdout, changesTrackerUsage)
			return request, 0, true
		case arg == "--root":
			next, stop := value(i, "--root")
			if stop {
				return request, 2, true
			}
			i++
			request.root = next
		case strings.HasPrefix(arg, "--root="):
			request.root = strings.TrimPrefix(arg, "--root=")
		case arg == "--checkpoint":
			next, stop := value(i, "--checkpoint")
			if stop {
				return request, 2, true
			}
			i++
			request.checkpoint, request.checkpointSet = next, true
		case strings.HasPrefix(arg, "--checkpoint="):
			request.checkpoint, request.checkpointSet = strings.TrimPrefix(arg, "--checkpoint="), true
		case arg == "--link":
			next, stop := value(i, "--link")
			if stop {
				return request, 2, true
			}
			i++
			if !claim("--link") {
				return request, 2, true
			}
			request.linkSet, request.link = true, next
		case strings.HasPrefix(arg, "--link="):
			if !claim("--link") {
				return request, 2, true
			}
			request.linkSet, request.link = true, strings.TrimPrefix(arg, "--link=")
		case arg == "--url":
			next, stop := value(i, "--url")
			if stop {
				return request, 2, true
			}
			i++
			request.urlSet, request.url = true, next
		case strings.HasPrefix(arg, "--url="):
			request.urlSet, request.url = true, strings.TrimPrefix(arg, "--url=")
		case arg == "--skip":
			if !claim("--skip") {
				return request, 2, true
			}
			request.skip = true
		case arg == "--decide":
			next, stop := value(i, "--decide")
			if stop {
				return request, 2, true
			}
			i++
			if !claim("--decide") {
				return request, 2, true
			}
			request.decideSet, request.decide = true, next
		case strings.HasPrefix(arg, "--decide="):
			if !claim("--decide") {
				return request, 2, true
			}
			request.decideSet, request.decide = true, strings.TrimPrefix(arg, "--decide=")
		case arg == "--close":
			if !claim("--close") {
				return request, 2, true
			}
			request.close = true
		case arg == "--branch":
			next, stop := value(i, "--branch")
			if stop {
				return request, 2, true
			}
			i++
			request.branchSet, request.branch = true, next
		case strings.HasPrefix(arg, "--branch="):
			request.branchSet, request.branch = true, strings.TrimPrefix(arg, "--branch=")
		case arg == "--coverage":
			if !claim("--coverage") {
				return request, 2, true
			}
			request.coverage = true
		case arg == "--observe-pr":
			if !claim("--observe-pr") {
				return request, 2, true
			}
			request.observePR = true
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
	if !ledger.ValidCheckpoint(request.checkpoint) {
		return usageError("ERROR: invalid --checkpoint: " + request.checkpoint +
			" (allowed: " + strings.Join(ledger.Checkpoints, " | ") + ")")
	}
	if request.linkSet && request.link == "" {
		return usageError("ERROR: --link requires a non-empty value")
	}
	if request.urlSet && request.url == "" {
		return usageError("ERROR: --url requires a non-empty value")
	}
	if request.urlSet && !request.linkSet {
		return usageError("ERROR: --url belongs to --link: a URL describes one linked item")
	}
	if request.decideSet && request.decide == "" {
		return usageError("ERROR: --decide requires a value")
	}
	if request.decideSet && !containsString(ledger.DecisionChoices, request.decide) {
		return usageError("ERROR: invalid --decide choice: " + request.decide +
			" (allowed: " + strings.Join(ledger.DecisionChoices, " | ") + ")")
	}
	if request.branchSet && request.branch == "" {
		return usageError("ERROR: --branch requires a non-empty value")
	}
	if request.branchSet && !request.close {
		return usageError("ERROR: --branch belongs to --close")
	}
	if request.coverage && request.checkpointSet {
		return usageError("ERROR: --coverage cannot be combined with --checkpoint")
	}
	if request.observePR && (request.checkpointSet || request.asJSON) {
		return usageError("ERROR: --observe-pr cannot be combined with --checkpoint or --json")
	}
	return request, 0, false
}

// changesTrackerReport is the verb's answer, in its one human and machine shape.
type changesTrackerReport struct {
	Provider    string                        `json:"provider,omitempty"`
	Mode        string                        `json:"mode,omitempty"`
	Item        string                        `json:"item,omitempty"`
	URL         string                        `json:"url,omitempty"`
	Decision    string                        `json:"decision,omitempty"`
	Reason      string                        `json:"reason,omitempty"`
	Recorded    string                        `json:"recorded,omitempty"`
	Branch      string                        `json:"branch,omitempty"`
	Decisions   []string                      `json:"decisions,omitempty"`
	Recommended *changesTrackerRecommendation `json:"recommended,omitempty"`
	Owed        string                        `json:"owed,omitempty"`
}

// changesTrackerRecommendation is the fact-based choice S7 asks for.
type changesTrackerRecommendation struct {
	Choice string `json:"choice"`
	Why    string `json:"why"`
}

// runChangesTracker records at most one answer and reports the checkpoint.
func runChangesTracker(home string, args []string, stdout, stderr io.Writer) int {
	request, status, stop := parseChangesTracker(args, stdout, stderr)
	if stop {
		return status
	}
	// Checked on --root as given: resolving it below would climb to the enclosing
	// project's top level and hide that this project has no repository of its own.
	if request.linkSet || request.skip || request.decideSet || request.close || request.observePR {
		if refusal := shared.EnclosingLedgerRefusal("changes tracker", request.root); refusal != "" {
			fmt.Fprintln(stderr, refusal)
			return 2
		}
	}
	root, ok := trackerGateResolveRepo("", request.root)
	if !ok {
		fmt.Fprintf(stderr, "changes tracker: no git work tree at '%s'\n", request.root)
		return 1
	}
	if request.observePR {
		if !trackerGateWorkstream(root) {
			trackerGateEnsureLocalRow(home, "pr-review", root, stderr)
			trackerGateGrade(home, "pr-review", root, "", strings.NewReader(""), stdout, stderr)
		}
		return 0
	}
	// --coverage is the read-only reconciliation over the whole store and every
	// local branch; it runs from any checkout, including the integration branch.
	if request.coverage {
		return runChangesTrackerCoverage(request, root, stdout, stderr)
	}
	// --close requires local merge evidence before retiring a lifecycle row.
	if request.close {
		return runChangesTrackerClose(request, root, stdout, stderr)
	}
	// The declared integration branch owes the ledger nothing (ledger-unbound L7): the
	// gate grades it allow at every checkpoint, so an answer is refused there rather than
	// silently dropped, and a row bound there would never close, because cleanup never
	// removes that branch.
	if integration := gates.IntegrationBranch(root); integration != "" && integration == planbuild.Branch(root) {
		action := ""
		switch {
		case request.linkSet:
			action = "link"
		case request.skip:
			action = "skip"
		case request.decideSet:
			action = "decide"
		}
		if action != "" {
			fmt.Fprintf(stderr, "changes tracker: refusing to --%s on the integration branch %s: it owes the tracker "+
				"ledger nothing, and a row there never closes because cleanup never removes that branch; "+
				"answer from the change worktree's --root instead\n", action, integration)
			return 2
		}
		return changesTrackerPrint(stdout, stderr, request.asJSON,
			changesTrackerReport{Owed: "nothing (integration branch)"})
	}
	if !request.linkSet && !request.skip && !request.decideSet && trackerGateWorkstream(root) {
		return changesTrackerPrint(stdout, stderr, request.asJSON,
			changesTrackerReport{Owed: "nothing (workstream)"})
	}
	provider := trackerGateProvider(root)
	// One action, one payload, one encode: the answer is a closed vocabulary, so
	// the shape is chosen first and marshalled once (L3/R2).
	action, payload := "", map[string]string(nil)
	switch {
	case request.linkSet:
		action = "link"
		payload = map[string]string{
			"kind":        ledger.WriteBind,
			"item_id":     request.link,
			"url":         request.url,
			"native_type": trackerItemNoun(root, provider),
		}
	case request.skip:
		action = "skip"
		payload = map[string]string{"kind": ledger.DecisionOptOut, "choice": "continue"}
	case request.decideSet:
		action = "decide"
		payload = map[string]string{"kind": ledger.DecisionAdjudicate, "choice": request.decide}
	}
	var extra []string
	if action != "" {
		encoded, err := json.Marshal(payload)
		if err != nil {
			fmt.Fprintf(stderr, "changes tracker: cannot encode the %s: %s\n", action, err)
			return 1
		}
		flag := "--decide"
		if action == "link" {
			flag = "--write"
		}
		extra = []string{flag, string(encoded)}
	}
	out, errLine, rc := trackerGateLedger(home, request.checkpoint, root, stderr, extra...)
	if out == "" {
		if rc != 0 {
			fmt.Fprintf(stderr, "changes tracker: %s\n",
				trackerGateOr(errLine, "the ledger refused the answer"))
			return 2
		}
		// A resolved `off` skips the checkpoint before any write, so an answer was not
		// recorded: say so and fail rather than report an unperformed record.
		if action != "" {
			fmt.Fprintf(stderr, "changes tracker: ledger_mode is off, so --%s was not recorded; "+
				"enable the tracker ledger (ledger_mode always or ask) first\n", action)
			return 1
		}
		return changesTrackerPrint(stdout, stderr, request.asJSON, changesTrackerReport{
			Provider: provider, Mode: trackerGateResolvedMode(home, root), Decision: ledger.DecisionDormant,
		})
	}
	var verdict trackerGateVerdict
	if err := json.Unmarshal([]byte(out), &verdict); err != nil || verdict.Decision == "" {
		fmt.Fprintf(stderr, "changes tracker: the ledger returned no verdict\n")
		return 2
	}
	report := changesTrackerReport{
		Provider: provider, Mode: verdict.Mode,
		Decision: verdict.Decision, Reason: verdict.Reason, Recorded: action,
	}
	if verdict.Item != nil {
		report.Item, report.URL = verdict.Item.ItemID, verdict.Item.URL
	}
	if verdict.Prompt != nil && verdict.Prompt.Reason == ledger.ReasonConflict {
		choice, why := ledger.Recommend(ledger.Evidence{
			Local:  verdict.Prompt.Evidence.Local,
			Remote: verdict.Prompt.Evidence.Remote,
			Code:   verdict.Prompt.Evidence.Code,
			Git:    verdict.Prompt.Evidence.Git,
		})
		report.Decisions = ledger.DecisionChoices
		report.Recommended = &changesTrackerRecommendation{Choice: choice, Why: why}
	}
	return changesTrackerPrint(stdout, stderr, request.asJSON, report)
}

// runChangesTrackerClose closes the open lifecycle row for one target branch.
// It is an explicit human action, never an automatic sweep: no historical row is
// closed without the user naming it.
func runChangesTrackerClose(request changesTrackerArgs, root string, stdout, stderr io.Writer) int {
	target := request.branch
	if target == "" {
		target = planbuild.Branch(root)
	}
	if target == "" || target != strings.TrimSpace(target) {
		fmt.Fprintln(stderr, "changes tracker: invalid branch name; refusing close")
		return 2
	}
	if _, valid := coverageGit(root, "check-ref-format", "--branch", target); !valid {
		fmt.Fprintln(stderr, "changes tracker: invalid branch name; refusing close")
		return 2
	}
	if integration := gates.IntegrationBranch(root); integration != "" && target == integration {
		fmt.Fprintf(stderr, "changes tracker: refusing to --close on the integration branch %s: it owes the tracker "+
			"ledger nothing, and a row there never closes because cleanup never removes that branch; "+
			"close the change worktree's row with --branch instead\n", integration)
		return 2
	}
	ident := ledger.DeriveIdentity(ledger.IdentityOptions{Dir: root})
	if ident.CommonDir == "" {
		fmt.Fprintf(stderr, "changes tracker: no git common dir at '%s'\n", root)
		return 2
	}
	if !ledger.ReadBinding(ledger.WitnessPath(ident.CommonDir)).Active() {
		fmt.Fprintln(stderr, "changes tracker: --close requires an active tracker binding")
		return 2
	}
	if _, exists := coverageGit(root, "show-ref", "--verify", "--quiet", "refs/heads/"+target); !exists {
		file, _, err := ledger.LedgerAt(ident.CommonDir).Load()
		if err != nil {
			fmt.Fprintf(stderr, "changes tracker: close failed: %s\n", err)
			return 2
		}
		if len(file.Worktree.OpenItemsForBranch(ident.CommonDir, target)) != 0 {
			fmt.Fprintln(stderr, "changes tracker: branch is not proven merged; refusing close")
			return 2
		}
		if request.asJSON {
			encoded, _ := json.Marshal(changesTrackerReport{Recorded: "nothing", Branch: target})
			fmt.Fprintf(stdout, "%s\n", encoded)
		} else {
			fmt.Fprintln(stdout, "recorded: nothing")
		}
		return 0
	}
	{
		integration := gates.IntegrationBranch(root)
		file, _, err := ledger.LedgerAt(ident.CommonDir).Load()
		if err != nil {
			fmt.Fprintf(stderr, "changes tracker: cannot read integration target: %s\n", err)
			return 2
		}
		if override, ok := file.Worktree.TargetFor(ident.CommonDir, target); ok {
			integration = override.Target
		}
		if integration == "" {
			fmt.Fprintln(stderr, "changes tracker: cannot verify the integration branch; refusing close")
			return 2
		}
		base := "refs/heads/" + integration
		if _, exists := coverageGit(root, "show-ref", "--verify", "--quiet", base); !exists {
			base = "refs/remotes/" + integration
		}
		if _, merged := coverageGit(root, "merge-base", "--is-ancestor", "refs/heads/"+target, base); !merged {
			fmt.Fprintln(stderr, "changes tracker: branch is not proven merged; refusing close")
			return 2
		}
	}
	outcome, reports, err := ledger.CloseBranchTrackerItem(ledger.LedgerAt(ident.CommonDir), ident.CommonDir,
		target, ledger.CheckpointArchiveClose, time.Now())
	reports.Note(stderr, "changes tracker")
	if err != nil {
		fmt.Fprintf(stderr, "changes tracker: close failed: %s\n", err)
		return 2
	}
	recorded := "nothing"
	if outcome.Applied {
		recorded = "close"
	}
	report := changesTrackerReport{Recorded: recorded, Branch: target}
	if request.asJSON {
		encoded, err := json.Marshal(report)
		if err != nil {
			fmt.Fprintf(stderr, "changes tracker: cannot encode the report: %s\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s\n", encoded)
		return 0
	}
	fmt.Fprintf(stdout, "recorded: %s\n", recorded)
	return 0
}

// changesTrackerPrint renders the report: one JSON object, or the family's lines.
func changesTrackerPrint(stdout, stderr io.Writer, asJSON bool, report changesTrackerReport) int {
	if asJSON {
		encoded, err := json.Marshal(report)
		if err != nil {
			fmt.Fprintf(stderr, "changes tracker: cannot encode the report: %s\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s\n", encoded)
		return 0
	}
	if report.Owed != "" {
		fmt.Fprintf(stdout, "owed: %s\n", report.Owed)
		return 0
	}
	fmt.Fprintf(stdout, "provider: %s\n", trackerGateOr(report.Provider, "none"))
	fmt.Fprintf(stdout, "mode: %s\n", trackerGateOr(report.Mode, "off"))
	if report.Item != "" {
		line := "item: " + report.Item
		if report.URL != "" {
			line += " " + report.URL
		}
		fmt.Fprintln(stdout, line)
	}
	verdict := report.Decision
	if report.Reason != "" {
		verdict += " (" + report.Reason + ")"
	}
	fmt.Fprintf(stdout, "verdict: %s\n", verdict)
	if report.Recorded != "" {
		fmt.Fprintf(stdout, "recorded: %s\n", report.Recorded)
	}
	if len(report.Decisions) > 0 {
		fmt.Fprintf(stdout, "decisions: %s\n", strings.Join(report.Decisions, ", "))
	}
	if report.Recommended != nil {
		fmt.Fprintf(stdout, "recommended: %s — %s\n", report.Recommended.Choice, report.Recommended.Why)
	}
	return 0
}
