// Real pseudo-terminal coverage for `ai-specs init`: it asks the project name
// and the agents, and nothing else.
package blackbox

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var initTuiPTYANSI = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

func initTuiPTYStrip(s string) string { return initTuiPTYANSI.ReplaceAllString(s, "") }

func initTuiWantHas(t *testing.T, what, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s missing %q:\n%s", what, want, text)
		}
	}
}

func initTuiWantLacks(t *testing.T, what, text string, unwanted ...string) {
	t.Helper()
	for _, bad := range unwanted {
		if strings.Contains(text, bad) {
			t.Errorf("%s must not contain %q:\n%s", what, bad, text)
		}
	}
}

// initTuiPTYRecipe is a minimal catalog recipe.toml followed by extra.
func initTuiPTYRecipe(id, name, extra string) string {
	return "[recipe]\nid = \"" + id + "\"\nname = \"" + name + "\"\n" +
		"description = \"test recipe " + id + "\"\nversion = \"1.0.0\"\n" + extra
}

// initTuiRun runs `init [args] <project>` under a pty on a project named proj
// that already has a .codex directory.
func initTuiRun(t *testing.T, stages []PTYStage, args ...string) (PTYResult, string) {
	t.Helper()
	base := TempDir(t)
	project := filepath.Join(base, "proj")
	mustMkdir(t, filepath.Join(project, ".codex"))
	res := RunPTY(t, PTYSpec{
		Argv: append(append([]string{binary, "init"}, args...), project),
		Dir:  project, Home: isolatedHomeIn(t, base, true), TmpDir: base,
		Stages: stages, Timeout: 60 * time.Second,
	})
	return res, project
}

func TestInitAsksTwoQuestionsOnATerminal(t *testing.T) {
	// Space adds claude, the first choice, to the detected codex.
	res, project := initTuiRun(t, []PTYStage{
		{Marker: "Project name", Payload: "\x01\x0bmy-app\n"},
		{Marker: "Select the agents", Payload: " \n"},
	})
	out := initTuiPTYStrip(res.Output)
	if res.Code != 0 {
		t.Fatalf("exit %d:\n%q", res.Code, out)
	}
	initTuiWantHas(t, "manifest", ReadFile(t, filepath.Join(project, "ai-specs", "ai-specs.toml")),
		`name = "my-app"`, `enabled = ["claude", "codex"]`)
	initTuiWantHas(t, "output", out, "tui:     yes", "ai-specs guide init")
	initTuiWantLacks(t, "output", out, "topology", "recipes to enable", "gateway", "vault")
}

func TestInitCtrlCWritesNothing(t *testing.T) {
	res, project := initTuiRun(t, []PTYStage{
		{Marker: "Project name", Payload: "\n"},
		{Marker: "Select the agents", Payload: "\x03"},
	})
	if res.Code != 1 {
		t.Fatalf("exit %d:\n%q", res.Code, initTuiPTYStrip(res.Output))
	}
	if _, err := os.Stat(filepath.Join(project, "ai-specs")); !os.IsNotExist(err) {
		t.Errorf("cancel wrote ai-specs/ (%v)", err)
	}
}

func TestInitWithBothFlagsAsksNothingOnATerminal(t *testing.T) {
	res, _ := initTuiRun(t, nil, "--name", "demo", "--agents", "claude")
	out := initTuiPTYStrip(res.Output)
	if res.Code != 0 {
		t.Fatalf("exit %d:\n%q", res.Code, out)
	}
	initTuiWantLacks(t, "output", out, "Project name", "Select the agents")
}
