package cli

// `ai-specs tracker-card-gate` — the CLI-served Tracker card gate
// (cli-served-recipes T6, S3/F2).
//
// Port of the retired catalog/recipes/trello-mcp-workflow/hooks/
// tracker-card-gate.sh. That shell host was only an acquisition/JSON bridge to
// the Go ledger predicate; this verb makes the same calls in process, so the
// verdicts, the reported lines, the exit codes and the advisory posture are the
// ones the recipe shipped.
//
// Two modes, selected by argv exactly as the script did:
//
//	hook mode  no --root/--checkpoint/--stage. One pre-tool-use event on stdin
//	           maps a production path write to `apply-start` and `gh pr create`
//	           to `pr-review`.
//	host mode  `--root <root> --checkpoint pre-merge|archive-close`, or the
//	           retained `--stage pre-merge|pre-archive` alias, grades one
//	           Tracker lifecycle checkpoint directly.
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

	"ai-specs.dev/ai-specs/internal/gates"
	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/ai-specs/internal/tracker"
	"ai-specs.dev/worktree-gate/ledger"
	"ai-specs.dev/worktree-gate/runner"
	shared "ai-specs.dev/worktree-gate/shared"
)

const (
	// trackerGateName is the program label of every message. The verb replaced
	// the script of the same name, so the prefix is unchanged.
	trackerGateName = "tracker-card-gate"
	// trackerGateProdDirsEnv overrides the graded production directories.
	trackerGateProdDirsEnv = "TRACKER_CARD_GATE_PATHS"
	// trackerGateDefaultProdDirs is the host-only default of that env.
	trackerGateDefaultProdDirs = "lib catalog bin src"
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
	// trackerGateNoTrackerSection is the strong advisory for a change whose
	// planning document exists but has no ## Tracker section (S13): the cause is a
	// plan nobody recorded the card into. It points at the CLI verb, which is the
	// record, instead of asking for a document.
	trackerGateNoTrackerSection = "%s: missing-tracker-section at %s for %s: %s has no " +
		"## Tracker section — record the tracker %s with %s, or record the decline with " +
		"%s (Tracker advisory).\n"
)

// trackerCardGateUsage is the verb's help text, on stdout for --help/-h.
const trackerCardGateUsage = `Usage: ai-specs tracker-card-gate
       ai-specs tracker-card-gate --root <project-root>
                                  [--checkpoint pre-merge|archive-close
                                   | --stage pre-merge|pre-archive] [slug]

Grade one Tracker ledger checkpoint. With no arguments it is a pre-tool-use
hook: it reads one hook event on stdin and grades a production path write at
apply-start and ` + "`gh pr create`" + ` at pr-review. Every verdict is advisory —
a block or ask is reported on stderr and the exit code stays 0.

Options:
  --root <path>       Repository to grade. Required for the direct host mode.
  --checkpoint <name> pre-merge or archive-close (default: pre-merge)
  --stage <name>      Retained alias: pre-merge or pre-archive
  --help, -h          Show this help

Arguments:
  [slug]              Change slug the evidence is scoped to (default: the single
                      active change under <root>/openspec/changes)
`

// trackerCardGateHostUsage is the host mode's own usage line (stderr).
const trackerCardGateHostUsage = "usage: ai-specs tracker-card-gate --root <project-root> " +
	"[--checkpoint pre-merge|archive-close | --stage pre-merge|pre-archive] [slug]\n"

