package sync

// Loading variables without direnv (odd/tasks/env-sin-direnv.md).
//
// An agent opened from the Dock or an IDE has none of the project's variables,
// and each runtime expands references differently or not at all. So an entry that
// needs variables is rendered as a stdio server that ai-specs starts itself:
//
//	<ai-specs> mcp run <name> --root <project>
//
// At start the CLI reads the entry from the manifest and the enabled recipes,
// resolves the references (process environment > ai-specs.env > credentials) and
// either runs the command or bridges to the HTTP server. The generated file
// names the server and the project, never a variable's value.

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// MCPLaunch is one server entry with every reference resolved. Its values may
// be secret: they are for the child's environment and the HTTP request only.
type MCPLaunch struct {
	Name    string
	Command string
	Args    []string
	Env     map[string]string

	URL     string
	Headers map[string]string
	OAuth   *MCPLaunchOAuth

	// Variables are the names the entry references, sorted.
	Variables []string
	// Missing are the ones without a value anywhere.
	Missing []string
}

// MCPLaunchOAuth is the OAuth client of an HTTP entry.
type MCPLaunchOAuth struct{ ClientID, ClientSecret, Scope, RedirectURI string }

// mcpProjectRoot is the project a manifest path belongs to, as an absolute path.
func mcpProjectRoot(tomlPath string) string {
	root := filepath.Dir(filepath.Dir(tomlPath))
	if abs, err := filepath.Abs(root); err == nil {
		return abs
	}
	return root
}

// mcpLauncherCommand is the ai-specs the generated entry starts: an absolute
// path, because an agent opened from the Dock does not have the shell's PATH.
var mcpLauncherCommand = func() string {
	if path, err := exec.LookPath("ai-specs"); err == nil {
		if abs, err := filepath.Abs(path); err == nil {
			return abs
		}
	}
	return "ai-specs"
}

// mcpExpandRefs replaces the references of one string. ${VAR} counts anywhere.
// A bare $VAR counts as a whole value, and elsewhere only when bare is set: in
// env it is literal text by contract, and in a command line it may belong to a
// shell the entry starts.
func mcpExpandRefs(s string, bare bool, value func(name string) string) string {
	s = mcpPlainRefs(s)
	if name, whole := mcpEnvVarRefName(s); whole {
		return value(name)
	}
	return gatewayVarRefRe.ReplaceAllStringFunc(s, func(match string) string {
		sub := gatewayVarRefRe.FindStringSubmatch(match)
		if sub[1] == "" && !bare {
			return match
		}
		return value(sub[1] + sub[2])
	})
}

// mcpRefNames lists the variables one entry field references.
func mcpRefNames(v any, bare bool) []string {
	var names []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			mcpExpandRefs(x, bare, func(name string) string {
				names = append(names, name)
				return ""
			})
		case *mcpObj:
			for _, k := range x.keys {
				walk(x.vals[k])
			}
		case []any:
			for _, item := range x {
				walk(item)
			}
		}
	}
	walk(v)
	return names
}

// mcpEntryVariables lists the variables an entry references. inArgs holds the
// secret-looking ones that would end up written in the command line.
func mcpEntryVariables(cfg *mcpObj) (names, inArgs []string) {
	for _, key := range []string{"command", "args"} {
		names = append(names, mcpRefNames(cfg.vals[key], true)...)
		for _, name := range mcpRefNames(cfg.vals[key], false) {
			if isSecretVar(name) {
				inArgs = append(inArgs, name)
			}
		}
	}
	names = append(names, mcpRefNames(cfg.vals["env"], false)...)
	for _, key := range []string{"url", "headers", "oauth"} {
		names = append(names, mcpRefNames(cfg.vals[key], true)...)
	}
	sort.Strings(names)
	return slices.Compact(names), inArgs
}

// mcpPlainRefs turns the runtime-specific spellings a manifest may carry
// (${env:VAR}, {env:VAR}) into ${VAR}.
func mcpPlainRefs(s string) string {
	s = mcpCursorEnvHeaderRe.ReplaceAllString(s, "$${$1}")
	return mcpEnvBracedSyntaxRe.ReplaceAllString(s, "$${$1}")
}

