package cli

// init's two questions and what it says afterwards, driven in process with
// scripted keys.

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/sync"
	"ai-specs.dev/ai-specs/internal/tui"
)

// scriptedWizardKeys feeds the prompts' two seams: list prompts read keys, the
// text prompt reads text events. Exhausting either is EOF, the cancel path.
type scriptedWizardKeys struct {
	keys   []tui.Key
	keyAt  int
	text   []tui.TextKey
	textAt int
}

func (s *scriptedWizardKeys) NextKey() (tui.Key, error) {
	if s.keyAt >= len(s.keys) {
		return 0, io.EOF
	}
	k := s.keys[s.keyAt]
	s.keyAt++
	return k, nil
}

func (s *scriptedWizardKeys) NextTextKey() (tui.TextKey, error) {
	if s.textAt >= len(s.text) {
		return tui.TextKey{}, io.EOF
	}
	e := s.text[s.textAt]
	s.textAt++
	return e, nil
}

func enterText() []tui.TextKey { return []tui.TextKey{{Kind: tui.TextEnter}} }

func wizardScript(text []tui.TextKey, keys ...tui.Key) *scriptedWizardKeys {
	return &scriptedWizardKeys{text: text, keys: keys}
}

// wizardTyped turns a string into text-prompt events (the Enter is separate).
func wizardTyped(s string) []tui.TextKey {
	var out []tui.TextKey
	for _, r := range s {
		out = append(out, tui.TextKey{Kind: tui.TextRune, Rune: r})
	}
	return out
}

// runInitScripted runs init --tui-capable with scripted keys on dir.
func runInitScripted(t *testing.T, dir string, keys *scriptedWizardKeys, args ...string) (int, string, string) {
	t.Helper()
	var out, errW bytes.Buffer
	rc := runInitFlow(append([]string{"init", dir}, args...), wizardTestHome(t), strings.NewReader(""), &out, &errW, "",
		func(io.Reader, io.Writer) (tui.KeySource, func(), int) { return keys, func() {}, 0 })
	return rc, out.String(), errW.String()
}

func initProject(t *testing.T, files ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		skillsWriteFile(t, filepath.Join(dir, file), "x\n")
	}
	return dir
}

func initManifestOf(t *testing.T, dir string) string {
	t.Helper()
	return readFile(t, filepath.Join(dir, "ai-specs", "ai-specs.toml"))
}

func TestInitDetectsAgentsFromTheRepositoryOnly(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if got := detectInitAgents(initProject(t)); got != nil {
		t.Errorf("empty project detected %v", got)
	}
	cases := map[string]string{
		".claude/x": "claude", "CLAUDE.md": "claude", ".cursorrules": "cursor", ".cursor/x": "cursor",
		"opencode.json": "opencode", ".opencode/x": "opencode", ".codex/x": "codex", ".gemini/x": "gemini",
		"GEMINI.md": "gemini", ".github/copilot-instructions.md": "copilot", ".pi/x": "pi", ".omp/x": "omp",
		".agents/plugins/x": "antigravity",
	}
	for file, agent := range cases {
		if got := detectInitAgents(initProject(t, file)); !slices.Equal(got, []string{agent}) {
			t.Errorf("%s detected %v, want [%s]", file, got, agent)
		}
	}
	// Every supported agent has a sign and a platform row.
	for _, agent := range sync.SupportedAgents {
		if len(initAgentSigns[agent]) == 0 {
			t.Errorf("no repository sign for %s", agent)
		}
	}
}

func TestInitAsksNameAndAgentsOnly(t *testing.T) {
	dir := initProject(t, ".codex/config.toml")
	text := append([]tui.TextKey{{Kind: tui.TextLineStart}, {Kind: tui.TextKillToEnd}}, wizardTyped("brand")...)
	// One Enter for the list: a third prompt would hit EOF and cancel.
	rc, out, errW := runInitScripted(t, dir, wizardScript(append(text, enterText()...), tui.KeyEnter), "--tui")
	if rc != 0 {
		t.Fatalf("exit = %d; stderr=%q\n%s", rc, errW, out)
	}
	manifest := initManifestOf(t, dir)
	for _, want := range []string{`name = "brand"`, `enabled = ["codex"]`} {
		if !strings.Contains(manifest, want) {
			t.Errorf("manifest lacks %s:\n%s", want, manifest)
		}
	}
	for _, unwanted := range []string{"topology", "recipes to enable", "gateway", "vault"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("output mentions %q:\n%s", unwanted, out)
		}
	}
	if !strings.Contains(out, "Next: open your agent in this folder and tell it: run `ai-specs guide init` and follow it") {
		t.Errorf("no next step:\n%s", out)
	}
}

