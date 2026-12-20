// Ported from tests/test_external_dirs.py lines 1-482 (slice 10J): the cases no Go
// test already pins. See the 10J case map in the slice report.
package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// extInitPort is one project under a resolved base dir, sharing one isolated
// install home across its command sequence.
type extInitPort struct {
	t       *testing.T
	base    string
	home    string
	project string
}

func extInitPortNew(t *testing.T) *extInitPort {
	t.Helper()
	base := TempDir(t)
	e := &extInitPort{t: t, base: base, home: isolatedHomeIn(t, base, true), project: filepath.Join(base, "prj")}
	mustMkdir(t, e.project)
	return e
}

func (e *extInitPort) run(args ...string) Result {
	e.t.Helper()
	return RunWith(e.t, e.project, Options{Home: e.home, TmpDir: filepath.Join(e.base, "tmp")}, args...)
}

func (e *extInitPort) ok(args ...string) Result {
	e.t.Helper()
	r := e.run(args...)
	if r.Code != 0 {
		e.t.Fatalf("%v: exit %d\nstdout: %s\nstderr: %s", args, r.Code, r.Stdout, r.Stderr)
	}
	return r
}

func (e *extInitPort) path(rel string) string {
	return filepath.Join(e.project, filepath.FromSlash(rel))
}

func (e *extInitPort) cache(rel string) string {
	return filepath.Join(CacheProjectDir(e.t, e.project, e.home), filepath.FromSlash(rel))
}

func (e *extInitPort) writeManifest(sections string) {
	e.t.Helper()
	WriteFile(e.t, e.path("ai-specs/ai-specs.toml"),
		"[project]\nname = 'ext-dirs-fixture'\n\n[agents]\nenabled = ['cursor']\n\n"+sections)
}

// seedRecipe adds a fresh recipe id to the isolated catalog (never a repo id:
// that would write through the catalog symlink).
func (e *extInitPort) seedRecipe(id string, skills []string, depSkills [][2]string, commands []string, files map[string]string) {
	e.t.Helper()
	lines := []string{"[recipe]", `id = "` + id + `"`, `name = "` + id + `"`,
		`description = "external-dirs fixture recipe"`, `version = "1.0.0"`}
	var provides []string
	if len(skills) > 0 || len(depSkills) > 0 {
		var entries []string
		for _, s := range skills {
			entries = append(entries, `{ id = "`+s+`", source = "bundled" }`)
		}
		for _, d := range depSkills {
			entries = append(entries, `{ id = "`+d[0]+`", source = "dep", url = "`+d[1]+`" }`)
		}
		provides = append(provides, "skills = [\n    "+strings.Join(entries, ",\n    ")+",\n]")
	}
	if len(commands) > 0 {
		var entries []string
		for _, c := range commands {
			entries = append(entries, `{ id = "`+c+`", path = "commands/`+c+`.md" }`)
		}
		provides = append(provides, "commands = [\n    "+strings.Join(entries, ",\n    ")+",\n]")
	}
	if len(provides) > 0 {
		lines = append(lines, "[provides]")
		lines = append(lines, provides...)
	}
	rdir := PopulateCatalog(e.t, e.home, id, strings.Join(lines, "\n")+"\n")
	for rel, content := range files {
		WriteFile(e.t, filepath.Join(rdir, filepath.FromSlash(rel)), content)
	}
}

// withRecipe inits the project and enables a seeded recipe in its manifest.
func (e *extInitPort) withRecipe(id string) {
	e.t.Helper()
	e.ok("init", "--no-tui")
	e.writeManifest("[recipes." + id + "]\nenabled = true\nversion = \"1.0.0\"\n")
}

// depRepo is a local git repo shipping one SKILL.md (offline vendor source).
func extInitPortDepRepo(t *testing.T, base, name string) string {
	t.Helper()
	repo := filepath.Join(base, name)
	WriteFile(t, filepath.Join(repo, "SKILL.md"), "# "+name+"\n")
	contextPrecedenceGit(t, repo, "init", "-q")
	contextPrecedenceGit(t, repo, "add", ".")
	contextPrecedenceGit(t, repo, "commit", "-q", "-m", "init")
	return repo
}

