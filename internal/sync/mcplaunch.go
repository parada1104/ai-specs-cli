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
	"regexp"
	"slices"
	"sort"
	"strings"

	"ai-specs.dev/ai-specs/internal/schema"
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
	// Exposed are the ones whose value carries a credential and would end up in
	// the command line.
	Exposed []string
}

// MCPLaunchOAuth is the OAuth client of an HTTP entry. SecretVariable names the
// variable the secret comes from, for messages.
type MCPLaunchOAuth struct{ ClientID, ClientSecret, SecretVariable, Scope, RedirectURI string }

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
// Nor may sync: a Git hook or a graphical client runs it without one, so the
// launcher of the CLI home comes next.
var mcpLauncherCommand = func(home string) string {
	if path, err := exec.LookPath("ai-specs"); err == nil {
		if abs, err := filepath.Abs(path); err == nil {
			return abs
		}
	}
	if home != "" {
		if path, err := filepath.Abs(filepath.Join(home, "bin", "ai-specs")); err == nil {
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
				return path
			}
		}
	}
	return mcpLauncherUnresolved
}

const mcpLauncherUnresolved = "ai-specs"

// mcpRefRe matches ${VAR}, ${VAR:-default} and $VAR.
var mcpRefRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(:-[^{}]*)?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// mcpExpandRefs replaces the references of one string. ${VAR} counts anywhere.
// A bare $VAR counts as a whole value, and elsewhere only when bare is set: in
// env it is literal text by contract, and in a command line it may belong to a
// shell the entry starts. value gets optional for ${VAR:-default}, whose default
// replaces an empty value.
func mcpExpandRefs(s string, bare bool, value func(name string, optional bool) string) string {
	s = mcpPlainRefs(s)
	if name, whole := mcpEnvVarRefName(s); whole {
		return value(name, false)
	}
	return mcpRefRe.ReplaceAllStringFunc(s, func(match string) string {
		sub := mcpRefRe.FindStringSubmatch(match)
		if sub[1] == "" && !bare {
			return match
		}
		if v := value(sub[1]+sub[3], sub[2] != ""); v != "" {
			return v
		}
		return strings.TrimPrefix(sub[2], ":-")
	})
}

// mcpCommandLine is the command and its arguments in one list. script is the
// index of the text a shell runs (`sh -c <text>`), 0 when there is none. That text
// is the shell's: it is passed as written and gets the variables from the
// environment, so its own variables survive and no value is written into it.
func mcpCommandLine(cfg *mcpObj) (line []any, script int) {
	line = slices.Clone(mcpAsList(cfg.vals["command"]))
	if s, ok := cfg.vals["command"].(string); ok && s != "" {
		line = []any{s}
	}
	line = append(line, mcpAsList(cfg.vals["args"])...)
	if len(line) == 0 {
		return line, 0
	}
	shell, _ := line[0].(string)
	if !slices.Contains([]string{"sh", "bash", "zsh", "dash", "ash", "ksh", "fish"}, filepath.Base(shell)) {
		return line, 0
	}
	for i, item := range line[1:] {
		flag, _ := item.(string)
		if !strings.HasPrefix(flag, "-") {
			break
		}
		if !strings.HasPrefix(flag, "--") && strings.HasSuffix(flag, "c") && i+2 < len(line) {
			return line, i + 2
		}
	}
	return line, 0
}

// mcpWithoutScript is the command line without the shell's text.
func mcpWithoutScript(cfg *mcpObj) []any {
	line, script := mcpCommandLine(cfg)
	if script > 0 {
		line = slices.Delete(line, script, script+1)
	}
	return line
}

// mcpSecretName reports a variable whose name says its value must not be in a
// command line. It knows more names than isSecretVar, which only hides a prompt.
func mcpSecretName(name string) bool {
	if isSecretVar(name) {
		return true
	}
	upper := strings.ToUpper(name)
	if upper == "PWD" || upper == "OLDPWD" { // the shell's directories
		return false
	}
	words := strings.Split(upper, "_")
	for _, word := range words {
		switch word {
		case "PAT", "PASS", "PASSWD", "PWD", "PASSPHRASE", "CREDENTIAL", "CREDENTIALS", "JWT", "BEARER", "COOKIE":
			return true
		}
	}
	last := len(words) - 1
	if words[last] != "KEY" {
		return false
	}
	// Keys that identify something, such as JIRA_PROJECT_KEY.
	return last == 0 || !slices.Contains([]string{"PROJECT", "TEAM", "BOARD", "SPACE", "ISSUE", "PUBLIC"}, words[last-1])
}

// mcpSecretValueRe matches text that carries a credential: a URL with a password,
// a password= or api_key= setting, and the prefixes of well-known tokens.
var mcpSecretValueRe = regexp.MustCompile(`(?i)://[^/\s:@]*:[^/\s@]+@|(?:password|passwd|pwd|secret|token|api[-_]?key)=[^\s&]|^(?:gh[pousr]_|github_pat_|glpat-|xox[a-z]-|sk[-_])[a-z0-9_-]{16,}$`)

