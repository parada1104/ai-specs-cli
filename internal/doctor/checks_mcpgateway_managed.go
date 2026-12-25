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
	if cfg.Retired != "" {
		d.add(WARN, "gateway-managed", cfg.Retired, cfg.RetiredFix)
		return
	}
	if cfg.Invalid != "" {
		d.add(ERROR, "gateway-managed", cfg.Invalid, "fix [recipes.mcp-gateway.config] in ai-specs/ai-specs.toml")
		return
	}
	if !cfg.Active {
		return
	}
	email := sync.GatewayEnvValue(d.Root, cfg.EmailEnv)
	password := sync.GatewayEnvValue(d.Root, cfg.PasswordEnv)
	if email == "" || password == "" {
		d.add(WARN, "gateway-managed",
			"mcp-gateway managed mode needs "+cfg.EmailEnv+" and "+cfg.PasswordEnv+" in the global credentials store (ai-specs credentials set)",
			"run ai-specs credentials set "+cfg.EmailEnv+" and ai-specs credentials set "+cfg.PasswordEnv+", then ai-specs gateway up to bootstrap the administrator and write the endpoint API key to ai-specs.env (never the manifest)")
		return
	}
	if !sync.GatewayReachable(cfg.Base) {
		d.add(WARN, "gateway-managed",
			"mcp-gateway managed mode cannot reach the MetaMCP gateway at "+cfg.Base,
			"run ai-specs gateway up (or start it where it runs and fix [recipes.mcp-gateway.config] url), then ai-specs sync")
		return
	}
	exists, takenBy, signInErr, callErr := sync.GatewayManagedEndpointExists(cfg.Base, email, password, cfg.Slug, d.Root)
	switch {
	case signInErr != nil:
		d.add(WARN, "gateway-managed",
			"mcp-gateway managed mode could not open a session on the MetaMCP gateway",
			"check that "+cfg.EmailEnv+" and "+cfg.PasswordEnv+" in the global credentials store are an existing MetaMCP account")
	case callErr != nil:
		d.add(WARN, "gateway-managed",
			"mcp-gateway managed mode could not read the gateway endpoints",
			"check the gateway log, then run ai-specs sync")
	case len(takenBy) > 0:
		d.add(WARN, "gateway-managed",
			sync.GatewayNameTakenMessage(cfg.Slug),
			sync.GatewayNameTakenFix(takenBy))
	case !exists:
		d.add(WARN, "gateway-managed",
			"mcp-gateway managed mode has no endpoint "+cfg.Slug+" in the gateway yet",
			"run ai-specs sync to reconcile the project namespace and endpoint")
	default:
		d.add(OK, "gateway-managed", "MetaMCP endpoint "+cfg.Slug+" is registered")
	}
}

// checkGatewayMounts validates container mount isolation and reports collisions
// or compose mismatches across projects sharing the MetaMCP gateway.
func (d *Doctor) checkGatewayMounts() {
	cfg := sync.GatewayManagedConfigFor(d.Root)
	if cfg.Invalid != "" || !cfg.Active || cfg.Runtime != "container" {
		return
	}
	diag := sync.DiagnoseGatewayMounts(d.Root, d.Home, cfg.Slug)
	switch diag.Severity {
	case "ERROR":
		d.add(ERROR, "gateway-mounts", diag.Message, diag.Guidance)
	case "WARN":
		d.add(WARN, "gateway-mounts", diag.Message, diag.Guidance)
	case "OK":
		d.add(OK, "gateway-mounts", diag.Message)
	}
}
