// Ported from tests/test_worktree_cleanup.py lines 1-709 (slice 12F): the shell
// launcher, enablement and the merge-proof matrix. Lines 712-1274 (fetch, dual
// remote, submodule scope, ledger) belong to slice 12G.
//
// Every case runs the REAL catalog launcher templates/worktree-cleanup.sh. Its
// installed CLI is a tiny fake that answers `--version` and otherwise forwards to
// `<built ai-specs> worktree-gate`, exactly as the Python harness did, so the
// launcher's own contract and the Go merge proofs are exercised together.
//
// Not ported, pinned by the gate module (catalog/recipes/worktree-flow/gate/runner):
//   - test_disabled_recipe_cleans_nothing (3 manifests): TestCleanupDoesNothingWhenWorktreeFlowIsNotEnabled
//   - test_missing_manifest_fails_closed, test_unreadable_manifest_fails_closed:
//     TestCleanupFailsClosedWithoutUsableManifest
//   - test_enabled_recipe_cleans_and_prints_no_notice: TestCleanupRemovesMergedWorktreeWhenEnabled
//   - test_disabled_main_manifest_wins_from_linked_checkout: TestCleanupDisabledMainManifestWinsFromLinkedCheckout
//   - test_preserves_reverted_multi_commit_squash: TestCleanupPatchProofRejectsRevertedSquash
//   - test_preserves_newline_pathname_worktree: TestCleanupPreservesNewlinePathInTreeProof
//   - test_preserves_detached_worktree_under_configured_directory: TestSubprocessCleanupContract
package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const wtCleanPortEnabledManifest = "[recipes.worktree-flow]\nenabled = true\n"

func wtCleanPortLauncher() string {
	return filepath.Join(repoRoot, "catalog", "recipes", "worktree-flow", "templates", "worktree-cleanup.sh")
}

func wtCleanPortGitEnv() []string {
	return []string{"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t"}
}

// wtCleanPortGitRaw runs git and returns its exit code and stdout.
func wtCleanPortGitRaw(t *testing.T, dir string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), wtCleanPortGitEnv()...)
	out, err := cmd.Output()
	if err == nil {
		return 0, string(out)
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), string(out)
	}
	t.Fatalf("git %v: %v", args, err)
	return -1, ""
}

func wtCleanPortGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	code, out := wtCleanPortGitRaw(t, dir, args...)
	if code != 0 {
		t.Fatalf("git %v in %s exited %d", args, dir, code)
	}
	return out
}

// wtCleanPortRepo is a main checkout whose manifest enables worktree-flow, with
// `.worktrees/` ignored. Cleanup is destructive, so it runs only where that holds.
func wtCleanPortRepo(t *testing.T) string {
	t.Helper()
	repo := filepath.Join(TempDir(t), "repo")
	mustMkdir(t, repo)
	wtCleanPortGit(t, repo, "init", "-q", "-b", "main")
	WriteFile(t, filepath.Join(repo, "README.md"), "base\n")
	WriteFile(t, filepath.Join(repo, ".gitignore"), ".worktrees/\n")
	WriteFile(t, filepath.Join(repo, "ai-specs", "ai-specs.toml"), wtCleanPortEnabledManifest)
	wtCleanPortGit(t, repo, "add", "-A")
	wtCleanPortGit(t, repo, "commit", "-qm", "init")
	return repo
}

func wtCleanPortAddWorktree(t *testing.T, repo, branch string) string {
	t.Helper()
	wt := filepath.Join(repo, ".worktrees", branch)
	wtCleanPortGit(t, repo, "worktree", "add", "-q", "-b", branch, wt, "main")
	return wt
}

// wtCleanPortCommit writes one file and commits it in dir.
func wtCleanPortCommit(t *testing.T, dir, name, body, msg string) {
	t.Helper()
	WriteFile(t, filepath.Join(dir, name), body)
	wtCleanPortGit(t, dir, "add", "-A")
	wtCleanPortGit(t, dir, "commit", "-qm", msg)
}

