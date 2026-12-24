package project

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestWorktreeFactsListProductDivergence(t *testing.T) {
	root := branchRepo(t, nil)
	if facts := WorktreeFactsFor(root, ""); !facts.Workstream() || facts.Base != "main" {
		t.Fatalf("facts = %+v, want a workstream compared against main", facts)
	}
	// Planning notes and agent configuration are not product work.
	writeFile(t, root, "odd/tasks/thing.md", "# plan\n")
	writeFile(t, root, ".claude/settings.json", "{}\n")
	if facts := WorktreeFactsFor(root, ""); !facts.Workstream() {
		t.Fatalf("facts = %+v, want a workstream: no product path changed", facts)
	}
	commitFile(t, root, "src/committed.go")
	writeFile(t, root, "src/untracked.go", "package src\n")
	facts := WorktreeFactsFor(root, "")
	if want := []string{"src/committed.go", "src/untracked.go"}; !slices.Equal(facts.Divergence, want) {
		t.Fatalf("Divergence = %q, want %q", facts.Divergence, want)
	}
	if facts.Workstream() {
		t.Fatalf("facts = %+v, want a change", facts)
	}
}

func TestWorktreeFactsCompareAgainstTheGivenBase(t *testing.T) {
	root := branchRepo(t, nil)
	commitFile(t, root, "src/epic.go")
	gitRun(t, root, "branch", "epic")
	commitFile(t, root, "src/own.go")
	if facts := WorktreeFactsFor(root, "epic"); !slices.Equal(facts.Divergence, []string{"src/own.go"}) {
		t.Fatalf("Divergence = %q, want only the work after epic", facts.Divergence)
	}
}

// Nothing writes a declaration any more, but the ones already recorded keep their
// meaning until their `workstream-end`.
func TestWorktreeFactsHonourARecordedWorkstream(t *testing.T) {
	root := branchRepo(t, nil)
	commitFile(t, root, "src/app.go")
	declared := `{"event":"workstream","at":"2026-01-01T00:00:00Z","reason":"audit"}` + "\n"
	writeFile(t, root, ".ai-specs/plan-ledger.jsonl", declared)
	facts := WorktreeFactsFor(root, "")
	if !facts.Workstream() || !facts.Declared || facts.DeclaredReason != "audit" {
		t.Fatalf("facts = %+v, want the declared workstream", facts)
	}
	writeFile(t, root, ".ai-specs/plan-ledger.jsonl",
		declared+`{"event":"workstream-end","at":"2026-01-01T00:05:00Z"}`+"\n")
	if facts := WorktreeFactsFor(root, ""); facts.Workstream() || facts.Declared {
		t.Fatalf("facts = %+v, want the ended declaration ignored", facts)
	}
}

func TestWorktreeFactsReadACorruptLedgerAsNoDeclaration(t *testing.T) {
	root := branchRepo(t, nil)
	commitFile(t, root, "src/app.go")
	writeFile(t, root, filepath.Join(".git", "ai-specs", "ledger", "state.json"), "{ corrupt")
	if facts := WorktreeFactsFor(root, ""); facts.Declared || facts.Workstream() {
		t.Fatalf("facts = %+v, want a change", facts)
	}
}

// What git did not answer is never read as "no work here".
func TestWorkstreamNeedsEveryAnswer(t *testing.T) {
	for name, facts := range map[string]WorktreeFacts{
		"detached":            {DiffKnown: true, UntrackedKnown: true},
		"no diff answer":      {Branch: "feat/x", UntrackedKnown: true},
		"no untracked answer": {Branch: "feat/x", DiffKnown: true},
	} {
		if facts.Workstream() {
			t.Errorf("%s: %+v reads as a workstream", name, facts)
		}
	}
	if facts := (WorktreeFacts{Branch: "feat/x", DiffKnown: true, UntrackedKnown: true}); !facts.Workstream() {
		t.Errorf("%+v, want a workstream", facts)
	}
}
