package cli

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-specs.dev/worktree-gate/ledger"
)

func verifierWrite(t *testing.T, repo, rel, body string) {
	t.Helper()
	path := filepath.Join(repo, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func verifierRepo(t *testing.T) (repo, common, base string) {
	t.Helper()
	repo, common, base = trackerGateFixtureRepo(t)
	verifierWrite(t, repo, "ai-specs/ai-specs.toml", "[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\nintegration_branch = \""+base+"\"\n")
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "configure integration")
	bindTrackerLedger(t, common, base, false)
	gitTest(t, repo, "checkout", "-qb", "feat/probe")
	verifierWrite(t, repo, "cmd/app/main.go", "package main\n")
	gitTest(t, repo, "add", "-A")
	gitTest(t, repo, "commit", "-qm", "product change")
	return
}

func verifierRun(t *testing.T, repo string, args ...string) (int, string, string) {
	t.Helper()
	c, o, e := runChangesTrackerCLI(t, t.TempDir(), append([]string{"tracker", "--root", repo}, args...)...)
	t.Logf("%v => exit=%d stdout=%q stderr=%q", args, c, o, e)
	return c, o, e
}

func verifierHash(t *testing.T, common string) [32]byte {
	t.Helper()
	h := sha256.Sum256(readLedgerBytes(t, common))
	t.Logf("ledger SHA256=%x", h)
	return h
}

func TestVerifierCloseChecksLiveRef(t *testing.T) {
	for _, kind := range []string{"plain", "whitespace", "same-name-tag"} {
		t.Run(kind, func(t *testing.T) {
			repo, common, base := verifierRepo(t)
			trackerAddOpenRow(t, common, "feat/probe", "card-1", "2026-09-13T13:00:00Z")
			target := "feat/probe"
			if kind == "whitespace" {
				target = " feat/probe "
			}
			if kind == "same-name-tag" {
				gitTest(t, repo, "tag", target, "refs/heads/"+base)
			}
			before := verifierHash(t, common)
			c, o, e := verifierRun(t, repo, "--close", "--branch="+target)
			after := verifierHash(t, common)
			if c != 2 || o != "" || e == "" || before != after {
				t.Fatal("must refuse without retiring unmerged branch")
			}
		})
	}
}

func TestVerifierCoverageRejectsIgnoredCheckpoint(t *testing.T) {
	repo, common, _ := verifierRepo(t)
	before := verifierHash(t, common)
	c, o, e := verifierRun(t, repo, "--coverage", "--checkpoint", "apply-start")
	after := verifierHash(t, common)
	if c != 2 || o != "" || e == "" || before != after {
		t.Fatal("must reject unsupported checkpoint without writes")
	}
}

func TestVerifierCoverageSeesRowSkip(t *testing.T) {
	repo, common, _ := verifierRepo(t)
	trackerAddOpenRow(t, common, "feat/probe", "", "2026-09-13T13:00:00Z")
	c, o, e := verifierRun(t, repo, "--skip")
	if c != 0 || e != "" || !strings.Contains(o, "allow (opt-out)") {
		t.Fatal("fixture did not record skip")
	}
	before := verifierHash(t, common)
	c, o, e = verifierRun(t, repo, "--coverage")
	after := verifierHash(t, common)
	if c != 0 || e != "" || !strings.Contains(o, "skip: feat/probe\n") || before != after {
		t.Fatal("coverage must honor the row's lifecycle opt-out without writes")
	}
}

func TestVerifierCoverageDoesNotUseClosedLink(t *testing.T) {
	repo, common, _ := verifierRepo(t)
	trackerAddOpenRow(t, common, "feat/probe", "card-old", "2026-09-13T13:00:00Z")
	if _, _, err := ledger.CloseBranchItem(ledger.LedgerAt(common), common, "feat/probe", ledger.CheckpointArchiveClose, time.Now()); err != nil {
		t.Fatal(err)
	}
	c, o, e := verifierRun(t, repo, "--json")
	if c != 0 || e != "" || !strings.Contains(o, "needs-item") {
		t.Fatal("fixture must be missing in existing grader")
	}
	before := verifierHash(t, common)
	c, o, e = verifierRun(t, repo, "--coverage")
	after := verifierHash(t, common)
	if c != 0 || e != "" || !strings.Contains(o, "missing: feat/probe") || before != after {
		t.Fatal("coverage must not treat closed history as an active link")
	}
}

func TestVerifierLegacySkipSurvivesOddPlan(t *testing.T) {
	repo, common, _ := verifierRepo(t)
	c, o, e := verifierRun(t, repo, "--skip")
	if c != 0 || e != "" || !strings.Contains(o, "allow (opt-out)") {
		t.Fatal("fixture did not record skip")
	}
	verifierWrite(t, repo, "odd/tasks/probe.md", "# plan\n")
	before := verifierHash(t, common)
	c, o, e = verifierRun(t, repo, "--checkpoint", "pr-review")
	after := verifierHash(t, common)
	if c != 0 || e != "" || !strings.Contains(o, "allow (opt-out)") || before != after {
		t.Fatal("branch-keyed skip must survive ODD slug upgrade")
	}
}

func TestVerifierRetentionBoundaries(t *testing.T) {
	repo, common, _ := verifierRepo(t)
	f := ledger.EmptyLedger()
	v := f.View()
	for n := 0; n <= ledger.MaxItems; n++ {
		if _, _, err := v.OpenIfAbsent(ledger.ItemIdentity{CommonDir: common, Branch: fmt.Sprintf("feat/%d", n)}, "trello-mcp-workflow", time.Now()); err != nil {
			t.Fatal(err)
		}
		v.Tracker.Items[n].ItemID = "Shared-case-sensitive-ID"
		if n < ledger.MaxItems-1 {
			continue
		}
		f.Worktree, f.Tracker = v.Worktree, v.Tracker
		if _, err := ledger.LedgerAt(common).Save(f, ledger.SectionWorktree, ledger.SectionTracker); err != nil {
			t.Fatal(err)
		}
		before := verifierHash(t, common)
		c, o, e := verifierRun(t, repo, "--coverage", "--json")
		after := verifierHash(t, common)
		if c != 0 || e != "" || !strings.Contains(o, fmt.Sprintf(`"ceiling":%t`, n == ledger.MaxItems)) || before != after {
			t.Fatal("wrong item ceiling or mutation")
		}
		loaded := trackerLoadStore(t, common)
		if len(loaded.Items) != n+1 {
			t.Fatal("rows lost")
		}
		for _, row := range loaded.Items {
			if row.ItemID != "Shared-case-sensitive-ID" {
				t.Fatal("ID changed")
			}
		}
	}
}

func TestVerifierControlCloseAndOptions(t *testing.T) {
	for _, tc := range []struct {
		kind             string
		args             []string
		wantCode         int
		wantOut, wantErr string
	}{
		{"verified-ref", []string{"--close", "--branch=feat/probe", "--json"}, 0, "{\"recorded\":\"close\",\"branch\":\"feat/probe\"}\n", ""},
		{"unbound", []string{"--close", "--branch=feat/probe"}, 2, "", "changes tracker: --close requires an active tracker binding\n"},
		{"conflicting", []string{"--close", "--coverage"}, 2, "", "ERROR: --close cannot be combined with --coverage\nRun 'ai-specs changes tracker --help' for usage.\n"},
		{"empty", []string{"--close", "--branch="}, 2, "", "ERROR: --branch requires a non-empty value\nRun 'ai-specs changes tracker --help' for usage.\n"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			repo, common, base := verifierRepo(t)
			trackerAddOpenRow(t, common, "feat/probe", "card-1", "2026-09-13T13:00:00Z")
			if tc.kind == "verified-ref" {
				gitTest(t, repo, "checkout", "-q", base)
				gitTest(t, repo, "merge", "-q", "--ff-only", "refs/heads/feat/probe")
			}
			if tc.kind == "unbound" {
				if err := os.Remove(ledger.WitnessPath(common)); err != nil {
					t.Fatal(err)
				}
			}
			before := verifierHash(t, common)
			c, o, e := verifierRun(t, repo, tc.args...)
			after := verifierHash(t, common)
			if c != tc.wantCode || o != tc.wantOut || e != tc.wantErr || ((before == after) != (c != 0)) {
				t.Fatal("unexpected close contract")
			}
		})
	}
}