// wtCleanPortMergedBranch leaves a linked worktree whose branch is regular-merged into main.
func wtCleanPortMergedBranch(t *testing.T, repo, branch string) string {
	t.Helper()
	wt := wtCleanPortAddWorktree(t, repo, branch)
	wtCleanPortCommit(t, wt, "f.txt", "x\n", "work")
	wtCleanPortGit(t, repo, "merge", "-q", "--no-ff", "-m", "merge", branch)
	return wt
}

func wtCleanPortBranches(t *testing.T, repo string) []string {
	t.Helper()
	return strings.Fields(wtCleanPortGit(t, repo, "branch", "--format=%(refname:short)"))
}

func wtCleanPortWantPreserved(t *testing.T, repo, wt, branch string) {
	t.Helper()
	if _, err := os.Stat(wt); err != nil {
		t.Errorf("cleanup must not remove %s: %v", branch, err)
	}
	if !slices.Contains(wtCleanPortBranches(t, repo), branch) {
		t.Errorf("cleanup must not delete the local branch %s", branch)
	}
}

func wtCleanPortWantExists(t *testing.T, path, why string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Errorf("%s: %v", why, err)
	}
}

func wtCleanPortWantAbsent(t *testing.T, path, why string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s: %s exists (err=%v)", why, path, err)
	}
}

func wtCleanPortWantIn(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(text, w) {
			t.Errorf("output lacks %q:\n%s", w, text)
		}
	}
}

func wtCleanPortWantNotIn(t *testing.T, text string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(text, u) {
			t.Errorf("output has %q:\n%s", u, text)
		}
	}
}

func wtCleanPortWantResult(t *testing.T, r Result, code int, stdout, stderr string) {
	t.Helper()
	if r.Code != code || r.Stdout != stdout || r.Stderr != stderr {
		t.Errorf("got exit=%d stdout=%q stderr=%q; want exit=%d stdout=%q stderr=%q", r.Code, r.Stdout, r.Stderr, code, stdout, stderr)
	}
}

// wtCleanPortCLIHome is an AI_SPECS_HOME whose dist/ai-specs runs script. An empty
// script installs the forwarding fake.
func wtCleanPortCLIHome(t *testing.T, script string) string {
	t.Helper()
	home := TempDir(t)
	if script == "" {
		script = strings.Join([]string{
			"#!/usr/bin/env bash", `[ "$1" = worktree-gate ] || exit 91`,
			`if [ "$2" = --version ]; then echo dev; exit 0; fi`,
			"shift", "exec '" + binary + "' worktree-gate \"$@\"", "",
		}, "\n")
	}
	cli := filepath.Join(home, "dist", "ai-specs")
	WriteFile(t, cli, script)
	if err := os.Chmod(cli, 0o755); err != nil {
		t.Fatal(err)
	}
	return home
}

