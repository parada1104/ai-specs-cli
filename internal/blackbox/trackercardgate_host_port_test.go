package blackbox

// Port of tests/test_tracker_ledger_host.py (15 cases): the direct host mode of
// `ai-specs tracker-card-gate --root <root> --checkpoint pre-merge`, through the
// compiled binary. The Python file drove the retired bash script with a stub
// worktree-gate; the verb now grades in process, so the observable is the real
// advisory line on stderr.
//
// Python case -> Go test (or deletion):
//   test_the_python_lifecycle_host_is_gone            DELETED: vacuous, lib/ is gone (lesson 19)
//   test_pre_merge_grades_through_the_predicate       TestTrackerCardGateHostPreMergeGradesThroughTheBinary
//   test_retired_archive_close_checkpoint_is_a_usage_error
//                                                     DELETED: internal/cli TestTrackerCardGateStageAliasAndUsageErrors
//                                                     "retired checkpoint" (exit 2, exact text naming worktree-cleanup,
//                                                     ledger bytes unchanged)
//   test_stage_alias_maps_pre_merge                   TestTrackerCardGateHostStageAliasGradesPreMerge
//   test_retired_pre_archive_stage_is_a_usage_error   DELETED: same test, "retired stage" and "retired stage with pre-merge"
//   test_default_checkpoint_is_pre_merge              TestTrackerCardGateHostDefaultCheckpointIsPreMerge
//   test_root_is_required                             DELETED: same test, "missing root" (exit 2, exact text)
//   test_root_resolves_to_the_git_toplevel            TestTrackerCardGateHostRootResolvesToTheGitToplevel
//   test_block_verdict_reported_advisory_without_blocking
//                                                     DELETED: internal/cli TestTrackerCardGateViolatedCheckpointIsAdvisory
//                                                     (exit 0, "blocked at pre-merge", "Tracker advisory")
//   test_ask_without_tty_reports_pending_without_recording
//                                                     DELETED: internal/cli TestTrackerCardGateNeedsItemAskWithoutTerminalNamesTheCommands
//                                                     (exit 0, no-terminal text, no row written)
//   test_ask_identity_unavailable_reports_and_proceeds
//                                                     TestTrackerCardGateHostIdentityUnavailableReportsAndProceeds
//   test_gate_mode_off_skips_the_checkpoint           DELETED: internal/cli TestTrackerCardGateLedgerModeOffIsSilent
//   test_old_cli_warns_and_fails_open                 DELETED: script-only transport (stub gate), no Go analogue
//   test_missing_installed_cli_warns_and_fails_open   DELETED: script-only transport (no installed CLI), no Go analogue
//   test_host_mode_is_selected_by_argv_not_a_hook_payload
//                                                     TestTrackerCardGateHostArgvBeatsAPipedHookPayload
//
// Not carried: the Python "no terminal" substring of the ask line; the Go text is
// "continuing without blocking", pinned exactly by the internal/cli test above.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tchhRepo is a committed repository on main whose tracker witness is bound to
// a Trello provider, so a missing item is reported with the "card" noun.
func tchhRepo(t *testing.T) string {
	t.Helper()
	repo := filepath.Join(TempDir(t), "repo")
	WriteFile(t, filepath.Join(repo, "README.md"), "x\n")
	tlwGit(t, repo, "init", "-q", "-b", "main")
	tlwGit(t, repo, "config", "user.email", "t@t.t")
	tlwGit(t, repo, "config", "user.name", "t")
	tlwGit(t, repo, "add", "-A")
	tlwGit(t, repo, "commit", "-qm", "init")
	common := tlwCommonDir(repo)
	WriteFile(t, filepath.Join(common, "ai-specs", "ledger", "witness.json"),
		`{"v":1,"capability":"tracker","state":"bound","recipe_id":"trello-mcp-workflow",`+
			`"candidates":[],"written_at":"2026-09-13T00:00:00Z"}`)
	return repo
}

// tchhHost runs the host mode; the trailing project path the harness appends is
// suppressed because every call names --root itself.
func tchhHost(t *testing.T, mode, stdin string, args ...string) Result {
	t.Helper()
	return RunWith(t, "", Options{
		NoProjectPath: true,
		Stdin:         stdin,
		Env:           map[string]string{"TRACKER_LEDGER_MODE": mode},
	}, append([]string{"tracker-card-gate"}, args...)...)
}

