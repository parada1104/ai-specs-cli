package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/worktree-gate/ledger"
)

func setupS2ChangeRepo(t *testing.T, branchName string, withProductChange bool) (repo, common, home string) {
	t.Helper()
	repo, common, base := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, base, false)
	configureAutoOpenIntegration(t, repo)
	gitTest(t, repo, "add", "ai-specs/ai-specs.toml")
	gitTest(t, repo, "commit", "-qm", "configure integration")
	gitTest(t, repo, "checkout", "-qb", branchName)
	if withProductChange {
		if err := os.MkdirAll(filepath.Join(repo, "cmd", "app"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, "cmd", "app", "main.go"), []byte("package main\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		gitTest(t, repo, "add", "-A")
		gitTest(t, repo, "commit", "-qm", "product work")
	}
	home = t.TempDir()
	writeTrackerSnapshot(t, repo, home, "warn")
	return repo, common, home
}

func TestS2NoAutoOpenOnPRCreateObservePRAndPrePush(t *testing.T) {
	repo, common, home := setupS2ChangeRepo(t, "feat/no-auto", true)
	before := readLedgerBytes(t, common)

	// 1. pr_create hook: advisory stderr, zero rows created.
	input := `{"tool_name":"Bash","cwd":"` + repo + `","tool_input":{"command":"gh pr create --fill"}}`
	code, out, errout := runTrackerGate(t, home, repo, repo, input)
	if code != 0 || out != "" || !strings.Contains(errout, "needs-item") {
		t.Fatalf("pr_create = (%d, %q, %q), want advisory exit 0", code, out, errout)
	}
	if !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatal("pr_create hook must not auto-open rows in state.json")
	}

	// 2. --observe-pr: read-only, zero rows created.
	code, out, errout = runChangesTrackerCLI(t, home, "tracker", "--root", repo, "--observe-pr")
	if code != 0 || out != "" {
		t.Fatalf("--observe-pr = (%d, %q, %q), want exit 0", code, out, errout)
	}
	if !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatal("--observe-pr must not auto-open rows in state.json")
	}

	// 3. pre-push via changes prepush: zero rows created.
	head := strings.TrimSpace(worktreeGateGit(repo, "rev-parse", "HEAD"))
	t.Setenv("WORKTREE_FLOW_PRE_PUSH_RUNNING", "1")
	t.Setenv("TRACKER_LEDGER_MODE", "warn")
	stdin := strings.NewReader("HEAD " + head + " refs/heads/feat/no-auto 0000000000000000000000000000000000000000\n")
	var stdout, stderr bytes.Buffer
	code = runChangesPrepush(home, []string{"--root", repo}, stdin, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("prepush = (%d, %q, %q), want exit 0", code, stdout.String(), stderr.String())
	}
	if !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatal("pre-push must not auto-open rows in state.json")
	}
	file, _, err := ledger.LedgerAt(common).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Worktree.Items) != 0 || len(file.Tracker.Items) != 0 {
		t.Fatalf("expected 0 worktree and tracker rows, got worktree=%d tracker=%d", len(file.Worktree.Items), len(file.Tracker.Items))
	}
}

