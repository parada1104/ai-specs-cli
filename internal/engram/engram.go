// Package engram finds Engram's official integration in the coding agents that
// have one. It only reads: `engram setup` is what installs it.
package engram

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/toml"
)

// RecipeID is the recipe that asks for the integration in a project.
const RecipeID = "engram-memory"

// MinVersion is the Engram the integration was checked with.
const MinVersion = "3.9.0"

// Binary and JQ are the host tools setup needs. Only the hooks of Claude Code and
// Codex use jq.
var (
	Binary = schema.CliDep{Binary: "engram", Purpose: "Local memory for the coding agents", Required: true,
		InstallURL: "https://github.com/Gentleman-Programming/engram/releases", VersionCheck: "engram version", MinVersion: MinVersion}
	JQ = schema.CliDep{Binary: "jq", Purpose: "Engram's hooks for Claude Code and Codex", Required: true,
		InstallURL: "https://jqlang.org/download/", VersionCheck: "jq --version"}
)

// Agent is a coding agent whose hooks Engram ships.
type Agent struct {
	ID string // the ai-specs name
	// Setup are the arguments of the official installer.
	Setup []string
	// NeedsJQ: its hooks are shell scripts that parse JSON.
	NeedsJQ bool
	// gentleAI is the agent's name in Gentle AI, when that writes Engram's protocol
	// in a file the agent reads.
	gentleAI string
	parts    func(Host) []part
	prompt   func(Host) string
	// files are the ones the installer writes; keep joins the user's version of one of
	// them with the installer's, and names what it put back.
	files func(Host) []string
	keep  func(h Host, path string, before, after []byte) (final []byte, kept []string, err error)
}

type part struct {
	name    string
	present bool
}

var agents = []Agent{
	{ID: "claude", Setup: []string{"setup", "claude-code", "--allow-memory-writes"}, NeedsJQ: true, gentleAI: "claude-code",
		parts: claudeParts, prompt: func(h Host) string { return filepath.Join(h.claude(), "CLAUDE.md") },
		files: func(h Host) []string { return []string{h.claudeSettings(), h.claudeUser()} }, keep: keepAll},
	{ID: "pi", Setup: []string{"setup", "pi"}, parts: piParts,
		files: func(h Host) []string { return under(h.pi(), "settings.json") }, keep: keepAll},
	{ID: "codex", Setup: []string{"setup", "codex"}, NeedsJQ: true, gentleAI: "codex",
		parts: codexParts, prompt: func(h Host) string { return filepath.Join(h.codex(), "AGENTS.md") },
		files: func(h Host) []string {
			return under(h.codex(), "config.toml", "engram-instructions.md", "engram-compact-prompt.md")
		}, keep: keepCodex},
	{ID: "opencode", Setup: []string{"setup", "opencode"}, gentleAI: "opencode",
		parts: openCodeParts, prompt: func(h Host) string { return filepath.Join(h.openCode(), "AGENTS.md") },
		files: func(h Host) []string {
			return under(h.openCode(), "opencode.jsonc", "opencode.json", "tui.jsonc", "tui.json", "plugins/engram.ts")
		}, keep: keepOpenCode},
}

// Find returns the agent with that ai-specs name.
func Find(id string) (Agent, bool) {
	i := slices.IndexFunc(agents, func(a Agent) bool { return a.ID == id })
	if i < 0 {
		return Agent{}, false
	}
	return agents[i], true
}

// IDs are the agents with an official integration, in display order.
func IDs() []string {
	ids := make([]string, len(agents))
	for i, a := range agents {
		ids[i] = a.ID
	}
	return ids
}

// Host is where the agents keep the user's configuration.
type Host struct {
	Home   string
	Getenv func(string) string
}

// NewHost is the running process's user.
func NewHost() (Host, error) {
	home, err := os.UserHomeDir()
	return Host{Home: home, Getenv: os.Getenv}, err
}

func (h Host) dir(variable string, parts ...string) string {
	if dir := strings.TrimSpace(h.Getenv(variable)); dir != "" {
		return dir
	}
	return filepath.Join(append([]string{h.Home}, parts...)...)
}

func (h Host) claude() string { return h.dir("CLAUDE_CONFIG_DIR", ".claude") }
func (h Host) codex() string  { return h.dir("CODEX_HOME", ".codex") }
func (h Host) pi() string     { return h.dir("PI_CODING_AGENT_DIR", ".pi", "agent") }
func (h Host) openCode() string {
	return filepath.Join(h.dir("XDG_CONFIG_HOME", ".config"), "opencode")
}

func (h Host) claudeSettings() string { return filepath.Join(h.claude(), "settings.json") }

func (h Host) claudeUser() string {
	if strings.TrimSpace(h.Getenv("CLAUDE_CONFIG_DIR")) != "" {
		return filepath.Join(h.claude(), ".claude.json")
	}
	return filepath.Join(h.Home, ".claude.json")
}

