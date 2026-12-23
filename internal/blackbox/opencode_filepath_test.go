package blackbox

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The generated OpenCode plugin forwards the tool's own args, so what it sends
// for edit and write must be refused by the real gate on a protected branch.
func TestOpenCodePluginEventIsRefusedOnAProtectedBranch(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable: cannot execute the generated plugin")
	}
	repo := wtHookARepo(t, "main")
	WriteFile(t, filepath.Join(repo, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'oc'\n\n[agents]\nenabled = ['opencode']\n\n[recipes.worktree-flow]\nenabled = true\n\n[recipes.worktree-flow.config]\ngate_mode = \"always\"\n")
	home := isolatedHomeIn(t, TempDir(t), true)
	if res := RunWith(t, repo, Options{Home: home}, "sync"); res.Code != 0 {
		t.Fatalf("sync = %+v", res)
	}
	plugin := filepath.Join(repo, ".opencode", "plugin", "worktree-flow-worktree-gate.ts")
	harness := filepath.Join(repoRoot, "tests", "fixtures", "workspace-context", "opencode_process_boundary.mjs")

	file := map[string]string{"filePath": filepath.Join(repo, "src.py")}
	// OpenCode gives some models apply_patch (patch in later versions) instead of
	// edit and write; its only argument is the patch text.
	patch := map[string]string{"patchText": "*** Begin Patch\n*** Update File: src.py\n@@\n-a\n+b\n*** End Patch"}
	for _, tc := range []struct {
		tool  string
		input map[string]string
	}{{"edit", file}, {"write", file}, {"apply_patch", patch}, {"patch", patch}} {
		tool := tc.tool
		args, _ := json.Marshal(tc.input)
		out, err := exec.Command(node, harness, "--kind", "opencode", "--plugin", plugin,
			"--cwd", repo, "--directory", repo, "--tool", tool, "--args-json", string(args)).Output()
		if err != nil {
			t.Fatalf("harness: %v\n%s", err, out)
		}
		var res struct {
			Records []struct {
				Input json.RawMessage `json:"input"`
			} `json:"records"`
		}
		if err := json.Unmarshal(out, &res); err != nil || len(res.Records) != 1 {
			t.Errorf("%s: want one spawn record (%v): %s", tool, err, out)
			continue
		}
		gate := RunWith(t, repo, Options{Home: home, NoProjectPath: true, Stdin: string(res.Records[0].Input),
			Env: map[string]string{"AI_SPECS_PROJECT_ROOT": repo}}, "worktree-gate", "--hook", "worktree-gate")
		if gate.Code != 2 || !strings.Contains(gate.Stderr, "refusing to "+tool) {
			t.Errorf("%s = (%d, %q), want a refusal with exit 2", tool, gate.Code, gate.Stderr)
		}
	}
}
