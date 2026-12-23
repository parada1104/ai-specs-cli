package sync

// T3 (S4): the on-sync `check-playwright-env` hook warns, never fails, about a
// playwright_config that is not an existing file. Every test drives
// RunRecipeHooks through a real recipe.toml.

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const pwEnvRecipeName = "Playwright UI Flow"

func pwEnvConfigWarn(value, root string) string {
	return "  ! recipe 'Playwright UI Flow': playwright_config '" + value + "' is not an existing file under " + root + "\n"
}

// pwEnvRecipe writes a recipe.toml whose only hook is check-playwright-env.
func pwEnvRecipe(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "recipe.toml")
	body := syncRecipeHeader("playwright-ui-flow", pwEnvRecipeName) +
		"[[hooks]]\nevent = \"on-sync\"\naction = \"check-playwright-env\"\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// runPwEnv runs the hook and returns its stdout and stderr; RunRecipeHooks must
// never fail for these checks.
func runPwEnv(t *testing.T, merged map[string]any, root string) (string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	err := RunRecipeHooks(HooksRequest{
		RecipePath:   pwEnvRecipe(t),
		MergedConfig: merged,
		ProjectRoot:  root,
		CLIHome:      t.TempDir(),
	}, &out, &errOut)
	if err != nil {
		t.Fatalf("RunRecipeHooks returned %v; the playwright env check must never fail sync", err)
	}
	return out.String(), errOut.String()
}

// Node and browsers belong to sync's dependency line, not to this hook.
func TestPlaywrightEnvSaysNothingAboutNodeOrBrowsers(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", filepath.Join(t.TempDir(), "no-such-browsers"))
	out, errOut := runPwEnv(t, map[string]any{}, t.TempDir())
	if out != "" || errOut != "" {
		t.Fatalf("stdout = %q, stderr = %q, want both empty", out, errOut)
	}
}

func TestPlaywrightEnvConfigMissingWarns(t *testing.T) {
	root := t.TempDir()
	_, errOut := runPwEnv(t, map[string]any{"playwright_config": "e2e/pw.config.ts"}, root)
	if errOut != pwEnvConfigWarn("e2e/pw.config.ts", root) {
		t.Fatalf("stderr = %q, want %q", errOut, pwEnvConfigWarn("e2e/pw.config.ts", root))
	}
}

func TestPlaywrightEnvConfigExistsNoWarning(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "e2e"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "e2e", "pw.config.ts"), []byte("export default {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, errOut := runPwEnv(t, map[string]any{"playwright_config": "e2e/pw.config.ts"}, root)
	if errOut != "" {
		t.Fatalf("stderr = %q, want no warning for an existing playwright_config", errOut)
	}
}
