package cli

// The three gate verbs against OpenCode's payloads: edit and write name their
// target tool_input.filePath; apply_patch and patch name theirs inside
// tool_input.patchText.

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/projectcache"
)

func openCodeEvent(repo, tool, target string) string {
	return `{"tool_name":"` + tool + `","cwd":"` + repo + `","tool_input":{"filePath":"` + target + `"}}`
}

// openCodePatchEvent is one apply_patch or patch call with the given patch body.
func openCodePatchEvent(t *testing.T, repo, tool string, body ...string) string {
	t.Helper()
	text := "*** Begin Patch\n" + strings.Join(body, "\n") + "\n*** End Patch"
	event, err := json.Marshal(map[string]any{"tool_name": tool, "cwd": repo,
		"tool_input": map[string]string{"patchText": text}})
	if err != nil {
		t.Fatal(err)
	}
	return string(event)
}

func TestWorktreeGateHookReadsOpenCodePatch(t *testing.T) {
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
	onMain := filepath.Join(repo, "README.md")

	cases := []struct {
		name, cwd string
		body      []string
		refused   bool
	}{
		{"add on main", repo, []string{"*** Add File: a dir/new file.go", "+package a"}, true},
		{"update on main", repo, []string{"*** Update File: README.md", "@@", "-a", "+b"}, true},
		{"delete on main", repo, []string{"*** Delete File: README.md"}, true},
		{"URI-looking name on main", repo, []string{"*** Add File: skill://x", "+a"}, true},
		{"only the second file is on main", feature, []string{"*** Add File: ok.go", "+a", "*** Update File: " + onMain, "@@", "-a", "+b"}, true},
		{"moved from the worktree to main", feature, []string{"*** Update File: README.md", "*** Move to: " + onMain, "@@", "-a", "+b"}, true},
		{"inside the worktree", feature, []string{"*** Update File: README.md", "*** Move to: docs/README.md", "@@", "-a", "+b", "*** Add File: new.go", "+a"}, false},
		{"main named only in file content", feature, []string{"*** Add File: new.md", "+*** Delete File: " + onMain}, false},
	}
	for _, tool := range []string{"apply_patch", "patch"} {
		for _, tc := range cases {
			code, stdout, stderr := runHookCLIFor(t, repo, tc.cwd, home, openCodePatchEvent(t, tc.cwd, tool, tc.body...))
			if tc.refused && (code != 2 || !strings.Contains(stderr, "refusing to "+tool)) {
				t.Errorf("%s, %s = (%d, %q), want a refusal with exit 2", tool, tc.name, code, stderr)
			}
			if !tc.refused && (code != 0 || stdout != "" || stderr != "") {
				t.Errorf("%s, %s = (%d, %q, %q), want silence", tool, tc.name, code, stdout, stderr)
			}
		}
	}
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

func TestPlanBuildGateReadsEveryOpenCodePatchTarget(t *testing.T) {
	repo, _ := oddRepo(t)
	target := "odd/specs/cap/spec.md"
	for _, tool := range []string{"apply_patch", "patch"} {
		// The first file is never graded; the refusal has to come from the second.
		event := openCodePatchEvent(t, repo, tool,
			"*** Add File: odd/tasks/plan.md", "+plan", "*** Update File: "+target, "@@", "-a", "+b")
		want := planBuildOddSpecsRefusal(tool, target, "odd-change")
		code, stdout, stderr := runPlanBuildGateCLI(t, repo, event)
		if code != 2 || stdout != "" || stderr != want {
			t.Errorf("%s = (%d, %q, %q), want (2, \"\", %q)", tool, code, stdout, stderr, want)
		}
		code, stdout, stderr = runPlanBuildGateCLI(t, repo, openCodePatchEvent(t, repo, tool, "*** Add File: odd/tasks/plan.md", "+plan"))
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("%s of a plan = (%d, %q, %q), want silence", tool, code, stdout, stderr)
		}
	}
}

func TestTrackerCardGateGradesAnOpenCodePatchOnce(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	writeTrackerSnapshot(t, repo, home, "always")
	want := trackerBlockedMessage("apply-start", "needs-item")
	for _, tool := range []string{"apply_patch", "patch"} {
		// A planning file first, then two product files: one advisory, not two.
		event := openCodePatchEvent(t, repo, tool,
			"*** Add File: odd/tasks/plan.md", "+plan",
			"*** Update File: lib/app.go", "@@", "-a", "+b", "*** Add File: lib/new.go", "+a")
		code, stdout, stderr := runTrackerGate(t, home, repo, repo, event)
		if code != 0 || stdout != "" || stderr != want {
			t.Errorf("%s = (%d, %q, %q), want (0, \"\", %q)", tool, code, stdout, stderr, want)
		}
	}
}
