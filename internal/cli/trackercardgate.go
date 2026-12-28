package cli

// `ai-specs tracker-card-gate` — the CLI-served Tracker card gate
// (cli-served-recipes T6, S3/F2).
//
// Port of the retired catalog/recipes/trello-mcp-workflow/hooks/
// tracker-card-gate.sh (now catalog/recipes/tracker-flow; the hook is served by this verb). That shell host was only an acquisition/JSON bridge to
// the Go ledger predicate; this verb makes the same calls in process, so the
// verdicts, the reported lines, the exit codes and the advisory posture are the
// ones the recipe shipped.
//
// Two modes, selected by argv exactly as the script did:
//
//	hook mode  no --root/--checkpoint/--stage. One pre-tool-use event on stdin
//	           maps a product path write to `apply-start` and a PR/MR creation
//	           (`gh pr create`, `glab mr create`) to `pr-review`. A write on a
//	           branch with no tracker item is the `work-start` checkpoint instead:
//	           it is reported on the branch's first product write, and only once.
//	host mode  `--root <root> --checkpoint pre-merge`, or the retained `--stage
//	           pre-merge` alias, grades the lifecycle checkpoint directly.
//	           `archive-close` is NOT a host checkpoint: tracker item closure is
//	           recorded by `ai-specs worktree-cleanup` after the merge, so the old
//	           host alias is a usage error that names that replacement (T10).
//
// What is product work is the project's one predicate (project.LoadProductScope),
// not a folder list: no directory name can decide that a change owes nothing.
//
// Exit codes: 0 for every Tracker verdict — the gate is advisory and never
// blocks a source change or a lifecycle boundary — and 2 only for a host-mode
// usage error. Fail-open on missing input, a missing git work tree, or any
// parse/lookup/git error, like the shell host.
//
// The legacy gate_mode hint comes from the per-project sync snapshot
// (projectcache.RuntimeSnapshot.TrackerGateMode), never from ai-specs.toml at
// run time (S2).

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/planledger"
	"ai-specs.dev/ai-specs/internal/project"
	"ai-specs.dev/ai-specs/internal/projectcache"
	"ai-specs.dev/ai-specs/internal/tracker"
	"ai-specs.dev/worktree-gate/ledger"
	"ai-specs.dev/worktree-gate/runner"
	shared "ai-specs.dev/worktree-gate/shared"
)

const (
	// trackerGateName is the program label of every message. The verb replaced
	// the script of the same name, so the prefix is unchanged.
	trackerGateName = "tracker-card-gate"
	// trackerGateRetiredCheckpoint names the replacement for the retired
	// archive-close host alias: the ledger checkpoint stays, only this host's
	// duplicate spelling of it goes (T10).
	trackerGateRetiredCheckpoint = "tracker item closure is recorded by " +
		"`ai-specs worktree-cleanup` after the merge"
	// trackerGateNeedsItem is the generic advisory at a checkpoint that allows
	// and reports a missing provider item: both answers are recorded once by the
	// CLI verb, so the line names them instead of asking for a document.
	trackerGateNeedsItem = "%s: needs-item at %s for %s — create the tracker %s and " +
		"record it with %s, or record the decline with %s (Tracker advisory).\n"
	// trackerGateNeedsItemAsk is the ask text when no terminal is available: it
	// informs and continues, naming the two commands that record the answer once
	// (S6).
	trackerGateNeedsItemAsk = "%s: needs-item at %s for %s: create the tracker %s, then " +
		"record it with %s, or record the decline with %s (Tracker advisory, continuing " +
		"without blocking).\n"
	// trackerGateConflictAsk is the ask text for a tracker-to-change disagreement
	// when no terminal is available: it names the verb that records one of the six
	// decisions (S7).
	trackerGateConflictAsk = "%s: conflict at %s: record one of the six decisions with " +
		"%s (Tracker advisory, continuing without blocking).\n"
)

