package sync

// Subrepo artifact scaffold (artifact-scope-subrepo S6): with
// [project].artifact_scope = "subrepo" every subrepo target carries its own usable
// odd/ tree. The scaffold creates the empty structure only: the superproject's
// canonical specs are never copied, because a repository's canonical specs live in
// that repository.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"ai-specs.dev/ai-specs/internal/planbuild"
)

// oddScaffoldDirs are the ODD trees a subrepo needs to own its artifacts.
var oddScaffoldDirs = []string{"specs", "tasks", "changes"}

// artifactScopeIsSubrepo reports whether the manifest at tomlPath declares the
// subrepo artifact policy. An absent, unreadable or unknown value declares none.
func artifactScopeIsSubrepo(tomlPath string) bool {
	return planbuild.ResolveScope(filepath.Dir(tomlPath)).SubrepoScope()
}

// ensureOddScaffold creates the odd/ tree of one subrepo target. Existing content is
// left byte-identical and nothing is copied into it.
func ensureOddScaffold(targetPath string, out, errW io.Writer) int {
	for _, dir := range oddScaffoldDirs {
		path := filepath.Join(targetPath, "odd", filepath.FromSlash(dir))
		if err := projectWriteGuard(targetPath, path, true); err != nil {
			fmt.Fprintf(errW, "    ✗ %s\n", err)
			return 1
		}
		if err := os.MkdirAll(path, 0o755); err != nil {
			fmt.Fprintf(errW, "    ✗ %s\n", err)
			return 1
		}
	}
	fmt.Fprintf(out, "    ✓ odd/\n")
	return 0
}
