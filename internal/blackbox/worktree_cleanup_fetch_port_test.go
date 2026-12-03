package blackbox

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Port of tests/test_worktree_cleanup.py from the fetch case (line 742) to the
// end: bounded candidate resolution, SIGPIPE, the origin fallback, dual
// remote, submodule scope and the ledger close. Every case runs the real
// templates/worktree-cleanup.sh against the built CLI, with `gh` stubbed to [].
//
// Deleted, not ported: test_dry_run_never_mutates_ledger is pinned 1:1 by
// TestCleanupDryRunNeverMutatesLedger in the gate module (runner/cleanup_test.go):
// same worktree-kept and byte-identical-store assertions.

const wtCleanBPortEnabledManifest = "[recipes.worktree-flow]\nenabled = true\n"

func wtCleanBPortEnv(extra ...string) []string {
	env := append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	return append(env, extra...)
}

func wtCleanBPortGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = wtCleanBPortEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, out)
	}
	return string(out)
}

func wtCleanBPortRev(t *testing.T, dir, ref string) string {
	t.Helper()
	return strings.TrimSpace(wtCleanBPortGit(t, dir, "rev-parse", ref))
}

func wtCleanBPortCommitFile(t *testing.T, wt, name, msg string) {
	t.Helper()
	WriteFile(t, filepath.Join(wt, name), "work\n")
	wtCleanBPortGit(t, wt, "add", "-A")
	wtCleanBPortGit(t, wt, "commit", "-qm", msg)
}

func wtCleanBPortWriteManifest(t *testing.T, repo string) {
	t.Helper()
	WriteFile(t, filepath.Join(repo, "ai-specs", "ai-specs.toml"), wtCleanBPortEnabledManifest)
}

func wtCleanBPortMakeRepo(t *testing.T) string {
	t.Helper()
	repo := filepath.Join(TempDir(t), "repo")
	mustMkdir(t, repo)
	wtCleanBPortGit(t, repo, "init", "-q", "-b", "main")
	WriteFile(t, filepath.Join(repo, "README.md"), "base\n")
	WriteFile(t, filepath.Join(repo, ".gitignore"), ".worktrees/\n")
	wtCleanBPortWriteManifest(t, repo)
	wtCleanBPortGit(t, repo, "add", "-A")
	wtCleanBPortGit(t, repo, "commit", "-qm", "init")
	return repo
}

func wtCleanBPortAddWorktree(t *testing.T, repo, branch string) string {
	t.Helper()
	wt := filepath.Join(repo, ".worktrees", branch)
	wtCleanBPortGit(t, repo, "worktree", "add", "-q", "-b", branch, wt, "main")
	return wt
}

// wtCleanBPortHome is an install root whose dist/ai-specs is the CLI under test.
func wtCleanBPortHome(t *testing.T) string {
	t.Helper()
	home := filepath.Join(TempDir(t), "cleanup-cli-home")
	mustMkdir(t, filepath.Join(home, "dist"))
	if err := os.Symlink(binary, filepath.Join(home, "dist", "ai-specs")); err != nil {
		t.Fatalf("linking the CLI: %v", err)
	}
	return home
}

// wtCleanBPortStubGh puts a `gh` that reports no pull requests first on PATH.
func wtCleanBPortStubGh(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(TempDir(t), "stub-bin")
	mustMkdir(t, dir)
	stub := filepath.Join(dir, "gh")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\necho '[]'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func wtCleanBPortExec(t *testing.T, repo string, env []string, name string, args ...string) Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = repo
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("running %s: %v", name, err)
		}
		code = ee.ExitCode()
	}
	return Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
}

