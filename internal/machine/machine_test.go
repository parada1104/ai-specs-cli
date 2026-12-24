package machine

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func testEnv(t *testing.T, vars map[string]string) Env {
	t.Helper()
	user := t.TempDir()
	return Env{
		UserHome: user,
		AIHome:   filepath.Join(user, ".ai-specs"),
		Version:  "1.0.0",
		Skill:    []byte("skill v1\n"),
		Getenv:   func(k string) string { return vars[k] },
		LookPath: func(string) (string, error) { return "", errors.New("not found") },
	}
}

func apply(t *testing.T, e Env, agents ...string) (string, error) {
	t.Helper()
	var out strings.Builder
	err := Apply(e, agents, &out, &out)
	return out.String(), err
}

func skillAt(e Env, dir string) string {
	return filepath.Join(e.UserHome, dir, "ai-specs", "SKILL.md")
}

func content(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCodexFolderServesTheOthersUntilItIsRemoved(t *testing.T) {
	e := testEnv(t, nil)
	if _, err := apply(t, e, "claude", "pi"); err != nil {
		t.Fatal(err)
	}
	out, err := apply(t, e, "claude", "codex", "pi", "antigravity")
	if err != nil {
		t.Fatal(err)
	}
	if content(skillAt(e, ".agents/skills")) != "skill v1\n" || content(skillAt(e, ".claude/skills")) != "skill v1\n" {
		t.Fatalf("codex or claude copy missing: %s", out)
	}
	if _, err := os.Stat(filepath.Dir(skillAt(e, ".pi/agent/skills"))); !os.IsNotExist(err) {
		t.Error("pi kept its own copy beside the codex folder")
	}
	if content(skillAt(e, ".gemini/config/skills")) == "" {
		t.Error("antigravity lost its own copy")
	}
	if !strings.Contains(out, "also read by omp, opencode, cursor, gemini, copilot,") {
		t.Errorf("the other readers of the codex folder are not named:\n%s", out)
	}
	uses, err := Installed(e)
	if err != nil {
		t.Fatal(err)
	}
	want := []Use{{"claude", "/ai-specs init"}, {"codex", "$ai-specs init"}, {"pi", "/skill:ai-specs init"}, {"antigravity", "/ai-specs init"}}
	if !slices.Equal(uses, want) {
		t.Errorf("Installed = %v, want %v", uses, want)
	}
	if _, err := apply(t, e, "pi"); err != nil {
		t.Fatal(err)
	}
	if content(skillAt(e, ".pi/agent/skills")) == "" || content(skillAt(e, ".agents/skills")) != "" || content(skillAt(e, ".claude/skills")) != "" {
		t.Error("removing codex and claude did not leave exactly pi's own copy")
	}
}

func TestEditedCopyIsNeverOverwrittenOrDeleted(t *testing.T) {
	e := testEnv(t, nil)
	if _, err := apply(t, e, "claude", "cursor"); err != nil {
		t.Fatal(err)
	}
	mine := skillAt(e, ".claude/skills")
	put(t, mine, "mine\n")
	e.Skill = []byte("skill v2\n")

	var out strings.Builder
	if err := Refresh(e, &out, &out); err != nil {
		t.Fatal(err)
	}
	if content(mine) != "mine\n" || !strings.Contains(out.String(), mine) {
		t.Errorf("edited copy after refresh = %q, output %q", content(mine), out.String())
	}
	if content(skillAt(e, ".cursor/skills")) != "skill v2\n" {
		t.Error("the untouched copy was not renewed")
	}
	removed, err := apply(t, e)
	if err != nil {
		t.Fatal(err)
	}
	if content(mine) != "mine\n" || !strings.Contains(removed, mine) {
		t.Errorf("edited copy after removal = %q, output %q", content(mine), removed)
	}
	if _, err := os.Stat(filepath.Dir(skillAt(e, ".cursor/skills"))); !os.IsNotExist(err) {
		t.Error("the empty folder of a removed copy stayed")
	}
	if state, _, _ := Load(e); len(state.Copies) != 0 {
		t.Errorf("removed copies are still recorded: %v", state.Copies)
	}
}

func TestForeignFoldersAreNotTouched(t *testing.T) {
	e := testEnv(t, nil)
	theirs := skillAt(e, ".claude/skills")
	put(t, theirs, "theirs\n")
	// A link to a folder with our exact text is still not ours to write through.
	linked := filepath.Join(e.UserHome, "dotfiles")
	put(t, filepath.Join(linked, "SKILL.md"), string(e.Skill))
	link := filepath.Dir(skillAt(e, ".cursor/skills"))
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(linked, link); err != nil {
		t.Fatal(err)
	}
	same := skillAt(e, ".gemini/skills")
	put(t, same, string(e.Skill))

	out, err := apply(t, e, "claude", "cursor", "gemini")
	if !errors.Is(err, ErrBlocked) || content(theirs) != "theirs\n" || !strings.Contains(out, filepath.Dir(theirs)) || !strings.Contains(out, link) {
		t.Fatalf("err = %v, theirs = %q, output:\n%s", err, content(theirs), out)
	}
	if _, err := apply(t, e); err != nil {
		t.Fatal(err)
	}
	if content(theirs) != "theirs\n" || content(filepath.Join(linked, "SKILL.md")) == "" {
		t.Error("removal touched a folder that is not ours")
	}
	if content(same) != "" {
		t.Error("the identical copy was not taken over, so removal left it")
	}
}

func TestDamagedStateStopsEverything(t *testing.T) {
	e := testEnv(t, nil)
	put(t, StatePath(e.AIHome), "{ nope")
	if _, err := apply(t, e, "claude"); err == nil || !strings.Contains(err.Error(), StatePath(e.AIHome)) {
		t.Fatalf("err = %v", err)
	}
	if err := Refresh(e, io.Discard, io.Discard); err == nil {
		t.Error("refresh accepted a damaged state")
	}
	if content(skillAt(e, ".claude/skills")) != "" || content(StatePath(e.AIHome)) != "{ nope" {
		t.Error("something was written")
	}
}

func TestFoldersHonourTheAgentVariables(t *testing.T) {
	dir := t.TempDir()
	e := testEnv(t, map[string]string{"CLAUDE_CONFIG_DIR": dir, "XDG_CONFIG_HOME": dir})
	if _, err := apply(t, e, "claude", "opencode"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"skills", "opencode/skills"} {
		if content(filepath.Join(dir, path, "ai-specs", "SKILL.md")) == "" {
			t.Errorf("no copy under %s", path)
		}
	}
}

// upgrade and install.sh refuse a dirty ~/.ai-specs checkout.
func TestStateFileIsIgnoredByTheInstalledCheckout(t *testing.T) {
	e := testEnv(t, nil)
	rules, err := os.ReadFile("../../.gitignore")
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(e.AIHome, ".gitignore"), string(rules))
	if _, err := apply(t, e, "claude"); err != nil {
		t.Fatal(err)
	}
	put(t, StatePath(e.AIHome)+".tmp-123", "left by a crash")
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", e.AIHome}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	git("init", "-q")
	if got := git("status", "--porcelain", "--untracked-files=all"); got != "?? .gitignore\n" {
		t.Errorf("checkout is dirty:\n%s", got)
	}
}

