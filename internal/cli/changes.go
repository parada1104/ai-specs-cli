package cli

// Native `ai-specs changes archive [<change>] --root <planning-root>
// [--date YYYY-MM-DD]` (plan-build-openspec-odd-align I5/P4, S10): the
// mechanical archive step both pre-merge guardians require. It refuses while the
// promotion is pending, refuses when the change already has an archive, and
// moves the change folder with a single os.Rename. In odd mode the plan stays at
// odd/tasks/<change>.md; in openspec it lives inside the change folder and moves
// with it.
//
// The `changes start --none` declaration is gone (change-ledger-v2 T10/S9: it
// shipped inert for one version): the tier is inferred from the artifacts, and a
// worktree that is not a change is classified by `changes workstream`.
//
// The root dispatcher has NO `archive` verb: the verb is reachable only through
// the `changes` family, and the root help announces the family alone.

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"ai-specs.dev/ai-specs/internal/gates"
	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/ai-specs/internal/planledger"
	"ai-specs.dev/ai-specs/internal/specs"
)

// changesUsage is the family's own usage, printed on stdout for --help/-h/help
// and on stderr after the bare `changes` (same shape as the specs/gates
// families).
const changesUsage = `Usage: ai-specs changes <subcommand> [args]
Subcommands:
  archive [<change>] --root <planning-root> [--date YYYY-MM-DD] [--change <name>]
                             Move the change folder into the dated archive
  finish [<change>] --root <planning-root> [--date YYYY-MM-DD]
                             Promote, verify and archive one change, then grade the branch (pre-PR)
  prepush --root <repo-root> [--strict] [--json]
                             Report what the branch still owes before a push (advisory)
  workstream --root <repo-root> [--reason <text>] [--end] [--json]
                             Report whether this worktree is a change, or declare it a workstream
  status --root <repo-root> [--json] [--explain] [--ledger worktree|plan|tracker]
                             Report the phase, what this worktree owes and what comes next (read-only)
  next --root <repo-root> [--json]
                             Print the one next step, its checkpoint and its posture
  target --root <repo-root> [--set <branch> [--reason <text>]]
                             Record, or override, the branch this worktree integrates into
  tracker --root <repo-root> [--checkpoint <name>]
          [--link <id> [--url <url>] [--state <state>] [--provider-json <json>]]
          [--skip] [--decide <choice>] [--close [--branch <name>] [--base <branch>] [--merged-sha <sha>]]
          [--abandon [--branch <name>] --reason <text>]
          [--coverage | --observe-pr] [--json]
                             Record the tracker answer once, or report the checkpoint
Run 'ai-specs changes archive --help' for full options.
Run 'ai-specs changes finish --help' for full options.
Run 'ai-specs changes prepush --help' for full options.
Run 'ai-specs changes workstream --help' for full options.
Run 'ai-specs changes status --help' for full options.
Run 'ai-specs changes next --help' for full options.
Run 'ai-specs changes target --help' for full options.
Run 'ai-specs changes tracker --help' for full options.
`

const changesArchiveUsage = `Usage: ai-specs changes archive [<change>] --root <planning-root> [--date YYYY-MM-DD] [--change <name>]

Move a change folder to <mode>/changes/archive/<date>-<change> with a single
os.Rename. The change resolves through the same ladder the pre-merge guardian
uses: the positional argument wins, then --change, then the branch pairing, then
the only active change. In odd mode only odd/changes/<change>/ moves and the plan
stays at odd/tasks/<change>.md; in openspec the plan lives inside the change
folder and moves with it.

The verb refuses while the promotion is pending (run 'ai-specs specs promote'
first), refuses when a dated archive for the change already exists, refuses a
destination that resolves through a symlink or outside the repository. In odd
mode the archive is a manifest: archived.md records the slug, the date, every
promoted domain with the requirement names it touched, and the promotion commit,
and the change's specs/ tree is retired after it is recorded (git keeps the
bytes); every other file in the change folder is retired too, one notice each,
so the archive holds only archived.md. OpenSpec mode still moves the whole
folder, because its tier derivation reads the archived plan and delta. A change
with no delta folder is still
archived: the dated folder is created holding a two-line archived.md marker
(change name, ISO date), and the original plan stays where it is.

Arguments:
  <change>            Change override; wins over --change and the branch pairing
                      An empty <change> is a usage error, never "omitted".

Options:
  --root <path>       Resolved planning root (never the process cwd). Required.
  --date <date>       Archive date prefix, a real ISO calendar date
                      (YYYY-MM-DD). Defaults to today in UTC.
  --change <name>     Explicit change override, for CI and detached HEAD. A
                      value containing '/' keeps its last path segment, so
                      GITHUB_HEAD_REF can be passed as is.
  --help, -h          Show this help
`

