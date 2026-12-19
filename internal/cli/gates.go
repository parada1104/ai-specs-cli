package cli

// Native `ai-specs gates premerge <slug> --root <planning-root>` (GO-20 U2e,
// unit U-B): the port of lib/_internal/premerge_guardian.py's main(). The verb
// validates tier minima, staged verification evidence and canonical/delta spec
// promotion parity; the checks themselves live in internal/gates. The guardian
// is read-only and never writes canonical specs or tracker state.
//
// The root dispatcher has NO `premerge` verb: the verb is reachable only
// through the `gates` family, and the root help announces the family alone.

import (
	"fmt"
	"io"
	"strings"

	"ai-specs.dev/ai-specs/internal/gates"
	"ai-specs.dev/ai-specs/internal/planbuild"
)

// gatesUsage is the family's own usage, printed on stdout for --help/-h/help and
// on stderr after the bare `gates` (same shape as the specs/skills families).
const gatesUsage = `Usage: ai-specs gates <subcommand> [args]
Subcommands:
  premerge <slug> --root <planning-root> [--tier none|light|standard] [--change <name>] [--base <ref>]
                             Check the archived artifacts and staged evidence
                             (--tier is openspec-only)
Run 'ai-specs gates premerge --help' for full options.
`

const gatesPremergeUsage = `Usage: ai-specs gates premerge <slug> --root <planning-root> [--tier none|light|standard] [--stage pre-merge|pre-archive] [--change <name>] [--base <ref>]

In ` + "odd" + ` mode the change comes from the current branch (the change folder under
odd/changes/ or the plan file odd/tasks/<change>.md that pairs it): <slug> is
accepted and ignored, the promotion parity of the change's deltas and the
objective refutations are graded, and no tier, tier minimum or OpenSpec archive
is involved. The ODD plan is never read. The verdict is 'premerge-guardian: OK'
(or 'OK (change <change>)' when a name was supplied). The mode is resolved from
the project manifest, exactly as the pre-tool-use gate resolves it.

In openspec mode, check the pre-merge archive/artifact gates for one change: the
plan grammar, staged verification evidence, and canonical spec promotion parity
whenever the change carries a delta.
Read-only: nothing is written, and canonical specs are never composed.

Arguments:
  <slug>              Change slug under openspec/changes/ (odd mode: the change
                      under odd/changes/). Optional when --change is given or
                      the branch resolves the change.

Options:
  --root <path>       Resolved planning root (never the process cwd; a subrepo
                      request passes the proven superproject root). Required.
  --change <name>     Explicit change override, for CI and detached HEAD. A
                      positional <slug> wins over it. Without either, the change
                      is the folder paired by the branch, or the only active one.
  --base <ref>        Ref the branch is diffed against by the objective
                      refutations (R-a, R-b, R-c) of a change. Default: the
                      project's [recipes.vcs-flow.config] base_branch, tried
                      as origin/<base>, <base>, then main or master. CI passes
                      the pull request's base sha here.
  --tier <tier>       openspec only (odd mode refuses it: no tier is derived).
                      Coherence assertion, never a choice: the tier is derived
                      from the artifacts (none without a plan, light with a plan
                      alone, standard with a plan and a delta) and a value that
                      contradicts them blocks. The former full tier was removed:
                      declaring it blocks with a migration message pointing at
                      standard.
  --stage <stage>     Enforcement stage: pre-merge or pre-archive. pre-archive
                      is an openspec stage; odd mode archives with 'changes
                      archive' and grades it with pre-merge
                      (default: pre-merge)
  --help, -h          Show this help
`

// runGatesDispatch is the family remainder: help on stdout, usage on stderr for
// the bare verb, and the unknown-subcommand pair.
func runGatesDispatch(args []string, stdout, stderr io.Writer) int {
	subcmd := ""
	if len(args) > 0 {
		subcmd = args[0]
	}
	switch subcmd {
	case "--help", "-h", "help":
		fmt.Fprint(stdout, gatesUsage)
		return 0
	case "":
		fmt.Fprint(stderr, gatesUsage)
		return 2
	default:
		fmt.Fprintf(stderr, "ai-specs gates: unknown subcommand '%s'\n", subcmd)
		fmt.Fprintln(stderr, "Run 'ai-specs gates --help' for usage.")
		return 2
	}
}

// runGatesPremerge is the verb's own argument contract (slug, --root, --tier,
// --stage) and the Python main()'s reporting.
func runGatesPremerge(args []string, stdout, stderr io.Writer) int {
	return runGatesPremergeOpts(args, stdout, stderr, gates.PremergeOptions{})
}