// wtCleanBPortRun runs the launcher with --base main and requires exit 0.
func wtCleanBPortRun(t *testing.T, repo string, env []string, extra ...string) Result {
	t.Helper()
	script := filepath.Join(repoRoot, "catalog", "recipes", "worktree-flow", "templates", "worktree-cleanup.sh")
	env = append(wtCleanBPortEnv(
		"AI_SPECS_HOME="+wtCleanBPortHome(t),
		"TOPOLOGY=auto",
		"PATH="+wtCleanBPortStubGh(t)+string(os.PathListSeparator)+os.Getenv("PATH"),
		"WORKTREE_CLEANUP_BIN="), env...)
	res := wtCleanBPortExec(t, repo, env, "bash", append([]string{script, "--base", "main"}, extra...)...)
	if res.Code != 0 {
		t.Fatalf("cleanup exit %d\nstdout: %s\nstderr: %s", res.Code, res.Stdout, res.Stderr)
	}
	return res
}

// ── bounded candidate resolution ──

func TestWtCleanBPortDoesNotInvokeGitFetchWhenRemoteMissing(t *testing.T) {
	repo := wtCleanBPortMakeRepo(t)
	wt := wtCleanBPortAddWorktree(t, repo, "feat-nonet")
	wtCleanBPortCommitFile(t, wt, "nonet.txt", "feat: no-network work")

	// The CLI captures the stderr of the git children it spawns, so the trace
	// goes to a file: stderr would never carry it.
	traceFile := filepath.Join(TempDir(t), "git-trace.log")
	res := wtCleanBPortRun(t, repo, []string{"GIT_TRACE=" + traceFile}, "--dry-run")

	if !strings.Contains(res.Stdout, "skipped feat-nonet (unmerged)") {
		t.Fatalf("no stable verdict for the unmerged branch: %q", res.Stdout)
	}
	var traces, fetches []string
	for _, line := range strings.Split(ReadFile(t, traceFile), "\n") {
		if !strings.Contains(line, "trace:") {
			continue
		}
		traces = append(traces, line)
		if strings.Contains(strings.ToLower(line), "fetch") {
			fetches = append(fetches, line)
		}
	}
	if len(traces) == 0 {
		t.Fatalf("GIT_TRACE produced no trace lines, the check would pass vacuously")
	}
	if len(fetches) != 0 {
		t.Fatalf("script must not invoke `git fetch`; found: %v", fetches)
	}
}

// ── A1: SIGPIPE false positive in the patch-id check ──

func TestWtCleanBPortLargeUnmergedBranchIsNotASigpipeFalsePositive(t *testing.T) {
	repo := wtCleanBPortMakeRepo(t)
	base := wtCleanBPortRev(t, repo, "main")
	// 2000 commits unique to the branch make `git cherry` emit ~85KB of `+`
	// lines, past both the macOS and Linux pipe buffers.
	var in strings.Builder
	for i := 1; i <= 2000; i++ {
		msg := fmt.Sprintf("c%d\n", i)
		from := ":" + fmt.Sprint(i-1)
		if i == 1 {
			from = base
		}
		fmt.Fprintf(&in, "commit refs/heads/feat-huge\nmark :%d\ncommitter t <t@t> 0 +0000\ndata %d\n%sfrom %s\n", i, len(msg), msg, from)
	}
	imp := exec.Command("git", "fast-import", "--quiet")
	imp.Dir, imp.Env, imp.Stdin = repo, wtCleanBPortEnv(), strings.NewReader(in.String())
	if out, err := imp.CombinedOutput(); err != nil {
		t.Fatalf("fast-import: %v\n%s", err, out)
	}

	res := wtCleanBPortRun(t, repo, nil, "--dry-run")

	if !strings.Contains(res.Stdout, "skipped feat-huge (unmerged)") {
		t.Fatalf("a stale unmerged branch must be reported and preserved: stdout %q stderr %q", res.Stdout, res.Stderr)
	}
}

// ── B2: origin/<base> fallback when the configured remote is stale ──

