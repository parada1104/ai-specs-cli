// Ported from tests/test_sync_pipeline.py (slice 10H: auto-binding, the
// judgment-day fixes, hooks, VCS drops, gate refresh, drift, the CLI-version
// gate and the guard order). Every case drives the CLI and reads its effects.
package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const spGuardPortTrelloBoard = "aabbccddeeff001122334455"

// spGuardPortEnv is one workspace with its shared home; base doubles as TMPDIR.
type spGuardPortEnv struct {
	t        *testing.T
	base, ws string
	home     string
	opts     Options
}

func spGuardPortNew(t *testing.T) *spGuardPortEnv {
	t.Helper()
	base := TempDir(t)
	e := &spGuardPortEnv{t: t, base: base, ws: filepath.Join(base, "workspace")}
	mustMkdir(t, e.ws)
	e.home = isolatedHomeIn(t, base, true)
	e.opts = Options{Home: e.home, TmpDir: base}
	return e
}

func (e *spGuardPortEnv) run(args ...string) Result {
	e.t.Helper()
	return RunWith(e.t, e.ws, e.opts, args...)
}

func (e *spGuardPortEnv) mustRun(args ...string) Result {
	e.t.Helper()
	r := e.run(args...)
	if r.Code != 0 {
		e.t.Fatalf("%s exit %d: %s%s", strings.Join(args, " "), r.Code, r.Stdout, r.Stderr)
	}
	return r
}

func (e *spGuardPortEnv) path(rel string) string { return filepath.Join(e.ws, filepath.FromSlash(rel)) }

// manifest runs init then replaces the manifest.
func (e *spGuardPortEnv) manifest(content string) {
	e.t.Helper()
	e.mustRun("init")
	WriteFile(e.t, e.path("ai-specs/ai-specs.toml"), content)
}

// render inits, writes the manifest, syncs and returns the root AGENTS.md.
func (e *spGuardPortEnv) render(manifest string) string {
	e.t.Helper()
	e.manifest(manifest)
	e.mustRun("sync")
	return ReadFile(e.t, e.path("AGENTS.md"))
}

func spGuardPortWantIn(t *testing.T, text string, needles ...string) {
	t.Helper()
	for _, n := range needles {
		if !strings.Contains(text, n) {
			t.Errorf("missing %q in:\n%s", n, text)
		}
	}
}

func spGuardPortWantNotIn(t *testing.T, text string, needles ...string) {
	t.Helper()
	for _, n := range needles {
		if strings.Contains(text, n) {
			t.Errorf("unexpected %q in:\n%s", n, text)
		}
	}
}

const spGuardPortTrelloVaultManifest = "[project]\n" +
	"name = 'autobind-no-explicit-bindings'\n\n" +
	"[agents]\nenabled = ['claude']\n\n" +
	"[brief]\nintro = \"Auto-binding test brief.\"\n\n" +
	"[recipes.trello-mcp-workflow]\nenabled = true\nversion = '1.2.0'\n" +
	"[recipes.trello-mcp-workflow.config]\nboard_id = '" + spGuardPortTrelloBoard + "'\n\n" +
	"[recipes.vault-canonical-store]\nenabled = true\nversion = '1.2.0'\n" +
	"[recipes.vault-canonical-store.config]\nvault_scope = 'nnodes/test/autobind-scope'\n"

func TestSpGuardPortAutoBindingWithoutExplicitBindings(t *testing.T) {
	e := spGuardPortNew(t)
	agents := e.render(spGuardPortTrelloVaultManifest)

	spGuardPortWantIn(t, agents, spGuardPortTrelloBoard, "nnodes/test/autobind-scope")
}

