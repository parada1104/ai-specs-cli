package cli

// The ledger QA of v1.2.0: `changes status`, `changes tracker` and `--coverage` read the
// same standing answer, and a ledger that cannot be read is never reported as empty.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/worktree-gate/ledger"
)

// answersRepo is a repository with a bound tracker, on feat/x with product work.
func answersRepo(t *testing.T) (repo string, run func(args ...string) (int, string, string)) {
	t.Helper()
	repo, _, home := setupS2ChangeRepo(t, "feat/x", true)
	manifest := filepath.Join(repo, "ai-specs", "ai-specs.toml")
	body, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	changesWrite(t, manifest, string(body)+
		"\n[recipes.tracker-flow]\nenabled = true\n[recipes.tracker-flow.config]\nprovider = \"trello\"\nledger_mode = \"ask\"\n")
	return repo, func(args ...string) (int, string, string) {
		t.Helper()
		return runChangesTrackerCLI(t, home, append([]string{args[0], "--root", repo}, args[1:]...)...)
	}
}

func answersWant(t *testing.T, step, out string, want, not []string) {
	t.Helper()
	for _, text := range want {
		if !strings.Contains(out, text) {
			t.Errorf("%s: output lacks %q:\n%s", step, text, out)
		}
	}
	for _, text := range not {
		if strings.Contains(out, text) {
			t.Errorf("%s: output must not say %q:\n%s", step, text, out)
		}
	}
}

func TestStatusAndCoverageAgreeOnTheStandingAnswer(t *testing.T) {
	_, run := answersRepo(t)
	for _, step := range []struct {
		name             string
		answer           []string
		status, coverage string
		notStatus        string
	}{
		{"skip first", []string{"tracker", "--skip"}, "no item bound, card: none (skipped)", "skip: feat/x", "opt-out"},
		{"skip to link", []string{"tracker", "--link", "T-1"}, "card: T-1\n", "link: feat/x", "skipped"},
		{"link to skip", []string{"tracker", "--skip"}, "card: none (skipped; was T-1)", "skip: feat/x", "opt-out"},
		{"the same link again", []string{"tracker", "--link", "T-1"}, "card: T-1\n", "link: feat/x", "skipped"},
	} {
		if code, stdout, stderr := run(step.answer...); code != 0 {
			t.Fatalf("%s = (%d, %q, %q)", step.name, code, stdout, stderr)
		}
		_, status, _ := run("status")
		answersWant(t, step.name+", status", status, []string{step.status}, []string{step.notStatus})
		_, coverage, _ := run("tracker", "--coverage")
		answersWant(t, step.name+", coverage", coverage, []string{step.coverage}, nil)
	}
}

func TestRepeatedSkipReportsNothingRecorded(t *testing.T) {
	repo, run := answersRepo(t)
	if _, stdout, _ := run("tracker", "--skip"); !strings.Contains(stdout, "recorded: skip\n") {
		t.Fatalf("first skip = %q", stdout)
	}
	before, err := os.ReadFile(targetLedger(repo))
	if err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run("tracker", "--skip")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "recorded: nothing\n") {
		t.Fatalf("second skip = (%d, %q, %q), want recorded: nothing", code, stdout, stderr)
	}
	if after, _ := os.ReadFile(targetLedger(repo)); string(after) != string(before) {
		t.Fatalf("the second skip rewrote the ledger:\n%s", after)
	}
}

func TestSecondLinkNamesTheReplacedItemAndAStaleDelivery(t *testing.T) {
	repo, run := answersRepo(t)
	run("tracker", "--link", "T-1")
	if code, _, stderr := deliveryRecord(t, repo, "--branch", "feat/x", "--provider", "github"); code != 0 {
		t.Fatalf("delivery record = (%d, %q)", code, stderr)
	}

	code, stdout, stderr := run("tracker", "--link", "T-2")
	if code != 0 {
		t.Fatalf("second link = (%d, %q, %q)", code, stdout, stderr)
	}
	answersWant(t, "stdout", stdout, []string{"recorded: link\n", "replaced: T-1 replaced by T-2\n"}, nil)
	answersWant(t, "stderr", stderr, []string{"the delivery record of feat/x still names T-1", "--tracker-item 'T-2'"}, nil)

	if code, _, stderr := deliveryRecord(t, repo, "--branch", "feat/x", "--tracker-item", "T-2"); code != 0 {
		t.Fatalf("delivery record = (%d, %q)", code, stderr)
	}
	_, stdout, stderr = run("tracker", "--link", "T-3", "--json")
	answersWant(t, "json", stdout, []string{`"replaced":"T-2"`}, nil)
	answersWant(t, "json stderr", stderr, []string{"still names T-2"}, nil)
	deliveryRecord(t, repo, "--branch", "feat/x", "--tracker-item", "T-3")
	if _, stdout, stderr = run("tracker", "--link", "T-3"); stderr != "" || strings.Contains(stdout, "replaced") {
		t.Fatalf("the same link again = (%q, %q), want no notice", stdout, stderr)
	}
}

