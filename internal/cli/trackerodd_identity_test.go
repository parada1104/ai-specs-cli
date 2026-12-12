package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestChangesTrackerLinkPreservesExistingBranchIdentity(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	gitTest(t, repo, "checkout", "-q", "-b", "feat/existing")
	if err := os.MkdirAll(filepath.Join(repo, "odd", "tasks"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "odd", "tasks", "existing.md"), []byte("# plan\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "cmd", "app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "cmd", "app", "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "planned product work")
	seedOpenRowsForBranches(t, common, "feat/existing")
	code, out, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--link", "card-1")
	store := trackerLoadStore(t, common)
	if code != 0 || len(store.Items) != 1 || store.Items[0].Identity.Change != "" || store.Items[0].ItemID != "card-1" {
		t.Fatalf("link = (%d, %q, %q), items=%+v; expected original branch row", code, out, stderr, store.Items)
	}
}

func TestChangesTrackerLinkRecordsUnambiguousOddSlug(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	gitTest(t, repo, "checkout", "-q", "-b", "feat/odd-linked")
	if err := os.MkdirAll(filepath.Join(repo, "odd", "tasks"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "odd", "tasks", "odd-linked.md"), []byte("# plan\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "cmd", "app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "cmd", "app", "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "planned product work")
	code, out, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--link", "card-1")
	if code != 0 {
		t.Fatalf("link = (%d, %q, %q)", code, out, stderr)
	}
	store := trackerLoadStore(t, common)
	if len(store.Items) != 1 || store.Items[0].Identity.Change != "odd-linked" {
		t.Fatalf("items = %+v, want linked ODD identity; stdout=%q stderr=%q", store.Items, out, stderr)
	}
}
