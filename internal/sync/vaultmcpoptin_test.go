package sync

import (
	"os"
	"path/filepath"
	"testing"
)

func vaultOptInProject(t *testing.T, manifest string, files map[string]string) (root, manifestPath string) {
	t.Helper()
	root = t.TempDir()
	manifestPath = filepath.Join(root, "ai-specs", "ai-specs.toml")
	all := map[string]string{"ai-specs/ai-specs.toml": manifest}
	for name, body := range files {
		all[name] = body
	}
	for name, body := range all {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root, manifestPath
}

func TestVaultMCPOnFollowsTheValueThenTheEvidence(t *testing.T) {
	const enabled = "[recipes.vault-canonical-store]\nenabled = true\n"
	const lockMCP = "[mcp.\".mcp.json\"]\n\"vault-canonical\" = \"abc\"\n"
	for _, tc := range []struct {
		name, manifest string
		files          map[string]string
		want           bool
	}{
		{name: "nothing", manifest: enabled},
		{name: "lock record", manifest: enabled, files: map[string]string{"ai-specs/.ai-specs.lock": lockMCP}, want: true},
		{name: "env example", manifest: enabled, files: map[string]string{"ai-specs.env.example": "CANONICAL_VAULT_PATH=\n"}, want: true},
		{name: "env value", manifest: enabled, files: map[string]string{"ai-specs.env": "CANONICAL_VAULT_PATH=/v\n"}, want: true},
		{name: "manifest entry", manifest: enabled + "[mcp.vault-canonical]\ntimeout = 1\n", want: true},
		{name: "explicit false wins", manifest: enabled + "[recipes.vault-canonical-store.config]\nmcp = false\n",
			files: map[string]string{"ai-specs/.ai-specs.lock": lockMCP}},
		{name: "explicit true", manifest: enabled + "[recipes.vault-canonical-store.config]\nmcp = true\n", want: true},
		{name: "disabled recipe", manifest: "[recipes.vault-canonical-store]\nenabled = false\n",
			files: map[string]string{"ai-specs/.ai-specs.lock": lockMCP}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, manifestPath := vaultOptInProject(t, tc.manifest, tc.files)
			// The in-memory view is what the worktree bootstrap renders from.
			manifest, err := loadMaterializeManifest(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			if got := VaultMCPOn(root, manifest); got != tc.want {
				t.Errorf("VaultMCPOn = %v, want %v", got, tc.want)
			}
			if after, _ := os.ReadFile(manifestPath); string(after) != tc.manifest {
				t.Errorf("reading the manifest rewrote it:\n%s", after)
			}
		})
	}
}
