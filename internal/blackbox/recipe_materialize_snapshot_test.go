// Ported from tests/test_recipe_materialize.py: config validation, resolved-config context,
// runtime hooks, brief fragments, stale cleanup and the native-binary guard, observed through
// `sync` and `baseline-brief`.
//
// The package has no TOML parser, so where Python parsed a TOML file the port asserts the exact
// emitted text, which is stronger.
package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// materializeSnapshotField is one recipe config field; an empty def or regex is omitted.
type materializeSnapshotField struct {
	name     string
	required bool
	def      string
	regex    string
}

// materializeSnapshotProject builds a project and an isolated home sharing one base dir.
func materializeSnapshotProject(t *testing.T, recipeSection string) (root, home string) {
	t.Helper()
	base := TempDir(t)
	root = filepath.Join(base, "project")
	mustMkdir(t, filepath.Join(root, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(root, "ai-specs", "commands"))
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'fixture'\n\n[agents]\nenabled = ['claude']\n\n"+recipeSection+"\n")
	return root, isolatedHomeIn(t, base, true)
}

// materializeSnapshotSeed seeds a catalog recipe as a real dir, never writing through a
// symlink into the repository catalog.
func materializeSnapshotSeed(t *testing.T, home, id, toml string, files map[string]string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(repoRoot, "catalog", "recipes", id)); err == nil {
		// Materializes the catalog symlink into per-recipe links so id can be replaced.
		PopulateCatalog(t, home, "materialize-snapshot-anchor", "")
		link := filepath.Join(home, "catalog", "recipes", id)
		if info, err := os.Lstat(link); err == nil && info.Mode()&os.ModeSymlink != 0 {
			if err := os.Remove(link); err != nil {
				t.Fatalf("unlinking catalog recipe %s: %v", id, err)
			}
		}
	}
	dir := PopulateCatalog(t, home, id, toml)
	for rel, content := range files {
		WriteFile(t, filepath.Join(dir, rel), content)
	}
}

// materializeSnapshotHookRecipe seeds a recipe with a config schema and on-sync hooks.
func materializeSnapshotHookRecipe(t *testing.T, home, id string, fields []materializeSnapshotField, hooks []string) {
	t.Helper()
	toml := "[recipe]\nid = \"" + id + "\"\nname = \"R\"\ndescription = \"D\"\nversion = \"1.0\"\n\n"
	for _, f := range fields {
		toml += "[config." + f.name + "]\nrequired = " + strconv.FormatBool(f.required) + "\ntype = \"string\"\n"
		if f.def != "" {
			toml += "default = \"" + f.def + "\"\n"
		}
		if f.regex != "" {
			toml += "[config." + f.name + ".validation]\nregex = \"" + f.regex + "\"\n"
		}
	}
	for _, action := range hooks {
		toml += "\n[[hooks]]\nevent = \"on-sync\"\naction = \"" + action + "\"\n"
	}
	materializeSnapshotSeed(t, home, id, toml, nil)
}

func materializeSnapshotRun(t *testing.T, root, home string, args ...string) Result {
	t.Helper()
	return RunWith(t, root, Options{Home: home, Env: map[string]string{"AI_SPECS_ALLOW_INTERNAL_TEST_RECIPES": "1"}}, args...)
}

// materializeSnapshotSync runs sync and requires exit 0.
func materializeSnapshotSync(t *testing.T, root, home string) Result {
	t.Helper()
	r := materializeSnapshotRun(t, root, home, "sync")
	if r.Code != 0 {
		t.Fatalf("sync exit = %d, want 0\nstdout:\n%s\nstderr:\n%s", r.Code, r.Stdout, r.Stderr)
	}
	return r
}

// materializeSnapshotSyncFails runs sync and requires a non-zero exit.
func materializeSnapshotSyncFails(t *testing.T, root, home string) Result {
	t.Helper()
	r := materializeSnapshotRun(t, root, home, "sync")
	if r.Code == 0 {
		t.Fatalf("sync exit = 0, want non-zero\nstdout:\n%s\nstderr:\n%s", r.Stdout, r.Stderr)
	}
	return r
}

func materializeSnapshotWantIn(t *testing.T, what, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("%s does not contain %q:\n%s", what, want, got)
	}
}

func materializeSnapshotWantNotIn(t *testing.T, what, got, unwanted string) {
	t.Helper()
	if strings.Contains(got, unwanted) {
		t.Errorf("%s contains %q:\n%s", what, unwanted, got)
	}
}

