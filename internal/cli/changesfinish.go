package cli

// The decoupled archive flow: the archive happens locally, before the pull
// request, so whoever merges — an agent or a person, GitHub or Bitbucket — needs
// no later step. `changes finish` is that step: it promotes, verifies and
// archives in one atomic sequence. `changes prepush` is the advisory check a
// pre-push hook runs, and it never blocks on its own.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/gates"
	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/ai-specs/internal/specs"
)

const changesFinishUsage = `Usage: ai-specs changes finish [<change>] --root <planning-root> [--date YYYY-MM-DD] [--change <name>]

Promote the change's deltas, verify the parity while the delta still exists,
archive the change and grade the branch — in that order and in one step, so the
branch is ready for its pull request with nothing left for the merge to do.

Distinct from 'changes archive', which only moves the folder: this verb refuses
to archive while a delta is unpromoted, and it reports the premerge verdict of
the branch it just prepared.

Options:
  <change>            Change override; wins over --change and the branch pairing
  --change <name>     Explicit change override, for CI and detached HEAD
  --root <path>       Resolved planning root (never the process cwd). Required
  --date YYYY-MM-DD   Archive date; defaults to today in UTC

Run 'ai-specs changes archive' to move the folder without promoting or grading.
`

const changesPrepushUsage = `Usage: ai-specs changes prepush --root <repo-root> [--strict] [--json]

Report whether the branch is ready to push: a change that is still active, or one
promoted but not archived, owes the local archive step before its pull request.

Advisory by default: it prints what is missing and exits 0, so a hook never
blocks a push the author did not ask to gate. --strict turns the finding into
exit 1 for a project that wants it.

Options:
  --root <path>   Resolved planning root (never the process cwd). Required
  --change <name> Grade this change instead of the one the branch pairs
  --strict        Exit 1 when the branch still owes the archive step
  --json          Machine-readable report

This verb is the pre-push hook's entry point, and the hook is optional: a project
that does not use ODD installs none and loses nothing. When the managed hook
invokes it, stdin carries the pushed refs and the verb also opens a local tracker
lifecycle for the checked-out feature branch when one is still owed; it never
fabricates a provider item and it records intent, not proof of publication.
`

