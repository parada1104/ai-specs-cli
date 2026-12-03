// Ported from tests/test_harness_cli_literacy.py: the always-on harness CLI-literacy skills and AGENTS.md pointer.
package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var literacySkills = []string{"harness-lifecycle", "harness-recipes", "harness-skills-deps"}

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

func TestBundledHarnessSkillsExist(t *testing.T) {
	for _, name := range literacySkills {
		if _, err := os.Stat(filepath.Join(repoRoot, "bundled-skills", name, "SKILL.md")); err != nil {
			t.Errorf("missing bundled-skills/%s/SKILL.md: %v", name, err)
		}
	}
}

func TestHarnessSkillsFrontmatterValid(t *testing.T) {
	for _, name := range literacySkills {
		path := filepath.Join(repoRoot, "bundled-skills", name, "SKILL.md")
		res := RunWith(t, "", Options{NoProjectPath: true}, "skills", "validate", path)
		if res.Code != 0 {
			t.Errorf("%s: skills validate exit %d:\n%s", name, res.Code, res.Output())
			continue
		}
		var meta struct {
			Enabled    bool     `json:"enabled"`
			Scope      []string `json:"scope"`
			AutoInvoke []string `json:"auto_invoke"`
		}
		if err := json.Unmarshal([]byte(res.Stdout), &meta); err != nil {
			t.Errorf("%s: decoding %q: %v", name, res.Stdout, err)
			continue
		}
		if !meta.Enabled {
			t.Errorf("%s: not enabled", name)
		}
		if !slices.Contains(meta.Scope, "root") {
			t.Errorf("%s: scope %v lacks root", name, meta.Scope)
		}
		if len(meta.AutoInvoke) == 0 {
			t.Errorf("%s: empty auto_invoke", name)
		}
	}
}

func TestSyncFlattensHarnessSkillsToCache(t *testing.T) {
	project, home, res := literacySync(t)
	if res.Code != 0 {
		t.Fatalf("sync exit %d:\n%s", res.Code, res.Output())
	}
	cache := filepath.Join(CacheProjectDir(t, project, home), ".bundled", "skills")
	for _, name := range literacySkills {
		if !literacyExists(filepath.Join(cache, name, "SKILL.md")) {
			t.Errorf("not flattened to cache: %s", name)
		}
		if literacyExists(filepath.Join(project, "ai-specs", "skills", name)) {
			t.Errorf("leaked into project surface: %s", name)
		}
	}
}

func TestSyncMigratesInProjectCopyViaLockHash(t *testing.T) {
	project := TempProject(t, "literacy-fixture", "claude")
	home := IsolatedHome(t, true)
	// An untouched copy from an older CLI differs from the source but is recorded in the legacy lock.
	content := "# harness-lifecycle (older CLI, untouched)\n"
	oldDir := filepath.Join(project, "ai-specs", "skills", "harness-lifecycle")
	WriteFile(t, filepath.Join(oldDir, "SKILL.md"), content)
	sum := sha256.Sum256([]byte(content))
	WriteFile(t, filepath.Join(project, "ai-specs", ".ai-specs.lock"),
		"[skills.\"harness-lifecycle\"]\n\"SKILL.md\" = \""+hex.EncodeToString(sum[:])+"\"\n")
	literacySyncIn(t, project, home)
	if literacyExists(oldDir) {
		t.Error("untouched in-project copy should be migrated out via lock hash")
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

func TestSyncRendersHarnessLiteracyPointerInAgents(t *testing.T) {
	project, _, res := literacySync(t)
	if res.Code != 0 {
		t.Fatalf("sync exit %d:\n%s", res.Code, res.Output())
	}
	text := ReadFile(t, filepath.Join(project, "AGENTS.md"))
	manifestDocsContainsAll(t, text, append([]string{"## Useful Commands"}, literacySkills...))
	if !regexp.MustCompile(`[Hh]arness|ai-specs harness|harness operations`).MatchString(text) {
		t.Error("AGENTS.md names no harness operations")
	}
	// Bundled skills resolve via agent fan-out or the cache, never the committed project surface.
	manifestDocsRequireAbsent(t, text, "AGENTS.md", "under `ai-specs/skills/`", "under ai-specs/skills/")
}

func TestHarnessLifecycleDocumentsCacheFlatten(t *testing.T) {
	text := literacySkill(t, "harness-lifecycle")
	if !regexp.MustCompile(`(?is)\.bundled|cache.*bundled|flatten`).MatchString(text) {
		t.Error("harness-lifecycle does not document the cache flatten")
	}
	manifestDocsRequireAbsent(t, text, "harness-lifecycle", "SKILL.md.new", "First install copies into `ai-specs/skills/")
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

func TestHarnessSkillCommandsMatchCLIHelp(t *testing.T) {
	help := RunWith(t, "", Options{NoProjectPath: true}, "help")
	if help.Code != 0 {
		t.Fatalf("help exit %d:\n%s", help.Code, help.Output())
	}
	known := map[string]bool{"hub": true} // the bare hub is routed without a subcommand
	entry := regexp.MustCompile(`^\s{2}([a-z][a-z0-9-]*)\b`)
	for _, line := range strings.Split(help.Stdout, "\n") {
		if m := entry.FindStringSubmatch(line); m != nil {
			known[m[1]] = true
		}
	}
	if !known["sync"] || !known["recipe"] {
		t.Fatalf("help parse lost sync/recipe: %v", known)
	}
	// Only real invocations: `ai-specs <cmd>` or a line starting with ai-specs.
	pattern := regexp.MustCompile("(?m)(?:`ai-specs\\s+([a-z][a-z0-9-]*)|^ai-specs\\s+([a-z][a-z0-9-]*))")
	for _, name := range literacySkills {
		for _, m := range pattern.FindAllStringSubmatch(literacySkill(t, name), -1) {
			cmd := m[1] + m[2]
			if !known[cmd] {
				t.Errorf("unknown CLI command in %s: %s", name, cmd)
			}
		}
	}
}

func TestHarnessRecipesDocumentsAssistedConfigureContract(t *testing.T) {
	text := strings.ToLower(literacySkill(t, "harness-recipes"))
	manifestDocsContainsAll(t, text, []string{"recipe configure", "inspect", "recommend", "approval", "--sync", "preserve", "report", "no-secret"})
}

func TestLifecycleCrossLinksNoninteractiveHelper(t *testing.T) {
	manifestDocsContainsAll(t, strings.ToLower(literacySkill(t, "harness-lifecycle")), []string{"recipe configure"})
}