func materializeSnapshotWantFile(t *testing.T, path string) {
	t.Helper()
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		t.Errorf("%s is not a regular file (err=%v)", path, err)
	}
}

func materializeSnapshotWantAbsent(t *testing.T, path, why string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s exists (err=%v): %s", path, err, why)
	}
}

// materializeSnapshotBaseline runs baseline-brief and decodes the resolved-config document.
func materializeSnapshotBaseline(t *testing.T, root, home, name string) map[string]any {
	t.Helper()
	out := filepath.Join(filepath.Dir(root), name)
	r := materializeSnapshotRun(t, root, home, "baseline-brief", "--resolved-config-out", out)
	if r.Code != 0 {
		t.Fatalf("baseline-brief exit = %d, want 0\nstdout:\n%s\nstderr:\n%s", r.Code, r.Stdout, r.Stderr)
	}
	materializeSnapshotWantFile(t, out)
	return materializeSnapshotDecode(t, ReadFile(t, out))
}

func materializeSnapshotDecode(t *testing.T, text string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatalf("not a JSON object (%v):\n%s", err, text)
	}
	return doc
}

// materializeSnapshotGet walks object keys; a missing step fails.
func materializeSnapshotGet(t *testing.T, doc any, path ...string) any {
	t.Helper()
	cur := doc
	for _, key := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			t.Fatalf("at %v: %v is not an object", path, cur)
		}
		if cur, ok = obj[key]; !ok {
			t.Fatalf("at %v: missing key %q", path, key)
		}
	}
	return cur
}

func materializeSnapshotWantString(t *testing.T, doc any, want string, path ...string) {
	t.Helper()
	if got := materializeSnapshotGet(t, doc, path...); got != want {
		t.Errorf("%v = %#v, want %q", path, got, want)
	}
}

func materializeSnapshotCache(t *testing.T, root, home string, parts ...string) string {
	t.Helper()
	return filepath.Join(append([]string{CacheProjectDir(t, root, home)}, parts...)...)
}

// ---------------------------------------------------------------------------
// RecipeMaterializeTests: config validation, regex, shortLink, trello recipe
// ---------------------------------------------------------------------------

func TestMaterializeSnapshotConfigValidationBoardIDRequired(t *testing.T) {
	root, home := materializeSnapshotProject(t, "[recipes.hk]\nenabled = true\n")
	materializeSnapshotHookRecipe(t, home, "hk", []materializeSnapshotField{{name: "board_id", required: true}}, []string{"validate-config"})
	r := materializeSnapshotSyncFails(t, root, home)
	materializeSnapshotWantIn(t, "stderr", r.Stderr, "missing required config field")
	materializeSnapshotWantIn(t, "stderr", r.Stderr, "board_id")
}

func TestMaterializeSnapshotConfigValidationDefaultListOptional(t *testing.T) {
	root, home := materializeSnapshotProject(t, "[recipes.hk]\nenabled = true\n[recipes.hk.config]\nboard_id = 'b1'\n")
	materializeSnapshotHookRecipe(t, home, "hk", []materializeSnapshotField{
		{name: "board_id", required: true},
		{name: "default_list", def: "In Progress"},
	}, []string{"validate-config"})
	materializeSnapshotSync(t, root, home)
}

func TestMaterializeSnapshotConfigValidationEpicListOptional(t *testing.T) {
	root, home := materializeSnapshotProject(t, "[recipes.hk]\nenabled = true\n[recipes.hk.config]\nboard_id = 'b1'\n")
	materializeSnapshotHookRecipe(t, home, "hk", []materializeSnapshotField{
		{name: "board_id", required: true},
		{name: "epic_list", def: "Epic"},
	}, []string{"validate-config"})
	materializeSnapshotSync(t, root, home)
}

func TestMaterializeSnapshotRegexValidationPass(t *testing.T) {
	// Valid 8-char Trello shortLink (accepted by https://mcp.trello.com/v1).
	root, home := materializeSnapshotProject(t,
		"[recipes.hk]\nenabled = true\n[recipes.hk.config]\nboard_id = '7WKHD7dO'\n")
	materializeSnapshotHookRecipe(t, home, "hk", []materializeSnapshotField{
		{name: "board_id", required: true, regex: "^([A-Za-z0-9]{8}|https://trello\\\\.com/b/[A-Za-z0-9]{8}(/.*)?|ari:cloud:trello::board/workspace/[0-9a-fA-F]{24}/[0-9a-fA-F]{24})$"},
	}, []string{"validate-config"})
	materializeSnapshotSync(t, root, home)
}