func TestS2PrePushAndPRCreateOnWorkstreamLeaveZeroRowsAndStaySilent(t *testing.T) {
	// Branch with no product changes and no plan/delta is a workstream.
	repo, common, home := setupS2ChangeRepo(t, "chore/audit-workstream", false)
	before := readLedgerBytes(t, common)

	// pre-push
	head := strings.TrimSpace(worktreeGateGit(repo, "rev-parse", "HEAD"))
	t.Setenv("WORKTREE_FLOW_PRE_PUSH_RUNNING", "1")
	t.Setenv("TRACKER_LEDGER_MODE", "warn")
	stdin := strings.NewReader("HEAD " + head + " refs/heads/chore/audit-workstream 0000000000000000000000000000000000000000\n")
	var stdout, stderr bytes.Buffer
	code := runChangesPrepush(home, []string{"--root", repo}, stdin, &stdout, &stderr)
	if code != 0 || stderr.String() != "" {
		t.Fatalf("workstream prepush = (%d, %q, %q), want exit 0 and silent stderr", code, stdout.String(), stderr.String())
	}
	if !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatal("pre-push on workstream must leave 0 rows in state.json")
	}

	// pr_create
	input := `{"tool_name":"Bash","cwd":"` + repo + `","tool_input":{"command":"gh pr create --fill"}}`
	code, out, errout := runTrackerGate(t, home, repo, repo, input)
	if code != 0 || out != "" || errout != "" {
		t.Fatalf("workstream pr_create = (%d, %q, %q), want silence", code, out, errout)
	}
	if !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatal("pr_create on workstream must leave 0 rows in state.json")
	}

	// --observe-pr
	code, out, errout = runChangesTrackerCLI(t, home, "tracker", "--root", repo, "--observe-pr")
	if code != 0 || out != "" || errout != "" {
		t.Fatalf("workstream --observe-pr = (%d, %q, %q), want silence", code, out, errout)
	}
	if !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatal("--observe-pr on workstream must leave 0 rows in state.json")
	}
}

func TestS2ChangesTrackerLinkPersistsStateAndProviderJSON(t *testing.T) {
	repo, common, home := setupS2ChangeRepo(t, "feat/snapshot", true)

	// Invalid provider-json values must fail closed before touching the store.
	before := readLedgerBytes(t, common)
	for _, bad := range []string{
		`{not-json`,
		`["array"]`,
		`"string"`,
		`123`,
		`null`,
		``,
	} {
		code, out, errout := runChangesTrackerCLI(t, home,
			"tracker", "--root", repo, "--link", "ROB-10", "--provider-json", bad)
		if code != 2 || out != "" || errout == "" {
			t.Fatalf("bad --provider-json %q = (%d, %q, %q), want exit 2", bad, code, out, errout)
		}
		if !bytes.Equal(before, readLedgerBytes(t, common)) {
			t.Fatalf("bad --provider-json %q mutated store", bad)
		}
	}

	// Flags without --link must fail closed.
	for _, args := range [][]string{
		{"tracker", "--root", repo, "--state", "In Progress"},
		{"tracker", "--root", repo, "--provider-json", `{"team":"ROB"}`},
		{"tracker", "--root", repo, "--link", "ROB-10", "--state", "   "},
	} {
		code, out, errout := runChangesTrackerCLI(t, home, args...)
		if code != 2 || out != "" || errout == "" {
			t.Fatalf("%v = (%d, %q, %q), want exit 2", args, code, out, errout)
		}
		if !bytes.Equal(before, readLedgerBytes(t, common)) {
			t.Fatalf("%v mutated store", args)
		}
	}

	// Valid --link with --state and --provider-json persists both fields.
	code, out, errout := runChangesTrackerCLI(t, home,
		"tracker", "--root", repo, "--link", "ROB-10", "--url", "https://linear.app/test/issue/ROB-10",
		"--state", "In Progress", "--provider-json", `{"team_key":"ROB","priority":2}`, "--json")
	if code != 0 || errout != "" || !strings.Contains(out, `"item":"ROB-10"`) {
		t.Fatalf("link with snapshot = (%d, %q, %q), want success", code, out, errout)
	}
	store := trackerLoadStore(t, common)
	if len(store.Items) != 1 {
		t.Fatalf("want 1 item, got %d", len(store.Items))
	}
	item := store.Items[0]
	if item.ItemID != "ROB-10" || item.State != "In Progress" {
		t.Fatalf("item = %+v, want ROB-10 / In Progress", item)
	}
	var meta map[string]any
	if err := json.Unmarshal(item.Provider, &meta); err != nil {
		t.Fatalf("provider raw = %q: %v", string(item.Provider), err)
	}
	if meta["team_key"] != "ROB" || meta["priority"] != float64(2) {
		t.Fatalf("provider meta = %+v, want team_key=ROB priority=2", meta)
	}
}
