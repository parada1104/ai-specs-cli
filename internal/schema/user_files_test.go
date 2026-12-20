package schema

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

func parseTestRecipe(t *testing.T, body, recipeDir string) (*Recipe, error) {
	t.Helper()
	tbl, err := toml.Parse([]byte(body))
	if err != nil {
		t.Fatalf("toml.Parse: %v", err)
	}
	return ValidateRecipeToml(tbl, recipeDir)
}

func TestUserFilesSchemaValidation(t *testing.T) {
	const baseHeader = `
[recipe]
id = "demo"
name = "Demo"
description = "demo recipe"
version = "1.0.0"

[config.provider]
required = false
type = "string"
default = "alpha"
enum = ["alpha", "beta"]
`

	t.Run("accepts all allowed content extensions", func(t *testing.T) {
		body := baseHeader + `
[[provides.user_files]]
source = "templates/a.md"
target = "ai-specs/recipes/demo/templates/a.md"
description = "markdown"
when_config = { provider = "alpha" }

[[provides.user_files]]
source = "templates/b.TXT"
target = "ai-specs/recipes/demo/templates/b.TXT"

[[provides.user_files]]
source = "templates/c.yml"
target = "ai-specs/recipes/demo/templates/c.yml"

[[provides.user_files]]
source = "templates/d.yaml"
target = "ai-specs/recipes/demo/templates/d.yaml"

[[provides.user_files]]
source = "templates/e.json"
target = "ai-specs/recipes/demo/templates/e.json"

[[provides.user_files]]
source = "templates/f.toml"
target = "ai-specs/recipes/demo/templates/f.toml"
`
		recipe, err := parseTestRecipe(t, body, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(recipe.UserFiles) != 6 {
			t.Fatalf("got %d user_files, want 6", len(recipe.UserFiles))
		}
		if got := recipe.UserFilesFor(map[string]any{"provider": "alpha"}); len(got) != 6 {
			t.Fatalf("alpha active count = %d, want 6", len(got))
		}
		if got := recipe.UserFilesFor(map[string]any{"provider": "beta"}); len(got) != 5 {
			t.Fatalf("beta active count = %d, want 5", len(got))
		}
		foundProvider := false
		for _, k := range recipe.BranchKeys() {
			if k == "provider" {
				foundProvider = true
			}
		}
		if !foundProvider {
			t.Fatalf("BranchKeys() missing provider: %v", recipe.BranchKeys())
		}
	})

	rejectCases := []struct {
		name    string
		entry   string
		wantErr string
	}{
		{"sh target", `source = "t/a.md"` + "\n" + `target = "ai-specs/recipes/demo/t/a.sh"`, "unsupported extension"},
		{"sh source", `source = "t/a.sh"` + "\n" + `target = "ai-specs/recipes/demo/t/a.md"`, "unsupported extension"},
		{"py script", `source = "t/a.py"` + "\n" + `target = "ai-specs/recipes/demo/t/a.py"`, "unsupported extension"},
		{"bash script", `source = "t/a.bash"` + "\n" + `target = "ai-specs/recipes/demo/t/a.bash"`, "unsupported extension"},
		{"js script", `source = "t/a.js"` + "\n" + `target = "ai-specs/recipes/demo/t/a.js"`, "unsupported extension"},
		{"ts script", `source = "t/a.ts"` + "\n" + `target = "ai-specs/recipes/demo/t/a.ts"`, "unsupported extension"},
		{"exe binary", `source = "t/a.exe"` + "\n" + `target = "ai-specs/recipes/demo/t/a.exe"`, "unsupported extension"},
		{"no extension", `source = "t/tool"` + "\n" + `target = "ai-specs/recipes/demo/t/tool"`, "unsupported extension"},
		{"forbidden overrides", `source = "t/a.md"` + "\n" + `target = "ai-specs/recipes/demo/overrides/templates/a.md"`, "forbidden segment 'overrides'"},
		{"forbidden OVERRIDES uppercase", `source = "t/a.md"` + "\n" + `target = "ai-specs/recipes/demo/OVERRIDES/templates/a.md"`, "forbidden segment 'OVERRIDES'"},
		{"forbidden Hooks mixed case", `source = "t/a.md"` + "\n" + `target = "ai-specs/recipes/demo/Hooks/a.md"`, "forbidden segment 'Hooks'"},
		{"forbidden BIN uppercase", `source = "t/a.md"` + "\n" + `target = "ai-specs/recipes/demo/BIN/a.md"`, "forbidden segment 'BIN'"},
		{"forbidden .GIT uppercase", `source = "t/a.md"` + "\n" + `target = "ai-specs/recipes/demo/.GIT/a.md"`, "forbidden segment '.GIT'"},
		{"forbidden hooks", `source = "t/a.md"` + "\n" + `target = "ai-specs/recipes/demo/hooks/a.md"`, "forbidden segment 'hooks'"},
		{"forbidden bin", `source = "t/a.md"` + "\n" + `target = "ai-specs/recipes/demo/bin/a.md"`, "forbidden segment 'bin'"},
		{"forbidden .git", `source = "t/a.md"` + "\n" + `target = "ai-specs/recipes/demo/.git/a.md"`, "forbidden segment '.git'"},
		{"target traversal", `source = "t/a.md"` + "\n" + `target = "ai-specs/recipes/demo/../other/a.md"`, ".."},
		{"source traversal", `source = "../secret.md"` + "\n" + `target = "ai-specs/recipes/demo/t/a.md"`, ".."},
		{"source absolute", `source = "/etc/passwd.md"` + "\n" + `target = "ai-specs/recipes/demo/t/a.md"`, "absolute"},
		{"target absolute", `source = "t/a.md"` + "\n" + `target = "/tmp/a.md"`, "absolute"},
		{"another recipe id", `source = "t/a.md"` + "\n" + `target = "ai-specs/recipes/other/templates/a.md"`, "strictly inside"},
		{"outside recipes dir", `source = "t/a.md"` + "\n" + `target = "docs/a.md"`, "strictly inside"},
		{"unknown when_config key", `source = "t/a.md"` + "\n" + `target = "ai-specs/recipes/demo/t/a.md"` + "\n" + `when_config = { bogus = "1" }`, "is not a declared [config] field"},
		{"unknown field", `source = "t/a.md"` + "\n" + `target = "ai-specs/recipes/demo/t/a.md"` + "\n" + `condition = "always"`, "unknown key 'condition'"},
	}

	for _, tc := range rejectCases {
		t.Run(tc.name, func(t *testing.T) {
			body := baseHeader + "\n[[provides.user_files]]\n" + tc.entry + "\n"
			_, err := parseTestRecipe(t, body, "")
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.wantErr)
			}
		})
	}

	t.Run("rejects symlink escaping recipeDir", func(t *testing.T) {
		outside := t.TempDir()
		if err := os.WriteFile(filepath.Join(outside, "escape.md"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		recipeDir := t.TempDir()
		if err := os.Symlink(filepath.Join(outside, "escape.md"), filepath.Join(recipeDir, "link.md")); err != nil {
			t.Fatal(err)
		}
		body := baseHeader + "\n[[provides.user_files]]\nsource = \"link.md\"\ntarget = \"ai-specs/recipes/demo/link.md\"\n"
		if _, err := parseTestRecipe(t, body, recipeDir); err == nil || !strings.Contains(err.Error(), "stay inside") {
			t.Fatalf("expected symlink escape error, got %v", err)
		}
	})

	t.Run("trims whitespace on direct source and target validation", func(t *testing.T) {
		if err := ValidateUserFileSource("  templates/a.md  ", "", "[provides.user_files]"); err != nil {
			t.Fatalf("ValidateUserFileSource trimmed failed: %v", err)
		}
		got, err := ValidateUserFileTarget("demo", "  ai-specs/recipes/demo/templates/a.md  ", "[provides.user_files]")
		if err != nil {
			t.Fatalf("ValidateUserFileTarget trimmed failed: %v", err)
		}
		if got != "ai-specs/recipes/demo/templates/a.md" {
			t.Fatalf("got %q, want trimmed path", got)
		}
		if _, err := ValidateUserFileTarget("demo", "   ", "[provides.user_files]"); err == nil {
			t.Fatalf("expected error for whitespace-only target")
		}
	})

	t.Run("same target allowed only with disjoint when_config", func(t *testing.T) {
		disjoint := baseHeader + `
[[provides.user_files]]
source = "templates/a.md"
target = "ai-specs/recipes/demo/pr-template.md"
when_config = { provider = "alpha" }

[[provides.user_files]]
source = "templates/b.md"
target = "ai-specs/recipes/demo/pr-template.md"
when_config = { provider = "beta" }
`
		recipe, err := parseTestRecipe(t, disjoint, "")
		if err != nil {
			t.Fatalf("expected disjoint targets to be accepted, got %v", err)
		}
		if got := recipe.UserFilesFor(map[string]any{"provider": "alpha"}); len(got) != 1 || got[0].Source != "templates/a.md" {
			t.Fatalf("alpha active = %+v, want templates/a.md", got)
		}
		if got := recipe.UserFilesFor(map[string]any{"provider": "beta"}); len(got) != 1 || got[0].Source != "templates/b.md" {
			t.Fatalf("beta active = %+v, want templates/b.md", got)
		}

		overlapping := []struct {
			name string
			body string
		}{
			{
				"identical when_config",
				baseHeader + `
[[provides.user_files]]
source = "templates/a.md"
target = "ai-specs/recipes/demo/pr-template.md"
when_config = { provider = "alpha" }

[[provides.user_files]]
source = "templates/b.md"
target = "ai-specs/recipes/demo/pr-template.md"
when_config = { provider = "alpha" }
`,
			},
			{
				"unconditional overlaps conditional",
				baseHeader + `
[[provides.user_files]]
source = "templates/a.md"
target = "ai-specs/recipes/demo/pr-template.md"

[[provides.user_files]]
source = "templates/b.md"
target = "ai-specs/recipes/demo/pr-template.md"
when_config = { provider = "beta" }
`,
			},
			{
				"non-disjoint different keys",
				baseHeader + `
[config.mode]
required = false
type = "string"
default = "x"

[[provides.user_files]]
source = "templates/a.md"
target = "ai-specs/recipes/demo/pr-template.md"
when_config = { provider = "alpha" }

[[provides.user_files]]
source = "templates/b.md"
target = "ai-specs/recipes/demo/pr-template.md"
when_config = { mode = "x" }
`,
			},
		}
		for _, tc := range overlapping {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := parseTestRecipe(t, tc.body, ""); err == nil || !strings.Contains(err.Error(), "duplicate user file target") {
					t.Fatalf("expected duplicate target error for %s, got %v", tc.name, err)
				}
			})
		}
	})
}