// runGatesPremergeOpts is runGatesPremerge with the in-process options of the
// guardian. `changes finish` uses it to grade before the archive commit, where no
// verify receipt can bind HEAD yet; no CLI flag reaches the option.
func runGatesPremergeOpts(args []string, stdout, stderr io.Writer, opts gates.PremergeOptions) int {
	slug := ""
	positional := false
	override := ""
	changeFlag := false
	root := ""
	var tier *string
	stage := "pre-merge"
	var baseValue *string
	usageError := func(message string) int {
		fmt.Fprintln(stderr, message)
		fmt.Fprintln(stderr, "Run 'ai-specs gates premerge --help' for usage.")
		return 2
	}
	choiceError := func(flag, value string, choices ...string) int {
		return usageError(fmt.Sprintf("ERROR: invalid %s value: %s (expected %s)",
			flag, value, strings.Join(choices, "|")))
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			fmt.Fprint(stdout, gatesPremergeUsage)
			return 0
		case arg == "--root":
			if i+1 >= len(args) {
				return usageError("ERROR: --root requires a value")
			}
			i++
			root = args[i]
		case strings.HasPrefix(arg, "--root="):
			root = strings.TrimPrefix(arg, "--root=")
		case arg == "--tier":
			if i+1 >= len(args) {
				return usageError("ERROR: --tier requires a value")
			}
			i++
			value := args[i]
			tier = &value
		case strings.HasPrefix(arg, "--tier="):
			value := strings.TrimPrefix(arg, "--tier=")
			tier = &value
		case arg == "--stage":
			if i+1 >= len(args) {
				return usageError("ERROR: --stage requires a value")
			}
			i++
			stage = args[i]
		case strings.HasPrefix(arg, "--stage="):
			stage = strings.TrimPrefix(arg, "--stage=")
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
		case arg == "--base":
			if i+1 >= len(args) {
				return usageError("ERROR: --base requires a value")
			}
			i++
			value := args[i]
			baseValue = &value
		case strings.HasPrefix(arg, "--base="):
			value := strings.TrimPrefix(arg, "--base=")
			baseValue = &value
		case strings.HasPrefix(arg, "-"):
			return usageError("ERROR: unknown flag: " + arg)
		default:
			if positional {
				return usageError("ERROR: unexpected positional argument: " + arg)
			}
			// An empty argument is an explicit value, not an omitted one (F2):
			// silently treating it as absent would grade the only active change.
			if arg == "" {
				return usageError("ERROR: empty change argument: name a change or omit the argument entirely")
			}
			positional = true
			slug = arg
		}
	}
	if changeFlag && override == "" {
		return usageError("ERROR: --change requires a non-empty value")
	}

	// D': the positional slug wins silently over --change, which is the general
	// override; with neither, the mode's change ladder resolves the change. The
	// missing-argument error stays exactly as it was when resolution fails.
	change := slug
	source := "positional"
	if change == "" && override != "" {
		change = override
		source = "override"
	}
	if change == "" && root != "" {
		if resolved, err := planbuild.ResolveChange(root, planbuild.ResolveRepo(root), planbuild.Branch(root), ""); err == nil {
			change = resolved
			source = "resolved"
		}
	}
	if change == "" {
		return usageError("ERROR: missing required argument: <slug>")
	}
	// The verdict prints, and the guardian grades, the normalized change: a
	// branch-shaped override (CI passes GITHUB_HEAD_REF) keeps its last segment.
	change = planbuild.NormalizeChange(change)
	if root == "" {
		return usageError("ERROR: missing required option: --root")
	}
	// The tier is openspec vocabulary: odd derives none, so any value is refused
	// before it is validated as a choice.
	mode := planbuild.ResolveRepo(root)
	if tier != nil && mode == planbuild.ModeOdd {
		return usageError("ERROR: --tier is openspec-only: odd mode derives no tier from the artifacts; " +
			"drop the flag (the change's spec artifacts are graded instead)")
	}
	if tier != nil && *tier != gates.TierNone && *tier != gates.TierLight &&
		*tier != gates.TierStandard && *tier != gates.TierFull {
		return choiceError("--tier", *tier, gates.TierNone, gates.TierLight, gates.TierStandard)
	}
	if stage != "pre-merge" && stage != "pre-archive" {
		return choiceError("--stage", stage, "pre-merge", "pre-archive")
	}

	// pre-archive is an openspec stage: it grades openspec/changes/<slug>/, a tree
	// odd mode does not use, and running it there blocked every odd change (T18).
	if stage == "pre-archive" && mode == planbuild.ModeOdd {
		return usageError("ERROR: --stage pre-archive is an openspec stage: odd mode archives " +
			"with 'ai-specs changes archive' and grades the result with 'gates premerge'")
	}
	// In odd mode a positional slug is accepted and ignored: the change comes from
	// the branch unless an override named one.
	if stage == "pre-merge" && mode == planbuild.ModeOdd && source == "positional" {
		change, _ = planbuild.ChangeFromBranch(planbuild.Branch(root))
	}
	// The graded change becomes a path inside the planning tree, so a name that is
	// not a single segment is a usage error, never a folder to grade (R5).
	if change != "" && !planbuild.ValidChangeName(change) {
		return usageError(fmt.Sprintf(
			"ERROR: invalid change name: %s (expected a single path segment)", change))
	}

	// T8b/S1: with no --base the base is the integration target recorded for this
	// worktree, so an epic's branches are graded against the epic. An explicit --base
	// always wins, and a branch with no record keeps the project's default.
	if baseValue == nil {
		if recorded, ok := gatesTarget(root); ok {
			baseValue = &recorded
		}
	}

	var result gates.Result
	switch {
	case stage == "pre-archive":
		result = gates.CheckPrearchive(root, change, tier, baseValue)
	case mode == planbuild.ModeOdd:
		result = gates.CheckPremergeOddWith(root, change, baseValue, opts)
	default:
		result = gates.CheckPremergeWith(root, change, tier, baseValue, opts)
	}

	// The merge checkpoint's posture (T8b.3, carried from T8 L7): R3-R5 advise by
	// default, and a project that declares require = ["merge"] gets them as blockers with
	// the refusal exit. A workstream or an unpaired branch is graded by neither, which is
	// what MergeFactsFor and MergeRefutations already answer.
	posture := gates.LoadPosture(root)
	mergeFacts := gates.WriteFactsFor(root, mode, change, "", baseValue)
	mergeSize := gates.MergeFactsFor(root, mergeFacts)
	if opts.SkipVerifyReceipt {
		mergeSize.Verification = nil // R5 grades the same receipt, so the skip covers it too
	}
	refutations := mergeFacts.MergeRefutations(mergeSize, posture.Thresholds)
	var required []string
	if posture.Requires(gates.CheckpointMerge) {
		for _, refutation := range refutations {
			required = append(required, refutation.String())
		}
	}
	// The merge notes (an unmeasurable size, a plan gap) are said on both paths, so a
	// rule that could not grade is never invisible at the gate.
	postureNote := func() {
		for _, text := range append(append([]string{}, posture.Notes...), mergeFacts.MergeNotes(mergeSize)...) {
			fmt.Fprintf(stderr, "premerge-guardian: NOTE: %s\n", text)
		}
	}
	// A refutation that could not be applied is said out loud, never silently
	// skipped, and never turned into a blocker: the verdict alone decides the exit.
	note := func() {
		for _, text := range result.Notes {
			fmt.Fprintf(stderr, "premerge-guardian: NOTE: %s\n", text)
		}
	}
	if result.OK && len(required) == 0 {
		// Odd derives no tier, so its verdict names none; openspec keeps its tier.
		var verdict string
		switch {
		case mode == planbuild.ModeOdd && source == "positional":
			verdict = ""
		case mode == planbuild.ModeOdd:
			verdict = fmt.Sprintf(" (change %s)", change)
		case source == "positional":
			verdict = fmt.Sprintf(" (%s)", result.Tier)
		default:
			verdict = fmt.Sprintf(" (%s, change %s)", result.Tier, change)
		}
		fmt.Fprintf(stdout, "premerge-guardian: OK%s\n", verdict)
		note()
		postureNote()
		// Under the default posture the merge-time rules only advise: they are said out
		// loud and never change the verdict or its exit.
		for _, refutation := range refutations {
			fmt.Fprintf(stderr, "premerge-guardian: NOTE: %s\n", refutation.String())
		}
		return 0
	}
	fmt.Fprintln(stderr, "premerge-guardian: BLOCKED")
	for _, blocker := range result.Blockers {
		fmt.Fprintf(stderr, "  - %s\n", blocker)
	}
	for _, blocker := range required {
		fmt.Fprintf(stderr, "  - %s\n", blocker)
	}
	note()
	postureNote()
	if !result.OK {
		return 1
	}
	// The project required this checkpoint, so the merge-time rules refuse the merge.
	return 2
}
