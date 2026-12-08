package shared

import (
	"fmt"
	"os"
	"path/filepath"
)

// An ai-specs project built inside another project's work tree, with no repository
// of its own, resolves every git question to the enclosing repository. Writing its
// witness, hooks or ledger there overwrites the enclosing project's state (the
// tracker-ledger outage: a parity fixture rewrote the real witness as `unbound`).

func hasManifest(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "ai-specs", "ai-specs.toml"))
	return err == nil && info.Mode().IsRegular()
}

// EnclosingProject returns the work-tree top of another ai-specs project that git
// resolves projectRoot to, or "" when projectRoot owns its repository, has no
// manifest of its own (a plain subdirectory), or is outside a repository.
func EnclosingProject(projectRoot string) string {
	if !hasManifest(projectRoot) {
		return ""
	}
	top := gitFact(projectRoot, "rev-parse", "--show-toplevel")
	if top == "" {
		return ""
	}
	top, root := RealPath(top), RealPath(projectRoot)
	if top == root || !hasManifest(top) {
		return ""
	}
	return top
}

// EnclosingReason is the sentence every refusal and warning about an enclosed
// project shares.
func EnclosingReason(projectRoot, top string) string {
	return fmt.Sprintf("%s is an ai-specs project without its own git repository, and git resolves it to "+
		"the enclosing project %s; run `git init` in %s or move it outside %s", projectRoot, top, projectRoot, top)
}

// EnclosingLedgerRefusal is the refusal a ledger write entry point prints before
// writing, "" when projectRoot may write its ledger.
func EnclosingLedgerRefusal(verb, projectRoot string) string {
	top := EnclosingProject(projectRoot)
	if top == "" {
		return ""
	}
	return fmt.Sprintf("%s: refusing to write the ledger: %s", verb, EnclosingReason(projectRoot, top))
}