// changesWorkstreamUsage is the verb's own usage.
const changesWorkstreamUsage = `Usage: ai-specs changes workstream --root <repo-root> [--reason <text>] [--end] [--json]

Report whether this worktree is a change or a workstream, or record the explicit
decision for the worktree the facts cannot separate.

A worktree is a change when it diverges from the integration base on a product
path — committed or not yet committed — or when it carries an artifact that names
a change (a plan or a delta). Otherwise it is a workstream: an audit, an
exploration, a spike, a review. A workstream owes no plan, no tier, no tracker
item and no archive, and no refutation whose evidence is a change's artifact.

The classification is read from the same facts the write gate reads, so the two
can never disagree about what this worktree is.

Options:
  --root <path>       Resolved repository root. Required.
  --reason <text>     Declare this worktree a workstream, recording the decision in
                      the plan section of the CLI's ledger. Refused when the worktree
                      carries a plan or a delta: that is a change (S16). A text
                      starting with '-' needs the --reason=<text> form.
  --end               Close a standing declaration; the worktree returns to the
                      facts. Refused when no declaration is open.
  --json              Print one JSON object with the classification and the facts.
  --help, -h          Show this help
`

// optionShaped reports a token that is an option rather than a value, so a
// misplaced separator (`--reason --end`) is never read as the reason it names.
func optionShaped(arg string) bool { return strings.HasPrefix(arg, "-") && arg != "-" }

// changesWorkstreamArgs is the verb's parsed request.
type changesWorkstreamArgs struct {
	root      string
	reason    string
	reasonSet bool
	end       bool
	asJSON    bool
}

