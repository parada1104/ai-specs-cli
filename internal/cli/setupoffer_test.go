//go:build darwin || linux

package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-specs.dev/ai-specs/internal/machine"
)

// upgradedMachine is a standard installation where setup never ran, with claude on it.
func upgradedMachine(t *testing.T) (aiHome, userHome string) {
	t.Helper()
	aiHome, userHome = isolateSetup(t)
	t.Setenv("AI_SPECS_NO_SETUP", "")
	for _, name := range agentVars {
		t.Setenv(name, "")
	}
	for _, dir := range []string{aiHome, filepath.Join(userHome, ".claude")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return aiHome, userHome
}

func TestSetupIsOfferedOnlyInCommandsAPersonTypes(t *testing.T) {
	aiHome, userHome := upgradedMachine(t)
	decide := func(terminal bool, args ...string) setupOffer {
		return decideSetupOffer(Route(args).kind, args, aiHome, terminal)
	}
	for _, line := range []string{"sync", "init", "doctor", "upgrade", "hub", "configure-recipes", "recipe add x", "recipe remove x", "recipe list"} {
		if got := decide(true, strings.Fields(line)...); got != offerList {
			t.Errorf("%s on a terminal = %v, want the list", line, got)
		}
	}
	for _, line := range []string{"version", "help", "setup", "guide init", "brief check", "worktree-gate", "plan-build-gate", "tracker-card-gate",
		"worktree-cleanup", "changes prepush", "changes status", "mcp run x", "mcp vault-fs", "hook field", "recipe configure x", "recipe init x",
		"sync-agent", "gates premerge", "sync --help", "sync --worktree-bootstrap", "init -h", "upgrade --dry-run", "doctor --json", "nope"} {
		args := strings.Fields(line)
		if a, b := decide(true, args...), decide(false, args...); a != offerNothing || b != offerNothing {
			t.Errorf("%s = %v on a terminal and %v without, want nothing", line, a, b)
		}
	}
	for line, want := range map[string]setupOffer{"sync": offerHint, "init": offerHint, "doctor": offerHint, "upgrade": offerNothing, "recipe list": offerNothing} {
		if got := decide(false, strings.Fields(line)...); got != want {
			t.Errorf("%s without a terminal = %v, want %v", line, got, want)
		}
	}
	for _, name := range agentVars {
		t.Setenv(name, "1")
		if got := decide(true, "sync"); got != offerHint {
			t.Errorf("inside an agent (%s) = %v, want the hint", name, got)
		}
		t.Setenv(name, "")
	}
	t.Setenv("AI_SPECS_NO_SETUP", "1")
	if a, b := decide(true, "sync"), decide(false, "sync"); a != offerNothing || b != offerNothing {
		t.Errorf("AI_SPECS_NO_SETUP=1: %v %v", a, b)
	}
	t.Setenv("AI_SPECS_NO_SETUP", "")
	if got := decideSetupOffer(routeSync, []string{"sync"}, t.TempDir(), true); got != offerNothing {
		t.Errorf("another checkout = %v, want nothing", got)
	}
	if err := os.Remove(filepath.Join(userHome, ".claude")); err != nil {
		t.Fatal(err)
	}
	if got := decide(true, "sync"); got != offerNothing {
		t.Errorf("no agent on the machine = %v, want nothing", got)
	}
}

// The real verb on a real terminal: the list, then the command.
func TestSetupIsAskedOnce(t *testing.T) {
	for _, tc := range []struct {
		name, keys string
		wait       time.Duration
		want       string
		skill      bool
		again      setupOffer
		stopped    bool
	}{
		{"claude chosen", " \r", time.Minute, "/ai-specs init", true, offerNothing, false},
		{"none chosen", "\r", time.Minute, "No agent has the ai-specs skill", false, offerNothing, false},
		{"esc", "\x1b", time.Minute, "Nothing changed", false, offerNothing, false},
		{"ctrl-c", "\x03", time.Minute, "recipe list", false, offerList, true},
		{"nobody there", "", time.Second, "No answer", false, offerList, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			aiHome, userHome := upgradedMachine(t)
			saved := setupWait
			setupWait = tc.wait
			t.Cleanup(func() { setupWait = saved })
			master, slave := openTestPTY(t)
			defer master.Close()
			output := make(chan string, 1)
			go func() {
				var text strings.Builder
				buf := make([]byte, 4096)
				sent := false
				for {
					n, err := master.Read(buf)
					text.Write(buf[:n])
					if !sent && strings.Contains(text.String(), "~/.claude/skills") {
						sent = true
						_, _ = io.WriteString(master, tc.keys)
					}
					if err != nil || strings.Contains(text.String(), "COMMAND-DONE") {
						output <- text.String()
						return
					}
				}
			}()
			args := []string{"recipe", "list", t.TempDir()}
			code := Run(args, aiHome, slave, slave, slave)
			_, _ = io.WriteString(slave, "COMMAND-DONE")
			out := <-output
			slave.Close()
			if !strings.Contains(out, tc.want) {
				t.Errorf("lacks %q (exit %d):\n%s", tc.want, code, out)
			}
			if (code == exitInterrupted) != tc.stopped || strings.Contains(out, "Project not initialized") == tc.stopped {
				t.Errorf("exit %d, want the command to run unless Ctrl-C stopped it:\n%s", code, out)
			}
			_, err := os.Stat(filepath.Join(userHome, ".claude", "skills", "ai-specs", "SKILL.md"))
			if (err == nil) != tc.skill {
				t.Errorf("skill installed = %v, want %v", err == nil, tc.skill)
			}
			if got := decideSetupOffer(routeSync, []string{"sync"}, aiHome, true); got != tc.again {
				t.Errorf("the next command = %v, want %v", got, tc.again)
			}
		})
	}
}

func TestDecliningNeverErasesAnAnswer(t *testing.T) {
	aiHome, _ := upgradedMachine(t)
	env, err := machine.NewEnv(aiHome)
	if err != nil {
		t.Fatal(err)
	}
	if err := machine.Apply(env, []string{"claude"}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := machine.Decline(env); err != nil {
		t.Fatal(err)
	}
	if uses, _ := machine.Installed(env); len(uses) != 1 {
		t.Errorf("cancelling a later setup lost the choice: %v", uses)
	}
}
