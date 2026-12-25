package sync

// Opt-in mcp-gateway recipe. MetaMCP is its only provider (metamcpmanaged.go);
// this file keeps what a project still declaring a retired provider gets until
// `ai-specs sync` rewrites its manifest (config.MigrateGatewayRecipe).

import (
	"fmt"
	"io"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	gatewayRecipeID          = config.GatewayRecipeID
	gatewayDefaultMetaMCPURL = "http://127.0.0.1:12010"
	gatewayMetaMCPProvider   = config.GatewayProvider
	gatewayDefaultServerName = config.GatewayDefaultServerName
	gatewayMetaMCPAuthHeader = "x-api-key"
)

func gatewayConfigString(cfg *toml.Table, key string) string {
	v, _ := config.LookupNestedConfig(cfg, key)
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

// gatewayEffectiveManifest is the manifest as sync will leave it, computed in
// memory for the paths that never write tracked files. retired is non-nil when a
// retired provider is still declared.
func gatewayEffectiveManifest(path string) (manifest *toml.Table, retired *config.GatewayMigration, err error) {
	manifest, err = loadMaterializeManifest(path)
	if err != nil {
		return nil, nil, err
	}
	plan, err := config.PlanGatewayMigration(path)
	if err != nil || plan == nil {
		return manifest, nil, err
	}
	if plan.Provider != "" || plan.Undecided {
		retired = plan
	}
	manifest, err = parseWithVaultMCP(path, plan.Content)
	return manifest, retired, err
}

// applyRetiredGateway adds the retired provider's connection, as the migrated
// [mcp.<server_name>] entry will render it.
func applyRetiredGateway(merged *mcpObj, retired *config.GatewayMigration, stderr io.Writer) {
	if retired != nil && retired.Undecided {
		warnf(stderr, "%s", gatewayUndecided(retired))
	}
	if retired == nil || retired.Declared || merged.has(retired.ServerName) {
		return
	}
	warnf(stderr, "mcp-gateway: provider %s was retired; run ai-specs sync to move the connection into [mcp.%s]", retired.Provider, retired.ServerName)
	entry := newMCPObj()
	entry.set("type", "http")
	entry.set("url", retired.URL)
	if retired.Header != "" {
		headers := newMCPObj()
		headers.set(retired.Header, retired.Value)
		entry.set("headers", headers)
	}
	merged.set(retired.ServerName, entry)
}

// gatewayUndecided says why an enabled section without a provider is not applied.
func gatewayUndecided(plan *config.GatewayMigration) string {
	return "mcp-gateway: [recipes.mcp-gateway] names no provider and [mcp." + plan.ServerName + "] is your own entry, so sync keeps your connection and does not use MetaMCP; " + gatewayUndecidedFix
}

const gatewayUndecidedFix = `set provider = "metamcp" in [recipes.mcp-gateway.config] to use it, or remove [recipes.mcp-gateway]`

// reportGatewayMigration says what sync rewrote.
func reportGatewayMigration(out io.Writer, plan *config.GatewayMigration) {
	if plan.Undecided {
		return // materialize warns: nothing was rewritten
	}
	if plan.Provider == "" {
		fmt.Fprintln(out, `  ✓ set [recipes.mcp-gateway.config] provider = "metamcp" in ai-specs/ai-specs.toml`)
		return
	}
	where := "your connection now lives in [mcp." + plan.ServerName + "]"
	if plan.Declared {
		where = "your own [mcp." + plan.ServerName + "] entry keeps the connection"
	}
	next := "Nothing else to do."
	if plan.NeedsAuth && !plan.Declared {
		next = "It names no credential: add headers to that entry if the server asks for one."
	}
	fmt.Fprintf(out, "  ✓ mcp-gateway: provider %s was retired (MetaMCP is the only gateway now); %s and [recipes.mcp-gateway] was removed from ai-specs/ai-specs.toml. %s\n",
		plan.Provider, where, next)
}
