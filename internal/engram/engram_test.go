package engram

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	assets "ai-specs.dev/ai-specs"
	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/toml"
)

// The files `engram setup` 3.9.0 left in a clean home, trimmed.
var official = map[string]map[string]string{
	"claude": {
		".claude/settings.json": `{"enabledPlugins":{"engram@engram":true},"permissions":{"allow":["mcp__engram__mem_save"]}}`,
		".claude.json":          `{"mcpServers":{"engram":{"type":"stdio","command":"/x/engram"}}}`,
	},
	"pi": {".pi/agent/settings.json": `{"packages":["npm:gentle-engram@0.10.0"]}`},
	"codex": {".codex/config.toml": "[mcp_servers.engram]\ncommand = \"/x/engram\"\n" +
		"[plugins.\"engram@engram\"]\nenabled = true\n"},
	"opencode": {
		".config/opencode/plugins/engram.ts": "x",
		".config/opencode/opencode.json":     `{"mcp":{"engram":{"enabled":true}}}`,
	},
}

func host(t *testing.T, files map[string]string) Host {
	t.Helper()
	home := t.TempDir()
	for name, text := range files {
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Host{Home: home, Getenv: func(string) string { return "" }}
}

func inspect(t *testing.T, h Host, id string) Status {
	t.Helper()
	agent, ok := Find(id)
	if !ok {
		t.Fatalf("no agent %s", id)
	}
	return h.Inspect(agent)
}

func TestInspect(t *testing.T) {
	for _, id := range IDs() {
		if s := inspect(t, host(t, nil), id); s.Ready() || s.Installed {
			t.Errorf("%s in a clean home = %+v", id, s)
		}
		if s := inspect(t, host(t, official[id]), id); !s.Ready() || !s.Installed || len(s.Duplicates) != 0 {
			t.Errorf("%s after engram setup = %+v", id, s)
		}
	}
	for _, tc := range []struct {
		name, agent string
		files       map[string]string
		missing     string
	}{
		{"asks before saving", "claude", map[string]string{
			".claude/settings.json": `{"enabledPlugins":{"engram@engram":true}}`,
			".claude.json":          official["claude"][".claude.json"]}, "the permission to save without asking"},
		{"disabled plugin", "claude", map[string]string{
			".claude/settings.json": `{"enabledPlugins":{"engram@engram":false},"permissions":{"allow":["mcp__engram__*"]}}`,
			".claude.json":          official["claude"][".claude.json"]}, plugin},
		{"only the server", "codex", map[string]string{".codex/config.toml": "[mcp_servers.engram]\ncommand = \"engram\"\n"}, plugin},
		{"only the plugin", "opencode", map[string]string{".config/opencode/plugins/engram.ts": "x"}, MCPServer},
		{"a server in a comment", "opencode", map[string]string{".config/opencode/plugins/engram.ts": "x",
			".config/opencode/opencode.jsonc": "{\n// \"mcp\": {\"engram\": {}},\n\"url\": \"http://x\", /* \"engram\": */ }"}, MCPServer},
		{"broken file", "pi", map[string]string{".pi/agent/settings.json": "{"}, "the gentle-engram package"},
		{"someone else's package", "pi", map[string]string{".pi/agent/settings.json": `{"packages":["npm:pi-engram"]}`}, "the gentle-engram package"},
	} {
		if s := inspect(t, host(t, tc.files), tc.agent); strings.Join(s.Missing, ", ") != tc.missing {
			t.Errorf("%s: missing %v, want %s", tc.name, s.Missing, tc.missing)
		}
	}
	for name, files := range map[string]map[string]string{
		"comments": {".config/opencode/plugins/engram.ts": "x", ".config/opencode/opencode.jsonc": "{\n// mine\n\"mcp\": {\"engram\": {}}}"},
		"servers":  {".config/opencode/plugins/engram.ts": "x", ".config/opencode/opencode.json": `{"mcp":{"servers":{"engram":{}}}}`},
	} {
		if s := inspect(t, host(t, files), "opencode"); !s.Ready() {
			t.Errorf("opencode, %s = %+v", name, s)
		}
	}
	pinned := host(t, map[string]string{".pi/agent/settings.json": `{"packages":[{"source":"npm:gentle-engram@0.8.0"}]}`})
	if s := inspect(t, pinned, "pi"); !s.Ready() {
		t.Errorf("pi with an object entry = %+v", s)
	}
}

func TestInspectFollowsTheAgentsVariables(t *testing.T) {
	h := host(t, map[string]string{
		"c/settings.json": official["claude"][".claude/settings.json"],
		"c/.claude.json":  official["claude"][".claude.json"],
	})
	h.Getenv = func(name string) string {
		if name == "CLAUDE_CONFIG_DIR" {
			return filepath.Join(h.Home, "c")
		}
		return ""
	}
	if s := inspect(t, h, "claude"); !s.Ready() {
		t.Errorf("CLAUDE_CONFIG_DIR = %+v", s)
	}
}

func TestDuplicates(t *testing.T) {
	const block = "mine\n<!-- gentle-ai:engram-protocol -->\nx\n<!-- /gentle-ai:engram-protocol -->\n"
	for id, extra := range map[string][2]string{
		"claude":   {".claude/CLAUDE.md", "gentle-ai uninstall --agent claude-code --component engram"},
		"codex":    {".codex/AGENTS.md", "gentle-ai uninstall --agent codex --component engram"},
		"opencode": {".config/opencode/AGENTS.md", "gentle-ai uninstall --agent opencode --component engram"},
		"pi":       {".pi/agent/mcp.json", "pi mcp remove engram"},
	} {
		text := block
		if id == "pi" {
			text = `{"mcpServers":{"engram":{"command":"engram"}}}`
		}
		files := map[string]string{extra[0]: text}
		if s := inspect(t, host(t, files), id); len(s.Duplicates) != 0 {
			t.Errorf("%s without the integration has nothing twice: %+v", id, s)
		}
		for name, text := range official[id] {
			files[name] = text
		}
		s := inspect(t, host(t, files), id)
		if len(s.Duplicates) != 1 || !strings.Contains(s.Duplicates[0].Fix, extra[1]) || !strings.Contains(s.Duplicates[0].What, extra[0]) {
			t.Errorf("%s = %+v", id, s.Duplicates)
		}
	}
}

// Everything the agent reads is Engram's: the recipe renders nothing, and an MCP server
// in the project would be a second Engram.
func TestTheRecipeOnlyAsksForEngram(t *testing.T) {
	raw, err := assets.Read("catalog", "recipes/"+RecipeID+"/recipe.toml")
	if err != nil {
		t.Fatal(err)
	}
	table, err := toml.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	provides, _ := table.Table("provides")
	for _, key := range provides.Keys() {
		if key != "docs" {
			t.Errorf("the recipe provides %s", key)
		}
	}
	list, _ := table.Get("deps")
	entries, _ := list.(*toml.Table).Get("cli")
	found := map[string]schema.CliDep{}
	for _, entry := range entries.([]*toml.Table) {
		text := func(key string) string { value, _ := entry.String(key); return value }
		found[text("binary")] = schema.CliDep{VersionCheck: text("version_check"), MinVersion: text("min_version"), InstallURL: text("install_url"), Purpose: text("purpose")}
	}
	for _, want := range []schema.CliDep{Binary, JQ} {
		got := found[want.Binary]
		if got.VersionCheck != want.VersionCheck || got.MinVersion != want.MinVersion || got.InstallURL != want.InstallURL || got.Purpose != want.Purpose {
			t.Errorf("recipe.toml and engram.go disagree on %s: %+v, %+v", want.Binary, got, want)
		}
	}
}