// ignored reports `git check-ignore -q rel` in the project, with the user's
// global git config out of the way.
func (e *extInitPort) ignored(rel string) bool {
	e.t.Helper()
	cmd := exec.Command("git", "check-ignore", "-q", rel)
	cmd.Dir = e.project
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	err := cmd.Run()
	if err == nil {
		return true
	}
	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
		return false
	}
	e.t.Fatalf("git check-ignore %s: %v", rel, err)
	return false
}

func (e *extInitPort) gitInit() {
	e.t.Helper()
	contextPrecedenceGit(e.t, e.project, "init", "-q")
}

func extInitPortWantIgnored(t *testing.T, e *extInitPort, rel string, want bool) {
	t.Helper()
	if got := e.ignored(rel); got != want {
		t.Errorf("git check-ignore %s = %v, want %v", rel, got, want)
	}
}

func extInitPortWantAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err == nil {
		t.Errorf("%s exists, want absent", path)
	}
}

func extInitPortWantFile(t *testing.T, path string) {
	t.Helper()
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		t.Errorf("%s is not a regular file (err=%v)", path, err)
	}
}

// test_init_idempotent_without_origin_dirs (the first-run twin is pinned by
// TestInitPortClassicInitIsByteIdenticalToTheLegacyGolden's exact tree).
func TestExtInitPortInitIdempotentWithoutOriginDirs(t *testing.T) {
	e := extInitPortNew(t)
	e.ok("init", "--no-tui")
	e.ok("init", "--no-tui")
	extInitPortWantFile(t, e.path("ai-specs/ai-specs.toml"))
	extInitPortWantAbsent(t, e.path("ai-specs/.recipe"))
}

// test_gitignore_ignores_recipes_except_overrides (updated for v1.0.0 B2:
// recipe internals hooks/, bin/, README.md are ignored while user files stay tracked).
func TestExtInitPortGitignoreIgnoresRecipesExceptOverrides(t *testing.T) {
	e := extInitPortNew(t)
	e.gitInit()
	e.ok("init", "--no-tui")
	WriteFile(t, e.path("ai-specs/recipes/demo/README.md"), "bundled doc\n")
	WriteFile(t, e.path("ai-specs/recipes/demo/hooks/gate.sh"), "#!/bin/sh\n")
	WriteFile(t, e.path("ai-specs/recipes/demo/bin/tool"), "#!/bin/sh\n")
	WriteFile(t, e.path("ai-specs/recipes/demo/templates/note.md"), "user file\n")
	WriteFile(t, e.path("ai-specs/recipes/demo/overrides/config.toml"), "x = 1\n")
	WriteFile(t, e.path("ai-specs/.deps/mydep/SKILL.md"), "# mydep\n")

	extInitPortWantIgnored(t, e, "ai-specs/recipes/demo/README.md", true)
	extInitPortWantIgnored(t, e, "ai-specs/recipes/demo/hooks/gate.sh", true)
	extInitPortWantIgnored(t, e, "ai-specs/recipes/demo/bin/tool", true)
	extInitPortWantIgnored(t, e, "ai-specs/recipes/demo/templates/note.md", false)
	extInitPortWantIgnored(t, e, "ai-specs/recipes/demo/overrides/config.toml", false)
	extInitPortWantIgnored(t, e, "ai-specs/.deps/mydep/SKILL.md", true)
}