// trackerCardGateUsage is the verb's help text, on stdout for --help/-h.
const trackerCardGateUsage = `Usage: ai-specs tracker-card-gate [--format antigravity]
       ai-specs tracker-card-gate --root <project-root>
                                  [--checkpoint pre-merge | --stage pre-merge] [slug]

Grade the pre-merge Tracker ledger checkpoint. With no arguments it is a
pre-tool-use hook: it reads one hook event on stdin and grades a product path
write at apply-start and ` + "`gh pr create`" + ` at pr-review. The first product
write of a branch with no tracker item is reported once, as work-start. Grading
never opens a ledger row, creates a provider item, or records an opt-out. Every
verdict is advisory — a block or ask is reported on
stderr and the exit code stays 0. In Claude Code, work-start is also returned as
context for the agent.

Options:
  --root <path>       Repository to grade. Required for the direct host mode.
  --checkpoint <name> pre-merge (default)
  --stage <name>      Retained alias for --checkpoint pre-merge
  --format <name>     Output format: antigravity (strict protojson, always exit 0)
  --help, -h          Show this help

Arguments:
  [slug]              Accepted for compatibility; it scopes nothing. The identity
                      comes from the checked-out worktree and the only evidence
                      side is the ledger's own.

Tracker item closure is recorded by ` + "`ai-specs worktree-cleanup`" + ` after the
merge; no host grades an archive-close checkpoint.
`

// trackerCardGateHostUsage is the host mode's own usage line (stderr).
const trackerCardGateHostUsage = "usage: ai-specs tracker-card-gate --root <project-root> " +
	"[--checkpoint pre-merge | --stage pre-merge] [slug]\n"

// trackerGateVerdict is the part of the ledger verdict JSON the host reads.
type trackerGateVerdict struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
	Mode     string `json:"mode"`
	Active   bool   `json:"active"`
	Item     *struct {
		ItemID          string `json:"item_id"`
		ProviderID      string `json:"provider_id"`
		TrackerProvider string `json:"tracker_provider"`
		URL             string `json:"url"`
	} `json:"item"`
	Write *struct {
		Applied  bool   `json:"applied"`
		Replaced string `json:"replaced"`
	} `json:"write"`
	Identity struct {
		Branch string  `json:"branch"`
		Change *string `json:"change"`
	} `json:"identity"`
	Prompt *struct {
		Reason   string `json:"reason"`
		Evidence struct {
			Local  string `json:"local"`
			Remote string `json:"remote"`
			Code   string `json:"code"`
			Git    string `json:"git"`
		} `json:"evidence"`
		Choices []string `json:"choices"`
	} `json:"prompt"`
}

// runTrackerCardGate dispatches the two argv-selected modes.
func runTrackerCardGate(home string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	format, rest, fmtErr := extractHookFormat(args)
	if fmtErr != nil {
		fmt.Fprintf(stderr, "%s: %v\n", trackerGateName, fmtErr)
		return 2
	}
	antigravity := format == "antigravity"
	if trackerGateHostRequest(rest) {
		if antigravity {
			var advisory bytes.Buffer
			rc := runTrackerCardGateHost(home, rest, stdin, io.Discard, &advisory)
			if rc != 0 {
				fmt.Fprint(stderr, advisory.String())
				return rc
			}
			return writeAntigravityDecision(stdout, "allow", advisory.String())
		}
		return runTrackerCardGateHost(home, rest, stdin, stdout, stderr)
	}
	if antigravity {
		var advisory bytes.Buffer
		runTrackerCardGateHookWithMode(home, stdin, io.Discard, &advisory, true)
		return writeAntigravityDecision(stdout, "allow", advisory.String())
	}
	return runTrackerCardGateHookWithMode(home, stdin, stdout, stderr, false)
}

// trackerGateHostRequest reports whether argv selects the direct host mode. The
// script keyed on the checkpoint flags alone; --help joins them so the verb can
// document itself instead of silently waiting on stdin.
func trackerGateHostRequest(args []string) bool {
	for _, arg := range args {
		switch arg {
		case "--root", "--checkpoint", "--stage", "--help", "-h":
			return true
		}
	}
	return false
}

// --- Direct host mode --------------------------------------------------------

