// Ported from tests/test_harness_cli_literacy.py: bundled flatten and cleanup, the retired harness skills and the AGENTS.md pointer.
package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var retiredSkills = []string{"harness-lifecycle", "harness-migrate", "harness-recipes", "harness-skills-deps"}

func literacySkill(t *testing.T, name string) string {
	t.Helper()
	return manifestDocsRead(t, "bundled-skills", name, "SKILL.md")
}

// literacySync runs the effective refresh (`sync` embeds the bundled flatten/cleanup).
func literacySync(t *testing.T) (project, home string, res Result) {
	t.Helper()
	project = TempProject(t, "literacy-fixture", "claude")
	home = IsolatedHome(t, true)
	res = RunWith(t, project, Options{Home: home}, "sync")
	return
}

func literacySyncIn(t *testing.T, project, home string) Result {
	t.Helper()
	res := RunWith(t, project, Options{Home: home}, "sync")
	if res.Code != 0 {
		t.Fatalf("sync exit %d:\n%s", res.Code, res.Output())
	}
	return res
}

func literacyExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestSyncDropsRetiredSkillsFromCache(t *testing.T) {
	project, home, res := literacySync(t)
	if res.Code != 0 {
		t.Fatalf("sync exit %d:\n%s", res.Code, res.Output())
	}
	cache := CacheProjectDir(t, project, home)
	dirs := []string{filepath.Join(cache, ".bundled", "skills"), filepath.Join(cache, "resolved-skills")}
	// What an older CLI left in the cache.
	for _, dir := range dirs {
		for _, name := range retiredSkills {
			WriteFile(t, filepath.Join(dir, name, "SKILL.md"), "# "+name+"\n")
		}
	}
	literacySyncIn(t, project, home)
	for _, dir := range dirs {
		for _, name := range retiredSkills {
			if literacyExists(filepath.Join(dir, name)) {
				t.Errorf("retired skill still in %s: %s", dir, name)
			}
		}
	}
}

func TestSyncKeepsLocalSkillNamedLikeARetiredOne(t *testing.T) {
	project := TempProject(t, "literacy-fixture", "claude")
	home := IsolatedHome(t, true)
	content := literacySkill(t, "skill-creator") + "\nMine.\n"
	for _, name := range retiredSkills {
		WriteFile(t, filepath.Join(project, "ai-specs", "skills", name, "SKILL.md"), content)
	}
	literacySyncIn(t, project, home)
	for _, name := range retiredSkills {
		for _, path := range []string{
			filepath.Join(project, "ai-specs", "skills", name, "SKILL.md"),
			filepath.Join(CacheProjectDir(t, project, home), "resolved-skills", name, "SKILL.md"),
		} {
			if got := ReadFile(t, path); got != content {
				t.Errorf("%s = %q, want the local skill", path, got)
			}
		}
	}
}

func TestSyncMigratesInProjectCopyViaLockHash(t *testing.T) {
	// harness-recipes is retired: only its recorded hash proves the copy is not the user's.
	for _, name := range []string{"skill-creator", "harness-recipes"} {
		project := TempProject(t, "literacy-fixture", "claude")
		home := IsolatedHome(t, true)
		// An untouched copy from an older CLI differs from the source but is recorded in the legacy lock.
		content := "# " + name + " (older CLI, untouched)\n"
		oldDir := filepath.Join(project, "ai-specs", "skills", name)
		WriteFile(t, filepath.Join(oldDir, "SKILL.md"), content)
		WriteFile(t, filepath.Join(oldDir, ".DS_Store"), "macOS")
		sum := sha256.Sum256([]byte(content))
		WriteFile(t, filepath.Join(project, "ai-specs", ".ai-specs.lock"),
			"[skills.\""+name+"\"]\n\"SKILL.md\" = \""+hex.EncodeToString(sum[:])+"\"\n")
		literacySyncIn(t, project, home)
		if literacyExists(oldDir) {
			t.Errorf("untouched in-project copy of %s should be migrated out via lock hash", name)
		}
	}
}

// A file of the user inside an old copy, or an edited copy, keeps the whole folder.
func TestSyncKeepsWhatTheUserPutInAnOldCopy(t *testing.T) {
	for _, name := range []string{"skill-creator", "harness-recipes"} {
		for file, body := range map[string]string{"NOTES.md": "my notes\n", "SKILL.md": "# edited\n"} {
			project := TempProject(t, "literacy-fixture", "claude")
			home := IsolatedHome(t, true)
			content := "# " + name + " (older CLI)\n"
			dir := filepath.Join(project, "ai-specs", "skills", name)
			WriteFile(t, filepath.Join(dir, "SKILL.md"), content)
			WriteFile(t, filepath.Join(dir, file), body)
			sum := sha256.Sum256([]byte(content))
			WriteFile(t, filepath.Join(project, "ai-specs", ".ai-specs.lock"),
				"[skills.\""+name+"\"]\n\"SKILL.md\" = \""+hex.EncodeToString(sum[:])+"\"\n")
			out := RunWith(t, project, Options{Home: home}, "sync").Output()
			if !literacyExists(filepath.Join(dir, "SKILL.md")) || ReadFile(t, filepath.Join(dir, file)) != body {
				t.Errorf("%s with %s of the user was deleted", name, file)
			}
			if !strings.Contains(out, "ai-specs/skills/"+name+"/") {
				t.Errorf("%s with %s of the user was kept without a word:\n%s", name, file, out)
			}
		}
	}
}

