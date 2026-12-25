package cli

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	assets "ai-specs.dev/ai-specs"
)

func guideRun(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	rc := runGuide(args, briefHome(t), &out, &errOut)
	return rc, out.String(), errOut.String()
}

func TestGuideListsEveryTopicItServes(t *testing.T) {
	templates, err := assets.FS("templates")
	if err != nil {
		t.Fatal(err)
	}
	files, err := fs.Glob(templates, "guides/*.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(guideTopics) {
		t.Errorf("%d guide files, %d topics", len(files), len(guideTopics))
	}
	for _, topic := range guideTopics {
		if rc, out, errOut := guideRun(t, topic.name, t.TempDir()); rc != 0 || !strings.Contains(out, "\n# ") && !strings.HasPrefix(out, "# ") {
			t.Errorf("%s: exit %d, %s", topic.name, rc, errOut)
		}
	}
	if rc, _, errOut := guideRun(t, "nope"); rc != 2 || !strings.Contains(errOut, "init") {
		t.Errorf("unknown topic: exit %d, %q", rc, errOut)
	}
}

// An agent runs what the guide says, so a renamed verb must fail here.
func TestGuideNamesOnlyCommandsThatExist(t *testing.T) {
	templates, err := assets.FS("templates")
	if err != nil {
		t.Fatal(err)
	}
	command := regexp.MustCompile("ai-specs ([a-z][a-z-]*)(?: ([a-z][a-z-]*))?")
	families := map[string][]string{
		"guide": nil, "brief": {"check"}, "recipe": {"list", "init", "add", "configure", "remove"},
		"skills": {"add", "list", "remove", "validate"}, "mcp": {"login", "logout", "run"},
		"changes":     {"status", "next", "target", "tracker", "prepush"},
		"credentials": {"set"}, "deps": {"install"},
	}
	for _, topic := range guideTopics {
		families["guide"] = append(families["guide"], topic.name)
	}
	for _, topic := range guideTopics {
		text, err := fs.ReadFile(templates, "guides/"+topic.name+".md")
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(text), "\n") {
			if !strings.Contains(line, "`ai-specs ") && !strings.HasPrefix(strings.TrimSpace(line), "ai-specs ") {
				continue
			}
			for _, m := range command.FindAllStringSubmatch(line, -1) {
				if kind := Route([]string{m[1], m[2]}).kind; kind == routeUnknown || kind == routeRetiredPlanning {
					t.Errorf("%s.md: unknown command %q", topic.name, m[0])
				}
				if subs, ok := families[m[1]]; ok && m[2] != "" && !strings.Contains(" "+strings.Join(subs, " ")+" ", " "+m[2]+" ") {
					t.Errorf("%s.md: unknown subcommand %q", topic.name, m[0])
				}
			}
		}
	}
}

func TestGuideInitSaysHowTheRepositoryIs(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %s", out)
	}
	write := func(name, body string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("AGENTS.md", "# store\n\n- Prices are in cents.\n")
	write("CLAUDE.md", "Use pnpm.\n")
	_, out, _ := guideRun(t, "init", root)
	for _, want := range []string{"uncommitted changes", "not initialized", "AGENTS.md: hand-written", "CLAUDE.md: a regular file"} {
		if !strings.Contains(out, want) {
			t.Errorf("before init, the guide lacks %q:\n%.600s", want, out)
		}
	}

	write("ai-specs/ai-specs.toml", "[project]\nname = \"store\"\n\n[agents]\nenabled = [\"claude\", \"pi\"]\n\n[recipes.vcs-flow]\nenabled = true\n\n[recipes.tracker-flow]\nenabled = false\n")
	_, out, _ = guideRun(t, "init", root)
	for _, want := range []string{"Agents of the project: claude, pi", "Recipes: vcs-flow\n", "untracked", "Prices are in cents."} {
		if !strings.Contains(out, want) {
			t.Errorf("after init, the guide lacks %q:\n%.900s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "ai-specs", ".ai-specs.lock")); err == nil {
		t.Error("the guide wrote to the project")
	}
}

func TestGuideInitSeesALinkedBriefAndTheProjectAbove(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %s", out)
	}
	if err := os.WriteFile(filepath.Join(root, "CLAUDE.md"), []byte("Use pnpm.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("CLAUDE.md", filepath.Join(root, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if _, out, _ := guideRun(t, "init", root); !strings.Contains(out, "AGENTS.md: a link to `CLAUDE.md`") {
		t.Errorf("the guide does not report the link:\n%.600s", out)
	}

	sub := filepath.Join(root, "web", "src")
	for _, dir := range []string{sub, filepath.Join(root, "ai-specs")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "ai-specs", "ai-specs.toml"), []byte("[project]\nname = \"store\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, out, _ := guideRun(t, "init", sub); !strings.Contains(out, "already set up in `"+root+"`") || strings.Contains(out, "not initialized\n") {
		t.Errorf("the guide does not find the project above:\n%.600s", out)
	}
}