// trackerGateVerdict is the part of the ledger verdict JSON the host reads.
type trackerGateVerdict struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
	Mode     string `json:"mode"`
	Active   bool   `json:"active"`
	Item     *struct {
		ItemID string `json:"item_id"`
		URL    string `json:"url"`
	} `json:"item"`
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
	if trackerGateHostRequest(args) {
		return runTrackerCardGateHost(home, args, stdin, stdout, stderr)
	}
	return runTrackerCardGateHook(home, stdin, stdout, stderr)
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
	fromStage := ""
	switch stage {
	case "":
	case "pre-archive":
		fromStage = "archive-close"
	case "pre-merge":
		fromStage = "pre-merge"
	default:
		return usageError("invalid --stage '" + stage + "'")
	}
	switch checkpoint {
	case "", "pre-merge", "archive-close":
	default:
		return usageError("invalid --checkpoint '" + checkpoint + "'")
	}
	if checkpoint != "" && fromStage != "" && checkpoint != fromStage {
		return usageError(fmt.Sprintf("--checkpoint %s conflicts with --stage %s", checkpoint, stage))
	}
	if checkpoint == "" {
		checkpoint = fromStage
		if checkpoint == "" {
			checkpoint = "pre-merge"
		}
	}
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
// an unclassifiable event, a missing work tree, or a non-production target
// simply exits 0 without grading.
func runTrackerCardGateHook(home string, stdin io.Reader, stdout, stderr io.Writer) int {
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
		if len(lines) < 2 || lines[1] == "" {
			return 0
		}
		filePath := lines[1]
		if !filepath.IsAbs(filePath) {
			base := cwd
			if base == "" {
				base, _ = os.Getwd()
			}
			filePath = filepath.Join(base, filePath)
		}
		repoRoot, ok := trackerGateResolveRepo(cwd, filePath)
		if !ok {
			return 0
		}
		target := shared.RealPath(filePath)
		rel, err := filepath.Rel(shared.RealPath(repoRoot), target)
		if err != nil || rel == "." {
			return 0
		}
		rel = filepath.ToSlash(rel)
		if rel == ".." || strings.HasPrefix(rel, "../") {
			return 0
		}
		if trackerGateUngradedPath(rel) {
			return 0
		}
		if !trackerGateProductionPath(rel) {
			return 0
		}
		trackerGateGrade(home, "apply-start", repoRoot, "", stdin, stdout, stderr)
		return 0
	case "shell":
		repoRoot, ok := trackerGateResolveRepo(cwd, "")
		if !ok {
			return 0
		}
		for _, line := range lines[1:] {
			action, _, _ := strings.Cut(line, "\t")
			if action == "pr_create" {
				trackerGateGrade(home, "pr-review", repoRoot, "", stdin, stdout, stderr)
			}
		}
		return 0
	}
	return 0
}

// trackerGateKindLine splits the classifier's first line into its kind and cwd
// hint (the tool name in between is not used by the gate).
func trackerGateKindLine(line string) (kind, cwd string) {
	kind, rest, _ := strings.Cut(line, "\t")
	_, cwd, _ = strings.Cut(rest, "\t")
	return kind, cwd
}

