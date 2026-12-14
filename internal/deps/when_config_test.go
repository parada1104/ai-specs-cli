package deps

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// A conditional dep is probed only when the manifest's effective config selects
// it, so doctor checks the bound provider's CLI and no other.
func TestCheckProjectProbesOnlyTheSelectedProviderCLI(t *testing.T) {
	home := t.TempDir()
	recipeDir := filepath.Join(home, "catalog", "recipes", "vcs-flow")
	if err := os.MkdirAll(recipeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	recipe := `[recipe]
id = "vcs-flow"
name = "VCS Flow"
description = "d"
version = "1.0.0"

[config.provider]
required = false
type = "string"
default = "github"
enum = ["github", "gitlab", "bitbucket"]

[[deps.cli]]
binary = "gh"
purpose = "GitHub"
min_version = "2.0.0"
when_config = { provider = "github" }

[[deps.cli]]
binary = "glab"
purpose = "GitLab"
when_config = { provider = "gitlab" }

[[deps.cli]]
binary = "bb"
purpose = "Bitbucket"
when_config = { provider = "bitbucket" }
`
	if err := os.WriteFile(filepath.Join(recipeDir, "recipe.toml"), []byte(recipe), 0o644); err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	manifestDir := filepath.Join(project, "ai-specs")
	if err := os.MkdirAll(manifestDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "[recipes.vcs-flow]\nenabled = true\nversion = \"1.0.0\"\n\n" +
		"[recipes.vcs-flow.config]\nprovider = \"gitlab\"\n"
	if err := os.WriteFile(filepath.Join(manifestDir, "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	prev := lookPath
	t.Cleanup(func() { lookPath = prev })
	lookPath = func(string) (string, error) { return "/bin/x", nil }

	var got []string
	for _, r := range CheckProject(project, home) {
		got = append(got, r.Binary)
	}
	if want := []string{"glab"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("doctor probed %v, want %v (provider=gitlab selects only glab)", got, want)
	}
}
