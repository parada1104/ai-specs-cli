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

	"ai-specs.dev/ai-specs/internal/project"
	"ai-specs.dev/worktree-gate/ledger"
	"ai-specs.dev/worktree-gate/runner"
	"ai-specs.dev/worktree-gate/shared"
)

// changesTrackerUsage is the verb's own usage.
const changesTrackerUsage = `Usage: ai-specs changes tracker --root <repo-root> [--checkpoint <name>]
                            [--link <item-id> [--url <url>] [--state <state>] [--provider-json <json>]]
                            [--skip] [--decide <choice>]
                            [--close [--branch <name>] [--base <branch>] [--merged-sha <sha>]]
                            [--abandon [--branch <name>] --reason <text>]
                            [--compact [--dry-run]]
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
                      binding it to the branch's lifecycle row. A second --link
                      replaces the item, says which one, and warns when the
                      delivery record still names the old one. It also ends a --skip.
  --skip              Record the decline (a lifecycle opt-out): later checkpoints
                      of this lifecycle are not asked again. It replaces a --link;
                      repeating it records nothing.
  --decide <choice>   Record one reconciliation decision for --checkpoint:
                      local, remote, code, git, exempt or continue.
  --close             Close the open lifecycle row (and targets) for --branch
                      (default: the current branch) when merge is proven via
                      local/delivery/VCS evidence or --merged-sha.
  --abandon           Explicitly close an orphaned or discarded open row (and
                      targets) without claiming a merge; requires --reason. The
                      branch owes no item until it gets new commits.
  --compact           Archive closed worktree/tracker rows and closed targets
                      into <git-common-dir>/ai-specs/ledger/archive/YYYY-MM.json.
                      An abandoned row stays while its branch exists.
  --coverage          Reconcile every local branch and open row against the
                      store: link / skip / abandoned / no-obligation /
                      missing, plus stale rows and the advisory ceiling. Read-only.
  --observe-pr        Run a read-only advisory pr-review grade for change work
                      (skips workstreams and the integration branch; never opens
                      a ledger row).

Options:
  --root <path>            Resolved repository root. Required.
  --checkpoint <name>      One of work-start, apply-start, pr-review, pre-merge
                           (default) or archive-close.
  --url <url>              The provider item's URL; belongs to --link.
  --state <state>          Optional provider item state snapshot; belongs to --link.
  --provider-json <json>   Optional JSON object of provider metadata; belongs to --link.
  --branch <name>          Branch whose row --close or --abandon targets.
  --base <branch>          Base branch to verify merge ancestry against; belongs to --close.
  --merged-sha <sha>       Proven merge commit in base; belongs to --close.
  --reason <text>          Auditable reason for abandoning a row; belongs to --abandon.
  --dry-run                Preview --compact counts without writing files.
  --json                   Print one JSON object: provider, mode, item, url, decision,
                           reason, recorded, replaced, decisions and recommended.
                           There provider is the recipe id (tracker-flow); the text
                           output shows the tracker itself (trello, linear...).
  --help, -h               Show this help
`

