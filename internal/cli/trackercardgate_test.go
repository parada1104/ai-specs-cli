package cli

// Port parity for `ai-specs tracker-card-gate` (cli-served-recipes T6, S3/F2):
// the retired catalog/recipes/trello-mcp-workflow/hooks/tracker-card-gate.sh is
// now the CLI verb, so these tests pin the shell host's exit codes and message
// bytes, in both of the modes it served.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-specs.dev/ai-specs/internal/projectcache"
	"ai-specs.dev/worktree-gate/ledger"
)

// trackerGateFixtureRepo creates a committed repository on main and returns it
// with the ledger common dir and branch identity.
func trackerGateFixtureRepo(t *testing.T) (repo, common, branch string) {
	t.Helper()
	return trackerGateRepoAt(t, newGateFixture(t))
}

// trackerGateRepoAt is the same fixture for a repository the caller created, so a
// test can grade a checkout whose path needs shell quoting.
func trackerGateRepoAt(t *testing.T, repo string) (repoRoot, common, branch string) {
	t.Helper()
	commonDir := gitOutput(t, repo, "rev-parse", "--git-common-dir")
	if !filepath.IsAbs(commonDir) {
		commonDir = filepath.Join(repo, commonDir)
	}
	return repo, sharedRealPath(commonDir), gitOutput(t, repo, "symbolic-ref", "--quiet", "--short", "HEAD")
}

// trackerGateNewRepoAt creates a committed repository at dir.
func trackerGateNewRepoAt(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitTest(t, dir, "init", "-b", "main")
	gitTest(t, dir, "config", "user.email", "test@example.invalid")
	gitTest(t, dir, "config", "user.name", "test")
	gitTest(t, dir, "commit", "--allow-empty", "-m", "initial")
	return dir
}

func sharedRealPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return path
}

// bindTrackerLedger writes the tracker witness and, when withItem is set, the
// open provider-backed item that satisfies a checkpoint.
func bindTrackerLedger(t *testing.T, common, branch string, withItem bool) {
	t.Helper()
	witness := ledger.WitnessPath(common)
	if err := os.MkdirAll(filepath.Dir(witness), 0o755); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]any{
		"v": 1, "capability": "tracker", "state": "bound",
		"recipe_id": "tracker-flow", "candidates": []string{},
		"written_at": "2026-09-13T00:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(witness, body, 0o600); err != nil {
		t.Fatal(err)
	}
	// One ledger file, one section per capability (L14): the open lifecycle in the
	// worktree section, the provider record and its open decision in the tracker
	// section, joined by the id both rows carry.
	path := ledger.StorePath(common)
	file := ledger.EmptyLedger()
	if withItem {
		stamp := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
		ident := ledger.ItemIdentity{CommonDir: common, Branch: branch}
		id := ledger.NewItemID(ident.Key(), stamp)
		file.Worktree.Items = append(file.Worktree.Items, ledger.WorktreeItem{
			ID: id, Identity: ident, Status: ledger.StatusOpen, Decisions: []ledger.WorktreeDecision{}})
		file.Tracker.Items = append(file.Tracker.Items, ledger.Item{
			ID: id, Identity: ident, ItemID: "card-1", ProviderID: "tracker-flow",
			Decisions: []ledger.Decision{{At: stamp, Kind: ledger.DecisionOpen}}})
	}
	if _, err := ledger.StoreAt(path).Save(file, ledger.SectionWorktree, ledger.SectionTracker, ledger.SectionPlan); err != nil {
		t.Fatal(err)
	}
}