// runTrackerCardGateHost parses the host grammar (verbatim messages and exit 2
// on a usage error) and grades the requested checkpoint.
func runTrackerCardGateHost(home string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	usageError := func(message string) int {
		fmt.Fprintf(stderr, "%s: %s\n", trackerGateName, message)
		fmt.Fprint(stderr, trackerCardGateHostUsage)
		return 2
	}
	root, checkpoint, stage, slug := "", "", "", ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		next := func() string {
			if i+1 >= len(args) {
				return ""
			}
			i++
			return args[i]
		}
		switch arg {
		case "--root":
			root = next()
		case "--checkpoint":
			checkpoint = next()
		case "--stage":
			stage = next()
		case "--help", "-h":
			fmt.Fprint(stdout, trackerCardGateUsage)
			return 0
		default:
			switch {
			case strings.HasPrefix(arg, "-"):
				return usageError("unknown option '" + arg + "'")
			case slug == "":
				slug = arg
			default:
				return usageError("unexpected argument '" + arg + "'")
			}
		}
	}
	if root == "" {
		return usageError("--root is required for the direct host mode")
	}
	// pre-merge is the only host checkpoint. `archive-close` and `--stage
	// pre-archive` were this host's duplicate of a ledger checkpoint the verified
	// cleanup already records after the merge, so both spellings refuse instead of
	// grading it twice (T10).
	if stage != "" && stage != "pre-merge" {
		if stage == "pre-archive" {
			return usageError("--stage pre-archive is retired: " + trackerGateRetiredCheckpoint)
		}
		return usageError("invalid --stage '" + stage + "'")
	}
	switch checkpoint {
	case "", "pre-merge":
	case "archive-close":
		return usageError("--checkpoint archive-close is retired: " + trackerGateRetiredCheckpoint)
	default:
		return usageError("invalid --checkpoint '" + checkpoint + "'")
	}
	checkpoint = "pre-merge"
	repoRoot, ok := trackerGateResolveRepo("", root)
	if !ok {
		fmt.Fprintf(stderr, "%s: no git work tree at '%s'; failing open\n", trackerGateName, root)
		return 0
	}
	trackerGateGrade(home, checkpoint, repoRoot, slug, stdin, stdout, stderr)
	return 0
}

// --- Hook mode ---------------------------------------------------------------

// runTrackerCardGateHook grades one pre-tool-use event. Every step fails open:
// an unclassifiable event, a missing work tree, or a path that is not product
// work simply exits 0 without grading.
func runTrackerCardGateHook(home string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runTrackerCardGateHookWithMode(home, stdin, stdout, stderr, false)
}

func runTrackerCardGateHookWithMode(home string, stdin io.Reader, stdout, stderr io.Writer, nonInteractiveProtoJSON bool) int {
	event, err := io.ReadAll(stdin)
	if err != nil {
		return 0
	}
	parsed, ok := tracker.ClassifyEvent(event)
	if !ok {
		return 0
	}
	lines := strings.Split(strings.TrimSuffix(string(parsed), "\n"), "\n")
	if len(lines) == 0 || lines[0] == "" {
		return 0
	}
	kind, cwd := trackerGateKindLine(lines[0])
	switch kind {
	case "path":
		// The checkpoint belongs to the repository, so a patch with several product
		// files there is graded once.
		graded := map[string]bool{}
		for _, filePath := range lines[1:] {
			repoRoot, ok := trackerGateProductRepo(cwd, filePath)
			if !ok || graded[repoRoot] {
				continue
			}
			graded[repoRoot] = true
			trackerGateGradeMode(home, "apply-start", repoRoot, "", stdin, stdout, stderr, nonInteractiveProtoJSON)
		}
		return 0
	case "shell":
		repoRoot, ok := trackerGateResolveRepo(cwd, "")
		if !ok {
			return 0
		}
		for _, line := range lines[1:] {
			action, _, _ := strings.Cut(line, "\t")
			if action == "pr_create" {
				if trackerGateIsIntegration(repoRoot) || trackerGateWorkstream(repoRoot) {
					continue
				}
				trackerGateGradeMode(home, "pr-review", repoRoot, "", stdin, stdout, stderr, nonInteractiveProtoJSON)
			}
		}
		return 0
	}
	return 0
}

