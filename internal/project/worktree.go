package project

import (
	"slices"

	"ai-specs.dev/ai-specs/internal/planledger"
)

// WorktreeFacts is what a reader needs to know about one worktree before it asks for
// anything: whether product work diverges from the base, and whether somebody already
// declared that this worktree is not a change.
type WorktreeFacts struct {
	// Branch is the checked-out branch, "" when HEAD is detached.
	Branch string
	// Base is the ref the diff is read against, "" when no ref resolves. Unborn
	// reports a branch with no commit at all: there is nothing to compare against.
	Base   string
	Unborn bool
	// Scope is the project's product predicate.
	Scope ProductScope
	// Divergence lists the product paths that differ from Base, committed or not,
	// sorted. DiffKnown and UntrackedKnown report whether git answered each half: an
	// unanswered listing is not an empty one.
	Divergence     []string
	DiffKnown      bool
	UntrackedKnown bool
	// Declared reports a standing workstream declaration in the ledger, and
	// DeclaredReason its reason. An unreadable ledger declares nothing.
	Declared       bool
	DeclaredReason string
}

// WorktreeFactsFor collects the facts of one worktree. base is the ref to compare
// against when the caller knows the worktree's integration target; empty means the
// project's own base.
func WorktreeFactsFor(root, base string) WorktreeFacts {
	if base == "" {
		base = BaseRef(root)
	}
	facts := WorktreeFacts{
		Branch: Branch(root),
		Base:   base,
		Unborn: !RefExists(root, "HEAD"),
		Scope:  LoadProductScope(root),
	}
	var changed []string
	if base != "" {
		changed, facts.DiffKnown = ChangedPaths(root, base)
	}
	untracked, ok := UntrackedPaths(root)
	facts.UntrackedKnown = ok
	for _, path := range append(changed, untracked...) {
		if facts.Scope.Path(path) {
			facts.Divergence = append(facts.Divergence, path)
		}
	}
	slices.Sort(facts.Divergence)
	facts.Divergence = slices.Compact(facts.Divergence)
	if declared, reason, err := planledger.Workstream(root); err == nil {
		facts.Declared, facts.DeclaredReason = declared, reason
	}
	return facts
}

// Workstream reports that this worktree is not a change: no product path diverges, or
// somebody declared so. It is conservative: a detached HEAD or a question git could not
// answer is never read as "no work here".
func (f WorktreeFacts) Workstream() bool {
	if f.Branch == "" {
		return false
	}
	if f.Declared {
		return true
	}
	return f.DiffKnown && f.UntrackedKnown && len(f.Divergence) == 0
}