// runChangesFinish promotes, verifies, archives and grades one change.
func runChangesFinish(args []string, stdout, stderr io.Writer) int {
	root := ""
	change := ""
	override := ""
	date := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			fmt.Fprint(stdout, changesFinishUsage)
			return 0
		case arg == "--root":
			if i+1 >= len(args) {
				return finishUsageError(stderr, "ERROR: --root requires a value")
			}
			i++
			root = args[i]
		case strings.HasPrefix(arg, "--root="):
			root = strings.TrimPrefix(arg, "--root=")
		case arg == "--date":
			if i+1 >= len(args) {
				return finishUsageError(stderr, "ERROR: --date requires a value")
			}
			i++
			date = args[i]
		case strings.HasPrefix(arg, "--date="):
			date = strings.TrimPrefix(arg, "--date=")
		case arg == "--change":
			if i+1 >= len(args) {
				return finishUsageError(stderr, "ERROR: --change requires a value")
			}
			i++
			override = args[i]
		case strings.HasPrefix(arg, "--change="):
			override = strings.TrimPrefix(arg, "--change=")
		case strings.HasPrefix(arg, "-"):
			return finishUsageError(stderr, fmt.Sprintf("ERROR: unknown flag '%s'", arg))
		default:
			if change != "" {
				return finishUsageError(stderr, "ERROR: at most one positional <change> is accepted")
			}
			change = arg
		}
	}
	if root == "" {
		return finishUsageError(stderr, "ERROR: --root is required (the resolved planning root)")
	}
	if change == "" && override != "" {
		change = override
	}
	if change != "" {
		change = planbuild.NormalizeChange(change)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintf(stderr, "changes finish: %s\n", err)
		return 1
	}
	mode := planbuild.ResolveRepo(abs)
	if change == "" {
		resolved, resolveErr := planbuild.ResolveChange(abs, mode, planbuild.Branch(abs), "")
		if resolveErr != nil {
			fmt.Fprintf(stderr, "changes finish: %s\n", resolveErr)
			return 1
		}
		change = resolved
	}
	if change == "" {
		fmt.Fprintln(stderr, "changes finish: no change to finish: pass <change>, or run it from "+
			"the change's branch")
		return 1
	}

	folder := planbuild.ChangeFolder(abs, mode, change)
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		// Already archived, or never a folder: finish is a no-op that grades.
		return finishGrade(abs, change, stdout, stderr)
	}

	// In openspec mode, validate pre-archive before promoting or archiving so a
	// failing gate leaves canonical specs and the active folder untouched.
	if mode == planbuild.ModeOpenspec {
		var baseValue *string
		if recorded, ok := gatesTarget(abs); ok {
			baseValue = &recorded
		}
		prearchive := gates.CheckPrearchive(abs, change, nil, baseValue)
		paritySkipped := make(map[string]struct{})
		if planbuild.HasDeltaDir(folder) {
			for _, b := range specs.CheckFolderParity(abs, folder) {
				paritySkipped["changes/"+change+": "+b] = struct{}{}
			}
		}
		var prearchiveBlockers []string
		for _, b := range prearchive.Blockers {
			if _, ok := paritySkipped[b]; ok {
				continue
			}
			prearchiveBlockers = append(prearchiveBlockers, b)
		}
		if len(prearchiveBlockers) > 0 {
			fmt.Fprintln(stderr, "changes finish: BLOCKED")
			for _, blocker := range prearchiveBlockers {
				fmt.Fprintf(stderr, "  - %s\n", blocker)
			}
			return 1
		}
	}

	// 1. Promote while the delta still exists: the parity evidence is only
	//    readable here, and this is what replaces a rule that would have had to
	//    read the archive later.
	if report := specs.PromoteChangeForMode(abs, change, mode, false); len(report.Blockers) > 0 {
		fmt.Fprintln(stderr, "changes finish: BLOCKED")
		for _, blocker := range report.Blockers {
			fmt.Fprintf(stderr, "  - %s\n", blocker)
		}
		return 1
	}
	// 2. Verify the parity of the delta that was just promoted.
	if blockers := specs.CheckFolderParityForMode(abs, folder, mode); len(blockers) > 0 {
		fmt.Fprintln(stderr, "changes finish: BLOCKED")
		for _, blocker := range blockers {
			fmt.Fprintf(stderr, "  - %s\n", blocker)
		}
		return 1
	}
	// 3. Archive through the one verb that owns the move.
	archiveArgs := []string{change, "--root", abs}
	if date != "" {
		archiveArgs = append(archiveArgs, "--date", date)
	}
	if code := runChangesArchive(archiveArgs, stdout, stderr); code != 0 {
		return code
	}
	// 4. Grade the branch the merge will see.
	return finishGrade(abs, change, stdout, stderr)
}

// finishGrade runs the pre-merge guardian over the branch it just prepared.
func finishGrade(root, change string, stdout, stderr io.Writer) int {
	fmt.Fprintf(stdout, "changes finish: promoting, verifying and archiving are done for %s; "+
		"the branch is ready for its pull request\n", change)
	code := runGatesPremergeOpts([]string{"--change", change, "--root", root}, stdout, stderr,
		gates.PremergeOptions{SkipVerifyReceipt: true})
	if code == 0 {
		fmt.Fprintf(stdout, "changes finish: nothing left to do at merge time — open the pull request\n")
	}
	return code
}

// finishUsageError is the verb's shared usage failure.
func finishUsageError(stderr io.Writer, message string) int {
	fmt.Fprintln(stderr, message)
	fmt.Fprintln(stderr, "Run 'ai-specs changes finish --help' for usage.")
	return 2
}

// prepushFinding is one reason the branch is not ready to push.
type prepushFinding struct {
	Change string `json:"change"`
	Folder string `json:"folder,omitempty"`
	Reason string `json:"reason"`
}

