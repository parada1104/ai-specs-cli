package sync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/lock"
)

// A project last synced while plan-build-flow existed: its hook wiring goes, its
// product_exclude moves to [project], and its planning files stay.
func TestSyncRetiresPlanBuildFlow(t *testing.T) {
	home, _ := spineEnv(t)
	project := spineProject(t, `[project]
name = 'planned'
[brief]
render = false
[agents]
enabled = ['claude', 'pi']

# our planning rules
[recipes.plan-build-flow]
enabled = true

[recipes.plan-build-flow.config]
mode = "openspec"
require = ["specs", "merge"]
product_exclude = ["docs/**"]
`)
	const shim = ".pi/extensions/plan-build-flow-plan-build-gate.ts"
	const marker = "ai-specs:hooks:plan-build-flow:plan-build-gate"
	spineWrite(t, filepath.Join(project, ".claude/settings.json"), `{"hooks":{"PreToolUse":[
{"_ai_specs_managed":"`+marker+`","matcher":"Edit|Write","hooks":[{"type":"command","command":"ai-specs plan-build-gate"}]},
{"matcher":"Bash","hooks":[{"type":"command","command":"echo user"}]}]}}`, 0o644)
	spineWrite(t, filepath.Join(project, shim), "// "+marker+"\n", 0o644)
	lockPath := filepath.Join(project, "ai-specs/.ai-specs.lock")
	seed, err := lock.LoadLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	seed.Hooks = map[string]string{shim: marker}
	if err := lock.WriteLock(lockPath, seed); err != nil {
		t.Fatal(err)
	}
	kept := []string{"odd/specs/a/spec.md", "odd/tasks/a.md", "openspec/changes/b/tasks.md"}
	for _, rel := range kept {
		spineWrite(t, filepath.Join(project, rel), rel, 0o644)
	}

	rc, stdout, stderr := runCLIServedSync(t, home, project)
	if rc != 0 {
		t.Fatalf("sync rc=%d\n%s\n%s", rc, stdout, stderr)
	}
	if !strings.Contains(stdout, "recipe 'plan-build-flow' is retired") {
		t.Errorf("sync does not say the recipe is retired:\n%s", stdout)
	}
	settings := readFileString(t, filepath.Join(project, ".claude/settings.json"))
	if strings.Contains(settings, "plan-build-gate") || !strings.Contains(settings, "echo user") {
		t.Errorf("settings.json must lose only the retired hook:\n%s", settings)
	}
	if _, err := os.Lstat(filepath.Join(project, shim)); !os.IsNotExist(err) {
		t.Errorf("the retired Pi hook survives: %v", err)
	}
	manifest := readFileString(t, materializeManifestPath(project))
	if strings.Contains(manifest, "[recipes.plan-build-flow") ||
		!strings.Contains(manifest, `product_exclude = ["docs/**"]`) ||
		!strings.Contains(manifest, "# our planning rules") {
		t.Errorf("manifest after sync:\n%s", manifest)
	}
	for _, rel := range kept {
		if got := readFileString(t, filepath.Join(project, rel)); got != rel {
			t.Errorf("%s changed: %q", rel, got)
		}
	}

	rc, stdout, stderr = runCLIServedSync(t, home, project)
	if rc != 0 || strings.Contains(stdout+stderr, "plan-build") {
		t.Errorf("a second sync must be silent about it: rc=%d\n%s\n%s", rc, stdout, stderr)
	}
}