// parseChangesWorkstream is the verb's argument contract: the request, the exit
// status to stop at, and whether it stopped there.
func parseChangesWorkstream(args []string, stdout, stderr io.Writer) (changesWorkstreamArgs, int, bool) {
	request := changesWorkstreamArgs{}
	usageError := func(message string) (changesWorkstreamArgs, int, bool) {
		fmt.Fprintln(stderr, message)
		fmt.Fprintln(stderr, "Run 'ai-specs changes workstream --help' for usage.")
		return request, 2, true
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			fmt.Fprint(stdout, changesWorkstreamUsage)
			return request, 0, true
		case arg == "--root":
			if i+1 >= len(args) || optionShaped(args[i+1]) {
				return usageError("ERROR: --root requires a value")
			}
			i++
			request.root = args[i]
		case strings.HasPrefix(arg, "--root="):
			request.root = strings.TrimPrefix(arg, "--root=")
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
		case arg == "--end":
			request.end = true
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
	// record a decision nobody wrote.
	if request.reasonSet && request.reason == "" {
		return usageError("ERROR: --reason requires a non-empty value")
	}
	if request.reasonSet && request.end {
		return usageError("ERROR: --reason and --end are opposite decisions: pass one of them")
	}
	return request, 0, false
}

// runChangesWorkstream reports the two classifications of the worktree, or records
// the append-only decision for the case the facts cannot separate (T3, S16).
func runChangesWorkstream(args []string, stdout, stderr io.Writer) int {
	request, status, stop := parseChangesWorkstream(args, stdout, stderr)
	if stop {
		return status
	}
	root := request.root

	mode := planbuild.ResolveRepo(root)
	branch := planbuild.Branch(root)
	// The pairing is the one the write gate uses, so both read the same change.
	change, _ := planbuild.ChangeFromBranch(branch)
	collect := func() gates.WriteFacts { return gates.WriteFactsFor(root, mode, change, "") }
	facts := collect()

	// The declaration is read once, with its report: what reaching the plan section had to
	// do — a predecessor absorbed, one that could not be read, a copy that could not be
	// kept — is said out loud instead of being kept to the ledger. When a write follows, its
	// own report is the one printed: the read's report would say the same thing twice (T6b
	// note a).
	ledgerWhere := planledger.Store(root)
	if ledgerWhere == "" {
		ledgerWhere = "a repository Git cannot name"
	}
	writes := request.end || request.reasonSet
	declaration, readErr := planledger.Read(root)
	if readErr != nil {
		fmt.Fprintf(stderr, "changes workstream: cannot read the plan ledger in %s: %s\n",
			ledgerWhere, readErr)
	} else if !writes {
		declaration.Report.Note(stderr, "changes workstream")
	}

	if request.end || request.reasonSet {
		if request.end {
			if readErr != nil {
				return 1
			}
			if !declaration.Declared {
				fmt.Fprintf(stderr, "changes workstream: no workstream declaration is open for %s; "+
					"nothing to end\n", workstreamBranch(branch))
				return 1
			}
		}
		if request.reasonSet {
			if refusal := workstreamRefusal(facts, change); refusal != "" {
				fmt.Fprint(stderr, refusal)
				return 1
			}
		}
		event := planledger.EventWorkstream
		if request.end {
			event = planledger.EventWorkstreamEnd
		}
		saveReport, err := planledger.Append(root, planledger.Event{
			Event: event, At: time.Now().UTC().Format(time.RFC3339), Reason: request.reason,
		})
		saveReport.Note(stderr, "changes workstream")
		if err != nil {
			fmt.Fprintf(stderr, "changes workstream: cannot record the decision in %s: %s\n",
				ledgerWhere, err)
			return 1
		}
		facts = collect()
		if !request.asJSON && !request.end {
			fmt.Fprintf(stdout, "changes workstream: declared %s a workstream — recorded in %s "+
				"(reason: %s). Nothing is owed until 'changes workstream --end'.\n",
				workstreamBranch(branch), ledgerWhere, request.reason)
		}
		if !request.asJSON && request.end {
			fmt.Fprintf(stdout, "changes workstream: ended the declaration for %s — the worktree returns "+
				"to the facts.\n", workstreamBranch(branch))
		}
	}

	// A product_exclude the predicate could not read changes the classification, so it
	// is named the way 'changes status' names it, once, from the facts reported (T11.3).
	for _, note := range facts.Scope.Notes {
		fmt.Fprintf(stderr, "changes workstream: note: %s\n", note)
	}
	view := workstreamViewOf(facts, branch, ledgerWhere)
	if request.asJSON {
		encoded, err := json.Marshal(view)
		if err != nil {
			fmt.Fprintf(stderr, "changes workstream: cannot encode the report: %s\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s\n", encoded)
		return 0
	}
	fmt.Fprint(stdout, workstreamLine(view))
	return 0
}

// workstreamView is the verb's report: the classification and every fact it read.
// A workstream is reported from the same collection the gate grades, so a
// '--json' consumer sees exactly what the gate saw.
type workstreamView struct {
	Classification string   `json:"classification"`
	Mode           string   `json:"mode"`
	Branch         string   `json:"branch,omitempty"`
	Change         string   `json:"change,omitempty"`
	Base           string   `json:"base,omitempty"`
	Plan           string   `json:"plan,omitempty"`
	Delta          bool     `json:"delta"`
	Declared       bool     `json:"declared"`
	Reason         string   `json:"reason,omitempty"`
	Divergence     []string `json:"divergence"`
	Note           string   `json:"note,omitempty"`
	Ledger         string   `json:"ledger"`
}

func workstreamViewOf(facts gates.WriteFacts, branch, ledgerPath string) workstreamView {
	view := workstreamView{
		Classification: "change",
		Mode:           facts.Mode,
		Branch:         branch,
		Change:         facts.Change,
		Base:           facts.Base,
		Delta:          facts.HasDelta,
		Declared:       facts.Declared,
		Reason:         facts.DeclaredReason,
		Divergence:     workstreamDivergence(facts),
		Note:           workstreamNote(facts),
		Ledger:         ledgerPath,
	}
	if facts.HasPlan {
		view.Plan = facts.PlanPath
	}
	if facts.Workstream {
		view.Classification = "workstream"
	}
	return view
}

// workstreamDivergence is the product-path divergence actually observed: the diff
// against the base plus the untracked files, deduplicated. The product predicate is
// the one the gate reads, so the report and the gate cannot disagree.
func workstreamDivergence(facts gates.WriteFacts) []string {
	paths := append([]string(nil), facts.Untracked...)
	for _, entry := range facts.Diff {
		if facts.Scope.Path(entry.Path) {
			paths = append(paths, entry.Path)
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}

// workstreamNote names the fact the collection could not read, so a worktree that
// stayed graded for want of an answer is never reported as if it had none.
func workstreamNote(facts gates.WriteFacts) string {
	switch {
	case facts.Base == "" && facts.Unborn:
		return "the branch has no commit yet, so there is no diff to read and the worktree stays graded"
	case facts.Base == "":
		return "no base ref resolves in this root, so no diff could be graded and the worktree stays graded"
	case !facts.DiffKnown:
		return fmt.Sprintf("git could not answer the diff against %s, so the worktree stays graded", facts.Base)
	}
	return ""
}

// workstreamLine is the one human line of the report.
func workstreamLine(view workstreamView) string {
	switch {
	case view.Classification == "workstream" && view.Declared:
		return fmt.Sprintf("changes workstream: workstream — declared (%q): this worktree owes no plan, no "+
			"tier, no item and no archive until 'changes workstream --end'.\n", view.Reason)
	case view.Classification == "workstream":
		return "changes workstream: workstream — no plan, no delta and no product-path divergence: this " +
			"worktree owes no plan, no tier, no item and no archive (S16). Product paths changing here make " +
			"it a change.\n"
	case view.Plan != "":
		return fmt.Sprintf("changes workstream: change — the worktree carries a plan at %s.\n", view.Plan)
	case view.Delta:
		return "changes workstream: change — the worktree carries a delta, which is a change's artifact.\n"
	case len(view.Divergence) > 0:
		return fmt.Sprintf("changes workstream: change — product paths diverge from %s%s.\n",
			view.Base, workstreamPaths(view.Divergence))
	case view.Note != "":
		return fmt.Sprintf("changes workstream: change — %s.\n", view.Note)
	}
	return "changes workstream: change — HEAD is detached, so no branch pairs this worktree and every " +
		"write stays graded.\n"
}

// workstreamPaths names the observed paths, bounded so one large branch cannot
// print a page of them.
func workstreamPaths(paths []string) string {
	const shown = 5
	if len(paths) <= shown {
		return " (" + strings.Join(paths, ", ") + ")"
	}
	return fmt.Sprintf(" (%s +%d more)", strings.Join(paths[:shown], ", "), len(paths)-shown)
}

// workstreamRefusal is the reason a declaration is refused, "" when it is not:
// a plan or a delta is a change, and a worktree with no branch cannot be keyed.
func workstreamRefusal(facts gates.WriteFacts, change string) string {
	switch {
	case facts.HasPlan:
		return fmt.Sprintf("changes workstream: refusing to declare a workstream: the worktree carries a "+
			"plan at %s — a worktree with a plan or a delta is a change, and the declaration never waives its "+
			"tier, its refutations or its archive (S16).\n", facts.PlanPath)
	case facts.HasDelta:
		return fmt.Sprintf("changes workstream: refusing to declare a workstream: the worktree carries a "+
			"delta at %s — a worktree with a plan or a delta is a change, and the declaration never waives "+
			"its tier, its refutations or its archive (S16).\n", facts.DeltaPath)
	case change == "":
		return "changes workstream: refusing to declare a workstream: HEAD is detached, so no branch " +
			"pairs this worktree and no declaration can key it; every write stays graded until the worktree " +
			"is on a branch (S16).\n"
	}
	return ""
}

// workstreamBranch names the branch in the verb's own messages.
func workstreamBranch(branch string) string {
	if branch == "" {
		return "HEAD"
	}
	return branch
}

// runChangesDispatch is the family remainder: help on stdout, usage on stderr
// for the bare verb, and the unknown-subcommand pair.
func runChangesDispatch(args []string, stdout, stderr io.Writer) int {
	subcmd := ""
	if len(args) > 0 {
		subcmd = args[0]
	}
	switch subcmd {
	case "--help", "-h", "help":
		fmt.Fprint(stdout, changesUsage)
		return 0
	case "":
		fmt.Fprint(stderr, changesUsage)
		return 2
	default:
		fmt.Fprintf(stderr, "ai-specs changes: unknown subcommand '%s'\n", subcmd)
		fmt.Fprintln(stderr, "Run 'ai-specs changes --help' for usage.")
		return 2
	}
}

// runChangesArchive is the verb's own argument contract and its reporting.
func runChangesArchive(args []string, stdout, stderr io.Writer) int {
	change := ""
	positional := false
	override := ""
	changeFlag := false
	root := ""
	date := ""
	dateSet := false
	usageError := func(message string) int {
		fmt.Fprintln(stderr, message)
		fmt.Fprintln(stderr, "Run 'ai-specs changes archive --help' for usage.")
		return 2
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			fmt.Fprint(stdout, changesArchiveUsage)
			return 0
		case arg == "--root":
			if i+1 >= len(args) {
				return usageError("ERROR: --root requires a value")
			}
			i++
			root = args[i]
		case strings.HasPrefix(arg, "--root="):
			root = strings.TrimPrefix(arg, "--root=")
		case arg == "--date":
			if i+1 >= len(args) {
				return usageError("ERROR: --date requires a value")
			}
			dateSet = true
			i++
			date = args[i]
		case strings.HasPrefix(arg, "--date="):
			dateSet = true
			date = strings.TrimPrefix(arg, "--date=")
		case arg == "--change":
			if i+1 >= len(args) {
				return usageError("ERROR: --change requires a value")
			}
			changeFlag = true
			i++
			override = args[i]
		case strings.HasPrefix(arg, "--change="):
			changeFlag = true
			override = strings.TrimPrefix(arg, "--change=")
		case strings.HasPrefix(arg, "-"):
			return usageError("ERROR: unknown flag: " + arg)
		default:
			if positional {
				return usageError("ERROR: unexpected positional argument: " + arg)
			}
			// An empty argument is an explicit value, not an omitted one (F2):
			// silently treating it as absent would archive the only active change.
			if arg == "" {
				return usageError("ERROR: empty change argument: name a change or omit the argument entirely")
			}
			positional = true
			change = arg
		}
	}
	if changeFlag && override == "" {
		return usageError("ERROR: --change requires a non-empty value")
	}

	if root == "" {
		return usageError("ERROR: missing required option: --root")
	}
	// A supplied empty date is a usage error, never "omitted" (C2): defaulting
	// it would archive to today instead of rejecting the value.
	if dateSet && date == "" {
		return usageError("ERROR: --date requires a non-empty value")
	}
	if date == "" {
		date = time.Now().UTC().Format("2006-01-02")
	}
	if !archiveDateRe.MatchString(date) {
		return usageError(fmt.Sprintf("ERROR: invalid --date value: %s (expected YYYY-MM-DD)", date))
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return usageError(fmt.Sprintf("ERROR: invalid --date value: %s (expected YYYY-MM-DD)", date))
	}

	mode := planbuild.ResolveRepo(root)
	// The positional change wins over --change, the general override.
	if change == "" {
		change = override
	}
	resolved, err := planbuild.ResolveChange(root, mode, planbuild.Branch(root), change)
	if err != nil {
		fmt.Fprintf(stderr, "changes archive: %s\n", err)
		return 1
	}
	change = resolved
	if !planbuild.ValidChangeName(change) {
		return usageError(fmt.Sprintf("ERROR: invalid change name: %s (expected a single path segment)", change))
	}

	archiveBase := planbuild.ArchiveBase(root, mode)
	dst := filepath.Join(archiveBase, date+"-"+change)
	// The archive write is contained (F1): a symlinked archive tree, or a
	// destination outside the repository, is refused before anything moves.
	if !specs.PathContained(root, dst) {
		fmt.Fprintf(stderr, "changes archive: refusing to archive %s: %s resolves through a symlink "+
			"or outside the repository; make it a real directory of this repository and retry\n",
			change, repoRelative(root, archiveBase))
		return 1
	}

	src := planbuild.ChangeFolder(root, mode, change)
	// A symlink at the change path is not the change: os.Stat would call it
	// active and os.Rename would move the link (C1).
	if info, linkErr := os.Lstat(src); linkErr == nil && info.Mode()&os.ModeSymlink != 0 {
		fmt.Fprintf(stderr, "changes archive: refusing to archive %s: %s is a symlink, not a change directory; "+
			"replace it with the real directory and retry\n", change, repoRelative(root, src))
		return 1
	}
	isActive := false
	if info, statErr := os.Stat(src); statErr == nil && info.IsDir() {
		isActive = true
	}
	if isActive {
		if blockers := specs.CheckFolderParityForMode(root, src, mode); len(blockers) > 0 {
			fmt.Fprintln(stderr, "changes archive: BLOCKED")
			for _, blocker := range blockers {
				fmt.Fprintf(stderr, "  - %s\n", blocker)
			}
			return 1
		}
	}
	if existing, found := datedArchiveFor(archiveBase, change); found {
		fmt.Fprintf(stderr, "changes archive: an archive for '%s' already exists at %s; "+
			"refusing to create a second one\n", change, existing)
		if isActive {
			fix := nextFixName(archiveBase, change)
			fmt.Fprintf(stderr, "To add a fix, rename %s to %s and run 'ai-specs changes finish %s --root .'\n",
				repoRelative(root, src), repoRelative(root, planbuild.ChangeFolder(root, mode, fix)), fix)
		}
		return 1
	}

	// A delta-less change is still archived (F3): the dated folder holds an
	// archived.md marker naming the change and its date.
	plan := planbuild.TasksPath(root, mode, change)
	if !isActive {
		if !planbuild.PlanIsValidForMode(root, mode, change) {
			fmt.Fprintf(stderr, "changes archive: %s has no change folder under %s and no plan at %s; "+
				"nothing to archive\n", change, planbuild.ChangesBase(root, mode),
				repoRelative(root, plan))
			return 1
		}
		if err := os.MkdirAll(dst, 0o755); err != nil {
			fmt.Fprintf(stderr, "changes archive: cannot create %s: %s\n", dst, err)
			return 1
		}
		marker := "# archived: " + change + "\ndate: " + date + "\n"
		if err := writeArchiveMarker(dst, marker); err != nil {
			fmt.Fprintf(stderr, "changes archive: cannot write %s: %s\n",
				filepath.Join(dst, "archived.md"), err)
			return 1
		}
		fmt.Fprintf(stdout, "changes archive: archived the plan of %s at %s (no delta folder)\n", change, dst)
		return 0
	}

	if err := os.MkdirAll(archiveBase, 0o755); err != nil {
		fmt.Fprintf(stderr, "changes archive: cannot create %s: %s\n", archiveBase, err)
		return 1
	}
	// In odd mode the archive is a manifest: the promoted delta is recorded, not
	// copied, so the delta bytes stay in git history and the archive stops
	// answering for a rule nobody maintains any more. OpenSpec keeps the folder
	// whole because its tier derivation reads the archived plan and delta.
	var manifest planbuild.ArchiveManifest
	manifestMode := mode == planbuild.ModeOdd && hasDeltaFolder(src)
	if manifestMode {
		built, blockers := specs.ArchiveManifestFor(root, src, mode, change, date)
		if len(blockers) > 0 {
			fmt.Fprintln(stderr, "changes archive: BLOCKED")
			for _, blocker := range blockers {
				fmt.Fprintf(stderr, "  - %s\n", blocker)
			}
			return 1
		}
		manifest = built
	}

	if err := os.Rename(src, dst); err != nil {
		fmt.Fprintf(stderr, "changes archive: cannot move %s to %s: %s\n", src, dst, err)
		return 1
	}
	if manifestMode {
		if err := planbuild.WriteArchiveManifest(dst, manifest); err != nil {
			fmt.Fprintf(stderr, "changes archive: cannot write %s: %s\n",
				filepath.Join(dst, planbuild.ArchiveManifestName), err)
			return 1
		}
		deltaDir := filepath.Join(dst, "specs")
		if !specs.PathContained(root, deltaDir) {
			fmt.Fprintf(stderr, "changes archive: refusing to retire %s: it resolves through a "+
				"symlink or outside the repository\n", repoRelative(root, deltaDir))
			return 1
		}
		if err := os.RemoveAll(deltaDir); err != nil {
			fmt.Fprintf(stderr, "changes archive: cannot retire %s: %s\n",
				repoRelative(root, deltaDir), err)
			return 1
		}
		// The manifest is the whole archive (S2): it is already on disk, so
		// retiring every other entry loses nothing git does not keep.
		if err := retireArchiveLeftovers(root, dst, stdout); err != nil {
			fmt.Fprintf(stderr, "changes archive: %s\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "changes archive: moved %s to %s\n", src, dst)
		fmt.Fprintf(stdout, "changes archive: recorded the promoted delta of %d domain(s) in %s and "+
			"retired the copied specs/ tree\n", len(manifest.Domains),
			repoRelative(root, filepath.Join(dst, planbuild.ArchiveManifestName)))
		return 0
	}
	// A folder that held only notes renames into an archive the guardian rejects
	// as empty (C1): give it the same marker a delta-less change gets.
	if !archiveHoldsContent(dst) {
		marker := "# archived: " + change + "\ndate: " + date + "\n"
		if err := writeArchiveMarker(dst, marker); err != nil {
			fmt.Fprintf(stderr, "changes archive: cannot write %s: %s\n",
				filepath.Join(dst, "archived.md"), err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "changes archive: moved %s to %s\n", src, dst)
	return 0
}

// retireArchiveLeftovers removes every entry in dst except the manifest, so the
// archive holds only archived.md, and reports each retired path.
func retireArchiveLeftovers(root, dst string, stdout io.Writer) error {
	leftovers, err := os.ReadDir(dst)
	if err != nil {
		return fmt.Errorf("cannot list %s: %w", repoRelative(root, dst), err)
	}
	for _, entry := range leftovers {
		if entry.Name() == planbuild.ArchiveManifestName {
			continue
		}
		leftover := filepath.Join(dst, entry.Name())
		if err := os.RemoveAll(leftover); err != nil {
			return fmt.Errorf("cannot retire %s: %w", repoRelative(root, leftover), err)
		}
		fmt.Fprintf(stdout, "changes archive: retired %s (the archive keeps only %s)\n",
			repoRelative(root, leftover), planbuild.ArchiveManifestName)
	}
	return nil
}

// hasDeltaFolder reports whether a change folder carries a specs/ delta tree.
func hasDeltaFolder(folder string) bool {
	info, err := os.Stat(filepath.Join(folder, "specs"))
	return err == nil && info.IsDir()
}

// writeArchiveMarker writes the three-line marker a folder without a plan or a
// delta carries into its archive, so the guardian never grades it as empty.
func writeArchiveMarker(folder, marker string) error {
	return os.WriteFile(filepath.Join(folder, "archived.md"), []byte(marker), 0o644)
}

// archiveHoldsContent mirrors the guardian's emptiness rule: the plan or any
// spec delta makes the archive content-provable.
func archiveHoldsContent(folder string) bool {
	if _, err := os.Stat(filepath.Join(folder, "tasks.md")); err == nil {
		return true
	}
	found := false
	_ = filepath.WalkDir(filepath.Join(folder, "specs"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// repoRelative is the repository-relative path the blockers name.
func repoRelative(root, path string) string {
	if relative, err := filepath.Rel(root, path); err == nil {
		return relative
	}
	return path
}

// archiveDateRe is the exact YYYY-MM-DD shape the dated archive demands;
// time.Parse then rejects an impossible calendar date such as 2026-02-30.
var archiveDateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

var fixSuffixRe = regexp.MustCompile(`-r\d+-fixes$`)

// nextFixName is the first <change>-rN-fixes that has no archive yet; a fix of a fix
// counts on from the original change.
func nextFixName(archiveBase, change string) string {
	change = fixSuffixRe.ReplaceAllString(change, "")
	for n := 1; ; n++ {
		name := fmt.Sprintf("%s-r%d-fixes", change, n)
		if _, found := datedArchiveFor(archiveBase, name); !found {
			return name
		}
	}
}

// datedArchiveFor reports an existing archive of the change: any
// YYYY-MM-DD-<change> folder, or the undated legacy <change> folder. It mirrors
// the ambiguity resolveArchive reports rather than overwriting.
func datedArchiveFor(archiveBase, change string) (string, bool) {
	entries, err := os.ReadDir(archiveBase)
	if err != nil {
		return "", false
	}
	dated := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-` + regexp.QuoteMeta(change) + `$`)
	for _, entry := range entries {
		name := entry.Name()
		if name == change || dated.MatchString(name) {
			if entry.IsDir() {
				return filepath.Join(archiveBase, name), true
			}
		}
	}
	return "", false
}
