package cli

// The three gate verbs against OpenCode's edit and write payload, whose target
// is tool_input.filePath.

import (
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/projectcache"
)

func openCodeEvent(repo, tool, target string) string {
	return `{"tool_name":"` + tool + `","cwd":"` + repo + `","tool_input":{"filePath":"` + target + `"}}`
}

func TestWorktreeGateHookReadsOpenCodeFilePath(t *testing.T) {
	repo := newGateFixture(t)
	home := t.TempDir()
	if _, err := projectcache.WriteRuntimeSnapshot(repo, home, projectcache.RuntimeSnapshot{
		GateMode: "always", GateScope: "auto", RepoTopology: "auto",
		Protected: "main development", WorktreesDir: ".worktrees", IntegrationBranch: "main",
	}); err != nil {
		t.Fatal(err)
	}
	feature := filepath.Join(repo, ".worktrees", "feature")
	gitTest(t, repo, "worktree", "add", "-q", "-b", "feat/x", feature)

	for _, tool := range []string{"edit", "write"} {
		for _, target := range []string{"README.md", filepath.Join(repo, "a dir", "my file.go")} {
			code, _, stderr := runHookCLIFor(t, repo, repo, home, openCodeEvent(repo, tool, target))
			if code != 2 || !strings.Contains(stderr, "refusing to "+tool) {
				t.Errorf("%s %s on main = (%d, %q), want a refusal with exit 2", tool, target, code, stderr)
			}
		}
		code, stdout, stderr := runHookCLIFor(t, repo, feature, home, openCodeEvent(feature, tool, "README.md"))
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("%s in the feature worktree = (%d, %q, %q), want silence", tool, code, stdout, stderr)
		}
	}
}

func TestPlanBuildGateReadsOpenCodeFilePath(t *testing.T) {
	repo, _ := oddRepo(t)
	target := "odd/specs/cap/spec.md"
	for _, tool := range []string{"edit", "write"} {
		want := planBuildOddSpecsRefusal(tool, target, "odd-change")
		code, stdout, stderr := runPlanBuildGateCLI(t, repo, openCodeEvent(repo, tool, target))
		if code != 2 || stdout != "" || stderr != want {
			t.Errorf("%s = (%d, %q, %q), want (2, \"\", %q)", tool, code, stdout, stderr, want)
		}
	}
}

func TestTrackerCardGateReadsOpenCodeFilePath(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "always")
	want := trackerBlockedMessage("apply-start", "needs-item")
	for _, tool := range []string{"edit", "write"} {
		code, stdout, stderr := runTrackerGate(t, home, repo, repo, openCodeEvent(repo, tool, "lib/app.go"))
		if code != 0 || stdout != "" || stderr != want {
			t.Errorf("%s = (%d, %q, %q), want (0, \"\", %q)", tool, code, stdout, stderr, want)
		}
	}
}