func TestSpGuardPortResolvedConfigBindingsNonEmptyWithoutExplicitBindings(t *testing.T) {
	e := spGuardPortNew(t)
	e.manifest("[project]\nname = 'autobind-json-check'\n\n" +
		"[recipes.trello-mcp-workflow]\nenabled = true\nversion = '1.2.0'\n" +
		"[recipes.trello-mcp-workflow.config]\nboard_id = '" + spGuardPortTrelloBoard + "'\n\n" +
		"[recipes.vault-canonical-store]\nenabled = true\nversion = '1.2.0'\n" +
		"[recipes.vault-canonical-store.config]\nvault_scope = 'nnodes/test/json-scope'\n")

	out := filepath.Join(e.base, "resolved.json")
	o := e.opts
	o.Env = map[string]string{
		"AI_SPECS_VENDOR_FIXTURE_ROOT": filepath.Join(repoRoot, "tests", "fixtures", "kepano-obsidian-skills"),
	}
	r := RunWith(t, e.ws, o, "baseline-brief", "--resolved-config-out", out)
	if r.Code != 0 {
		t.Fatalf("baseline-brief exit %d: %s%s", r.Code, r.Stdout, r.Stderr)
	}
	var resolved struct {
		Bindings map[string]string `json:"bindings"`
	}
	if err := json.Unmarshal([]byte(ReadFile(t, out)), &resolved); err != nil {
		t.Fatalf("resolved config is not JSON: %v", err)
	}
	if got := resolved.Bindings["tracker"]; got != "trello-mcp-workflow" {
		t.Errorf("tracker binding = %q, want trello-mcp-workflow (bindings %v)", got, resolved.Bindings)
	}
	if got := resolved.Bindings["canonical-store"]; got != "vault-canonical-store" {
		t.Errorf("canonical-store binding = %q, want vault-canonical-store (bindings %v)", got, resolved.Bindings)
	}
}

func TestSpGuardPortGlobalMCPDescriptionRendersWithoutMCPBlock(t *testing.T) {
	e := spGuardPortNew(t)
	agents := e.render("[project]\nname = 'fix1-global-mcp'\n\n" +
		"[agents]\nenabled = ['claude']\n\n" +
		"[mcp.trello]\ncommand = 'npx'\nargs = ['-y', '@trello/mcp']\n\n" +
		"[brief.mcp_descriptions]\n" +
		"trello = \"project tracking through the Roadmap board.\"\n" +
		"engram = \"global persistent memory (no local config block).\"\n")

	spGuardPortWantIn(t, agents,
		"project tracking through the Roadmap board.",
		"global persistent memory (no local config block).",
		"engram")
}

func TestSpGuardPortDescriptionOnlyMCPEntryHasGlobalMarker(t *testing.T) {
	e := spGuardPortNew(t)
	agents := e.render("[project]\nname = 'fix1-global-marker'\n\n" +
		"[agents]\nenabled = ['claude']\n\n" +
		"[brief.mcp_descriptions]\nglobal-only = \"A global MCP with no local config.\"\n")

	spGuardPortWantIn(t, agents, "*(global)*", "A global MCP with no local config.")
}

func TestSpGuardPortStandaloneSyncAgentSubrepoGetsBoardID(t *testing.T) {
	e := spGuardPortNew(t)
	e.manifest("[project]\nname = 'fix2-subrepo-rich'\nsubrepos = ['sub/a']\n\n" +
		"[agents]\nenabled = ['claude']\n\n" +
		"[brief]\nintro = \"Subrepo enrichment test.\"\n\n" +
		"[recipes.trello-mcp-workflow]\nenabled = true\nversion = '1.2.0'\n" +
		"[recipes.trello-mcp-workflow.config]\nboard_id = 'aabbcc112233ddeeff001122'\n")
	mustMkdir(t, e.path("sub/a"))
	WriteFile(t, e.path("AGENTS.md"), "placeholder\n")
	e.mustRun("sync")

	e.mustRun("sync-agent", "--all")

	spGuardPortWantIn(t, ReadFile(t, e.path("sub/a/AGENTS.md")), "aabbcc112233ddeeff001122")
}

