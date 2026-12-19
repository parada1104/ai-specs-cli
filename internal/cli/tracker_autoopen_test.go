package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/worktree-gate/ledger"
)

func configureAutoOpenIntegration(t *testing.T, repo string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(repo, "ai-specs"), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := "[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\nintegration_branch = \"main\"\n"
	if err := os.WriteFile(filepath.Join(repo, "ai-specs", "ai-specs.toml"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestTrackerHookAutomaticallyOpensOneLocalRow(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	configureAutoOpenIntegration(t, repo)
	gitTest(t, repo, "checkout", "-qb", "feat/auto")
	if err := os.MkdirAll(filepath.Join(repo, "cmd", "app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "cmd", "app", "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "product work")
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "warn")
	before := readLedgerBytes(t, common)
	input := `{"tool_name":"Bash","cwd":"` + repo + `","tool_input":{"command":"gh pr create --fill"}}`
	code, out, errout := runTrackerGate(t, home, repo, repo, input)
	store := trackerLoadStore(t, common)
	if code != 0 || out != "" || !strings.Contains(errout, "needs-item") || len(store.Items) != 0 || !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatalf("hook=(%d,%q,%q) items=%+v; want zero auto-opened rows and a needs-item advisory", code, out, errout, store.Items)
	}
	code, out, _ = runTrackerGate(t, home, repo, repo, input)
	if code != 0 || out != "" || !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatal("repeated hook must not write the ledger")
	}
}

func TestTrackerAutoOpenPreservesPredecessorWarning(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	configureAutoOpenIntegration(t, repo)
	gitTest(t, repo, "add", "ai-specs/ai-specs.toml")
	gitTest(t, repo, "commit", "-qm", "configure integration")
	gitTest(t, repo, "checkout", "-qb", "feat/note")
	if err := os.MkdirAll(filepath.Join(repo, "cmd", "app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "cmd", "app", "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "product work")
	predecessor := writeTrackerLedgerPredecessor(t, common)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "warn")
	input := `{"tool_name":"Bash","cwd":"` + repo + `","tool_input":{"command":"gh pr create --fill"}}`
	code, out, errout := runTrackerGate(t, home, repo, repo, input)
	if code != 0 || out != "" || !strings.Contains(errout, predecessor) || !strings.Contains(errout, "needs-item") {
		t.Fatalf("hook=(%d,%q,%q), expected predecessor warning and advisory", code, out, errout)
	}
}

func TestTrackerAutoOpenPreservesLegacyCheckpointOptOut(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	configureAutoOpenIntegration(t, repo)
	gitTest(t, repo, "add", "ai-specs/ai-specs.toml")
	gitTest(t, repo, "commit", "-qm", "configure integration")
	gitTest(t, repo, "checkout", "-qb", "feat/legacy")
	if err := os.MkdirAll(filepath.Join(repo, "cmd", "app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "cmd", "app", "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "product work")
	coverageSeed(t, common, func(v *ledger.View) {
		v.Tracker.OptOuts = append(v.Tracker.OptOuts, ledger.ScopedOptOut{Key: ledger.IdentityKey(common, "feat/legacy", ""), Checkpoint: "apply-start", Choice: "continue", At: "2026-12-10T00:00:00Z"})
	})
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "warn")
	before := readLedgerBytes(t, common)
	input := `{"tool_name":"Bash","cwd":"` + repo + `","tool_input":{"command":"gh pr create --fill"}}`
	code, out, errout := runTrackerGate(t, home, repo, repo, input)
	if code != 0 || out != "" || !strings.Contains(errout, "needs-item") || !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatalf("PR hook must stay read-only and advisory: (%d,%q,%q)", code, out, errout)
	}
	code, out, errout = runChangesTrackerCLI(t, home, "tracker", "--root", repo, "--checkpoint", "apply-start")
	if code != 0 || errout != "" || !strings.Contains(out, "allow (opt-out)") {
		t.Fatalf("historical apply-start opt-out lost: (%d,%q,%q)", code, out, errout)
	}
}

func TestTrackerPRExplicitOtherHeadDoesNotOpenCurrentBranch(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	configureAutoOpenIntegration(t, repo)
	gitTest(t, repo, "add", "ai-specs/ai-specs.toml")
	gitTest(t, repo, "commit", "-qm", "configure integration")
	gitTest(t, repo, "checkout", "-qb", "feat/probe")
	if err := os.MkdirAll(filepath.Join(repo, "cmd", "app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "cmd", "app", "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "product work")
	gitTest(t, repo, "branch", "feat/other")
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "warn")
	before := readLedgerBytes(t, common)
	input := `{"tool_name":"Bash","cwd":"` + repo + `","tool_input":{"command":"gh pr create --head feat/other --fill"}}`
	code, out, _ := runTrackerGate(t, home, repo, repo, input)
	if code != 0 || out != "" || !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatal("a PR targeting another head must not write the current branch identity")
	}
}

