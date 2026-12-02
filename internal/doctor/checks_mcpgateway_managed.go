package doctor

// Managed mode of the mcp-gateway recipe reaches out to a MetaMCP gateway, so the
// doctor reports the three things that make it fail late: no administrator
// credentials, an unreachable gateway, or a project endpoint that the last sync
// never created.

import (
	"ai-specs.dev/ai-specs/internal/sync"
)

// checkGatewayManaged says nothing unless the recipe is enabled in managed mode.
func (d *Doctor) checkGatewayManaged() {
	cfg := sync.GatewayManagedConfigFor(d.Root)
	if !cfg.Active {
		return
	}
	email := sync.GatewayEnvValue(d.Root, cfg.EmailEnv)
	password := sync.GatewayEnvValue(d.Root, cfg.PasswordEnv)
	if email == "" || password == "" {
		d.add(WARN, "gateway-managed",
			"mcp-gateway managed mode needs "+cfg.EmailEnv+" and "+cfg.PasswordEnv+" in ai-specs.env",
			"add both variable values to ai-specs.env (they are the MetaMCP administrator session; never the manifest)")
		return
	}
	if !sync.GatewayReachable(cfg.Base) {
		d.add(WARN, "gateway-managed",
			"mcp-gateway managed mode cannot reach the MetaMCP gateway at "+cfg.Base,
			"start the gateway (docker compose up -d) or fix [recipes.mcp-gateway.config] url, then run ai-specs sync")
		return
	}
	exists, signInErr, callErr := sync.GatewayManagedEndpointExists(cfg.Base, email, password, cfg.Slug)
	switch {
	case signInErr != nil:
		d.add(WARN, "gateway-managed",
			"mcp-gateway managed mode could not open a session on the MetaMCP gateway",
			"check that "+cfg.EmailEnv+" and "+cfg.PasswordEnv+" in ai-specs.env are an existing MetaMCP account")
	case callErr != nil:
		d.add(WARN, "gateway-managed",
			"mcp-gateway managed mode could not read the gateway endpoints",
			"check the gateway log, then run ai-specs sync")
	case !exists:
		d.add(WARN, "gateway-managed",
			"mcp-gateway managed mode has no endpoint "+cfg.Slug+" in the gateway yet",
			"run ai-specs sync to reconcile the project namespace and endpoint")
	default:
		d.add(OK, "gateway-managed", "MetaMCP endpoint "+cfg.Slug+" is registered")
	}
}
