package sync

import (
	"fmt"
	"io"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/toml"
)

const playwrightRecipeID = "playwright-ui-flow"

// playwrightMCPOn reports [recipes.playwright-ui-flow.config].mcp; absent is off.
func playwrightMCPOn(cfg *toml.Table) bool {
	if cfg == nil {
		return false
	}
	v, ok := cfg.Get("mcp")
	return ok && fmt.Sprint(v) == "true"
}

// playwrightMCPRecipeIDs omits playwright-ui-flow from BuildRecipeMCP unless its
// mcp flag is on, and also when the managed mcp-gateway runs in a container:
// the Playwright MCP needs browsers and the host's localhost, which the gateway
// container has neither of, so the preset is dropped with a warning.
func playwrightMCPRecipeIDs(recipeIDs []string, manifest *toml.Table, stderr io.Writer) []string {
	_, enabled, cfg := config.RecipeConfigState(manifest, playwrightRecipeID)
	keep := enabled && playwrightMCPOn(cfg)
	if keep && gatewayManagedActive(manifest) {
		_, _, _, gwCfg, _ := gatewayModeState(manifest)
		if gatewayRuntimeValue(gwCfg) == gatewayRuntimeContainer {
			warnf(stderr, "%s: mcp = true ignored: mcp-gateway runs in a container (no browsers, no access to the host's localhost); set [recipes.mcp-gateway.config].runtime = \"local\" to keep the Playwright MCP", playwrightRecipeID)
			keep = false
		}
	}
	if keep {
		return recipeIDs
	}
	out := make([]string, 0, len(recipeIDs))
	for _, id := range recipeIDs {
		if id != playwrightRecipeID {
			out = append(out, id)
		}
	}
	return out
}