func TestInitWithNoAgentPickedSaysSo(t *testing.T) {
	dir := initProject(t)
	rc, out, _ := runInitScripted(t, dir, wizardScript(enterText(), tui.KeyEnter), "--tui")
	if rc != 0 || !strings.Contains(out, "sync prepares nothing until [agents].enabled") {
		t.Fatalf("exit = %d, output:\n%s", rc, out)
	}
	if manifest := initManifestOf(t, dir); !strings.Contains(manifest, "enabled = []") {
		t.Errorf("manifest:\n%s", manifest)
	}
}

func TestInitCancelWritesNothing(t *testing.T) {
	for name, keys := range map[string]*scriptedWizardKeys{
		"at the name":   wizardScript(nil),
		"at the agents": wizardScript(enterText()),
	} {
		t.Run(name, func(t *testing.T) {
			dir := initProject(t)
			rc, _, errW := runInitScripted(t, dir, keys, "--tui")
			if rc != 1 || !strings.Contains(errW, "ai-specs init: cancelled") {
				t.Fatalf("exit = %d, stderr=%q", rc, errW)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Errorf("cancel wrote %v", entries)
			}
		})
	}
}

func TestInitAgentsFlag(t *testing.T) {
	dir := initProject(t)
	rc, _, errW := runInitScripted(t, dir, wizardScript(nil), "--agents=claude, codex,claude")
	if rc != 0 {
		t.Fatalf("exit = %d, stderr=%q", rc, errW)
	}
	if manifest := initManifestOf(t, dir); !strings.Contains(manifest, `enabled = ["claude", "codex"]`) {
		t.Errorf("manifest:\n%s", manifest)
	}

	for _, args := range [][]string{{"--agents", "claude,vim"}, {"--agents="}, {"--agents"}, {"--agents", "claude,"}} {
		dir := initProject(t)
		rc, _, errW := runInitArgs(t, "", append([]string{dir}, args...)...)
		if rc != 2 || !strings.Contains(errW, strings.Join(sync.SupportedAgents, ", ")) {
			t.Errorf("%v: exit = %d, stderr=%q", args, rc, errW)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Errorf("%v wrote %v", args, entries)
		}
	}
}

func TestInitWithoutQuestionsNamesTheDefaultAgents(t *testing.T) {
	dir := initProject(t)
	_, out, _ := runInitScripted(t, dir, wizardScript(nil), "--no-tui")
	if !strings.Contains(out, "agents: claude, cursor, opencode (default; choose with --agents a,b)") {
		t.Errorf("output:\n%s", out)
	}
}

func TestInitSaysWhatItDidNotApplyToAnExistingManifest(t *testing.T) {
	dir := initProject(t)
	const user = "[project]\nname = \"keepme\"\n"
	skillsWriteFile(t, filepath.Join(dir, "ai-specs", "ai-specs.toml"), user)
	rc, out, errW := runInitScripted(t, dir, wizardScript(nil), "--name", "other", "--agents", "claude")
	if rc != 0 {
		t.Fatalf("exit = %d, stderr=%q", rc, errW)
	}
	for _, want := range []string{"--name not applied: edit [project].name", "--agents not applied: edit [agents].enabled"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if got := initManifestOf(t, dir); got != user {
		t.Errorf("manifest changed:\n%s", got)
	}
}

func TestInitTellsTheTruthAboutInstructionFiles(t *testing.T) {
	dir := initProject(t, "AGENTS.md", "CLAUDE.md", "GEMINI.md")
	_, out, _ := runInitScripted(t, dir, wizardScript(nil), "--agents", "claude,codex")
	if strings.Contains(out, "render AGENTS.md") || !strings.Contains(out, "keep   AGENTS.md") {
		t.Errorf("a preserved AGENTS.md must be reported as kept:\n%s", out)
	}
	if !strings.Contains(out, "CLAUDE.md is a regular file: `ai-specs sync` stops there") {
		t.Errorf("no CLAUDE.md warning:\n%s", out)
	}
	if strings.Contains(out, "GEMINI.md is") {
		t.Errorf("warned about a file of an agent that is not enabled:\n%s", out)
	}

	clean := initProject(t)
	if err := os.Symlink("AGENTS.md", filepath.Join(clean, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	_, out, _ = runInitScripted(t, clean, wizardScript(nil), "--agents", "claude")
	if !strings.Contains(out, "render AGENTS.md (baseline brief)") || strings.Contains(out, "is a regular file") {
		t.Errorf("fresh project with a CLAUDE.md link:\n%s", out)
	}
}
