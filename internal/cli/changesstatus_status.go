package cli

// Sibling change name reporting (artifact-scope-subrepo S8): the same change name held
// by another subrepo of the superproject is reported, never graded. It adds a note and
// a JSON field and touches no exit code, blocker or artifact.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/planbuild"
)

// statusSibling is one sibling subrepo holding the change, and what it holds.
type statusSibling struct {
	Repo  string   `json:"repo"`
	Holds []string `json:"holds"`
}

// statusSiblings lists the declared subrepos, other than the one the command runs in,
// that carry odd/tasks/<change>.md or odd/changes/<change>/.
func statusSiblings(root, change string) []statusSibling {
	if change == "" {
		return nil
	}
	scope := planbuild.ResolveScope(root)
	// A linked worktree of a subrepo shares that subrepo's Git common dir, so the
	// declared checkout of the session's own repository is never a sibling.
	sessionCommon := planbuild.CommonDir(scope.RepoRoot)
	var siblings []statusSibling
	for _, rel := range planbuild.DeclaredSubrepos(scope.ManifestRoot) {
		dir := filepath.Join(scope.ManifestRoot, filepath.FromSlash(rel))
		if statusSamePath(dir, scope.RepoRoot) {
			continue
		}
		if common := planbuild.CommonDir(dir); sessionCommon != "" && common != "" && statusSamePath(common, sessionCommon) {
			continue
		}
		var holds []string
		if info, err := os.Stat(filepath.Join(dir, "odd", "tasks", change+".md")); err == nil && !info.IsDir() {
			holds = append(holds, "odd/tasks/"+change+".md")
		}
		if info, err := os.Stat(filepath.Join(dir, "odd", "changes", change)); err == nil && info.IsDir() {
			holds = append(holds, "odd/changes/"+change+"/")
		}
		if len(holds) > 0 {
			siblings = append(siblings, statusSibling{Repo: rel, Holds: holds})
		}
	}
	return siblings
}

// statusSiblingNote is the one line naming a sibling and what it holds.
func statusSiblingNote(change string, sibling statusSibling) string {
	return fmt.Sprintf("change %s also exists in sibling subrepo %s (%s); coordinate by name, nothing blocks",
		change, sibling.Repo, strings.Join(sibling.Holds, ", "))
}

// statusSamePath compares two paths after resolving symlinks, so a temporary directory
// reached through /var and /private/var still matches.
func statusSamePath(left, right string) bool {
	resolve := func(path string) string {
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			return resolved
		}
		return filepath.Clean(path)
	}
	return resolve(left) == resolve(right)
}