// trackerAddOpenRow appends a second open lifecycle row to the bound ledger, so a
// test can produce the two-open-rows disagreement the ledger reports as a
// conflict without any markdown evidence.
func trackerAddOpenRow(t *testing.T, common, branch, itemID, stamp string) {
	t.Helper()
	path := ledger.StorePath(common)
	file, _, err := ledger.StoreAt(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	ident := ledger.ItemIdentity{CommonDir: common, Branch: branch}
	id := ledger.NewItemID(ident.Key(), stamp)
	file.Worktree.Items = append(file.Worktree.Items, ledger.WorktreeItem{
		ID: id, Identity: ident, Status: ledger.StatusOpen, Decisions: []ledger.WorktreeDecision{}})
	file.Tracker.Items = append(file.Tracker.Items, ledger.Item{
		ID: id, Identity: ident, ItemID: itemID, ProviderID: "tracker-flow",
		Decisions: []ledger.Decision{{At: stamp, Kind: ledger.DecisionOpen}}})
	if _, err := ledger.StoreAt(path).Save(file, ledger.SectionWorktree, ledger.SectionTracker, ledger.SectionPlan); err != nil {
		t.Fatal(err)
	}
}

// writeTrackerSnapshot publishes the sync snapshot the verb reads (S2).
func writeTrackerSnapshot(t *testing.T, repo, home, mode string) {
	t.Helper()
	snapshot := projectcache.RuntimeSnapshot{
		GateMode: "always", GateScope: "auto", RepoTopology: "auto",
		Protected: "main development", WorktreesDir: ".worktrees",
		IntegrationBranch: "main", TrackerGateMode: mode,
		AutoRemoveMerged: true, AutoRemoveMergedSet: true,
	}
	if _, err := projectcache.WriteRuntimeSnapshot(repo, home, snapshot); err != nil {
		t.Fatal(err)
	}
}

// runTrackerGate drives the verb as the renderers wire it: no arguments, one
// event on stdin, the installing project's root exported.
func runTrackerGate(t *testing.T, home, projectRoot, cwd, input string) (int, string, string) {
	t.Helper()
	t.Setenv("AI_SPECS_PROJECT_ROOT", projectRoot)
	t.Setenv("AI_SPECS_HOOK_AGENT", "claude")
	t.Chdir(cwd)
	var stdout, stderr strings.Builder
	code := Run([]string{"tracker-card-gate"}, home, strings.NewReader(input), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// runTrackerGateHost drives the direct host mode the merge skills and this
// repository's AGENTS.md document.
func runTrackerGateHost(t *testing.T, home string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr strings.Builder
	code := Run(append([]string{"tracker-card-gate"}, args...), home, strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func trackerBlockedMessage(checkpoint, reason string) string {
	return "tracker-card-gate: blocked at " + checkpoint + " — " + reason +
		" (Tracker advisory: reported, not enforced).\n"
}

// trackerLoadStore reads the tracker section of the ledger the fixture bound.
func trackerLoadStore(t *testing.T, common string) ledger.Store {
	t.Helper()
	file, _, err := ledger.LedgerAt(common).Load()
	if err != nil {
		t.Fatal(err)
	}
	return file.Tracker
}

// An event with no path and no gated shell command is never graded: exit 0,
// nothing on either stream.
func TestTrackerCardGateNoCardInEventIsSilent(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "always")
	for _, input := range []string{
		`{"tool_name":"Read","cwd":"` + repo + `","tool_input":{"file_path":""}}`,
		`{"tool_name":"Bash","cwd":"` + repo + `","tool_input":{"command":"git status"}}`,
		`not json at all`,
	} {
		code, stdout, stderr := runTrackerGate(t, home, repo, repo, input)
		if code != 0 || stdout != "" || stderr != "" {
			t.Fatalf("event %s = (%d, %q, %q), want silence", input, code, stdout, stderr)
		}
	}
}

// A production path write is graded at apply-start: a bound ledger with no card
// reports the block and still allows the write (advisory, exit 0).
func TestTrackerCardGatePathWriteWithoutCardIsAdvisory(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "always")
	input := `{"tool_name":"Write","cwd":"` + repo + `","tool_input":{"file_path":"lib/app.go"}}`
	code, stdout, stderr := runTrackerGate(t, home, repo, repo, input)
	want := trackerBlockedMessage("apply-start", "needs-item")
	if code != 0 || stdout != "" || stderr != want {
		t.Fatalf("gate = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "", want)
	}
	if store := trackerLoadStore(t, common); len(store.Items) != 0 {
		t.Fatalf("a card-less grade wrote %d rows, want 0", len(store.Items))
	}
}

// A satisfied checkpoint (the open card satisfies it) grades allow and says
// nothing, in hook and direct host mode alike.
func TestTrackerCardGateSatisfiedCheckpointIsSilent(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, true)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "always")
	input := `{"tool_name":"Edit","cwd":"` + repo + `","tool_input":{"file_path":"lib/app.go"}}`
	if code, stdout, stderr := runTrackerGate(t, home, repo, repo, input); code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("hook = (%d, %q, %q), want silence", code, stdout, stderr)
	}
	if store := trackerLoadStore(t, common); len(store.Items) != 1 {
		t.Fatalf("a satisfied grade wrote %d rows, want the single existing row", len(store.Items))
	}
	for _, args := range [][]string{
		{"--root", repo, "--checkpoint", "pre-merge"},
		{"--root", repo, "--stage", "pre-merge"},
	} {
		if code, stdout, stderr := runTrackerGateHost(t, home, args...); code != 0 || stdout != "" || stderr != "" {
			t.Fatalf("host %v = (%d, %q, %q), want silence", args, code, stdout, stderr)
		}
	}
}

// A violated checkpoint reports the same block line the shell host printed, and
// the direct host mode still exits 0.
func TestTrackerCardGateViolatedCheckpointIsAdvisory(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "always")
	code, stdout, stderr := runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge")
	want := trackerBlockedMessage("pre-merge", "needs-item")
	if code != 0 || stdout != "" || stderr != want {
		t.Fatalf("host = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "", want)
	}
}

// `--stage pre-merge` is the retained alias for `--checkpoint pre-merge`. The
// `archive-close` host alias is retired (T10, S1/S9): tracker item closure is
// recorded by `ai-specs worktree-cleanup` after the merge, so the host refuses
// both spellings instead of grading a duplicate checkpoint.
func TestTrackerCardGateStageAliasAndUsageErrors(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "always")
	usage := "usage: ai-specs tracker-card-gate --root <project-root> " +
		"[--checkpoint pre-merge | --stage pre-merge] [slug]\n"
	retired := "tracker item closure is recorded by `ai-specs worktree-cleanup` after the merge"
	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "missing root", args: []string{"--checkpoint", "pre-merge"},
			want: "tracker-card-gate: --root is required for the direct host mode\n" + usage},
		{name: "invalid checkpoint", args: []string{"--root", repo, "--checkpoint", "bogus"},
			want: "tracker-card-gate: invalid --checkpoint 'bogus'\n" + usage},
		{name: "invalid stage", args: []string{"--root", repo, "--stage", "bogus"},
			want: "tracker-card-gate: invalid --stage 'bogus'\n" + usage},
		{name: "unknown option", args: []string{"--root", repo, "--bogus"},
			want: "tracker-card-gate: unknown option '--bogus'\n" + usage},
		{name: "unexpected argument", args: []string{"--root", repo, "one", "two"},
			want: "tracker-card-gate: unexpected argument 'two'\n" + usage},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runTrackerGateHost(t, home, tc.args...)
			if code != 2 || stdout != "" || stderr != tc.want {
				t.Fatalf("host = (%d, %q, %q), want (2, %q, %q)", code, stdout, stderr, "", tc.want)
			}
		})
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{name: "retired checkpoint", args: []string{"--root", repo, "--checkpoint", "archive-close"},
			want: "tracker-card-gate: --checkpoint archive-close is retired: " + retired + "\n" + usage},
		{name: "retired stage", args: []string{"--root", repo, "--stage", "pre-archive"},
			want: "tracker-card-gate: --stage pre-archive is retired: " + retired + "\n" + usage},
		{name: "retired stage with pre-merge", args: []string{"--root", repo, "--checkpoint", "pre-merge", "--stage", "pre-archive"},
			want: "tracker-card-gate: --stage pre-archive is retired: " + retired + "\n" + usage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := readLedgerBytes(t, common)
			code, stdout, stderr := runTrackerGateHost(t, home, tc.args...)
			if code != 2 || stdout != "" || stderr != tc.want {
				t.Fatalf("host = (%d, %q, %q), want (2, %q, %q)", code, stdout, stderr, "", tc.want)
			}
			if after := readLedgerBytes(t, common); !bytes.Equal(before, after) {
				t.Fatalf("a retired checkpoint alias rewrote the ledger")
			}
		})
	}
}

