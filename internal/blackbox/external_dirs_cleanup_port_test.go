// Ported from tests/test_external_dirs.py lines 483-1227 (slice 10K): the cases no
// Go test already pins. See the 10K case map in the slice report.
package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// extCleanPortFx is one project under a resolved base dir, sharing one isolated
// install home across its command sequence.
type extCleanPortFx struct {
	t       *testing.T
	base    string
	home    string
	project string
}

func extCleanPortNew(t *testing.T) *extCleanPortFx {
	t.Helper()
	base := TempDir(t)
	f := &extCleanPortFx{t: t, base: base, home: isolatedHomeIn(t, base, true), project: filepath.Join(base, "prj")}
	mustMkdir(t, f.project)
	return f
}

// extCleanPortInit is extCleanPortNew plus `init --no-tui`.
func extCleanPortInit(t *testing.T) *extCleanPortFx {
	t.Helper()
	f := extCleanPortNew(t)
	f.ok("init", "--no-tui")
	return f
}

func (f *extCleanPortFx) run(args ...string) Result {
	f.t.Helper()
	return RunWith(f.t, f.project, Options{Home: f.home, TmpDir: filepath.Join(f.base, "tmp")}, args...)
}

func (f *extCleanPortFx) ok(args ...string) Result {
	f.t.Helper()
	r := f.run(args...)
	if r.Code != 0 {
		f.t.Fatalf("%v: exit %d\nstdout: %s\nstderr: %s", args, r.Code, r.Stdout, r.Stderr)
	}
	return r
}

func (f *extCleanPortFx) path(rel string) string {
	return filepath.Join(f.project, filepath.FromSlash(rel))
}

func (f *extCleanPortFx) cache(rel string) string {
	return filepath.Join(CacheProjectDir(f.t, f.project, f.home), filepath.FromSlash(rel))
}

func (f *extCleanPortFx) resolved(skill string) string {
	return f.cache("resolved-skills/" + skill + "/SKILL.md")
}

func (f *extCleanPortFx) manifest(sections string) {
	f.t.Helper()
	WriteFile(f.t, f.path("ai-specs/ai-specs.toml"),
		"[project]\nname = 'ext-dirs-fixture'\n\n[agents]\nenabled = ['cursor']\n\n"+sections)
}

func (f *extCleanPortFx) bundledSkill(id string) string {
	return ReadFile(f.t, filepath.Join(f.home, "bundled-skills", id, "SKILL.md"))
}

func (f *extCleanPortFx) bundledCommand(name string) string {
	return ReadFile(f.t, filepath.Join(f.home, "bundled-commands", name))
}

