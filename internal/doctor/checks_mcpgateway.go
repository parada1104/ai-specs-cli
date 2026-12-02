package doctor

import (
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
)

// checkGatewayAuthEnv checks the credential variable the opt-in mcp-gateway
// recipe declares: its value must be in ai-specs.env. No output when the recipe
// is disabled or declares no auth_env.
func (d *Doctor) checkGatewayAuthEnv() {
	_, enabled, cfg := config.RecipeConfigState(d.manifestData(), "mcp-gateway")
	if !enabled {
		return
	}
	raw, _ := config.LookupNestedConfig(cfg, "auth_env")
	name, _ := raw.(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	if strings.TrimSpace(loadHarnessEnv(d.Root)[name]) == "" {
		d.add(WARN, "gateway-auth-env",
			"mcp-gateway auth_env "+name+" is missing/empty in ai-specs.env",
			"add "+name+" to ai-specs.env and run ai-specs configure-recipes")
		return
	}
	d.add(OK, "gateway-auth-env", "mcp-gateway auth_env "+name+" is set in ai-specs.env")
}