// trackerGateProductRepo returns the repository that owns filePath, and whether
// the path is product work there.
func trackerGateProductRepo(cwd, filePath string) (string, bool) {
	if filePath == "" {
		return "", false
	}
	if !filepath.IsAbs(filePath) {
		base := cwd
		if base == "" {
			base, _ = os.Getwd()
		}
		filePath = filepath.Join(base, filePath)
	}
	repoRoot, ok := trackerGateResolveRepo(cwd, filePath)
	if !ok {
		return "", false
	}
	rel, err := filepath.Rel(shared.RealPath(repoRoot), shared.RealPath(filePath))
	if err != nil || rel == "." {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	return repoRoot, project.LoadProductScope(repoRoot).Path(rel)
}

// trackerGateKindLine splits the classifier's first line into its kind and cwd
// hint (the tool name in between is not used by the gate).
func trackerGateKindLine(line string) (kind, cwd string) {
	kind, rest, _ := strings.Cut(line, "\t")
	_, cwd, _ = strings.Cut(rest, "\t")
	return kind, cwd
}

// trackerGateResolveRepo resolves the owning repository root from a cwd and a
// path hint: the hint's directory (when it names a file), the nearest existing
// ancestor, and then git's work-tree toplevel. ok is false when there is none.
func trackerGateResolveRepo(cwd, hint string) (string, bool) {
	dir := hint
	if dir == "" {
		dir = cwd
	}
	if dir == "" {
		dir, _ = os.Getwd()
	} else if !filepath.IsAbs(dir) {
		base := cwd
		if base == "" {
			base, _ = os.Getwd()
		}
		dir = filepath.Join(base, dir)
	}
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		dir = filepath.Dir(dir)
	}
	for dir != "" && dir != "/" && dir != "." {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			break
		}
		dir = filepath.Dir(dir)
	}
	if dir == "" {
		return "", false
	}
	if worktreeGateGit(dir, "rev-parse", "--is-inside-work-tree") != "true" {
		return "", false
	}
	toplevel := worktreeGateGit(dir, "rev-parse", "--show-toplevel")
	if toplevel == "" {
		return "", false
	}
	return shared.RealPath(toplevel), true
}

// --- The ledger bridge -------------------------------------------------------

// trackerGateIsIntegration reports whether root's checked-out branch is the declared
// integration branch. Integration branches owe the tracker ledger nothing.
func trackerGateIsIntegration(root string) bool {
	integration := project.IntegrationBranch(root)
	return integration != "" && integration == project.Branch(root)
}

// trackerGateGrade runs the checkpoint through the Go predicate and reports the
// verdict. It never fails: the Tracker host is advisory, so a block or ask is
// printed and the caller continues. slug is the optional positional the grammar
// still accepts; it scopes nothing, because no document is read any more (T10).
func trackerGateGrade(home, checkpoint, root, slug string, stdin io.Reader, stdout, stderr io.Writer) {
	trackerGateGradeMode(home, checkpoint, root, slug, stdin, stdout, stderr, false)
}

func trackerGateGradeMode(home, checkpoint, root, slug string, stdin io.Reader, stdout, stderr io.Writer, nonInteractiveProtoJSON bool) {
	// The evidence sides the predicate grades come from what the CLI records. The
	// markdown `## Tracker` text is not one of them (T10): a link is the ledger row
	// `ai-specs changes tracker --link` writes, so a plan cannot contest it. The
	// code and pr:-sourced git sides therefore stay in the payload as unavailable
	// (an empty side already means that) and no host reads a document.
	out, predicateErr, rc := trackerGateLedger(home, checkpoint, root, stderr)
	if out == "" {
		// A deliberately disabled ledger stays silent; anything else that produced no
		// verdict (unresolved mode, usage error, lock timeout, corrupt store) is
		// reported, because an empty verdict is not a pass and that silence is what
		// S5 forbids.
		stamped := trackerGateMode(home, root)
		// A resolved `off` is asked of the predicate's own resolver, never read from
		// its skip line: prose is not a state (L3 R2).
		if trackerGateResolvedMode(home, root) == "off" {
			return
		}
		line := fmt.Sprintf("%s: %s could not be graded", trackerGateName, checkpoint)
		switch {
		case stamped == "":
			// The snapshot resolves the mode; without one the predicate falls back and
			// silently grades nothing, which is how a missing sync hid the ledger.
			line += " (no ledger mode resolved: run ai-specs sync to write this project's snapshot)"
		case predicateErr != "":
			line += " (" + predicateErr + ")"
		}
		fmt.Fprintf(stderr, "%s — Tracker advisory: reported, not enforced.\n", line)
		return
	}
	var verdict trackerGateVerdict
	if err := json.Unmarshal([]byte(out), &verdict); err != nil || verdict.Decision == "" {
		return
	}
	if checkpoint == ledger.CheckpointApplyStart && verdict.Active && verdict.Reason == ledger.ReasonNeedsItem {
		trackerGateWorkStart(root, stdout, stderr)
		return
	}
	if trackerGateWouldAnswer(verdict) && trackerGateWorkstream(root) {
		// A worktree that is not a change owes nothing (S16): it opens no row and
		// is never asked for an item, so the ask surfaces stay silent.
		return
	}
	if rc == 2 || verdict.Decision == "block" {
		fmt.Fprintf(stderr, "%s: blocked at %s — %s (Tracker advisory: reported, not enforced).\n",
			trackerGateName, checkpoint, trackerGateOr(verdict.Reason, "missing tracked item"))
		return
	}
	if verdict.Decision == "ask" && verdict.Reason == "identity_unavailable" {
		// No identity means no durable key for a checkpoint-scoped answer, so ask
		// cannot collect a recordable decision: report and proceed.
		fmt.Fprintf(stderr, "%s: %s cannot be keyed (identity_unavailable); "+
			"reporting and proceeding without recording a decision.\n", trackerGateName, checkpoint)
		return
	}
	if verdict.Decision == "ask" {
		if nonInteractiveProtoJSON {
			conflict := verdict.Prompt != nil && verdict.Prompt.Reason == "conflict"
			trackerGateAskWithoutTerminal(checkpoint, root, verdict, conflict, stderr)
			return
		}
		trackerGateAsk(home, checkpoint, root, verdict, stdin, stdout, stderr)
		return
	}
	if verdict.Active && verdict.Decision == "allow" && verdict.Reason == "needs-item" {
		fmt.Fprintf(stderr, trackerGateNeedsItem, trackerGateName, checkpoint, trackerGateIdentity(verdict),
			trackerItemNoun(root, trackerGateProvider(root)),
			trackerGateLinkCommand(root, checkpoint), trackerGateSkipCommand(root, checkpoint))
		return
	}
	if verdict.Active && verdict.Decision != "allow" {
		fmt.Fprintf(stderr, "%s: %s at %s — %s (Tracker advisory).\n",
			trackerGateName, verdict.Decision, checkpoint, trackerGateOr(verdict.Reason, "no primary item"))
	}
}

