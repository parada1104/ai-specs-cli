package cli

// `ai-specs delivery record|show` (ROB-6 S2, C3): the delivery/PR record of a branch,
// kept in the checkout's ledger file. `record` upserts the fields it is given; `show`
// prints the record. Every rejected argument exits 2 before the ledger is touched.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"ai-specs.dev/ai-specs/internal/deliveryledger"
	"ai-specs.dev/ai-specs/internal/planledger"
	"ai-specs.dev/ai-specs/internal/project"
	"ai-specs.dev/worktree-gate/ledger"
	"ai-specs.dev/worktree-gate/runner"
	"ai-specs.dev/worktree-gate/shared"
)

const deliveryUsage = `Usage: ai-specs delivery <subcommand> [args]
Subcommands:
  record --root <repo-root> --branch <branch> [--pr-url <url>] [--provider github|gitlab|bitbucket]
         [--base <branch>] [--approved-sha <sha>] [--merged-sha <sha>] [--tracker-item <id>]
                             Record the delivery/PR evidence of one branch (only the given fields
                             change, but a new PR or approved commit clears merged_sha)
  show --root <repo-root> --branch <branch> [--json]
                             Print the delivery/PR record of one branch
  sync --root <repo-root> [--branch <branch>] [--provider github|gitlab|bitbucket] [--json]
                             Query gh/glab (read-only) and record PR/MR metadata in state.json
Run 'ai-specs delivery record --help' for full options.
Run 'ai-specs delivery show --help' for full options.
Run 'ai-specs delivery sync --help' for full options.
`

const deliveryRecordUsage = `Usage: ai-specs delivery record --root <repo-root> --branch <branch> [--pr-url <url>]
       [--provider github|gitlab|bitbucket] [--base <branch>] [--approved-sha <sha>] [--merged-sha <sha>]
       [--tracker-item <id>]

Upsert the delivery/PR record of one branch in the checkout's ledger file. Only the
options you give change; the rest of the record and the other ledger sections stay as
they are, and updated_at is refreshed. One exception: a new --pr-url or --approved-sha
clears merged_sha, because the recorded merge says nothing about the new one; the command
says so, and you record it again with --merged-sha. When --tracker-item is omitted and
the branch has a single open tracker item in state.json, its item_id is linked
automatically.

--approved-sha is the head the pull request was approved at; --merged-sha is the commit
that landed the branch in the base. Cleanup removes a branch only when merged_sha is in
the base and approved-sha is the branch tip being removed. Both take a full commit id:
40 or 64 hexadecimal characters.

Options:
  --root <path>          Resolved repository root. Required.
  --branch <branch>      The branch the record is keyed by. Required.
  --pr-url <url>         The pull request's URL. A new value clears merged_sha.
  --provider <name>      github, gitlab or bitbucket.
  --base <branch>        The branch the pull request merges into.
  --approved-sha <sha>   Full commit id the pull request was approved at. A new value
                         clears merged_sha.
  --merged-sha <sha>     Full commit id that landed the branch in the base.
  --tracker-item <id>    Tracker item id linked to this delivery.
  --help, -h             Show this help

Every rejected argument exits 2 and leaves the ledger unchanged.
`

const deliveryShowUsage = `Usage: ai-specs delivery show --root <repo-root> --branch <branch> [--json]

Print the delivery/PR record of one branch as key: value lines, or as one JSON object
with --json. Exits 1 with a message when the branch has no record.

Options:
  --root <path>       Resolved repository root. Required.
  --branch <branch>   The branch whose record to print. Required.
  --json              Print one JSON object with the record's keys.
  --help, -h          Show this help
`

const deliverySyncUsage = `Usage: ai-specs delivery sync --root <repo-root> [--branch <branch>] [--provider github|gitlab|bitbucket] [--json]

Query the configured VCS CLI (gh or glab) read-only and upsert pr_url,
provider, base_branch, approved_head_sha, merged_sha, and tracker_item_id into
state.json -> .delivery. Bitbucket has no CLI: nothing is queried and the
'delivery record' command to run is printed. Exits 1 when nothing was recorded.

Options:
  --root <path>       Resolved repository root. Required.
  --branch <branch>   Branch to inspect (defaults to the current branch).
  --provider <name>   github, gitlab, or bitbucket (auto-detected if omitted).
  --json              Print the recorded delivery object as JSON.
  --help, -h          Show this help
`

// deliveryValueFlags are the options each verb takes a value for.
var deliveryRecordFlags = map[string]bool{"root": true, "branch": true, "pr-url": true,
	"provider": true, "base": true, "approved-sha": true, "merged-sha": true, "tracker-item": true}

var deliveryShowFlags = map[string]bool{"root": true, "branch": true}

