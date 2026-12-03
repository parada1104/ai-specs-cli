// Ported from tests/test_sync_pipeline.py lines 649-1361 (slice 10F): subrepo
// fan-out, vendored and local skill frontmatter, and the rich brief. Every case
// drives init + sync (or sync-agent) through the CLI and reads the files it wrote.
package blackbox

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// spSubPortInitManifest is the manifest of the Python init_workspace helper.
const spSubPortInitManifest = "[project]\n" +
	"name = 'fixture-sync'\n" +
	"subrepos = ['packages/a', 'packages/b']\n\n" +
	"[agents]\n" +
	"enabled = ['claude', 'cursor', 'opencode']\n"

type spSubPortEnv struct {
	t  *testing.T
	ws string
	o  Options
}

func (e *spSubPortEnv) path(rel string) string {
	return filepath.Join(e.ws, filepath.FromSlash(rel))
}

func (e *spSubPortEnv) run(args ...string) Result {
	e.t.Helper()
	return RunWith(e.t, e.ws, e.o, args...)
}

// ok runs a verb and fails the test on a non-zero exit.
func (e *spSubPortEnv) ok(args ...string) Result {
	e.t.Helper()
	r := e.run(args...)
	if r.Code != 0 {
		e.t.Fatalf("%s exit %d:\n%s%s", args[0], r.Code, r.Stdout, r.Stderr)
	}
	return r
}

func (e *spSubPortEnv) manifest(content string) {
	e.t.Helper()
	WriteFile(e.t, e.path("ai-specs/ai-specs.toml"), content)
}

func (e *spSubPortEnv) read(rel string) string {
	e.t.Helper()
	return ReadFile(e.t, e.path(rel))
}

// spSubPortNew copies tests/fixtures/sync-workspace/root (packages/a, packages/b)
// into a fresh temp dir and runs init against a home shared by the whole test.
func spSubPortNew(t *testing.T) *spSubPortEnv {
	t.Helper()
	ws := filepath.Join(TempDir(t), "workspace")
	fixture := filepath.Join(repoRoot, "tests", "fixtures", "sync-workspace", "root")
	err := filepath.WalkDir(fixture, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(fixture, path)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(ws, rel), 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(ws, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &spSubPortEnv{t: t, ws: ws, o: Options{Home: IsolatedHome(t, true)}}
	e.ok("init")
	return e
}

// spSubPortInitWorkspace mirrors the Python init_workspace helper: the
// three-agent two-subrepo manifest plus the local-demo skill.
func spSubPortInitWorkspace(t *testing.T) *spSubPortEnv {
	t.Helper()
	e := spSubPortNew(t)
	e.manifest(spSubPortInitManifest)
	e.skill("local-demo", "Demo local skill.", []string{"root"}, []string{"Syncing root workspace"}, "# Local Demo")
	return e
}

// skill mirrors the Python write_local_skill helper (author fixture-suite, v1.0, Apache-2.0).
func (e *spSubPortEnv) skill(name, desc string, scope, autoInvoke []string, body string) {
	e.t.Helper()
	lines := []string{
		"---",
		"name: " + name,
		"description: >",
		"  " + desc,
		"license: Apache-2.0",
		"metadata:",
		"  author: fixture-suite",
		`  version: "1.0"`,
	}
	if len(scope) > 0 {
		lines = append(lines, "  scope:")
		for _, s := range scope {
			lines = append(lines, `    - "`+s+`"`)
		}
	}
	if len(autoInvoke) > 0 {
		lines = append(lines, "  auto_invoke:")
		for _, s := range autoInvoke {
			lines = append(lines, `    - "`+s+`"`)
		}
	}
	if body == "" {
		body = "# " + name
	}
	lines = append(lines, "---", "", body, "")
	WriteFile(e.t, e.path("ai-specs/skills/"+name+"/SKILL.md"), strings.Join(lines, "\n"))
}

func (e *spSubPortEnv) wantFile(rel string) {
	e.t.Helper()
	if info, err := os.Stat(e.path(rel)); err != nil || !info.Mode().IsRegular() {
		e.t.Errorf("%s is not a regular file (err=%v)", rel, err)
	}
}

func (e *spSubPortEnv) wantSymlink(rel string) {
	e.t.Helper()
	if info, err := os.Lstat(e.path(rel)); err != nil || info.Mode()&os.ModeSymlink == 0 {
		e.t.Errorf("%s is not a symlink (err=%v)", rel, err)
	}
}

func (e *spSubPortEnv) wantAbsent(rel string) {
	e.t.Helper()
	if _, err := os.Lstat(e.path(rel)); !os.IsNotExist(err) {
		e.t.Errorf("%s must not exist (err=%v)", rel, err)
	}
}

func spSubPortWantIn(t *testing.T, what, text string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(text, w) {
			t.Errorf("%s missing %q", what, w)
		}
	}
}

func spSubPortWantNotIn(t *testing.T, what, text string, bad ...string) {
	t.Helper()
	for _, b := range bad {
		if strings.Contains(text, b) {
			t.Errorf("%s must not contain %q", what, b)
		}
	}
}

// spSubPortDepRepo builds the one-commit git repo of the Python make_dep_repo helper.
func spSubPortDepRepo(t *testing.T, root string) string {
	t.Helper()
	repo := filepath.Join(root, "dep-skill")
	WriteFile(t, filepath.Join(repo, "SKILL.md"),
		"---\nname: upstream-demo\ndescription: >\n  Upstream vendored skill. Trigger: Upstream trigger.\n---\n\n# Vendored Demo\n")
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "SKILL.md"},
		{"-c", "user.name=Fixture Suite", "-c", "user.email=fixture@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Run(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out.String())
		}
	}
	return repo
}