func TestMaterializeSnapshotRegexValidationFail(t *testing.T) {
	root, home := materializeSnapshotProject(t,
		"[recipes.hk]\nenabled = true\n[recipes.hk.config]\nboard_id = 'not-a-valid-board-id'\n")
	materializeSnapshotHookRecipe(t, home, "hk", []materializeSnapshotField{
		{name: "board_id", required: true, regex: "^[a-f0-9]{24}$"},
	}, []string{"validate-config"})
	r := materializeSnapshotSyncFails(t, root, home)
	materializeSnapshotWantIn(t, "stderr", r.Stderr, "does not match required pattern")
	materializeSnapshotWantIn(t, "stderr", r.Stderr, "board_id")
	materializeSnapshotWantIn(t, "stderr", r.Stderr, "not-a-valid-board-id")
}

func TestMaterializeSnapshotRegexValidationMissingValidationDict(t *testing.T) {
	// board_id declares no regex: must not fail.
	root, home := materializeSnapshotProject(t,
		"[recipes.hk]\nenabled = true\n[recipes.hk.config]\nboard_id = 'valid-board-id-123'\n")
	materializeSnapshotHookRecipe(t, home, "hk", []materializeSnapshotField{{name: "board_id", required: true}}, []string{"validate-config"})
	materializeSnapshotSync(t, root, home)
}

// Same recipe and manifest as the missing-validation-dict case: the Python helper omits the
// validation table for an empty pattern, so only the comment differed.
func TestMaterializeSnapshotRegexValidationEmptyPattern(t *testing.T) {
	// An empty pattern means the regex is skipped.
	root, home := materializeSnapshotProject(t,
		"[recipes.hk]\nenabled = true\n[recipes.hk.config]\nboard_id = 'valid-board-id-123'\n")
	materializeSnapshotHookRecipe(t, home, "hk", []materializeSnapshotField{{name: "board_id", required: true}}, []string{"validate-config"})
	materializeSnapshotSync(t, root, home)
}

func TestMaterializeSnapshotLegacy24HexRejectionOnBoardID(t *testing.T) {
	root, home := materializeSnapshotProject(t,
		"[recipes.hk]\nenabled = true\n[recipes.hk.config]\nboard_id = '69ec0a2099ea20956e371d62'\n")
	materializeSnapshotHookRecipe(t, home, "hk", []materializeSnapshotField{{name: "board_id", required: true}}, []string{"validate-config"})
	r := materializeSnapshotSyncFails(t, root, home)
	// Bare legacy 24-hex objectId must be rejected with a migration error.
	materializeSnapshotWantIn(t, "stderr", r.Stderr, "bare legacy 24-hex objectId")
	materializeSnapshotWantIn(t, "stderr", r.Stderr, "shortLink")
}

func TestMaterializeSnapshotAllowsShortLinkBoardID(t *testing.T) {
	root, home := materializeSnapshotProject(t,
		"[recipes.hk]\nenabled = true\n[recipes.hk.config]\nboard_id = '7WKHD7dO'\n")
	materializeSnapshotHookRecipe(t, home, "hk", []materializeSnapshotField{{name: "board_id", required: true}}, []string{"validate-config"})
	materializeSnapshotSync(t, root, home)
}

func TestMaterializeSnapshotShortlinkNonBoardIDFieldIgnored(t *testing.T) {
	// 8 chars on a non-board_id field must not trigger the shortLink error.
	root, home := materializeSnapshotProject(t,
		"[recipes.hk]\nenabled = true\n[recipes.hk.config]\nother_field = 'AbCd1234'\n")
	materializeSnapshotHookRecipe(t, home, "hk", []materializeSnapshotField{{name: "other_field", required: true}}, []string{"validate-config"})
	materializeSnapshotSync(t, root, home)
}

