package sync

// The vault-canonical-store MCP is off by default ([config.mcp]); the obsidian
// command is the default path. A project that already used the MCP keeps it: the
// first sync of this version records mcp = true, from the traces an earlier sync
// or configure left behind.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/lock"
	"ai-specs.dev/ai-specs/internal/toml"
)

const vaultMCPEnv = "CANONICAL_VAULT_PATH"

var vaultMCPOnValue = []config.ConfigValue{{Key: "mcp", Value: true}}

// VaultMCPOn reports whether the project renders the vault-canonical MCP: its
// explicit mcp value, or the pending migration when that key is unset.
func VaultMCPOn(root string, manifest *toml.Table) bool {
	_, enabled, cfg := config.RecipeConfigState(manifest, vaultMCPRecipeID)
	if !enabled {
		return false
	}
	if cfg != nil {
		if v, ok := cfg.Get("mcp"); ok {
			return fmt.Sprint(v) == "true"
		}
	}
	return vaultMCPUsed(root, manifest)
}

// vaultMCPPending reports a project the migration owes mcp = true: the recipe is
// enabled, the key was never written, and the MCP was in use.
func vaultMCPPending(root string, manifest *toml.Table) bool {
	_, _, cfg := config.RecipeConfigState(manifest, vaultMCPRecipeID)
	if cfg != nil {
		if _, ok := cfg.Get("mcp"); ok {
			return false
		}
	}
	return VaultMCPOn(root, manifest)
}

// vaultMCPUsed looks for what only an MCP user has. A missing mcp key is not
// evidence by itself: a new hand-written manifest lacks it too. The lock and the
// env example are committed, so a fresh clone still carries the answer.
func vaultMCPUsed(root string, manifest *toml.Table) bool {
	if mcp, ok := manifest.Table("mcp"); ok && mcp != nil {
		if _, ok := mcp.Get(vaultMCPServerID); ok {
			return true
		}
	}
	if lk, err := lock.LoadLock(filepath.Join(root, "ai-specs", ".ai-specs.lock")); err == nil {
		for _, servers := range lk.MCP {
			if _, ok := servers[vaultMCPServerID]; ok {
				return true
			}
		}
	}
	if raw, err := os.ReadFile(harnessEnvExamplePath(root)); err == nil {
		if _, ok := ParseDotenv(string(raw))[vaultMCPEnv]; ok {
			return true
		}
	}
	return LoadHarnessEnv(root)[vaultMCPEnv] != ""
}

// migrateVaultMCP writes the pending mcp = true into ai-specs.toml.
func migrateVaultMCP(root, manifestPath string, stdout io.Writer) error {
	manifest, err := config.LoadManifest(manifestPath)
	if err != nil {
		return err
	}
	if !vaultMCPPending(root, manifest) {
		return nil
	}
	changed, refusal, err := config.UpdateRecipeConfig(manifestPath, vaultMCPRecipeID, vaultMCPOnValue)
	if err != nil {
		return err
	}
	if refusal != "" {
		return fmt.Errorf("set mcp = true under [recipes.%s.config] by hand: %s", vaultMCPRecipeID, refusal)
	}
	if changed {
		fmt.Fprintf(stdout, "  ✓ kept the vault-canonical MCP this project already uses: mcp = true in [recipes.%s.config]\n", vaultMCPRecipeID)
	}
	return nil
}