// trackerGateUngradedPath reports the targets the shell host never graded: the
// planning tree and the agent's own config.
func trackerGateUngradedPath(rel string) bool {
	if rel == "openspec" || strings.HasPrefix(rel, "openspec/") {
		return true
	}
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

// trackerGateProductionPath reports whether the first segment of rel is one of
// the configured production directories.
func trackerGateProductionPath(rel string) bool {
	dirs := os.Getenv(trackerGateProdDirsEnv)
	if strings.TrimSpace(dirs) == "" {
		dirs = trackerGateDefaultProdDirs
	}
	first, _, _ := strings.Cut(rel, "/")
	for _, dir := range strings.Fields(dirs) {
		if first == dir {
			return true
		}
	}
	return false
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

// trackerGateGrade runs one checkpoint through the Go predicate and reports the
// verdict. It never fails: the Tracker host is advisory, so a block or ask is
// printed and the caller continues.
func trackerGateGrade(home, checkpoint, root, slug string, stdin io.Reader, stdout, stderr io.Writer) {
	var extra []string
	evidence, done := trackerGateEvidence(root, slug)
	if evidence != "" {
		extra = append(extra, "--evidence", evidence)
		defer done()
	}
	out, predicateErr, rc := trackerGateLedger(home, checkpoint, root, stderr, extra...)
	if out == "" {
		// A deliberately disabled ledger stays silent; anything else that produced no
		// verdict (unresolved mode, usage error, lock timeout, corrupt store) is
		// reported, because an empty verdict is not a pass and that silence is what
		// S5 forbids.
		mode := trackerGateMode(home, root)
		// `off` may come from the stamped hint or, since T9, from the env or the
		// configured ledger_mode, which only the predicate's own skip line reports.
		if mode == "off" || strings.HasPrefix(predicateErr, "worktree-gate: ledger_mode off;") {
			return
		}
		line := fmt.Sprintf("%s: %s could not be graded", trackerGateName, checkpoint)
		switch {
		case mode == "":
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
	if trackerGateWouldAnswer(verdict) && trackerGateWorkstream(root) {
		// A worktree that is not a change owes nothing (S16): it opens no row and
		// is never asked for an item, so the ask surfaces stay silent.
		return
	}
	if trackerGateApplyStartBind(home, checkpoint, root, slug, verdict, stderr) {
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
		trackerGateAsk(home, checkpoint, root, verdict, stdin, stdout, stderr)
		return
	}
	if verdict.Active && verdict.Decision == "allow" && verdict.Reason == "needs-item" {
		if line := trackerGateMissingTrackerSection(checkpoint, root, slug, trackerGateIdentity(verdict)); line != "" {
			fmt.Fprint(stderr, line)
			return
		}
		fmt.Fprintf(stderr, trackerGateNeedsItem, trackerGateName, checkpoint, trackerGateIdentity(verdict),
			trackerGateItemNoun(trackerGateProvider(root)),
			trackerGateLinkCommand(root, checkpoint), trackerGateSkipCommand(root, checkpoint))
		return
	}
	if verdict.Active && verdict.Decision != "allow" {
		fmt.Fprintf(stderr, "%s: %s at %s — %s (Tracker advisory).\n",
			trackerGateName, verdict.Decision, checkpoint, trackerGateOr(verdict.Reason, "no primary item"))
	}
}

// trackerGateMissingTrackerSection renders the strong advisory for a change
// whose planning document exists but carries no ## Tracker section. It returns
// "" when a document has the section (the ledger then owns the verdict) and when
// no document exists at all (the generic needs-item line stays).
func trackerGateMissingTrackerSection(checkpoint, root, slug, identity string) string {
	doc, err := tracker.ResolveChangeDocument(root, slug)
	if err != nil || doc.Path == "" || doc.HasTracker {
		return ""
	}
	return fmt.Sprintf(trackerGateNoTrackerSection, trackerGateName, checkpoint, identity,
		trackerGateDocumentPath(root, doc.Path), trackerGateItemNoun(trackerGateProvider(root)),
		trackerGateLinkCommand(root, checkpoint), trackerGateSkipCommand(root, checkpoint))
}

// trackerGateDocumentPath renders a planning document relative to the graded root
// so the advisory names a path the reader can open.
func trackerGateDocumentPath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.ToSlash(rel)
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
// resolver falls through to env, the manifest and its warn default.
func trackerGateMode(home, root string) string {
	snapshot, found := worktreeGateSnapshot(home, append([]string{root}, worktreeGateRoots()...))
	if !found {
		return ""
	}
	return snapshot.TrackerGateMode
}

// trackerGateEvidence writes the ledger evidence file for one slug and returns
// its path plus its cleanup. An empty path means no evidence: the slug is
// ambiguous or the change is unreadable, which the predicate handles.
func trackerGateEvidence(root, slug string) (string, func()) {
	if slug == "" {
		slug = tracker.ChangeSlug(root)
	}
	payload, err := tracker.EvidencePayload(root, slug)
	if err != nil {
		return "", func() {}
	}
	file, err := os.CreateTemp("", "tracker-ledger-evidence.*")
	if err != nil {
		return "", func() {}
	}
	name := file.Name()
	if _, err := file.Write(payload.JSON()); err != nil {
		file.Close()
		return "", func() {}
	}
	if err := file.Close(); err != nil {
		return "", func() {}
	}
	return name, func() { _ = os.Remove(name) }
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
		trackerGateItemNoun(trackerGateProvider(root)),
		trackerGateLinkCommand(root, checkpoint), trackerGateSkipCommand(root, checkpoint))
}

// trackerGateApplyStartBind records the card the change evidence names when the
// active ledger has no item at apply-start, and reports that one outcome. It
// reports nothing when a bind cannot be justified, so a bind is never fabricated.
func trackerGateApplyStartBind(home, checkpoint, root, slug string, verdict trackerGateVerdict, stderr io.Writer) bool {
	if !verdict.Active || verdict.Reason != "needs-item" || checkpoint != "apply-start" {
		return false
	}
	item, ok, err := tracker.ResolveProviderItem(root, slug)
	if err != nil || !ok {
		return false
	}
	fmt.Fprintf(stderr, "%s\n", trackerGateBind(home, checkpoint, root, item, trackerGateIdentity(verdict), stderr))
	return true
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

// trackerGateBind issues the apply-start bind write through the same native
// surface trackerGateDecide uses and returns the one stderr line describing it.
// A failure keeps the remediation and names the write error, so a refused bind is
// diagnosable instead of just empty; the store note the write prints first is
// relayed, never mistaken for that error.
func trackerGateBind(home, checkpoint, root string, item tracker.ProviderItem, identity string, stderr io.Writer) string {
	payload, err := json.Marshal(map[string]string{
		"kind":        "bind",
		"item_id":     item.CardID,
		"url":         item.URL,
		"native_type": trackerGateItemNoun(trackerGateProvider(root)),
		"change":      item.Change,
	})
	if err != nil {
		return trackerGateBindFailed(checkpoint, identity, "")
	}
	args := []string{
		"--ledger",
		"--checkpoint", checkpoint,
		"--ledger-gate-mode", trackerGateMode(home, root),
		"--project-root", root,
		"--write", string(payload),
	}
	var out, errOut bytes.Buffer
	rc := runner.Run(args, strings.NewReader(""), &out, &errOut, "unknown")
	errLine, notes := trackerGateStderr(errOut.String())
	trackerGateRelayNotes(stderr, notes)
	var result struct {
		Write *struct {
			Applied bool `json:"applied"`
		} `json:"write"`
	}
	if err := json.Unmarshal(out.Bytes(), &result); rc != 0 || err != nil || result.Write == nil {
		return trackerGateBindFailed(checkpoint, identity, errLine)
	}
	if result.Write.Applied {
		return fmt.Sprintf("%s: bound card %s at %s (ledger row recorded).",
			trackerGateName, item.CardID, checkpoint)
	}
	return fmt.Sprintf("%s: card %s already bound at %s.",
		trackerGateName, item.CardID, checkpoint)
}

// trackerGateBindFailed renders the actionable failure line: what was not
// recorded, why when the predicate said so, and what the human can do about it.
func trackerGateBindFailed(checkpoint, identity, reason string) string {
	line := fmt.Sprintf("%s: bind failed at %s for %s", trackerGateName, checkpoint, identity)
	if reason != "" {
		line += " (" + reason + ")"
	}
	return line + " — needs-item; link or create the tracker item, or record the exemption (Tracker advisory)."
}

// trackerGateWouldAnswer reports whether a verdict would ask the human or report
// a missing item. Only then is the workstream fact collected (S16).
func trackerGateWouldAnswer(verdict trackerGateVerdict) bool {
	return verdict.Decision == "ask" || verdict.Reason == "needs-item"
}

// trackerGateWorkstream reports whether this worktree is not a change at all. It
// is the same fact collection the write gate and `changes status` grade, so the
// tracker surfaces cannot disagree about what owes nothing.
func trackerGateWorkstream(root string) bool {
	mode := planbuild.ResolveRepo(root)
	branch := planbuild.Branch(root)
	change, _ := planbuild.ChangeFromBranch(branch)
	facts := gates.WriteFactsFor(root, mode, change, "")
	// The integration line is not a workstream: it owes no change artifact but it
	// is the line changes merge into, so the gate keeps reporting there.
	if statusIntegrationBranch(root, branch, facts.Base) != "" {
		return false
	}
	return facts.Workstream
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

// trackerGateItemNoun names the provider's item, so every line speaks the noun the
// bound provider uses instead of assuming a Trello card.
func trackerGateItemNoun(provider string) string {
	switch {
	case strings.Contains(provider, "trello"):
		return "card"
	case strings.Contains(provider, "jira"):
		return "issue"
	case strings.Contains(provider, "openproject"):
		return "work package"
	}
	return "item"
}

// trackerGateLinkCommand is the command that records a provider item once.
func trackerGateLinkCommand(root, checkpoint string) string {
	return fmt.Sprintf("`ai-specs changes tracker --root %s --checkpoint %s --link <item-id>`", root, checkpoint)
}

// trackerGateSkipCommand is the command that records the decline once.
func trackerGateSkipCommand(root, checkpoint string) string {
	return fmt.Sprintf("`ai-specs changes tracker --root %s --checkpoint %s --skip`", root, checkpoint)
}

// trackerGateDecideCommand is the command that records one reconciliation choice.
func trackerGateDecideCommand(root, checkpoint string) string {
	return fmt.Sprintf("`ai-specs changes tracker --root %s --checkpoint %s --decide <choice>`", root, checkpoint)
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