// test_gitignore_committable_relocated_recipe_templates (updated for v1.0.0 B2:
// user files under ai-specs/recipes/<id>/ stay tracked; bin/ and hooks/ remain ignored).
func TestExtInitPortGitignoreCommittableRelocatedRecipeTemplates(t *testing.T) {
	e := extInitPortNew(t)
	e.gitInit()
	e.ok("init", "--no-tui")
	const (
		trelloTpl  = "ai-specs/recipes/tracker-flow/templates/card-feature.md"
		vcsTpl     = "ai-specs/recipes/vcs-flow/pr-template.md"
		wtHook     = "ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh"
		wtBareBin  = "ai-specs/recipes/worktree-flow/bin/worktree-cleanup.sh"
		trelloOvr  = "ai-specs/recipes/tracker-flow/overrides/templates/card-feature.md"
	)
	WriteFile(t, e.path(trelloTpl), "# feature\n")
	WriteFile(t, e.path(vcsTpl), "# pr\n")
	WriteFile(t, e.path(wtHook), "#!/bin/sh\n")
	WriteFile(t, e.path(wtBareBin), "#!/bin/sh\n")
	WriteFile(t, e.path(trelloOvr), "# legacy override\n")

	extInitPortWantIgnored(t, e, trelloTpl, false)
	extInitPortWantIgnored(t, e, vcsTpl, false)
	extInitPortWantIgnored(t, e, trelloOvr, false)
	extInitPortWantIgnored(t, e, wtHook, true)
	extInitPortWantIgnored(t, e, wtBareBin, true)
}

// TestUserFilesNotIgnoredAfterSync verifies via `git check-ignore` that after
// `ai-specs sync`, user files under ai-specs/recipes/<id>/ are NOT ignored while
// CLI-owned recipe internals (hooks/, bin/, README.md) remain ignored.
func TestUserFilesNotIgnoredAfterSync(t *testing.T) {
	e := extInitPortNew(t)
	e.gitInit()
	e.ok("init", "--no-tui")
	WriteFile(t, e.path("ai-specs/ai-specs.toml"), strings.Join([]string{
		"[project]",
		`name = "ignore-sync-test"`,
		"subrepos = []",
		"[agents]",
		`enabled = ["claude"]`,
		"[recipes.tracker-flow]",
		"enabled = true",
		"[recipes.tracker-flow.config]",
		`provider = "trello"`,
		`board_id = "BTfTuT6W"`,
		"",
	}, "\n"))
	e.ok("sync")

	const (
		trackerCard = "ai-specs/recipes/tracker-flow/templates/card-feature.md"
		vcsPR       = "ai-specs/recipes/vcs-flow/pr-template.md"
		wtGate      = "ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh"
	)
	WriteFile(t, e.path(vcsPR), "## PR Template\n")
	WriteFile(t, e.path(wtGate), "#!/bin/sh\n")

	extInitPortWantIgnored(t, e, trackerCard, false)
	extInitPortWantIgnored(t, e, vcsPR, false)
	extInitPortWantIgnored(t, e, wtGate, true)
}

var (
	extInitPortTemplateSplit = regexp.MustCompile(`\n\[\[provides\.templates\]\]\n`)
	extInitPortBlockEnd      = regexp.MustCompile(`\n\[\[`)
	extInitPortCondition     = regexp.MustCompile(`(?m)^condition\s*=\s*"([^"]+)"\s*$`)
	extInitPortTarget        = regexp.MustCompile(`(?m)^target\s*=\s*"([^"]+)"\s*$`)
)

// CatalogConditionalTemplateTargetLintTests: not_exists templates under
// ai-specs/recipes/ must nest under overrides/. Reads catalog/, never writes it.
func TestExtInitPortCatalogNotExistsTemplateTargetsUseOverrides(t *testing.T) {
	want := []string{
		"ai-specs/recipes/worktree-flow/overrides/bin/worktree-cleanup.sh",
	}
	files, err := filepath.Glob(filepath.Join(repoRoot, "catalog", "recipes", "*", "recipe.toml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no catalog recipes found (err=%v)", err)
	}
	sort.Strings(files)
	found := map[string]bool{}
	for _, file := range files {
		id := filepath.Base(filepath.Dir(file))
		if strings.HasPrefix(id, "test-") {
			continue
		}
		parts := extInitPortTemplateSplit.Split(ReadFile(t, file), -1)
		for _, part := range parts[1:] {
			block := extInitPortBlockEnd.Split(part, 2)[0]
			target := extInitPortTarget.FindStringSubmatch(block)
			if target == nil {
				continue
			}
			cond := extInitPortCondition.FindStringSubmatch(block)
			if cond == nil || cond[1] != "not_exists" || !strings.HasPrefix(target[1], "ai-specs/recipes/") {
				continue
			}
			found[target[1]] = true
			if !strings.Contains(target[1], "/overrides/") {
				t.Errorf("%s: not_exists target must nest under overrides/: %s", id, target[1])
			}
		}
	}
	var got []string
	for target := range found {
		got = append(got, target)
	}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("not_exists targets under ai-specs/recipes/:\n got %v\nwant %v", got, want)
	}
}