func TestMaterializeSnapshotMaterializeTrelloMCPWorkflowRecipe(t *testing.T) {
	root, home := materializeSnapshotProject(t,
		"[recipes.tracker-flow]\nenabled = true\n"+
			"[recipes.tracker-flow.config]\nboard_id = 'abc123'\n")
	materializeSnapshotSeed(t, home, "tracker-flow",
		"[recipe]\n"+
			"id = \"tracker-flow\"\n"+
			"name = \"Trello MCP Workflow\"\n"+
			"description = \"Trello-based project tracking\"\n"+
			"version = \"1.0\"\n"+
			"[[capabilities]]\nid = \"tracker\"\n"+
			"[[hooks]]\nevent = \"on-sync\"\naction = \"validate-config\"\n"+
			"[[hooks]]\nevent = \"on-sync\"\naction = \"bootstrap-board\"\n"+
			"[[hooks]]\nevent = \"on-sync\"\naction = \"link-trello-card\"\n"+
			"[[hooks]]\nevent = \"on-sync\"\naction = \"sync-card-state\"\n"+
			"[[hooks]]\nevent = \"on-sync\"\naction = \"comment-verification\"\n"+
			"[config.board_id]\nrequired = true\ntype = \"string\"\n"+
			"[config.default_list]\nrequired = false\ntype = \"string\"\n"+
			"default = \"In Progress\"\n"+
			"[config.epic_list]\nrequired = false\ntype = \"string\"\n"+
			"default = \"Epic\"\n"+
			"[[provides.skills]]\nid = \"trello-pm-workflow\"\nsource = \"bundled\"\n",
		map[string]string{"skills/trello-pm-workflow/SKILL.md": "# Trello PM Workflow\n"})
	materializeSnapshotSync(t, root, home)
	skill := materializeSnapshotCache(t, root, home, ".recipe", "tracker-flow", "skills", "trello-pm-workflow")
	if info, err := os.Stat(skill); err != nil || !info.IsDir() {
		t.Errorf("%s is not a directory (err=%v)", skill, err)
	}
	materializeSnapshotWantFile(t, filepath.Join(skill, "SKILL.md"))
	marker := materializeSnapshotCache(t, root, home, ".recipe", "tracker-flow", "bootstrap-ready")
	materializeSnapshotWantFile(t, marker)
	materializeSnapshotWantIn(t, "bootstrap marker", ReadFile(t, marker), "board_id=abc123")
}

// ---------------------------------------------------------------------------
// ResolvedConfigContextTests: resolved-config carries project_root and topology
// ---------------------------------------------------------------------------

// materializeSnapshotContextProject builds the topology fixture; empty strings omit a field.
func materializeSnapshotContextProject(t *testing.T, topology, projectTopology string) (root, home string) {
	t.Helper()
	base := TempDir(t)
	root = filepath.Join(base, "project")
	mustMkdir(t, filepath.Join(root, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(root, "ai-specs", "commands"))
	text := "[project]\nname = 'ctx'\n"
	if projectTopology != "" {
		text += "repo_topology = '" + projectTopology + "'\n"
	}
	text += "\n[agents]\nenabled = ['claude']\n"
	if topology != "" {
		text += "[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\nrepo_topology = '" + topology + "'\n"
	}
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), text)
	return root, isolatedHomeIn(t, base, true)
}

func TestMaterializeSnapshotResolvedConfigCarriesProjectRoot(t *testing.T) {
	root, home := materializeSnapshotContextProject(t, "", "")
	materializeSnapshotSync(t, root, home)
	data := materializeSnapshotBaseline(t, root, home, "resolved.json")
	materializeSnapshotWantString(t, data, root, "project_root")
}

func TestMaterializeSnapshotResolvedConfigCarriesStableMonorepoAppsTopology(t *testing.T) {
	root, home := materializeSnapshotContextProject(t, "monorepo-apps", "")
	materializeSnapshotSync(t, root, home)
	data := materializeSnapshotBaseline(t, root, home, "resolved.json")
	materializeSnapshotWantString(t, data, "monorepo-apps", "topology", "resolved")
	materializeSnapshotWantString(t, data, "config", "topology", "via")
}

func TestMaterializeSnapshotResolvedConfigOnlyAlsoCarriesContext(t *testing.T) {
	root, home := materializeSnapshotContextProject(t, "", "")
	// Same document as baseline-brief; the -only mode is pinned by internal/sync/resolvedconfigonly_test.go.
	data := materializeSnapshotBaseline(t, root, home, "resolved-only.json")
	materializeSnapshotWantString(t, data, root, "project_root")
	materializeSnapshotGet(t, data, "topology")
}

