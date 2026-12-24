//go:build darwin || linux

package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/machine"
	"ai-specs.dev/ai-specs/internal/tui"
)

// fakeEngram writes, like the real installer, what each agent needs, and logs its calls.
const fakeEngram = `#!/bin/sh
if [ "$1" = version ]; then echo "engram $ENGRAM_FAKE_VERSION"; exit 0; fi
echo "$*" >>"$HOME/calls"
[ "$2" != "$ENGRAM_FAKE_FAILS" ] || { echo "no network" >&2; exit 1; }
case "$2" in
claude-code)
    mkdir -p "$HOME/.claude"
    echo '{"enabledPlugins":{"engram@engram":true},"permissions":{"allow":["mcp__engram__mem_save"]}}' >"$HOME/.claude/settings.json"
    echo '{"mcpServers":{"engram":{}}}' >"$HOME/.claude.json" ;;
pi)
    mkdir -p "$HOME/.pi/agent"
    echo '{"packages":["npm:gentle-engram@0.10.0"]}' >"$HOME/.pi/agent/settings.json" ;;
codex)
    mkdir -p "$HOME/.codex"
    [ -z "$ENGRAM_FAKE_INTERRUPT" ] || { kill -INT $PPID; sleep 0.2; }
    printf '[mcp_servers.engram]\ncommand = "x"\n[plugins."engram@engram"]\nenabled = true\n' >"$HOME/.codex/config.toml" ;;
esac
`

func memoryMachine(t *testing.T, version string) (aiHome, userHome string) {
	t.Helper()
	aiHome, userHome = isolateSetup(t)
	for _, name := range []string{"CODEX_HOME", "PI_CODING_AGENT_DIR", "ENGRAM_FAKE_FAILS", "ENGRAM_FAKE_INTERRUPT"} {
		t.Setenv(name, "")
	}
	t.Setenv("ENGRAM_FAKE_VERSION", version)
	bin := t.TempDir()
	for name, text := range map[string]string{"engram": fakeEngram, "jq": "#!/bin/sh\necho jq-1.8\n"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	return aiHome, userHome
}

func memorySetup(aiHome string, args ...string) (int, string) {
	var out strings.Builder
	code := Run(append([]string{"setup"}, args...), aiHome, strings.NewReader(""), &out, &out)
	return code, out.String()
}

func TestSetupMemoryRunsEngramsInstallerOnce(t *testing.T) {
	aiHome, userHome := memoryMachine(t, "3.9.0")
	code, out := memorySetup(aiHome, "--memory", "claude,codex,claude")
	if code != 0 || !strings.Contains(out, "set up in claude, codex") || !strings.Contains(out, "/hooks") {
		t.Fatalf("first: %d %s", code, out)
	}
	if code, out := memorySetup(aiHome, "--memory=claude,pi"); code != 0 || !strings.Contains(out, "already set up in claude") || strings.Contains(out, "/hooks") {
		t.Fatalf("second: %d %s", code, out)
	}
	calls, _ := os.ReadFile(filepath.Join(userHome, "calls"))
	if want := "setup claude-code --allow-memory-writes\nsetup codex\nsetup pi\n"; string(calls) != want {
		t.Errorf("calls = %q, want %q", calls, want)
	}
	// The skill is another question: --memory alone answers nothing about it.
	if machine.Answered(aiHome) {
		t.Error("--memory recorded a choice of skill")
	}
	if code, out := memorySetup(aiHome, "--list"); code != 0 || !strings.Contains(out, "MEMORY") {
		t.Errorf("list: %d %s", code, out)
	}
}

func TestSetupMemoryRefusesAndReports(t *testing.T) {
	for _, tc := range []struct {
		name, version, fails, agents string
		code                         int
		want                         string
		calls                        bool
	}{
		{"no hooks for it", "3.9.0", "", "claude,cursor", 2, "Engram has no hooks for 'cursor'", false},
		{"an old engram stays", "3.7.2", "", "claude", 1, "engram is your own copy: update it, or remove it", false},
		{"one agent fails, the next goes on", "3.9.0", "claude-code", "claude,pi", 1, "set up in pi", true},
		{"finished without doing it", "3.9.0", "", "opencode", 1, "finished without the plugin, the MCP server", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			aiHome, userHome := memoryMachine(t, tc.version)
			t.Setenv("ENGRAM_FAKE_FAILS", tc.fails)
			code, out := memorySetup(aiHome, "--memory", tc.agents)
			if code != tc.code || !strings.Contains(out, tc.want) {
				t.Errorf("%d %s", code, out)
			}
			if _, err := os.Stat(filepath.Join(userHome, "calls")); (err == nil) != tc.calls {
				t.Errorf("installer called = %v, want %v", err == nil, tc.calls)
			}
		})
	}
}

