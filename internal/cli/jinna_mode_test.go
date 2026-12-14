package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/schema"
)

type scriptedModeWizard struct {
	choice string
	asked  int
}

func (w *scriptedModeWizard) Help(string) {}
func (w *scriptedModeWizard) Select(_ string, _ []string, initial string) (string, bool) {
	w.asked++
	if w.choice != "" {
		return w.choice, true
	}
	return initial, true
}
func (w *scriptedModeWizard) Confirm(_ string, def bool) (bool, bool) { return def, true }
func (w *scriptedModeWizard) Text(_ string, def string, _ func(string) error) (string, bool) {
	return def, true
}

func TestConfigureRecipesJinnaRemoteSkipsCLIDepGate(t *testing.T) {
	home := t.TempDir()
	src, err := os.ReadFile(filepath.Join("..", "..", "catalog", "recipes", "jinna-mcp-recipe", "recipe.toml"))
	if err != nil {
		t.Fatal(err)
	}
	initDoc, err := os.ReadFile(filepath.Join("..", "..", "catalog", "recipes", "jinna-mcp-recipe", "init.md"))
	if err != nil {
		t.Fatal(err)
	}
	dstDir := filepath.Join(home, "catalog", "recipes", "jinna-mcp-recipe")
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstDir, "recipe.toml"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstDir, "init.md"), initDoc, 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("remote mode reaches mode prompt and skips missing local dep gate", func(t *testing.T) {
		root := t.TempDir()
		manifestPath := filepath.Join(root, "ai-specs", "ai-specs.toml")
		if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(manifestPath, []byte("[project]\nname = \"demo\"\n\n[recipes.jinna-mcp-recipe]\nenabled = true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		wiz := &scriptedModeWizard{choice: "remote"}
		depGateCalls := 0
		seams := recipeTailSeams{
			depGate: func(*schema.Recipe, map[string]any) wizardDepGateOutcome {
				depGateCalls++
				return wizardDepGateOutcome{Proceed: false}
			},
			openWizard: func(io.Reader, io.Writer) (wizardPrompts, func(), int) {
				return wiz, func() {}, 0
			},
			envOffer: func(string, []string) error { return nil },
		}
		var stdout, stderr bytes.Buffer
		rc := runConfigureRecipesFlow([]string{root}, home, strings.NewReader(""), &stdout, &stderr, true, seams)
		if rc != 0 {
			t.Fatalf("rc = %d, stderr = %q", rc, stderr.String())
		}
		if wiz.asked == 0 {
			t.Fatalf("wizard never prompted for jinna-mcp-recipe mode; stderr = %q", stderr.String())
		}
		if depGateCalls != 0 {
			t.Fatalf("depGate called %d time(s) in remote mode, want 0", depGateCalls)
		}
		if strings.Contains(stderr.String(), "Skipped jinna-mcp-recipe") {
			t.Fatalf("remote mode must not skip jinna-mcp-recipe, stderr = %q", stderr.String())
		}
		raw, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `mode = "remote"`) {
			t.Fatalf("manifest did not persist mode = remote:\n%s", string(raw))
		}
	})

	t.Run("local mode still runs dep gate", func(t *testing.T) {
		root := t.TempDir()
		manifestPath := filepath.Join(root, "ai-specs", "ai-specs.toml")
		if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(manifestPath, []byte("[project]\nname = \"demo\"\n\n[recipes.jinna-mcp-recipe]\nenabled = true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		wiz := &scriptedModeWizard{choice: "local"}
		depGateCalls := 0
		seams := recipeTailSeams{
			depGate: func(*schema.Recipe, map[string]any) wizardDepGateOutcome {
				depGateCalls++
				return wizardDepGateOutcome{Proceed: false}
			},
			openWizard: func(io.Reader, io.Writer) (wizardPrompts, func(), int) {
				return wiz, func() {}, 0
			},
			envOffer: func(string, []string) error { return nil },
		}
		var stdout, stderr bytes.Buffer
		rc := runConfigureRecipesFlow([]string{root}, home, strings.NewReader(""), &stdout, &stderr, true, seams)
		if rc != 0 {
			t.Fatalf("rc = %d, stderr = %q", rc, stderr.String())
		}
		if depGateCalls != 1 {
			t.Fatalf("depGate called %d time(s) in local mode, want 1", depGateCalls)
		}
		if !strings.Contains(stderr.String(), "Skipped jinna-mcp-recipe (missing CLI deps)") {
			t.Fatalf("expected missing CLI deps skip in local mode, stderr = %q", stderr.String())
		}
	})
}