// runChangesPrepush reports what the branch still owes before its pull request.
// When the managed pre-push hook invokes it, stdin carries Git's ref updates and
// the same call observes the push for the tracker lifecycle.
func runChangesPrepush(home string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	root := ""
	changeFlag := ""
	strict := false
	asJSON := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			fmt.Fprint(stdout, changesPrepushUsage)
			return 0
		case arg == "--root":
			if i+1 >= len(args) {
				return prepushUsageError(stderr, "ERROR: --root requires a value")
			}
			i++
			root = args[i]
		case strings.HasPrefix(arg, "--root="):
			root = strings.TrimPrefix(arg, "--root=")
		case arg == "--change":
			if i+1 >= len(args) {
				return prepushUsageError(stderr, "ERROR: --change requires a value")
			}
			i++
			changeFlag = args[i]
		case strings.HasPrefix(arg, "--change="):
			changeFlag = strings.TrimPrefix(arg, "--change=")
		case arg == "--strict":
			strict = true
		case arg == "--json":
			asJSON = true
		case strings.HasPrefix(arg, "-"):
			return prepushUsageError(stderr, fmt.Sprintf("ERROR: unknown flag '%s'", arg))
		default:
			return prepushUsageError(stderr, "ERROR: changes prepush takes no positional argument")
		}
	}
	if root == "" {
		return prepushUsageError(stderr, "ERROR: --root is required (the resolved planning root)")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintf(stderr, "changes prepush: %s\n", err)
		return 1
	}
	if os.Getenv("WORKTREE_FLOW_PRE_PUSH_RUNNING") == "1" {
		prepushObserveTracker(home, abs, stdin, stderr)
	}
	mode := planbuild.ResolveRepo(abs)
	change := changeFlag
	if change == "" {
		resolved, resolveErr := planbuild.ResolveChange(abs, mode, planbuild.Branch(abs), "")
		if resolveErr != nil {
			resolved = "" // no pairing is not a finding: a workstream owes no archive
		}
		change = resolved
	}
	findings := prepushFindings(abs, mode, change)

	if asJSON {
		encoded, _ := json.MarshalIndent(findings, "", " ")
		fmt.Fprintf(stdout, "%s\n", encoded)
	} else if len(findings) == 0 {
		fmt.Fprintln(stdout, "changes prepush: ok — nothing to archive before this push")
	} else {
		for _, finding := range findings {
			fmt.Fprintf(stdout, "changes prepush: %s\n", finding.Reason)
		}
		fmt.Fprintln(stdout, "changes prepush: run 'ai-specs changes finish --root .' before opening the "+
			"pull request, so the merge owes nothing")
	}
	if strict && len(findings) > 0 {
		return 1
	}
	return 0
}

// prepushObserveTracker opens a local tracker lifecycle when the hook's stdin
// shows the checked-out branch being pushed to a branch ref. The ref lines are
// the hook's own evidence: a deletion, a tag, another branch, or a push whose
// local object is not HEAD writes nothing. A --dry-run sends the same lines, so
// this observes an intended update, never proof of publication (ledger-profunda).
func prepushObserveTracker(home, root string, stdin io.Reader, stderr io.Writer) {
	branch := planbuild.Branch(root)
	if branch == "" || stdin == nil {
		return
	}
	head, ok := coverageGit(root, "rev-parse", "--verify", "HEAD")
	if !ok {
		return
	}
	head = strings.TrimSpace(head)
	scanner := bufio.NewScanner(stdin)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 {
			continue
		}
		localRef, localOID, remoteRef := fields[0], fields[1], fields[2]
		if !strings.HasPrefix(remoteRef, "refs/heads/") || localOID != head {
			continue
		}
		if localRef != "HEAD" && localRef != "@" && localRef != "refs/heads/"+branch {
			continue
		}
		trackerGateEnsureLocalRow(home, "pr-review", root, stderr)
		return
	}
}

// prepushFindings is the predicate doctor reads too.
func prepushFindings(root, mode, change string) []prepushFinding {
	if reason := specs.PendingArchive(root, mode, change); reason != "" {
		return []prepushFinding{{Change: change, Folder: repoRelative(root,
			planbuild.ChangeFolder(root, mode, change)), Reason: reason}}
	}
	return nil
}

// prepushUsageError is the verb's shared usage failure.
func prepushUsageError(stderr io.Writer, message string) int {
	fmt.Fprintln(stderr, message)
	fmt.Fprintln(stderr, "Run 'ai-specs changes prepush --help' for usage.")
	return 2
}
