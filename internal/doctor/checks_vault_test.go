package doctor

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"ai-specs.dev/ai-specs/internal/obsidian"
)

func TestCheckVaultNeverRunsTheCommand(t *testing.T) {
	defer func(old func() obsidian.Host) { vaultHost = old }(vaultHost)
	installed, bundled := false, false
	vaultHost = func() obsidian.Host {
		return obsidian.Host{
			GOOS: "linux",
			Look: func(string) (string, error) {
				if installed {
					return "/usr/bin/obsidian", nil
				}
				return "", exec.ErrNotFound
			},
			Exists: func(path string) bool { return bundled && filepath.Base(path) != "obsidian.asar" },
			Run: func(time.Duration, string, ...string) (string, error) {
				t.Error("doctor ran the obsidian command")
				return "", nil
			},
		}
	}
	const recipe = "[recipes.vault-canonical-store]\nenabled = true\n[recipes.vault-canonical-store.config]\n"
	for _, tc := range []struct {
		name, manifest string
		installed      bool
		bundled        bool
		want           Severity
		silent         bool
	}{
		{name: "recipe off", manifest: "[project]\nname = 'x'\n", silent: true},
		{name: "no app", manifest: recipe + "vault_scope = 'a'\n", want: WARN},
		{name: "no app, MCP on", manifest: recipe + "mcp = true\n", want: INFO},
		{name: "no folder", manifest: recipe, installed: true, want: WARN},
		{name: "not registered", manifest: recipe + "vault_scope = 'a'\n", bundled: true, want: WARN},
		{name: "ready", manifest: recipe + "vault_scope = 'a'\n", installed: true, want: OK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installed, bundled = tc.installed, tc.bundled
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "ai-specs"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "ai-specs", "ai-specs.toml"), []byte(tc.manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			d := New(root, t.TempDir())
			d.checkVault()
			if tc.silent {
				if len(d.Checks) != 0 {
					t.Errorf("results = %+v, want none", d.Checks)
				}
				return
			}
			if len(d.Checks) != 1 || d.Checks[0].Severity != tc.want {
				t.Errorf("results = %+v, want one %v", d.Checks, tc.want)
			}
		})
	}
}
