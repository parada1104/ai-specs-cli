package shared

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIntegrationBranch(t *testing.T) {
	cases := map[string]string{
		"[recipes.worktree-flow.config]\nintegration_branch = \"development\"\n":   "development",
		"[recipes.worktree-flow.config]\nintegration_branch = \"  trunk \"\n":      "trunk",
		"[recipes.worktree-flow.config]\nintegration_branch = 3\n":                 "",
		"[recipes.worktree-flow.config]\nworktrees_dir = \".worktrees\"\n":         "",
		"[recipes.plan-build-flow.config]\nintegration_branch = \"development\"\n": "",
		"[project]\nname = \"x\"\n": "",
		"not toml [":                "",
	}
	for manifest, want := range cases {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "ai-specs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "ai-specs", "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := IntegrationBranch(root); got != want {
			t.Errorf("IntegrationBranch(%q) = %q, want %q", manifest, got, want)
		}
	}
	if got := IntegrationBranch(t.TempDir()); got != "" {
		t.Errorf("no manifest = %q, want empty", got)
	}
}