// vendorProject inits, then declares one toml [[deps]] my-dep from a local repo.
func (e *extInitPort) vendorProject() {
	e.t.Helper()
	repo := extInitPortDepRepo(e.t, e.base, "my-dep")
	e.ok("init", "--no-tui")
	e.writeManifest("[[deps]]\nid = \"my-dep\"\nsource = " + strconv.Quote(repo) + "\n")
}

// test_vendor_writes_to_deps_dir.
func TestExtInitPortVendorWritesToInProjectDepsDir(t *testing.T) {
	e := extInitPortNew(t)
	e.vendorProject()
	e.ok("sync")
	skill := e.path("ai-specs/.deps/my-dep/skills/my-dep/SKILL.md")
	extInitPortWantFile(t, skill)
	if got := ReadFile(t, skill); !strings.Contains(got, "name: my-dep") {
		t.Errorf("vendored SKILL.md lacks `name: my-dep`:\n%s", got)
	}
	extInitPortWantAbsent(t, e.cache(".deps/my-dep/skills/my-dep/SKILL.md"))
}

// test_vendor_does_not_write_to_ai_specs_skills.
func TestExtInitPortVendorDoesNotWriteToAiSpecsSkills(t *testing.T) {
	e := extInitPortNew(t)
	e.vendorProject()
	e.ok("sync")
	extInitPortWantAbsent(t, e.path("ai-specs/skills/my-dep"))
}

// test_warns_when_recipe_command_overwrites_existing_managed_command.
func TestExtInitPortWarnsWhenRecipeCommandOverwritesManagedCommand(t *testing.T) {
	e := extInitPortNew(t)
	e.seedRecipe("ext-mat-cmd-ow", nil, nil, []string{"ext-command-ow"},
		map[string]string{"commands/ext-command-ow.md": "# new managed\n"})
	e.withRecipe("ext-mat-cmd-ow")
	cmd := e.cache("commands/ext-command-ow.md")
	WriteFile(t, cmd, "# previous managed\n")

	r := e.ok("sync")
	if !strings.Contains(r.Stderr, "overwrites existing managed command") {
		t.Errorf("stderr lacks the overwrite warning:\n%s", r.Stderr)
	}
	if got := ReadFile(t, cmd); got == "# previous managed\n" {
		t.Errorf("the managed command was not replaced:\n%s", got)
	}
}

// test_materializes_recipe_dep_skill_to_deps_dir.
func TestExtInitPortMaterializesRecipeDepSkillToCacheDepsDir(t *testing.T) {
	e := extInitPortNew(t)
	repo := extInitPortDepRepo(t, e.base, "dep-skill")
	e.seedRecipe("ext-mat-dep", nil, [][2]string{{"dep-skill", repo}}, nil, nil)
	e.withRecipe("ext-mat-dep")
	e.ok("sync")
	extInitPortWantFile(t, e.cache(".deps/dep-skill/skills/dep-skill/SKILL.md"))
	extInitPortWantAbsent(t, e.path("ai-specs/skills/dep-skill"))
}

// test_local_skills_untouched_by_materialization.
func TestExtInitPortLocalSkillsUntouchedByMaterialization(t *testing.T) {
	e := extInitPortNew(t)
	e.seedRecipe("ext-mat-local", []string{"ext-skill-local"}, nil, nil,
		map[string]string{"skills/ext-skill-local/SKILL.md": "# ext-skill-local\n"})
	e.withRecipe("ext-mat-local")
	local := e.path("ai-specs/skills/local-only/SKILL.md")
	WriteFile(t, local, "local")
	e.ok("sync")
	if got := ReadFile(t, local); got != "local" {
		t.Errorf("local skill rewritten: %q", got)
	}
}