func TestAbandonedBranchIsNotAskedForAnItem(t *testing.T) {
	repo, run := answersRepo(t)
	run("tracker", "--link", "T-1")
	if code, stdout, stderr := run("tracker", "--abandon", "--reason", "cancelled"); code != 0 {
		t.Fatalf("abandon = (%d, %q, %q)", code, stdout, stderr)
	}
	_, stdout, _ := run("next")
	answersWant(t, "next", stdout, []string{"nothing — the work is closed"}, nil)
	_, stdout, _ = run("tracker")
	answersWant(t, "tracker", stdout, []string{"verdict: allow (abandoned)"}, []string{"needs-item"})
	_, stdout, _ = run("tracker", "--coverage")
	answersWant(t, "coverage", stdout, []string{"abandoned: feat/x\n", "missing=0", "abandoned=1"}, []string{"missing: feat/x"})

	gitTest(t, repo, "commit", "-q", "--allow-empty", "-m", "back to work")
	_, stdout, _ = run("tracker")
	answersWant(t, "tracker after a commit", stdout, []string{"(needs-item)"}, nil)
	_, stdout, _ = run("tracker", "--coverage")
	answersWant(t, "coverage after a commit", stdout, []string{"missing: feat/x"}, []string{"abandoned"})
	_, stdout, _ = run("status")
	answersWant(t, "status after a commit", stdout, []string{"phase:    open"}, nil)
}

// Git works and the branch is linked: only the ledger file is damaged.
func TestStatusTellsAnUnreadableLedgerFromAMissingRepository(t *testing.T) {
	repo, run := answersRepo(t)
	run("tracker", "--link", "T-1")
	path := targetLedger(repo)
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := run("status")
	if code != 3 || !strings.Contains(stderr, "cannot read the ledger for "+path) {
		t.Fatalf("status = (%d, %q), want 3 and the file that failed", code, stderr)
	}
	answersWant(t, "status", stdout, []string{
		"worktree: feat/x, base ",
		"phase:    unknown — the ledger file cannot be read",
		"tracker:  card: unknown (the ledger file cannot be read)",
		"delivery: unknown (the ledger file cannot be read)",
		"a recorded target cannot be read",
		"next:     repair the ledger file: ai-specs sync does not repair it",
		path,
	}, []string{"git cannot name", "not a Git repository", "card: none"})

	code, stdout, _ = run("status", "--json")
	report := statusDecodeReport(t, stdout)
	if card := statusFactNamed(report.Tracker, "card"); code != 3 || card == nil || card.Known {
		t.Fatalf("json = (%d, card %+v), want an unknown card", code, card)
	}
	_, stdout, _ = run("next")
	answersWant(t, "next", stdout, []string{"repair the ledger file", "unknown: ledger-row: the ledger could not be read"},
		[]string{"unknown: checkout"})
	if raw, _ := os.ReadFile(path); string(raw) != "{broken" {
		t.Fatalf("the damaged ledger was rewritten: %q", raw)
	}
}

func TestDeliveryRecordSaysWhenItClearsTheMerge(t *testing.T) {
	root := deliveryFixture(t)
	deliveryRecord(t, root, "--branch", "feat/x", "--approved-sha", deliveryShaA, "--merged-sha", deliveryShaB)
	for _, change := range [][]string{{"--approved-sha", deliveryShaB}, {"--pr-url", "https://github.com/acme/app/pull/8"}} {
		code, stdout, stderr := deliveryRecord(t, root, append([]string{"--branch", "feat/x"}, change...)...)
		if code != 0 || stdout != "delivery: recorded feat/x\n" {
			t.Fatalf("%v = (%d, %q)", change, code, stdout)
		}
		answersWant(t, change[0], stderr, []string{"merged_sha cleared (it was " + deliveryShaB + ")", "record it again with --merged-sha"}, nil)
		if _, _, stderr = deliveryRecord(t, root, append([]string{"--branch", "feat/x"}, change...)...); stderr != "" {
			t.Fatalf("nothing left to clear, but stderr = %q", stderr)
		}
		deliveryRecord(t, root, "--branch", "feat/x", "--merged-sha", deliveryShaB)
	}
	_, help, _ := deliveryRecord(t, root, "--help")
	answersWant(t, "help", help, []string{"clears merged_sha"}, nil)
}

// doctor names the damaged file and does not send anyone to a sync that repairs nothing.
func TestDoctorAdviceForAnUnreadableLedger(t *testing.T) {
	repo, _ := answersRepo(t)
	path := targetLedger(repo)
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	bin := filepath.Join(home, "dist", "ai-specs")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/ai-specs").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	var stdout, stderr strings.Builder
	code := Run([]string{"doctor", repo}, home, strings.NewReader(""), &stdout, &stderr)
	line := ""
	for _, candidate := range strings.Split(stdout.String(), "\n") {
		if strings.Contains(candidate, "tracker-ledger") {
			line += candidate + "\n"
		}
	}
	if code == 0 || line == "" {
		t.Fatalf("doctor = (%d, %q, %q), want the ledger error", code, stdout.String(), stderr.String())
	}
	answersWant(t, "doctor", stdout.String(), []string{path, ledger.UnreadableAdvice(path)}, nil)
}

// sync says that the ledger is damaged and leaves the file as it was; a good ledger, no
// ledger and no repository print nothing, and looking creates nothing.
func TestSyncLineForAnUnreadableLedger(t *testing.T) {
	if line := unreadableLedgerLine(t.TempDir()); line != "" {
		t.Fatalf("no repository: %q", line)
	}
	root := deliveryFixture(t)
	path := targetLedger(root)
	if line := unreadableLedgerLine(root); line != "" {
		t.Fatalf("no ledger: %q", line)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("looking created a ledger: %v", err)
	}
	for body, warns := range map[string]bool{`{"v":2}`: false, "{broken": true, "": true, `{"v":99}`: true} {
		changesWrite(t, path, body)
		line := unreadableLedgerLine(root)
		if warns != (line != "") || (warns && (!strings.Contains(line, path) || !strings.Contains(line, "It was left as it is"))) {
			t.Fatalf("ledger %q: line = %q", body, line)
		}
		if after, _ := os.ReadFile(path); string(after) != body {
			t.Fatalf("ledger %q was rewritten: %q", body, after)
		}
	}
}
