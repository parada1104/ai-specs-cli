package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// addCleanupSubmodule commits apps/<name> as a submodule of the main checkout,
// so every linked worktree branched from main carries the gitlink.
func addCleanupSubmodule(t *testing.T, root, name string) string {
	t.Helper()
	remote := makeRemoteModule(t)
	cleanupGitTest(t, root, "-c", "protocol.file.allow=always", "submodule", "add", "-q", remote, "apps/"+name)
	return filepath.Join(root, "apps", name)
}

// makeCleanupRepoWithSubmodule is a main checkout with one initialized submodule.
func makeCleanupRepoWithSubmodule(t *testing.T) string {
	t.Helper()
	root := makeCleanupRepo(t)
	addCleanupSubmodule(t, root, "api")
	cleanupGitTest(t, root, "commit", "-qm", "add module")
	return root
}

// mergedSubmoduleWorktree is a linked worktree whose checkout has its submodule
// initialized (detached HEAD, the git default), merged into the main checkout.
func mergedSubmoduleWorktree(t *testing.T, root, branch string) string {
	t.Helper()
	wt := addCleanupWorktree(t, root, branch)
	cleanupGitTest(t, wt, "-c", "protocol.file.allow=always", "submodule", "update", "--init", "-q")
	if err := os.WriteFile(filepath.Join(wt, branch+".txt"), []byte("work\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cleanupGitTest(t, wt, "add", ".")
	cleanupGitTest(t, wt, "commit", "-qm", branch)
	cleanupGitTest(t, root, "merge", "-q", "--no-ff", "-m", "merge "+branch, branch)
	return wt
}

// TestCleanupRemovesMergedWorktreeWithCleanSubmodule covers ROB-5 T2(a) and
// S2: git refuses a plain `worktree remove` of a checkout that holds
// submodules, so the proven-clean worktree is removed with --force and its
// `.git/worktrees/<name>` (including modules/) does not survive.
func TestCleanupRemovesMergedWorktreeWithCleanSubmodule(t *testing.T) {
	root := makeCleanupRepoWithSubmodule(t)
	wt := mergedSubmoduleWorktree(t, root, "feat-sub")

	failingGhOnPath(t)
	var stdout, stderr bytes.Buffer
	dry := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", true, nil)
	if code := runCleanup(root, dry, &stdout, &stderr); code != 0 {
		t.Fatalf("dry run exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "would remove feat-sub") {
		t.Fatalf("merged clean submodule worktree not eligible: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	live := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil)
	code := runCleanup(root, live, &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), "removed feat-sub") {
		t.Fatalf("removal exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatalf("worktree survived removal: %v", err)
	}
	if got := cleanupGitTest(t, root, "branch", "--format=%(refname:short)", "--list", "feat-sub"); got != "" {
		t.Fatalf("branch survived removal: %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, ".git", "worktrees", "feat-sub")); !os.IsNotExist(err) {
		t.Fatalf(".git/worktrees/feat-sub (with its modules/) survived removal: %v", err)
	}
}

// TestForcedRemovalRefusesWorktreeDirtiedAfterClassification pins the race the
// review flagged (R1-001): --force would delete a top-level file written between
// classification and removal, which a plain `git worktree remove` refuses, so the
// worktree's own status is re-proven right before the forced removal too.
func TestForcedRemovalRefusesWorktreeDirtiedAfterClassification(t *testing.T) {
	root := makeCleanupRepoWithSubmodule(t)
	wt := mergedSubmoduleWorktree(t, root, "feat-race")
	late := filepath.Join(wt, "written-after-classification.txt")
	if err := os.WriteFile(late, []byte("late work\n"), 0600); err != nil {
		t.Fatal(err)
	}
	records := worktreeRecords(root)
	var record worktreeRecord
	for _, r := range records {
		if r.branch == "feat-race" {
			record = r
		}
	}
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil)

	err := removeWorktreeCleanup(root, record, "feat-race", cfg, records, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "uncommitted or unpushed work") {
		t.Fatalf("forced removal of a dirtied worktree was not refused: %v", err)
	}
	if data, readErr := os.ReadFile(late); readErr != nil || string(data) != "late work\n" {
		t.Fatalf("late work was lost: %q %v", data, readErr)
	}
}

// TestCleanupPreservesMergedWorktreeWithUnintegratedSubmoduleWork covers ROB-5
// T2(a) negatives: a submodule whose work exists only in that checkout keeps the
// whole candidate as `dirty`, and every file and commit survives.
func TestCleanupPreservesMergedWorktreeWithUnintegratedSubmoduleWork(t *testing.T) {
	cases := map[string]func(t *testing.T, sub string){
		"untracked file": func(t *testing.T, sub string) {
			if err := os.WriteFile(filepath.Join(sub, "scratch.txt"), []byte("keep\n"), 0600); err != nil {
				t.Fatal(err)
			}
		},
		"modified tracked file": func(t *testing.T, sub string) {
			if err := os.WriteFile(filepath.Join(sub, "README.md"), []byte("edited\n"), 0600); err != nil {
				t.Fatal(err)
			}
		},
		"unpushed commit on detached HEAD": func(t *testing.T, sub string) {
			cleanupGitTest(t, sub, "commit", "-q", "--allow-empty", "-m", "local only")
		},
		// HEAD sits on a pushed commit, so `git status` in the superproject shows
		// nothing; only the local branch proves the work is unpushed.
		"unpushed local branch with detached HEAD on a pushed commit": func(t *testing.T, sub string) {
			sha := cleanupGitTest(t, sub, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "wip")
			cleanupGitTest(t, sub, "update-ref", "refs/heads/wip", sha)
		},
		"stash entry": func(t *testing.T, sub string) {
			sha := cleanupGitTest(t, sub, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "stash")
			cleanupGitTest(t, sub, "update-ref", "refs/stash", sha)
		},
	}
	for name, dirty := range cases {
		t.Run(name, func(t *testing.T) {
			root := makeCleanupRepoWithSubmodule(t)
			wt := mergedSubmoduleWorktree(t, root, "feat-sub")
			sub := filepath.Join(wt, "apps", "api")
			dirty(t, sub)

			failingGhOnPath(t)
			var stdout, stderr bytes.Buffer
			cfg := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil)
			code := runCleanup(root, cfg, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("cleanup exit=%d stderr=%s", code, stderr.String())
			}
			if !strings.Contains(stdout.String(), "skipped feat-sub (dirty)") {
				t.Fatalf("submodule work was not preserved as dirty: %q", stdout.String())
			}
			assertCleanupPreserved(t, root, wt, "feat-sub")
			if _, err := os.Stat(filepath.Join(sub, ".git")); err != nil {
				t.Fatalf("submodule checkout was removed: %v", err)
			}
		})
	}
}

// TestCleanupSkipsBaseSyncForDetachedSubmodule covers ROB-5 T2(b): the final
// base sync of a detached-HEAD submodule pass is skipped with a status line
// instead of failing the whole run.
func TestCleanupSkipsBaseSyncForDetachedSubmodule(t *testing.T) {
	root := makeCleanupRepoWithSubmodule(t)
	sub := filepath.Join(root, "apps", "api")
	cleanupGitTest(t, sub, "update-ref", "--no-deref", "HEAD", cleanupGitTest(t, sub, "rev-parse", "HEAD"))

	failingGhOnPath(t)
	var stdout, stderr bytes.Buffer
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "monorepo-submodules", false, nil)
	if code := runCleanup(root, cfg, &stdout, &stderr); code != 0 {
		t.Fatalf("detached submodule failed the run: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "skipped base sync main (detached HEAD)") {
		t.Fatalf("detached submodule base sync not reported as skipped: %q", stdout.String())
	}
}

// TestCleanupBaseSyncStillRefusesOtherCheckedOutBranch is the negative for
// ROB-5 T2(b): a submodule checked out on a different branch still errors.
func TestCleanupBaseSyncStillRefusesOtherCheckedOutBranch(t *testing.T) {
	root := makeCleanupRepoWithSubmodule(t)
	sub := filepath.Join(root, "apps", "api")
	cleanupGitTest(t, sub, "branch", "other")
	cleanupGitTest(t, sub, "symbolic-ref", "HEAD", "refs/heads/other")

	failingGhOnPath(t)
	var stdout, stderr bytes.Buffer
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "monorepo-submodules", false, nil)
	if code := runCleanup(root, cfg, &stdout, &stderr); code != 2 {
		t.Fatalf("other checked-out branch exit=%d, want 2; stdout=%q", code, stdout.String())
	}
	if !strings.Contains(stderr.String(), `base branch "main" is not checked out`) {
		t.Fatalf("missing refusal for other checked-out branch: %q", stderr.String())
	}
}

// makeCleanupSuperrepo is a main checkout with two initialized submodules,
// apps/api and apps/web, each from its own remote.
func makeCleanupSuperrepo(t *testing.T) string {
	t.Helper()
	root := makeCleanupRepo(t)
	addCleanupSubmodule(t, root, "api")
	addCleanupSubmodule(t, root, "web")
	cleanupGitTest(t, root, "commit", "-qm", "add modules")
	return root
}

// addModuleCleanupWorktree creates a linked worktree of a submodule repository
// at <root>/.worktrees/apps/<name>-<branch>, the layout cleanup scans.
func addModuleCleanupWorktree(t *testing.T, root, module, name, branch string) string {
	t.Helper()
	path := filepath.Join(root, ".worktrees", "apps", name+"-"+branch)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	cleanupGitTest(t, module, "worktree", "add", "-q", "-b", branch, path, "main")
	if err := os.WriteFile(filepath.Join(path, branch+".txt"), []byte("work\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cleanupGitTest(t, path, "add", ".")
	cleanupGitTest(t, path, "commit", "-qm", branch)
	cleanupGitTest(t, module, "merge", "-q", "--no-ff", "-m", "merge "+branch, branch)
	return path
}

// TestCleanupSuperrepoWorktreesAreCleanedPerRepository covers ROB-5 T3: the
// superproject pass cleans merged superproject worktrees, each module pass
// cleans its own submodule's worktrees, and the unmerged root branch survives.
func TestCleanupSuperrepoWorktreesAreCleanedPerRepository(t *testing.T) {
	root := makeCleanupSuperrepo(t)
	superWT := mergedCleanupCandidate(t, root, "feat-super")
	apiWT := addModuleCleanupWorktree(t, root, filepath.Join(root, "apps", "api"), "api", "feat-done")
	openWT := addCleanupWorktree(t, root, "feat-open")
	if err := os.WriteFile(filepath.Join(openWT, "open.txt"), []byte("open\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cleanupGitTest(t, openWT, "add", ".")
	cleanupGitTest(t, openWT, "commit", "-qm", "open work")

	failingGhOnPath(t)
	var stdout, stderr bytes.Buffer
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "monorepo-submodules", false, nil)
	code := runCleanup(root, cfg, &stdout, &stderr)
	out := stdout.String()
	if code != 0 {
		t.Fatalf("cleanup exit=%d stdout=%q stderr=%s", code, out, stderr.String())
	}
	if !strings.Contains(out, "removed feat-super") {
		t.Fatalf("merged superproject worktree was not cleaned: %q", out)
	}
	if !strings.Contains(out, "removed apps/api-feat-done") {
		t.Fatalf("merged submodule worktree was not cleaned: %q", out)
	}
	if !strings.Contains(out, "skipped feat-open (unmerged)") {
		t.Fatalf("unmerged root branch was not preserved: %q", out)
	}
	if _, err := os.Stat(superWT); !os.IsNotExist(err) {
		t.Fatalf("superproject worktree survived: %v", err)
	}
	if _, err := os.Stat(apiWT); !os.IsNotExist(err) {
		t.Fatalf("submodule worktree survived: %v", err)
	}
	assertCleanupPreserved(t, root, openWT, "feat-open")
}

// TestCleanupModuleScopeLeavesOtherRepositoriesUntouched covers ROB-5 T3 with a
// --submodule scope: only apps/api is scanned, so the other submodule's merged
// worktree and the superproject's merged worktree both survive.
func TestCleanupModuleScopeLeavesOtherRepositoriesUntouched(t *testing.T) {
	root := makeCleanupSuperrepo(t)
	rootWT := mergedCleanupCandidate(t, root, "feat-super")
	webWT := addModuleCleanupWorktree(t, root, filepath.Join(root, "apps", "web"), "web", "feat-web")
	apiWT := addModuleCleanupWorktree(t, root, filepath.Join(root, "apps", "api"), "api", "feat-done")

	failingGhOnPath(t)
	var stdout, stderr bytes.Buffer
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "monorepo-submodules", false, []string{"apps/api"})
	if code := runCleanup(root, cfg, &stdout, &stderr); code != 0 {
		t.Fatalf("scoped cleanup exit=%d stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "removed apps/api-feat-done") {
		t.Fatalf("scoped submodule worktree was not cleaned: %q", out)
	}
	if strings.Contains(out, "apps/web") || strings.Contains(out, "feat-super") {
		t.Fatalf("out-of-scope repository was reported: %q", out)
	}
	if _, err := os.Stat(apiWT); !os.IsNotExist(err) {
		t.Fatalf("scoped submodule worktree survived: %v", err)
	}
	for _, wt := range []string{webWT, rootWT} {
		if _, err := os.Stat(wt); err != nil {
			t.Fatalf("out-of-scope worktree %s was touched: %v", wt, err)
		}
	}
}

// TestCleanupScopeMatchingNoModuleNeverFallsBackToRoot covers ROB-5 T3: a scope
// that matches no module returns no pass, so the root's merged worktree is
// never removed by an unrequested destructive pass.
func TestCleanupScopeMatchingNoModuleNeverFallsBackToRoot(t *testing.T) {
	root := makeCleanupSuperrepo(t)
	rootWT := mergedCleanupCandidate(t, root, "feat-super")

	failingGhOnPath(t)
	var stdout, stderr bytes.Buffer
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "monorepo-submodules", false, []string{"apps/nope"})
	if code := runCleanup(root, cfg, &stdout, &stderr); code != 0 {
		t.Fatalf("unmatched scope exit=%d stderr=%s", code, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("unmatched scope produced cleanup output: %q", stdout.String())
	}
	if _, err := os.Stat(rootWT); err != nil {
		t.Fatalf("root worktree touched by unmatched scope: %v", err)
	}
}

// failingGhOnPath shadows gh with a stub that always fails, so provider evidence
// is absent. Unlike hideGhFromPath it keeps PATH intact: `git submodule` is a
// shell script and needs sh, sed and basename on PATH.
func failingGhOnPath(t *testing.T) {
	t.Helper()
	installFakeGh(t, "exit 1")
}

// TestCleanupSeesUntrackedFilesWhenStatusHidesThem pins R1 P1-1 (S6): `git
// status --porcelain` honors status.showUntrackedFiles=no, so a new untracked
// file would pass every clean check and `worktree remove --force` would delete
// it. Each check forces --untracked-files=all, so the file survives.
func TestCleanupSeesUntrackedFilesWhenStatusHidesThem(t *testing.T) {
	cases := map[string]func(wt string) string{
		"worktree file":  func(wt string) string { return filepath.Join(wt, "new.txt") },
		"submodule file": func(wt string) string { return filepath.Join(wt, "apps", "api", "new.txt") },
	}
	for name, at := range cases {
		t.Run(name, func(t *testing.T) {
			root := makeCleanupRepoWithSubmodule(t)
			wt := mergedSubmoduleWorktree(t, root, "feat-sub")
			cleanupGitTest(t, root, "config", "status.showUntrackedFiles", "no")
			cleanupGitTest(t, filepath.Join(wt, "apps", "api"), "config", "status.showUntrackedFiles", "no")
			file := at(wt)
			if err := os.WriteFile(file, []byte("keep\n"), 0600); err != nil {
				t.Fatal(err)
			}

			failingGhOnPath(t)
			var stdout, stderr bytes.Buffer
			cfg := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil)
			if code := runCleanup(root, cfg, &stdout, &stderr); code != 0 {
				t.Fatalf("cleanup exit=%d stderr=%s", code, stderr.String())
			}
			if !strings.Contains(stdout.String(), "skipped feat-sub (dirty)") {
				t.Fatalf("untracked file was not seen as dirty: %q", stdout.String())
			}
			assertCleanupPreserved(t, root, wt, "feat-sub")
			if data, err := os.ReadFile(file); err != nil || string(data) != "keep\n" {
				t.Fatalf("untracked file was lost: %q %v", data, err)
			}
		})
	}
}

// TestForcedRemovalSeesUntrackedFilesWhenStatusHidesThem pins the re-check right
// before `worktree remove --force` on its own (S6), independent of classification.
func TestForcedRemovalSeesUntrackedFilesWhenStatusHidesThem(t *testing.T) {
	root := makeCleanupRepoWithSubmodule(t)
	wt := mergedSubmoduleWorktree(t, root, "feat-race")
	cleanupGitTest(t, root, "config", "status.showUntrackedFiles", "no")
	late := filepath.Join(wt, "late.txt")
	if err := os.WriteFile(late, []byte("late work\n"), 0600); err != nil {
		t.Fatal(err)
	}
	records := worktreeRecords(root)
	var record worktreeRecord
	for _, r := range records {
		if r.branch == "feat-race" {
			record = r
		}
	}
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil)
	err := removeWorktreeCleanup(root, record, "feat-race", cfg, records, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "uncommitted or unpushed work") {
		t.Fatalf("forced removal ignored a hidden untracked file: %v", err)
	}
	if data, readErr := os.ReadFile(late); readErr != nil || string(data) != "late work\n" {
		t.Fatalf("late work was lost: %q %v", data, readErr)
	}
}

// TestCleanupChecksSubmodulePathsWithSpaces pins R1 P1-2 (S7): splitting
// `git submodule status` on whitespace turned `apps/core api` into `apps/core`,
// checking that module twice and never the second one. A stash only in
// `apps/core api` must keep the candidate.
func TestCleanupChecksSubmodulePathsWithSpaces(t *testing.T) {
	root := makeCleanupRepo(t)
	addCleanupSubmodule(t, root, "core")
	addCleanupSubmodule(t, root, "core api")
	cleanupGitTest(t, root, "commit", "-qm", "add modules")
	wt := mergedSubmoduleWorktree(t, root, "feat-sub")
	spaced := filepath.Join(wt, "apps", "core api")
	sha := cleanupGitTest(t, spaced, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "stash")
	cleanupGitTest(t, spaced, "update-ref", "refs/stash", sha)

	subs, err := submodulePaths(wt)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(wt, "apps", "core"), spaced}
	if strings.Join(subs, "\n") != strings.Join(want, "\n") {
		t.Fatalf("submodulePaths = %q, want %q", subs, want)
	}
	modules, err := cleanupModulePaths(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantModules := []string{RealPath(filepath.Join(root, "apps", "core")), RealPath(filepath.Join(root, "apps", "core api"))}
	if strings.Join(modules, "\n") != strings.Join(wantModules, "\n") {
		t.Fatalf("cleanupModulePaths = %q, want %q", modules, wantModules)
	}

	failingGhOnPath(t)
	var stdout, stderr bytes.Buffer
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil)
	if code := runCleanup(root, cfg, &stdout, &stderr); code != 0 {
		t.Fatalf("cleanup exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "skipped feat-sub (dirty)") {
		t.Fatalf("stash in the spaced submodule was not preserved: %q", stdout.String())
	}
	assertCleanupPreserved(t, root, wt, "feat-sub")
	if got := cleanupGitTest(t, spaced, "rev-parse", "refs/stash"); got != sha {
		t.Fatalf("stash lost: %q", got)
	}
}

// TestSubmodulePathsIncludesNestedModules keeps the NUL-delimited listing (S7)
// recursive: a nested submodule, here with a space in its path, is checked too.
func TestSubmodulePathsIncludesNestedModules(t *testing.T) {
	src := t.TempDir()
	cleanupGitTest(t, src, "init", "-q", "-b", "main")
	cleanupGitTest(t, src, "commit", "-q", "--allow-empty", "-m", "init")
	cleanupGitTest(t, src, "-c", "protocol.file.allow=always", "submodule", "add", "-q", makeRemoteModule(t), "deep mod")
	cleanupGitTest(t, src, "commit", "-qm", "nest")
	outer := t.TempDir() + "/outer.git"
	cleanupGitTest(t, src, "clone", "--bare", "-q", src, outer)

	root := makeCleanupRepo(t)
	cleanupGitTest(t, root, "-c", "protocol.file.allow=always", "submodule", "add", "-q", "file://"+outer, "apps/outer")
	cleanupGitTest(t, root, "-c", "protocol.file.allow=always", "submodule", "update", "--init", "--recursive", "-q")
	cleanupGitTest(t, root, "commit", "-qm", "add outer")

	subs, err := submodulePaths(root)
	if err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "apps", "outer", "deep mod")
	want := []string{filepath.Join(root, "apps", "outer"), nested}
	if strings.Join(subs, "\n") != strings.Join(want, "\n") {
		t.Fatalf("submodulePaths = %q, want %q", subs, want)
	}
	if submodulesUnintegrated(subs) {
		t.Fatal("clean nested submodules reported unintegrated")
	}
	sha := cleanupGitTest(t, nested, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "stash")
	cleanupGitTest(t, nested, "update-ref", "refs/stash", sha)
	if !submodulesUnintegrated(subs) {
		t.Fatal("stash in the nested submodule was not seen")
	}
}
