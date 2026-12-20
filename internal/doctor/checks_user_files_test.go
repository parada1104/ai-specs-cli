package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/lock"
)

func TestCheckUserFilesCleanAndLegacyOverrideWarning(t *testing.T) {
	home := t.TempDir()
	root := t.TempDir()
	recipeDir := filepath.Join(home, "catalog", "recipes", "uf-doc")
	if err := os.MkdirAll(filepath.Join(recipeDir, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	recipeTOML := `
[recipe]
id = "uf-doc"
name = "UF Doc"
description = "doc"
version = "1.0.0"

[[provides.user_files]]
source = "templates/a.md"
target = "ai-specs/recipes/uf-doc/templates/a.md"

[[provides.user_files]]
source = "templates/b.md"
target = "ai-specs/recipes/uf-doc/templates/b.md"
`
	if err := os.WriteFile(filepath.Join(recipeDir, "recipe.toml"), []byte(recipeTOML), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(recipeDir, "templates", "a.md"), []byte("a\n"), 0o644)
	_ = os.WriteFile(filepath.Join(recipeDir, "templates", "b.md"), []byte("b\n"), 0o644)

	if err := os.MkdirAll(filepath.Join(root, "ai-specs/recipes/uf-doc/templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(root, "ai-specs/ai-specs.toml"),
		[]byte("[project]\nname = \"d\"\n[recipes.uf-doc]\nenabled = true\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "ai-specs/recipes/uf-doc/templates/a.md"), []byte("a\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "ai-specs/recipes/uf-doc/templates/b.md"), []byte("b-edited\n"), 0o644)
	lk := lock.NewLock()
	lk.Managed["ai-specs/recipes/uf-doc/templates/a.md"] = map[string]any{
		"sha256": lock.Sha256Bytes([]byte("a\n")), "recipe": "uf-doc", "source": "templates/a.md", "kind": "user-file",
	}
	lk.Managed["ai-specs/recipes/uf-doc/templates/b.md"] = map[string]any{
		"sha256": lock.Sha256Bytes([]byte("b\n")), "recipe": "uf-doc", "source": "templates/b.md", "kind": "user-file",
	}
	if err := lock.WriteLock(filepath.Join(root, "ai-specs", ".ai-specs.lock"), lk); err != nil {
		t.Fatal(err)
	}

	// Clean case: 1 current + 1 modified -> 0 ERROR / 0 WARN.
	d := New(root, home)
	d.checkUserFiles()
	for _, c := range d.Checks {
		if c.Severity == ERROR || c.Severity == WARN {
			t.Fatalf("unexpected %s %s: %s", c.Severity, c.Name, c.Message)
		}
	}
	if len(d.Checks) != 1 || !strings.Contains(d.Checks[0].Message, "1 current, 1 modified") {
		t.Fatalf("unexpected checks: %+v", d.Checks)
	}

	// Legacy overrides/ directory triggers WARN.
	if err := os.MkdirAll(filepath.Join(root, "ai-specs/recipes/uf-doc/overrides/templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	d2 := New(root, home)
	d2.checkUserFiles()
	foundWarn := false
	for _, c := range d2.Checks {
		if c.Severity == WARN && c.Name == "legacy-override" && strings.Contains(c.Message, "uf-doc/overrides/") {
			foundWarn = true
		}
	}
	if !foundWarn {
		t.Fatalf("expected legacy-override WARN, got %+v", d2.Checks)
	}

	// Missing and untracked files are cleanly distinguished in the summary.
	_ = os.Remove(filepath.Join(root, "ai-specs/recipes/uf-doc/templates/a.md"))
	_ = os.WriteFile(filepath.Join(root, "ai-specs/recipes/uf-doc/templates/b.md"), []byte("b-untracked\n"), 0o644)
	lk2 := lock.NewLock()
	if err := lock.WriteLock(filepath.Join(root, "ai-specs", ".ai-specs.lock"), lk2); err != nil {
		t.Fatal(err)
	}
	d3 := New(root, home)
	d3.checkUserFiles()
	foundSummary := false
	for _, c := range d3.Checks {
		if c.Name == "user-files" {
			foundSummary = true
			if !strings.Contains(c.Message, "1 missing") || !strings.Contains(c.Message, "1 untracked") {
				t.Fatalf("expected missing and untracked counts, got %q", c.Message)
			}
		}
	}
	if !foundSummary {
		t.Fatalf("expected user-files check, got %+v", d3.Checks)
	}
}