var deliverySyncFlags = map[string]bool{"root": true, "branch": true, "provider": true}

// deliveryRequest is one parsed invocation: the options it supplied, by name.
type deliveryRequest struct {
	set    map[string]string
	asJSON bool
}

// deliveryUsageError prints a usage error and the verb's pointer to its help.
func deliveryUsageError(verb, message string, stderr io.Writer) (deliveryRequest, int, bool) {
	fmt.Fprintln(stderr, message)
	fmt.Fprintf(stderr, "Run 'ai-specs delivery %s --help' for usage.\n", verb)
	return deliveryRequest{}, 2, true
}

// parseDeliveryRequest is the verb's argument contract. It returns the request, the exit
// status to stop at, and whether it stopped there.
func parseDeliveryRequest(verb string, args []string, valueFlags map[string]bool, jsonOK bool, stdout, stderr io.Writer) (deliveryRequest, int, bool) {
	req := deliveryRequest{set: map[string]string{}}
	usage := deliveryRecordUsage
	switch verb {
	case "show":
		usage = deliveryShowUsage
	case "sync":
		usage = deliverySyncUsage
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			fmt.Fprint(stdout, usage)
			return req, 0, true
		case arg == "--json" && jsonOK:
			req.asJSON = true
		case strings.HasPrefix(arg, "--"):
			name, value, inline := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
			if !valueFlags[name] {
				return deliveryUsageError(verb, "ERROR: unknown flag: "+arg, stderr)
			}
			if !inline {
				if i+1 >= len(args) || optionShaped(args[i+1]) {
					return deliveryUsageError(verb, "ERROR: --"+name+" requires a value", stderr)
				}
				i++
				value = args[i]
			}
			// An empty value is a supplied value, never an omitted one.
			if value == "" {
				return deliveryUsageError(verb, "ERROR: --"+name+" requires a non-empty value", stderr)
			}
			req.set[name] = value
		case strings.HasPrefix(arg, "-"):
			return deliveryUsageError(verb, "ERROR: unknown flag: "+arg, stderr)
		default:
			return deliveryUsageError(verb, "ERROR: unexpected positional argument: "+arg, stderr)
		}
	}
	if req.set["root"] == "" {
		return deliveryUsageError(verb, "ERROR: missing required option: --root", stderr)
	}
	if verb != "sync" && req.set["branch"] == "" {
		return deliveryUsageError(verb, "ERROR: missing required option: --branch", stderr)
	}
	return req, 0, false
}

// runDeliveryDispatch is the family remainder: usage for help and the bare verb, and an
// unknown subcommand is an error.
func runDeliveryDispatch(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, deliveryUsage)
		return 2
	}
	switch args[0] {
	case "--help", "-h", "help":
		fmt.Fprint(stdout, deliveryUsage)
		return 0
	}
	fmt.Fprintf(stderr, "ERROR: unknown delivery subcommand: %s\n", args[0])
	fmt.Fprint(stderr, deliveryUsage)
	return 2
}

// deliveryValue renders an unset field as `none`, never as an empty line.
func deliveryValue(value string) string {
	if value == "" {
		return "none"
	}
	return value
}

// runDeliveryRecord upserts the given fields of one branch's record.
func runDeliveryRecord(args []string, stdout, stderr io.Writer) int {
	req, status, stop := parseDeliveryRequest("record", args, deliveryRecordFlags, false, stdout, stderr)
	if stop {
		return status
	}
	update := ledger.DeliveryUpdate{
		PRURL: req.set["pr-url"], Provider: req.set["provider"], BaseBranch: req.set["base"],
		ApprovedHeadSHA: req.set["approved-sha"], MergedSHA: req.set["merged-sha"],
		TrackerItemID: req.set["tracker-item"],
	}
	hint := "Run 'ai-specs delivery record --help' for usage."
	if update == (ledger.DeliveryUpdate{}) {
		fmt.Fprintln(stderr, "ERROR: delivery record needs at least one of --pr-url, --provider, --base, --approved-sha, --merged-sha, --tracker-item")
		fmt.Fprintln(stderr, hint)
		return 2
	}
	if update.Provider != "" && !containsProvider(update.Provider) {
		fmt.Fprintf(stderr, "ERROR: --provider must be one of %s\n%s\n", strings.Join(deliveryledger.Providers, ", "), hint)
		return 2
	}
	for _, check := range []struct{ flag, sha string }{{"approved-sha", update.ApprovedHeadSHA}, {"merged-sha", update.MergedSHA}} {
		if check.sha != "" && !ledger.ValidDeliverySHA(check.sha) {
			fmt.Fprintf(stderr, "ERROR: --%s must be a full commit SHA: 40 or 64 hex characters\n%s\n", check.flag, hint)
			return 2
		}
	}
	if refusal := shared.EnclosingLedgerRefusal("delivery record", req.set["root"]); refusal != "" {
		fmt.Fprintln(stderr, refusal)
		return 2
	}
	branch := req.set["branch"]
	record, err := recordDelivery(req.set["root"], branch, update, time.Now())
	switch {
	case errors.Is(err, errNoCheckout):
		fmt.Fprintf(stderr, "delivery record: cannot name this checkout: --root %s is not a Git repository or a worktree of one\n", req.set["root"])
		return 1
	case err != nil:
		fmt.Fprintf(stderr, "delivery record: cannot write the ledger %s: %s\n", deliveryStorePath(req.set["root"]), err)
		return 1
	}
	fmt.Fprintf(stdout, "delivery: recorded %s\n", record.Branch)
	noteClearedMerge("delivery record", record, update, stderr)
	return 0
}

