package engram

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// run guards the agent, plays the installer by writing after, and restores.
func run(t *testing.T, id string, before, after map[string]string) (h Host, g *Guard, kept []string, err error) {
	t.Helper()
	h = host(t, before)
	agent, _ := Find(id)
	g, err = h.Guard(agent, filepath.Join(h.Home, "backup"))
	if err != nil {
		return h, nil, nil, err
	}
	for name, text := range after {
		path := filepath.Join(h.Home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	kept, err = g.Restore()
	return h, g, kept, err
}

func read(t *testing.T, h Host, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(h.Home, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

const (
	codexConfig = ".codex/config.toml"
	factory     = "[mcp_servers.engram]\ncommand = \"/x/engram\"\nargs = [\"mcp\", \"--tools=agent\"]\n"
	added       = "\n[plugins.\"engram@engram\"]\nenabled = true\n"
)

func TestGuardKeepsCodexSettings(t *testing.T) {
	const wrapper = "[mcp_servers.engram] # mine\ncommand = \"/opt/my-wrapper/engram\"\nargs = [\"mcp\", \"--project=work\"]\n# about docs\n"
	for _, tc := range []struct{ name, before, after, want, kept string }{
		{"instructions of their own",
			"# top\nmodel_instructions_file = \"/h/mine.md\" # why\nmodel = \"gpt-5\"\nexperimental_compact_prompt_file = \"compact.md\"\n",
			"# top\nmodel = \"gpt-5\"\n\n" + factory + added,
			"# top\nmodel_instructions_file = \"/h/mine.md\" # why\nmodel = \"gpt-5\"\nexperimental_compact_prompt_file = \"compact.md\"\n\n" + factory + added,
			"model_instructions_file, experimental_compact_prompt_file"},
		{"a server of their own",
			"model = \"gpt-5\"\n\n" + wrapper + "[mcp_servers.docs]\nurl = \"u\"\n",
			"model = \"gpt-5\"\n\n[mcp_servers.docs]\nurl = \"u\"\n\n" + factory + added,
			"model = \"gpt-5\"\n\n[mcp_servers.docs]\nurl = \"u\"\n\n" + wrapper + added,
			"[mcp_servers.engram]"},
		{"a server with its variables",
			wrapper + "[mcp_servers.engram.env]\nA = \"1\"\n",
			"[mcp_servers.engram.env]\nA = \"1\"\n\n" + factory + added,
			"[mcp_servers.engram.env]\nA = \"1\"\n\n" + wrapper + added,
			"[mcp_servers.engram]"},
		{"one override is an old Engram's",
			"model_instructions_file = \"HOME/.codex/engram-instructions.md\"\nexperimental_compact_prompt_file = '/h/mine.md'\n",
			factory + added,
			"experimental_compact_prompt_file = '/h/mine.md'\n" + factory + added,
			"experimental_compact_prompt_file"},
		{"both are", "model_instructions_file = \"engram-instructions.md\"\nexperimental_compact_prompt_file = \"~/.codex/engram-compact-prompt.md\"\n",
			factory + added, factory + added, ""},
		{"nothing at risk", "model = \"gpt-5\"\n", "model = \"gpt-5\"\n\n" + factory + added, "model = \"gpt-5\"\n\n" + factory + added, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The home is not known until it exists, so the file is written again.
			h := host(t, nil)
			before := strings.ReplaceAll(tc.before, "HOME", h.Home)
			if err := os.MkdirAll(h.codex(), 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(h.Home, codexConfig)
			if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
				t.Fatal(err)
			}
			agent, _ := Find("codex")
			g, err := h.Guard(agent, filepath.Join(h.Home, "backup"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.after), 0o600); err != nil {
				t.Fatal(err)
			}
			kept, err := g.Restore()
			if err != nil {
				t.Fatal(err)
			}
			if got := read(t, h, codexConfig); got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
			if got := strings.ReplaceAll(strings.Join(kept, ", "), " in "+path, ""); got != tc.kept {
				t.Errorf("kept %q, want %q", got, tc.kept)
			}
			if got := read(t, h, "backup/config.toml"); got != before {
				t.Errorf("backup = %s", got)
			}
			if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
				t.Errorf("mode = %v", info.Mode())
			}
		})
	}
}

func TestGuardPutsCodexBackWhenItCannotJoin(t *testing.T) {
	// The first line of the array reads as a header, so the setting after it is missed.
	const before = "list = [\n[\"a\"],\n]\nmodel_instructions_file = \"/h/mine.md\"\n"
	h, g, _, err := run(t, "codex", map[string]string{codexConfig: before}, map[string]string{codexConfig: "list = 1\n" + factory})
	if err == nil || !strings.Contains(err.Error(), "model_instructions_file") {
		t.Errorf("err = %v", err)
	}
	if got := read(t, h, codexConfig); got != before {
		t.Errorf("file = %s", got)
	}
	if g.Backup == "" {
		t.Error("the copy is gone")
	}
	if _, _, _, err := run(t, "codex", map[string]string{codexConfig: "a = = 1\n"}, nil); err == nil {
		t.Error("the installer would run on a file that cannot be read")
	}
}

func TestGuardKeepsOpenCodeSettings(t *testing.T) {
	const (
		tui    = "{\n  // mine\n  \"theme\": \"x\",\n  \"plugin\": [\"a\",],\n}\n"
		server = "{\n  // \"engram\": no\n  \"mcp\": {\"engram\": {\"type\": \"local\", \"command\": [\"/opt/wrapper\", \"mcp\"]}},\n}\n"
		plain  = "{ // \"mcp\": {\"engram\": 1}\n}\n"
	)
	h, g, kept, err := run(t, "opencode",
		map[string]string{".config/opencode/tui.jsonc": tui, ".config/opencode/opencode.jsonc": server},
		map[string]string{".config/opencode/tui.jsonc": "{}", ".config/opencode/opencode.jsonc": strings.Replace(server, "/opt/wrapper", "/x/engram", 1)})
	if err != nil || len(kept) != 2 || !strings.Contains(strings.Join(kept, "\n"), "opencode-subagent-statusline") {
		t.Errorf("kept %v, %v", kept, err)
	}
	if read(t, h, ".config/opencode/tui.jsonc") != tui || read(t, h, ".config/opencode/opencode.jsonc") != server {
		t.Error("the user's files changed")
	}
	if g.Backup != "" {
		t.Error("nothing changed, and the copies stayed")
	}
	if _, err := os.Stat(filepath.Join(h.Home, "backup")); err == nil {
		t.Error("the copies stayed")
	}

	const with = "{ \"mcp\": {\"engram\": {}} // \"mcp\": {\"engram\": 1}\n}\n"
	h, g, kept, err = run(t, "opencode", map[string]string{".config/opencode/opencode.jsonc": plain},
		map[string]string{".config/opencode/opencode.jsonc": with, ".config/opencode/tui.json": "{}"})
	if err != nil || len(kept) != 0 || g.Backup == "" || read(t, h, ".config/opencode/opencode.jsonc") != with || read(t, h, ".config/opencode/tui.json") != "{}" {
		t.Errorf("a new server did not stay: %v %v", kept, err)
	}
}
