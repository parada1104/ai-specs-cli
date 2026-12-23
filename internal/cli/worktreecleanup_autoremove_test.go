package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/projectcache"
)

// auto_remove_merged reaches the verb through the sync snapshot only.
func TestWorktreeCleanupHonoursSnapshotAutoRemoveMerged(t *testing.T) {
	const disabled = "worktree-cleanup: auto_remove_merged = false; nothing was removed.\n"
	const unrecorded = "worktree-cleanup: the last ai-specs sync did not record auto_remove_merged; " +
		"nothing was removed. Run `ai-specs sync` in that project first.\n"
	for _, tc := range []struct {
		name, key, want string
		args            []string
	}{
		{"false", "auto_remove_merged = false\n", disabled, nil},
		{"false dry run", "auto_remove_merged = false\n", disabled, []string{"--dry-run"}},
		{"not recorded", "", unrecorded, nil},
		{"not recorded from the hook", "", unrecorded, []string{"--if-integration"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := cleanupRepo(t)
			home := t.TempDir()
			path, err := projectcache.WriteRuntimeSnapshot(project, home, projectcache.RuntimeSnapshot{
				RepoTopology: "standalone", WorktreesDir: ".worktrees", IntegrationBranch: "main", Protected: "main",
			})
			if err != nil {
				t.Fatal(err)
			}
			body, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			writeCleanupFile(t, path, strings.Replace(string(body), "[worktree_gate]\n", "[worktree_gate]\n"+tc.key, 1))

			code, stdout, stderr := runWorktreeCleanupVerb(t, home, project, tc.args...)
			if code != 0 || stdout != "" || stderr != tc.want {
				t.Fatalf("exit=%d stdout=%q stderr=%q, want exit 0 and %q", code, stdout, stderr, tc.want)
			}
			if _, err := os.Stat(filepath.Join(project, ".worktrees", "feat-merged")); err != nil {
				t.Fatalf("worktree removed: %v", err)
			}
			if gitOutput(t, project, "branch", "--list", "feat-merged") == "" {
				t.Fatal("branch removed")
			}
		})
	}
}