// trackerGateNoticeKey marks, in the branch's own config section, that the work-start
// notice reached the agent. Git drops the section with the branch but carries it along on a
// rename or a copy, so the value names the branch too.
const trackerGateNoticeKey = "ai-specs-work-start"

// trackerGateWorkStart reports a branch whose product work starts with no tracker item.
// It speaks on the first write, before anything diverges, and stays silent until
// pr-review: apply-start would repeat the same line on every edit. It never blocks and
// never prompts, whatever the ledger mode. The branch is marked only when the runtime
// hands the notice to its agent: a notice nobody read must not use up the only one, also
// because another agent may work on the same branch. A marker git cannot write only means
// the notice is repeated.
func trackerGateWorkStart(root string, stdout, stderr io.Writer) {
	branch := project.Branch(root)
	if branch == "" {
		return
	}
	if declared, _, err := planledger.Workstream(root); err == nil && declared {
		return
	}
	key, value := "branch."+branch+"."+trackerGateNoticeKey, "refs/heads/"+branch
	if worktreeGateGit(root, "config", "--local", "--get", key) == value {
		return
	}
	notice := fmt.Sprintf(trackerGateNeedsItem, trackerGateName, ledger.CheckpointWorkStart,
		branch, trackerItemNoun(root, trackerGateProvider(root)),
		trackerGateLinkCommand(root, ledger.CheckpointWorkStart), trackerGateSkipCommand(root, ledger.CheckpointWorkStart))
	fmt.Fprint(stderr, notice)
	if trackerGateDeliver(stdout, os.Getenv(worktreeGateAgentEnv), notice) {
		_ = worktreeGateGit(root, "config", "--local", "--replace-all", key, value)
	}
}

// trackerGateDeliver hands a notice already written on stderr to the agent, and reports
// whether the named runtime does show it. Claude Code ignores the stderr of a hook that
// exits 0, so it gets the notice as context. The generated pi and omp extensions relay
// that stderr themselves. OpenCode's plugin drops it, and Antigravity documents only the
// reason of a denial, so neither counts as delivered.
func trackerGateDeliver(stdout io.Writer, agent, notice string) bool {
	switch agent {
	case "claude":
		worktreeGateAgentMessage(stdout, agent, strings.TrimSpace(notice))
		return true
	case "pi", "omp":
		return true
	}
	return false
}

