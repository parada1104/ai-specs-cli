// Ported from tests/test_change_paths.py (batch 14, T5).
//
// The nine resolver cases pin the Python helper tests/_change_paths.py, not a product
// behavior, and are deleted: internal/tracker/ledger_test.go TestChangeDirResolutionOrder
// pins the production resolver (active, newest dated archive, legacy archive, active-shaped
// fallback). The three guard cases port as the absolute-path guard below.
package blackbox

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

const changePathsSlug = "bitbucket-bb-cli-alignment"

var changePathsAbsolute = regexp.MustCompile(`(?m)(/Users/|/home/|/opt/homebrew/)`)

// checkApplyProgress is the guard: an apply-progress artifact must not embed host paths.
func checkApplyProgress(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("missing %s: %w", path, err)
	}
	if changePathsAbsolute.Match(data) {
		return fmt.Errorf("apply-progress.md must not embed absolute host or Homebrew paths")
	}
	return nil
}

func writeApplyProgress(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(TempDir(t), "openspec", "changes", "archive", "2026-09-07-"+changePathsSlug, "apply-progress.md")
	WriteFile(t, path, content)
	return path
}

func TestChangePathsPortGuardRejectsAbsolutePathsInAnArtifact(t *testing.T) {
	path := writeApplyProgress(t, "worktree: /Users/someone/dev\n")
	if err := checkApplyProgress(path); err == nil {
		t.Fatal("the guard accepted an artifact embedding /Users/")
	}
	for _, dirty := range []string{"a: /home/x\n", "b: /opt/homebrew/bin\n"} {
		if err := checkApplyProgress(writeApplyProgress(t, dirty)); err == nil {
			t.Fatalf("the guard accepted %q", dirty)
		}
	}
}

func TestChangePathsPortGuardAcceptsACleanArtifact(t *testing.T) {
	path := writeApplyProgress(t, "worktree: .worktrees/bitbucket-golden-archive-aware\n")
	if err := checkApplyProgress(path); err != nil {
		t.Fatalf("clean artifact rejected: %v", err)
	}
}

// The target is found wherever the change lives (active or archived), so restoring the
// folder does not redden the suite.
func TestChangePathsPortRealBitbucketArtifactResolvesAndIsClean(t *testing.T) {
	changes := filepath.Join(repoRoot, "openspec", "changes")
	candidates := []string{filepath.Join(changes, changePathsSlug, "apply-progress.md")}
	archived, err := filepath.Glob(filepath.Join(changes, "archive", "*"+changePathsSlug, "apply-progress.md"))
	if err != nil {
		t.Fatal(err)
	}
	candidates = append(candidates, archived...)
	for _, path := range candidates {
		if _, err := os.Stat(path); err == nil {
			if err := checkApplyProgress(path); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("missing apply-progress.md for %s under %s", changePathsSlug, changes)
}