func TestMaterializeSnapshotProjectFieldWinsInResolvedConfig(t *testing.T) {
	root, home := materializeSnapshotContextProject(t, "standalone", "monorepo-apps")
	materializeSnapshotSync(t, root, home)
	data := materializeSnapshotBaseline(t, root, home, "resolved.json")
	materializeSnapshotWantString(t, data, "monorepo-apps", "topology", "resolved")
	materializeSnapshotWantString(t, data, "monorepo-apps", "topology", "configured")
	materializeSnapshotWantString(t, data, "project", "topology", "source")
}

func TestMaterializeSnapshotRecordsProjectTopologyIntoTheRuntimeSnapshot(t *testing.T) {
	root, home := materializeSnapshotContextProject(t, "standalone", "monorepo-apps")
	materializeSnapshotSync(t, root, home)
	// Exact text instead of a parsed snapshot["worktree_gate"]["repo_topology"].
	snapshot := ReadFile(t, materializeSnapshotCache(t, root, home, "runtime.toml"))
	materializeSnapshotWantIn(t, "runtime.toml", snapshot, "[worktree_gate]\n")
	section := snapshot[strings.Index(snapshot, "[worktree_gate]\n")+len("[worktree_gate]\n"):]
	if i := strings.Index(section, "\n["); i >= 0 {
		section = section[:i]
	}
	materializeSnapshotWantIn(t, "[worktree_gate] section", section, "repo_topology = \"monorepo-apps\"\n")
	for _, retired := range []string{
		filepath.Join(root, "ai-specs", "recipes", "worktree-flow", "hooks", "worktree-gate.sh"),
		filepath.Join(root, "ai-specs", "recipes", "worktree-flow", "overrides", "bin", "worktree-cleanup.sh"),
	} {
		materializeSnapshotWantAbsent(t, retired, filepath.Base(retired)+" is CLI-served, not materialized")
	}
}

// ---------------------------------------------------------------------------
// RuntimeHookMaterializeTests
// ---------------------------------------------------------------------------

// materializeSnapshotHookProject stages a runtime-hook recipe; returns root, home and recipe id.
func materializeSnapshotHookProject(t *testing.T, configSection, configOverride string) (root, home, id string) {
	t.Helper()
	base := TempDir(t)
	home = isolatedHomeIn(t, base, true)
	id = "wt-hook"
	materializeSnapshotSeed(t, home, id,
		"[recipe]\n"+
			"id = \""+id+"\"\n"+
			"name = \"WT Hook\"\n"+
			"description = \"D\"\n"+
			"version = \"1.0\"\n"+
			configSection+
			"[[provides.hooks]]\n"+
			"id = \"gate\"\n"+
			"event = \"pre-tool-use\"\n"+
			"script = \"hooks/gate.sh\"\n"+
			"matcher = \"Edit|Write\"\n"+
			"blocking = true\n",
		map[string]string{"hooks/gate.sh": "#!/usr/bin/env bash\nexit 0\n"})
	root = filepath.Join(base, "project")
	mustMkdir(t, filepath.Join(root, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(root, "ai-specs", "commands"))
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'p'\n\n[agents]\nenabled = ['claude']\n\n"+
			"[recipes."+id+"]\nenabled = true\nversion = '1.0'\n"+configOverride)
	return root, home, id
}

// materializeSnapshotManagedHooks returns the claude PreToolUse entries managed for id's gate hook.
func materializeSnapshotManagedHooks(t *testing.T, root, id string) []map[string]any {
	t.Helper()
	settings := materializeSnapshotDecode(t, ReadFile(t, filepath.Join(root, ".claude", "settings.json")))
	entries, ok := materializeSnapshotGet(t, settings, "hooks", "PreToolUse").([]any)
	if !ok {
		t.Fatalf("hooks.PreToolUse is not an array in %v", settings)
	}
	var managed []map[string]any
	for _, entry := range entries {
		if e, ok := entry.(map[string]any); ok && e["_ai_specs_managed"] == "ai-specs:hooks:"+id+":gate" {
			managed = append(managed, e)
		}
	}
	return managed
}