func TestWtCleanBPortOriginBaseFallbackWhenConfiguredRemoteMissing(t *testing.T) {
	repo := wtCleanBPortMakeRepo(t)
	mainBefore := wtCleanBPortRev(t, repo, "main")
	wt := wtCleanBPortAddWorktree(t, repo, "feat-fallback")
	wtCleanBPortCommitFile(t, wt, "fallback.txt", "feat: fallback work")
	wtCleanBPortGit(t, repo, "merge", "-q", "--no-ff", "-m", "merge feat-fallback", "feat-fallback")
	merge := wtCleanBPortRev(t, repo, "HEAD")

	wtCleanBPortGit(t, repo, "update-ref", "refs/remotes/origin/main", merge)
	wtCleanBPortGit(t, repo, "config", "remote.origin.url", "https://example.com/repo.git")
	// branch.main.remote names a remote that has no url and no ref.
	wtCleanBPortGit(t, repo, "config", "branch.main.remote", "fake-remote")
	// Stale local main: only origin/main proves the merge.
	wtCleanBPortGit(t, repo, "update-ref", "refs/heads/main", mainBefore)

	res := wtCleanBPortRun(t, repo, nil, "--dry-run")

	if !strings.Contains(res.Stdout, "would remove feat-fallback") || strings.Contains(res.Stdout, "unmerged") {
		t.Fatalf("origin/main must prove the merge: %q", res.Stdout)
	}
}

// ── B3: a resolvable configured remote blocks the origin fallback ──

func TestWtCleanBPortDualRemoteConfiguredRemoteResolvesSkipsUnrelatedOrigin(t *testing.T) {
	repo := wtCleanBPortMakeRepo(t)
	mainBefore := wtCleanBPortRev(t, repo, "main")
	wt := wtCleanBPortAddWorktree(t, repo, "feat-dual-remote")
	wtCleanBPortCommitFile(t, wt, "feature.txt", "feat: dual remote work")
	feature := wtCleanBPortRev(t, wt, "feat-dual-remote")

	// upstream/main resolves but does not contain the feature commit.
	wtCleanBPortGit(t, repo, "update-ref", "refs/remotes/upstream/main", mainBefore)
	wtCleanBPortGit(t, repo, "config", "branch.main.remote", "upstream")
	// origin/main (a personal fork) does contain it, but must not be consulted.
	wtCleanBPortGit(t, repo, "update-ref", "refs/remotes/origin/main", feature)
	wtCleanBPortGit(t, repo, "config", "remote.origin.url", "https://example.com/fork.git")

	res := wtCleanBPortRun(t, repo, nil, "--dry-run")

	if !strings.Contains(res.Stdout, "skipped feat-dual-remote (unmerged)") || strings.Contains(res.Stdout, "would remove feat-dual-remote") {
		t.Fatalf("an unrelated origin/main must not prove the merge: %q", res.Stdout)
	}
}

func TestWtCleanBPortDualRemoteWithFullUpstreamTrackingSkipsUnrelatedOrigin(t *testing.T) {
	repo := wtCleanBPortMakeRepo(t)
	mainBefore := wtCleanBPortRev(t, repo, "main")
	wt := wtCleanBPortAddWorktree(t, repo, "feat-dual-upstream")
	wtCleanBPortCommitFile(t, wt, "feature.txt", "feat: dual remote upstream work")
	feature := wtCleanBPortRev(t, wt, "feat-dual-upstream")

	wtCleanBPortGit(t, repo, "update-ref", "refs/remotes/upstream/main", mainBefore)
	// Full tracking shape: the fetch refspec is what lets main@{u} resolve.
	wtCleanBPortGit(t, repo, "config", "remote.upstream.url", "https://example.com/upstream.git")
	wtCleanBPortGit(t, repo, "config", "remote.upstream.fetch", "+refs/heads/*:refs/remotes/upstream/*")
	wtCleanBPortGit(t, repo, "config", "branch.main.remote", "upstream")
	wtCleanBPortGit(t, repo, "config", "branch.main.merge", "refs/heads/main")
	// Sanity: the upstream candidate and the configured-remote candidate collide.
	if got := strings.TrimSpace(wtCleanBPortGit(t, repo, "rev-parse", "--symbolic-full-name", "main@{u}")); got != "refs/remotes/upstream/main" {
		t.Fatalf("main@{u} = %q, want refs/remotes/upstream/main", got)
	}
	wtCleanBPortGit(t, repo, "update-ref", "refs/remotes/origin/main", feature)
	wtCleanBPortGit(t, repo, "config", "remote.origin.url", "https://example.com/fork.git")

	res := wtCleanBPortRun(t, repo, nil, "--dry-run")

	if !strings.Contains(res.Stdout, "skipped feat-dual-upstream (unmerged)") || strings.Contains(res.Stdout, "would remove feat-dual-upstream") {
		t.Fatalf("a deduplicated upstream candidate must still block the origin fallback: %q", res.Stdout)
	}
}

