package sync

// Subrepo artifact scaffold (artifact-scope-subrepo S6).

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// scopeTargetRun is a target agent run whose source manifest declares the given
// artifact scope value; "" leaves the key out.
func scopeTargetRun(t *testing.T, declared string) (*agentRun, string) {
	t.Helper()
	root := t.TempDir()
	run := newAgentRun(t, root)
	manifest := "[project]\nname = 't'\nsubrepos = ['apps/api']\nenabled = ['claude']\n"
	if declared != "" {
		manifest = "[project]\nname = 't'\nsubrepos = ['apps/api']\nartifact_scope = '" + declared + "'\n\n[agents]\nenabled = ['claude']\n"
	}
	if err := os.WriteFile(run.tomlPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "apps", "api")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	run.targetPath = target
	return run, target
}

func TestEnsureTargetWorkspaceScaffoldsTheSubrepoOddTree(t *testing.T) {
	run, target := scopeTargetRun(t, "subrepo")
	var out, errOut bytes.Buffer
	if rc := run.ensureTargetWorkspace(&out, &errOut); rc != 0 {
		t.Fatalf("rc = %d, stderr = %s", rc, errOut.String())
	}
	for _, dir := range []string{"specs", "tasks", "changes"} {
		info, err := os.Stat(filepath.Join(target, "odd", dir))
		if err != nil || !info.IsDir() {
			t.Fatalf("odd/%s missing: %v", dir, err)
		}
	}
	// The superproject's canonical specs are never copied into a subrepo.
	entries, err := os.ReadDir(filepath.Join(target, "odd", "specs"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("odd/specs = %v, want it empty", entries)
	}
	if !strings.Contains(out.String(), "syncing odd/") {
		t.Fatalf("stdout = %q, want the scaffold step", out.String())
	}
}

func TestEnsureTargetWorkspaceLeavesAnExistingOddTreeAlone(t *testing.T) {
	run, target := scopeTargetRun(t, "subrepo")
	existing := filepath.Join(target, "odd", "specs", "thing", "spec.md")
	if err := os.MkdirAll(filepath.Dir(existing), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existing, []byte("# canonical\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if rc := run.ensureTargetWorkspace(&out, &errOut); rc != 0 {
		t.Fatalf("rc = %d, stderr = %s", rc, errOut.String())
	}
	data, err := os.ReadFile(existing)
	if err != nil || string(data) != "# canonical\n" {
		t.Fatalf("existing spec = %q, %v; want it byte-identical", data, err)
	}
}

func TestEnsureTargetWorkspaceSkipsTheOddTreeByDefault(t *testing.T) {
	run, target := scopeTargetRun(t, "")
	var out, errOut bytes.Buffer
	if rc := run.ensureTargetWorkspace(&out, &errOut); rc != 0 {
		t.Fatalf("rc = %d, stderr = %s", rc, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(target, "odd")); !os.IsNotExist(err) {
		t.Fatalf("odd/ stat err = %v, want it absent under the default scope", err)
	}
	if strings.Contains(out.String(), "syncing odd/") {
		t.Fatalf("stdout = %q, want no scaffold step", out.String())
	}
}
