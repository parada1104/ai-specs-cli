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

type countingWizard struct{ asked int }

func (w *countingWizard) Help(string) {}
func (w *countingWizard) Select(_ string, _ []string, initial string) (string, bool) {
	w.asked++
	return initial, true
}
func (w *countingWizard) Confirm(_ string, def bool) (bool, bool) { return def, true }
func (w *countingWizard) Text(_ string, def string, _ func(string) error) (string, bool) {
	w.asked++
	return def, true
}

// The folded OpenProject preset inside tracker-flow has no mode config and no
// CLI dependency, so configure-recipes runs no CLI dependency gate for provider=jinna.
func TestConfigureRecipesOpenProjectNativeHasNoModeOrCLIGate(t *testing.T) {
	home := t.TempDir()
	src, err := os.ReadFile(filepath.Join("..", "..", "catalog", "recipes", "tracker-flow", "recipe.toml"))
	if err != nil {
		t.Fatal(err)
	}
	initDoc, err := os.ReadFile(filepath.Join("..", "..", "catalog", "recipes", "tracker-flow", "init.md"))
	if err != nil {
		t.Fatal(err)
	}
	dstDir := filepath.Join(home, "catalog", "recipes", "tracker-flow")
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstDir, "recipe.toml"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstDir, "init.md"), initDoc, 0o644); err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	manifestPath := filepath.Join(root, "ai-specs", "ai-specs.toml")
	if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, []byte("[project]\nname = \"demo\"\n\n[recipes.tracker-flow]\nenabled = true\n\n[recipes.tracker-flow.config]\nprovider = \"jinna\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wiz := &countingWizard{}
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
	if depGateCalls != 0 || strings.Contains(stderr.String(), "Skipped tracker-flow") {
		t.Fatalf("tracker-flow (jinna) has no CLI dependency gate; depGate calls = %d, stderr = %q", depGateCalls, stderr.String())
	}
}
