package runner

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-specs.dev/worktree-gate/ledger"
)

// S8: the delivery record is the provider-neutral merge evidence cleanup reads when no
// provider CLI can answer. A branch is proven merged only when its record's merged_sha
// is in the resolved base and its approved_head_sha is the branch tip being removed.

// seedDeliveryRecord writes a delivery record into the repository's ledger file using the
// on-disk JSON shape, so the cleanup under test reads the contract and not a helper.
func seedDeliveryRecord(t *testing.T, root, branch, approved, merged string) {
	t.Helper()
	common := cleanupGitTest(t, root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	path := ledger.StorePath(common)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{
		"v": 2,
		"delivery": map[string]any{"items": []map[string]string{{
			"branch": branch, "pr_url": "", "provider": "", "base_branch": "main",
			"approved_head_sha": approved, "merged_sha": merged, "updated_at": "2026-05-01T12:00:00Z",
		}}},
	}
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

// deliveryDryRun grades the candidates without touching anything, with gh unreachable so
// only the local and delivery evidence can prove a merge.
func deliveryDryRun(t *testing.T, root string) string {
	t.Helper()
	hideGhFromPath(t)
	return dryRunCleanupOutput(t, root)
}

// TestCleanupRemovesSquashMergeProvenByDeliveryRecord is the S8 acceptance case: a
// squash-merged branch on a host with no provider evidence is removed when the delivery
// record names the approved tip and a merge commit in base.
func TestCleanupRemovesSquashMergeProvenByDeliveryRecord(t *testing.T) {
	root, branchTip, mergeCommit := squashMergeFixture(t)
	seedDeliveryRecord(t, root, "feat-squash-pr", branchTip, mergeCommit)

	if out := deliveryDryRun(t, root); !strings.Contains(out, "would remove feat-squash-pr") {
		t.Fatalf("a branch proven by its delivery record was not removable: %q", out)
	}

	wt := filepath.Join(root, ".worktrees", "feat-squash-pr")
	hideGhFromPath(t)
	var stdout, stderr bytes.Buffer
	cfg := newCleanupConfig(root, ".worktrees", "main", "main", "standalone", false, nil)
	if code := runCleanup(root, cfg, &stdout, &stderr); code != 0 {
		t.Fatalf("cleanup exit=%d stderr=%q", code, stderr.String())
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatalf("the delivery-proven worktree was preserved: %v; stdout=%q", err, stdout.String())
	}
	if !strings.Contains(stdout.String(), "removed feat-squash-pr") {
		t.Fatalf("stdout = %q, want the removal line", stdout.String())
	}
}

// TestCleanupNamesTheBitbucketWayOutOnce: two kept branches with one cause print one
// hint, and recording the merge as the hint says removes the branch.
func TestCleanupNamesTheBitbucketWayOutOnce(t *testing.T) {
	root, tip, merge := squashMergeFixture(t)
	if cleanupGitTest(t, root, "remote") == "" {
		cleanupGitTest(t, root, "remote", "add", "origin", "https://bitbucket.org/acme/repo.git")
	}
	cleanupGitTest(t, root, "branch", "feat-open", tip)
	commitCleanupFile(t, filepath.Join(root, ".worktrees", "feat-squash-pr"), "more.txt", "more\n", "not merged yet")
	cleanupGitTest(t, root, "update-ref", "refs/heads/feat-open", "feat-squash-pr")
	tip = cleanupGitTest(t, root, "rev-parse", "feat-squash-pr")

	loc := ledger.LedgerAt(cleanupGitTest(t, root, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	record := func(branch string, update ledger.DeliveryUpdate) {
		t.Helper()
		if _, err := ledger.RecordDelivery(loc, branch, update, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	for _, branch := range []string{"feat-squash-pr", "feat-open"} {
		record(branch, ledger.DeliveryUpdate{Provider: "bitbucket", ApprovedHeadSHA: tip})
	}
	out := deliveryDryRun(t, root)
	if n := strings.Count(out, "Bitbucket has no CLI"); n != 1 || !strings.Contains(out, "ai-specs delivery record --root .") {
		t.Fatalf("hint printed %d times: %q", n, out)
	}

	record("feat-squash-pr", ledger.DeliveryUpdate{MergedSHA: merge})
	if out := deliveryDryRun(t, root); !strings.Contains(out, "would remove feat-squash-pr") {
		t.Fatalf("recorded merge did not free the branch: %q", out)
	}
}

// TestCleanupPreservesDeliveryProofWhenItDoesNotMatch pins the fail-closed side: each
// case keeps the candidate, because the record does not prove this exact tip merged.
func TestCleanupPreservesDeliveryProofWhenItDoesNotMatch(t *testing.T) {
	for _, tc := range []struct {
		name string
		// seed writes the record (or nothing) given the fixture's tip and merge commit.
		seed func(t *testing.T, root, tip, merge string)
		// mutate runs after the seed, before grading.
		mutate func(t *testing.T, root, wt string)
	}{
		{
			name: "tip moved after approval",
			seed: func(t *testing.T, root, tip, merge string) { seedDeliveryRecord(t, root, "feat-squash-pr", tip, merge) },
			mutate: func(t *testing.T, root, wt string) {
				commitCleanupFile(t, wt, "after-approval.txt", "new work\n", "commit after approval")
			},
		},
		{
			name: "merged_sha not in base",
			seed: func(t *testing.T, root, tip, merge string) { seedDeliveryRecord(t, root, "feat-squash-pr", tip, tip) },
		},
		{
			name: "merged_sha missing",
			seed: func(t *testing.T, root, tip, merge string) { seedDeliveryRecord(t, root, "feat-squash-pr", tip, "") },
		},
		{
			name: "approved_head_sha missing",
			seed: func(t *testing.T, root, tip, merge string) { seedDeliveryRecord(t, root, "feat-squash-pr", "", merge) },
		},
		{
			name: "no delivery record",
			seed: func(t *testing.T, root, tip, merge string) {},
		},
		{
			name: "record for another branch",
			seed: func(t *testing.T, root, tip, merge string) { seedDeliveryRecord(t, root, "feat-other", tip, merge) },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, _, _ := squashMergeFixture(t)
			tip := cleanupGitTest(t, filepath.Join(root, ".worktrees", "feat-squash-pr"), "rev-parse", "HEAD")
			merge := cleanupGitTest(t, root, "rev-parse", "HEAD~1")
			tc.seed(t, root, tip, merge)
			if tc.mutate != nil {
				tc.mutate(t, root, filepath.Join(root, ".worktrees", "feat-squash-pr"))
			}
			out := deliveryDryRun(t, root)
			if !strings.Contains(out, "skipped feat-squash-pr (unmerged)") {
				t.Fatalf("the delivery record preserved nothing it should: %q", out)
			}
		})
	}
}

// TestCleanupKeepsAReusedBranchUntilItsOwnMergeIsRecorded pins Checo R1-1: after the
// first squash merge (tip A, merge M) the branch is reused and gets tip B. Recording B's
// approval clears M, so cleanup keeps the branch at B until B's own merge is recorded.
func TestCleanupKeepsAReusedBranchUntilItsOwnMergeIsRecorded(t *testing.T) {
	root, tipA, mergeA := squashMergeFixture(t)
	loc := ledger.LedgerAt(cleanupGitTest(t, root, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	record := func(update ledger.DeliveryUpdate) {
		t.Helper()
		if _, err := ledger.RecordDelivery(loc, "feat-squash-pr", update, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	record(ledger.DeliveryUpdate{PRURL: "https://h/pr/1", ApprovedHeadSHA: tipA})
	record(ledger.DeliveryUpdate{MergedSHA: mergeA})

	wt := filepath.Join(root, ".worktrees", "feat-squash-pr")
	commitCleanupFile(t, wt, "reuse.txt", "second round\n", "reuse the branch")
	tipB := cleanupGitTest(t, wt, "rev-parse", "HEAD")
	record(ledger.DeliveryUpdate{PRURL: "https://h/pr/2", ApprovedHeadSHA: tipB})

	if out := deliveryDryRun(t, root); !strings.Contains(out, "skipped feat-squash-pr (unmerged)") {
		t.Fatalf("the reused branch at tip B was removable on the first merge's evidence: %q", out)
	}

	commitCleanupFile(t, root, "reuse.txt", "second round\n", "squash merge feat-squash-pr again")
	record(ledger.DeliveryUpdate{MergedSHA: cleanupGitTest(t, root, "rev-parse", "HEAD")})
	if out := deliveryDryRun(t, root); !strings.Contains(out, "would remove feat-squash-pr") {
		t.Fatalf("the branch was not removable after its own merge was recorded: %q", out)
	}
}