// ── submodule topology (worktree-flow-repo-topology) ──

// wtCleanBPortBareSource builds a bare repo usable as a `git submodule add` URL.
func wtCleanBPortBareSource(t *testing.T, tmp, label string) string {
	t.Helper()
	src := filepath.Join(tmp, label+"-src")
	mustMkdir(t, src)
	wtCleanBPortGit(t, src, "init", "-q", "-b", "main")
	WriteFile(t, filepath.Join(src, "README.md"), label+"\n")
	wtCleanBPortGit(t, src, "add", "-A")
	wtCleanBPortGit(t, src, "commit", "-qm", "init "+label)
	bare := filepath.Join(tmp, label+".git")
	wtCleanBPortGit(t, tmp, "clone", "-q", "--bare", src, bare)
	return bare
}

// wtCleanBPortSuper builds a superproject with the given submodule paths; a
// path listed in uninit is deinit'd afterwards.
func wtCleanBPortSuper(t *testing.T, paths []string, uninit ...string) string {
	t.Helper()
	tmp := TempDir(t)
	super := filepath.Join(tmp, "super")
	mustMkdir(t, super)
	wtCleanBPortGit(t, super, "init", "-q", "-b", "main")
	WriteFile(t, filepath.Join(super, "README.md"), "super\n")
	WriteFile(t, filepath.Join(super, ".gitignore"), ".worktrees/\n")
	wtCleanBPortGit(t, super, "add", "-A")
	wtCleanBPortGit(t, super, "commit", "-qm", "init super")
	for i, p := range paths {
		bare := wtCleanBPortBareSource(t, tmp, fmt.Sprintf("sub%d", i))
		wtCleanBPortGit(t, super, "-c", "protocol.file.allow=always", "submodule", "add", bare, p)
		wtCleanBPortGit(t, super, "commit", "-qm", "add submodule "+p)
	}
	for _, p := range uninit {
		wtCleanBPortGit(t, super, "submodule", "deinit", "-f", p)
	}
	wtCleanBPortWriteManifest(t, super)
	return super
}

// wtCleanBPortMergedSubmoduleWorktree leaves a merged worktree owned by the
// submodule at the shared .worktrees/<module>-<branch>.
func wtCleanBPortMergedSubmoduleWorktree(t *testing.T, super, module, branch string) string {
	t.Helper()
	wt := filepath.Join(super, ".worktrees", module+"-"+branch)
	mustMkdir(t, filepath.Dir(wt))
	mod := filepath.Join(super, module)
	wtCleanBPortGit(t, mod, "worktree", "add", "-q", "-b", branch, wt, "main")
	wtCleanBPortCommitFile(t, wt, "f.txt", "work")
	wtCleanBPortGit(t, mod, "merge", "-q", "--no-ff", "-m", "merge", branch)
	return wt
}

func wtCleanBPortWant(t *testing.T, out string, present, absent []string) {
	t.Helper()
	for _, s := range present {
		if !strings.Contains(out, s) {
			t.Errorf("output must contain %q:\n%s", s, out)
		}
	}
	for _, s := range absent {
		if strings.Contains(out, s) {
			t.Errorf("output must not contain %q:\n%s", s, out)
		}
	}
}