func TestVerifierCoverageStaleActionQuotesRoot(t *testing.T) {
	repo, common, _ := verifierRepo(t)
	trackerAddOpenRow(t, common, "feat/gone", "card-1", "2026-09-13T13:00:00Z")
	spaced := filepath.Join(filepath.Dir(repo), filepath.Base(repo)+" with spaces")
	if err := os.Rename(repo, spaced); err != nil {
		t.Fatal(err)
	}
	newCommon := filepath.Join(sharedRealPath(spaced), ".git")
	// Rewrite the synthetic row in the new repo so its recorded common dir is correct.
	trackerAddOpenRow(t, newCommon, "feat/another-gone", "card-2", "2026-09-13T13:00:00Z")
	before := verifierHash(t, newCommon)
	c, o, e := verifierRun(t, spaced, "--coverage")
	after := verifierHash(t, newCommon)
	if c != 0 || e != "" || !strings.Contains(o, "--root '"+sharedRealPath(spaced)+"' --branch") || before != after {
		t.Fatal("action must preserve root as one argv word")
	}
}

func TestVerifierCloseNoRowPreservesTarget(t *testing.T) {
	repo, common, base := verifierRepo(t)
	gitTest(t, repo, "branch", "release", "refs/heads/"+base)
	c, o, e := runChangesTrackerCLI(t, t.TempDir(), "target", "--root", repo, "--set", "release")
	t.Logf("target --set release => exit=%d stdout=%q stderr=%q", c, o, e)
	if c != 0 || e != "" {
		t.Fatal("fixture did not record integration target")
	}
	gitTest(t, repo, "checkout", "-q", base)
	gitTest(t, repo, "merge", "-q", "--ff-only", "refs/heads/feat/probe")
	before := verifierHash(t, common)
	c, o, e = verifierRun(t, repo, "--close", "--branch=feat/probe")
	after := verifierHash(t, common)
	f, _, err := ledger.LedgerAt(common).Load()
	if err != nil {
		t.Fatal(err)
	}
	target, exists := f.Worktree.TargetFor(common, "feat/probe")
	if before != after || !exists || target.Target != "release" {
		t.Fatalf("closed no tracker row yet active target vanished: exit=%d, stdout=%q, stderr=%q, target=%+v", c, o, e, target)
	}
}