const spSubPortVendoredManifest = "\n[[deps]]\n" +
	"id = \"vendored-demo\"\n" +
	"source = \"%s\"\n" +
	"scope = [\"root\"]\n" +
	"auto_invoke = [\"Sync vendored metadata\"]\n" +
	"license = \"MIT\"\n" +
	"vendor_attribution = \"fixture-org\"\n"

// spSubPortVendored returns a synced workspace with the vendored-demo dependency.
func spSubPortVendored(t *testing.T) (e *spSubPortEnv, depRepo string) {
	t.Helper()
	e = spSubPortInitWorkspace(t)
	depRepo = spSubPortDepRepo(t, filepath.Dir(e.ws))
	e.manifest(spSubPortInitManifest + strings.Replace(spSubPortVendoredManifest, "%s", depRepo, 1))
	e.ok("sync")
	return e, depRepo
}

const spSubPortRootSkill = "ai-specs/.deps/vendored-demo/skills/vendored-demo/SKILL.md"

// --- subrepo fan-out -------------------------------------------------------

func TestSpSubPortSingleProjectWithoutSubrepos(t *testing.T) {
	e := spSubPortNew(t)
	e.ok("sync")
	e.wantFile("AGENTS.md")
	e.wantAbsent("packages/a/AGENTS.md")
}

func TestSpSubPortEmptySubreposWithGitmodulesDoNotFanOut(t *testing.T) {
	e := spSubPortNew(t)
	e.manifest("[project]\nname = 'fixture-sync'\nsubrepos = []\n\n[agents]\nenabled = ['claude']\n")
	WriteFile(t, e.path(".gitmodules"),
		"[submodule \"packages/a\"]\n\tpath = packages/a\n\turl = ../a.git\n"+
			"[submodule \"packages/b\"]\n\tpath = packages/b\n\turl = ../b.git\n")
	e.ok("sync")
	for _, sub := range []string{"packages/a", "packages/b"} {
		e.wantAbsent(sub + "/AGENTS.md")
	}
}

func TestSpSubPortSyncFansOutRootManagedArtifactsToSubrepos(t *testing.T) {
	e := spSubPortInitWorkspace(t)
	e.ok("sync")

	sub := "packages/a/"
	e.wantFile("AGENTS.md")
	for _, rel := range []string{
		"AGENTS.md", "ai-specs/.gitignore", "ai-specs/skills/local-demo/SKILL.md",
		"ai-specs/commands/skills-as-rules.md", ".cursor/commands/skills-as-rules.md",
		".opencode/skills/local-demo/SKILL.md", ".opencode/commands/skills-as-rules.md",
	} {
		e.wantFile(sub + rel)
	}
	e.wantSymlink(sub + "CLAUDE.md")
	e.wantSymlink(sub + ".claude/skills")
	e.wantAbsent(sub + ".opencode/command")
	spSubPortWantIn(t, sub+"AGENTS.md", e.read(sub+"AGENTS.md"), "fixture-sync")
}

