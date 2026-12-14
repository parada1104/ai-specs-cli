package sync

// T2 (S3, S5): the playwright-ui-flow brief fragments render the effective
// configured commands and gate the playwright mcp_descriptions fragment.

import (
	"regexp"
	"strings"
)

// playwrightBriefNamespace replaces the two configured command values in a
// recipe's config namespace with the text the AGENTS.md brief shows: the
// effective command in backticks, or the word unset.
func playwrightBriefNamespace(cfgNS map[string]any) {
	configPath := ""
	if v := cfgNS["config.playwright_config"]; pyTruthy(v) {
		configPath = pyStr(v)
	}
	for _, key := range []string{"config.ui_smoke_command", "config.ui_test_command"} {
		cfgNS[key] = playwrightBriefCommand(cfgNS[key], configPath)
	}
}

// playwrightBriefCommand is the rendered form of one configured command.
func playwrightBriefCommand(cmd any, configPath string) string {
	if !pyTruthy(cmd) {
		return "unset"
	}
	return "`" + playwrightWithConfig(pyStr(cmd), configPath) + "`"
}

// playwrightWithConfig appends --config <path> unless the command already
// carries one. npm run forwards its arguments after --, so --config goes after
// that separator, inserting it when the command has none yet.
func playwrightWithConfig(cmd, configPath string) string {
	if configPath == "" || playwrightHasConfigFlag(cmd) {
		return cmd
	}
	arg := playwrightShellArg(configPath)
	fields := strings.Fields(cmd)
	if !playwrightHasSeparator(fields) && (strings.HasPrefix(cmd, "npm run ") || strings.HasPrefix(cmd, "npm run-script ")) {
		return cmd + " -- --config " + arg
	}
	return cmd + " --config " + arg
}

var playwrightShellSafe = regexp.MustCompile(`^[A-Za-z0-9_./:=@%+,-]+$`)

// playwrightShellArg keeps a plain path as is and single-quotes any other so
// the shell passes it as one argument.
func playwrightShellArg(path string) string {
	if playwrightShellSafe.MatchString(path) {
		return path
	}
	return shellQuote(path)
}

func playwrightHasConfigFlag(cmd string) bool {
	for _, f := range strings.Fields(cmd) {
		if f == "--config" || strings.HasPrefix(f, "--config=") {
			return true
		}
	}
	return false
}

func playwrightHasSeparator(fields []string) bool {
	for _, f := range fields {
		if f == "--" {
			return true
		}
	}
	return false
}

// playwrightBriefSuppressed drops the mcp_descriptions fragment unless the
// Playwright MCP is enabled (mcp = true) and the managed mcp-gateway does not
// run it in a container, where it has no browsers and no host localhost.
func playwrightBriefSuppressed(section string, cfgNS, resolved map[string]any) bool {
	if section != "mcp_descriptions" {
		return false
	}
	if !pyTruthy(cfgNS["config.mcp"]) {
		return true
	}
	return playwrightGatewayInContainer(resolved)
}

// playwrightGatewayInContainer mirrors playwrightMCPRecipeIDs on the resolved
// map: a managed MetaMCP gateway whose runtime is container (the default when
// unset). The resolved mcp-gateway entry carries its flat config keys.
func playwrightGatewayInContainer(resolved map[string]any) bool {
	if !resolvedEnabledSet(resolved)[gatewayRecipeID] {
		return false
	}
	gw := mapValue(resolvedMap(resolved, "recipes"), gatewayRecipeID)
	return playwrightStringDefault(gw, "mode", gatewayModeEndpoint) == gatewayModeManaged &&
		playwrightStringDefault(gw, "provider", "") == gatewayMetaMCPProvider &&
		playwrightStringDefault(gw, "runtime", gatewayRuntimeContainer) == gatewayRuntimeContainer
}

func playwrightStringDefault(m map[string]any, key, def string) string {
	if s, ok := m[key].(string); ok && s != "" {
		return s
	}
	return def
}