func TestSetupMemoryKeepsWhatTheInstallerDrops(t *testing.T) {
	const mine = "model_instructions_file = \"/h/mine.md\"\n"
	for _, interrupt := range []string{"", "1"} {
		aiHome, userHome := memoryMachine(t, "3.9.0")
		t.Setenv("ENGRAM_FAKE_INTERRUPT", interrupt)
		path := filepath.Join(userHome, ".codex", "config.toml")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(mine), 0o644); err != nil {
			t.Fatal(err)
		}
		code, out := memorySetup(aiHome, "--memory", "codex,pi")
		if !strings.Contains(out, "Kept as you had it: model_instructions_file") || !strings.Contains(out, "Your files from before are in") {
			t.Errorf("%s", out)
		}
		if text, _ := os.ReadFile(path); !strings.HasPrefix(string(text), mine) || !strings.Contains(string(text), "engram@engram") {
			t.Errorf("config.toml = %s", text)
		}
		copies, _ := filepath.Glob(filepath.Join(aiHome, "memory-backup", "*", "codex", "config.toml"))
		if len(copies) != 1 {
			t.Errorf("copies = %v", copies)
		}
		calls, _ := os.ReadFile(filepath.Join(userHome, "calls"))
		if (interrupt != "") != strings.Contains(out, "interrupted, so pi") {
			t.Errorf("interrupt %q: %s", interrupt, out)
		}
		if stopped := !strings.Contains(string(calls), "setup pi"); stopped != (interrupt != "") || (code != 0) != stopped {
			t.Errorf("interrupt %q: code %d, calls %s", interrupt, code, calls)
		}
	}
}

func TestSetupMemorySaysHowToSolveAClaudeServerOfYourOwn(t *testing.T) {
	aiHome, userHome := memoryMachine(t, "3.9.0")
	t.Setenv("ENGRAM_FAKE_FAILS", "claude-code")
	const fix = "claude mcp remove engram --scope user"
	if _, out := memorySetup(aiHome, "--memory", "claude"); strings.Contains(out, fix) {
		t.Errorf("without a server: %s", out)
	}
	if err := os.WriteFile(filepath.Join(userHome, ".claude.json"), []byte(`{"mcpServers":{"engram":{"command":"/opt/w"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := memorySetup(aiHome, "--memory", "claude"); code != 1 || !strings.Contains(out, fix) {
		t.Errorf("%d %s", code, out)
	}
}

func TestSetupMemoryOutsideThePATH(t *testing.T) {
	for _, tc := range []struct {
		version string
		code    int
		want    string
	}{
		{"3.9.0", 0, "Engram's hooks fail until it is on PATH"},
		{"3.7.2", 1, "your engram is 3.7.2"},
	} {
		aiHome, userHome := memoryMachine(t, tc.version)
		bin := filepath.Join(userHome, ".local", "bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bin, "engram"), []byte(fakeEngram), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", "/usr/bin:/bin")
		if code, out := memorySetup(aiHome, "--memory", "pi"); code != tc.code || !strings.Contains(out, tc.want) {
			t.Errorf("%s: %d %s", tc.version, code, out)
		}
		if path := os.Getenv("PATH"); path != "/usr/bin:/bin" {
			t.Errorf("PATH stayed changed: %s", path)
		}
	}
}

func TestDepsInstallKnowsTheEngramSetupNeeds(t *testing.T) {
	aiHome, _ := memoryMachine(t, "3.7.2")
	var out strings.Builder
	if code := Run([]string{"deps", "install", "engram", "--yes"}, aiHome, strings.NewReader(""), &out, &out); code != 1 || !strings.Contains(out.String(), "is your own copy") || strings.Contains(out.String(), "installed at") {
		t.Errorf("%d %s", code, out.String())
	}
}

func TestSetupMemoryWarnsAboutASecondEngram(t *testing.T) {
	aiHome, userHome := memoryMachine(t, "3.9.0")
	path := filepath.Join(userHome, ".pi", "agent", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const mine = `{"mcpServers":{"engram":{"command":"engram"}}}`
	if err := os.WriteFile(path, []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := memorySetup(aiHome, "--memory", "pi"); code != 0 || !strings.Contains(out, "pi mcp remove engram") {
		t.Errorf("%d %s", code, out)
	}
	if left, _ := os.ReadFile(path); string(left) != mine {
		t.Errorf("the user's file changed: %s", left)
	}
}

func TestMemoryQuestionStartsUncheckedAndSaysWhatAYesMeans(t *testing.T) {
	aiHome, userHome := memoryMachine(t, "3.9.0")
	for _, dir := range []string{".claude", ".pi", ".cursor"} {
		if err := os.MkdirAll(filepath.Join(userHome, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env, err := machine.NewEnv(aiHome)
	if err != nil {
		t.Fatal(err)
	}
	pick := func(keys ...tui.Key) ([]string, string) {
		var out strings.Builder
		source := scriptedSetupKeys(keys)
		return pickMemoryAgents(env, &source, &out), out.String()
	}
	chosen, out := pick(tui.KeyEnter)
	if len(chosen) != 0 || strings.Contains(out, "cursor") {
		t.Errorf("enter chose %v\n%s", chosen, out)
	}
	for _, said := range []string{"every\n    repository", "Your prompts", "without asking each time", "edits the configuration", "installed if it is missing"} {
		if !strings.Contains(out, said) {
			t.Errorf("the question does not say %q:\n%s", said, out)
		}
	}
	if chosen, _ := pick(tui.KeySpace, tui.KeyEnter); !slices.Equal(chosen, []string{"claude"}) {
		t.Errorf("space chose %v", chosen)
	}
	if code, out := memorySetup(aiHome, "--memory", "claude,pi"); code != 0 {
		t.Fatal(out)
	}
	if chosen, out := pick(tui.KeySpace, tui.KeyEnter); chosen != nil || !strings.Contains(out, "already set up in claude, pi") || strings.Contains(out, "Your prompts") {
		t.Errorf("with everything there = %v\n%s", chosen, out)
	}
}
