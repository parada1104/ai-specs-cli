// Ported from tests/test_sync_agent_leftovers.py and tests/test_false_success_fixes.py:
// the cases no Go test already pins (see the slice 10B case map).
package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const leftPortRecipe = `[recipe]
id = "agentdemo"
name = "Demo"
description = "fixture"
version = "1.0.0"

[provides]
commands = [{ id = "go", path = "commands/go.md" }]

[[provides.hooks]]
id = "main"
event = "pre-tool-use"
script = "hooks/main.sh"
matcher = "Bash"
`

const leftPortManifest = `[project]
name = 'leftovers'

[brief]
render = false

[agents]
enabled = %s

[mcp.demo]
command = 'demo'

[recipes.agentdemo]
enabled = true
`

const leftPortRefusalNotice = "(kept; delete them if ai-specs did not write them)"

type leftPortEnv struct {
	t       *testing.T
	base    string
	home    string
	project string
}

func leftPortNew(t *testing.T) *leftPortEnv {
	t.Helper()
	base := TempDir(t)
	home := isolatedHomeIn(t, base, false)
	recipe := PopulateCatalog(t, home, "agentdemo", leftPortRecipe)
	WriteFile(t, filepath.Join(recipe, "hooks", "main.sh"), "#!/bin/sh\nexit 0\n")
	WriteFile(t, filepath.Join(recipe, "commands", "go.md"), "# go\n")
	e := &leftPortEnv{t: t, base: base, home: home, project: filepath.Join(base, "project")}
	mustMkdir(t, filepath.Join(e.project, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(e.project, "ai-specs", "commands"))
	WriteFile(t, filepath.Join(e.project, "AGENTS.md"), "# brief\n")
	e.setAgents("['claude', 'pi']")
	return e
}

func (e *leftPortEnv) path(rel string) string {
	return filepath.Join(e.project, filepath.FromSlash(rel))
}

func (e *leftPortEnv) setAgents(enabled string) {
	e.t.Helper()
	WriteFile(e.t, e.path("ai-specs/ai-specs.toml"), strings.Replace(leftPortManifest, "%s", enabled, 1))
}

func (e *leftPortEnv) options() Options {
	return Options{Home: e.home, TmpDir: filepath.Join(e.base, "tmp"),
		Env: map[string]string{"AI_SPECS_GATE_OFFLINE": "1"}}
}

func (e *leftPortEnv) sync() Result {
	e.t.Helper()
	return RunWith(e.t, e.project, e.options(), "sync")
}

func (e *leftPortEnv) seed() {
	e.t.Helper()
	r := e.sync()
	if r.Code != 0 || r.Stderr != "" {
		e.t.Fatalf("seed sync: exit %d\nstdout: %s\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
}

func (e *leftPortEnv) lock() string { return ReadFile(e.t, e.path("ai-specs/.ai-specs.lock")) }

func leftPortOK(t *testing.T, label string, r Result) {
	t.Helper()
	if r.Code != 0 {
		t.Fatalf("%s: exit %d\nstdout: %s\nstderr: %s", label, r.Code, r.Stdout, r.Stderr)
	}
}

func leftPortIsLink(t *testing.T, path string) bool {
	t.Helper()
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

func leftPortResolve(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("resolving %s: %v", path, err)
	}
	return resolved
}

func leftPortServers(t *testing.T, path string) string {
	t.Helper()
	return ReadFile(t, path)
}

// leftPortSnapshot maps relative paths to kind plus link target or content hash.
func leftPortSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			snap[rel] = "symlink:" + target
		case d.IsDir():
			snap[rel] = "dir"
		default:
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			snap[rel] = "file:" + hex.EncodeToString(sum[:])
		}
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return snap
}

func leftPortChmod(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("permission refusal cannot be provoked as root")
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
}

func leftPortStripLinks(t *testing.T, lock string) string {
	t.Helper()
	var kept []string
	skipping := false
	for _, line := range strings.Split(lock, "\n") {
		if line == "[links]" {
			skipping = true
			continue
		}
		if skipping && strings.HasPrefix(line, "[") {
			skipping = false
		}
		if !skipping {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

func TestLeftPortRetiredPiKeepsUserContentAndStaysQuiet(t *testing.T) {
	e := leftPortNew(t)
	e.seed()
	if !leftPortIsLink(t, e.path(".pi/skills")) {
		t.Fatal(".pi/skills is not a symlink after seed")
	}
	// A user server and a hand-written extension in the retired agent's directories.
	mcp := e.path(".pi/mcp.json")
	WriteFile(t, mcp, strings.Replace(ReadFile(t, mcp), `"mcpServers": {`, `"mcpServers": {"manual": {"command": "manual"},`, 1))
	shim := e.path(".pi/extensions/mine.ts")
	WriteFile(t, shim, "// user extension\n")
	commands := leftPortSnapshot(t, e.path(".claude/commands"))

	e.setAgents("['claude']")
	r := e.sync()

	leftPortOK(t, "retire pi", r)
	if r.Stderr != "" {
		t.Errorf("stderr = %q, want empty", r.Stderr)
	}
	for _, want := range []string{
		"  ✓ removed retired agent link .pi/skills",
		"  ✓ removed retired agent pi MCP record .pi/mcp.json",
	} {
		if !strings.Contains(r.Stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, r.Stdout)
		}
	}
	if !regexp.MustCompile(`    ✓ removed managed MCP server "demo" from \S*/\.pi/mcp\.json\n`).MatchString(r.Stdout) {
		t.Errorf("stdout does not report the pruned managed server:\n%s", r.Stdout)
	}
	if leftPortIsLink(t, e.path(".pi/skills")) {
		t.Error(".pi/skills survived")
	}
	if _, err := os.Lstat(e.path(".pi/extensions/agentdemo-main.ts")); !os.IsNotExist(err) {
		t.Errorf("managed shim survived (err=%v)", err)
	}
	if got := ReadFile(t, shim); got != "// user extension\n" {
		t.Errorf("user shim = %q", got)
	}
	if got := leftPortServers(t, mcp); !strings.Contains(got, `"manual"`) || strings.Contains(got, `"demo"`) {
		t.Errorf(".pi/mcp.json = %s, want manual only", got)
	}
	lock := e.lock()
	for _, gone := range []string{".pi/mcp.json", ".pi/extensions/agentdemo-main.ts"} {
		if strings.Contains(lock, gone) {
			t.Errorf("lock still records %s:\n%s", gone, lock)
		}
	}
	if !leftPortIsLink(t, e.path(".claude/skills")) {
		t.Error("enabled agent lost .claude/skills")
	}
	if got := leftPortServers(t, e.path(".mcp.json")); !strings.Contains(got, `"demo"`) {
		t.Errorf(".mcp.json = %s, want demo", got)
	}
	if !reflect.DeepEqual(leftPortSnapshot(t, e.path(".claude/commands")), commands) {
		t.Error("enabled agent's commands changed")
	}
}

func TestLeftPortRetiringClaudeKeepsEditedCommandAndRepointedSkills(t *testing.T) {
	e := leftPortNew(t)
	e.seed()
	personal := filepath.Join(e.base, "personal-skills")
	mustMkdir(t, personal)
	skills := e.path(".claude/skills")
	if err := os.Remove(skills); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(personal, skills); err != nil {
		t.Fatal(err)
	}
	personalCmds := filepath.Join(e.base, "personal-commands")
	mustMkdir(t, personalCmds)
	cmds := e.path(".claude/commands")
	if err := os.Remove(cmds); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(personalCmds, cmds); err != nil {
		t.Fatal(err)
	}
	e.setAgents("['pi']")
	leftPortOK(t, "retire claude", e.sync())

	if got := leftPortResolve(t, skills); got != leftPortResolve(t, personal) {
		t.Errorf("repointed skills resolves to %s", got)
	}
	if got := leftPortResolve(t, cmds); got != leftPortResolve(t, personalCmds) {
		t.Errorf("repointed commands resolves to %s", got)
	}
}

func TestLeftPortRetiringClaudeDropsMissingCommandRecord(t *testing.T) {
	e := leftPortNew(t)
	e.seed()
	command := e.path(".claude/commands/go.md")
	if err := os.Remove(command); err != nil {
		t.Fatal(err)
	}
	e.setAgents("['pi']")
	leftPortOK(t, "retire claude", e.sync())
	if strings.Contains(e.lock(), ".claude/commands/go.md") {
		t.Error("lock kept the record of the missing command")
	}
	WriteFile(t, command, "# handwritten replacement\r\n")
	leftPortOK(t, "resync", e.sync())
	if got := ReadFile(t, command); got != "# handwritten replacement\r\n" {
		t.Errorf("handwritten replacement = %q", got)
	}
}

func TestLeftPortRetirementUnlinkRefusalLeavesProjectUnchanged(t *testing.T) {
	e := leftPortNew(t)
	e.seed()
	leftPortChmod(t, e.path(".claude"), 0o555)
	e.setAgents("['pi']")
	before := leftPortSnapshot(t, e.project)

	r := e.sync()

	if r.Code != 1 {
		t.Fatalf("exit %d, want 1\nstdout: %s\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
	if !reflect.DeepEqual(leftPortSnapshot(t, e.project), before) {
		t.Error("project changed after the refusal")
	}
}

func TestLeftPortRetirementLinkUnlinkRefusalLeavesProjectUnchanged(t *testing.T) {
	e := leftPortNew(t)
	e.seed()
	e.setAgents("['pi']")
	leftPortChmod(t, e.path(".claude"), 0o555)
	before := leftPortSnapshot(t, e.project)

	r := e.sync()

	if r.Code != 1 {
		t.Fatalf("exit %d, want 1\nstdout: %s\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
	if !strings.Contains(r.Stderr, "permission denied") {
		t.Errorf("stderr = %q, want permission denied", r.Stderr)
	}
	if !reflect.DeepEqual(leftPortSnapshot(t, e.project), before) {
		t.Error("project changed after the refusal")
	}
}

func TestLeftPortRetirementRemovesSubrepoGeneratedSkillsLink(t *testing.T) {
	e := leftPortNew(t)
	manifest := e.path("ai-specs/ai-specs.toml")
	WriteFile(t, manifest, strings.Replace(ReadFile(t, manifest), "[project]\n", "[project]\nsubrepos = [\"child\"]\n", 1))
	WriteFile(t, e.path("child/AGENTS.md"), "# child brief\n")
	e.seed()
	link := e.path("child/.claude/skills")
	if !leftPortIsLink(t, link) {
		t.Fatal("child/.claude/skills is not a symlink after seed")
	}
	if got, want := leftPortResolve(t, link), leftPortResolve(t, e.path("child/ai-specs/skills")); got != want {
		t.Fatalf("link resolves to %s, want %s", got, want)
	}

	WriteFile(t, manifest, strings.Replace(ReadFile(t, manifest), "['claude', 'pi']", "['pi']", 1))
	leftPortOK(t, "retire claude", e.sync())

	if leftPortIsLink(t, link) {
		t.Error("subrepo skills link survived")
	}
	if info, err := os.Stat(e.path("child/ai-specs/skills")); err != nil || !info.IsDir() {
		t.Errorf("subrepo ai-specs/skills is gone (err=%v)", err)
	}
}

func TestLeftPortRetirementKeepsSkillsLinkToPriorCLIHome(t *testing.T) {
	e := leftPortNew(t)
	e.seed()
	link := e.path(".claude/skills")
	key := filepath.Base(filepath.Dir(leftPortResolve(t, link)))
	target := filepath.Join(e.base, "prior-install", "cache", "projects", key, "resolved-skills")
	mustMkdir(t, target)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	e.setAgents("['pi']")

	leftPortOK(t, "retire claude", e.sync())

	if !leftPortIsLink(t, link) {
		t.Fatal("link to the prior CLI home was removed")
	}
	if got := leftPortResolve(t, link); got != leftPortResolve(t, target) {
		t.Errorf("link resolves to %s", got)
	}
}

func TestLeftPortUserLinksForNeverEnabledAgentsAreKept(t *testing.T) {
	e := leftPortNew(t)
	e.setAgents("['codex']")
	links := map[string]string{}
	for _, rel := range []string{"CLAUDE.md", "GEMINI.md", ".github/copilot-instructions.md"} {
		path := e.path(rel)
		mustMkdir(t, filepath.Dir(path))
		target, err := filepath.Rel(filepath.Dir(path), e.path("AGENTS.md"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		links[path] = target
	}

	r := e.sync()

	leftPortOK(t, "sync", r)
	if r.Stderr != "" {
		t.Errorf("stderr = %q, want empty", r.Stderr)
	}
	if strings.Contains(r.Stdout, "retired agent link") {
		t.Errorf("stdout reports a retired link:\n%s", r.Stdout)
	}
	for path, target := range links {
		if got, err := os.Readlink(path); err != nil || got != target {
			t.Errorf("%s: readlink = %q, %v; want %q", path, got, err, target)
		}
	}
	if strings.Contains(e.lock(), "[links]") {
		t.Errorf("lock records links it did not create:\n%s", e.lock())
	}
}

func TestLeftPortSyncRecordsLinksItCreatesAndRetirementDropsThem(t *testing.T) {
	e := leftPortNew(t)
	e.seed()
	lock := e.lock()
	for _, want := range []string{"[links]", `"CLAUDE.md" = "ai-specs:link"`, `".claude/skills" = "ai-specs:link"`} {
		if !strings.Contains(lock, want) {
			t.Errorf("lock missing %q:\n%s", want, lock)
		}
	}
	// The record carries no absolute path: the lock stays identical across checkouts.
	for _, abs := range []string{e.project, e.base} {
		if strings.Contains(lock, abs) {
			t.Errorf("lock leaks the absolute path %s", abs)
		}
	}

	e.setAgents("['pi']")
	r := e.sync()

	leftPortOK(t, "retire claude", r)
	for _, want := range []string{"  ✓ removed retired agent link CLAUDE.md", "  ✓ removed retired agent link .claude/skills"} {
		if !strings.Contains(r.Stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, r.Stdout)
		}
	}
	lock = e.lock()
	for _, gone := range []string{`"CLAUDE.md"`, `".claude/skills"`} {
		if strings.Contains(lock, gone) {
			t.Errorf("lock still records %s:\n%s", gone, lock)
		}
	}
	if !strings.Contains(lock, `".pi/skills" = "ai-specs:link"`) {
		t.Errorf("lock lost the enabled agent's link record:\n%s", lock)
	}
}

func TestLeftPortPreExistingUserLinkIsNeverClaimed(t *testing.T) {
	e := leftPortNew(t)
	claude := e.path("CLAUDE.md")
	if err := os.Symlink("AGENTS.md", claude); err != nil {
		t.Fatal(err)
	}
	e.seed()
	if strings.Contains(e.lock(), `"CLAUDE.md" = `) {
		t.Error("lock claims the user's CLAUDE.md link")
	}
	if !strings.Contains(e.lock(), `".claude/skills" = "ai-specs:link"`) {
		t.Error("lock does not record the skills link sync created")
	}

	e.setAgents("['pi']")
	r := e.sync()

	leftPortOK(t, "retire claude", r)
	if strings.Contains(r.Stdout, "removed retired agent link CLAUDE.md") {
		t.Errorf("stdout reports removing the user's link:\n%s", r.Stdout)
	}
	if !leftPortIsLink(t, claude) || leftPortResolve(t, claude) != leftPortResolve(t, e.path("AGENTS.md")) {
		t.Error("the user's CLAUDE.md link did not survive")
	}
	if leftPortIsLink(t, e.path(".claude/skills")) {
		t.Error("the recorded .claude/skills link survived")
	}
	want := "  ! CLAUDE.md: retired agent link(s) not recorded as ai-specs-managed " + leftPortRefusalNotice
	if !strings.Contains("\n"+r.Stderr, "\n"+want+"\n") {
		t.Errorf("stderr missing %q:\n%s", want, r.Stderr)
	}
}

func TestLeftPortLegacyLinksWarnOnceAndHookRetires(t *testing.T) {
	e := leftPortNew(t)
	WriteFile(t, filepath.Join(e.home, "catalog/recipes/agentdemo/recipe.toml"),
		strings.Replace(leftPortRecipe, "commands = [{ id = \"go\", path = \"commands/go.md\" }]\n", "", 1))
	config := "[project]\nname = 'legacy'\n[brief]\nrender = false\n" +
		"[recipes.agentdemo]\nenabled = true\n[agents]\nenabled = %s\n"
	WriteFile(t, e.path("ai-specs/ai-specs.toml"), strings.Replace(config, "%s", "['claude']", 1))
	e.seed()
	settings := e.path(".claude/settings.json")
	if !strings.Contains(ReadFile(t, settings), "ai-specs:hooks:agentdemo:main") {
		t.Fatal("seed did not wire the hook")
	}
	WriteFile(t, e.path("ai-specs/.ai-specs.lock"), leftPortStripLinks(t, e.lock()))

	WriteFile(t, e.path("ai-specs/ai-specs.toml"), strings.Replace(config, "%s", "['codex']", 1))
	first, second := e.sync(), e.sync()

	leftPortOK(t, "first", first)
	leftPortOK(t, "second", second)
	var notices []string
	for _, line := range strings.Split(first.Stderr, "\n") {
		if strings.Contains(line, "retired agent link(s)") {
			notices = append(notices, line)
		}
	}
	if len(notices) != 1 {
		t.Fatalf("notices = %d, want 1:\n%s", len(notices), first.Stderr)
	}
	for _, rel := range []string{"CLAUDE.md", ".claude/skills"} {
		if !strings.Contains(notices[0], rel) {
			t.Errorf("notice does not name %s: %s", rel, notices[0])
		}
		if !leftPortIsLink(t, e.path(rel)) {
			t.Errorf("%s was removed", rel)
		}
	}
	if strings.Contains(second.Stderr, "retired agent link(s)") {
		t.Errorf("second sync repeats the notice:\n%s", second.Stderr)
	}
	if strings.Contains(ReadFile(t, settings), "ai-specs:hooks:agentdemo:main") {
		t.Error("managed hook wiring survived the retirement")
	}
}

func TestLeftPortRetiredCommandNoticeDoesNotRepeat(t *testing.T) {
	e := leftPortNew(t)
	e.setAgents("['opencode', 'pi']")
	e.seed()
	WriteFile(t, e.path(".opencode/commands/user-note.md"), "# user note\n")
	e.setAgents("['pi']")
	first, second := e.sync(), e.sync()

	leftPortOK(t, "first", first)
	leftPortOK(t, "second", second)
	const notice = ".opencode/commands:"
	if !strings.Contains(first.Stderr, notice) {
		t.Errorf("first stderr missing %q:\n%s", notice, first.Stderr)
	}
	if strings.Contains(second.Stderr, notice) {
		t.Errorf("second stderr repeats %q:\n%s", notice, second.Stderr)
	}
}

func TestLeftPortStandaloneSyncDoesNotClaimExistingInstructionLink(t *testing.T) {
	e := leftPortNew(t)
	e.setAgents("['codex']")
	link := e.path("CLAUDE.md")
	if err := os.Symlink("AGENTS.md", link); err != nil {
		t.Fatal(err)
	}
	o := e.options()
	o.NoProjectPath = true
	r := RunWith(t, e.project, o, "sync-agent", "--claude", "--source-root", e.project, "--target", e.project)
	leftPortOK(t, "sync-agent", r)
	if strings.Contains(e.lock(), `"CLAUDE.md" = `) {
		t.Error("standalone sync-agent claimed the user's link")
	}
	leftPortOK(t, "sync", e.sync())
	if got, err := os.Readlink(link); err != nil || got != "AGENTS.md" {
		t.Errorf("readlink = %q, %v; want AGENTS.md", got, err)
	}
}

// --- test_false_success_fixes.py ---

func leftPortOptions(home string) Options {
	return Options{Home: home, NoProjectPath: true,
		Env: map[string]string{"AI_SPECS_GATE_OFFLINE": "1"}}
}

// leftPortInit initializes a project at <tmp>/<name> and returns it with its home.
func leftPortInit(t *testing.T, name string) (root, home string) {
	t.Helper()
	root = filepath.Join(TempDir(t), name)
	mustMkdir(t, root)
	home = IsolatedHome(t, true)
	leftPortOK(t, "init", RunWith(t, root, leftPortOptions(home), "init", root))
	return root, home
}

func leftPortManifestWrite(t *testing.T, root, content string) {
	t.Helper()
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), content)
}

func TestLeftPortHubPipedExitsOneWhenDoctorReportsErrors(t *testing.T) {
	root, home := leftPortInit(t, "prj")
	if err := os.Remove(filepath.Join(root, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	o := leftPortOptions(home)
	if doctor := RunWith(t, root, o, "doctor", root); doctor.Code != 1 {
		t.Fatalf("sanity: doctor exit %d, want 1\n%s", doctor.Code, doctor.Output())
	}

	hub := RunWith(t, root, o, "hub", root)

	if hub.Code != 1 {
		t.Errorf("hub exit %d, want doctor's 1; stderr=%q", hub.Code, hub.Stderr)
	}
	if !strings.Contains(hub.Stdout, "Summary") {
		t.Errorf("hub stdout has no Summary:\n%s", hub.Stdout)
	}
}

func TestLeftPortHubPipedStillExitsZeroWhenHealthy(t *testing.T) {
	root, home := leftPortInit(t, "prj")
	o := leftPortOptions(home)
	leftPortOK(t, "sync", RunWith(t, root, o, "sync", root))

	leftPortOK(t, "hub", RunWith(t, root, o, "hub", root))
}

func TestLeftPortManagedCopyNeverWritesThroughUserSymlink(t *testing.T) {
	root, home := leftPortInit(t, "prj")
	o := leftPortOptions(home)
	leftPortManifestWrite(t, root, "[project]\nname = 'preserve-commands-fixture'\n\n[agents]\nenabled = ['claude']\n")
	leftPortOK(t, "first sync-agent", RunWith(t, root, o, "sync-agent", root, "--claude"))

	victim := filepath.Join(root, "victim-brief.md")
	WriteFile(t, victim, "# victim content\n")
	commands := filepath.Join(root, ".claude", "commands")
	mustMkdir(t, commands)
	if err := os.Symlink(victim, filepath.Join(commands, "local-cmd.md")); err != nil {
		t.Fatal(err)
	}
	WriteFile(t, filepath.Join(root, "ai-specs", "commands", "local-cmd.md"), "# managed content\n")

	leftPortOK(t, "second sync-agent", RunWith(t, root, o, "sync-agent", root, "--claude"))

	if got := ReadFile(t, victim); got != "# victim content\n" {
		t.Errorf("victim = %q, the managed copy wrote through the symlink", got)
	}
	copied := filepath.Join(commands, "local-cmd.md")
	if leftPortIsLink(t, copied) {
		t.Error("the symlink occupying a managed name was not unlinked")
	}
	if got := ReadFile(t, copied); got != "# managed content\n" {
		t.Errorf("copied = %q", got)
	}
}

func leftPortNoAgentsWorkspace(t *testing.T) (workspace string, o Options) {
	t.Helper()
	workspace = filepath.Join(TempDir(t), "workspace")
	fixture := filepath.Join(repoRoot, "tests", "fixtures", "sync-workspace", "root")
	err := filepath.WalkDir(fixture, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(fixture, path)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(workspace, rel), 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(workspace, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	o = leftPortOptions(IsolatedHome(t, true))
	leftPortOK(t, "init", RunWith(t, workspace, o, "init", workspace))
	// Deliberately no [agents] section: zero agents to sync.
	leftPortManifestWrite(t, workspace,
		"[project]\nname = 'no-agents-fixture'\nsubrepos = ['packages/a', 'packages/b']\n")
	return workspace, o
}

func TestLeftPortSubreposGetWorkspaceEvenWithNoAgents(t *testing.T) {
	workspace, o := leftPortNoAgentsWorkspace(t)

	r := RunWith(t, workspace, o, "sync-agent", workspace)

	leftPortOK(t, "sync-agent", r)
	if !strings.Contains(r.Stderr, "no agents to sync") {
		t.Errorf("stderr = %q, want the no-agents warning", r.Stderr)
	}
	for _, sub := range []string{"packages/a", "packages/b"} {
		if _, err := os.Stat(filepath.Join(workspace, sub, "AGENTS.md")); err != nil {
			t.Errorf("%s did not receive AGENTS.md: %v", sub, err)
		}
	}
}

func TestLeftPortRootWorkspaceGuardStillAppliesWithNoAgents(t *testing.T) {
	workspace, o := leftPortNoAgentsWorkspace(t)
	if err := os.Remove(filepath.Join(workspace, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}

	r := RunWith(t, workspace, o, "sync-agent", workspace)

	if r.Code != 1 {
		t.Errorf("exit %d, want 1\nstdout: %s\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
}

func TestLeftPortUpgradeRemovesUserEditedRecipeDocWithOneNotice(t *testing.T) {
	const rel = "ai-specs/recipes/git-pr-flow/README.md"
	root, home := leftPortInit(t, "prj")
	o := leftPortOptions(home)
	leftPortManifestWrite(t, root, "[project]\nname = 'preserve-doc-fixture'\n\n[agents]\nenabled = ['claude']\n\n"+
		"[recipes.git-pr-flow]\nenabled = true\nversion = '1.3.0'\n"+
		"[recipes.git-pr-flow.config]\nbase_branch = 'development'\n")
	leftPortOK(t, "first sync", RunWith(t, root, o, "sync", root))
	readme := filepath.Join(root, filepath.FromSlash(rel))
	if _, err := os.Lstat(readme); !os.IsNotExist(err) {
		t.Fatalf("sanity: a fresh sync materialized the recipe doc (err=%v)", err)
	}
	sibling := filepath.Join(filepath.Dir(readme), "notes.md")
	WriteFile(t, sibling, "keep me\n")
	// Recreate an older sync's copy: the lock records different bytes than the
	// ones on disk, so the user edited it.
	WriteFile(t, readme, "# my own notes\n")
	old := sha256.Sum256([]byte("# old recipe readme\n"))
	lockPath := filepath.Join(root, "ai-specs", ".ai-specs.lock")
	WriteFile(t, lockPath, ReadFile(t, lockPath)+"\n[managed.\""+rel+"\"]\n"+
		"sha256 = \""+hex.EncodeToString(old[:])+"\"\n"+
		"recipe = \"git-pr-flow\"\nsource = \"README.md\"\nkind = \"doc\"\npolicy = \"auto\"\n")

	second := RunWith(t, root, o, "sync", root)

	leftPortOK(t, "second sync", second)
	if _, err := os.Lstat(readme); !os.IsNotExist(err) {
		t.Errorf("the project kept an editable copy (err=%v)", err)
	}
	notice := "  ✓ removed user-modified recipe README " + rel + " (ai-specs keeps recipe docs in its catalog)"
	if !strings.Contains(second.Stderr, notice) {
		t.Errorf("stderr missing %q:\n%s", notice, second.Stderr)
	}
	if strings.Contains(ReadFile(t, lockPath), rel) {
		t.Error("lock kept the README record")
	}
	if got := ReadFile(t, sibling); got != "keep me\n" {
		t.Errorf("sibling = %q, want it undisturbed", got)
	}
}
