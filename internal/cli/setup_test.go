package cli

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/machine"
	"ai-specs.dev/ai-specs/internal/tui"
)

type scriptedSetupKeys []tui.Key

func (k *scriptedSetupKeys) NextKey() (tui.Key, error) {
	if len(*k) == 0 {
		return 0, io.EOF
	}
	key := (*k)[0]
	*k = (*k)[1:]
	return key, nil
}

func isolateSetup(t *testing.T) (aiHome, userHome string) {
	t.Helper()
	userHome = t.TempDir()
	t.Setenv("HOME", userHome)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	return filepath.Join(userHome, ".ai-specs"), userHome
}

func TestSetupWithoutATerminal(t *testing.T) {
	aiHome, userHome := isolateSetup(t)
	call := func(args ...string) (int, string) {
		var out strings.Builder
		code := Run(append([]string{"setup"}, args...), aiHome, strings.NewReader(""), &out, &out)
		return code, out.String()
	}
	if code, out := call(); code != 2 || !strings.Contains(out, "--agents") {
		t.Errorf("bare setup: %d %s", code, out)
	}
	if code, out := call("--agents", "claude,nope"); code != 2 || !strings.Contains(out, "antigravity") {
		t.Errorf("unknown agent: %d %s", code, out)
	}
	if code, out := call("--refresh"); code != 0 || out != "" {
		t.Errorf("refresh before any setup must be silent: %d %q", code, out)
	}
	if _, err := os.Stat(aiHome); !os.IsNotExist(err) {
		t.Fatal("a refused call wrote something")
	}
	if code, out := call("--agents", "claude,pi"); code != 0 || !strings.Contains(out, "/skill:ai-specs init") {
		t.Fatalf("setup: %d %s", code, out)
	}
	skill, err := os.ReadFile(filepath.Join(userHome, ".claude", "skills", "ai-specs", "SKILL.md"))
	if err != nil || !strings.Contains(string(skill), "name: ai-specs") {
		t.Fatalf("the embedded skill was not installed: %v", err)
	}
	if code, out := call("--list"); code != 0 || !strings.Contains(out, "current") {
		t.Errorf("list: %d %s", code, out)
	}
	if code, out := call("--agents=none"); code != 0 {
		t.Fatalf("none: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(userHome, ".pi", "agent", "skills", "ai-specs")); !os.IsNotExist(err) {
		t.Error("none left a copy")
	}
}

func TestSetupListStartsUncheckedAndThenShowsTheChoice(t *testing.T) {
	aiHome, userHome := isolateSetup(t)
	for _, dir := range []string{".claude", ".cursor"} {
		if err := os.MkdirAll(filepath.Join(userHome, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env, err := machine.NewEnv(aiHome)
	if err != nil {
		t.Fatal(err)
	}
	pick := func(keys ...tui.Key) ([]string, bool, string) {
		var out strings.Builder
		source := scriptedSetupKeys(keys)
		chosen, picked, err := pickSetupAgents(env, &source, &out)
		if err != nil {
			t.Fatal(err)
		}
		return chosen, picked, out.String()
	}
	chosen, picked, out := pick(tui.KeyEnter)
	if !picked || len(chosen) != 0 || !strings.Contains(out, "~/.cursor/skills") || strings.Contains(out, "codex") {
		t.Fatalf("first time = %v %v\n%s", chosen, picked, out)
	}
	// An agent that is chosen stays in the list after it is gone from the machine.
	if err := machine.Apply(env, []string{"gemini"}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(userHome, ".gemini")); err != nil {
		t.Fatal(err)
	}
	if chosen, _, out := pick(tui.KeyEnter); !slices.Equal(chosen, []string{"gemini"}) {
		t.Fatalf("later = %v\n%s", chosen, out)
	}
	if _, picked, _ := pick(tui.KeyEscape); picked {
		t.Error("escape must cancel")
	}
}
