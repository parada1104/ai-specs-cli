package runner

import (
	"os"
	"path/filepath"
	"testing"

	"ai-specs.dev/worktree-gate/ledger"
)

// ledger-unbound S8 (L7): the declared integration branch owes the tracker ledger
// nothing, so the gate never asks for an item there and doctor never warns.

func declareIntegrationBranch(t *testing.T, dir, branch string) {
	t.Helper()
	manifest := "[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\nintegration_branch = \"" + branch + "\"\n"
	if err := os.MkdirAll(filepath.Join(dir, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ai-specs", "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLedgerIntegrationBranchOwesNothingAtEveryCheckpoint(t *testing.T) {
	for _, withRow := range []bool{false, true} {
		for _, mode := range []string{"always", "ask", "warn"} {
			for _, checkpoint := range ledger.Checkpoints {
				dir, common, branch := ledgerRepo(t)
				writeLedgerWitness(t, common, "bound", "trello-mcp-workflow")
				declareIntegrationBranch(t, dir, branch)
				if withRow {
					// An unlinked row on the branch is simply not owed either.
					saveLedgerStore(t, common, branch, "", nil)
				}
				storePath := ledger.StorePath(common)
				before, beforeErr := os.ReadFile(storePath)

				code, stdout, stderr := runCLI(t, "--ledger", "--checkpoint", checkpoint, "--ledger-mode", mode,
					"--project-root", dir)
				label := checkpoint + "/" + mode
				if code != 0 || stderr != "" {
					t.Fatalf("%s row=%v: exit %d stderr %q, want 0 and silent", label, withRow, code, stderr)
				}
				out := decodeLedgerOut(t, stdout)
				if out["decision"] != "allow" || out["reason"] != "integration-branch" || out["prompt"] != nil || out["conflict"] != nil {
					t.Fatalf("%s row=%v: verdict = %s, want allow/integration-branch with no prompt or conflict", label, withRow, stdout)
				}
				doctor := out["doctor"].(map[string]any)
				if doctor["severity"] != "OK" || doctor["message"] != nil && doctor["message"] != "" {
					t.Fatalf("%s row=%v: doctor = %v, want OK", label, withRow, doctor)
				}
				after, afterErr := os.ReadFile(storePath)
				if (beforeErr == nil) != (afterErr == nil) || string(before) != string(after) {
					t.Fatalf("%s row=%v: the grade changed the ledger store", label, withRow)
				}
			}
		}
	}
}

// Preservation: any other branch of the same repository, and a repository that
// declares no integration branch, still owe an item.
func TestLedgerNonIntegrationBranchStillNeedsAnItem(t *testing.T) {
	t.Run("feature branch beside a declared integration branch", func(t *testing.T) {
		dir, common, branch := ledgerRepo(t)
		writeLedgerWitness(t, common, "bound", "trello-mcp-workflow")
		declareIntegrationBranch(t, dir, branch)
		ledgerGit(t, dir, "checkout", "-q", "-b", "feat/x")

		code, stdout, _ := runCLI(t, "--ledger", "--checkpoint", "work-start", "--ledger-mode", "always", "--project-root", dir)
		out := decodeLedgerOut(t, stdout)
		if code != 2 || out["decision"] != "block" || out["reason"] != "needs-item" {
			t.Fatalf("feature branch = exit %d %s, want block/needs-item", code, stdout)
		}
		code, stdout, _ = runCLI(t, "--ledger", "--checkpoint", "work-start", "--ledger-mode", "warn", "--project-root", dir)
		out = decodeLedgerOut(t, stdout)
		doctor := out["doctor"].(map[string]any)
		if code != 0 || out["reason"] != "needs-item" || doctor["severity"] != "WARN" ||
			doctor["message"] != "no provider item linked; create or bind one to satisfy tracker tracking" {
			t.Fatalf("feature branch warn = exit %d %s, want allow/needs-item with the WARN finding", code, stdout)
		}
	})
	t.Run("no declared integration branch", func(t *testing.T) {
		dir, common, _ := ledgerRepo(t)
		writeLedgerWitness(t, common, "bound", "trello-mcp-workflow")

		code, stdout, _ := runCLI(t, "--ledger", "--checkpoint", "work-start", "--ledger-mode", "always", "--project-root", dir)
		out := decodeLedgerOut(t, stdout)
		if code != 2 || out["reason"] != "needs-item" {
			t.Fatalf("undeclared = exit %d %s, want block/needs-item", code, stdout)
		}
	})
}