// trackerGateLedger runs `worktree-gate --ledger` in process and returns its
// verdict JSON, the predicate's own error line, and the exit code. The caller
// keeps the predicate's diagnostics: swallowing them turned a refused grade into
// silence.
func trackerGateLedger(home, checkpoint, root string, stderr io.Writer, extra ...string) (string, string, int) {
	args := []string{
		"--ledger",
		"--checkpoint", checkpoint,
		"--ledger-gate-mode", trackerGateMode(home, root),
		"--project-root", root,
	}
	args = append(args, extra...)
	var out, errOut bytes.Buffer
	rc := runner.Run(args, strings.NewReader(""), &out, &errOut, "unknown")
	errLine, notes := trackerGateStderr(errOut.String())
	trackerGateRelayNotes(stderr, notes)
	return out.String(), errLine, rc
}

// trackerGateStderr splits the predicate's stderr into the store notes it prints
// first and its own diagnostics. The notes are not errors, so a note can never be
// reported as the reason a write failed; the caller relays them instead.
func trackerGateStderr(raw string) (string, []string) {
	var errLine string
	var notes []string
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if trackerGateStoreNote(trimmed) {
			notes = append(notes, trimmed)
			continue
		}
		if errLine == "" {
			errLine = trimmed
		}
	}
	return errLine, notes
}

// trackerGateStoreNote recognises a ledger.StoreReport.Note line by the exact tail
// of each of its four messages (catalog/recipes/worktree-flow/gate/ledger
// location.go). Everything the gate prints after a note is a real diagnostic.
func trackerGateStoreNote(line string) bool {
	for _, tail := range []string{
		"are part of this answer; the next write carries them into the ledger file",
		"is the file that answers",
		"its rows are missing from this answer",
		"the ledger was not written, so nothing was replaced",
	} {
		if strings.HasSuffix(line, tail) {
			return true
		}
	}
	return false
}

// trackerGateRelayNotes forwards the predicate's store notes verbatim, under the
// label that printed them: they are part of the answer, so dropping them is what
// S3 forbids.
func trackerGateRelayNotes(stderr io.Writer, notes []string) {
	for _, note := range notes {
		fmt.Fprintf(stderr, "%s\n", note)
	}
}

// trackerGateMode reads the legacy gate_mode hint from the sync snapshot (S2).
// The graded repository comes first — it owns the ledger being read — then the
// project that installed the hook, so a linked worktree still finds the policy
// sync wrote in its main checkout. No snapshot leaves the hint empty, so the
// resolver falls through to env, the manifest and its warn default. The hint is
// read on its own: a disabled worktree-flow writes no worktree table (ROB-5 S4).
func trackerGateMode(home, root string) string {
	for _, candidate := range append([]string{root}, worktreeGateRoots()...) {
		if mode, found := projectcache.ReadTrackerGateMode(candidate, home); found {
			return mode
		}
	}
	return ""
}

// trackerGateResolvedMode is the effective tracker ledger mode of this project,
// resolved by the predicate's own resolver (runner.ResolveLedgerMode). The mode
// is computed here instead of recognised from the predicate's skip line, because
// a deliberate `off` is state, not prose (L3/R2). The inputs are the ones that
// resolver reads; the warnings it prints are dropped, since the predicate has
// already printed them for this invocation.
func trackerGateResolvedMode(home, root string) string {
	configuredLedger, configuredGate := "", ""
	if manifest, err := config.LoadManifest(project.ManifestPathFor(root)); err == nil {
		if _, _, cfg := config.RecipeConfigState(manifest, trackerGateProvider(root)); cfg != nil {
			if value, ok := config.LookupNestedConfig(cfg, "ledger_mode"); ok {
				// A non-string value is not a ledger mode: it falls through silently,
				// exactly as the predicate's own config read does.
				configuredLedger, _ = value.(string)
			}
			if value, ok := config.LookupNestedConfig(cfg, "gate_mode"); ok {
				// A present-but-invalid value is authoritative (it maps to warn and
				// shadows the env), so a non-string is passed as its token form.
				if text, isString := value.(string); isString {
					configuredGate = text
				} else {
					configuredGate = fmt.Sprintf("%v", value)
				}
			}
		}
	}
	return runner.ResolveLedgerMode(
		os.Getenv("TRACKER_LEDGER_MODE"),
		os.Getenv("TRACKER_CARD_GATE_MODE"),
		configuredLedger,
		configuredGate,
		trackerGateMode(home, root),
		io.Discard,
	)
}

