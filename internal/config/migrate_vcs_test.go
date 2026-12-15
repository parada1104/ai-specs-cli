package config

// Checo R1-2/R1-3 (ROB-16): MigrateVCSRecipe refuses a retired id that is not a table,
// recognizes spaced [[ bindings ]] headers, and checks the parsed bindings before it
// writes, so a refused rewrite leaves ai-specs.toml byte-identical.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeVCSManifest(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ai-specs.toml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readVCSManifest(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestMigrateVCSRecipeRefusesARetiredIDThatIsNotATable: `git-pr-flow = false` or an
// array under [recipes] is not a recipe section; the migration errors and writes nothing.
func TestMigrateVCSRecipeRefusesARetiredIDThatIsNotATable(t *testing.T) {
	for name, body := range map[string]string{
		"boolean": "[recipes]\ngit-pr-flow = false\n",
		"array":   "[recipes]\ngit-pr-flow = [\"a\", \"b\"]\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := writeVCSManifest(t, body)
			oldID, provider, err := MigrateVCSRecipe(path)
			if err == nil || !strings.Contains(err.Error(), "[recipes.git-pr-flow] is not a table") ||
				!strings.Contains(err.Error(), "ai-specs.toml was not modified") {
				t.Fatalf("MigrateVCSRecipe = (%q, %q, %v), want the not-a-table error", oldID, provider, err)
			}
			if oldID != "" || provider != "" {
				t.Fatalf("MigrateVCSRecipe returned (%q, %q) with its error", oldID, provider)
			}
			if got := readVCSManifest(t, path); got != body {
				t.Fatalf("ai-specs.toml changed:\n%s\nwant:\n%s", got, body)
			}
		})
	}
}

// TestMigrateVCSRecipeRewritesASpacedBindingsHeader: `[[ bindings ]]` is the same TOML
// header as `[[bindings]]`, so its recipe is rewritten too.
func TestMigrateVCSRecipeRewritesASpacedBindingsHeader(t *testing.T) {
	path := writeVCSManifest(t, "[recipes.gitlab-mr-flow]\nenabled = true\n[recipes.gitlab-mr-flow.config]\nbase_branch = 'main'\n"+
		"[[ bindings ]]\ncapability = 'vcs-pr-flow'\nrecipe = 'gitlab-mr-flow'\n")
	oldID, provider, err := MigrateVCSRecipe(path)
	if err != nil || oldID != "gitlab-mr-flow" || provider != "gitlab" {
		t.Fatalf("MigrateVCSRecipe = (%q, %q, %v), want gitlab-mr-flow/gitlab", oldID, provider, err)
	}
	want := "[recipes.vcs-flow]\nenabled = true\n[recipes.vcs-flow.config]\nprovider = \"gitlab\"\nbase_branch = 'main'\n" +
		"[[ bindings ]]\ncapability = 'vcs-pr-flow'\nrecipe = 'vcs-flow'\n"
	if got := readVCSManifest(t, path); got != want {
		t.Fatalf("ai-specs.toml:\n%s\nwant:\n%s", got, want)
	}
}

// TestMigrateVCSRecipeRefusesARewriteThatLeavesABindingOnTheOldID: a binding the line
// rewrite cannot reach (an inline array) would keep naming the retired id; the parsed
// bindings fail the check and nothing is written.
func TestMigrateVCSRecipeRefusesARewriteThatLeavesABindingOnTheOldID(t *testing.T) {
	body := "bindings = [{ capability = 'vcs-pr-flow', recipe = 'gitlab-mr-flow' }]\n" +
		"[recipes.gitlab-mr-flow]\nenabled = true\n"
	path := writeVCSManifest(t, body)
	oldID, provider, err := MigrateVCSRecipe(path)
	if err == nil || !strings.Contains(err.Error(), "bindings") || !strings.Contains(err.Error(), "ai-specs.toml was not modified") {
		t.Fatalf("MigrateVCSRecipe = (%q, %q, %v), want the bindings refusal", oldID, provider, err)
	}
	if got := readVCSManifest(t, path); got != body {
		t.Fatalf("ai-specs.toml changed:\n%s\nwant:\n%s", got, body)
	}
}

// TestMigrateVCSRecipeKeepsAnArrayOfTablesSubHeader pins the ROB-14 T2 header fix: a
// retired id's array-of-tables sub-table ([[recipes.<old>.config.extra]]) is rewritten to
// vcs-flow with its keys kept verbatim, next to the provider the old id names.
func TestMigrateVCSRecipeKeepsAnArrayOfTablesSubHeader(t *testing.T) {
	path := writeVCSManifest(t, "[recipes.git-pr-flow]\nenabled = true\n[recipes.git-pr-flow.config]\nbase_branch = 'main'\n"+
		"[[recipes.git-pr-flow.config.extra]]\nname = 'ci'\nrequired = true\n")
	oldID, provider, err := MigrateVCSRecipe(path)
	if err != nil || oldID != "git-pr-flow" || provider != "github" {
		t.Fatalf("MigrateVCSRecipe = (%q, %q, %v), want git-pr-flow/github", oldID, provider, err)
	}
	want := "[recipes.vcs-flow]\nenabled = true\n[recipes.vcs-flow.config]\nprovider = \"github\"\nbase_branch = 'main'\n" +
		"[[recipes.vcs-flow.config.extra]]\nname = 'ci'\nrequired = true\n"
	if got := readVCSManifest(t, path); got != want {
		t.Fatalf("ai-specs.toml:\n%s\nwant:\n%s", got, want)
	}
}