func TestTrackerPRHeadFlagAttribution(t *testing.T) {
	for _, tc := range []struct {
		command string
	}{
		{"gh pr create -H feat/other --fill"},
		{"gh pr create --head feat/probe --head feat/other --fill"},
		{"gh pr create --head feat/other --head feat/probe --fill"},
		{"gh pr create --title '--head=feat/other'"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			repo, common, _ := verifierRepo(t)
			home := t.TempDir()
			writeTrackerSnapshot(t, repo, home, "warn")
			before := readLedgerBytes(t, common)
			input, err := json.Marshal(map[string]any{"tool_name": "Bash", "cwd": repo, "tool_input": map[string]string{"command": tc.command}})
			if err != nil {
				t.Fatal(err)
			}
			code, stdout, _ := runTrackerGate(t, home, repo, repo, string(input))
			changed := !bytes.Equal(before, readLedgerBytes(t, common))
			if code != 0 || stdout != "" || changed {
				t.Fatalf("hook=(%d,%q), ledger changed=%t, want false (decision e6970: no auto-open)", code, stdout, changed)
			}
		})
	}
}

func TestTrackerPrePushAutomaticallyOpensRow(t *testing.T) {
	bin, source := smokeSetup(t)
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	configureAutoOpenIntegration(t, repo)
	gitTest(t, repo, "add", "ai-specs/ai-specs.toml")
	gitTest(t, repo, "commit", "-qm", "configure integration")
	gitTest(t, repo, "checkout", "-qb", "feat/push-auto")
	if err := os.MkdirAll(filepath.Join(repo, "cmd", "app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "cmd", "app", "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "product work")
	remote := filepath.Join(t.TempDir(), "remote.git")
	gitTest(t, repo, "init", "--bare", "-q", remote)
	gitTest(t, repo, "remote", "add", "origin", remote)
	hook, err := os.ReadFile(filepath.Join(source, "catalog", "recipes", "worktree-flow", "templates", "pre-push.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "hooks", "pre-push"), hook, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("AI_SPECS_HOME", t.TempDir())
	t.Setenv("TRACKER_LEDGER_MODE", "warn")
	gitTest(t, repo, "push", "-q", "origin", "HEAD:refs/heads/feat/push-auto")
	store := trackerLoadStore(t, common)
	if len(store.Items) != 0 {
		t.Fatalf("items=%+v, want zero auto-opened rows after git push (decision e6970)", store.Items)
	}
}

func TestTrackerPrePushDoesNotOpenRowForDeletion(t *testing.T) {
	bin, source := smokeSetup(t)
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	configureAutoOpenIntegration(t, repo)
	gitTest(t, repo, "add", "ai-specs/ai-specs.toml")
	gitTest(t, repo, "commit", "-qm", "configure integration")
	gitTest(t, repo, "branch", "stale")
	gitTest(t, repo, "checkout", "-qb", "feat/delete-test")
	if err := os.MkdirAll(filepath.Join(repo, "cmd", "app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "cmd", "app", "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "product work")
	remote := filepath.Join(t.TempDir(), "remote.git")
	gitTest(t, repo, "init", "--bare", "-q", remote)
	gitTest(t, repo, "remote", "add", "origin", remote)
	gitTest(t, repo, "-c", "core.hooksPath=/dev/null", "push", "-q", "origin", "refs/heads/stale")
	hook, err := os.ReadFile(filepath.Join(source, "catalog", "recipes", "worktree-flow", "templates", "pre-push.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "hooks", "pre-push"), hook, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("AI_SPECS_HOME", t.TempDir())
	t.Setenv("TRACKER_LEDGER_MODE", "warn")
	before := readLedgerBytes(t, common)
	gitTest(t, repo, "push", "-q", "origin", ":refs/heads/stale")
	if !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatal("deleting a remote branch must not create a tracker row")
	}
}

func TestTrackerAutoOpenThenMergedCleanupClosesRow(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	configureAutoOpenIntegration(t, repo)
	gitTest(t, repo, "add", "ai-specs/ai-specs.toml")
	gitTest(t, repo, "commit", "-qm", "configure integration")
	wt := filepath.Join(repo, ".worktrees", "auto-flow")
	gitTest(t, repo, "worktree", "add", "-qb", "feat/auto-flow", wt)
	if err := os.MkdirAll(filepath.Join(wt, "cmd", "app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "cmd", "app", "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, wt, "add", "-A")
	gitTest(t, wt, "commit", "-qm", "product work")
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "warn")
	before := readLedgerBytes(t, common)
	input := `{"tool_name":"Bash","cwd":"` + wt + `","tool_input":{"command":"gh pr create --fill"}}`
	code, out, errout := runTrackerGate(t, home, repo, wt, input)
	if code != 0 || out != "" || !strings.Contains(errout, "needs-item") || !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatalf("PR event=(%d,%q,%q), expected read-only advisory without auto-open", code, out, errout)
	}
	code, out, errout = runChangesTrackerCLI(t, home, "tracker", "--root", wt, "--link", "ROB-50")
	if code != 0 || errout != "" || worktreeRowStatus(t, common, "feat/auto-flow") != ledger.StatusOpen {
		t.Fatalf("explicit link=(%d,%q,%q), expected open row", code, out, errout)
	}
	gitTest(t, repo, "merge", "-q", "--ff-only", "feat/auto-flow")
	t.Chdir(repo)
	code, out, errout = runWorktreeCleanupVerb(t, home, repo)
	if code != 0 || errout != "" || !strings.Contains(out, "closed ledger item for feat/auto-flow") || worktreeRowStatus(t, common, "feat/auto-flow") != ledger.StatusClosed {
		t.Fatalf("cleanup=(%d,%q,%q), expected merged row closed", code, out, errout)
	}
}

func TestTrackerHookDoesNotAutoOpenWithoutIntegrationIdentity(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	gitTest(t, repo, "checkout", "-qb", "feat/unknown-base")
	if err := os.MkdirAll(filepath.Join(repo, "cmd", "app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "cmd", "app", "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "product work")
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "warn")
	before := readLedgerBytes(t, common)
	input := `{"tool_name":"Bash","cwd":"` + repo + `","tool_input":{"command":"gh pr create --fill"}}`
	code, out, _ := runTrackerGate(t, home, repo, repo, input)
	if code != 0 || out != "" || !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatal("unknown integration branch must never create a row")
	}
}

func TestTrackerObservePRDoesNotWriteWithoutBindingOrWhenOff(t *testing.T) {
	for _, condition := range []string{"missing-witness", "off"} {
		t.Run(condition, func(t *testing.T) {
			repo, common, branch := trackerGateFixtureRepo(t)
			bindTrackerLedger(t, common, branch, false)
			configureAutoOpenIntegration(t, repo)
			gitTest(t, repo, "add", "ai-specs/ai-specs.toml")
			gitTest(t, repo, "commit", "-qm", "configure integration")
			gitTest(t, repo, "checkout", "-qb", "feat/observer")
			if err := os.MkdirAll(filepath.Join(repo, "cmd", "app"), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(repo, "cmd", "app", "main.go"), []byte("package main\n"), 0600); err != nil {
				t.Fatal(err)
			}
			gitTest(t, repo, "add", "-A")
			gitTest(t, repo, "commit", "-qm", "product work")
			if condition == "missing-witness" {
				if err := os.Remove(ledger.WitnessPath(common)); err != nil {
					t.Fatal(err)
				}
			} else {
				t.Setenv("TRACKER_LEDGER_MODE", "off")
			}
			before := readLedgerBytes(t, common)
			code, _, _ := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--observe-pr")
			if code != 0 || !bytes.Equal(before, readLedgerBytes(t, common)) {
				t.Fatalf("%s: observer must leave ledger bytes unchanged", condition)
			}
		})
	}
}

func TestTrackerHookPreservesExistingOptOut(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	configureAutoOpenIntegration(t, repo)
	gitTest(t, repo, "checkout", "-qb", "feat/auto-skip")
	if err := os.MkdirAll(filepath.Join(repo, "cmd", "app"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "cmd", "app", "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "product work")
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "warn")
	code, _, errout := runChangesTrackerCLI(t, home, "tracker", "--root", repo, "--skip")
	if code != 0 || errout != "" {
		t.Fatalf("skip=(%d,%q)", code, errout)
	}
	before := readLedgerBytes(t, common)
	input := `{"tool_name":"Bash","cwd":"` + repo + `","tool_input":{"command":"gh pr create --fill"}}`
	code, out, errout := runTrackerGate(t, home, repo, repo, input)
	if code != 0 || out != "" || errout != "" || !bytes.Equal(before, readLedgerBytes(t, common)) {
		t.Fatalf("hook after skip=(%d,%q,%q); opt-out must remain untouched", code, out, errout)
	}
}