// trackerGateAsk offers the human answer for an ask verdict: it prints the
// evidence sides and the legal choices, then records one answer. Without a
// terminal it informs and continues, naming the CLI verb that records it (S6/S7).
// Every outcome is advisory: the caller always continues.
func trackerGateAsk(home, checkpoint, root string, verdict trackerGateVerdict, stdin io.Reader, stdout, stderr io.Writer) {
	conflict := verdict.Prompt != nil && verdict.Prompt.Reason == "conflict"
	if verdict.Prompt != nil {
		evidence := verdict.Prompt.Evidence
		for _, side := range []struct{ name, value string }{
			{"local", evidence.Local},
			{"remote", evidence.Remote},
			{"code", evidence.Code},
			{"git", evidence.Git},
		} {
			fmt.Fprintf(stderr, "  %s: %s\n", side.name, trackerGateOr(side.value, "(unavailable)"))
		}
		fmt.Fprintf(stderr, "  choices: %s\n", strings.Join(verdict.Prompt.Choices, ", "))
		if conflict {
			choice, why := ledger.Recommend(ledger.Evidence{
				Local: evidence.Local, Remote: evidence.Remote,
				Code: evidence.Code, Git: evidence.Git,
			})
			fmt.Fprintf(stderr, "  recommended: %s — %s\n", choice, why)
		}
	}
	if !isTTY(stdin, stdout) {
		trackerGateAskWithoutTerminal(checkpoint, root, verdict, conflict, stderr)
		return
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		trackerGateAskWithoutTerminal(checkpoint, root, verdict, conflict, stderr)
		return
	}
	defer tty.Close()
	reader := bufio.NewReader(tty)
	if conflict {
		fmt.Fprintf(stderr, "%s: decide %s (one of %s; Enter records nothing): ",
			trackerGateName, checkpoint, strings.Join(verdict.Prompt.Choices, ", "))
		answer, _ := reader.ReadString('\n')
		choice := strings.TrimSpace(answer)
		if !containsString(verdict.Prompt.Choices, choice) {
			fmt.Fprintf(stderr, "%s: no decision recorded for %s — Tracker advisory, continuing without blocking.\n",
				trackerGateName, checkpoint)
			return
		}
		decide := fmt.Sprintf(`{"checkpoint":%q,"kind":"adjudicate","choice":%q}`, checkpoint, choice)
		if rc := trackerGateDecide(home, checkpoint, root, decide, stderr); rc == 0 {
			fmt.Fprintf(stderr, "%s: decision %s recorded for %s; proceeding.\n", trackerGateName, choice, checkpoint)
			return
		}
		fmt.Fprintf(stderr, "%s: failed to record the %s decision — Tracker advisory, continuing without blocking.\n",
			trackerGateName, checkpoint)
		return
	}
	fmt.Fprintf(stderr, "%s: opt out of the %s checkpoint? [y/N] ", trackerGateName, checkpoint)
	answer, _ := reader.ReadString('\n')
	switch strings.TrimSpace(answer) {
	case "y", "Y", "yes", "YES", "Yes":
		decide := fmt.Sprintf(`{"checkpoint":%q,"kind":"opt-out","choice":"continue"}`, checkpoint)
		if rc := trackerGateDecide(home, checkpoint, root, decide, stderr); rc == 0 {
			fmt.Fprintf(stderr, "%s: opt-out recorded for %s; proceeding.\n", trackerGateName, checkpoint)
			return
		}
		fmt.Fprintf(stderr, "%s: failed to record the %s opt-out — Tracker advisory, continuing without blocking.\n",
			trackerGateName, checkpoint)
		return
	}
	fmt.Fprintf(stderr, "%s: no opt-out recorded for %s — Tracker advisory, continuing without blocking.\n",
		trackerGateName, checkpoint)
}

// trackerGateAskWithoutTerminal informs and continues, naming the command that
// records the answer once: the two needs-item answers, or the six conflict
// decisions. Nothing is fabricated for the human.
func trackerGateAskWithoutTerminal(checkpoint, root string, verdict trackerGateVerdict, conflict bool, stderr io.Writer) {
	if conflict {
		fmt.Fprintf(stderr, trackerGateConflictAsk, trackerGateName, checkpoint,
			trackerGateDecideCommand(root, checkpoint))
		return
	}
	fmt.Fprintf(stderr, trackerGateNeedsItemAsk, trackerGateName, checkpoint, trackerGateIdentity(verdict),
		trackerItemNoun(root, trackerGateProvider(root)),
		trackerGateLinkCommand(root, checkpoint), trackerGateSkipCommand(root, checkpoint))
}