// seedRecipe adds a fresh recipe id to the isolated catalog (never a repo id:
// that would write through the catalog symlink).
func (f *extCleanPortFx) seedRecipe(id string, skills, commands []string, files map[string]string) {
	f.t.Helper()
	lines := []string{"[recipe]", `id = "` + id + `"`, `name = "` + id + `"`,
		`description = "external-dirs fixture recipe"`, `version = "1.0.0"`}
	var provides []string
	if len(skills) > 0 {
		var entries []string
		for _, s := range skills {
			entries = append(entries, `{ id = "`+s+`", source = "bundled" }`)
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
	rdir := PopulateCatalog(f.t, f.home, id, strings.Join(lines, "\n")+"\n")
	for rel, content := range files {
		WriteFile(f.t, filepath.Join(rdir, filepath.FromSlash(rel)), content)
	}
}

func extCleanPortRecipeSection(id string) string {
	return "[recipes." + id + "]\nenabled = true\nversion = \"1.0.0\"\n\n"
}

// seedCommandRecipe seeds a recipe shipping one command and enables it.
func (f *extCleanPortFx) seedCommandRecipe(id, cmd, content string) {
	f.t.Helper()
	f.seedRecipe(id, nil, []string{cmd}, map[string]string{"commands/" + cmd + ".md": content})
	f.manifest(extCleanPortRecipeSection(id))
}

// seedSkillRecipe seeds a recipe shipping one bundled-source skill; the caller
// enables it through extCleanPortRecipeSection.
func (f *extCleanPortFx) seedSkillRecipe(id, skill, body string) {
	f.t.Helper()
	f.seedRecipe(id, []string{skill}, nil, map[string]string{"skills/" + skill + "/SKILL.md": body})
}

// depSection is a toml [[deps]] entry sourced from a local one-skill git repo.
func (f *extCleanPortFx) depSection(id, body string) string {
	f.t.Helper()
	repo := filepath.Join(f.base, "repo-"+id)
	WriteFile(f.t, filepath.Join(repo, "SKILL.md"), body)
	contextPrecedenceGit(f.t, repo, "init", "-q")
	contextPrecedenceGit(f.t, repo, "add", ".")
	contextPrecedenceGit(f.t, repo, "commit", "-q", "-m", "init")
	return "[[deps]]\nid = \"" + id + "\"\nsource = " + strconv.Quote(repo) + "\n\n"
}

func (f *extCleanPortFx) localSkill(name, body string) {
	f.t.Helper()
	WriteFile(f.t, f.path("ai-specs/skills/"+name+"/SKILL.md"), body)
}

func extCleanPortSha(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func extCleanPortWantExists(t *testing.T, path string, want bool, what string) {
	t.Helper()
	_, err := os.Lstat(path)
	if got := err == nil; got != want {
		t.Errorf("%s: %s exists = %v, want %v", what, path, got, want)
	}
}

func extCleanPortWantContent(t *testing.T, path, want string) {
	t.Helper()
	if got := ReadFile(t, path); got != want {
		t.Errorf("%s = %q, want %q", path, got, want)
	}
}

func extCleanPortWantContains(t *testing.T, label, got, sub string) {
	t.Helper()
	if !strings.Contains(got, sub) {
		t.Errorf("%s lacks %q:\n%s", label, sub, got)
	}
}

func extCleanPortWantLacks(t *testing.T, label, got, sub string) {
	t.Helper()
	if strings.Contains(got, sub) {
		t.Errorf("%s contains %q:\n%s", label, sub, got)
	}
}

// ── bundled skill leftovers ──────────────────────────────────────────────────
// The untouched-old-version lock-hash migration (test_removes_untouched_old_
// version_copy_via_lock_hash) is pinned by TestSyncMigratesInProjectCopyViaLockHash.

// BundledLeftoverCleanupTests.test_removes_bundled_leftover_keeps_local_and_customized.
func TestExtCleanPortBundledSkillLeftoverRemovedLocalAndCustomizedKept(t *testing.T) {
	f := extCleanPortInit(t)
	leftover := f.path("ai-specs/skills/harness-lifecycle")
	WriteFile(t, filepath.Join(leftover, "SKILL.md"), f.bundledSkill("harness-lifecycle"))
	local := f.path("ai-specs/skills/my-local-skill")
	WriteFile(t, filepath.Join(local, "SKILL.md"), "# my-local-skill\n")
	customized := f.path("ai-specs/skills/skill-creator")
	WriteFile(t, filepath.Join(customized, "SKILL.md"), "# skill-creator (locally edited)\n")

	f.ok("sync")

	extCleanPortWantExists(t, leftover, false, "bundled leftover should be removed")
	extCleanPortWantExists(t, local, true, "genuine local skill must be preserved")
	extCleanPortWantExists(t, customized, true, "customized copy must be preserved")
	extCleanPortWantContent(t, filepath.Join(customized, "SKILL.md"), "# skill-creator (locally edited)\n")
}

// BundledLeftoverCleanupTests.test_keeps_edited_copy_not_matching_source_or_lock.
func TestExtCleanPortBundledSkillKeepsEditedCopyNotMatchingSourceOrLock(t *testing.T) {
	f := extCleanPortInit(t)
	WriteFile(t, f.path("ai-specs/skills/skill-creator/SKILL.md"), "# genuinely edited by the user\n")
	WriteFile(t, f.path("ai-specs/.ai-specs.lock"),
		"[skills.\"skill-creator\"]\n\"SKILL.md\" = \"0000000000000000\"\n")

	f.ok("sync")

	extCleanPortWantContent(t, f.path("ai-specs/skills/skill-creator/SKILL.md"), "# genuinely edited by the user\n")
}

// ── bundled command leftovers ────────────────────────────────────────────────

// BundledCommandLeftoverCleanupTests.test_removes_bundled_leftover_keeps_local_and_customized.
func TestExtCleanPortBundledCommandLeftoverRemovedLocalAndCustomizedKept(t *testing.T) {
	f := extCleanPortInit(t)
	leftover := f.path("ai-specs/commands/rules-audit.md")
	WriteFile(t, leftover, f.bundledCommand("rules-audit.md"))
	local := f.path("ai-specs/commands/my-local-command.md")
	WriteFile(t, local, "# my-local-command\n")
	customized := f.path("ai-specs/commands/skills-as-rules.md")
	WriteFile(t, customized, "# skills-as-rules (locally edited)\n")

	r := f.ok("sync")

	extCleanPortWantExists(t, leftover, false, "bundled leftover should be removed")
	extCleanPortWantContent(t, local, "# my-local-command\n")
	extCleanPortWantContent(t, customized, "# skills-as-rules (locally edited)\n")
	extCleanPortWantContains(t, "sync output", r.Output(), "customized")
}

// BundledCommandLeftoverCleanupTests.test_removes_untouched_old_version_copy_via_lock_hash.
func TestExtCleanPortBundledCommandRemovesOldVersionCopyViaLockHash(t *testing.T) {
	f := extCleanPortInit(t)
	old := f.path("ai-specs/commands/rules-audit.md")
	content := "# rules-audit (older CLI version, untouched)\n"
	WriteFile(t, old, content)
	WriteFile(t, f.path("ai-specs/.ai-specs.lock"),
		"[commands]\n\"rules-audit.md\" = \""+extCleanPortSha(content)+"\"\n")

	f.ok("sync")

	extCleanPortWantExists(t, old, false, "untouched managed copy should be removed via lock hash")
}

// BundledCommandLeftoverCleanupTests.test_keeps_edited_copy_not_matching_source_or_lock.
func TestExtCleanPortBundledCommandKeepsEditedCopyNotMatchingSourceOrLock(t *testing.T) {
	f := extCleanPortInit(t)
	edited := f.path("ai-specs/commands/rules-audit.md")
	WriteFile(t, edited, "# genuinely edited by the user\n")
	WriteFile(t, f.path("ai-specs/.ai-specs.lock"), "[commands]\n\"rules-audit.md\" = \"0000000000000000\"\n")

	f.ok("sync")

	extCleanPortWantContent(t, edited, "# genuinely edited by the user\n")
}

// BundledCommandLeftoverCleanupTests.test_no_bundled_counterpart_is_untouched.
func TestExtCleanPortBundledCommandWithoutCounterpartUntouched(t *testing.T) {
	f := extCleanPortInit(t)
	onlyLocal := f.path("ai-specs/commands/totally-local.md")
	WriteFile(t, onlyLocal, "# no bundled counterpart\n")

	f.ok("sync")

	extCleanPortWantContent(t, onlyLocal, "# no bundled counterpart\n")
}

// ── recipe command leftovers ─────────────────────────────────────────────────

const extCleanPortHandAuthored = "local hand-authored wins"

// RecipeCommandLeftoverCleanupTests.test_removes_untouched_recipe_copy_and_merge_stays_silent.
func TestExtCleanPortRecipeCommandUntouchedCopyRemovedAndMergeSilent(t *testing.T) {
	f := extCleanPortInit(t)
	const content = "# recipe command\n"
	f.seedCommandRecipe("ext-cmd-clean", "pr-create", content)
	local := f.path("ai-specs/commands/pr-create.md")
	WriteFile(t, local, content)

	r := f.ok("sync")

	extCleanPortWantExists(t, local, false, "untouched recipe copy")
	extCleanPortWantLacks(t, "sync output", r.Output(), extCleanPortHandAuthored)
	extCleanPortWantContent(t, f.cache("commands/pr-create.md"), content)
}

// RecipeCommandLeftoverCleanupTests.test_preserves_customized_recipe_copy_with_local_warning.
func TestExtCleanPortRecipeCommandCustomizedCopyKeptWithWarning(t *testing.T) {
	f := extCleanPortInit(t)
	f.seedCommandRecipe("ext-cmd-custom", "pr-create", "# recipe command\n")
	local := f.path("ai-specs/commands/pr-create.md")
	WriteFile(t, local, "# customized locally\n")

	r := f.ok("sync")

	extCleanPortWantContent(t, local, "# customized locally\n")
	extCleanPortWantContains(t, "stderr", r.Stderr, "local/customized")
}

// RecipeCommandLeftoverCleanupTests.test_refresh_migrates_cached_recipe_copy.
func TestExtCleanPortRecipeCommandCachedCopyMigrated(t *testing.T) {
	f := extCleanPortInit(t)
	const content = "# recipe-managed command\n"
	WriteFile(t, f.cache("commands/pr-create.md"), content)
	local := f.path("ai-specs/commands/pr-create.md")
	WriteFile(t, local, content)

	r := f.ok("sync")

	extCleanPortWantExists(t, local, false, "migrated recipe copy")
	extCleanPortWantLacks(t, "sync output", r.Output(), extCleanPortHandAuthored)
}

// RecipeCommandLeftoverCleanupTests.test_sync_migrates_first_recipe_copy_before_cache_exists.
func TestExtCleanPortRecipeCommandFirstCopyMigratedBeforeCacheExists(t *testing.T) {
	f := extCleanPortInit(t)
	f.manifest("[recipes.tdd-flow]\nenabled = true\n\n[recipes.tdd-flow.config]\ntest_command = \"python3 -m unittest\"\n")
	local := f.path("ai-specs/commands/tdd.md")
	content := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "tdd-flow", "commands", "tdd.md"))
	WriteFile(t, local, content)
	managed := f.cache("commands/tdd.md")
	extCleanPortWantExists(t, managed, false, "managed copy before sync")

	r := f.ok("sync")

	extCleanPortWantExists(t, local, false, "migrated recipe copy")
	extCleanPortWantLacks(t, "sync output", r.Output(), extCleanPortHandAuthored)
	extCleanPortWantContent(t, managed, content)
}

// RecipeCommandLeftoverCleanupTests.test_removes_untouched_recipe_copy_via_legacy_lock_hash.
func TestExtCleanPortRecipeCommandRemovedViaLegacyLockHash(t *testing.T) {
	f := extCleanPortInit(t)
	local := f.path("ai-specs/commands/pr-create.md")
	const content = "# older recipe command\n"
	WriteFile(t, local, content)
	WriteFile(t, f.path("ai-specs/.ai-specs.lock"),
		"[commands]\n\"pr-create.md\" = \""+extCleanPortSha(content)+"\"\n")

	f.ok("sync")

	extCleanPortWantExists(t, local, false, "untouched recipe copy recorded in the legacy lock")
}

// ── doctor: tracked bundled leftovers ────────────────────────────────────────

func (f *extCleanPortFx) trackedLeftoverLines() []string {
	f.t.Helper()
	var lines []string
	for _, ln := range strings.Split(f.run("doctor").Stdout, "\n") {
		if strings.Contains(ln, "tracked-bundled-leftover") {
			lines = append(lines, ln)
		}
	}
	return lines
}

func (f *extCleanPortFx) trackCommand(content string) string {
	f.t.Helper()
	contextPrecedenceGit(f.t, f.project, "init", "-q")
	cmd := f.path("ai-specs/commands/rules-audit.md")
	WriteFile(f.t, cmd, content)
	contextPrecedenceGit(f.t, f.project, "add", "-A")
	contextPrecedenceGit(f.t, f.project, "commit", "-qm", "track")
	return cmd
}

// TrackedBundledCommandLeftoverTests.test_finds_tracked_command_with_missing_working_tree_copy.
func TestExtCleanPortDoctorFindsTrackedCommandWithMissingWorkingTreeCopy(t *testing.T) {
	f := extCleanPortNew(t)
	cmd := f.trackCommand("# leftover\n")
	if err := os.Remove(cmd); err != nil {
		t.Fatal(err)
	}

	lines := f.trackedLeftoverLines()

	if len(lines) == 0 {
		t.Fatal("doctor must report tracked-bundled-leftover")
	}
	if !strings.Contains(strings.Join(lines, "\n"), "rules-audit") {
		t.Errorf("tracked-bundled-leftover must name rules-audit: %q", lines)
	}
}

// TrackedBundledCommandLeftoverTests.test_empty_when_working_tree_copy_exists.
func TestExtCleanPortDoctorQuietWhenWorkingTreeCopyExists(t *testing.T) {
	f := extCleanPortNew(t)
	f.trackCommand("# still here\n")

	if lines := f.trackedLeftoverLines(); len(lines) != 0 {
		t.Errorf("tracked-bundled-leftover lines = %q, want none", lines)
	}
}

// TrackedBundledCommandLeftoverTests.test_empty_when_not_a_git_work_tree.
func TestExtCleanPortDoctorQuietOutsideGitWorkTree(t *testing.T) {
	f := extCleanPortNew(t)
	mustMkdir(t, f.path("ai-specs/commands"))

	if lines := f.trackedLeftoverLines(); len(lines) != 0 {
		t.Errorf("tracked-bundled-leftover lines = %q, want none", lines)
	}
}

// ── skill resolution precedence ──────────────────────────────────────────────
// All through `sync`, observed in the cache resolved-skills tree. The in-process
// tier order is also pinned by internal/skills TestCollectSkillsPrecedence.

// SkillResolutionTests.test_bundled_fallback_when_no_other_source.
func TestExtCleanPortResolutionBundledFallbackWhenNoOtherSource(t *testing.T) {
	f := extCleanPortInit(t)
	f.ok("sync")
	extCleanPortWantContent(t, f.resolved("harness-lifecycle"), f.bundledSkill("harness-lifecycle"))
}

// SkillResolutionTests.test_dep_precedence_over_bundled.
func TestExtCleanPortResolutionDepBeatsBundled(t *testing.T) {
	f := extCleanPortInit(t)
	f.manifest(f.depSection("harness-lifecycle", "# dep harness\n"))
	f.ok("sync")
	vendored := ReadFile(t, f.path("ai-specs/.deps/harness-lifecycle/skills/harness-lifecycle/SKILL.md"))
	got := ReadFile(t, f.resolved("harness-lifecycle"))
	if got != vendored {
		t.Errorf("resolved = %q, want the vendored dep %q", got, vendored)
	}
	if got == f.bundledSkill("harness-lifecycle") {
		t.Error("dep tier must beat the bundled tier")
	}
}

// SkillResolutionTests.test_local_precedence_over_bundled.
func TestExtCleanPortResolutionLocalBeatsBundled(t *testing.T) {
	f := extCleanPortInit(t)
	f.localSkill("skill-creator", "# local skill-creator\n")
	f.ok("sync")
	got := ReadFile(t, f.resolved("skill-creator"))
	if got != "# local skill-creator\n" {
		t.Errorf("resolved = %q, want the local skill", got)
	}
	if got == f.bundledSkill("skill-creator") {
		t.Error("local tier must beat the bundled tier")
	}
}

// SkillResolutionTests.test_local_precedence_over_recipe.
func TestExtCleanPortResolutionLocalBeatsRecipe(t *testing.T) {
	f := extCleanPortInit(t)
	f.seedSkillRecipe("ext-res-local-recipe", "shared", "# recipe shared\n")
	f.manifest(extCleanPortRecipeSection("ext-res-local-recipe"))
	f.localSkill("shared", "# local shared\n")
	f.ok("sync")
	got := ReadFile(t, f.resolved("shared"))
	if got != "# local shared\n" {
		t.Errorf("resolved = %q, want the local skill", got)
	}
	extCleanPortWantLacks(t, "resolved shared", got, "# recipe shared")
}

// SkillResolutionTests.test_recipe_precedence_over_dep.
func TestExtCleanPortResolutionRecipeBeatsDep(t *testing.T) {
	f := extCleanPortInit(t)
	f.seedSkillRecipe("ext-res-recipe-dep", "shared", "# recipe shared\n")
	f.manifest(extCleanPortRecipeSection("ext-res-recipe-dep") + f.depSection("shared", "# dep shared\n"))
	f.ok("sync")
	got := ReadFile(t, f.resolved("shared"))
	extCleanPortWantContains(t, "resolved shared", got, "# recipe shared")
	extCleanPortWantLacks(t, "resolved shared", got, "# dep shared")
}

// SkillResolutionTests.test_local_precedence_over_all.
func TestExtCleanPortResolutionLocalBeatsEveryTier(t *testing.T) {
	f := extCleanPortInit(t)
	f.seedSkillRecipe("ext-res-local-all", "shared", "# recipe shared\n")
	f.manifest(extCleanPortRecipeSection("ext-res-local-all") + f.depSection("shared", "# dep shared\n"))
	f.localSkill("shared", "# local shared\n")
	f.ok("sync")
	got := ReadFile(t, f.resolved("shared"))
	if got != "# local shared\n" {
		t.Errorf("resolved = %q, want the local skill", got)
	}
	extCleanPortWantLacks(t, "resolved shared", got, "# recipe shared")
	extCleanPortWantLacks(t, "resolved shared", got, "# dep shared")
}

// SkillResolutionTests.test_dep_fallback_when_no_other_source and
// test_inproject_toml_dep_resolves_as_dep (same observation, two skill ids).
func TestExtCleanPortResolutionDepFallbackWhenNoOtherSource(t *testing.T) {
	for _, id := range []string{"only-dep", "only-toml-dep"} {
		t.Run(id, func(t *testing.T) {
			f := extCleanPortInit(t)
			f.manifest(f.depSection(id, "# "+id+" body\n"))
			f.ok("sync")
			vendored := f.path("ai-specs/.deps/" + id + "/skills/" + id + "/SKILL.md")
			extCleanPortWantExists(t, vendored, true, "vendored toml dep")
			extCleanPortWantContent(t, f.resolved(id), ReadFile(t, vendored))
		})
	}
}

// SkillResolutionTests.test_first_seen_recipe_wins_with_warning.
func TestExtCleanPortResolutionFirstSeenRecipeWinsWithWarning(t *testing.T) {
	f := extCleanPortInit(t)
	// A real `sync` refuses two recipes claiming one skill id (primitive
	// conflict), so the staged recipe tier goes through `sync-agent`.
	for _, id := range []string{"ext-res-dup-a", "ext-res-dup-b"} {
		WriteFile(t, f.cache(".recipe/"+id+"/skills/dup/SKILL.md"), "# dup from "+id+"\n")
	}
	preset := filepath.Join(f.base, "empty-recipe-mcp.json")
	WriteFile(t, preset, "{}")

	r := f.ok("sync-agent", "--all", "--recipe-mcp", preset)

	extCleanPortWantContains(t, "stderr", r.Stderr, "skill 'dup' found in multiple recipes; using first-seen from 'ext-res-dup-a'")
	extCleanPortWantContent(t, f.resolved("dup"), "# dup from ext-res-dup-a\n")
}

// SkillResolutionTests.test_first_seen_dep_wins_with_warning.
func TestExtCleanPortResolutionFirstSeenDepWinsWithWarning(t *testing.T) {
	f := extCleanPortInit(t)
	f.manifest(f.depSection("d1", "# d1 body\n") + f.depSection("d2", "# d2 body\n"))
	f.ok("sync")
	// Vendored dep skill ids are dep ids, so the duplicate-id state is staged.
	for _, id := range []string{"d1", "d2"} {
		WriteFile(t, f.path("ai-specs/.deps/"+id+"/skills/dup/SKILL.md"), "# dup from "+id+"\n")
	}
	preset := filepath.Join(f.base, "empty-recipe-mcp.json")
	WriteFile(t, preset, "{}")

	r := f.ok("sync-agent", "--all", "--recipe-mcp", preset)

	extCleanPortWantContains(t, "stderr", r.Stderr, "skill 'dup' found in multiple deps; using first-seen from 'd1'")
	extCleanPortWantContent(t, f.resolved("dup"), "# dup from d1\n")
}

// SkillResolutionTests.test_local_override_silent_no_warning.
func TestExtCleanPortResolutionLocalOverrideIsSilent(t *testing.T) {
	f := extCleanPortInit(t)
	f.seedSkillRecipe("ext-res-silent", "shared", "# recipe shared\n")
	f.manifest(extCleanPortRecipeSection("ext-res-silent"))
	f.localSkill("shared", "# local shared\n")

	r := f.ok("sync")

	extCleanPortWantContent(t, f.resolved("shared"), "# local shared\n")
	extCleanPortWantLacks(t, "stderr", r.Stderr, "found in multiple")
	extCleanPortWantLacks(t, "stderr", r.Stderr, "using first-seen")
}

// ── orphan cleanup ───────────────────────────────────────────────────────────

// OrphanCleanupTests.test_orphan_recipe_directory_removed and
// test_orphan_dep_directory_removed.
func TestExtCleanPortSyncRemovesOrphanOriginDirectories(t *testing.T) {
	for _, rel := range []string{"ai-specs/.recipe/old-recipe", "ai-specs/.deps/old-dep"} {
		t.Run(filepath.Base(rel), func(t *testing.T) {
			f := extCleanPortInit(t)
			WriteFile(t, f.path(rel+"/keep.txt"), "stale")

			f.ok("sync")

			extCleanPortWantExists(t, f.path(rel), false, "orphan origin dir")
		})
	}
}

// OrphanCleanupTests.test_referenced_recipe_preserved. The Python case seeded the
// recipe into one install home and synced under another; one home is used here.
func TestExtCleanPortReferencedRecipeDirPreserved(t *testing.T) {
	f := extCleanPortNew(t)
	f.seedSkillRecipe("ext-orphan-ref", "ext-skill-ref", "# ext-skill-ref\n")
	f.ok("init", "--no-tui")
	f.manifest(extCleanPortRecipeSection("ext-orphan-ref"))
	WriteFile(t, f.cache(".recipe/ext-orphan-ref/keep.txt"), "keep")

	f.ok("sync")

	extCleanPortWantExists(t, f.cache(".recipe/ext-orphan-ref"), true, "referenced recipe dir")
	extCleanPortWantExists(t, f.cache(".recipe/ext-orphan-ref/skills/ext-skill-ref"), true, "materialized skill")
}

// ── resync idempotency ───────────────────────────────────────────────────────

// extCleanPortTree maps every non-.git* file (and symlink) to its sha256.
func extCleanPortTree(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() || strings.Contains(rel, ".git") {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			tree[rel] = "link:" + target
			return err
		}
		data, err := os.ReadFile(path)
		sum := sha256.Sum256(data)
		tree[rel] = hex.EncodeToString(sum[:])
		return err
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
	return tree
}

// ResyncIdempotencyTests.test_sync_is_idempotent.
func TestExtCleanPortSyncIsIdempotent(t *testing.T) {
	f := extCleanPortInit(t)
	f.ok("sync")
	first := extCleanPortTree(t, f.project)
	f.ok("sync")
	second := extCleanPortTree(t, f.project)
	if len(first) == 0 {
		t.Fatal("first sync produced an empty project tree")
	}
	if !reflect.DeepEqual(first, second) {
		t.Errorf("second sync changed the project tree:\n first  %v\n second %v", first, second)
	}
}

// ── pre-upgrade migration smoke ──────────────────────────────────────────────

// CommandRelocationMigrationSmokeTest.test_pre_upgrade_project_migrates_cleanly_on_sync.
func TestExtCleanPortPreUpgradeProjectMigratesCleanlyOnSync(t *testing.T) {
	f := extCleanPortNew(t)
	contextPrecedenceGit(t, f.project, "init", "-q")
	f.ok("init", "--no-tui")

	// `init` on a current CLI never materializes bundled commands: simulate the
	// pre-upgrade (0.16.0-era) committed state by hand.
	rulesAudit := f.bundledCommand("rules-audit.md")
	WriteFile(t, f.path("ai-specs/commands/rules-audit.md"), rulesAudit)
	const customized = "# skills-as-rules (customized by this project)\n"
	WriteFile(t, f.path("ai-specs/commands/skills-as-rules.md"), customized)
	WriteFile(t, f.path("ai-specs/commands/my-local-command.md"), "# my-local-command\n")
	WriteFile(t, f.path("ai-specs/.ai-specs.lock"),
		"[meta]\ncli_version = \"0.16.0\"\nsynced_at = \"2026-07-01T00:00:00Z\"\n\n"+
			"[commands]\n\"rules-audit.md\" = \""+extCleanPortSha(rulesAudit)+"\"\n"+
			"\"skills-as-rules.md\" = \"deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef\"\n\n"+
			"[opted-out]\nfiles = [\"commands/some-other-file.md\"]\n")
	contextPrecedenceGit(t, f.project, "add", "-A")
	contextPrecedenceGit(t, f.project, "commit", "-qm", "pre-upgrade snapshot")
	WriteFile(t, f.path("ai-specs/ai-specs.toml"),
		"[project]\nname = 'migration-fixture'\n\n[agents]\nenabled = ['cursor', 'opencode']\n")

	r := f.ok("sync")

	extCleanPortWantExists(t, f.path("ai-specs/commands/rules-audit.md"), false, "byte-identical bundled copy")
	extCleanPortWantContent(t, f.path("ai-specs/commands/skills-as-rules.md"), customized)
	extCleanPortWantContains(t, "sync output", r.Output(), "customized")
	extCleanPortWantContent(t, f.path("ai-specs/commands/my-local-command.md"), "# my-local-command\n")

	lock := ReadFile(t, f.path("ai-specs/.ai-specs.lock"))
	extCleanPortWantContains(t, "lock", lock, "[meta]")
	extCleanPortWantLacks(t, "lock", lock, "[commands]")
	extCleanPortWantLacks(t, "lock", lock, "[opted-out]")

	for _, agentDir := range []string{".cursor", ".opencode"} {
		for _, name := range []string{"rules-audit.md", "skills-as-rules.md", "my-local-command.md"} {
			path := f.path(agentDir + "/commands/" + name)
			if info, err := os.Stat(path); err != nil || info.IsDir() {
				t.Errorf("%s is not a file (err=%v)", path, err)
			}
		}
		// The customized local copy wins over the bundled/cache tier in fan-out.
		extCleanPortWantContent(t, f.path(agentDir+"/commands/skills-as-rules.md"), customized)
	}
}