// mcpLaunchable reports whether sync hands the entry to `ai-specs mcp run`, and
// otherwise why an entry that needs variables is left to the agent.
func mcpLaunchable(cfg *mcpObj) (launch bool, why string) {
	names, inArgs := mcpEntryVariables(cfg)
	if _, client := mcpOAuthClient(cfg); len(names) == 0 && !client {
		return false, ""
	}
	if len(inArgs) > 0 {
		return false, "it passes " + strings.Join(inArgs, ", ") + " in the command line, where every process can read it; move it to env"
	}
	mcpType, _ := cfg.get("type")
	if s, _ := mcpType.(string); s == "sse" {
		return false, "it uses the retired SSE transport; use the server's Streamable HTTP address (type = \"http\")"
	}
	return true, ""
}

// mcpLaunchServers replaces every entry that needs variables with its launcher.
func mcpLaunchServers(servers *mcpObj, root string) *mcpObj {
	out := newMCPObj()
	for _, name := range servers.keys {
		cfg, ok := servers.vals[name].(*mcpObj)
		if ok {
			if launch, _ := mcpLaunchable(cfg); launch {
				out.set(name, mcpLauncherEntry(name, root, cfg))
				continue
			}
		}
		out.set(name, servers.vals[name])
	}
	return out
}

func mcpLauncherEntry(name, root string, cfg *mcpObj) *mcpObj {
	entry := newMCPObj()
	entry.set("command", mcpLauncherCommand())
	entry.set("args", []any{"mcp", "run", name, "--root", root})
	for _, key := range cfg.keys {
		switch key {
		case "command", "args", "env", "environment", "url", "headers", "oauth", "type":
		default: // timeout, enabled and whatever else the agent itself reads
			entry.set(key, cfg.vals[key])
		}
	}
	return entry
}

// mcpPassEnvironment names the entry's variables for the agents that start a
// server without their own environment, so a variable set there still wins over
// ai-specs.env. Only names are written.
func mcpPassEnvironment(agent string, servers, launched *mcpObj) {
	for _, name := range servers.keys {
		cfg, ok := servers.vals[name].(*mcpObj)
		entry, isEntry := launched.vals[name].(*mcpObj)
		if !ok || !isEntry || entry == cfg {
			continue
		}
		variables, _ := mcpEntryVariables(cfg)
		if len(variables) == 0 {
			continue
		}
		switch agent {
		case "codex":
			names := make([]any, len(variables))
			for i, variable := range variables {
				names[i] = variable
			}
			entry.set("env_vars", names)
		case "cursor", "gemini":
			prefix := "${"
			if agent == "cursor" {
				prefix = "${env:"
			}
			env := newMCPObj()
			for _, variable := range variables {
				env.set(variable, prefix+variable+"}")
			}
			entry.set("env", env)
		}
	}
}

// dropUnexpandedEnv unsets the variables an agent handed over as the reference
// itself because it had no value for them (Cursor leaves "${env:NAME}").
func dropUnexpandedEnv(variables []string) {
	for _, variable := range variables {
		if name, whole := mcpEnvVarRefName(mcpPlainRefs(os.Getenv(variable))); whole && name == variable {
			_ = os.Unsetenv(variable)
		}
	}
}

// mcpLaunchNotices explains each entry that still depends on the agent's own
// environment.
func mcpLaunchNotices(servers *mcpObj) []string {
	var out []string
	for _, name := range servers.keys {
		if cfg, ok := servers.vals[name].(*mcpObj); ok {
			if _, why := mcpLaunchable(cfg); why != "" {
				out = append(out, fmt.Sprintf("mcp server %q only works when the agent already has its variables: %s", name, why))
			}
		}
	}
	return out
}

