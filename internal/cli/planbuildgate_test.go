package cli

// `plan-build-gate` is kept only for the hooks a project installed before the
// recipe was retired: whatever it is fed, it must not block the agent.

import (
	"strings"
	"testing"
	"time"
)

func TestPlanBuildGateAllowsEverythingSilently(t *testing.T) {
	repo := flowRepo(t)
	flowWrite(t, repo, "ai-specs/ai-specs.toml", "[recipes.plan-build-flow]\nenabled = true\n\n"+
		"[recipes.plan-build-flow.config]\nmode = \"odd\"\nrequire = [\"merge\"]\n")
	t.Chdir(repo)
	// The protojson Antigravity reads; every other host reads silence.
	const allow = "{\"decision\":\"allow\"}\n"
	for _, tc := range []struct {
		name, stdin, want string
		args              []string
	}{
		{name: "a product write", stdin: flowEvent(repo, "src/app.go")},
		{name: "a canonical spec write", stdin: flowEvent(repo, "odd/specs/cap/spec.md")},
		{name: "no event", stdin: ""},
		{name: "garbage", stdin: "\x00{not json"},
		{name: "unknown flags", stdin: flowEvent(repo, "src/app.go"), args: []string{"--explain", "--root", "/nowhere", "extra"}},
		{name: "unknown format", stdin: "{}", args: []string{"--format", "nope"}},
		{name: "a format without a value", stdin: "{}", args: []string{"--format"}},
		{name: "antigravity", stdin: flowEvent(repo, "odd/specs/cap/spec.md"), args: []string{"--format", "antigravity"}, want: allow},
		{name: "antigravity with garbage", stdin: "nope", args: []string{"--format=antigravity"}, want: allow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr strings.Builder
			code := Run(append([]string{"plan-build-gate"}, tc.args...), t.TempDir(),
				strings.NewReader(tc.stdin), &stdout, &stderr)
			if code != 0 || stdout.String() != tc.want || stderr.String() != "" {
				t.Fatalf("gate = (%d, %q, %q), want (0, %q, \"\")", code, stdout.String(), stderr.String(), tc.want)
			}
		})
	}
}

func TestPlanBuildGateHelp(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		code, stdout, stderr := runChangesCLI(t, "plan-build-gate", flag)
		if code != 0 || stderr != "" || !strings.Contains(stdout, "Does nothing and exits 0") {
			t.Fatalf("%s = (%d, %q, %q), want the usage", flag, code, stdout, stderr)
		}
	}
}

// Typed in a terminal there is no event to read: the verb must not wait for the keyboard.
func TestPlanBuildGateDoesNotWaitForATerminal(t *testing.T) {
	master, terminal := openTestPTY(t)
	defer master.Close()
	defer terminal.Close()
	done := make(chan int, 1)
	home := t.TempDir()
	go func() {
		var stdout, stderr strings.Builder
		done <- Run([]string{"plan-build-gate"}, home, terminal, &stdout, &stderr)
	}()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit = %d, want 0", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("plan-build-gate waits for the keyboard")
	}
}
