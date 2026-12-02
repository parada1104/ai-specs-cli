package sync

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A non-boolean [brief].render keeps the fail-safe enabled default, but sync
// says so on stderr instead of staying silent.
func TestRenderAgentsStepWarnsOnNonBooleanBriefRender(t *testing.T) {
	dir := t.TempDir()
	tomlPath := filepath.Join(dir, "ai-specs", "ai-specs.toml")
	outPath := filepath.Join(dir, "AGENTS.md")
	if err := os.MkdirAll(filepath.Dir(tomlPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tomlPath, []byte("[project]\nname = 'warn'\n\n[brief]\nrender = \"no\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errW bytes.Buffer
	if rc := renderAgentsStep(tomlPath, outPath, "", false, &out, &errW); rc != 0 {
		t.Fatalf("rc = %d, want 0; stderr=%s", rc, errW.String())
	}
	want := "  ! " + tomlPath + ": [brief].render must be a boolean (true or false); got str; brief rendering stays enabled\n"
	if errW.String() != want {
		t.Errorf("stderr = %q, want %q", errW.String(), want)
	}
	if data, err := os.ReadFile(outPath); err != nil || !strings.Contains(string(data), "# warn Runtime Brief") {
		t.Errorf("AGENTS.md must still render (err=%v)", err)
	}
}