// noteClearedMerge says that this write dropped the recorded merge, and why.
func noteClearedMerge(verb string, record ledger.DeliveryRecord, update ledger.DeliveryUpdate, stderr io.Writer) {
	if record.ClearedMergedSHA == "" {
		return
	}
	fmt.Fprintf(stderr, "%s: merged_sha cleared (it was %s): the pull request or the approved commit changed; "+
		"record it again with --merged-sha\n", verb, record.ClearedMergedSHA)
}

// containsProvider reports whether name is in the closed provider vocabulary.
func containsProvider(name string) bool {
	for _, provider := range deliveryledger.Providers {
		if name == provider {
			return true
		}
	}
	return false
}

// runDeliveryShow prints one branch's record, as lines or as one JSON object.
func runDeliveryShow(args []string, stdout, stderr io.Writer) int {
	req, status, stop := parseDeliveryRequest("show", args, deliveryShowFlags, true, stdout, stderr)
	if stop {
		return status
	}
	branch := req.set["branch"]
	record, ok, err := showDelivery(req.set["root"], branch)
	switch {
	case errors.Is(err, errNoCheckout):
		fmt.Fprintf(stderr, "delivery show: cannot name this checkout: --root %s is not a Git repository or a worktree of one\n", req.set["root"])
		return 1
	case err != nil:
		fmt.Fprintf(stderr, "delivery show: cannot read the ledger %s: %s\n", deliveryStorePath(req.set["root"]), err)
		return 1
	case !ok:
		fmt.Fprintf(stderr, "delivery show: no delivery record for branch %s\n", branch)
		return 1
	}
	if req.asJSON {
		encoded, err := json.Marshal(record)
		if err != nil {
			fmt.Fprintf(stderr, "delivery show: cannot encode the record: %s\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s\n", encoded)
		return 0
	}
	printDeliveryRecord(stdout, record)
	return 0
}

func printDeliveryRecord(stdout io.Writer, record ledger.DeliveryRecord) {
	fmt.Fprintf(stdout, "branch: %s\npr_url: %s\nprovider: %s\nbase_branch: %s\napproved_head_sha: %s\nmerged_sha: %s\n",
		record.Branch, deliveryValue(record.PRURL), deliveryValue(record.Provider), deliveryValue(record.BaseBranch),
		deliveryValue(record.ApprovedHeadSHA), deliveryValue(record.MergedSHA))
	if record.TrackerItemID != "" {
		fmt.Fprintf(stdout, "tracker_item_id: %s\n", record.TrackerItemID)
	}
	fmt.Fprintf(stdout, "updated_at: %s\n", deliveryValue(record.UpdatedAt))
}

// runDeliverySync queries gh/glab read-only and upserts the branch's delivery record.
func runDeliverySync(args []string, stdout, stderr io.Writer) int {
	req, status, stop := parseDeliveryRequest("sync", args, deliverySyncFlags, true, stdout, stderr)
	if stop {
		return status
	}
	hint := "Run 'ai-specs delivery sync --help' for usage."
	if p := req.set["provider"]; p != "" && !containsProvider(p) {
		fmt.Fprintf(stderr, "ERROR: --provider must be one of %s\n%s\n", strings.Join(deliveryledger.Providers, ", "), hint)
		return 2
	}
	root := req.set["root"]
	if refusal := shared.EnclosingLedgerRefusal("delivery sync", root); refusal != "" {
		fmt.Fprintln(stderr, refusal)
		return 2
	}
	branch := req.set["branch"]
	if branch == "" {
		branch = strings.TrimSpace(project.Branch(root))
	}
	if branch == "" {
		fmt.Fprintf(stderr, "delivery sync: cannot determine current branch for --root %s\n", root)
		return 1
	}
	probed, ok := runner.InspectDelivery(root, req.set["provider"], branch)
	if !ok {
		provider := runner.DetectVCSProvider(root, req.set["provider"])
		fmt.Fprintf(stderr, "delivery sync: %s\n", deliveryNotQueried(root, provider, branch))
		return 1
	}
	update := ledger.DeliveryUpdate{
		PRURL:      probed.PRURL,
		Provider:   probed.Provider,
		BaseBranch: probed.BaseBranch,
	}
	if ledger.ValidDeliverySHA(probed.ApprovedHeadSHA) {
		update.ApprovedHeadSHA = probed.ApprovedHeadSHA
	}
	if ledger.ValidDeliverySHA(probed.MergedSHA) {
		update.MergedSHA = probed.MergedSHA
	}
	if update == (ledger.DeliveryUpdate{}) {
		fmt.Fprintf(stderr, "delivery sync: no usable delivery fields returned for branch %s\n", branch)
		return 1
	}
	record, err := recordDelivery(root, branch, update, time.Now())
	switch {
	case errors.Is(err, errNoCheckout):
		fmt.Fprintf(stderr, "delivery sync: cannot name this checkout: --root %s is not a Git repository or a worktree of one\n", root)
		return 1
	case err != nil:
		fmt.Fprintf(stderr, "delivery sync: cannot write the ledger %s: %s\n", deliveryStorePath(root), err)
		return 1
	}
	noteClearedMerge("delivery sync", record, update, stderr)
	if req.asJSON {
		encoded, err := json.Marshal(record)
		if err != nil {
			fmt.Fprintf(stderr, "delivery sync: cannot encode the record: %s\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s\n", encoded)
		return 0
	}
	printDeliveryRecord(stdout, record)
	return 0
}

// deliveryNotQueried names why sync recorded nothing and the next step.
func deliveryNotQueried(root, provider, branch string) string {
	cli, problem := runner.CheckHost(root, provider)
	switch problem {
	case runner.HostNoCLI:
		return fmt.Sprintf("%s is not installed, so nothing was queried. Run `ai-specs deps install`, then `%s auth login`, then rerun this command.", cli, cli)
	case runner.HostNoLogin:
		return fmt.Sprintf("%s is installed but has no working login (`%s auth status` failed). Run `%s auth login`, then rerun this command.", cli, cli, cli)
	case runner.HostNoCLIAPI:
		return fmt.Sprintf("Bitbucket has no CLI, so nothing was queried. Read the pull request for branch %s with the bitbucket MCP, then run:\n"+
			"  ai-specs delivery record --root %s --branch %s --provider bitbucket --pr-url <url> --base <branch> --approved-sha <PR source commit> [--merged-sha <merge commit>]\n"+
			"Commit ids must be full 40-character ids.", branch, root, branch)
	}
	noun := "pull request"
	if provider == "gitlab" {
		noun = "merge request"
	}
	return fmt.Sprintf("%s returned no %s for branch %s. Open one, then rerun this command.", cli, noun, branch)
}

// errNoCheckout means --root names no Git repository or worktree, so no ledger exists.
var errNoCheckout = errors.New("delivery: cannot name this checkout")

// deliveryHandle is the checkout's ledger file in the read form: naming the ledger never
// mints the checkout's creation token. The boolean is false when root names no checkout.
func deliveryHandle(root string) (ledger.StoreLocation, bool) {
	ident := ledger.PlanIdentityReadAt(root, nil)
	if ident.CommonDir == "" {
		return ledger.StoreLocation{}, false
	}
	return ledger.LedgerAt(ident.CommonDir).WithPlanSource(planledger.File(root), ident), true
}

// deliveryStorePath names the ledger file for messages; empty when root names no checkout.
func deliveryStorePath(root string) string {
	ident := ledger.PlanIdentityReadAt(root, nil)
	if ident.CommonDir == "" {
		return ""
	}
	return ledger.StorePath(ident.CommonDir)
}

// recordDelivery upserts the given fields of one branch's record in the checkout's ledger.
func recordDelivery(root, branch string, update ledger.DeliveryUpdate, now time.Time) (ledger.DeliveryRecord, error) {
	loc, ok := deliveryHandle(root)
	if !ok {
		return ledger.DeliveryRecord{}, errNoCheckout
	}
	return ledger.RecordDelivery(loc, branch, update, now)
}

// showDelivery answers one branch's record; the boolean is false when none exists.
func showDelivery(root, branch string) (ledger.DeliveryRecord, bool, error) {
	loc, ok := deliveryHandle(root)
	if !ok {
		return ledger.DeliveryRecord{}, false, errNoCheckout
	}
	return ledger.ReadDelivery(loc, branch)
}
