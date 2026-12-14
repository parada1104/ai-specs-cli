package sync

import (
	"fmt"
	"io"
	"slices"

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

// playwrightMCPInputs returns the recipe ids and the manifest MCP set handed to
// BuildRecipeMCP. When playwright-ui-flow's preset is suppressed, a
// [mcp.playwright] entry that sets neither command nor url only overrides that
// preset, so it is left out of the effective set (with a warning) instead of
// reaching the gateway as a server it cannot launch. manifestMCP is not mutated.
func playwrightMCPInputs(recipeIDs []string, manifest *toml.Table, manifestMCP *mcpObj, stderr io.Writer) ([]string, *mcpObj) {
	ids := playwrightMCPRecipeIDs(recipeIDs, manifest, stderr)
	if manifestMCP == nil || !slices.Contains(recipeIDs, playwrightRecipeID) || slices.Contains(ids, playwrightRecipeID) {
		return ids, manifestMCP
	}
	entry, ok := manifestMCP.get("playwright")
	cfg, isObj := entry.(*mcpObj)
	if !ok || !isObj {
		return ids, manifestMCP
	}
	for _, key := range []string{"command", "url"} {
		if v, set := cfg.get(key); set && mcpManifestKeySet(key, v) {
			return ids, manifestMCP
		}
	}
	warnf(stderr, "%s: [mcp.playwright] ignored: it sets neither command nor url and the playwright preset it overrides is not rendered", playwrightRecipeID)
	effective := mcpShallowCopy(manifestMCP)
	mcpObjDelete(effective, "playwright")
	return ids, effective
}
