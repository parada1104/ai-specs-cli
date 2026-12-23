package doctor

import "ai-specs.dev/ai-specs/internal/sync"

// checkGatewayAuthEnv checks that the endpoint key variable of the managed
// mcp-gateway has a value where the launcher reads it. No output when managed
// mode is not active.
func (d *Doctor) checkGatewayAuthEnv() {
	cfg := sync.GatewayManagedConfigFor(d.Root)
	if !cfg.Active {
		return
	}
	if sync.GatewayEnvValue(d.Root, cfg.AuthEnv) == "" {
		d.add(WARN, "gateway-auth-env",
			"mcp-gateway auth_env "+cfg.AuthEnv+" has no value in the environment, ai-specs.env or ai-specs credentials",
			"run ai-specs sync to copy the endpoint API key from the gateway (ai-specs gateway up first if it is not running)")
		return
	}
	d.add(OK, "gateway-auth-env", "mcp-gateway auth_env "+cfg.AuthEnv+" has a value")
}