func TestWtCleanBPortSubmoduleMergedWorktreeScannedFromSuper(t *testing.T) {
	super := wtCleanBPortSuper(t, []string{"apps/api"})
	wt := wtCleanBPortMergedSubmoduleWorktree(t, super, "apps/api", "feat-done")

	res := wtCleanBPortRun(t, super, nil, "--dry-run")

	wtCleanBPortWant(t, res.Stdout, []string{"would remove apps/api-feat-done"}, nil)
	// The shared prefix is the superproject's worktrees_dir.
	if !strings.HasPrefix(wt, filepath.Join(super, ".worktrees")) {
		t.Errorf("worktree %s is outside the shared worktrees dir", wt)
	}
}

func TestWtCleanBPortMultipleSubmodulesBothScanned(t *testing.T) {
	super := wtCleanBPortSuper(t, []string{"apps/api", "apps/web"})
	wtCleanBPortMergedSubmoduleWorktree(t, super, "apps/api", "feat-api")
	wtCleanBPortMergedSubmoduleWorktree(t, super, "apps/web", "feat-web")

	res := wtCleanBPortRun(t, super, nil, "--dry-run")

	wtCleanBPortWant(t, res.Stdout, []string{"would remove apps/api-feat-api", "would remove apps/web-feat-web"}, nil)
}

func TestWtCleanBPortSubmoduleScopeFlagLimitsToOneModule(t *testing.T) {
	super := wtCleanBPortSuper(t, []string{"apps/api", "apps/web"})
	wtCleanBPortMergedSubmoduleWorktree(t, super, "apps/api", "feat-api")
	wtCleanBPortMergedSubmoduleWorktree(t, super, "apps/web", "feat-web")

	out := wtCleanBPortRun(t, super, nil, "--dry-run", "--submodule", "apps/api")
	wtCleanBPortWant(t, out.Stdout, []string{"would remove apps/api-feat-api"}, []string{"would remove apps/web-feat-web"})

	out2 := wtCleanBPortRun(t, super, nil, "--dry-run", "--subrepo", "apps/web")
	wtCleanBPortWant(t, out2.Stdout, []string{"would remove apps/web-feat-web"}, []string{"would remove apps/api-feat-api"})
}

func TestWtCleanBPortUninitializedSubmoduleSkipped(t *testing.T) {
	super := wtCleanBPortSuper(t, []string{"apps/api", "apps/web"}, "apps/web")
	wtCleanBPortMergedSubmoduleWorktree(t, super, "apps/api", "feat-done")

	// Must not fail trying to git -C the uninitialized module (exit 0 is
	// required by wtCleanBPortRun).
	res := wtCleanBPortRun(t, super, nil, "--dry-run")

	wtCleanBPortWant(t, res.Stdout, []string{"would remove apps/api-feat-done"}, nil)
}

func TestWtCleanBPortSubmoduleFlagInertOnStandalone(t *testing.T) {
	repo := wtCleanBPortMakeRepo(t)
	wt := wtCleanBPortAddWorktree(t, repo, "feat-merged")
	wtCleanBPortCommitFile(t, wt, "f.txt", "work")
	wtCleanBPortGit(t, repo, "merge", "-q", "--no-ff", "-m", "merge", "feat-merged")

	res := wtCleanBPortRun(t, repo, nil, "--dry-run", "--submodule", "apps/api")

	wtCleanBPortWant(t, res.Stdout, []string{"would remove feat-merged"}, nil)
}

func TestWtCleanBPortExplicitStandaloneTopologySkipsSubmoduleEnumeration(t *testing.T) {
	super := wtCleanBPortSuper(t, []string{"apps/api"})
	wtCleanBPortMergedSubmoduleWorktree(t, super, "apps/api", "feat-done")

	// Auto finds the submodule-owned worktree.
	auto := wtCleanBPortRun(t, super, nil, "--dry-run")
	wtCleanBPortWant(t, auto.Stdout, []string{"would remove apps/api-feat-done"}, nil)

	// Explicit standalone scans only the superproject.
	res := wtCleanBPortRun(t, super, nil, "--dry-run", "--topology", "standalone")
	wtCleanBPortWant(t, res.Stdout, nil, []string{"would remove apps/api-feat-done", "apps/api-feat-done"})
}

// ── automatic ledger close at the VCS boundary ──