// mcpEnv is the entry's env with $PATH written as ${PATH}. Extending PATH is the one
// bare reference that counts inside a longer env value; any other is literal text.
func mcpEnv(cfg *mcpObj) *mcpObj {
	out := newMCPObj()
	if env, ok := cfg.vals["env"].(*mcpObj); ok {
		for _, k := range env.keys {
			v := env.vals[k]
			if s, isString := v.(string); isString {
				v = mcpBarePathRe.ReplaceAllString(s, "$${PATH}")
			}
			out.set(k, v)
		}
	}
	return out
}

var mcpBarePathRe = regexp.MustCompile(`\$PATH\b`)

// mcpLaunchValue looks a variable up for `mcp run`. An agent need not export PWD.
func mcpLaunchValue(root, name string) string {
	value := gatewayEnvValue(root, name)
	if value == "" && name == "PWD" {
		value, _ = os.Getwd()
	}
	return value
}

// mcpRefNames lists the variables one entry field references.
func mcpRefNames(v any, bare bool) []string { return mcpFindRefs(v, bare, true) }

// mcpNeededNames is mcpRefNames without those that have a default.
func mcpNeededNames(v any, bare bool) []string { return mcpFindRefs(v, bare, false) }

func mcpFindRefs(v any, bare, withOptional bool) []string {
	var names []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			mcpExpandRefs(x, bare, func(name string, optional bool) string {
				if withOptional || !optional {
					names = append(names, name)
				}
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
	line, _ := mcpCommandLine(cfg)
	names = append(names, mcpRefNames(line, true)...)
	for _, name := range mcpRefNames(mcpWithoutScript(cfg), false) {
		if mcpSecretName(name) {
			inArgs = append(inArgs, name)
		}
	}
	names = append(names, mcpRefNames(mcpEnv(cfg), false)...)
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
func mcpLaunchServers(servers *mcpObj, root, home string) *mcpObj {
	out := newMCPObj()
	command := mcpLauncherCommand(home)
	for _, name := range servers.keys {
		cfg, ok := servers.vals[name].(*mcpObj)
		if ok {
			if launch, _ := mcpLaunchable(cfg); launch {
				out.set(name, mcpLauncherEntry(command, name, root, cfg))
				continue
			}
		}
		out.set(name, servers.vals[name])
	}
	return out
}

// mcpLauncherMissing reports whether an entry got a launcher without a path.
func mcpLauncherMissing(servers, launched *mcpObj) bool {
	for _, name := range launched.keys {
		entry, ok := launched.vals[name].(*mcpObj)
		if ok && servers.vals[name] != launched.vals[name] && entry.vals["command"] == mcpLauncherUnresolved {
			return true
		}
	}
	return false
}

func mcpLauncherEntry(command, name, root string, cfg *mcpObj) *mcpObj {
	entry := newMCPObj()
	entry.set("command", command)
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
	envOptional, _ := cfg.get("env_optional")
	lookup := func(variable string, optional bool) string {
		value := mcpLaunchValue(root, variable)
		if value == "" && !optional && !schema.EnvOptional(envOptional, variable) && !slices.Contains(launch.Missing, variable) {
			launch.Missing = append(launch.Missing, variable)
		}
		return value
	}
	resolve := func(v any) string {
		s, _ := v.(string)
		return mcpExpandRefs(s, true, lookup)
	}
	resolveMap := func(v any, bare bool) map[string]string {
		out := map[string]string{}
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
	if line, script := mcpCommandLine(cfg); len(line) > 0 && cfg.vals["command"] != nil {
		launch.Env = resolveMap(mcpEnv(cfg), false)
		for i, item := range line {
			s, _ := item.(string)
			if script == 0 || i != script {
				var used []string
				carries := false
				s = mcpExpandRefs(s, false, func(variable string, optional bool) string {
					value := lookup(variable, optional)
					used = append(used, variable)
					carries = carries || mcpSecretValueRe.MatchString(value)
					return value
				})
				if len(used) > 0 && (carries || mcpSecretValueRe.MatchString(s)) {
					launch.Exposed = append(launch.Exposed, used...)
				}
			}
			if i == 0 {
				launch.Command = s
			} else {
				launch.Args = append(launch.Args, s)
			}
		}
		// A reference left in the line is for the shell the entry starts. It may be
		// the shell's own variable, so having no value is not reported.
		for _, variable := range mcpRefNames(line, true) {
			if _, set := launch.Env[variable]; !set {
				if value := mcpLaunchValue(root, variable); value != "" {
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
	launch.Headers = resolveMap(cfg.vals["headers"], true)
	if client, ok := mcpOAuthClient(cfg); ok {
		launch.OAuth = &MCPLaunchOAuth{
			ClientID: resolve(client.vals["client_id"]), ClientSecret: resolve(client.vals["client_secret"]),
			Scope: resolve(client.vals["scope"]), RedirectURI: resolve(client.vals["redirect_uri"]),
		}
		if names := mcpRefNames(client.vals["client_secret"], true); len(names) > 0 {
			launch.OAuth.SecretVariable = names[0]
		}
	}
	return launch, nil
}

// mcpJoinURL resolves a URL whose first reference may be a base with a trailing
// slash ("https://host/" + "/mcp").
func mcpJoinURL(resolve func(any) string, raw any) string {
	s, _ := raw.(string)
	s = mcpPlainRefs(s)
	if loc := mcpRefRe.FindStringIndex(s); loc != nil && loc[0] == 0 && strings.HasPrefix(s[loc[1]:], "/") {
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