func spGuardPortVCSManifest(name, recipe, version, config string) string {
	return "[project]\nname = '" + name + "'\n\n[agents]\nenabled = ['claude']\n\n" +
		"[recipes." + recipe + "]\nenabled = true\nversion = '" + version + "'\n" +
		"[recipes." + recipe + ".config]\n" + config + "\n" +
		"[[bindings]]\ncapability = 'vcs-pr-flow'\nrecipe = '" + recipe + "'\n"
}

func TestSpGuardPortVCSBulletUsesRecipeID(t *testing.T) {
	cases := []struct {
		name, recipe, version, config string
		want                          []string
		wantNot                       []string
	}{
		{"github", "vcs-flow", "1.0.0", "provider = 'github'\nbase_branch = 'main'",
			[]string{"VCS/PR provider: GitHub (`gh` CLI)", "base branch: `main`"}, nil},
		{"gitlab", "vcs-flow", "1.0.0", "provider = 'gitlab'\nbase_branch = 'main'",
			[]string{"VCS/PR provider: GitLab (`glab` CLI)", "base branch: `main`"}, []string{"(`gh` CLI)"}},
		{"bitbucket", "vcs-flow", "1.0.0", "provider = 'bitbucket'\nbase_branch = 'develop'",
			[]string{"VCS/PR provider: Bitbucket (`bb` CLI)", "base branch: `develop`"}, []string{"(`gh` CLI)"}},
		// S6: a retired id is migrated before the bullet renders, so its label follows the id.
		{"retired gitlab id migrates first", "gitlab-mr-flow", "1.2.0", "base_branch = 'main'",
			[]string{"VCS/PR provider: GitLab (`glab` CLI)", "base branch: `main`"}, []string{"(`gh` CLI)"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := spGuardPortNew(t)
			agents := e.render(spGuardPortVCSManifest("fix3-"+tc.name, tc.recipe, tc.version, tc.config))
			spGuardPortWantIn(t, agents, tc.want...)
			spGuardPortWantNotIn(t, agents, tc.wantNot...)
		})
	}
}

func TestSpGuardPortTrelloSectionHasNoRecipeIDParenthetical(t *testing.T) {
	e := spGuardPortNew(t)
	agents := e.render("[project]\nname = 'fix7-trello'\n\n[agents]\nenabled = ['claude']\n\n" +
		"[recipes.trello-mcp-workflow]\nenabled = true\nversion = '1.2.0'\n" +
		"[recipes.trello-mcp-workflow.config]\nboard_id = 'aabbcc112233445566778899'\n\n" +
		"[[bindings]]\ncapability = 'tracker'\nrecipe = 'trello-mcp-workflow'\n")

	spGuardPortWantIn(t, agents, "## Trello Tracking", "aabbcc112233445566778899")
	spGuardPortWantNotIn(t, agents, "(`trello-mcp-workflow`)", "(trello-mcp-workflow)")
}

func spGuardPortTDDManifest(name, brief string) string {
	return "[project]\nname = '" + name + "'\n\n[agents]\nenabled = ['claude']\n\n" + brief +
		"[recipes.tdd-flow]\nenabled = true\nversion = '1.0.0'\n" +
		"[recipes.tdd-flow.config]\ntest_command = './tests/run.sh'\n\n" +
		"[[bindings]]\ncapability = 'test-runner'\nrecipe = 'tdd-flow'\n"
}

func TestSpGuardPortUsefulCommandsDoesNotFabricateValidateSh(t *testing.T) {
	e := spGuardPortNew(t)
	agents := e.render(spGuardPortTDDManifest("fix8-no-fabricate", ""))

	spGuardPortWantIn(t, agents, "./tests/run.sh")
	spGuardPortWantNotIn(t, agents, "validate.sh")
}