// The host mode resolves the root through git and fails open when it is not a
// work tree.
func TestTrackerCardGateHostWithoutGitWorkTreeFailsOpen(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	code, stdout, stderr := runTrackerGateHost(t, home, "--root", dir, "--checkpoint", "pre-merge")
	want := "tracker-card-gate: no git work tree at '" + dir + "'; failing open\n"
	if code != 0 || stdout != "" || stderr != want {
		t.Fatalf("host = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "", want)
	}
}

// The planning trees and the agent's own config are never graded, and a path
// outside the repository is not a production write.
func TestTrackerCardGateIgnoresPlanningAndAgentConfig(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "always")
	outside := filepath.Join(t.TempDir(), "lib", "app.go")
	for _, target := range []string{
		"openspec/changes/x/proposal.md",
		"odd/tasks/x.md",
		".claude/settings.json",
		".claude/hooks/guard.sh",
		outside,
	} {
		input := `{"tool_name":"Write","cwd":"` + repo + `","tool_input":{"file_path":"` + target + `"}}`
		if code, stdout, stderr := runTrackerGate(t, home, repo, repo, input); code != 0 || stdout != "" || stderr != "" {
			t.Fatalf("path %s = (%d, %q, %q), want silence", target, code, stdout, stderr)
		}
	}
}