// trackerGateDecide persists the human answer through the predicate's own
// --decide vehicle, forwarding the raw stamped hint so Go re-resolves the mode
// it graded with. Its store notes are relayed; the rest of its stderr is not, and
// the caller only needs the exit code.
func trackerGateDecide(home, checkpoint, root, decide string, stderr io.Writer) int {
	var errOut bytes.Buffer
	rc := runner.Run([]string{
		"--ledger",
		"--checkpoint", checkpoint,
		"--ledger-gate-mode", trackerGateMode(home, root),
		"--project-root", root,
		"--decide", decide,
	}, strings.NewReader(""), io.Discard, &errOut, "unknown")
	_, notes := trackerGateStderr(errOut.String())
	trackerGateRelayNotes(stderr, notes)
	return rc
}

// trackerGateWouldAnswer reports whether a verdict would ask the human or report
// a missing item. Only then is the workstream fact collected (S16).
func trackerGateWouldAnswer(verdict trackerGateVerdict) bool {
	return verdict.Decision == "ask" || verdict.Reason == "needs-item"
}

// trackerGateWorkstream reports whether this worktree is not a change at all. It
// reads the same facts as `changes status`, so the tracker surfaces cannot disagree
// about what owes nothing.
func trackerGateWorkstream(root string) bool {
	facts := project.WorktreeFactsFor(root, "")
	// The integration line is not a workstream: it is the line changes merge into. A
	// declared integration branch is settled before this is asked; a base-only line (no
	// declared integration_branch) is still graded.
	if statusIntegrationBranch(root, facts.Branch, facts.Base) != "" {
		return false
	}
	return facts.Workstream()
}

// trackerGateProvider names the tracker recipe the witness bound at root, "" when
// the checkout has no bound tracker.
func trackerGateProvider(root string) string {
	common := ledger.PlanIdentityReadAt(root, nil).CommonDir
	if common == "" {
		return ""
	}
	return ledger.ReadBinding(ledger.WitnessPath(common)).RecipeID
}

// trackerGateItemNoun names the provider's item, reusing trackerProviderNoun so
// trello, linear, jinna, jira, openproject, and tracker-flow share one mapping.
func trackerGateItemNoun(provider string) string {
	return trackerProviderNoun(provider)
}

// trackerGateLinkCommand is the command that records a provider item once. The
// root is shell-quoted: it is a path a human copies, and a checkout path with a
// space must not split the command (L3/R1).
func trackerGateLinkCommand(root, checkpoint string) string {
	return fmt.Sprintf("`ai-specs changes tracker --root %s --checkpoint %s --link <item-id>`",
		trackerGateQuote(root), checkpoint)
}

// trackerGateSkipCommand is the command that records the decline once.
func trackerGateSkipCommand(root, checkpoint string) string {
	return fmt.Sprintf("`ai-specs changes tracker --root %s --checkpoint %s --skip`",
		trackerGateQuote(root), checkpoint)
}

// trackerGateDecideCommand is the command that records one reconciliation choice.
func trackerGateDecideCommand(root, checkpoint string) string {
	return fmt.Sprintf("`ai-specs changes tracker --root %s --checkpoint %s --decide <choice>`",
		trackerGateQuote(root), checkpoint)
}

// trackerGateQuote renders value as one POSIX sh single-quoted word, so a path
// with spaces reaches a copied command as one argument.
func trackerGateQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// containsString reports whether list holds want.
func containsString(list []string, want string) bool {
	for _, value := range list {
		if value == want {
			return true
		}
	}
	return false
}

// trackerGateIdentity names the graded identity: its change slug when one is
// stored, else the branch.
func trackerGateIdentity(verdict trackerGateVerdict) string {
	if verdict.Identity.Change != nil && *verdict.Identity.Change != "" {
		return *verdict.Identity.Change
	}
	return trackerGateOr(verdict.Identity.Branch, "this branch")
}

// trackerGateOr returns value, or fallback when it is empty.
func trackerGateOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