func TestSpGuardPortUsefulCommandsExplicitValidateRenders(t *testing.T) {
	e := spGuardPortNew(t)
	agents := e.render(spGuardPortTDDManifest("fix8-explicit-validate",
		"[brief]\nuseful_commands = [\"Full validation: `./tests/validate.sh`\"]\n\n"))

	spGuardPortWantIn(t, agents, "./tests/run.sh", "./tests/validate.sh")
}

func TestSpGuardPortIntegrationBranchRendersAsLabeledLine(t *testing.T) {
	e := spGuardPortNew(t)
	agents := e.render("[project]\nname = 'fix9-branch'\n\n[agents]\nenabled = ['claude']\n\n" +
		"[recipes.worktree-flow]\nenabled = true\nversion = '1.2.2'\n" +
		"[recipes.worktree-flow.config]\nintegration_branch = 'development'\n\n" +
		"[[bindings]]\ncapability = 'worktree-isolation'\nrecipe = 'worktree-flow'\n")

	spGuardPortWantIn(t, agents, "- **Integration branch**: `development`")
}

func TestSpGuardPortEnabledRuntimesRendersAsLabeledLine(t *testing.T) {
	e := spGuardPortNew(t)
	agents := e.render("[project]\nname = 'fix9-runtimes'\n\n[agents]\nenabled = ['claude', 'cursor']\n")

	spGuardPortWantIn(t, agents, "- **Enabled runtimes**: `claude`, `cursor`")
}

func TestSpGuardPortRedactionSentinelIsExactString(t *testing.T) {
	e := spGuardPortNew(t)
	agents := e.render("[project]\nname = 'fix9-redact'\n\n[agents]\nenabled = ['claude']\n\n" +
		"[mcp.demo]\ncommand = 'npx'\nenv = { SECRET_KEY = 'literal-value' }\n")

	spGuardPortWantIn(t, agents, "***REDACTED***")
	spGuardPortWantNotIn(t, agents, "literal-value")
}

func TestSpGuardPortStandaloneSyncAgentForwardsBoundRecipeFields(t *testing.T) {
	e := spGuardPortNew(t)
	e.manifest("[project]\nname = 'fixA-no-temp-leak'\nsubrepos = ['sub/a']\n\n" +
		"[agents]\nenabled = ['claude']\n\n" +
		"[recipes.trello-mcp-workflow]\nenabled = true\nversion = '1.2.0'\n" +
		"[recipes.trello-mcp-workflow.config]\nboard_id = '" + spGuardPortTrelloBoard + "'\n\n" +
		"[[bindings]]\ncapability = 'tracker'\nrecipe = 'trello-mcp-workflow'\n")
	mustMkdir(t, e.path("sub/a"))
	e.mustRun("sync")

	// The Python case also asserted no ai-specs-recipe-mcp-*.json temp survives
	// sync-agent --all, but its glob never saw the CLI's TMPDIR (invoke() built a
	// fresh one per call), so it was vacuous. Measured with a shared TMPDIR it did
	// leave one, and the assertion now lives in
	// TestSyncAgentStandaloneLeavesNoRecipeMCPTemp (internal/blackbox), which runs
	// against the shared TMPDIR the CLI actually sees, next to the fix.
	r := e.run("sync-agent", "--all")
	if r.Code != 0 {
		t.Fatalf("standalone sync-agent --all exit %d:\n%s\n%s", r.Code, r.Stderr, r.Stdout)
	}
	spGuardPortWantIn(t, ReadFile(t, e.path("sub/a/AGENTS.md")), spGuardPortTrelloBoard)
}

func TestSpGuardPortSyncFailsLoudlyOnMissingProjectRoot(t *testing.T) {
	e := spGuardPortNew(t)
	r := RunWith(t, "/nonexistent/project/root", e.opts, "sync")

	if r.Code == 0 {
		t.Errorf("expected non-zero exit for a missing project root, got 0\n%s%s", r.Stdout, r.Stderr)
	}
}

