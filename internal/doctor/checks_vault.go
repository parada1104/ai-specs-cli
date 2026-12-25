package doctor

// The canonical vault through the Obsidian CLI: what can be seen without
// contacting the app. Running the command could open Obsidian, which a read-only
// check must not do; `ai-specs vault status` is the live half.

import (
	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/obsidian"
	"ai-specs.dev/ai-specs/internal/sync"
)

const (
	vaultRecipeID  = "vault-canonical-store"
	vaultCLIBinary = "obsidian"
)

// vaultHost is the machine the check looks at; tests replace it.
var vaultHost = obsidian.DefaultHost

func (d *Doctor) checkVault() {
	d.loadManifest()
	_, enabled, cfg := config.RecipeConfigState(d.manifest.data, vaultRecipeID)
	if !enabled {
		return
	}
	mcpOn := sync.VaultMCPOn(d.Root, d.manifest.data)
	_, onPath, problem := vaultHost().Find()
	if problem != nil {
		if mcpOn {
			d.add(INFO, "vault", problem.Message+" The vault-canonical MCP is on and does not need it.", problem.Next)
			return
		}
		d.add(WARN, "vault", problem.Message, problem.Next)
		return
	}
	if !onPath && !mcpOn {
		d.add(WARN, "vault", "Obsidian is installed, but its `obsidian` command is not registered: the command line interface is probably off.", obsidian.EnableCLI)
		return
	}
	scope := ""
	if cfg != nil {
		scope, _ = cfg.String("vault_scope")
	}
	if _, err := obsidian.CleanFolder(scope); err != nil && !mcpOn {
		problem := err.(*obsidian.Problem)
		d.add(WARN, "vault", problem.Message, problem.Next)
		return
	}
	d.add(OK, "vault", "the Obsidian CLI is installed", "ai-specs vault status checks the app and the vault")
}