// ResolveMCPLaunch computes the entry sync would hand to the agents and resolves
// its variables. It reads files only: no gateway call and no write.
func ResolveMCPLaunch(root, home, name string) (MCPLaunch, error) {
	launch := MCPLaunch{Name: name}
	servers, err := effectiveMCPServers(root, home, io.Discard)
	if err != nil {
		return launch, err
	}
	cfg, ok := servers.vals[name].(*mcpObj)
	if !ok {
		known := slices.Clone(servers.keys)
		sort.Strings(known)
		return launch, fmt.Errorf("no MCP server %q in %s (known: %s)", name, materializeManifestPath(root), strings.Join(known, ", "))
	}
	launch.Variables, _ = mcpEntryVariables(cfg)
	dropUnexpandedEnv(launch.Variables)
	lookup := func(variable string) string {
		value := gatewayEnvValue(root, variable)
		if value == "" && !slices.Contains(launch.Missing, variable) {
			launch.Missing = append(launch.Missing, variable)
		}
		return value
	}
	resolve := func(v any) string {
		s, _ := v.(string)
		return mcpExpandRefs(s, true, lookup)
	}
	resolveMap := func(key string, bare bool) map[string]string {
		out := map[string]string{}
		v, _ := cfg.get(key)
		if obj, ok := v.(*mcpObj); ok {
			for _, k := range obj.keys {
				s, _ := obj.vals[k].(string)
				if value := mcpExpandRefs(s, bare, lookup); value != "" {
					out[k] = value
				}
			}
		}
		return out
	}
	command := mcpAsList(cfg.vals["command"])
	if s, ok := cfg.vals["command"].(string); ok && s != "" {
		command = []any{s}
	}
	if len(command) > 0 {
		launch.Env = resolveMap("env", false)
		line := append(slices.Clone(command), mcpAsList(cfg.vals["args"])...)
		for i, item := range line {
			s, _ := item.(string)
			s = mcpExpandRefs(s, false, lookup)
			if i == 0 {
				launch.Command = s
			} else {
				launch.Args = append(launch.Args, s)
			}
		}
		// A $VAR left in the line is for the shell the entry starts.
		for _, variable := range mcpRefNames(line, true) {
			if _, set := launch.Env[variable]; !set {
				if value := lookup(variable); value != "" {
					launch.Env[variable] = value
				}
			}
		}
		return launch, nil
	}
	launch.URL = mcpJoinURL(resolve, cfg.vals["url"])
	if launch.URL == "" {
		return launch, fmt.Errorf("MCP server %q has neither command nor url", name)
	}
	launch.Headers = resolveMap("headers", true)
	if client, ok := mcpOAuthClient(cfg); ok {
		launch.OAuth = &MCPLaunchOAuth{
			ClientID: resolve(client.vals["client_id"]), ClientSecret: resolve(client.vals["client_secret"]),
			Scope: resolve(client.vals["scope"]), RedirectURI: resolve(client.vals["redirect_uri"]),
		}
	}
	return launch, nil
}

// mcpJoinURL resolves a URL whose first reference may be a base with a trailing
// slash ("https://host/" + "/mcp").
func mcpJoinURL(resolve func(any) string, raw any) string {
	s, _ := raw.(string)
	s = mcpPlainRefs(s)
	if loc := gatewayVarRefRe.FindStringIndex(s); loc != nil && loc[0] == 0 && strings.HasPrefix(s[loc[1]:], "/") {
		return strings.TrimRight(resolve(s[:loc[1]]), "/") + resolve(s[loc[1]:])
	}
	return resolve(s)
}

// effectiveMCPServers is the entry set of the last step of a sync, computed in
// memory: manifest entries, recipe presets and the managed gateway entry.
func effectiveMCPServers(root, home string, stderr io.Writer) (*mcpObj, error) {
	manifest, retiredGateway, err := gatewayEffectiveManifest(materializeManifestPath(root))
	if err != nil {
		return nil, err
	}
	catalogDir := filepath.Join(home, "catalog", "recipes")
	enabled := []string{}
	if recipes, ok := manifest.Table("recipes"); ok && recipes != nil {
		for _, id := range recipes.Keys() {
			table, isTable := recipes.Table(id)
			if !isTable {
				continue
			}
			if on, _ := table.Bool("enabled"); !on {
				continue
			}
			if info, err := os.Stat(filepath.Join(catalogDir, id, "recipe.toml")); err == nil && !info.IsDir() {
				enabled = append(enabled, id)
			}
		}
	}
	manifestMCP := mcpReadServers(manifest)
	if retiredGateway != nil && !retiredGateway.Declared {
		mcpObjDelete(manifestMCP, retiredGateway.ServerName)
	}
	ids, manifestMCP := playwrightMCPInputs(enabled, manifest, manifestMCP, stderr)
	servers, err := BuildRecipeMCPFor(catalogDir, ids, manifest, manifestMCP, &home, stderr)
	if err != nil {
		return nil, err
	}
	applyRetiredGateway(servers, retiredGateway, stderr)
	if err := applyGatewayManagedOffline(servers, manifest, stderr); err != nil {
		return nil, err
	}
	return servers, nil
}