func TestSpGuardPortInvalidBindingExitsNonzero(t *testing.T) {
	e := spGuardPortNew(t)
	e.manifest("[project]\nname = 'invalid-binding-test'\n\n" +
		"[recipes.trello-mcp-workflow]\nenabled = true\nversion = '1.2.0'\n" +
		"[recipes.trello-mcp-workflow.config]\nboard_id = '" + spGuardPortTrelloBoard + "'\n\n" +
		"[[bindings]]\ncapability = 'tracker'\nrecipe = 'nonexistent-recipe'\n")

	r := e.run("sync")

	if r.Code == 0 {
		t.Errorf("expected non-zero exit for an invalid binding, got 0\n%s%s", r.Stdout, r.Stderr)
	}
	spGuardPortWantIn(t, r.Output(), "references disabled/unknown recipe")
}

func TestSpGuardPortSyncFansHookToEveryHarness(t *testing.T) {
	e := spGuardPortNew(t)
	wf := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "worktree-flow", "recipe.toml"))
	m := regexp.MustCompile(`(?m)^version\s*=\s*"([^"]+)"`).FindStringSubmatch(wf)
	if m == nil {
		t.Fatal("worktree-flow recipe.toml has no version")
	}
	e.manifest("[project]\nname = 'hook-fixture'\n\n" +
		"[agents]\nenabled = ['claude', 'cursor', 'opencode', 'pi']\n\n" +
		"[recipes.worktree-flow]\nenabled = true\nversion = '" + m[1] + "'\n" +
		"[recipes.worktree-flow.config]\nintegration_branch = 'development'\n")
	e.mustRun("sync")

	if _, err := os.Stat(e.path("ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh")); err == nil {
		t.Error("the launcher is CLI-served, not materialized")
	}
	var settings struct {
		Hooks struct {
			PreToolUse json.RawMessage `json:"PreToolUse"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(ReadFile(t, e.path(".claude/settings.json"))), &settings); err != nil {
		t.Fatalf("claude settings is not JSON: %v", err)
	}
	if len(settings.Hooks.PreToolUse) == 0 {
		t.Fatal("claude settings has no hooks.PreToolUse")
	}
	// Re-marshalled like json.dumps, so the needle sees the command text only.
	pre := string(settings.Hooks.PreToolUse)
	spGuardPortWantIn(t, pre, "worktree-gate --hook")
	spGuardPortWantNotIn(t, pre, "hooks/worktree-gate.sh")

	opencodeShim := ".opencode/plugin/worktree-flow-worktree-gate.ts"
	for _, rel := range []string{opencodeShim, ".pi/extensions/worktree-flow-worktree-gate.ts"} {
		if info, err := os.Stat(e.path(rel)); err != nil || !info.Mode().IsRegular() {
			t.Errorf("%s is not a generated file: %v", rel, err)
		}
	}
	if _, err := os.Stat(e.path(".cursor/hooks/worktree-flow-worktree-gate.sh")); err == nil {
		t.Error("cursor must skip file-write gates")
	}

	beforeClaude := ReadFile(t, e.path(".claude/settings.json"))
	beforeOC := ReadFile(t, e.path(opencodeShim))
	e.mustRun("sync")
	if got := ReadFile(t, e.path(".claude/settings.json")); got != beforeClaude {
		t.Error("second sync changed claude settings")
	}
	if got := ReadFile(t, e.path(opencodeShim)); got != beforeOC {
		t.Error("second sync changed the opencode shim")
	}
}

// S6: a provider key inside a retired section conflicts with the id's provider,
// so the migration refuses and names the key instead of guessing.
func TestSpGuardPortSyncRefusesProviderKeyInRetiredVCSRecipe(t *testing.T) {
	e := spGuardPortNew(t)
	manifest := spGuardPortVCSManifest("stale-provider-refusal", "gitlab-mr-flow", "1.2.0",
		"base_branch = 'main'\nprovider = 'github'")
	e.manifest(manifest)

	r := e.run("sync")

	if r.Code != 1 {
		t.Fatalf("sync must refuse a provider key in a retired section, exit %d\n%s", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stderr, "already sets provider") {
		t.Errorf("stderr must name the provider key conflict:\n%s", r.Stderr)
	}
	if got := ReadFile(t, e.path("ai-specs/ai-specs.toml")); got != manifest {
		t.Errorf("refused migration changed the manifest:\n%s", got)
	}
}

func TestSpGuardPortDefaultedBaseBranchPropagatesIntoBrief(t *testing.T) {
	e := spGuardPortNew(t)
	agents := e.render("[project]\nname = 'defaulted-base-branch'\n\n[agents]\nenabled = ['claude']\n\n" +
		"[recipes.bitbucket-pr-flow]\nenabled = true\nversion = '1.3.0'\n" +
		"[[bindings]]\ncapability = 'vcs-pr-flow'\nrecipe = 'bitbucket-pr-flow'\n")

	spGuardPortWantIn(t, agents, "VCS/PR provider: Bitbucket (`bb` CLI)", "base branch: `development`")
}

func TestSpGuardPortOrdinarySyncNeverMaterializesTheGateLauncher(t *testing.T) {
	e := spGuardPortNew(t)
	e.manifest("[project]\nname = 'gate-refresh'\nsubrepos = []\n\n[agents]\nenabled = ['claude']\n\n" +
		"[recipes.worktree-flow]\nenabled = true\n\n" +
		"[recipes.worktree-flow.config]\ngate_mode = 'always'\n")
	e.opts.Env = map[string]string{"AI_SPECS_GATE_OFFLINE": "1"}
	e.mustRun("sync")

	rel := "ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh"
	gate := e.path(rel)
	if _, err := os.Stat(gate); err == nil {
		t.Fatal("the gate launcher is CLI-served")
	}

	stale := "# customized stale gate\n"
	WriteFile(t, gate, stale)
	for _, args := range [][]string{{"sync"}, {"sync", "--refresh-gates"}} {
		if r := e.run(args...); r.Code != 0 {
			t.Fatalf("%v exit %d: %s", args, r.Code, r.Stderr)
		}
		if got := ReadFile(t, gate); got != stale {
			t.Errorf("%v rewrote the stale launcher: %q", args, got)
		}
	}
	relSum := sha256.Sum256([]byte(rel))
	contentSum := sha256.Sum256([]byte(stale))
	backup := filepath.Join(CacheProjectDir(t, e.ws, e.home), "backups",
		hex.EncodeToString(relSum[:]), hex.EncodeToString(contentSum[:])+".sh")
	if _, err := os.Stat(backup); err == nil {
		t.Errorf("the retired launcher is not a refresh target, yet a backup exists: %s", backup)
	}
}

func spGuardPortCursorOnly(t *testing.T, name string) *spGuardPortEnv {
	t.Helper()
	e := spGuardPortNew(t)
	e.mustRun("init")
	WriteFile(t, e.path("ai-specs/ai-specs.toml"),
		"[project]\nname = '"+name+"'\n\n[agents]\nenabled = ['cursor']\n")
	return e
}

func TestSpGuardPortCommandFanoutPreservesNonmanagedFiles(t *testing.T) {
	e := spGuardPortCursorOnly(t, "fanout-drift")
	e.mustRun("sync")
	stale := e.path(".cursor/commands/stale.md")
	WriteFile(t, stale, "# stale\n")

	r := e.mustRun("sync")

	if _, err := os.Stat(stale); err != nil {
		t.Errorf("non-managed command file must survive resync: %v", err)
	}
	spGuardPortWantIn(t, r.Stderr, "stale.md")
}

func TestSpGuardPortCursorSkillsSymlinkPointsToResolved(t *testing.T) {
	e := spGuardPortCursorOnly(t, "cursor-skills")
	e.mustRun("sync")

	link := e.path(".cursor/skills")
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf(".cursor/skills must be a symlink: %v", err)
	}
	got, err := filepath.EvalSymlinks(link)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(filepath.Join(CacheProjectDir(t, e.ws, e.home), "resolved-skills"))
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf(".cursor/skills resolves to %s, want %s", got, want)
	}
}

func TestSpGuardPortCursorSkillsRefusesRealDirectory(t *testing.T) {
	e := spGuardPortCursorOnly(t, "cursor-skills-migrate")
	legacy := e.path(".cursor/skills/foo/SKILL.md")
	WriteFile(t, legacy, "# foo\n")

	r := e.run("sync")

	if r.Code != 1 {
		t.Errorf("exit = %d, want 1\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	spGuardPortWantIn(t, r.Stderr, "refuse to overwrite non-symlink:", ".cursor/skills")
	if info, err := os.Lstat(e.path(".cursor/skills")); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Errorf(".cursor/skills must stay a real directory: %v", err)
	}
	if got := ReadFile(t, legacy); got != "# foo\n" {
		t.Errorf("legacy skill = %q, want it untouched", got)
	}
}

func spGuardPortPinnedMismatch(t *testing.T) *spGuardPortEnv {
	t.Helper()
	e := spGuardPortNew(t)
	e.mustRun("init")
	toml := e.path("ai-specs/ai-specs.toml")
	WriteFile(t, toml, strings.TrimRight(ReadFile(t, toml), " \t\r\n")+
		"\n\n[tool]\nversion = \"99.99.99\"\npolicy = \"exact\"\n")
	return e
}

func TestSpGuardPortExactPinMismatchAbortsSync(t *testing.T) {
	e := spGuardPortPinnedMismatch(t)

	r := e.run("sync")

	if r.Code == 0 {
		t.Errorf("exit = 0, want non-zero\n%s%s", r.Stdout, r.Stderr)
	}
	spGuardPortWantIn(t, r.Stderr, "99.99.99")
}

func TestSpGuardPortIgnoreCLIVersionFlagProceedsWithWarning(t *testing.T) {
	e := spGuardPortPinnedMismatch(t)

	r := e.run("sync", "--ignore-cli-version")

	if r.Code != 0 {
		t.Errorf("exit = %d, want 0\n%s", r.Code, r.Stderr)
	}
	spGuardPortWantIn(t, r.Stderr, "ignoring CLI version policy")
}

// explicit runs sync-agent with --source-root/--target and no trailing path.
func (e *spGuardPortEnv) explicit() Result {
	e.t.Helper()
	o := e.opts
	o.NoProjectPath = true
	return RunWith(e.t, e.ws, o, "sync-agent", "--source-root", e.ws, "--target", e.ws)
}

func TestSpGuardPortSyncAgentExplicitFlagsMissingTOMLEmitsInitGuidance(t *testing.T) {
	e := spGuardPortNew(t) // no init: no ai-specs/ai-specs.toml

	r := e.explicit()

	if r.Code == 0 {
		t.Errorf("exit = 0, want non-zero\n%s", r.Output())
	}
	spGuardPortWantIn(t, r.Output(), "ai-specs init")
	spGuardPortWantNotIn(t, r.Output(), "recipe materialize failed", "Traceback (most recent call last)")
}

func TestSpGuardPortSyncAgentExplicitFlagsNoAgentsExitsCleanly(t *testing.T) {
	e := spGuardPortNew(t)
	e.manifest("[project]\nname = 'guard-order-test'\n\n[agents]\nenabled = []\n")

	r := e.explicit()

	if r.Code != 0 {
		t.Errorf("exit = %d, want 0\n%s", r.Code, r.Stderr)
	}
	spGuardPortWantIn(t, r.Output(), "no agents to sync")
	spGuardPortWantNotIn(t, r.Output(), "Traceback (most recent call last)", "ERROR: recipe materialize failed")
}
