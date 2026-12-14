// Retired recipes (ROB-7): sync drops the stale manifest reference of a recipe
// folded into the core instead of failing on it.
package blackbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const retiredSessionContextNotice = "  ✓ recipe 'session-context' is retired (now core: session-bootstrap, context-precedence); removed it from ai-specs/ai-specs.toml"

// A retired recipe is no longer a catalog entry, so `recipe add` rejects it
// with the catalog lookup error (exit 1) and leaves the manifest untouched.
func TestRecipeAddRetiredSessionContextFailsAsUnknownRecipe(t *testing.T) {
	f := newRecipeFixture(t)
	manifestPath := filepath.Join(f.project, "ai-specs", "ai-specs.toml")
	before := ReadFile(t, manifestPath)

	result := RunWith(t, f.project, Options{Home: f.home}, "recipe", "add", "session-context")
	if result.Code != 1 {
		t.Errorf("recipe add session-context exit = %d, want 1:\n%s", result.Code, result.Output())
	}
	const prefix = "Recipe 'session-context' not found in catalog/recipes/: recipe directory not found: "
	if !strings.HasPrefix(result.Stderr, prefix) || !strings.HasSuffix(result.Stderr, "/catalog/recipes/session-context\n") {
		t.Errorf("stderr = %q, want the catalog lookup error ending in /catalog/recipes/session-context", result.Stderr)
	}
	if result.Stdout != "" {
		t.Errorf("stdout = %q, want empty", result.Stdout)
	}
	if after := ReadFile(t, manifestPath); after != before {
		t.Errorf("recipe add session-context changed the manifest:\n--- before\n%s\n--- after\n%s", before, after)
	}
}

func TestSyncDropsRetiredSessionContextRecipe(t *testing.T) {
	for _, enabled := range []string{"true", "false"} {
		t.Run("enabled="+enabled, func(t *testing.T) {
			f := newRecipeFixture(t)
			manifestPath := filepath.Join(f.project, "ai-specs", "ai-specs.toml")
			before := ReadFile(t, manifestPath)
			WriteFile(t, manifestPath, before+
				"\n[recipes.session-context]\nenabled = "+enabled+"\nversion = \"2.0.0\"\n\n"+
				"[recipes.session-context.config]\nnote = \"stale\"\n")
			// A cache left behind by the recipe before it was retired.
			stale := filepath.Join(f.cache(t), ".recipe", "session-context", "skills", "session-bootstrap", "SKILL.md")
			WriteFile(t, stale, "stale\n")

			result := f.sync(t)
			if result.Code != 0 {
				t.Fatalf("sync exit %d: %s", result.Code, result.Output())
			}
			if !strings.Contains(result.Stdout, retiredSessionContextNotice+"\n") {
				t.Errorf("stdout lacks the retirement notice %q:\n%s", retiredSessionContextNotice, result.Stdout)
			}
			if strings.Contains(result.Stderr, "session-context") {
				t.Errorf("stderr must not report session-context:\n%s", result.Stderr)
			}
			after := ReadFile(t, manifestPath)
			if strings.Contains(after, "session-context") {
				t.Errorf("manifest still references session-context:\n%s", after)
			}
			if strings.TrimRight(after, "\n") != strings.TrimRight(before, "\n") {
				t.Errorf("manifest outside the retired segments changed:\n--- before\n%s\n--- after\n%s", before, after)
			}
			if _, err := os.Lstat(filepath.Join(f.cache(t), ".recipe", "session-context")); err == nil {
				t.Errorf("stale .recipe/session-context cache survived the sync")
			}
			for _, id := range []string{"context-precedence", "session-bootstrap"} {
				if !isFile(filepath.Join(f.cache(t), ".bundled", "skills", id, "SKILL.md")) {
					t.Errorf("core skill %s missing after the retirement", id)
				}
			}

			again := f.sync(t)
			if again.Code != 0 {
				t.Fatalf("second sync exit %d: %s", again.Code, again.Output())
			}
			if strings.Contains(again.Output(), "session-context") {
				t.Errorf("an already-clean manifest must sync without mentioning session-context:\n%s", again.Output())
			}
			if got := ReadFile(t, manifestPath); got != after {
				t.Errorf("second sync rewrote the manifest")
			}
		})
	}
}