func TestMaterializeSnapshotScriptMaterializedExecutableAtNeutralPath(t *testing.T) {
	root, home, id := materializeSnapshotHookProject(t, "", "")
	materializeSnapshotSync(t, root, home)
	script := filepath.Join(root, "ai-specs", "recipes", id, "hooks", "gate.sh")
	info, err := os.Stat(script)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("hook script should materialize at neutral path %s (err=%v)", script, err)
	}
	if info.Mode()&0o100 == 0 {
		t.Errorf("hook script should be executable, mode %v", info.Mode())
	}
}

func TestMaterializeSnapshotResolvedHooksOutShape(t *testing.T) {
	root, home, id := materializeSnapshotHookProject(t, "", "")
	// The resolved-hooks document is pinned in internal/sync/materialize_hooks_test.go;
	// here the hook must reach the claude config with the neutral path and managed identity.
	materializeSnapshotSync(t, root, home)
	managed := materializeSnapshotManagedHooks(t, root, id)
	if len(managed) != 1 {
		t.Fatalf("managed hook entries = %d, want 1: %v", len(managed), managed)
	}
	if got := managed[0]["matcher"]; got != "Edit|Write" {
		t.Errorf("matcher = %#v, want %q", got, "Edit|Write")
	}
	materializeSnapshotWantString(t, managed[0]["hooks"].([]any)[0], "$CLAUDE_PROJECT_DIR/ai-specs/recipes/"+id+"/hooks/gate.sh", "command")
}

func TestMaterializeSnapshotResolvedHooksEnvCarriesConfig(t *testing.T) {
	root, home, id := materializeSnapshotHookProject(t,
		"[config.WORKTREE_GATE_PROTECTED]\n"+
			"required = false\n"+
			"type = \"string\"\n"+
			"default = \"main\"\n"+
			"[config.worktrees_dir]\n"+
			"required = false\n"+
			"type = \"string\"\n"+
			"default = \".worktrees\"\n",
		"[recipes.wt-hook.config]\nWORKTREE_GATE_PROTECTED = 'main development'\n")
	// The env export is pinned in internal/sync/materialize_hooks_test.go;
	// here the exported env must reach the claude wiring.
	materializeSnapshotSync(t, root, home)
	managed := materializeSnapshotManagedHooks(t, root, id)
	if len(managed) == 0 {
		t.Fatalf("no managed hook entry for %s", id)
	}
	hook := managed[0]["hooks"].([]any)[0]
	materializeSnapshotWantString(t, hook, "main development", "env", "WORKTREE_GATE_PROTECTED")
	if _, present := materializeSnapshotGet(t, hook, "env").(map[string]any)["worktrees_dir"]; present {
		t.Errorf("env carries worktrees_dir: %v", hook)
	}
}

// ---------------------------------------------------------------------------
// FragmentsToJsonTests: brief fragments render section by section through sync
// ---------------------------------------------------------------------------