func TestLinkedFoldersKeepTheSkillOfTheAgentThatStays(t *testing.T) {
	for _, stays := range []string{"codex", "claude"} {
		t.Run(stays, func(t *testing.T) {
			e := testEnv(t, nil)
			if err := os.MkdirAll(filepath.Join(e.UserHome, ".agents", "skills"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(e.UserHome, ".claude"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("../.agents/skills", filepath.Join(e.UserHome, ".claude", "skills")); err != nil {
				t.Fatal(err)
			}
			if _, err := apply(t, e, "claude", "codex"); err != nil {
				t.Fatal(err)
			}
			out, err := apply(t, e, stays)
			if err != nil || content(skillAt(e, ".agents/skills")) != "skill v1\n" {
				t.Fatalf("%s lost the skill (%v):\n%s", stays, err, out)
			}
			if _, err := apply(t, e); err != nil || content(skillAt(e, ".agents/skills")) != "" {
				t.Errorf("removing the last agent must remove the copy (%v)", err)
			}
		})
	}
}

func TestABlockedDestinationKeepsTheCopyTheAgentHad(t *testing.T) {
	e := testEnv(t, nil)
	if _, err := apply(t, e, "claude", "pi"); err != nil {
		t.Fatal(err)
	}
	put(t, skillAt(e, ".agents/skills"), "somebody else's\n")
	out, err := apply(t, e, "codex", "pi")
	if !errors.Is(err, ErrBlocked) || content(skillAt(e, ".pi/agent/skills")) != "skill v1\n" {
		t.Fatalf("pi lost its copy (%v):\n%s", err, out)
	}
	if content(skillAt(e, ".claude/skills")) != "" {
		t.Error("claude is no longer chosen and kept its copy")
	}
	uses, err := Installed(e)
	if err != nil || len(uses) != 1 || uses[0].Agent != "pi" {
		t.Errorf("Installed = %v (%v), want pi only", uses, err)
	}

	// Once the folder is free, the shared copy replaces the one of pi.
	if err := os.RemoveAll(filepath.Dir(skillAt(e, ".agents/skills"))); err != nil {
		t.Fatal(err)
	}
	if out, err := apply(t, e, "codex", "pi"); err != nil || content(skillAt(e, ".agents/skills")) != "skill v1\n" || content(skillAt(e, ".pi/agent/skills")) != "" {
		t.Errorf("the choice did not settle (%v):\n%s", err, out)
	}
}

func TestAMovedFolderThatIsBlockedKeepsTheOldCopy(t *testing.T) {
	vars := map[string]string{}
	e := testEnv(t, vars)
	if _, err := apply(t, e, "claude"); err != nil {
		t.Fatal(err)
	}
	vars["CLAUDE_CONFIG_DIR"] = filepath.Join(e.UserHome, "other")
	put(t, skillAt(e, "other/skills"), "somebody else's\n")
	if out, err := apply(t, e, "claude"); !errors.Is(err, ErrBlocked) || content(skillAt(e, ".claude/skills")) != "skill v1\n" {
		t.Errorf("the working copy was deleted (%v):\n%s", err, out)
	}
}

func TestABlockedOwnFolderKeepsReadingTheSharedCopy(t *testing.T) {
	e := testEnv(t, nil)
	if _, err := apply(t, e, "codex", "pi"); err != nil {
		t.Fatal(err)
	}
	put(t, skillAt(e, ".pi/agent/skills"), "somebody else's\n")
	if out, err := apply(t, e, "pi"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("want a blocked destination, got %v:\n%s", err, out)
	}
	rows, err := List(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Agent == "pi" && (row.Path != skillAt(e, ".agents/skills") || row.State != "current") {
			t.Errorf("pi reads the shared copy, but the list says %+v", row)
		}
	}
}