// wtCleanBPortSeedLedger writes a v1 predecessor store with one open item.
func wtCleanBPortSeedLedger(t *testing.T, repo, branch, change string) string {
	t.Helper()
	common := strings.TrimSpace(wtCleanBPortGit(t, repo, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	realCommon, err := filepath.EvalSymlinks(common)
	if err != nil {
		t.Fatal(err)
	}
	state := map[string]any{
		"v": 1,
		"items": []any{map[string]any{
			"id":          "0123456789abcdef",
			"identity":    map[string]any{"common_dir": realCommon, "branch": branch, "change": change},
			"status":      "open",
			"item_id":     "card-1",
			"provider_id": "test-recipe",
			"native_type": "card",
			"url":         "",
			"state":       "",
			"provider":    map[string]any{},
			"exemption":   "",
			"conflict":    nil,
			"decisions":   []any{map[string]any{"at": "2026-09-13T00:00:00Z", "checkpoint": "", "kind": "open", "choice": "", "note": ""}},
		}},
		"opt_outs": []any{},
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	store := filepath.Join(realCommon, "ai-specs", "ledger", "state.json")
	WriteFile(t, store, string(data))
	return store
}

func TestWtCleanBPortCleanupClosesMatchingLedgerItem(t *testing.T) {
	repo := wtCleanBPortMakeRepo(t)
	wt := wtCleanBPortAddWorktree(t, repo, "feat-ledger")
	wtCleanBPortCommitFile(t, wt, "f.txt", "ledger work")
	wtCleanBPortGit(t, repo, "merge", "-q", "--no-ff", "-m", "merge", "feat-ledger")
	// The stored identity carries a change slug; cleanup only sees the branch.
	store := wtCleanBPortSeedLedger(t, repo, "feat-ledger", "some-change-slug")
	seeded := ReadFile(t, store)

	res := wtCleanBPortRun(t, repo, nil)

	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Errorf("merged worktree should be removed (stat err: %v)", err)
	}
	type decision struct {
		Kind       string `json:"kind"`
		Checkpoint string `json:"checkpoint"`
	}
	type item struct {
		Status    string     `json:"status"`
		Decisions []decision `json:"decisions"`
	}
	var ledger struct {
		V        int `json:"v"`
		Worktree struct {
			Items []item `json:"items"`
		} `json:"worktree"`
		Tracker struct {
			Items []item `json:"items"`
		} `json:"tracker"`
	}
	if err := json.Unmarshal([]byte(ReadFile(t, store)), &ledger); err != nil {
		t.Fatalf("ledger is not JSON: %v", err)
	}
	// One file with a section per capability: the close lands in the worktree
	// section and never in the tracker section.
	if ledger.V != 2 {
		t.Errorf("ledger version = %d, want 2", ledger.V)
	}
	if len(ledger.Worktree.Items) == 0 {
		t.Fatalf("worktree section has no items: %s", ReadFile(t, store))
	}
	row := ledger.Worktree.Items[0]
	if row.Status != "closed" {
		t.Errorf("row status = %q, want closed", row.Status)
	}
	if len(row.Decisions) == 0 {
		t.Fatalf("row has no decisions: %+v", row)
	}
	if last := row.Decisions[len(row.Decisions)-1]; last.Kind != "close" || last.Checkpoint != "archive-close" {
		t.Errorf("last decision = %+v, want close at archive-close", last)
	}
	for _, it := range ledger.Tracker.Items {
		for _, d := range it.Decisions {
			if d.Kind == "close" {
				t.Errorf("the close decision must stay out of the tracker section: %+v", it)
			}
		}
	}
	// The predecessor bytes are kept as the one-shot backup, never lost.
	if got := ReadFile(t, store+".v1-backup"); got != seeded {
		t.Errorf("the predecessor bytes must be backed up before the v2 rewrite:\ngot  %s\nwant %s", got, seeded)
	}
	if !strings.Contains(res.Stdout, "closed ledger item for feat-ledger") {
		t.Errorf("stdout lacks the close report: %q", res.Stdout)
	}
}