func TestSpSubPortSyncSymlinksOmpNativeAgentsMdSlot(t *testing.T) {
	e := spSubPortNew(t)
	e.manifest("[project]\nname = 'fixture-sync'\nsubrepos = []\n\n[agents]\nenabled = ['omp']\n")
	e.ok("sync")

	e.wantSymlink(".omp/AGENTS.md")
	if got, err := os.Readlink(e.path(".omp/AGENTS.md")); err != nil || got != "../AGENTS.md" {
		t.Errorf(".omp/AGENTS.md -> %q (err=%v), want ../AGENTS.md", got, err)
	}
	got, err1 := filepath.EvalSymlinks(e.path(".omp/AGENTS.md"))
	want, err2 := filepath.EvalSymlinks(e.path("AGENTS.md"))
	if err1 != nil || err2 != nil || got != want {
		t.Errorf(".omp/AGENTS.md resolves to %q, want %q (errs %v, %v)", got, want, err1, err2)
	}
}

// The Python case ran a child process in the subrepo to assert the paths an agent
// reads at startup; the same assertions run here against the resolved paths.
func TestSpSubPortSyncedSubrepoSupportsLocalAgentStartupReadPaths(t *testing.T) {
	e := spSubPortInitWorkspace(t)
	e.ok("sync")

	cwd := e.path("packages/a")
	resolve := func(rel string) string {
		t.Helper()
		p, err := filepath.EvalSymlinks(filepath.Join(cwd, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("resolving %s: %v", rel, err)
		}
		return p
	}
	if got, want := resolve("CLAUDE.md"), filepath.Join(cwd, "AGENTS.md"); got != want {
		t.Errorf("CLAUDE.md resolves to %s, want %s", got, want)
	}
	skills := resolve(".claude/skills")
	if want := filepath.Join(cwd, "ai-specs", "skills"); skills != want {
		t.Errorf(".claude/skills resolves to %s, want %s", skills, want)
	}
	spSubPortWantIn(t, "CLAUDE.md", ReadFile(t, resolve("CLAUDE.md")), "fixture-sync")
	for _, p := range []string{
		filepath.Join(skills, "local-demo", "SKILL.md"),
		filepath.Join(cwd, ".cursor", "commands", "skills-as-rules.md"),
		filepath.Join(cwd, ".opencode", "skills", "local-demo", "SKILL.md"),
		filepath.Join(cwd, ".opencode", "commands", "skills-as-rules.md"),
	} {
		if info, err := os.Stat(p); err != nil || !info.Mode().IsRegular() {
			t.Errorf("%s is not a regular file (err=%v)", p, err)
		}
	}
}

func TestSpSubPortPublicRootSyncAgentFansOutToAllDeclaredSubrepos(t *testing.T) {
	e := spSubPortInitWorkspace(t)
	e.ok("sync-agent", "--all")

	for _, target := range []string{"", "packages/a/", "packages/b/"} {
		e.wantFile(target + "AGENTS.md")
		e.wantFile(target + ".cursor/commands/skills-as-rules.md")
	}
	e.wantFile("packages/a/ai-specs/skills/local-demo/SKILL.md")
	e.wantSymlink("packages/b/CLAUDE.md")
}

func TestSpSubPortSyncStopsOnFirstIncompatibleTargetWrite(t *testing.T) {
	e := spSubPortInitWorkspace(t)
	WriteFile(t, e.path("packages/a/CLAUDE.md"), "manual file")

	r := e.run("sync")

	if r.Code == 0 {
		t.Fatalf("sync exit 0, want non-zero:\n%s%s", r.Stdout, r.Stderr)
	}
	spSubPortWantIn(t, "stderr", r.Stderr, "Stopped on first failure")
	e.wantAbsent("packages/b/AGENTS.md")
}

// --- vendored skill frontmatter --------------------------------------------

func TestSpSubPortSyncNormalizesVendoredSkillFrontmatterAndFansOutByteIdentically(t *testing.T) {
	e, depRepo := spSubPortVendored(t)

	e.wantFile(spSubPortRootSkill)
	content := e.read(spSubPortRootSkill)
	if root, sub := content, e.read("packages/a/ai-specs/skills/vendored-demo/SKILL.md"); root != sub {
		t.Errorf("subrepo skill differs from the root skill\n--- root ---\n%s\n--- subrepo ---\n%s", root, sub)
	}
	spSubPortWantIn(t, "root skill", content,
		`author: "fixture-org"`, `version: "1.0"`, `source: "`+depRepo+`"`,
		`vendor_attribution: "fixture-org"`, "auto_invoke:")
	e.wantAbsent("ai-specs/.skill-registry.md")
	spSubPortWantNotIn(t, "AGENTS.md", e.read("AGENTS.md"), "`vendored-demo`")
}

func TestSpSubPortSyncRewritesHandEditedVendoredFrontmatterFromManifestInputs(t *testing.T) {
	e, _ := spSubPortVendored(t)
	WriteFile(t, e.path(spSubPortRootSkill),
		"---\nname: vendored-demo\ndescription: Manual tamper.\nlicense: GPL-3.0\nmetadata:\n"+
			"  author: manual-edit\n  version: \"9.9\"\n  scope: [root]\n  auto_invoke:\n"+
			"    - \"Manual trigger\"\n---\n\n# Tampered\n")

	e.ok("sync")

	content := e.read(spSubPortRootSkill)
	spSubPortWantIn(t, "root skill", content,
		"license: MIT", `author: "fixture-org"`, `version: "1.0"`,
		"auto_invoke:\n    - \"Sync vendored metadata\"")
	spSubPortWantNotIn(t, "root skill", content, "manual-edit", "Manual tamper")
}

// --- local skill authoring -------------------------------------------------

func TestSpSubPortSyncSupportsLocalAutoInvokeSkillAuthoringInCanonicalForm(t *testing.T) {
	e := spSubPortInitWorkspace(t)
	e.ok("sync")

	spSubPortWantIn(t, "local-demo SKILL.md", e.read("ai-specs/skills/local-demo/SKILL.md"),
		"name: local-demo", "license: Apache-2.0", "author: fixture-suite", `version: "1.0"`,
		"scope:\n    - \"root\"", "auto_invoke:\n    - \"Syncing root workspace\"")
	e.wantAbsent("ai-specs/.skill-registry.md")
}

func TestSpSubPortSyncSupportsLocalNonAutoInvokeSkillAuthoringWithoutAgentsRow(t *testing.T) {
	e := spSubPortInitWorkspace(t)
	e.skill("local-docs", "Documentation helper without AGENTS auto-invoke.", nil, nil, "# Local Docs")
	e.ok("sync")

	content := e.read("ai-specs/skills/local-docs/SKILL.md")
	spSubPortWantIn(t, "local-docs SKILL.md", content,
		"name: local-docs", "license: Apache-2.0", "author: fixture-suite", `version: "1.0"`)
	spSubPortWantNotIn(t, "local-docs SKILL.md", content, "scope:", "auto_invoke:")
	e.wantAbsent("ai-specs/.skill-registry.md")
}

// The Python cases only assert that sync still exits 0 on incomplete metadata.
func TestSpSubPortSyncWarnsOnInvalidSkillMetadata(t *testing.T) {
	e := spSubPortInitWorkspace(t)
	WriteFile(t, e.path("ai-specs/skills/bad-sync/SKILL.md"),
		"---\nname: bad-sync\ndescription: Broken sync metadata.\nlicense: Apache-2.0\nmetadata:\n"+
			"  author: fixture-suite\n  version: \"1.0\"\n  scope: [root]\n---\n\n# Broken\n")

	if r := e.run("sync"); r.Code != 0 {
		t.Errorf("sync exit %d, want 0:\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
}

func TestSpSubPortSyncWarnsOnAutoInvokeWithoutScope(t *testing.T) {
	e := spSubPortInitWorkspace(t)
	e.skill("bad-scope", "Missing scope.", nil, []string{"Do thing"}, "")

	if r := e.run("sync"); r.Code != 0 {
		t.Errorf("sync exit %d, want 0:\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
}

// --- AGENTS.md: idempotence, marker, redaction -----------------------------

// Covers both Python cases (..._second_run_thin and ..._second_run): their bodies are identical.
func TestSpSubPortSyncProducesIdenticalAgentsMdOnSecondRun(t *testing.T) {
	e := spSubPortInitWorkspace(t)
	e.ok("sync")
	first := e.read("AGENTS.md")
	e.ok("sync")
	if second := e.read("AGENTS.md"); first != second {
		t.Errorf("AGENTS.md changed on the second sync\n--- first ---\n%s\n--- second ---\n%s", first, second)
	}
}

func TestSpSubPortSyncPreservesRuntimeBriefMarkerInAgentsMd(t *testing.T) {
	e := spSubPortNew(t)
	e.manifest("[project]\nname = 'fixture-sync'\n")
	original := "# Manual Brief\n<!-- ai-specs:runtime-brief -->\n\nCustom content.\n"
	WriteFile(t, e.path("AGENTS.md"), original)

	e.ok("sync")

	if got := e.read("AGENTS.md"); got != original {
		t.Errorf("AGENTS.md = %q, want the marked brief untouched %q", got, original)
	}
}

func TestSpSubPortSyncRedactsLiteralMcpSecretsInAgentsMd(t *testing.T) {
	e := spSubPortNew(t)
	e.manifest("[project]\nname = 'fixture-sync'\n\n[agents]\nenabled = ['cursor']\n\n" +
		"[mcp.demo]\ncommand = 'npx'\nargs = ['-y', '@demo/server']\n" +
		"env = { API_KEY = 'hardcoded-secret', MODE = '$DEMO_MODE' }\n")
	e.ok("sync")

	agents := e.read("AGENTS.md")
	spSubPortWantIn(t, "AGENTS.md", agents, "API_KEY: ***", "MODE: ${DEMO_MODE}")
	spSubPortWantNotIn(t, "AGENTS.md", agents, "hardcoded-secret")
}

// --- rich brief ------------------------------------------------------------

const spSubPortRichManifest = "[project]\n" +
	"name = 'brief-needle-fixture'\n\n" +
	"[agents]\n" +
	"enabled = ['claude', 'cursor']\n\n" +
	"[brief]\n" +
	"intro = \"Canonical runtime context for agents.\"\n" +
	"purpose = \"per-project AI harness for configuration and tracking.\"\n" +
	"runtime_flow = [\n" +
	"  \"A session works on one explicit user request or Trello card.\",\n" +
	"  \"Artifact phases run in a dedicated worktree.\",\n" +
	"]\n" +
	"context_sources = [\"Trello is the source of truth for work state.\"]\n" +
	"conflict_policy = [\"Explicit human instruction controls immediate scope.\"]\n" +
	"workflow_rules = [\"Do not merge without explicit human instruction.\"]\n\n" +
	"[brief.mcp_descriptions]\n" +
	"trello = \"project tracking through the Roadmap board.\"\n\n" +
	"[mcp.trello]\n" +
	"command = 'npx'\n" +
	"args = ['-y', '@trello/mcp']\n\n" +
	"[recipes.trello-mcp-workflow]\n" +
	"enabled = true\n" +
	"version = '1.2.0'\n" +
	"[recipes.trello-mcp-workflow.config]\n" +
	"board_id = 'aabbcc112233445566778899'\n\n" +
	"[recipes.worktree-flow]\n" +
	"enabled = true\n" +
	"version = '1.2.2'\n" +
	"[recipes.worktree-flow.config]\n" +
	"integration_branch = 'development'\n\n" +
	"[recipes.git-pr-flow]\n" +
	"enabled = true\n" +
	"version = '1.3.0'\n" +
	"[recipes.git-pr-flow.config]\n" +
	"base_branch = 'development'\n\n" +
	"[recipes.tdd-flow]\n" +
	"enabled = true\n" +
	"version = '1.0.0'\n" +
	"[recipes.tdd-flow.config]\n" +
	"test_command = './tests/run.sh'\n\n" +
	"[recipes.vault-canonical-store]\n" +
	"enabled = true\n" +
	"version = '1.2.0'\n" +
	"[recipes.vault-canonical-store.config]\n" +
	"vault_scope = 'nnodes/proyectos/test-project'\n\n" +
	"[[bindings]]\n" +
	"capability = 'tracker'\n" +
	"recipe = 'trello-mcp-workflow'\n\n" +
	"[[bindings]]\n" +
	"capability = 'vcs-pr-flow'\n" +
	"recipe = 'git-pr-flow'\n\n" +
	"[[bindings]]\n" +
	"capability = 'canonical-store'\n" +
	"recipe = 'vault-canonical-store'\n"

func TestSpSubPortSyncRendersRichBriefFromManifest(t *testing.T) {
	e := spSubPortNew(t)
	e.manifest(spSubPortRichManifest)
	e.ok("sync")

	spSubPortWantIn(t, "AGENTS.md", e.read("AGENTS.md"),
		"Canonical runtime context for agents.",
		"per-project AI harness for configuration and tracking.",
		"A session works on one explicit user request or Trello card.",
		"Trello is the source of truth for work state.",
		"Explicit human instruction controls immediate scope.",
		"Do not merge without explicit human instruction.",
		"project tracking through the Roadmap board.",
		"aabbcc112233445566778899",
		"- **Integration branch**: `development`",
		"./tests/run.sh",
		"nnodes/proyectos/test-project",
		"VCS/PR provider: GitHub (`gh` CLI)",
		"- **Enabled runtimes**: `claude`, `cursor`")
}

func TestSpSubPortSyncBriefReflectsWorktreeGateModeAsk(t *testing.T) {
	e := spSubPortNew(t)
	e.manifest("[project]\nname = 'gate-mode-brief-fixture'\n\n[agents]\nenabled = ['claude']\n\n" +
		"[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\ngate_mode = 'ask'\n")
	e.ok("sync")

	agents := e.read("AGENTS.md")
	spSubPortWantIn(t, "AGENTS.md", agents, "`gate_mode = ask`", "ask the user to choose a destination")
	spSubPortWantNotIn(t, "AGENTS.md", agents, "WORKTREE_GATE_MODE=off",
		"Create a dedicated worktree for changes that write artifacts or modify code.")
}

func TestSpSubPortSyncRichBriefIdenticalOnSecondRun(t *testing.T) {
	e := spSubPortNew(t)
	e.manifest("[project]\nname = 'brief-idempotency-fixture'\n\n[agents]\nenabled = ['claude']\n\n" +
		"[brief]\nruntime_flow = [\"Session works on one card.\"]\nworkflow_rules = [\"No merges without instruction.\"]\n\n" +
		"[recipes.trello-mcp-workflow]\nboard_id = 'idempotency-board-xyz'\n\n" +
		"[recipes.tdd-flow]\ntest_command = './tests/validate.sh'\n\n" +
		"[[bindings]]\ncapability = 'tracker'\nrecipe = 'trello-mcp-workflow'\n")
	e.ok("sync")
	first := e.read("AGENTS.md")
	e.ok("sync")
	second := e.read("AGENTS.md")

	if first != second {
		t.Errorf("AGENTS.md changed on the second sync\n--- first ---\n%s\n--- second ---\n%s", first, second)
	}
	spSubPortWantIn(t, "AGENTS.md", second, "idempotency-board-xyz", "./tests/validate.sh")
}

func TestSpSubPortAgentsRenderStandaloneDegradation(t *testing.T) {
	e := spSubPortNew(t)
	e.manifest("[project]\nname = 'standalone-degradation-fixture'\n\n[agents]\nenabled = ['claude']\n\n" +
		"[brief]\nintro = \"This is the degraded brief intro.\"\nworkflow_rules = [\"No direct pushes to main.\"]\n\n" +
		"[mcp.demo-server]\ncommand = 'npx'\nargs = ['-y', '@demo/mcp']\nenv = { TOKEN = '$DEMO_TOKEN' }\n")
	e.ok("sync")

	e.wantFile("AGENTS.md")
	spSubPortWantIn(t, "AGENTS.md", e.read("AGENTS.md"),
		"standalone-degradation-fixture", "demo-server",
		"This is the degraded brief intro.", "No direct pushes to main.")
}

func TestSpSubPortBriefUsefulCommandsRendersExtraItems(t *testing.T) {
	e := spSubPortNew(t)
	e.manifest("[project]\nname = 'useful-commands-fixture'\n\n[agents]\nenabled = ['claude']\n\n" +
		"[brief]\nuseful_commands = [\"Inspect the active Trello card before resuming work.\"]\n")
	e.ok("sync")

	e.wantFile("AGENTS.md")
	spSubPortWantIn(t, "AGENTS.md", e.read("AGENTS.md"), "Inspect the active Trello card before resuming work.")
}
