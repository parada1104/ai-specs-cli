package sync

// What the wizard and doctor tell the user about the entries of mcplaunch.go:
// which variables the manifest's own entries reference, and which HTTP servers
// still need their one-time OAuth login.

import (
	"fmt"
	"io"
	"slices"
	"sort"

	"ai-specs.dev/ai-specs/internal/mcpbridge"
)

// Login is the OAuth login of an HTTP entry, or nil when it authenticates with
// headers or runs a command.
func (l MCPLaunch) Login() *mcpbridge.OAuth {
	if l.URL == "" || (l.OAuth == nil && len(l.Headers) > 0) {
		return nil
	}
	dir := mcpbridge.OAuthDir()
	if dir == "" {
		return nil
	}
	login := &mcpbridge.OAuth{Name: l.Name, ServerURL: l.URL, Dir: dir, HTTP: mcpbridge.NewHTTPClient()}
	if c := l.OAuth; c != nil {
		login.Client = mcpbridge.OAuthClient{ID: c.ClientID, Secret: c.ClientSecret, SecretVariable: c.SecretVariable, Scope: c.Scope, RedirectURI: c.RedirectURI}
	}
	return login
}

// MCPOAuthLaunches resolves the entries that configure an OAuth client, sorted
// by name. It reads files only; a project that cannot be read has none.
func MCPOAuthLaunches(root, home string) []MCPLaunch {
	servers, err := effectiveMCPServers(root, home, io.Discard)
	if err != nil {
		return nil
	}
	names := slices.Clone(servers.keys)
	sort.Strings(names)
	var out []MCPLaunch
	for _, name := range names {
		cfg, ok := servers.vals[name].(*mcpObj)
		if !ok {
			continue
		}
		if _, client := mcpOAuthClient(cfg); !client {
			continue
		}
		if launch, _ := mcpLaunchable(cfg); !launch {
			continue
		}
		if launch, err := ResolveMCPLaunch(root, home, name); err == nil {
			out = append(out, launch)
		}
	}
	return out
}

// PrintMCPLoginHints names the login command of every OAuth server that has no
// stored login.
func PrintMCPLoginHints(root, home string, w io.Writer) {
	for _, launch := range MCPOAuthLaunches(root, home) {
		if login := launch.Login(); login != nil && !login.LoggedIn() {
			fmt.Fprintf(w, "  → Log in to %s once: ai-specs mcp login %s\n", launch.Name, launch.Name)
		}
	}
}

// MCPManifestVariables lists the variables the enabled [mcp.*] entries of the
// manifest need a value for. One with a default is left out, and so are a bare
// $VAR inside a longer command line and the text of `sh -c`: they may belong to the
// shell the entry starts.
func MCPManifestVariables(root string) []string {
	manifest, err := loadMaterializeManifest(materializeManifestPath(root))
	if err != nil {
		return nil
	}
	servers := mcpReadServers(manifest)
	var names []string
	for _, name := range servers.keys {
		cfg, ok := servers.vals[name].(*mcpObj)
		if !ok {
			continue
		}
		if enabled, set := cfg.vals["enabled"].(bool); set && !enabled {
			continue
		}
		names = append(names, mcpNeededNames(mcpWithoutScript(cfg), false)...)
		names = append(names, mcpNeededNames(mcpEnv(cfg), false)...)
		for _, key := range []string{"url", "headers", "oauth"} {
			names = append(names, mcpNeededNames(cfg.vals[key], true)...)
		}
	}
	names = slices.DeleteFunc(names, func(name string) bool { return name == "PWD" }) // the launcher has it
	sort.Strings(names)
	return slices.Compact(names)
}
