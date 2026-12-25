package sync

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/deps"
	"ai-specs.dev/ai-specs/internal/obsidian"
	"ai-specs.dev/ai-specs/internal/schema"
)

func TestHostNeedsLine(t *testing.T) {
	if line := hostNeedsLine([]deps.Need{{Binary: "git", State: deps.StateOK}}, t.TempDir()); line != "" {
		t.Errorf("line = %q, want none", line)
	}
	line := hostNeedsLine([]deps.Need{
		{Binary: "git", State: deps.StateTooOld, Result: deps.Result{Version: "2.1"}, Recipes: []string{"a", "b"},
			Dep: &schema.CliDep{Binary: "git", MinVersion: "2.31"}},
		{Binary: "Chromium", State: deps.StateMissing, Recipes: []string{"playwright-ui-flow"},
			Browser: &deps.BrowserNeed{Install: []string{"npx"}}},
	}, t.TempDir())
	want := "  ! host needs: git too old: 2.1 < 2.31 (a, b); Chromium missing (playwright-ui-flow). Run: ai-specs deps install"
	if line != want || strings.Contains(line, "\n") {
		t.Errorf("line = %q, want %q", line, want)
	}
	line = hostNeedsLine([]deps.Need{{Binary: "npx", State: deps.StateMissing, Recipes: []string{"a"},
		Dep: &schema.CliDep{Binary: "npx"}}}, t.TempDir())
	if !strings.HasSuffix(line, "Run: ai-specs deps") {
		t.Errorf("line = %q, want the listing command", line)
	}
}

func TestDescribeObsidianTellsTheCausesApart(t *testing.T) {
	defer func(old func() obsidian.Host) { obsidianHost = old }(obsidianHost)
	for _, tc := range []struct {
		name, onPath string
		files        []string
		want         string
	}{
		{name: "no app", want: deps.StateMissing},
		{name: "app with its command unregistered", files: []string{"/opt/Obsidian", "/opt/Obsidian/obsidian-cli"}, want: "not registered"},
		{name: "used before, command unregistered", files: []string{"/h/.config/obsidian"}, want: "not registered"},
		{name: "old app", files: []string{"/opt/Obsidian"}, want: "without CLI"},
		{name: "desktop binary on PATH", onPath: "/opt/Obsidian/obsidian", files: []string{"/opt/Obsidian/resources/obsidian.asar"}, want: "without CLI"},
		{name: "registered", onPath: "/usr/local/bin/obsidian", want: deps.StateOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obsidianHost = func() obsidian.Host {
				return obsidian.Host{GOOS: "linux", Home: "/h",
					Look: func(string) (string, error) {
						if tc.onPath == "" {
							return "", exec.ErrNotFound
						}
						return tc.onPath, nil
					},
					Exists: func(path string) bool {
						for _, f := range tc.files {
							if filepath.Clean(path) == f {
								return true
							}
						}
						return false
					}}
			}
			need := deps.Need{Binary: "obsidian", State: deps.StateMissing}
			describeObsidian(&need)
			if need.State != tc.want || (need.Advice == "") != (tc.want == deps.StateOK) {
				t.Errorf("need = %+v, want state %q", need, tc.want)
			}
		})
	}
}

func TestMemoryLineOnlySpeaksForTheRecipe(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PI_CODING_AGENT_DIR", "")
	write := func(path, text string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	manifest := filepath.Join(root, "ai-specs", "ai-specs.toml")
	const agents = "[agents]\nenabled = ['pi', 'cursor']\n"
	write(manifest, agents)
	if line := memoryLine(root); line != "" {
		t.Errorf("recipe off: %q", line)
	}
	write(manifest, agents+"[recipes.engram-memory]\nenabled = true\n")
	if line := memoryLine(root); line != "  ! Engram memory is not set up for you in: pi. Run: ai-specs setup" {
		t.Errorf("not set up: %q", line)
	}
	write(filepath.Join(home, ".pi", "agent", "settings.json"), `{"packages":["npm:gentle-engram"]}`)
	if line := memoryLine(root); line != "" {
		t.Errorf("set up: %q", line)
	}
}