// The one product predicate replaced the retired folder list (T10, S1/S9): a
// product path the old `lib catalog bin src` list never named is graded at
// apply-start, and a planning path under odd/ is not.
func TestTrackerCardGateGradesProductPathsOutsideTheOldFolderList(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "always")
	for _, target := range []string{"internal/x.go", "docs/readme.md", "cmd/ai-specs/main.go"} {
		input := `{"tool_name":"Write","cwd":"` + repo + `","tool_input":{"file_path":"` + target + `"}}`
		code, stdout, stderr := runTrackerGate(t, home, repo, repo, input)
		want := trackerBlockedMessage("apply-start", "needs-item")
		if code != 0 || stdout != "" || stderr != want {
			t.Fatalf("path %s = (%d, %q, %q), want (0, %q, %q)", target, code, stdout, stderr, "", want)
		}
	}
}

// A `gh pr create` shell command is graded at pr-review.
func TestTrackerCardGateShellPRCreateGradesPrReview(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "always")
	input := `{"tool_name":"Bash","cwd":"` + repo + `","tool_input":{"command":"gh pr create --fill"}}`
	code, stdout, stderr := runTrackerGate(t, home, repo, repo, input)
	want := trackerBlockedMessage("pr-review", "needs-item")
	if code != 0 || stdout != "" || stderr != want {
		t.Fatalf("gate = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "", want)
	}
}

// The gate mode hint comes from the sync snapshot: `off` skips the checkpoint
// before grading, and the shell host discarded the predicate's own skip notice,
// so the verb is silent for the same input.
func TestTrackerCardGateReadsGateModeFromSnapshot(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "off")
	code, stdout, stderr := runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge")
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("host = (%d, %q, %q), want silence at off", code, stdout, stderr)
	}
}

// A dormant ledger never writes a row.
func TestTrackerCardGateApplyStartDormantWritesNothing(t *testing.T) {
	repo, common, _ := trackerGateFixtureRepo(t)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "warn")

	input := `{"tool_name":"Write","cwd":"` + repo + `","tool_input":{"file_path":"lib/app.go"}}`
	code, stdout, stderr := runTrackerGate(t, home, repo, repo, input)
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("gate = (%d, %q, %q), want silence", code, stdout, stderr)
	}
	// A dormant grade writes no ledger at all.
	if _, err := os.Stat(ledger.StorePath(common)); !os.IsNotExist(err) {
		t.Fatalf("dormant grade wrote a ledger: %v", err)
	}
}