// tchhNeedsItem is the warn-mode advisory the verb prints at checkpoint for a
// bound ledger with no item.
func tchhNeedsItem(root, checkpoint string) string {
	q := "'" + root + "'"
	return "tracker-card-gate: needs-item at " + checkpoint + " for main — create the tracker card and record it with " +
		"`ai-specs changes tracker --root " + q + " --checkpoint " + checkpoint + " --link <item-id>`, " +
		"or record the decline with `ai-specs changes tracker --root " + q + " --checkpoint " + checkpoint +
		" --skip` (Tracker advisory).\n"
}

func tchhWantAdvisory(t *testing.T, res Result, want string) {
	t.Helper()
	if res.Code != 0 || res.Stdout != "" || res.Stderr != want {
		t.Fatalf("host = (%d, %q, %q), want (0, %q, %q)", res.Code, res.Stdout, res.Stderr, "", want)
	}
}

func TestTrackerCardGateHostPreMergeGradesThroughTheBinary(t *testing.T) {
	repo := tchhRepo(t)
	res := tchhHost(t, "warn", "", "--root", repo, "--checkpoint", "pre-merge", "demo-change")
	tchhWantAdvisory(t, res, tchhNeedsItem(repo, "pre-merge"))
}

func TestTrackerCardGateHostStageAliasGradesPreMerge(t *testing.T) {
	repo := tchhRepo(t)
	res := tchhHost(t, "warn", "", "--root", repo, "--stage", "pre-merge")
	tchhWantAdvisory(t, res, tchhNeedsItem(repo, "pre-merge"))
}

func TestTrackerCardGateHostDefaultCheckpointIsPreMerge(t *testing.T) {
	repo := tchhRepo(t)
	res := tchhHost(t, "warn", "", "--root", repo)
	tchhWantAdvisory(t, res, tchhNeedsItem(repo, "pre-merge"))
}

func TestTrackerCardGateHostRootResolvesToTheGitToplevel(t *testing.T) {
	repo := tchhRepo(t)
	nested := filepath.Join(repo, "nested", "deeper")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	res := tchhHost(t, "warn", "", "--root", nested, "--checkpoint", "pre-merge")
	tchhWantAdvisory(t, res, tchhNeedsItem(repo, "pre-merge"))
	if strings.Contains(res.Stderr, "nested") {
		t.Fatalf("the advised root kept the nested path: %q", res.Stderr)
	}
}

func TestTrackerCardGateHostIdentityUnavailableReportsAndProceeds(t *testing.T) {
	repo := tchhRepo(t)
	tlwGit(t, repo, "checkout", "-q", "--detach")
	ledgerDir := filepath.Join(tlwCommonDir(repo), "ai-specs", "ledger")
	before, err := os.ReadDir(ledgerDir)
	if err != nil {
		t.Fatal(err)
	}
	res := tchhHost(t, "ask", "", "--root", repo, "--checkpoint", "pre-merge")
	want := "tracker-card-gate: pre-merge cannot be keyed (identity_unavailable); " +
		"reporting and proceeding without recording a decision.\n"
	if res.Code != 0 || res.Stdout != "" || res.Stderr != want {
		t.Fatalf("host = (%d, %q, %q), want (0, %q, %q)", res.Code, res.Stdout, res.Stderr, "", want)
	}
	// No decision is recorded: the ledger directory gained nothing.
	after, err := os.ReadDir(ledgerDir)
	if err != nil || len(after) != len(before) {
		t.Fatalf("ledger dir entries %d -> %d (err %v), want unchanged", len(before), len(after), err)
	}
}

func TestTrackerCardGateHostArgvBeatsAPipedHookPayload(t *testing.T) {
	repo := tchhRepo(t)
	payload := `{"event":"pre-tool-use","tool_name":"Edit","tool_input":{"file_path":"` +
		filepath.Join(repo, "lib", "foo.py") + `"},"cwd":"` + repo + `"}`
	res := tchhHost(t, "warn", payload, "--root", repo, "--checkpoint", "pre-merge")
	// The requested checkpoint wins: the line names pre-merge, never the
	// apply-start the piped Edit would have graded in hook mode.
	tchhWantAdvisory(t, res, tchhNeedsItem(repo, "pre-merge"))
	if strings.Contains(res.Stderr, "apply-start") {
		t.Fatalf("the piped payload graded apply-start: %q", res.Stderr)
	}
}