// materializeSnapshotFragmentsAgents seeds a recipe with briefTOML, syncs and returns AGENTS.md.
func materializeSnapshotFragmentsAgents(t *testing.T, briefTOML string) string {
	t.Helper()
	base := TempDir(t)
	home := isolatedHomeIn(t, base, true)
	materializeSnapshotSeed(t, home, "frag-recipe",
		"[recipe]\nid = \"frag-recipe\"\nname = \"Frag\"\ndescription = \"D\"\nversion = \"1.0\"\n"+briefTOML, nil)
	root := filepath.Join(base, "project")
	mustMkdir(t, filepath.Join(root, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(root, "ai-specs", "commands"))
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'frag'\n\n[agents]\nenabled = ['claude']\n\n[recipes.frag-recipe]\nenabled = true\n")
	materializeSnapshotSync(t, root, home)
	path := filepath.Join(root, "AGENTS.md")
	materializeSnapshotWantFile(t, path)
	return ReadFile(t, path)
}

func TestMaterializeSnapshotFragmentsNoneInputReturnsEmptyDict(t *testing.T) {
	// No [provides.brief]: no section rendered at all.
	agents := materializeSnapshotFragmentsAgents(t, "")
	materializeSnapshotWantNotIn(t, "AGENTS.md", agents, "## Workflow Rules")
	materializeSnapshotWantNotIn(t, "AGENTS.md", agents, "## Runtime Flow")
}

func TestMaterializeSnapshotFragmentsOnlyWorkflowRulesPopulated(t *testing.T) {
	agents := materializeSnapshotFragmentsAgents(t, "[provides.brief]\nworkflow_rules = [\"Do X.\"]\n")
	materializeSnapshotWantIn(t, "AGENTS.md", agents, "## Workflow Rules")
	materializeSnapshotWantIn(t, "AGENTS.md", agents, "Do X.")
}

func TestMaterializeSnapshotFragmentsKeySetInOutput(t *testing.T) {
	// A keyed mcp_descriptions fragment renders as the description of its MCP id.
	agents := materializeSnapshotFragmentsAgents(t,
		"[provides.brief]\nmcp_descriptions = [{ key = \"foo\", text = \"Context here.\" }]\n")
	materializeSnapshotWantIn(t, "AGENTS.md", agents, "## Runtime MCPs")
	materializeSnapshotWantIn(t, "AGENTS.md", agents, "foo")
	materializeSnapshotWantIn(t, "AGENTS.md", agents, "Context here.")
}

func TestMaterializeSnapshotFragmentsNoneSectionsOmitted(t *testing.T) {
	agents := materializeSnapshotFragmentsAgents(t, "[provides.brief]\nworkflow_rules = [\"Rule.\"]\n")
	materializeSnapshotWantIn(t, "AGENTS.md", agents, "## Workflow Rules")
	materializeSnapshotWantIn(t, "AGENTS.md", agents, "Rule.")
	// Useful Commands always renders (CLI default), so it is not fragment evidence.
	for _, section := range []string{"## Runtime Flow", "## Context Sources", "## Conflict Policy", "## Runtime MCPs"} {
		materializeSnapshotWantNotIn(t, "AGENTS.md", agents, section)
	}
}

func TestMaterializeSnapshotFragmentsAllSectionsPopulated(t *testing.T) {
	agents := materializeSnapshotFragmentsAgents(t,
		"[provides.brief]\n"+
			"runtime_flow = [\"Flow.\"]\n"+
			"context_sources = [{ key = \"k1\", text = \"Ctx.\" }]\n"+
			"conflict_policy = [\"Policy.\"]\n"+
			"workflow_rules = [\"Rule.\"]\n"+
			"useful_commands = [\"Cmd.\"]\n"+
			"mcp_descriptions = [{ key = \"srv\", text = \"Desc.\" }]\n")
	for _, text := range []string{"Flow.", "Ctx.", "Policy.", "Rule.", "Cmd.", "Desc."} {
		materializeSnapshotWantIn(t, "AGENTS.md", agents, text)
	}
	for _, section := range []string{"## Runtime Flow", "## Context Sources", "## Conflict Policy",
		"## Workflow Rules", "## Useful Commands", "## Runtime MCPs"} {
		materializeSnapshotWantIn(t, "AGENTS.md", agents, section)
	}
}

// ---------------------------------------------------------------------------
// BriefFragmentsMaterializeIntegrationTests
// ---------------------------------------------------------------------------

func materializeSnapshotBriefStage(t *testing.T, id, name, briefTOML string) (root, home string) {
	t.Helper()
	base := TempDir(t)
	home = isolatedHomeIn(t, base, true)
	materializeSnapshotSeed(t, home, id,
		"[recipe]\nid = \""+id+"\"\nname = \""+name+"\"\ndescription = \"D\"\nversion = \"1.0\"\n"+briefTOML, nil)
	root = filepath.Join(base, "project")
	mustMkdir(t, filepath.Join(root, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(root, "ai-specs", "commands"))
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'fixture'\n\n[agents]\nenabled = ['claude']\n\n"+
			"[recipes."+id+"]\nenabled = true\nversion = \"1.0\"\n")
	return root, home
}

func TestMaterializeSnapshotAttachesBriefFragmentsForRecipeWithBrief(t *testing.T) {
	// sync path: [provides.brief] fragments render into AGENTS.md.
	root, home := materializeSnapshotBriefStage(t, "my-recipe", "My-Recipe",
		"[provides.brief]\nworkflow_rules = [\"Do not push to main directly.\"]\n")
	materializeSnapshotSync(t, root, home)
	agents := ReadFile(t, filepath.Join(root, "AGENTS.md"))
	materializeSnapshotWantIn(t, "AGENTS.md", agents, "## Workflow Rules")
	materializeSnapshotWantIn(t, "AGENTS.md", agents, "Do not push to main directly.")
}

func TestMaterializeSnapshotNoBriefFragmentsKeyAbsentForRecipeWithoutBrief(t *testing.T) {
	// sync path: no [provides.brief], no fragment rendering.
	root, home := materializeSnapshotBriefStage(t, "no-brief-recipe", "No-Brief-Recipe", "")
	materializeSnapshotSync(t, root, home)
	materializeSnapshotWantNotIn(t, "AGENTS.md", ReadFile(t, filepath.Join(root, "AGENTS.md")), "## Workflow Rules")
}

func TestMaterializeSnapshotBuildResolvedConfigOnlyAttachesBriefFragments(t *testing.T) {
	root, home := materializeSnapshotBriefStage(t, "brief-recipe", "Brief-Recipe",
		"[provides.brief]\nworkflow_rules = [\"A rule from brief-recipe.\"]\n")
	data := materializeSnapshotBaseline(t, root, home, "resolved-config.json")
	fragments := materializeSnapshotGet(t, data, "recipes", "brief-recipe", "brief_fragments")
	rules, ok := materializeSnapshotGet(t, fragments, "workflow_rules").([]any)
	if !ok || len(rules) == 0 {
		t.Fatalf("workflow_rules is not a non-empty array: %v", fragments)
	}
	materializeSnapshotWantString(t, rules[0], "A rule from brief-recipe.", "text")
}

// ---------------------------------------------------------------------------
// StaleCleanupOverrideTests
// ---------------------------------------------------------------------------

var materializeSnapshotVersionLine = regexp.MustCompile(`(?m)^version\s*=\s*"([^"]+)"`)

// materializeSnapshotWorktreeProject enables the real catalog worktree-flow at its current version.
func materializeSnapshotWorktreeProject(t *testing.T) (root, home, cleanup string) {
	t.Helper()
	recipe := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "worktree-flow", "recipe.toml"))
	m := materializeSnapshotVersionLine.FindStringSubmatch(recipe)
	if m == nil {
		t.Fatalf("worktree-flow recipe.toml has no version line")
	}
	root, home = materializeSnapshotProject(t, "[recipes.worktree-flow]\nenabled = true\nversion = \""+m[1]+"\"\n")
	cleanup = filepath.Join(root, "ai-specs", "recipes", "worktree-flow", "overrides", "bin", "worktree-cleanup.sh")
	return root, home, cleanup
}

