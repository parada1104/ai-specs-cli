package blackbox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLedgerMatrixE2E exercises the hermetic 3×3×4 matrix:
//
//	3 tracker providers (trello, linear, jinna)
//	× 3 VCS providers   (github, gitlab, bitbucket)
//	× 4 merge strategies (merge-commit, fast-forward, rebase, squash)
//
// All git remotes are local bare repositories and gh/glab/bb are executable
// shims in PATH reading local JSON fixtures, so the suite runs cleanly under
// `docker run --network none`.
func TestLedgerMatrixE2E(t *testing.T) {
	type trackerSpec struct {
		provider   string
		itemID     string
		itemURL    string
		nativeType string
		manifest   string
		reconcile  string
		event      string
		scope      string
		propKey    string
		propVal    string
	}
	trackers := []trackerSpec{
		{
			provider: "trello", itemID: "69ec097f13e2d38ecd89a557", itemURL: "https://trello.com/c/demo1",
			nativeType: "card",
			manifest:   "provider = \"trello\"\nboard_id = \"69ec097f13e2d38ecd89a557\"\ndefault_list = \"In Progress\"\nreview_list = \"Review\"\ndone_list = \"Done\"\nledger_mode = \"ask\"\n",
			event:      "delivery", scope: "69ec097f13e2d38ecd89a557", propKey: "list", propVal: "In Progress",
		},
		{
			provider: "linear", itemID: "ROB-42", itemURL: "https://linear.app/test/issue/ROB-42",
			nativeType: "issue",
			manifest:   "provider = \"linear\"\nteam_key = \"ROB\"\ndefault_state = \"In Progress\"\nreview_state = \"In Review\"\ndone_state = \"Done\"\nledger_mode = \"ask\"\n",
			event:      "delivery", scope: "ROB", propKey: "state", propVal: "In Progress",
		},
		{
			provider: "jinna", itemID: "579", itemURL: "https://jinna.example/work_packages/579",
			nativeType: "work-package",
			manifest:   "provider = \"jinna\"\nproject = \"ai-specs\"\ndefault_status = \"In progress\"\nreview_status = \"In review\"\ndone_status = \"Closed\"\nledger_mode = \"ask\"\n",
			event:      "delivery", scope: "ai-specs", propKey: "status", propVal: "In progress",
		},
	}

	type vcsSpec struct {
		provider string
		cli      string
		create   string
	}
	vcsList := []vcsSpec{
		{provider: "github", cli: "gh", create: "gh pr create --base development --title test --body test"},
		{provider: "gitlab", cli: "glab", create: "glab mr create --source-branch feat/demo --target-branch development --title test --description test --yes"},
		{provider: "bitbucket", cli: "bb", create: "bb pr create --source feat/demo --destination development --title test --body test"},
	}

	strategies := []string{"merge-commit", "fast-forward", "rebase", "squash"}

	for _, tr := range trackers {
		for _, vcs := range vcsList {
			for _, strat := range strategies {
				name := fmt.Sprintf("%s_%s_%s", tr.provider, vcs.provider, strat)
				t.Run(name, func(t *testing.T) {
					e := setupMatrixEnv(t, tr.provider, tr.manifest, vcs.provider)
					branch := "feat/matrix-change"

					// 1. Workstream (no change) must leave 0 open rows on prepush and apply-start.
					runMatrixWorkstreamCheck(t, e)

					// 2. Real change branch with product commit.
					wt := filepath.Join(e.repo, ".worktrees", "matrix-change")
					matrixGit(t, e.repo, "worktree", "add", "-q", "-b", branch, wt, "development")
					WriteFile(t, filepath.Join(wt, "app.go"), "package app\nfunc Matrix() int { return 1 }\n")
					matrixGit(t, wt, "add", "app.go")
					matrixGit(t, wt, "commit", "-q", "-m", "feat: matrix change")
					matrixGit(t, wt, "push", "-q", "-u", "origin", branch)
					headSHA := strings.TrimSpace(matrixGit(t, wt, "rev-parse", "HEAD"))

					// 3. pr_create on unlinked branch MUST NOT auto-open any row and exits 0 (advisory).
					hookPayload, _ := json.Marshal(map[string]any{
						"tool_name":  "Bash",
						"tool_input": map[string]any{"command": vcs.create},
					})
					prRes := e.runCLI(wt, []string{"tracker-card-gate", "--hook", "--project-root", wt}, string(hookPayload))
					if prRes.Code != 0 {
						t.Fatalf("tracker-card-gate pr_create exit=%d stderr=%s", prRes.Code, prRes.Stderr)
					}
					if st := readMatrixState(t, e.repo); len(st.Worktree.Items) != 0 || len(st.Tracker.Items) != 0 {
						t.Fatalf("pr_create auto-opened row(s): wt=%d tr=%d", len(st.Worktree.Items), len(st.Tracker.Items))
					}

					// 4. Link with --state and --provider-json.
					linkRes := e.runCLI(wt, []string{
						"changes", "tracker", "--root", wt,
						"--link", tr.itemID, "--url", tr.itemURL,
						"--state", "in-progress",
						"--provider-json", `{"source":"matrix"}`,
						"--json",
					}, "")
					if linkRes.Code != 0 {
						t.Fatalf("changes tracker --link exit=%d stderr=%s", linkRes.Code, linkRes.Stderr)
					}
					st := readMatrixState(t, e.repo)
					if len(st.Tracker.Items) != 1 {
						t.Fatalf("expected 1 tracker item, got %d", len(st.Tracker.Items))
					}
					item := st.Tracker.Items[0]
					if item.TrackerProvider != tr.provider || item.NativeType != tr.nativeType || item.State != "in-progress" {
						t.Fatalf("unexpected linked item: provider=%q native_type=%q state=%q (want %q %q %q)",
							item.TrackerProvider, item.NativeType, item.State, tr.provider, tr.nativeType, "in-progress")
					}

					// 5. Write VCS shim fixture (open PR/MR) and run `ai-specs delivery sync`.
					e.writeVCSShim(t, vcs.cli, branch, headSHA, "", "https://example.test/pr/42")
					syncOpen := e.runCLI(e.repo, []string{"delivery", "sync", "--root", e.repo, "--branch", branch, "--provider", vcs.provider, "--json"}, "")
					if syncOpen.Code != 0 {
						t.Fatalf("delivery sync (open) exit=%d stderr=%s stdout=%s", syncOpen.Code, syncOpen.Stderr, syncOpen.Stdout)
					}
					st = readMatrixState(t, e.repo)
					if len(st.Delivery.Items) != 1 || st.Delivery.Items[0].ApprovedHeadSHA != headSHA || st.Delivery.Items[0].TrackerItemID != tr.itemID {
						t.Fatalf("unexpected delivery record after open sync: %+v", st.Delivery.Items)
					}

					// 6. Merge using the exact strategy into bare origin/development.
					mergedSHA := matrixMergeIntoOrigin(t, e.bare, e.baseClone, branch, strat)
					matrixGit(t, e.repo, "fetch", "-q", "origin")

					// Update VCS shim fixture to merged state and sync delivery.
					e.writeVCSShim(t, vcs.cli, branch, headSHA, mergedSHA, "https://example.test/pr/42")
					syncMerged := e.runCLI(e.repo, []string{"delivery", "sync", "--root", e.repo, "--branch", branch, "--provider", vcs.provider, "--json"}, "")
					if syncMerged.Code != 0 {
						t.Fatalf("delivery sync (merged) exit=%d stderr=%s stdout=%s", syncMerged.Code, syncMerged.Stderr, syncMerged.Stdout)
					}

					// 7. Close via `worktree-cleanup` (run from main repo root).
					cleanRes := e.runCLI(e.repo, []string{"worktree-cleanup"}, "")
					if cleanRes.Code != 0 {
						t.Fatalf("worktree-cleanup exit=%d stdout=%s stderr=%s", cleanRes.Code, cleanRes.Stdout, cleanRes.Stderr)
					}
					st = readMatrixState(t, e.repo)
					for _, wtItem := range st.Worktree.Items {
						if wtItem.Status != "closed" {
							t.Fatalf("expected worktree row closed after cleanup, got %+v", wtItem)
						}
					}
					for _, tgt := range st.Worktree.Targets {
						if tgt.Closed == "" {
							t.Fatalf("expected target closed after cleanup, got %+v", tgt)
						}
					}
				})
			}
		}
	}

	// Additional scenario: deleted local branch reconciliation (--coverage -> --close / --close --merged-sha / --abandon).
	t.Run("deleted_branch_stale_reconciliation", func(t *testing.T) {
		tr := trackers[1] // linear
		e := setupMatrixEnv(t, tr.provider, tr.manifest, "github")

		for _, tc := range []struct {
			branch string
			mode   string // "delivery" | "merged-sha" | "abandon"
		}{
			{"feat/stale-delivery", "delivery"},
			{"feat/stale-sha", "merged-sha"},
			{"feat/stale-abandon", "abandon"},
		} {
			wt := filepath.Join(e.repo, ".worktrees", filepath.Base(tc.branch))
			matrixGit(t, e.repo, "worktree", "add", "-q", "-b", tc.branch, wt, "development")
			WriteFile(t, filepath.Join(wt, filepath.Base(tc.branch)+".go"), "package app\n")
			matrixGit(t, wt, "add", ".")
			matrixGit(t, wt, "commit", "-q", "-m", tc.branch)
			matrixGit(t, wt, "push", "-q", "-u", "origin", tc.branch)
			headSHA := strings.TrimSpace(matrixGit(t, wt, "rev-parse", "HEAD"))
			if res := e.runCLI(wt, []string{"changes", "tracker", "--root", wt, "--link", "ROB-90", "--state", "in-progress"}, ""); res.Code != 0 {
				t.Fatalf("link %s: %s", tc.branch, res.Stderr)
			}
			var mergedSHA string
			if tc.mode != "abandon" {
				mergedSHA = matrixMergeIntoOrigin(t, e.bare, e.baseClone, tc.branch, "squash")
				matrixGit(t, e.repo, "fetch", "-q", "origin")
				matrixGit(t, e.repo, "update-ref", "refs/heads/development", mergedSHA)
			}
			if tc.mode == "delivery" {
				e.writeVCSShim(t, "gh", tc.branch, headSHA, mergedSHA, "https://example.test/pr/90")
				if res := e.runCLI(e.repo, []string{"delivery", "sync", "--root", e.repo, "--branch", tc.branch, "--provider", "github"}, ""); res.Code != 0 {
					t.Fatalf("delivery sync %s: %s", tc.branch, res.Stderr)
				}
			}
			// Simulate external deletion of worktree + local branch.
			matrixGit(t, e.repo, "worktree", "remove", "--force", wt)
			matrixGit(t, e.repo, "branch", "-D", tc.branch)

			cov := e.runCLI(e.repo, []string{"changes", "tracker", "--root", e.repo, "--coverage", "--json"}, "")
			if cov.Code != 0 || !strings.Contains(cov.Stdout, tc.branch) {
				t.Fatalf("coverage missing stale %s: code=%d out=%s err=%s", tc.branch, cov.Code, cov.Stdout, cov.Stderr)
			}

			var closeArgs []string
			switch tc.mode {
			case "delivery":
				closeArgs = []string{"changes", "tracker", "--root", e.repo, "--branch", tc.branch, "--close"}
			case "merged-sha":
				closeArgs = []string{"changes", "tracker", "--root", e.repo, "--branch", tc.branch, "--close", "--merged-sha", mergedSHA}
			case "abandon":
				closeArgs = []string{"changes", "tracker", "--root", e.repo, "--branch", tc.branch, "--abandon", "--reason", "superseded in matrix test"}
			}
			res := e.runCLI(e.repo, closeArgs, "")
			if res.Code != 0 {
				t.Fatalf("%s close failed: code=%d out=%s err=%s", tc.mode, res.Code, res.Stdout, res.Stderr)
			}
		}

		st := readMatrixState(t, e.repo)
		for _, wtItem := range st.Worktree.Items {
			if wtItem.Status != "closed" {
				t.Fatalf("expected all stale rows closed, found %+v", wtItem)
			}
		}
	})

	// Additional scenario: branch reuse after squash merge preserves branch and open row.
	t.Run("branch_reuse_after_squash_preserved", func(t *testing.T) {
		tr := trackers[0] // trello
		e := setupMatrixEnv(t, tr.provider, tr.manifest, "github")
		branch := "feat/reused"
		wt := filepath.Join(e.repo, ".worktrees", "reused")
		matrixGit(t, e.repo, "worktree", "add", "-q", "-b", branch, wt, "development")
		WriteFile(t, filepath.Join(wt, "reused.go"), "package app\nfunc V1() {}\n")
		matrixGit(t, wt, "add", ".")
		matrixGit(t, wt, "commit", "-q", "-m", "v1")
		matrixGit(t, wt, "push", "-q", "-u", "origin", branch)
		oldTip := strings.TrimSpace(matrixGit(t, wt, "rev-parse", "HEAD"))

		if res := e.runCLI(wt, []string{"changes", "tracker", "--root", wt, "--link", "card-reused", "--state", "in-progress"}, ""); res.Code != 0 {
			t.Fatalf("link failed: %s", res.Stderr)
		}
		mergedSHA := matrixMergeIntoOrigin(t, e.bare, e.baseClone, branch, "squash")
		matrixGit(t, e.repo, "fetch", "-q", "origin")
		matrixGit(t, e.repo, "update-ref", "refs/heads/development", mergedSHA)

		e.writeVCSShim(t, "gh", branch, oldTip, mergedSHA, "https://example.test/pr/91")
		if res := e.runCLI(e.repo, []string{"delivery", "sync", "--root", e.repo, "--branch", branch, "--provider", "github"}, ""); res.Code != 0 {
			t.Fatalf("delivery sync failed: %s", res.Stderr)
		}

		// Reuse the branch with a brand new commit after squash merge.
		WriteFile(t, filepath.Join(wt, "reused.go"), "package app\nfunc V2() {}\n")
		matrixGit(t, wt, "add", ".")
		matrixGit(t, wt, "commit", "-q", "-m", "v2 reused")
		matrixGit(t, wt, "push", "-q", "origin", branch)

		cleanRes := e.runCLI(e.repo, []string{"worktree-cleanup"}, "")
		if cleanRes.Code != 0 {
			t.Fatalf("worktree-cleanup exit=%d stderr=%s", cleanRes.Code, cleanRes.Stderr)
		}
		// Local branch and open row must still exist!
		if _, err := exec.Command("git", "-C", e.repo, "show-ref", "--verify", "--quiet", "refs/heads/"+branch).CombinedOutput(); err != nil {
			t.Fatalf("reused branch %s was wrongly deleted after squash merge", branch)
		}
		st := readMatrixState(t, e.repo)
		if len(st.Worktree.Items) != 1 || st.Worktree.Items[0].Status != "open" {
			t.Fatalf("expected reused branch row to stay open, got %+v", st.Worktree.Items)
		}
	})

	// Additional scenario: compaction (40 closed + 2 open -> 2 kept, 40 archived, idempotent).
	t.Run("compaction_40_closed_2_open", func(t *testing.T) {
		tr := trackers[1]
		e := setupMatrixEnv(t, tr.provider, tr.manifest, "github")
		statePath := filepath.Join(e.repo, ".git", "ai-specs", "ledger", "state.json")
		mustMkdir(t, filepath.Dir(statePath))

		var wtItems []map[string]any
		var trItems []map[string]any
		var targets []map[string]any
		for i := 0; i < 40; i++ {
			id := fmt.Sprintf("c-%02d", i)
			br := fmt.Sprintf("feat/c-%02d", i)
			wtItems = append(wtItems, map[string]any{
				"id": id, "identity": map[string]any{"common_dir": e.commonDir, "branch": br, "change": br},
				"status": "closed",
				"decisions": []map[string]any{
					{"at": "2026-12-10T10:00:00Z", "checkpoint": "archive-close", "kind": "close", "choice": "merged-sha", "note": "x"},
				},
			})
			trItems = append(trItems, map[string]any{
				"id": id, "identity": map[string]any{"common_dir": e.commonDir, "branch": br, "change": br},
				"item_id": fmt.Sprintf("ROB-%d", i), "provider_id": "tracker-flow", "tracker_provider": "linear",
				"native_type": "issue", "state": "done", "provider": map[string]any{}, "decisions": []any{},
			})
			targets = append(targets, map[string]any{
				"common_dir": e.commonDir, "branch": br, "target": "development", "source": "inferred",
				"at": "2026-12-09T10:00:00Z", "closed": "2026-12-10T10:00:00Z",
			})
		}
		for i := 0; i < 2; i++ {
			id := fmt.Sprintf("o-%02d", i)
			br := fmt.Sprintf("feat/o-%02d", i)
			wtItems = append(wtItems, map[string]any{
				"id": id, "identity": map[string]any{"common_dir": e.commonDir, "branch": br, "change": br},
				"status": "open", "decisions": []any{},
			})
			trItems = append(trItems, map[string]any{
				"id": id, "identity": map[string]any{"common_dir": e.commonDir, "branch": br, "change": br},
				"item_id": fmt.Sprintf("OPEN-%d", i), "provider_id": "tracker-flow", "tracker_provider": "linear",
				"native_type": "issue", "state": "in-progress", "provider": map[string]any{}, "decisions": []any{},
			})
		}
		raw, _ := json.MarshalIndent(map[string]any{
			"v":        2,
			"worktree": map[string]any{"items": wtItems, "targets": targets},
			"tracker":  map[string]any{"items": trItems, "opt_outs": []any{}},
			"plan":     map[string]any{"items": []any{}},
			"delivery": map[string]any{"items": []any{}},
		}, "", "  ")
		WriteFile(t, statePath, string(raw))

		res1 := e.runCLI(e.repo, []string{"changes", "tracker", "--root", e.repo, "--compact", "--json"}, "")
		if res1.Code != 0 {
			t.Fatalf("compact exit=%d err=%s", res1.Code, res1.Stderr)
		}
		st := readMatrixState(t, e.repo)
		if len(st.Worktree.Items) != 2 || len(st.Tracker.Items) != 2 || len(st.Worktree.Targets) != 0 {
			t.Fatalf("unexpected post-compact state: wt=%d tr=%d tg=%d", len(st.Worktree.Items), len(st.Tracker.Items), len(st.Worktree.Targets))
		}
		archiveRaw, err := os.ReadFile(filepath.Join(e.repo, ".git", "ai-specs", "ledger", "archive", "2026-12.json"))
		if err != nil {
			t.Fatalf("read archive: %v", err)
		}
		var af struct {
			Worktree []any `json:"worktree"`
			Tracker  []any `json:"tracker"`
			Targets  []any `json:"targets"`
		}
		if err := json.Unmarshal(archiveRaw, &af); err != nil {
			t.Fatalf("decode archive: %v", err)
		}
		if len(af.Worktree) != 40 || len(af.Tracker) != 40 || len(af.Targets) != 40 {
			t.Fatalf("archive counts = wt:%d tr:%d tg:%d, want 40 each", len(af.Worktree), len(af.Tracker), len(af.Targets))
		}
		res2 := e.runCLI(e.repo, []string{"changes", "tracker", "--root", e.repo, "--compact", "--json"}, "")
		if res2.Code != 0 || !strings.Contains(res2.Stdout, `"worktree_moved":0`) {
			t.Fatalf("expected idempotent no-op compact, got code=%d out=%s err=%s", res2.Code, res2.Stdout, res2.Stderr)
		}
	})

	// Additional scenario: --reconcile on all 3 providers (none returns unconfigured).
	for _, tr := range trackers {
		t.Run("reconcile_"+tr.provider, func(t *testing.T) {
			e := setupMatrixEnv(t, tr.provider, tr.manifest, "github")
			wt := filepath.Join(e.repo, ".worktrees", "rec")
			matrixGit(t, e.repo, "worktree", "add", "-q", "-b", "feat/rec", wt, "development")
			WriteFile(t, filepath.Join(wt, "rec.go"), "package app\n")
			matrixGit(t, wt, "add", ".")
			matrixGit(t, wt, "commit", "-q", "-m", "rec")
			if res := e.runCLI(wt, []string{"changes", "tracker", "--root", wt, "--link", tr.itemID, "--state", "in-progress"}, ""); res.Code != 0 {
				t.Fatalf("link failed: %s", res.Stderr)
			}
			obsPath := filepath.Join(e.tmp, "obs.json")
			obsRaw, _ := json.Marshal(map[string]any{
				"provider_id": "tracker-flow",
				"scope":       tr.scope,
				"item_id":     tr.itemID,
				"observed_at": time.Now().UTC().Format(time.RFC3339),
				"event":       tr.event,
				"properties":  map[string]any{tr.propKey: tr.propVal},
			})
			WriteFile(t, obsPath, string(obsRaw))
			recRes := e.runCLI(wt, []string{
				"worktree-gate", "--ledger", "--checkpoint", "apply-start",
				"--project-root", wt,
				"--reconcile", obsPath, "--reconcile-event", tr.event,
			}, "")
			if strings.Contains(recRes.Stdout, `"outcome":"unconfigured"`) || strings.Contains(recRes.Stdout, `"outcome": "unconfigured"`) {
				t.Fatalf("reconcile for %s returned unconfigured: %s", tr.provider, recRes.Stdout)
			}
			if !strings.Contains(recRes.Stdout, `"outcome":"agree"`) && !strings.Contains(recRes.Stdout, `"outcome": "agree"`) {
				t.Fatalf("reconcile for %s expected agree, got: stdout=%s stderr=%s", tr.provider, recRes.Stdout, recRes.Stderr)
			}
		})
	}
}