// changesTrackerArgs is the verb's parsed request.
type changesTrackerArgs struct {
	root            string
	checkpoint      string
	checkpointSet   bool
	link            string
	linkSet         bool
	url             string
	urlSet          bool
	state           string
	stateSet        bool
	providerJSON    string
	providerJSONSet bool
	skip            bool
	decide          string
	decideSet       bool
	close           bool
	mergedSHA       string
	mergedSHASet    bool
	abandon         bool
	reason          string
	reasonSet       bool
	branch          string
	branchSet       bool
	base            string
	baseSet         bool
	coverage        bool
	compact         bool
	dryRun          bool
	observePR       bool
	asJSON          bool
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
		case arg == "--state":
			next, stop := value(i, "--state")
			if stop {
				return request, 2, true
			}
			i++
			request.stateSet, request.state = true, next
		case strings.HasPrefix(arg, "--state="):
			request.stateSet, request.state = true, strings.TrimPrefix(arg, "--state=")
		case arg == "--provider-json":
			next, stop := value(i, "--provider-json")
			if stop {
				return request, 2, true
			}
			i++
			request.providerJSONSet, request.providerJSON = true, next
		case strings.HasPrefix(arg, "--provider-json="):
			request.providerJSONSet, request.providerJSON = true, strings.TrimPrefix(arg, "--provider-json=")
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
		case arg == "--merged-sha":
			next, stop := value(i, "--merged-sha")
			if stop {
				return request, 2, true
			}
			i++
			request.mergedSHASet, request.mergedSHA = true, next
		case strings.HasPrefix(arg, "--merged-sha="):
			request.mergedSHASet, request.mergedSHA = true, strings.TrimPrefix(arg, "--merged-sha=")
		case arg == "--abandon":
			if !claim("--abandon") {
				return request, 2, true
			}
			request.abandon = true
		case arg == "--reason":
			next, stop := value(i, "--reason")
			if stop {
				return request, 2, true
			}
			i++
			request.reasonSet, request.reason = true, next
		case strings.HasPrefix(arg, "--reason="):
			request.reasonSet, request.reason = true, strings.TrimPrefix(arg, "--reason=")
		case arg == "--branch":
			next, stop := value(i, "--branch")
			if stop {
				return request, 2, true
			}
			i++
			request.branchSet, request.branch = true, next
		case strings.HasPrefix(arg, "--branch="):
			request.branchSet, request.branch = true, strings.TrimPrefix(arg, "--branch=")
		case arg == "--base":
			next, stop := value(i, "--base")
			if stop {
				return request, 2, true
			}
			i++
			request.baseSet, request.base = true, next
		case strings.HasPrefix(arg, "--base="):
			request.baseSet, request.base = true, strings.TrimPrefix(arg, "--base=")
		case arg == "--coverage":
			if !claim("--coverage") {
				return request, 2, true
			}
			request.coverage = true
		case arg == "--compact":
			if !claim("--compact") {
				return request, 2, true
			}
			request.compact = true
		case arg == "--dry-run":
			request.dryRun = true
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
	if request.stateSet && strings.TrimSpace(request.state) == "" {
		return usageError("ERROR: --state requires a non-empty value")
	}
	if request.stateSet && !request.linkSet {
		return usageError("ERROR: --state belongs to --link")
	}
	if request.providerJSONSet && !request.linkSet {
		return usageError("ERROR: --provider-json belongs to --link")
	}
	if request.providerJSONSet {
		trimmed := strings.TrimSpace(request.providerJSON)
		var obj map[string]any
		if trimmed == "" || trimmed == "null" || json.Unmarshal([]byte(trimmed), &obj) != nil || obj == nil {
			return usageError("ERROR: --provider-json must be a valid JSON object")
		}
		request.providerJSON = trimmed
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
	if request.branchSet && !request.close && !request.abandon {
		return usageError("ERROR: --branch belongs to --close or --abandon")
	}
	if request.mergedSHASet && strings.TrimSpace(request.mergedSHA) == "" {
		return usageError("ERROR: --merged-sha requires a non-empty value")
	}
	if request.mergedSHASet && !request.close {
		return usageError("ERROR: --merged-sha belongs to --close")
	}
	if request.baseSet && strings.TrimSpace(request.base) == "" {
		return usageError("ERROR: --base requires a non-empty value")
	}
	if request.baseSet && !request.close {
		return usageError("ERROR: --base belongs to --close")
	}
	if request.reasonSet && strings.TrimSpace(request.reason) == "" {
		return usageError("ERROR: --reason requires a non-empty value")
	}
	if request.reasonSet && !request.abandon {
		return usageError("ERROR: --reason belongs to --abandon")
	}
	if request.abandon && !request.reasonSet {
		return usageError("ERROR: --abandon requires --reason <text>")
	}
	if request.coverage && request.checkpointSet {
		return usageError("ERROR: --coverage cannot be combined with --checkpoint")
	}
	if request.dryRun && !request.compact {
		return usageError("ERROR: --dry-run belongs to --compact")
	}
	if request.compact && request.checkpointSet {
		return usageError("ERROR: --compact cannot be combined with --checkpoint")
	}
	if request.observePR && (request.checkpointSet || request.asJSON) {
		return usageError("ERROR: --observe-pr cannot be combined with --checkpoint or --json")
	}
	return request, 0, false
}

// changesTrackerReport is the verb's answer, in its one human and machine shape.
type changesTrackerReport struct {
	// Provider is the bound recipe's id, the value --json has always carried. Tracker is
	// the service behind it ("trello", "linear"...), what the human lines show.
	Provider    string                        `json:"provider,omitempty"`
	Tracker     string                        `json:"-"`
	Mode        string                        `json:"mode,omitempty"`
	Item        string                        `json:"item,omitempty"`
	URL         string                        `json:"url,omitempty"`
	Decision    string                        `json:"decision,omitempty"`
	Reason      string                        `json:"reason,omitempty"`
	Recorded    string                        `json:"recorded,omitempty"`
	Replaced    string                        `json:"replaced,omitempty"`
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
	if request.linkSet || request.skip || request.decideSet || request.close || request.abandon || request.compact || request.observePR {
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
		if !trackerGateIsIntegration(root) && !trackerGateWorkstream(root) {
			trackerGateGrade(home, "pr-review", root, "", strings.NewReader(""), stdout, stderr)
		}
		return 0
	}
	// --coverage is the read-only reconciliation over the whole store and every
	// local branch; it runs from any checkout, including the integration branch.
	if request.coverage {
		return runChangesTrackerCoverage(request, root, stdout, stderr)
	}
	// --compact archives closed rows and closed targets to monthly archive files.
	if request.compact {
		return runChangesTrackerCompact(request, root, stdout, stderr)
	}
	// --close requires merge evidence before retiring a lifecycle row and its targets.
	if request.close {
		return runChangesTrackerClose(request, root, stdout, stderr)
	}
	// --abandon closes an orphaned/discarded row explicitly with an auditable reason.
	if request.abandon {
		return runChangesTrackerAbandon(request, root, stdout, stderr)
	}
	// The declared integration branch owes the ledger nothing (ledger-unbound L7): the
	// gate grades it allow at every checkpoint, so an answer is refused there rather than
	// silently dropped, and a row bound there would never close, because cleanup never
	// removes that branch.
	if integration := project.IntegrationBranch(root); integration != "" && integration == project.Branch(root) {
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
	action, payload := "", map[string]any(nil)
	switch {
	case request.linkSet:
		action = "link"
		payload = map[string]any{
			"kind":        ledger.WriteBind,
			"item_id":     request.link,
			"url":         request.url,
			"native_type": trackerItemNoun(root, provider),
		}
		if tp := trackerItemProvider(root, provider); tp != "" {
			payload["tracker_provider"] = tp
		}
		if request.stateSet {
			payload["state"] = strings.TrimSpace(request.state)
		}
		if request.providerJSONSet {
			payload["provider"] = json.RawMessage(request.providerJSON)
		}
	case request.skip:
		action = "skip"
		payload = map[string]any{"kind": ledger.DecisionOptOut, "choice": "continue"}
	case request.decideSet:
		action = "decide"
		payload = map[string]any{"kind": ledger.DecisionAdjudicate, "choice": request.decide}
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
			Provider: provider, Tracker: trackerItemProvider(root, provider),
			Mode: trackerGateResolvedMode(home, root), Decision: ledger.DecisionDormant,
		})
	}
	var verdict trackerGateVerdict
	if err := json.Unmarshal([]byte(out), &verdict); err != nil || verdict.Decision == "" {
		fmt.Fprintf(stderr, "changes tracker: the ledger returned no verdict\n")
		return 2
	}
	report := changesTrackerReport{
		Provider: provider, Tracker: trackerItemProvider(root, provider), Mode: verdict.Mode,
		Decision: verdict.Decision, Reason: verdict.Reason, Recorded: action,
	}
	if verdict.Item != nil {
		report.Item, report.URL = verdict.Item.ItemID, verdict.Item.URL
		// The row says where its item lives. The project may have changed provider since,
		// so a linked row that does not name one shows its recipe, never a guess.
		if verdict.Item.TrackerProvider != "" || verdict.Item.ItemID != "" {
			report.Tracker = trackerGateOr(verdict.Item.TrackerProvider, verdict.Item.ProviderID)
		}
	}
	if verdict.Write != nil {
		report.Replaced = verdict.Write.Replaced
		if request.skip && !verdict.Write.Applied {
			report.Recorded = "nothing"
		}
	}
	if request.linkSet {
		changesTrackerWarnDelivery(root, request.link, stderr)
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

// changesTrackerWarnDelivery says when the branch's delivery record names another item
// than the one just linked. The record is evidence somebody wrote, so it is not rewritten.
func changesTrackerWarnDelivery(root, item string, stderr io.Writer) {
	branch := project.Branch(root)
	record, ok, err := showDelivery(root, branch)
	item = strings.TrimSpace(item)
	if err != nil || !ok || record.TrackerItemID == "" || record.TrackerItemID == item {
		return
	}
	fmt.Fprintf(stderr, "changes tracker: warning: the delivery record of %s still names %s; update it with "+
		"`ai-specs delivery record --root %s --branch %s --tracker-item %s`\n", branch, record.TrackerItemID,
		trackerGateQuote(root), trackerGateQuote(branch), trackerGateQuote(item))
}

// resolveChangesTrackerCloseTarget validates the target branch, integration-branch
// exclusion, git common dir, and active tracker binding for --close and --abandon.
func resolveChangesTrackerCloseTarget(request changesTrackerArgs, action, root string, stderr io.Writer) (target, commonDir string, ok bool) {
	target = request.branch
	if target == "" {
		target = project.Branch(root)
	}
	if target == "" || target != strings.TrimSpace(target) {
		fmt.Fprintf(stderr, "changes tracker: invalid branch name; refusing %s\n", action)
		return "", "", false
	}
	if _, valid := coverageGit(root, "check-ref-format", "--branch", target); !valid {
		fmt.Fprintf(stderr, "changes tracker: invalid branch name; refusing %s\n", action)
		return "", "", false
	}
	if integration := project.IntegrationBranch(root); integration != "" && target == integration {
		fmt.Fprintf(stderr, "changes tracker: refusing to --%s on the integration branch %s: it owes the tracker "+
			"ledger nothing, and a row there never closes because cleanup never removes that branch; "+
			"close the change worktree's row with --branch instead\n", action, integration)
		return "", "", false
	}
	ident := ledger.DeriveIdentity(ledger.IdentityOptions{Dir: root})
	if ident.CommonDir == "" {
		fmt.Fprintf(stderr, "changes tracker: no git common dir at '%s'\n", root)
		return "", "", false
	}
	if !ledger.ReadBinding(ledger.WitnessPath(ident.CommonDir)).Active() {
		fmt.Fprintf(stderr, "changes tracker: --%s requires an active tracker binding\n", action)
		return "", "", false
	}
	return target, ident.CommonDir, true
}

// runChangesTrackerClose closes the open lifecycle row (and targets) for one target branch.
// It unifies on runner's merge-proof pipeline (local ancestry, patch-id, squash, tree
// equivalence, delivery record, VCS probe) and supports stale rows via delivery.merged_sha
// or explicit --merged-sha <sha>.
func runChangesTrackerClose(request changesTrackerArgs, root string, stdout, stderr io.Writer) int {
	target, commonDir, ok := resolveChangesTrackerCloseTarget(request, "close", root, stderr)
	if !ok {
		return 2
	}
	loc := ledger.LedgerAt(commonDir)
	file, _, err := loc.Load()
	if err != nil {
		fmt.Fprintf(stderr, "changes tracker: close failed: %s\n", err)
		return 2
	}
	integration := project.IntegrationBranch(root)
	delivRec, hasDelivery, dErr := ledger.ReadDelivery(loc, target)
	if request.baseSet {
		integration = strings.TrimSpace(request.base)
	} else if dErr == nil && hasDelivery && strings.TrimSpace(delivRec.BaseBranch) != "" {
		integration = strings.TrimSpace(delivRec.BaseBranch)
	} else if override, hasOverride := file.Worktree.TargetFor(commonDir, target); hasOverride {
		integration = override.Target
	}
	_, live := coverageGit(root, "show-ref", "--verify", "--quiet", "refs/heads/"+target)
	if !live && !request.mergedSHASet && len(file.Worktree.OpenItemsForBranch(commonDir, target)) == 0 {
		return printChangesTrackerCloseReport(request.asJSON, stdout, stderr, "nothing", target)
	}
	if integration == "" {
		fmt.Fprintln(stderr, "changes tracker: cannot verify the integration branch; refusing close")
		return 2
	}

	proofChoice, proofNote := "", ""
	switch {
	case request.mergedSHASet:
		resolved, valid := coverageGit(root, "rev-parse", "--verify", "--quiet", request.mergedSHA+"^{commit}")
		if !valid {
			fmt.Fprintf(stderr, "changes tracker: --merged-sha %q is not a valid commit; refusing close\n", request.mergedSHA)
			return 2
		}
		resolved = strings.TrimSpace(resolved)
		if !runner.ProveCommitInBase(root, resolved, integration).Merged {
			fmt.Fprintf(stderr, "changes tracker: --merged-sha %s is not an ancestor of %s; refusing close\n", resolved, integration)
			return 2
		}
		if live {
			tip, tipOK := coverageGit(root, "rev-parse", "--verify", "--quiet", "refs/heads/"+target)
			if tipOK {
				tip = strings.TrimSpace(tip)
				if dErr == nil && hasDelivery && delivRec.ApprovedHeadSHA != "" && delivRec.ApprovedHeadSHA != tip {
					fmt.Fprintf(stderr, "changes tracker: branch %s tip %s diverged from delivery approved_head_sha %s; refusing close to protect reused branch\n",
						target, tip, delivRec.ApprovedHeadSHA)
					return 2
				}
			}
		}
		proofChoice, proofNote = "merged-sha", "merged_sha="+resolved
	case !live:
		if dErr == nil && hasDelivery && delivRec.MergedSHA != "" && runner.ProveCommitInBase(root, delivRec.MergedSHA, integration).Merged {
			proofChoice, proofNote = "delivery", "merged_sha="+delivRec.MergedSHA
		} else {
			qRoot, qBranch := trackerGateQuote(root), trackerGateQuote(target)
			fmt.Fprintf(stderr, "changes tracker: branch is not proven merged; refusing close\n"+
				"  if merged, run: ai-specs changes tracker --root %s --branch %s --close --merged-sha <sha>\n"+
				"  if abandoned, run: ai-specs changes tracker --root %s --branch %s --abandon --reason '<motivo>'\n",
				qRoot, qBranch, qRoot, qBranch)
			return 2
		}
	default:
		tip, tipOK := coverageGit(root, "rev-parse", "--verify", "--quiet", "refs/heads/"+target)
		if !tipOK {
			fmt.Fprintln(stderr, "changes tracker: branch is not proven merged; refusing close")
			return 2
		}
		if !runner.ProveBranchMerged(root, target, strings.TrimSpace(tip), integration).Merged {
			fmt.Fprintln(stderr, "changes tracker: branch is not proven merged; refusing close")
			return 2
		}
	}

	outcome, reports, err := ledger.CloseBranchItemWithProof(loc, commonDir,
		target, ledger.CheckpointArchiveClose, proofChoice, proofNote, time.Now())
	reports.Note(stderr, "changes tracker")
	if err != nil {
		fmt.Fprintf(stderr, "changes tracker: close failed: %s\n", err)
		return 2
	}
	recorded := "nothing"
	if outcome.Applied {
		recorded = "close"
	}
	return printChangesTrackerCloseReport(request.asJSON, stdout, stderr, recorded, target)
}

// runChangesTrackerAbandon explicitly closes an orphaned or discarded open row (and its
// targets) with an auditable reason, without claiming a merge.
func runChangesTrackerAbandon(request changesTrackerArgs, root string, stdout, stderr io.Writer) int {
	target, commonDir, ok := resolveChangesTrackerCloseTarget(request, "abandon", root, stderr)
	if !ok {
		return 2
	}
	outcome, reports, err := ledger.AbandonBranchItem(ledger.LedgerAt(commonDir), commonDir,
		target, ledger.CheckpointArchiveClose, request.reason, time.Now())
	reports.Note(stderr, "changes tracker")
	if err != nil {
		fmt.Fprintf(stderr, "changes tracker: abandon failed: %s\n", err)
		return 2
	}
	recorded := "nothing"
	if outcome.Applied {
		recorded = "abandon"
	}
	return printChangesTrackerCloseReport(request.asJSON, stdout, stderr, recorded, target)
}

// runChangesTrackerCompact moves closed rows and closed targets into monthly archive
// files under <git-common-dir>/ai-specs/ledger/archive/YYYY-MM.json.
func runChangesTrackerCompact(request changesTrackerArgs, root string, stdout, stderr io.Writer) int {
	ident := ledger.DeriveIdentity(ledger.IdentityOptions{Dir: root})
	if ident.CommonDir == "" {
		fmt.Fprintf(stderr, "changes tracker: no git common dir at '%s'\n", root)
		return 2
	}
	report, storeReport, err := ledger.Compact(ledger.LedgerAt(ident.CommonDir), request.dryRun, time.Now())
	storeReport.Note(stderr, "changes tracker")
	if err != nil {
		fmt.Fprintf(stderr, "changes tracker: compact failed: %s\n", err)
		return 2
	}
	if request.asJSON {
		encoded, err := json.Marshal(report)
		if err != nil {
			fmt.Fprintf(stderr, "changes tracker: cannot encode the report: %s\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s\n", encoded)
		return 0
	}
	if report.DryRun {
		fmt.Fprintf(stdout, "compact (dry-run): would move worktree=%d tracker=%d targets=%d (keep worktree=%d tracker=%d targets=%d, bytes %d -> %d)\n",
			report.WorktreeMoved, report.TrackerMoved, report.TargetsMoved,
			report.WorktreeKept, report.TrackerKept, report.TargetsKept,
			report.BytesBefore, report.BytesAfter)
		return 0
	}
	if report.WorktreeMoved == 0 && report.TrackerMoved == 0 && report.TargetsMoved == 0 {
		fmt.Fprintf(stdout, "compact: nothing to archive (worktree=%d tracker=%d targets=%d, bytes=%d)\n",
			report.WorktreeKept, report.TrackerKept, report.TargetsKept, report.BytesAfter)
		return 0
	}
	fmt.Fprintf(stdout, "compact: moved worktree=%d tracker=%d targets=%d (keep worktree=%d tracker=%d targets=%d, bytes %d -> %d, archives=%d)\n",
		report.WorktreeMoved, report.TrackerMoved, report.TargetsMoved,
		report.WorktreeKept, report.TrackerKept, report.TargetsKept,
		report.BytesBefore, report.BytesAfter, len(report.ArchivesWritten))
	if report.OverCeiling {
		fmt.Fprintln(stdout, "warning: ledger still exceeds advisory ceiling after compaction")
	}
	return 0
}

func printChangesTrackerCloseReport(asJSON bool, stdout, stderr io.Writer, recorded, target string) int {
	report := changesTrackerReport{Recorded: recorded, Branch: target}
	if asJSON {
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
	tracker := trackerGateOr(report.Tracker, trackerGateOr(report.Provider, "none"))
	fmt.Fprintf(stdout, "provider: %s\n", tracker)
	// tracker-flow is the catalog's recipe: only another one is worth a line.
	if report.Provider != "" && report.Provider != "tracker-flow" && report.Provider != tracker {
		fmt.Fprintf(stdout, "recipe: %s\n", report.Provider)
	}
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
	if report.Replaced != "" {
		fmt.Fprintf(stdout, "replaced: %s replaced by %s\n", report.Replaced, report.Item)
	}
	if len(report.Decisions) > 0 {
		fmt.Fprintf(stdout, "decisions: %s\n", strings.Join(report.Decisions, ", "))
	}
	if report.Recommended != nil {
		fmt.Fprintf(stdout, "recommended: %s — %s\n", report.Recommended.Choice, report.Recommended.Why)
	}
	return 0
}