func TestSyncFlattensCommandsWithoutWritingProject(t *testing.T) {
	project := TempProject(t, "literacy-fixture", "claude")
	home := IsolatedHome(t, true)
	literacySyncIn(t, project, home)
	cache := filepath.Join(CacheProjectDir(t, project, home), ".bundled", "commands")
	for _, name := range []string{"rules-audit.md", "skills-as-rules.md"} {
		if !literacyExists(filepath.Join(cache, name)) {
			t.Errorf("not flattened to cache: %s", name)
		}
	}
	entries, err := os.ReadDir(filepath.Join(project, "ai-specs", "commands"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		t.Errorf("bundled commands must not be written into ai-specs/commands/: %s", entry.Name())
	}
}

func TestSyncRemovesByteIdenticalCommandLeftover(t *testing.T) {
	project := TempProject(t, "literacy-fixture", "claude")
	home := IsolatedHome(t, true)
	leftover := filepath.Join(project, "ai-specs", "commands", "rules-audit.md")
	WriteFile(t, leftover, ReadFile(t, filepath.Join(repoRoot, "bundled-commands", "rules-audit.md")))
	literacySyncIn(t, project, home)
	if literacyExists(leftover) {
		t.Error("byte-identical bundled command must be removed")
	}
	if literacyExists(leftover + ".new") {
		t.Error("sync must never write .new sidecars")
	}
}

func TestSyncKeepsCustomizedCommandWithNotice(t *testing.T) {
	project := TempProject(t, "literacy-fixture", "claude")
	home := IsolatedHome(t, true)
	customized := filepath.Join(project, "ai-specs", "commands", "rules-audit.md")
	WriteFile(t, customized, "# rules-audit (locally edited)\n")
	res := literacySyncIn(t, project, home)
	if !literacyExists(customized) {
		t.Error("customized copy must be preserved")
	}
	if !strings.Contains(res.Output(), "customized") {
		t.Errorf("no customized notice in output:\n%s", res.Output())
	}
	if literacyExists(customized + ".new") {
		t.Error("sync must never write .new sidecars")
	}
}

func TestSyncRendersOperationsPointerInAgents(t *testing.T) {
	project, home, res := literacySync(t)
	if res.Code != 0 {
		t.Fatalf("sync exit %d:\n%s", res.Code, res.Output())
	}
	const pointer = "For ai-specs operations (init, sync, recipes, skills, doctor), use the `ai-specs` skill, or run `ai-specs guide`."
	agents := filepath.Join(project, "AGENTS.md")
	text := ReadFile(t, agents)
	manifestDocsContainsAll(t, text, []string{"## Useful Commands", pointer})
	manifestDocsRequireAbsent(t, text, "AGENTS.md", "harness-")

	// A managed brief from an older CLI gets the new line on the next sync.
	old := strings.Replace(text, pointer, "For ai-specs harness operations (init, sync, recipes, skills/deps, doctor), "+
		"load the `harness-lifecycle`, `harness-recipes`, or `harness-skills-deps` skills.", 1)
	lockPath := filepath.Join(project, "ai-specs", ".ai-specs.lock")
	oldSum, newSum := sha256.Sum256([]byte(old)), sha256.Sum256([]byte(text))
	lockText := ReadFile(t, lockPath)
	if !strings.Contains(lockText, hex.EncodeToString(newSum[:])) {
		t.Fatalf("lock holds no AGENTS.md baseline:\n%s", lockText)
	}
	WriteFile(t, lockPath, strings.ReplaceAll(lockText, hex.EncodeToString(newSum[:]), hex.EncodeToString(oldSum[:])))
	WriteFile(t, agents, old)
	literacySyncIn(t, project, home)
	if got := ReadFile(t, agents); got != text {
		t.Errorf("managed AGENTS.md was not updated:\n%s", got)
	}
}

func TestSyncPrintsTrackedLeftoverRemediation(t *testing.T) {
	project := TempProject(t, "literacy-fixture", "claude")
	home := IsolatedHome(t, true)
	leftover := filepath.Join(project, "ai-specs", "skills", "skill-creator")
	WriteFile(t, filepath.Join(leftover, "SKILL.md"), literacySkill(t, "skill-creator"))
	contextPrecedenceGit(t, project, "init", "-q")
	contextPrecedenceGit(t, project, "add", "-A")
	contextPrecedenceGit(t, project, "commit", "-qm", "track leftover")

	out := literacySyncIn(t, project, home).Output()
	if literacyExists(leftover) {
		t.Error("tracked leftover should be removed from the working tree")
	}
	manifestDocsContainsAll(t, out, []string{"git rm -r --cached", "skill-creator", "ai-specs/skills/skill-creator"})
	// sync never modifies the index: the path stays tracked.
	tracked, err := exec.Command("git", "-C", project, "ls-files", "ai-specs/skills/skill-creator").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	if !strings.Contains(string(tracked), "SKILL.md") {
		t.Errorf("leftover no longer tracked, ls-files = %q", tracked)
	}
}

func TestRecipesGuideDocumentsAssistedConfigureContract(t *testing.T) {
	text := strings.ToLower(manifestDocsRead(t, "templates", "guides", "recipes.md"))
	manifestDocsContainsAll(t, text, []string{"recipe configure", "--inspect", "propose", "wait for a yes", "stay", "report", "never write a secret"})
}