func TestMaterializeSnapshotOrdinarySyncNeverCreatesTheOverride(t *testing.T) {
	root, home, dest := materializeSnapshotWorktreeProject(t)
	materializeSnapshotWantAbsent(t, dest, "precondition")
	r := materializeSnapshotSync(t, root, home)
	materializeSnapshotWantAbsent(t, dest, "the cleanup launcher is retired; the CLI verb replaces it")
	materializeSnapshotWantNotIn(t, "stderr", r.Stderr, "not refreshed")
	materializeSnapshotWantNotIn(t, "stderr", r.Stderr, "condition=not_exists")
}

func TestMaterializeSnapshotAStaleOverrideIsRemovedEvenWhenEdited(t *testing.T) {
	// A user-modified copy is still removed, with one notice.
	root, home, dest := materializeSnapshotWorktreeProject(t)
	WriteFile(t, dest, "# customized override\n")
	r := materializeSnapshotSync(t, root, home)
	materializeSnapshotWantAbsent(t, dest, "the retired override is removed")
	materializeSnapshotWantIn(t, "stderr", r.Stderr, "removed user-modified worktree-cleanup.sh override")
}

// ---------------------------------------------------------------------------
// NativeBinaryGuardTests
// ---------------------------------------------------------------------------

func TestMaterializeSnapshotFixtureRunsTheNativeBinary(t *testing.T) {
	if binary == filepath.Join(repoRoot, "bin", "ai-specs") {
		t.Errorf("fixture must not drive the bash launcher: %s", binary)
	}
	data, err := os.ReadFile(binary)
	if err != nil {
		t.Fatalf("reading %s: %v", binary, err)
	}
	if strings.HasPrefix(string(data), "#!") {
		t.Errorf("fixture must run the compiled binary, %s starts with a shebang", binary)
	}
	base := TempDir(t)
	r := RunWith(t, filepath.Join(base, "project"),
		Options{Home: isolatedHomeIn(t, base, true), NoProjectPath: true}, "version")
	if r.Code != 0 {
		t.Errorf("version exit = %d, want 0\nstderr:\n%s", r.Code, r.Stderr)
	}
}
