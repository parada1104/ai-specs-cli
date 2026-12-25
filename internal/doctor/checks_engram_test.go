package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/engram"
)

func TestCheckEngramMemory(t *testing.T) {
	home := t.TempDir()
	defer func(old func() (engram.Host, error)) { engramHost = old }(engramHost)
	engramHost = func() (engram.Host, error) {
		return engram.Host{Home: home, Getenv: func(string) string { return "" }}, nil
	}
	for name, text := range map[string]string{
		".pi/agent/settings.json": `{"packages":["npm:gentle-engram@0.10.0"]}`,
		".pi/agent/mcp.json":      `{"mcpServers":{"engram":{}}}`,
		".claude.json":            `{"mcpServers":{"engram":{}}}`,
	} {
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const agents = "[agents]\nenabled = ['claude', 'pi', 'codex', 'cursor', 'omp']\n[mcp.engram]\ncommand = 'engram'\n"
	root := t.TempDir()
	writeManifest(t, root, agents)
	d := New(root, t.TempDir())
	d.checkEngramMemory()
	if len(d.Checks) != 0 {
		t.Errorf("without the recipe = %+v, want nothing", d.Checks)
	}
	writeManifest(t, root, agents+"[recipes.engram-memory]\nenabled = true\n")
	d = New(root, t.TempDir())
	d.checkEngramMemory()
	want := []struct {
		severity Severity
		text     string
	}{
		{WARN, "claude: incomplete, lacks the plugin, the permission to save without asking (ai-specs setup)"},
		{OK, "pi: set up"},
		{WARN, "pi mcp remove engram"},
		{WARN, "codex: not set up (ai-specs setup)"},
		{WARN, "[mcp.engram]"},
		{INFO, "cursor, omp: no memory"},
	}
	if len(d.Checks) != len(want) {
		t.Fatalf("checks = %+v", d.Checks)
	}
	for i, w := range want {
		if got := d.Checks[i]; got.Severity != w.severity || !strings.Contains(strings.ReplaceAll(got.Render(), "  (", " ("), w.text) {
			t.Errorf("check %d = %s, want %s %s", i, got.Render(), w.severity, w.text)
		}
	}
}