// A missing card in warn mode is no longer silent: the actionable needs-item
// line names the checkpoint and identity even though the decision is allow
// (S5, T4 regression).
func TestTrackerCardGateApplyStartWithoutCardReportsNeedsItemInWarnMode(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	// The legacy warn posture is now an explicit answer, not the default (T9).
	t.Setenv("TRACKER_LEDGER_MODE", "warn")
	writeTrackerSnapshot(t, repo, home, "warn")

	input := `{"tool_name":"Write","cwd":"` + repo + `","tool_input":{"file_path":"lib/app.go"}}`
	code, stdout, stderr := runTrackerGate(t, home, repo, repo, input)
	want := "tracker-card-gate: needs-item at apply-start for " + branch +
		" — create the tracker card and record it with `ai-specs changes tracker --root '" + sharedRealPath(repo) +
		"' --checkpoint apply-start --link <item-id>`, or record the decline with `ai-specs changes tracker --root '" +
		sharedRealPath(repo) + "' --checkpoint apply-start --skip` (Tracker advisory).\n"
	if code != 0 || stdout != "" || stderr != want {
		t.Fatalf("gate = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "", want)
	}
	if store := trackerLoadStore(t, common); len(store.Items) != 0 {
		t.Fatalf("a card-less grade wrote %d rows, want 0", len(store.Items))
	}
}

// The same needs-item line is reported at the review checkpoints, so a missing
// row is visible where the merge skills grade (S5).
func TestTrackerCardGateReviewCheckpointReportsNeedsItemInWarnMode(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	// The legacy warn posture is now an explicit answer, not the default (T9).
	t.Setenv("TRACKER_LEDGER_MODE", "warn")
	writeTrackerSnapshot(t, repo, home, "warn")
	code, stdout, stderr := runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge")
	want := "tracker-card-gate: needs-item at pre-merge for " + branch +
		" — create the tracker card and record it with `ai-specs changes tracker --root '" + sharedRealPath(repo) +
		"' --checkpoint pre-merge --link <item-id>`, or record the decline with `ai-specs changes tracker --root '" +
		sharedRealPath(repo) + "' --checkpoint pre-merge --skip` (Tracker advisory).\n"
	if code != 0 || stdout != "" || stderr != want {
		t.Fatalf("host = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "", want)
	}
}

// L3 (R1-unquoted-root-in-advice): the advised command quotes the root, so a
// checkout path containing a space stays one copyable command.
func TestTrackerCardGateQuotesTheAdvisedRoot(t *testing.T) {
	repo, common, branch := trackerGateRepoAt(t, trackerGateNewRepoAt(t, filepath.Join(t.TempDir(), "plan ning")))
	root := sharedRealPath(repo)
	if !strings.Contains(root, " ") {
		t.Fatalf("fixture root %q carries no space", root)
	}
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	t.Setenv("TRACKER_LEDGER_MODE", "warn")
	writeTrackerSnapshot(t, repo, home, "warn")

	code, stdout, stderr := runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge")
	want := "tracker-card-gate: needs-item at pre-merge for " + branch +
		" — create the tracker card and record it with `ai-specs changes tracker --root '" + root +
		"' --checkpoint pre-merge --link <item-id>`, or record the decline with `ai-specs changes tracker --root '" +
		root + "' --checkpoint pre-merge --skip` (Tracker advisory).\n"
	if code != 0 || stdout != "" || stderr != want {
		t.Fatalf("host = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "", want)
	}
}

// A change with no planning document keeps the generic needs-item line, which
// names the CLI verb instead of a markdown section: the change-to-item link is
// the recorded ledger row, never a text in a plan (T10, S1/S9).
func TestTrackerCardGateWithoutAnyDocumentKeepsTheGenericLine(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	// The legacy warn posture is now an explicit answer, not the default (T9).
	t.Setenv("TRACKER_LEDGER_MODE", "warn")
	writeTrackerSnapshot(t, repo, home, "warn")

	code, stdout, stderr := runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge")
	want := "tracker-card-gate: needs-item at pre-merge for " + branch +
		" — create the tracker card and record it with `ai-specs changes tracker --root '" + sharedRealPath(repo) +
		"' --checkpoint pre-merge --link <item-id>`, or record the decline with `ai-specs changes tracker --root '" +
		sharedRealPath(repo) + "' --checkpoint pre-merge --skip` (Tracker advisory).\n"
	if code != 0 || stdout != "" || stderr != want {
		t.Fatalf("host = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "", want)
	}
}

// A `## Tracker` card in a plan binds nothing (T10, S1/S9): the md text is not a
// link, so apply-start still reports needs-item and the ledger stays untouched.
func TestTrackerCardGateIgnoresAPlanTrackerSection(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "warn")
	gitTest(t, repo, "checkout", "-q", "-b", "feat/odd-demo")
	if err := os.MkdirAll(filepath.Join(repo, ".git", "gentle-ai"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "odd", "tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "odd", "tasks", "odd-demo.md"),
		[]byte("## Tracker\n- **card_id**: `card-odd`\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	input := `{"tool_name":"Write","cwd":"` + repo + `","tool_input":{"file_path":"lib/app.go"}}`
	code, stdout, stderr := runTrackerGate(t, home, repo, repo, input)
	want := "  local: (unavailable)\n  remote: (unavailable)\n  code: (unavailable)\n" +
		"  git: (unavailable)\n  choices: exempt, continue\n" +
		"tracker-card-gate: needs-item at apply-start for odd-demo: create the tracker card, then " +
		"record it with `ai-specs changes tracker --root '" + sharedRealPath(repo) + "' --checkpoint apply-start --link <item-id>`, " +
		"or record the decline with `ai-specs changes tracker --root '" + sharedRealPath(repo) + "' --checkpoint apply-start --skip` " +
		"(Tracker advisory, continuing without blocking).\n"
	if code != 0 || stdout != "" || stderr != want {
		t.Fatalf("gate = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "", want)
	}
	if store := trackerLoadStore(t, common); len(store.Items) != 0 {
		t.Fatalf("an md card wrote %d rows, want 0", len(store.Items))
	}
}