// wtCleanPortExec runs the launcher with a minimal environment plus env. A stub gh
// answering `pr list` with `[]` keeps provider evidence out of the picture.
func wtCleanPortExec(t *testing.T, repo string, env map[string]string, args ...string) Result {
	t.Helper()
	stubs := TempDir(t)
	WriteFile(t, filepath.Join(stubs, "gh"), "#!/bin/sh\n[ \"$1\" = pr ] && [ \"$2\" = list ] && printf '%s\\n' '[]'\n")
	if err := os.Chmod(filepath.Join(stubs, "gh"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", append([]string{wtCleanPortLauncher()}, args...)...)
	cmd.Dir = repo
	cmd.Env = append([]string{"PATH=" + stubs + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + TempDir(t), "LC_ALL=C"}, wtCleanPortGitEnv()...)
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
}

// wtCleanPortRun is the ordinary invocation: forwarding CLI, topology auto, base main.
func wtCleanPortRun(t *testing.T, repo string, extra ...string) Result {
	t.Helper()
	return wtCleanPortExec(t, repo, map[string]string{"AI_SPECS_HOME": wtCleanPortCLIHome(t, ""), "TOPOLOGY": "auto"},
		append([]string{"--base", "main"}, extra...)...)
}

func wtCleanPortWantOK(t *testing.T, r Result) {
	t.Helper()
	if r.Code != 0 {
		t.Fatalf("cleanup exit %d\nstdout: %s\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
}

// --- the shell launcher ---

func TestWtCleanPortBareRepoCannotAuthorizeCleanup(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wtCleanPortGit(t, repo, "branch", "eligible")
	remote := filepath.Join(filepath.Dir(repo), "remote.git")
	bare := filepath.Join(filepath.Dir(repo), "bare")
	wtCleanPortGit(t, repo, "clone", "-q", "--bare", repo, remote)
	wtCleanPortGit(t, repo, "clone", "-q", "--bare", remote, bare)
	wt := filepath.Join(bare, ".worktrees", "eligible")
	wtCleanPortGit(t, bare, "worktree", "add", "-q", wt, "eligible")
	WriteFile(t, filepath.Join(bare, "ai-specs", "ai-specs.toml"), wtCleanPortEnabledManifest)

	if r := wtCleanPortRun(t, bare); r.Code != 2 {
		t.Errorf("bare cleanup exit = %d, want 2\n%s", r.Code, r.Stderr)
	}
	wtCleanPortWantPreserved(t, bare, wt, "eligible")
	wtCleanPortWantIn(t, wtCleanPortGit(t, remote, "show-ref"), "refs/heads/eligible")

	r := wtCleanPortRun(t, wt)
	wtCleanPortWantResult(t, r, 2, "", "worktree-cleanup: the repository is bare and has no main "+
		"worktree to authorize cleanup; no destructive action taken\n")
	wtCleanPortWantPreserved(t, bare, wt, "eligible")
	wtCleanPortWantIn(t, wtCleanPortGit(t, remote, "show-ref"), "refs/heads/eligible")
}

func TestWtCleanPortCLIRoutePreservesArgumentsOutputAndExit(t *testing.T) {
	repo := wtCleanPortRepo(t)
	args := filepath.Join(filepath.Dir(repo), "args")
	home := wtCleanPortCLIHome(t, strings.Join([]string{
		"#!/usr/bin/env bash", `if [ "$2" = --version ]; then exit 0; fi`,
		`printf '%s\n' "$*" > "$CLI_ARGS"`, "printf 'cleanup-out\\n'", "printf 'cleanup-err\\n' >&2", "exit 0", "",
	}, "\n"))
	r := wtCleanPortExec(t, repo, map[string]string{"AI_SPECS_HOME": home, "CLI_ARGS": args, "TOPOLOGY": "auto"}, "--base", "main", "--dry-run")
	wtCleanPortWantResult(t, r, 0, "cleanup-out\n", "cleanup-err\n")
	if got := strings.TrimSpace(ReadFile(t, args)); got != "worktree-gate --cleanup --topology auto --base main --dry-run" {
		t.Errorf("CLI argv = %q", got)
	}
}

func TestWtCleanPortOldCLIFailsClosedBeforeCleanup(t *testing.T) {
	repo := wtCleanPortRepo(t)
	log := filepath.Join(filepath.Dir(repo), "cli.log")
	home := wtCleanPortCLIHome(t, "#!/usr/bin/env bash\n"+`if [ "$2" = --version ]; then exit 2; fi`+"\n"+`echo "$*" >> "$CLI_LOG"`+"\n")
	r := wtCleanPortExec(t, repo, map[string]string{"AI_SPECS_HOME": home, "CLI_LOG": log}, "--base", "main")
	wtCleanPortWantResult(t, r, 2, "",
		"worktree-cleanup: installed ai-specs CLI is too old (no worktree-gate verb); no destructive action taken\n"+
			"worktree-cleanup: run 'ai-specs upgrade' (expected at "+filepath.Join(home, "dist", "ai-specs")+")\n")
	wtCleanPortWantAbsent(t, log, "old CLI must not receive --cleanup")
}

// wtCleanPortAssertOverrideRejected pins WORKTREE_CLEANUP_BIN to override and checks
// the launcher refuses it without running it and without falling back to the CLI.
func wtCleanPortAssertOverrideRejected(t *testing.T, override string) {
	t.Helper()
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortMergedBranch(t, repo, "feat-pinned")
	dir := filepath.Dir(override)
	cliLog, overrideLog := filepath.Join(dir, "cli.log"), filepath.Join(dir, "override.log")
	home := wtCleanPortCLIHome(t, strings.Join([]string{
		"#!/usr/bin/env bash", `if [ "$2" = --version ]; then echo dev; exit 0; fi`,
		`printf '%s\n' "$*" > "` + cliLog + `"`, "",
	}, "\n"))
	r := wtCleanPortExec(t, repo, map[string]string{
		"AI_SPECS_HOME": home, "TOPOLOGY": "auto", "WORKTREE_CLEANUP_BIN": override, "OVERRIDE_LOG": overrideLog,
	}, "--base", "main")
	wtCleanPortWantResult(t, r, 2, "", "worktree-cleanup: WORKTREE_CLEANUP_BIN is no longer supported; "+
		"unset it to run cleanup through the installed ai-specs CLI\n")
	wtCleanPortWantAbsent(t, overrideLog, "a rejected override must never run")
	wtCleanPortWantAbsent(t, cliLog, "a rejected pin must not fall back to the installed CLI")
	wtCleanPortWantPreserved(t, repo, wt, "feat-pinned")
}

func TestWtCleanPortExecutableOverrideIsRejectedBeforeCleanup(t *testing.T) {
	override := filepath.Join(TempDir(t), "bin")
	WriteFile(t, override, "#!/usr/bin/env bash\necho ran > \"$OVERRIDE_LOG\"\n")
	if err := os.Chmod(override, 0o755); err != nil {
		t.Fatal(err)
	}
	wtCleanPortAssertOverrideRejected(t, override)
}

func TestWtCleanPortNonExecutableOverrideIsRejectedBeforeCleanup(t *testing.T) {
	override := filepath.Join(TempDir(t), "not-executable")
	WriteFile(t, override, "not executable")
	wtCleanPortAssertOverrideRejected(t, override)
}

func TestWtCleanPortMissingCLIFailsClosedWithoutRunningCleanup(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortMergedBranch(t, repo, "feat-nocli")
	r := wtCleanPortExec(t, repo, map[string]string{"AI_SPECS_HOME": TempDir(t)}, "--base", "main")
	if r.Code != 2 {
		t.Errorf("exit = %d, want 2", r.Code)
	}
	wtCleanPortWantIn(t, r.Stderr, "no verified Go implementation available")
	wtCleanPortWantPreserved(t, repo, wt, "feat-nocli")
}

// --- the merge-proof matrix ---

func TestWtCleanPortRemovesMergedWorktree(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortMergedBranch(t, repo, "feat-merged")
	r := wtCleanPortRun(t, repo)
	wtCleanPortWantOK(t, r)
	wtCleanPortWantAbsent(t, wt, "merged worktree directory should be removed")
	if slices.Contains(wtCleanPortBranches(t, repo), "feat-merged") {
		t.Error("merged branch should be deleted")
	}
	wtCleanPortWantIn(t, r.Stdout, "removed feat-merged")
}

func TestWtCleanPortRemovesSquashMergedWorktree(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortAddWorktree(t, repo, "feat-squash")
	wtCleanPortCommit(t, wt, "f.txt", "x\n", "work")
	// Squash: base gets a NEW commit with the same diff, so the tip is not an ancestor.
	wtCleanPortGit(t, repo, "merge", "-q", "--squash", "feat-squash")
	wtCleanPortGit(t, repo, "commit", "-qm", "squash: feat-squash")
	if code, _ := wtCleanPortGitRaw(t, repo, "merge-base", "--is-ancestor", "feat-squash", "main"); code == 0 {
		t.Fatal("fixture: ancestry alone would detect this as merged")
	}
	r := wtCleanPortRun(t, repo)
	wtCleanPortWantOK(t, r)
	wtCleanPortWantAbsent(t, wt, "squash-merged worktree should be removed")
	wtCleanPortWantIn(t, r.Stdout, "removed feat-squash")
}

// wtCleanPortTwoCommits adds two feature commits in a fresh worktree.
func wtCleanPortTwoCommits(t *testing.T, repo, branch string) string {
	t.Helper()
	wt := wtCleanPortAddWorktree(t, repo, branch)
	wtCleanPortCommit(t, wt, "one.txt", "one\n", "feat: first change")
	wtCleanPortCommit(t, wt, "two.txt", "two\n", "feat: second change")
	return wt
}

func TestWtCleanPortRemovesMultiCommitRegularMerge(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortTwoCommits(t, repo, "feat-multi-regular")
	wtCleanPortGit(t, repo, "merge", "-q", "--no-ff", "-m", "merge multi-commit feature", "feat-multi-regular")
	r := wtCleanPortRun(t, repo, "--dry-run")
	wtCleanPortWantOK(t, r)
	wtCleanPortWantExists(t, wt, "dry-run must preserve the worktree")
	wtCleanPortWantIn(t, r.Stdout, "would remove feat-multi-regular")
}

func TestWtCleanPortRemovesMultiCommitSquashMerge(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortTwoCommits(t, repo, "feat-multi-squash")
	wtCleanPortGit(t, repo, "merge", "-q", "--squash", "feat-multi-squash")
	wtCleanPortGit(t, repo, "commit", "-qm", "squash: multi-commit feature")
	wtCleanPortCommit(t, repo, "base-extra.txt", "unrelated base change\n", "base: unrelated change")
	if code, _ := wtCleanPortGitRaw(t, repo, "merge-base", "--is-ancestor", "feat-multi-squash", "main"); code == 0 {
		t.Fatal("fixture: ancestry alone would detect this as merged")
	}
	r := wtCleanPortRun(t, repo)
	wtCleanPortWantOK(t, r)
	wtCleanPortWantAbsent(t, wt, "a complete multi-commit squash is removable")
	wtCleanPortWantIn(t, r.Stdout, "removed feat-multi-squash")
	if slices.Contains(wtCleanPortBranches(t, repo), "feat-multi-squash") {
		t.Error("the squash-merged branch should be deleted")
	}
}

func TestWtCleanPortPreservesPartialMultiCommitSquash(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortTwoCommits(t, repo, "feat-partial-squash")
	wtCleanPortGit(t, repo, "merge", "-q", "--squash", "feat-partial-squash~1")
	wtCleanPortGit(t, repo, "commit", "-qm", "squash: partial feature")
	r := wtCleanPortRun(t, repo, "--dry-run")
	wtCleanPortWantOK(t, r)
	wtCleanPortWantExists(t, wt, "partial squash must preserve the worktree")
	wtCleanPortWantIn(t, r.Stdout, "skipped feat-partial-squash (unmerged)")
	wtCleanPortWantPreserved(t, repo, wt, "feat-partial-squash")
}

func TestWtCleanPortPreservesUnmergedWorktree(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortAddWorktree(t, repo, "feat-unmerged")
	wtCleanPortCommit(t, wt, "f.txt", "x\n", "work") // never merged into main
	r := wtCleanPortRun(t, repo)
	wtCleanPortWantOK(t, r)
	wtCleanPortWantPreserved(t, repo, wt, "feat-unmerged")
	wtCleanPortWantIn(t, r.Stdout, "skipped feat-unmerged (unmerged)")
}

func TestWtCleanPortPreservesDirtyWorktree(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortMergedBranch(t, repo, "feat-dirty")
	// An uncommitted change makes it dirty even though the branch is merged.
	WriteFile(t, filepath.Join(wt, "dirty.txt"), "uncommitted\n")
	r := wtCleanPortRun(t, repo)
	wtCleanPortWantOK(t, r)
	wtCleanPortWantPreserved(t, repo, wt, "feat-dirty")
	wtCleanPortWantIn(t, r.Stdout, "skipped feat-dirty (dirty)")
}

func TestWtCleanPortPreservesCandidateDuringIncompleteMainMerge(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortAddWorktree(t, repo, "feat-active-merge")
	wtCleanPortCommit(t, wt, "README.md", "feature side\n", "feature conflicting change")
	wtCleanPortCommit(t, repo, "README.md", "main side\n", "main conflicting change")
	if code, _ := wtCleanPortGitRaw(t, repo, "merge", "--no-ff", "-m", "merge feature", "feat-active-merge"); code == 0 {
		t.Fatal("fixture: the merge must conflict")
	}
	r := wtCleanPortRun(t, repo, "--dry-run")
	wtCleanPortGit(t, repo, "merge", "--abort")
	wtCleanPortWantOK(t, r)
	wtCleanPortWantPreserved(t, repo, wt, "feat-active-merge")
	wtCleanPortWantIn(t, r.Stdout, "skipped feat-active-merge (unmerged)")
}

func TestWtCleanPortNeverReportsMainWorktreeAsRemovable(t *testing.T) {
	repo := wtCleanPortRepo(t)
	r := wtCleanPortRun(t, repo, "--dry-run")
	wtCleanPortWantOK(t, r)
	wtCleanPortWantExists(t, repo, "the main worktree must remain")
	wtCleanPortWantNotIn(t, r.Stdout, "would remove", "removed")
}

func TestWtCleanPortDryRunRemovesNothing(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortMergedBranch(t, repo, "feat-merged")
	r := wtCleanPortRun(t, repo, "--dry-run")
	wtCleanPortWantOK(t, r)
	wtCleanPortWantExists(t, wt, "--dry-run must not remove anything")
	wtCleanPortWantIn(t, r.Stdout, "would remove feat-merged")
}

// wtCleanPortOriginURL gives the repo an origin remote without a reachable server.
func wtCleanPortOriginURL(t *testing.T, repo string) {
	t.Helper()
	wtCleanPortGit(t, repo, "config", "remote.origin.url", "https://example.com/repo.git")
}

// PR #93 repro: origin/main holds the merge, the local base is stale.
func TestWtCleanPortDetectsRegularMergeOnRemoteBaseWithStaleLocalBase(t *testing.T) {
	repo := wtCleanPortRepo(t)
	mainBefore := strings.TrimSpace(wtCleanPortGit(t, repo, "rev-parse", "main"))
	wt := wtCleanPortAddWorktree(t, repo, "feat-regular")
	wtCleanPortCommit(t, wt, "feature.txt", "regular work\n", "feat: regular work")
	wtCleanPortGit(t, repo, "merge", "-q", "--no-ff", "-m", "Merge feat-regular", "feat-regular")
	mergeSHA := strings.TrimSpace(wtCleanPortGit(t, repo, "rev-parse", "HEAD"))
	wtCleanPortGit(t, repo, "update-ref", "refs/remotes/origin/main", mergeSHA)
	wtCleanPortOriginURL(t, repo)
	wtCleanPortGit(t, repo, "update-ref", "refs/heads/main", mainBefore)

	r := wtCleanPortRun(t, repo, "--dry-run")
	wtCleanPortWantOK(t, r)
	wtCleanPortWantIn(t, r.Stdout, "would remove")
	wtCleanPortWantNotIn(t, r.Stdout, "unmerged")
}

func TestWtCleanPortRemovesRebaseMergedWorktreeByPatchID(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortAddWorktree(t, repo, "feat-rebase")
	wtCleanPortCommit(t, wt, "rebase.txt", "rebase work\n", "feat: rebase work")
	// Same diff on main under another message: same patch-id, different SHA.
	wtCleanPortCommit(t, repo, "rebase.txt", "rebase work\n", "main: rebased feat-rebase work")
	if code, _ := wtCleanPortGitRaw(t, repo, "merge-base", "--is-ancestor", "feat-rebase", "main"); code == 0 {
		t.Fatal("rebase tip should not be an ancestor of main")
	}
	r := wtCleanPortRun(t, repo, "--dry-run")
	wtCleanPortWantOK(t, r)
	wtCleanPortWantIn(t, r.Stdout, "would remove")
}

func TestWtCleanPortPreservesBranchAheadOfBase(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortAddWorktree(t, repo, "feat-ahead")
	wtCleanPortCommit(t, wt, "ahead.txt", "unlanded work\n", "feat: unlanded work")
	// origin/main exists but does not contain the branch's commits.
	wtCleanPortGit(t, repo, "update-ref", "refs/remotes/origin/main", strings.TrimSpace(wtCleanPortGit(t, repo, "rev-parse", "main")))
	wtCleanPortOriginURL(t, repo)
	r := wtCleanPortRun(t, repo, "--dry-run")
	wtCleanPortWantOK(t, r)
	wtCleanPortWantIn(t, r.Stdout, "skipped feat-ahead (unmerged)")
	wtCleanPortWantPreserved(t, repo, wt, "feat-ahead")
}

// No origin/main (remote branch deleted): the local base still proves the merge.
func TestWtCleanPortRemovesRemoteDeletedBranchWhenLocalBaseContainsTip(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortAddWorktree(t, repo, "feat-gone")
	wtCleanPortCommit(t, wt, "gone.txt", "gone work\n", "feat: gone work")
	wtCleanPortGit(t, repo, "merge", "-q", "--no-ff", "-m", "merge feat-gone", "feat-gone")
	r := wtCleanPortRun(t, repo, "--dry-run")
	wtCleanPortWantOK(t, r)
	wtCleanPortWantIn(t, r.Stdout, "would remove")
}

func TestWtCleanPortDetectsConflictResolutionMergeOnRemoteBase(t *testing.T) {
	repo := wtCleanPortRepo(t)
	mainBefore := strings.TrimSpace(wtCleanPortGit(t, repo, "rev-parse", "main"))
	wt := wtCleanPortAddWorktree(t, repo, "feat-conflict")
	wtCleanPortCommit(t, repo, "README.md", "main version\n", "main: update README")
	wtCleanPortCommit(t, wt, "README.md", "feature version\n", "feat: update README")
	// The merge conflicts on README.md; resolve it and complete the merge.
	wtCleanPortGitRaw(t, repo, "merge", "--no-ff", "-m", "Merge feat-conflict", "feat-conflict")
	wtCleanPortCommit(t, repo, "README.md", "resolved version\n", "Merge feat-conflict (resolved)")
	mergeSHA := strings.TrimSpace(wtCleanPortGit(t, repo, "rev-parse", "HEAD"))
	wtCleanPortGit(t, repo, "update-ref", "refs/remotes/origin/main", mergeSHA)
	wtCleanPortOriginURL(t, repo)
	wtCleanPortGit(t, repo, "update-ref", "refs/heads/main", mainBefore)

	r := wtCleanPortRun(t, repo, "--dry-run")
	wtCleanPortWantOK(t, r)
	wtCleanPortWantIn(t, r.Stdout, "would remove")
	wtCleanPortWantNotIn(t, r.Stdout, "unmerged")
}

// Fast-forward: the tip is a direct ancestor of the local base, so the exact-base
// candidate alone must prove the merge. Python line 709; 12G starts after it.
func TestWtCleanPortRemovesFastForwardMergedWorktree(t *testing.T) {
	repo := wtCleanPortRepo(t)
	wt := wtCleanPortAddWorktree(t, repo, "feat-ff")
	wtCleanPortCommit(t, wt, "ff.txt", "ff work\n", "feat: ff work")
	wtCleanPortGit(t, repo, "merge", "-q", "--ff-only", "feat-ff")
	if a, b := wtCleanPortGit(t, repo, "rev-parse", "feat-ff"), wtCleanPortGit(t, repo, "rev-parse", "main"); a != b {
		t.Fatal("fixture: the branch tip must equal main")
	}
	r := wtCleanPortRun(t, repo, "--dry-run")
	wtCleanPortWantOK(t, r)
	wtCleanPortWantIn(t, r.Stdout, "would remove feat-ff")
	wtCleanPortWantNotIn(t, r.Stdout, "unmerged")
}
