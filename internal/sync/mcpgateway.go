package sync

// Opt-in mcp-gateway recipe: one standard http [mcp.<server_name>] entry for
// Executor or Composio, computed from the recipe config (like vaultfsmcp.go, the
// CLI derives the entry instead of the recipe declaring a [[provides.mcp]]).
// The header shape belongs to the provider row, never to the code.

import (
	"fmt"
	"io"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	gatewayRecipeID          = "mcp-gateway"
	gatewayDefaultMetaMCPURL = "http://127.0.0.1:12010"
	gatewayMetaMCPProvider   = "metamcp"
	gatewayDefaultServerName = "gateway"
	gatewayDefaultProvider   = "executor"
)

type gatewayProvider struct {
	id, defaultURL, authHeader, authPrefix string
	authRequired                           bool
}

// gatewayProviders is the one table to extend when adding a provider (plus its
// docs row and the recipe.toml provider enum).
var gatewayProviders = []gatewayProvider{
	{"executor", "http://127.0.0.1:4312/mcp", "Authorization", "Bearer ", false},
	{"executor-cloud", "https://mcp.executor.sh/mcp", "Authorization", "Bearer ", true},
	{"composio", "https://connect.composio.dev/mcp", "x-consumer-api-key", "", true},
	{"metamcp", gatewayDefaultMetaMCPURL, "x-api-key", "", true},
	{"custom", "", "Authorization", "Bearer ", false},
}

// gatewayProviderAuthHeader is the header one provider authenticates with.
func gatewayProviderAuthHeader(providerID string) string {
	for _, row := range gatewayProviders {
		if row.id == providerID {
			return row.authHeader
		}
	}
	return "Authorization"
}

func gatewayConfigString(cfg *toml.Table, key string) string {
	v, _ := config.LookupNestedConfig(cfg, key)
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

// applyGatewayRecipeMCP adds the gateway entry to merged. It is a no-op unless
// the recipe is enabled, and never overwrites a server the manifest declares.
func applyGatewayRecipeMCP(merged *mcpObj, manifest *toml.Table, stderr io.Writer) error {
	if _, _, _, _, err := gatewayModeState(manifest); err != nil {
		return err
	}
	_, enabled, cfg := config.RecipeConfigState(manifest, gatewayRecipeID)
	if !enabled {
		return nil
	}
	providerID := gatewayConfigString(cfg, "provider")
	if providerID == "" {
		providerID = gatewayDefaultProvider
	}
	var row *gatewayProvider
	ids := make([]string, 0, len(gatewayProviders))
	for i := range gatewayProviders {
		ids = append(ids, gatewayProviders[i].id)
		if gatewayProviders[i].id == providerID {
			row = &gatewayProviders[i]
		}
	}
	if row == nil {
		return fmt.Errorf("mcp-gateway: unknown provider %q (valid: %s)", providerID, strings.Join(ids, ", "))
	}
	url := gatewayConfigString(cfg, "url")
	if url == "" {
		url = row.defaultURL
	}
	if url == "" {
		return fmt.Errorf("mcp-gateway: provider %s requires url", row.id)
	}
	name := gatewayConfigString(cfg, "server_name")
	if name == "" {
		name = gatewayDefaultServerName
	}
	if merged.has(name) {
		warnf(stderr, "recipe 'mcp-gateway' mcp server '%s' conflicts with project manifest (manifest wins)", name)
		return nil
	}
	entry := newMCPObj()
	entry.set("type", "http")
	entry.set("url", url)
	if authEnv := gatewayConfigString(cfg, "auth_env"); authEnv != "" {
		headers := newMCPObj()
		headers.set(row.authHeader, row.authPrefix+"${"+authEnv+"}")
		entry.set("headers", headers)
	} else if row.authRequired {
		warnf(stderr, "recipe 'mcp-gateway' provider %s needs a credential: declare auth_env (the NAME of the variable) in [recipes.mcp-gateway.config] and put its value in ai-specs.env", row.id)
	}
	merged.set(name, entry)
	return nil
}