func under(dir string, names ...string) []string {
	paths := make([]string, len(names))
	for i, name := range names {
		paths[i] = filepath.Join(dir, name)
	}
	return paths
}

// Duplicate is a second copy of Engram in one agent, and how the user removes it.
type Duplicate struct{ What, Fix string }

// Status is what one agent has of the integration.
type Status struct {
	Missing    []string // empty when it is complete
	Installed  bool     // at least one part is there
	Duplicates []Duplicate
}

// Ready reports whether nothing is missing.
func (s Status) Ready() bool { return len(s.Missing) == 0 }

// Inspect looks at the agent's configuration files.
func (h Host) Inspect(a Agent) Status {
	var s Status
	for _, p := range a.parts(h) {
		if p.present {
			s.Installed = true
		} else {
			s.Missing = append(s.Missing, p.name)
		}
	}
	if !s.Installed {
		return s
	}
	if a.ID == "pi" {
		if path := filepath.Join(h.pi(), "mcp.json"); jsonAt(path, "mcpServers", "engram") != nil {
			s.Duplicates = append(s.Duplicates, Duplicate{
				What: "pi loads Engram twice: the gentle-engram package and the engram server in " + path,
				Fix:  "pi mcp remove engram"})
		}
	}
	if a.gentleAI != "" {
		path := a.prompt(h)
		if text, err := os.ReadFile(path); err == nil && strings.Contains(string(text), "<!-- gentle-ai:engram-protocol -->") {
			// Gentle AI removes the MCP server together with its text; setup puts it back.
			s.Duplicates = append(s.Duplicates, Duplicate{
				What: a.ID + " gets two memory protocols: Engram's and the one Gentle AI wrote in " + path,
				Fix:  "gentle-ai uninstall --agent " + a.gentleAI + " --component engram, then ai-specs setup"})
		}
	}
	return s
}

const (
	plugin = "the plugin"
	// MCPServer is the part named in Status.Missing when the agent has no engram server.
	MCPServer = "the MCP server"
)

func claudeParts(h Host) []part {
	settings := h.claudeSettings()
	allow, _ := jsonAt(settings, "permissions", "allow").([]any)
	saves := slices.ContainsFunc(allow, func(rule any) bool {
		return rule == "mcp__engram__mem_save" || rule == "mcp__engram__*" || rule == "mcp__engram"
	})
	return []part{
		{plugin, jsonAt(settings, "enabledPlugins", "engram@engram") == true},
		{MCPServer, jsonAt(h.claudeUser(), "mcpServers", "engram") != nil},
		{"the permission to save without asking", saves},
	}
}

func piParts(h Host) []part {
	packages, _ := jsonAt(filepath.Join(h.pi(), "settings.json"), "packages").([]any)
	return []part{{"the gentle-engram package", slices.ContainsFunc(packages, func(entry any) bool {
		if object, ok := entry.(map[string]any); ok {
			entry = object["source"]
		}
		source, _ := entry.(string)
		return source == "npm:gentle-engram" || strings.HasPrefix(source, "npm:gentle-engram@")
	})}}
}

func codexParts(h Host) []part {
	var server, enabled bool
	if raw, err := os.ReadFile(filepath.Join(h.codex(), "config.toml")); err == nil {
		if config, err := toml.Parse(raw); err == nil {
			if servers, ok := config.Table("mcp_servers"); ok {
				_, server = servers.Table("engram")
			}
			if plugins, ok := config.Table("plugins"); ok {
				if entry, ok := plugins.Table("engram@engram"); ok {
					on, set := entry.Bool("enabled")
					enabled = on || !set
				}
			}
		}
	}
	return []part{{plugin, enabled}, {MCPServer, server}}
}

func openCodeParts(h Host) []part {
	_, err := os.Stat(filepath.Join(h.openCode(), "plugins", "engram.ts"))
	server := false
	for _, name := range []string{"opencode.jsonc", "opencode.json"} {
		raw, _ := os.ReadFile(filepath.Join(h.openCode(), name))
		server = server || openCodeServer(raw)
	}
	return []part{{plugin, err == nil}, {MCPServer, server}}
}

// openCodeServer reports whether that configuration, with or without comments, has an
// engram server, in the place of OpenCode 1 or 2.
func openCodeServer(raw []byte) bool {
	raw = jsonc(raw)
	return jsonIn(raw, "mcp", "engram") != nil || jsonIn(raw, "mcp", "servers", "engram") != nil
}

// jsonAt returns the value under keys in a JSON file, nil when it is not there.
func jsonAt(path string, keys ...string) any {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return jsonIn(raw, keys...)
}

func jsonIn(raw []byte, keys ...string) any {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	for _, key := range keys {
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = object[key]
	}
	return value
}