type matrixEnv struct {
	tmp       string
	home      string
	binDir    string
	bare      string
	baseClone string
	repo      string
	commonDir string
}

func setupMatrixEnv(t *testing.T, trackerProvider, trackerConfig, vcsProvider string) matrixEnv {
	t.Helper()
	tmp := TempDir(t)
	home := isolatedHomeIn(t, tmp, true)
	binDir := filepath.Join(tmp, "shims")
	mustMkdir(t, binDir)
	bare := filepath.Join(tmp, "origin.git")
	baseClone := filepath.Join(tmp, "base-clone")
	repo := filepath.Join(tmp, "repo")

	matrixGit(t, tmp, "init", "-q", "--bare", "-b", "development", bare)
	matrixGit(t, tmp, "clone", "-q", bare, repo)
	matrixGit(t, repo, "config", "user.email", "matrix@example.invalid")
	matrixGit(t, repo, "config", "user.name", "Matrix")

	manifest := fmt.Sprintf(`[project]
name = "matrix"

[agents]
enabled = ["claude"]

[recipes.worktree-flow]
enabled = true
[recipes.worktree-flow.config]
worktrees_dir = ".worktrees"
integration_branch = "development"
gate_mode = "ask"

[recipes.vcs-flow]
enabled = true
[recipes.vcs-flow.config]
provider = %q
base_branch = "development"

[recipes.tracker-flow]
enabled = true
[recipes.tracker-flow.config]
%s

[recipes.plan-build-flow]
enabled = true
[recipes.plan-build-flow.config]
mode = "odd"

[tracking]
tracker = %q
`, vcsProvider, trackerConfig, trackerProvider)

	WriteFile(t, filepath.Join(repo, "ai-specs", "ai-specs.toml"), manifest)
	WriteFile(t, filepath.Join(repo, "README.md"), "base\n")
	matrixGit(t, repo, "add", "-A")
	matrixGit(t, repo, "commit", "-q", "-m", "chore: seed repo")
	matrixGit(t, repo, "push", "-q", "-u", "origin", "development")

	// Clone a separate base clone used to simulate remote PR/MR merges.
	matrixGit(t, tmp, "clone", "-q", bare, baseClone)
	matrixGit(t, baseClone, "config", "user.email", "merger@example.invalid")
	matrixGit(t, baseClone, "config", "user.name", "Merger")

	commonDir := strings.TrimSpace(matrixGit(t, repo, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	e := matrixEnv{tmp: tmp, home: home, binDir: binDir, bare: bare, baseClone: baseClone, repo: repo, commonDir: commonDir}

	// Sync to materialize witness.json, reconcile mapping, and runtime snapshot.
	syncRes := e.runCLI(repo, []string{"sync", repo}, "")
	if syncRes.Code != 0 {
		t.Fatalf("ai-specs sync failed: code=%d stdout=%s stderr=%s", syncRes.Code, syncRes.Stdout, syncRes.Stderr)
	}
	// Commit any manifest stamps written by sync so feature worktrees inherit them.
	if status := strings.TrimSpace(matrixGit(t, repo, "status", "--porcelain", "ai-specs/ai-specs.toml")); status != "" {
		matrixGit(t, repo, "add", "ai-specs/ai-specs.toml")
		matrixGit(t, repo, "commit", "-q", "-m", "chore: commit synced manifest")
		matrixGit(t, repo, "push", "-q", "origin", "development")
	}
	return e
}

func (e matrixEnv) runCLI(cwd string, args []string, stdin string) Result {
	cmd := exec.Command(binary, args...)
	cmd.Dir = cwd
	cmd.Stdin = strings.NewReader(stdin)
	homeDir := filepath.Join(e.tmp, "home")
	_ = os.MkdirAll(homeDir, 0o755)
	cmd.Env = []string{
		"PATH=" + e.binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + homeDir,
		"TMPDIR=" + e.tmp,
		"AI_SPECS_HOME=" + e.home,
		"AI_SPECS_NO_NETWORK=1",
		"GIT_CEILING_DIRECTORIES=" + e.tmp,
		"LC_ALL=C",
		"LANG=C",
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	_ = cmd.Run()
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
}

func (e matrixEnv) writeVCSShim(t *testing.T, cli, branch, headSHA, mergedSHA, prURL string) {
	t.Helper()
	var viewJSON, listJSON string
	switch cli {
	case "gh":
		var mc any
		if mergedSHA != "" {
			mc = map[string]any{"oid": mergedSHA}
		}
		v, _ := json.Marshal(map[string]any{
			"url": prURL, "baseRefName": "development", "headRefOid": headSHA, "mergeCommit": mc,
		})
		l, _ := json.Marshal([]map[string]any{
			{"headRefOid": headSHA, "mergeCommit": mc},
		})
		viewJSON, listJSON = string(v), string(l)
	case "glab":
		v, _ := json.Marshal(map[string]any{
			"web_url": prURL, "source_branch": branch, "target_branch": "development",
			"sha": headSHA, "merge_commit_sha": mergedSHA, "squash_commit_sha": mergedSHA,
		})
		l, _ := json.Marshal([]map[string]any{
			{"web_url": prURL, "source_branch": branch, "target_branch": "development",
				"sha": headSHA, "merge_commit_sha": mergedSHA, "squash_commit_sha": mergedSHA},
		})
		viewJSON, listJSON = string(v), string(l)
	case "bb":
		l, _ := json.Marshal(map[string]any{
			"pullRequests": []map[string]any{
				{"url": prURL, "source_branch": branch, "destination_branch": "development",
					"head_sha": headSHA, "merge_commit": mergedSHA},
			},
		})
		listJSON = string(l)
		viewJSON = "{}"
	}
	var script string
	switch cli {
	case "glab":
		script = fmt.Sprintf(`#!/bin/sh
if [ "$2" = "view" ]; then
  printf '%%s\n' '%s'
  exit 0
fi
if [ "$2" = "list" ]; then
  has_mode=0
  got_source=""
  shift 2
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --state|--state=*) echo "ERROR: Unknown flag: --state." >&2; exit 2 ;;
      --merged|-M|--all|-A) has_mode=1; shift ;;
      --source-branch|-s) got_source="$2"; shift 2 ;;
      --output|-F) shift 2 ;;
      *) shift ;;
    esac
  done
  [ "$has_mode" -eq 1 ] || { echo "missing --merged or --all" >&2; exit 2; }
  [ "$got_source" = '%s' ] || { echo "bad --source-branch: $got_source" >&2; exit 2; }
  printf '%%s\n' '%s'
  exit 0
fi
exit 1
`, viewJSON, branch, listJSON)
	case "bb":
		script = fmt.Sprintf(`#!/bin/sh
if [ "$2" = "view" ]; then
  case "$3" in
    ''|*[!0-9]*|0) echo "invalid PR ID: $3" >&2; exit 2 ;;
  esac
  exit 2
fi
if [ "$2" = "list" ]; then
  got_source=""
  shift 2
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --source) got_source="$2"; shift 2 ;;
      *) shift ;;
    esac
  done
  [ "$got_source" = '%s' ] || { echo "bad --source: $got_source" >&2; exit 2; }
  printf '%%s\n' '%s'
  exit 0
fi
exit 1
`, branch, listJSON)
	default:
		script = fmt.Sprintf(`#!/bin/sh
if [ "$2" = "view" ]; then
  printf '%%s\n' '%s'
  exit 0
fi
if [ "$2" = "list" ]; then
  printf '%%s\n' '%s'
  exit 0
fi
exit 1
`, viewJSON, listJSON)
	}
	p := filepath.Join(e.binDir, cli)
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatalf("write shim %s: %v", p, err)
	}
}

func runMatrixWorkstreamCheck(t *testing.T, e matrixEnv) {
	t.Helper()
	wsDir := filepath.Join(e.repo, ".worktrees", "ws")
	matrixGit(t, e.repo, "worktree", "add", "-q", "-b", "chore/ws", wsDir, "development")
	defer matrixGit(t, e.repo, "branch", "-D", "chore/ws")
	defer matrixGit(t, e.repo, "worktree", "remove", "--force", wsDir)

	headSHA := strings.TrimSpace(matrixGit(t, wsDir, "rev-parse", "HEAD"))
	stdin := fmt.Sprintf("refs/heads/chore/ws %s refs/heads/chore/ws 0000000000000000000000000000000000000000\n", headSHA)
	cmd := exec.Command(binary, "changes", "prepush", "--root", wsDir)
	cmd.Dir = wsDir
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + filepath.Join(e.tmp, "home"),
		"AI_SPECS_HOME=" + e.home,
		"WORKTREE_FLOW_PRE_PUSH_RUNNING=1",
		"AI_SPECS_NO_NETWORK=1",
	}
	_ = cmd.Run()

	// Also run tracker-card-gate apply-start on the workstream.
	applyPayload, _ := json.Marshal(map[string]any{
		"tool_name":  "Write",
		"tool_input": map[string]any{"file_path": filepath.Join(wsDir, "notes.md")},
	})
	_ = e.runCLI(wsDir, []string{"tracker-card-gate", "--hook", "--project-root", wsDir}, string(applyPayload))

	st := readMatrixState(t, e.repo)
	if len(st.Worktree.Items) != 0 || len(st.Tracker.Items) != 0 {
		t.Fatalf("workstream opened ledger row(s): wt=%d tr=%d", len(st.Worktree.Items), len(st.Tracker.Items))
	}
}

func matrixMergeIntoOrigin(t *testing.T, bare, baseClone, branch, strategy string) string {
	t.Helper()
	matrixGit(t, baseClone, "fetch", "-q", "origin")
	matrixGit(t, baseClone, "checkout", "-q", "development")
	matrixGit(t, baseClone, "reset", "-q", "--hard", "origin/development")
	switch strategy {
	case "merge-commit":
		matrixGit(t, baseClone, "merge", "-q", "--no-ff", "-m", "merge "+branch, "origin/"+branch)
	case "fast-forward":
		matrixGit(t, baseClone, "merge", "-q", "--ff-only", "origin/"+branch)
	case "rebase":
		matrixGit(t, baseClone, "checkout", "-q", "-B", "tmp-rebase", "origin/"+branch)
		matrixGit(t, baseClone, "rebase", "-q", "development")
		matrixGit(t, baseClone, "checkout", "-q", "development")
		matrixGit(t, baseClone, "merge", "-q", "--ff-only", "tmp-rebase")
		matrixGit(t, baseClone, "branch", "-D", "tmp-rebase")
	case "squash":
		matrixGit(t, baseClone, "merge", "-q", "--squash", "origin/"+branch)
		matrixGit(t, baseClone, "commit", "-q", "-m", "squash "+branch)
	default:
		t.Fatalf("unknown strategy %q", strategy)
	}
	matrixGit(t, baseClone, "push", "-q", "origin", "development")
	return strings.TrimSpace(matrixGit(t, bare, "rev-parse", "refs/heads/development"))
}

type matrixState struct {
	Worktree struct {
		Items []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"items"`
		Targets []struct {
			Branch string `json:"branch"`
			Closed string `json:"closed"`
		} `json:"targets"`
	} `json:"worktree"`
	Tracker struct {
		Items []struct {
			ID              string `json:"id"`
			ItemID          string `json:"item_id"`
			TrackerProvider string `json:"tracker_provider"`
			NativeType      string `json:"native_type"`
			State           string `json:"state"`
		} `json:"items"`
	} `json:"tracker"`
	Delivery struct {
		Items []struct {
			Branch          string `json:"branch"`
			PRURL           string `json:"pr_url"`
			ApprovedHeadSHA string `json:"approved_head_sha"`
			MergedSHA       string `json:"merged_sha"`
			TrackerItemID   string `json:"tracker_item_id"`
		} `json:"items"`
	} `json:"delivery"`
}

func readMatrixState(t *testing.T, repo string) matrixState {
	t.Helper()
	var st matrixState
	raw, err := os.ReadFile(filepath.Join(repo, ".git", "ai-specs", "ledger", "state.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return st
		}
		t.Fatalf("read state.json: %v", err)
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatalf("decode state.json: %v", err)
	}
	return st
}

func matrixGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmdArgs := append([]string{"-c", "core.hooksPath=/dev/null", "-C", dir}, args...)
	cmd := exec.Command("git", cmdArgs...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "AI_SPECS_NO_NETWORK=1")
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %v in %s failed: %v\nstdout=%s\nstderr=%s", args, dir, err, out.String(), errBuf.String())
	}
	return out.String()
}
