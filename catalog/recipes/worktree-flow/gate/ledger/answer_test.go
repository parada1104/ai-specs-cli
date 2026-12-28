package ledger

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// answerRepo is a repository on feat/x with one commit of its own, and that branch's row
// identity. commit adds another one with the given date.
func answerRepo(t *testing.T) (loc StoreLocation, id ItemIdentity, commit func(at time.Time)) {
	t.Helper()
	dir := t.TempDir()
	run := func(at time.Time, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		stamp := at.UTC().Format(time.RFC3339)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
			"GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	commit = func(at time.Time) { t.Helper(); run(at, "commit", "-q", "--allow-empty", "-m", "work") }
	run(t0, "init", "-q", "-b", "main")
	commit(t0.Add(-time.Hour))
	run(t0, "checkout", "-q", "-b", "feat/x")
	commit(t0.Add(-time.Hour))
	common, err := filepath.EvalSymlinks(filepath.Join(dir, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	return LedgerAt(common), ItemIdentity{CommonDir: common, Branch: "feat/x"}, commit
}

func answerLink(t *testing.T, loc StoreLocation, id ItemIdentity, item string) WriteOutcome {
	t.Helper()
	out, err := ApplyWrite(loc, ApplyWriteRequest{Identity: id, Checkpoint: CheckpointPreMerge, ProviderID: "tracker-flow",
		Request: WriteRequest{Kind: WriteBind, ItemID: item}}, t0)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// answerSkip records the decline and reports whether anything was written.
func answerSkip(t *testing.T, loc StoreLocation, id ItemIdentity) bool {
	t.Helper()
	d, err := PersistDecision(loc, id.Key(), DecisionRequest{Checkpoint: CheckpointPreMerge, Kind: DecisionOptOut, Choice: "continue"}, t0)
	if err != nil {
		t.Fatal(err)
	}
	return d != (Decision{})
}

// The last answer counts, in both directions, and the grade agrees with it.
func TestStandingAnswerIsTheLastOne(t *testing.T) {
	loc, id, _ := answerRepo(t)
	check := func(step, want, reason string) {
		t.Helper()
		view := loadView(t, loc)
		if got := view.StandingAnswer(id.CommonDir, id.Branch); got != want {
			t.Fatalf("%s: answer = %q, want %q", step, got, want)
		}
		got := Grade(Input{Checkpoint: CheckpointPreMerge, Mode: ModeAsk, Binding: boundBinding(),
			Identity: Identity{CommonDir: id.CommonDir, Branch: id.Branch, Key: id.Key()}, View: view})
		if got.Decision != DecisionAllow || got.Reason != reason {
			t.Fatalf("%s: grade = %s (%s), want allow (%s)", step, got.Decision, got.Reason, reason)
		}
	}

	answerSkip(t, loc, id)
	check("skip with no row", AnswerSkip, ReasonOptOut)
	answerLink(t, loc, id, "T-1")
	check("skip, then link", AnswerLink, "")
	answerSkip(t, loc, id)
	check("back to skip", AnswerSkip, ReasonOptOut)
	if out := answerLink(t, loc, id, "T-1"); !out.Applied || out.Replaced != "" {
		t.Fatalf("relinking the same item after a skip = %+v, want it recorded with nothing replaced", out)
	}
	check("the same link again", AnswerLink, "")

	// The decline the first link ended must not come back when the row closes.
	if _, _, err := CloseBranchItem(loc, id.CommonDir, id.Branch, CheckpointArchiveClose, t0); err != nil {
		t.Fatal(err)
	}
	if got := loadView(t, loc).StandingAnswer(id.CommonDir, id.Branch); got != AnswerNone {
		t.Fatalf("after the close: answer = %q, want none", got)
	}
}

// Repeating a decline writes nothing, with a row and without one.
func TestRepeatedOptOutRecordsNothing(t *testing.T) {
	for _, linked := range []bool{false, true} {
		loc, id, _ := answerRepo(t)
		if linked {
			answerLink(t, loc, id, "T-1")
		}
		if !answerSkip(t, loc, id) {
			t.Fatalf("linked=%v: the first skip recorded nothing", linked)
		}
		before, err := os.ReadFile(loc.Path)
		if err != nil {
			t.Fatal(err)
		}
		if answerSkip(t, loc, id) {
			t.Fatalf("linked=%v: the repeated skip says it was recorded", linked)
		}
		if after, _ := os.ReadFile(loc.Path); string(after) != string(before) {
			t.Fatalf("linked=%v: the repeated skip rewrote the ledger:\n%s", linked, after)
		}
	}
}

// A second link names the item it replaced, in the outcome and in the recorded decision.
func TestLinkRecordsTheReplacedItem(t *testing.T) {
	loc, id, _ := answerRepo(t)
	if out := answerLink(t, loc, id, "T-1"); out.Replaced != "" {
		t.Fatalf("first link replaced %q", out.Replaced)
	}
	if out := answerLink(t, loc, id, "T-2"); out.Replaced != "T-1" {
		t.Fatalf("second link replaced %q, want T-1", out.Replaced)
	}
	item, err := loadView(t, loc).Primary(id.Key())
	if err != nil {
		t.Fatal(err)
	}
	if last := item.Decisions[len(item.Decisions)-1]; item.ItemID != "T-2" || last.Kind != DecisionLink || last.Replaced != "T-1" {
		t.Fatalf("item = %+v, want T-2 with a link decision that replaced T-1", item)
	}
}

// An abandoned branch owes nothing until it gets new commits, also after a compaction and
// for a close written before the tip was recorded.
func TestAbandonedBranchOwesNothingUntilNewCommits(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		loc, id, commit := answerRepo(t)
		answerLink(t, loc, id, "T-1")
		if _, _, err := AbandonBranchItem(loc, id.CommonDir, id.Branch, CheckpointArchiveClose, "cancelled", t0); err != nil {
			t.Fatal(err)
		}
		if legacy {
			file := loadFile(t, loc)
			closing := &file.Worktree.Items[0].Decisions[0]
			if closing.Tip == "" {
				t.Fatal("the abandon did not record the branch tip")
			}
			closing.Tip = ""
			if _, err := loc.Save(file, SectionWorktree); err != nil {
				t.Fatal(err)
			}
		}
		grade := func(checkpoint string) Verdict {
			view := loadView(t, loc)
			_, stands := view.Worktree.Abandoned(id.CommonDir, id.Branch)
			return Grade(Input{Checkpoint: checkpoint, Mode: ModeAsk, Binding: boundBinding(), Abandoned: stands,
				Identity: Identity{CommonDir: id.CommonDir, Branch: id.Branch, Key: id.Key()}, View: view})
		}
		if _, _, err := Compact(loc, false, t0); err != nil {
			t.Fatal(err)
		}
		if got := loadView(t, loc).StandingAnswer(id.CommonDir, id.Branch); got != AnswerAbandoned {
			t.Fatalf("legacy=%v: answer = %q, want abandoned", legacy, got)
		}
		if got := grade(CheckpointPreMerge); got.Decision != DecisionAllow || got.Reason != ReasonAbandoned {
			t.Fatalf("legacy=%v: pre-merge = %s (%s), want allow (abandoned)", legacy, got.Decision, got.Reason)
		}
		// A write about to happen on that branch is new work.
		if got := grade(CheckpointApplyStart); got.Reason != ReasonNeedsItem {
			t.Fatalf("legacy=%v: apply-start = %s (%s), want needs-item", legacy, got.Decision, got.Reason)
		}

		commit(t0.Add(time.Minute))
		if got := loadView(t, loc).StandingAnswer(id.CommonDir, id.Branch); got != AnswerNone {
			t.Fatalf("legacy=%v: answer after a new commit = %q, want none", legacy, got)
		}
		if got := grade(CheckpointPreMerge); got.Decision != DecisionAsk || got.Reason != ReasonNeedsItem {
			t.Fatalf("legacy=%v: after a new commit = %s (%s), want ask (needs-item)", legacy, got.Decision, got.Reason)
		}
	}
}

// Once the branch is gone nothing asks about it, so the abandoned row can be archived.
func TestCompactArchivesTheAbandonedRowOfADeletedBranch(t *testing.T) {
	loc, id, _ := answerRepo(t)
	answerLink(t, loc, id, "T-1")
	if _, _, err := AbandonBranchItem(loc, id.CommonDir, id.Branch, CheckpointArchiveClose, "cancelled", t0); err != nil {
		t.Fatal(err)
	}
	if report, _, err := Compact(loc, true, t0); err != nil || report.WorktreeMoved != 0 || report.TrackerMoved != 0 {
		t.Fatalf("live branch: report = %+v, err = %v, want the row kept", report, err)
	}
	for _, args := range [][]string{{"update-ref", "--no-deref", "HEAD", "main"}, {"update-ref", "-d", "refs/heads/feat/x"}} {
		if out, err := exec.Command("git", append([]string{"--git-dir", id.CommonDir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if report, _, err := Compact(loc, true, t0); err != nil || report.WorktreeMoved != 1 || report.TrackerMoved != 1 {
		t.Fatalf("deleted branch: report = %+v, err = %v, want the row archived", report, err)
	}
}

// The finding names the file and never sends the reader to a sync that repairs nothing.
func TestUnreadableLedgerFindingNamesTheFile(t *testing.T) {
	path := ledgerPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, storeErr := StoreAt(path).Load()
	got := Grade(Input{Checkpoint: CheckpointWorkStart, Binding: boundBinding(), Identity: availIdentity(), StoreErr: storeErr})
	if got.Doctor.Severity != SeverityError || !strings.Contains(got.Doctor.Message, path) || strings.Contains(got.Doctor.Message, "run ai-specs sync") {
		t.Fatalf("doctor = %+v, want an ERROR that names %s", got.Doctor, path)
	}
	if got.Doctor.Guidance != UnreadableAdvice(path) {
		t.Fatalf("guidance = %q, want the advice for %s", got.Doctor.Guidance, path)
	}
	advice := UnreadableAdvice("/a b/state.json")
	for _, want := range []string{"sync does not repair it", "Restore a copy of /a b/state.json", "mv '/a b/state.json' '/a b/state.json.broken'"} {
		if !strings.Contains(advice, want) {
			t.Errorf("advice %q lacks %q", advice, want)
		}
	}
}
