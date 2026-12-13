package sync

// jinna-mcp-recipe transport mode:
//   - local (default): keeps the recipe's local stdio `jinna` (`{dep:jinna} mcp`) entry.
//   - remote: omits the local `jinna` preset and registers the official OpenProject
//     `/mcp` HTTP endpoint as `jinna-remote` (no local binary required).
//   - both: registers both `jinna` (local stdio) and `jinna-remote` (remote HTTP)
//     explicitly under distinct names with no proxy, fallback, or write replay.

import (
	"fmt"
	"io"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	jinnaRecipeID       = "jinna-mcp-recipe"
	jinnaLocalServerID  = "jinna"
	jinnaRemoteServerID = "jinna-remote"

	jinnaModeLocal  = "local"
	jinnaModeRemote = "remote"
	jinnaModeBoth   = "both"
)

// jinnaRecipeMode resolves [recipes.jinna-mcp-recipe.config].mode.
// Absent or empty defaults to "local" for full backward compatibility.
func jinnaRecipeMode(manifest *toml.Table) (mode string, enabled bool, err error) {
	_, enabled, cfg := config.RecipeConfigState(manifest, jinnaRecipeID)
	if !enabled {
		return "", false, nil
	}
	mode = gatewayConfigString(cfg, "mode")
	if mode == "" {
		mode = jinnaModeLocal
	}
	switch mode {
	case jinnaModeLocal, jinnaModeRemote, jinnaModeBoth:
		return mode, true, nil
	default:
		return mode, true, fmt.Errorf("jinna-mcp-recipe: unknown mode %q (valid: %s, %s, %s)",
			mode, jinnaModeLocal, jinnaModeRemote, jinnaModeBoth)
	}
}

// jinnaFilteredRecipeIDs omits jinna-mcp-recipe from BuildRecipeMCP when mode
// is "remote" so the local stdio preset is not emitted and missing local
// `jinna` binary resolution does not run or warn.
func jinnaFilteredRecipeIDs(recipeIDs []string, mode string, enabled bool) []string {
	if !enabled || mode != jinnaModeRemote {
		return recipeIDs
	}
	out := make([]string, 0, len(recipeIDs))
	for _, id := range recipeIDs {
		if id != jinnaRecipeID {
			out = append(out, id)
		}
	}
	return out
}

// applyJinnaRecipeMCP adds the official OpenProject /mcp HTTP entry as
// `jinna-remote` when jinna-mcp-recipe is enabled in "remote" or "both" mode.
// A manifest-declared [mcp.jinna-remote] always wins with a warning.
func applyJinnaRecipeMCP(merged *mcpObj, manifest *toml.Table, stderr io.Writer) error {
	mode, enabled, err := jinnaRecipeMode(manifest)
	if err != nil {
		return err
	}
	if !enabled || mode == jinnaModeLocal {
		return nil
	}
	if merged.has(jinnaRemoteServerID) {
		warnf(stderr, "recipe 'OpenProject Provider MCP' mcp server '%s' conflicts with project manifest (manifest wins)", jinnaRemoteServerID)
		return nil
	}
	entry := newMCPObj()
	entry.set("type", "http")
	entry.set("url", "${OPENPROJECT_BASE_URL}/mcp")
	headers := newMCPObj()
	headers.set("Authorization", "Bearer ${OPENPROJECT_API_TOKEN}")
	entry.set("headers", headers)
	merged.set(jinnaRemoteServerID, entry)
	return nil
}
