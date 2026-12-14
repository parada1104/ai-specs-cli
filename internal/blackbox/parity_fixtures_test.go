package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// parityStep is one CLI invocation of a fixture. The project root is appended
// last unless noRoot is set (verbs with no [path] positional).
type parityStep struct {
	argv   []string
	stdin  string
	noRoot bool
}

type parityFixture struct {
	name        string
	description string
	setup       func(t *testing.T, project string)
	steps       []parityStep
}

func parityRoot(argv ...string) parityStep   { return parityStep{argv: argv} }
func parityNoRoot(argv ...string) parityStep { return parityStep{argv: argv, noRoot: true} }

var (
	parityAllAgents = []string{"claude", "cursor", "opencode", "pi", "omp"}
	// Every selector with an mcp_config_path/mcp_key pair; copilot only counts as enabled.
	parityAllMCPAgents = []string{"claude", "cursor", "opencode", "codex", "copilot", "gemini", "pi", "omp"}
	parityAllRecipes   = []string{
		"jinna-mcp-recipe", "plan-build-flow", "playwright-ui-flow",
		"session-context", "tdd-flow", "trello-mcp-workflow",
		"vault-canonical-store", "vcs-flow", "worktree-flow",
	}
	// parityLegacyAllRecipes is the manifest the recipe-remove-configure golden was
	// frozen against: the three VCS recipes ROB-6 S6 retired and the playwright-mcp
	// section ROB-8 S6 retired, plus the rest.
	parityLegacyAllRecipes = []string{
		"bitbucket-pr-flow", "git-pr-flow", "gitlab-mr-flow", "jinna-mcp-recipe",
		"plan-build-flow", "playwright-mcp", "playwright-ui-flow",
		"session-context", "tdd-flow", "trello-mcp-workflow",
		"vault-canonical-store", "worktree-flow",
	}
)

func parityManifest(agents, recipes []string, extra string) string {
	quoted := make([]string, len(agents))
	for i, a := range agents {
		quoted[i] = "'" + a + "'"
	}
	text := "[project]\nname = 'parity-fixture'\n\n[agents]\nenabled = [" + strings.Join(quoted, ", ") + "]\n"
	for _, id := range recipes {
		text += "\n[recipes." + id + "]\nenabled = true\n"
	}
	return text + extra
}

func parityClaude() []string { return []string{"claude"} }

func parityPut(t *testing.T, project, rel, content string) {
	t.Helper()
	WriteFile(t, filepath.Join(project, rel), content)
}

func parityMkdirs(t *testing.T, project string, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		mustMkdir(t, filepath.Join(project, rel))
	}
}

func parityChmod(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatalf("chmod %s: %v", path, err)
	}
}

// parityGit runs git with pinned identity and dates so commits, refs and
// objects stay deterministic across legs that set up at different times.
func parityGit(t *testing.T, project string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", project}, args...)...)
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + filepath.Join(project, ".home"),
		"GIT_AUTHOR_NAME=parity", "GIT_AUTHOR_EMAIL=p@x",
		"GIT_COMMITTER_NAME=parity", "GIT_COMMITTER_EMAIL=p@x",
		"GIT_AUTHOR_DATE=2000-01-01T00:00:00+0000", "GIT_COMMITTER_DATE=2000-01-01T00:00:00+0000",
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// parityAISpecsDirs creates the empty ai-specs/skills and ai-specs/commands dirs.
func parityAISpecsDirs(t *testing.T, project string) {
	parityMkdirs(t, project, "ai-specs/skills", "ai-specs/commands")
}

func parityManifestPut(t *testing.T, project, content string) {
	t.Helper()
	parityPut(t, project, "ai-specs/ai-specs.toml", content)
}

func paritySetupFresh(t *testing.T, project string) {
	parityPut(t, project, "README.md", "# fresh project\n")
}

func paritySetupRulesAuditBare(t *testing.T, project string) {
	parityPut(t, project, "README.md", "# bare project\n")
}

func paritySetupRulesAuditInventory(t *testing.T, project string) {
	parityPut(t, project, ".cursor/rules/with-frontmatter.mdc",
		"---\n"+
			"description: TDD workflow rules\n"+
			"globs: [\"src/**/*.ts\"]\n"+
			"alwaysApply: true\n"+
			"---\n"+
			"# Workflow rules\n"+
			"Run tests first.\n")
	parityPut(t, project, ".cursor/rules/plain.mdc",
		"# Plain rules\n"+
			"Deprecate this obsolete rule file.\n")
	parityPut(t, project, ".cursorrules", "Use the vault and open a pull request.\n")
	parityPut(t, project, "AGENTS.md",
		"# Project overview\n"+
			"See the `tdd-flow` skill.\n"+
			"\n"+
			"## Runtime notes\n"+
			"The Trello board is the source of truth.\n"+
			"\n"+
			"### Conflict policy\n"+
			"Follow the worktree flow.\n")
	parityManifestPut(t, project, parityManifest([]string{"claude", "pi"}, []string{"tdd-flow", "session-context"}, ""))
	parityPut(t, project, "ai-specs/skills/local-skill/SKILL.md", "# local skill\n")
	parityPut(t, project, "package-lock.json", "{}\n")
	parityPut(t, project, "pyproject.toml", "[project]\nname = 'fixture'\n")
	parityPut(t, project, "go.mod", "module fixture\n")
}

func paritySetupManifestOnly(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest(parityClaude(), nil, ""))
	parityAISpecsDirs(t, project)
}

func paritySetupAllRecipes(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest(parityClaude(), parityAllRecipes, ""))
	parityAISpecsDirs(t, project)
}

func paritySetupLegacyAllRecipes(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest(parityClaude(), parityLegacyAllRecipes, ""))
	parityAISpecsDirs(t, project)
}

func paritySetupMultiAgent(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest(parityAllAgents, nil, ""))
	parityAISpecsDirs(t, project)
}

func paritySetupDirtyGit(t *testing.T, project string) {
	paritySetupManifestOnly(t, project)
	parityPut(t, project, "ai-specs/AGENTS.md", "# stale local brief\nlocal edit\n")
	parityPut(t, project, "ai-specs/skills/local-skill/SKILL.md", "# local\n")
	parityGit(t, project, "init", "-q")
	parityGit(t, project, "add", "-A")
	parityGit(t, project, "commit", "-q", "-m", "init")
	parityPut(t, project, "ai-specs/AGENTS.md", "# stale local brief\nlocal edit\nDIRTY\n")
	parityPut(t, project, "untracked-junk.txt", "junk\n")
	parityPut(t, project, "ai-specs/skills/local-skill/SKILL.md",
		"# local\n<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> branch\n")
}

func paritySetupMissingDep(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest(parityClaude(), nil,
		"\n[[deps]]\n"+
			"id = \"ghost-skill\"\n"+
			"source = \""+filepath.Join(project, "nowhere", "ghost-repo")+"\"\n"+
			"path = \"skills/ghost\"\n"+
			"scope = [\"root\"]\n"))
	parityAISpecsDirs(t, project)
}

func paritySetupDepsGitignore(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest(parityClaude(), nil,
		"\n[[deps]]\n"+
			"id = \"ghost-one\"\n"+
			"source = \""+filepath.Join(project, "nowhere", "ghost-one")+"\"\n"+
			"path = \"skills/ghost-one\"\n"+
			"scope = [\"root\"]\n"+
			"\n[[deps]]\n"+
			"id = \"ghost-two\"\n"+
			"source = \""+filepath.Join(project, "nowhere", "ghost-two")+"\"\n"+
			"path = \"skills/ghost-two\"\n"+
			"scope = [\"root\"]\n"))
	parityAISpecsDirs(t, project)
}

func paritySetupDoctorDegraded(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest(parityClaude(), []string{"trello-mcp-workflow"},
		"\n[recipes.trello-mcp-workflow.config]\n"+
			"board_id = \"69ec097f13e2d38ecd89a557\"\n"+
			"\n[recipes.tdd-flow]\n"+
			"enabled = true\n"+
			"version = \"9.9.9\"\n"+
			"\n[brief]\n"+
			"render = false\n"))
	parityAISpecsDirs(t, project)
	parityPut(t, project, "AGENTS.md", "# project brief\n\n<!-- ai-specs:runtime-brief -->\n")
	// Managed block present but body stale: doctor must WARN stale, not missing.
	parityPut(t, project, ".envrc",
		"# .envrc - direnv entry for this project\n"+
			"# managed-by: ai-specs (do not remove block)\n"+
			"dotenv\n"+
			"# end managed-by: ai-specs\n")
}

func paritySetupAdoptBrief(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest(parityClaude(), nil, ""))
	parityAISpecsDirs(t, project)
	parityPut(t, project, "AGENTS.md", "# my own brief\n\nHand-written notes.\n")
}

func paritySetupMCPPerAgent(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest(parityAllMCPAgents, nil,
		"\n[mcp.alpha]\n"+
			"command = 'npx'\n"+
			"args = ['-y', '@scope/server']\n"+
			"env = { TOKEN = '${ALPHA_TOKEN}', PLAIN = 'value' }\n"+
			"\n[mcp.beta]\n"+
			"type = 'http'\n"+
			"url = 'https://example.test/mcp'\n"+
			"headers = { Authorization = '${env:BETA_TOKEN}' }\n"+
			"timeout = 30\n"))
	parityAISpecsDirs(t, project)
	// Foreign keys and a foreign codex table must survive the merge.
	parityPut(t, project, ".mcp.json", `{"foreignTop": 1, "mcpServers": {"stale": {"command": "old"}}}`+"\n")
	parityPut(t, project, ".cursor/mcp.json", `{"cursorOnly": true}`+"\n")
	parityPut(t, project, "opencode.json",
		`{"theme": "dark", "$schema": "https://opencode.ai/config.json",`+
			` "mcp": {"stale": {"type": "local"}}}`+"\n")
	parityPut(t, project, ".codex/config.toml",
		"# user comment\n\n[user_table]\nx = 1\n\n"+
			"[mcp_servers.stale]\ncommand = \"old\"\n")
	parityPut(t, project, ".gemini/settings.json", `{"geminiOnly": true}`+"\n")
	parityPut(t, project, ".omp/mcp.json", `{"ompOnly": true}`+"\n")
}

func paritySetupHooksFiveRuntimes(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest(parityAllAgents, []string{"worktree-flow"}, ""))
	parityAISpecsDirs(t, project)
	// Foreign keys and a previous managed entry per harness.
	parityPut(t, project, ".claude/settings.json",
		`{"model": "opus", "foreign": {"keep": [1, 2]}, "hooks": {`+
			`"PreToolUse": [{"_ai_specs_managed":`+
			` "ai-specs:hooks:worktree-flow:worktree-gate", "matcher": "Stale"}]}}`+"\n")
	parityPut(t, project, ".cursor/hooks.json",
		`{"version": 1, "hooks": {"beforeShellExecution": [`+
			`{"_ai_specs_managed":`+
			` "ai-specs:hooks:worktree-flow:worktree-gate-shell",`+
			` "command": "./.cursor/hooks/old.sh"}]}}`+"\n")
	parityPut(t, project, ".cursor/hooks/old.sh", "#!/usr/bin/env bash\necho stale\n")
	parityPut(t, project, ".opencode/plugin/old.ts", "// stale adapter\n")
	parityPut(t, project, ".pi/extensions/old.ts", "// stale adapter\n")
	parityPut(t, project, ".omp/extensions/old.ts", "// stale adapter\n")
}

func paritySetupCacheLayout(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest(parityAllAgents, []string{"worktree-flow", "tdd-flow"}, ""))
	parityMkdirs(t, project, "ai-specs/skills")
	// A local command colliding with the recipe-managed `tdd` command (local wins and warns).
	parityPut(t, project, "ai-specs/commands/tdd.md", "# local tdd override\n")
	parityPut(t, project, "ai-specs/commands/local-only.md", "# local only\n")
}

// parityLegCacheRoot is the leg's real per-project CLI cache root. A fixture
// setup runs before any CLI step, so it creates the seeds at the exact paths
// the CLI scans; a changed leg layout fails loudly instead of comparing two no-ops.
func parityLegCacheRoot(t *testing.T, project string) string {
	t.Helper()
	home := filepath.Join(filepath.Dir(project), "home", "cli-home")
	if info, err := os.Stat(home); err != nil || !info.IsDir() {
		t.Fatalf("parity fixture layout changed: expected isolated home at %s", home)
	}
	return CacheProjectDir(t, project, home)
}

func paritySetupOrphanCleanup(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest(parityClaude(), []string{"tdd-flow", "session-context"},
		"\n[[deps]]\n"+
			"id = \"vendor-one\"\n"+
			"source = \"../dep-src\"\n"+
			"scope = ['root']\n"))
	parityAISpecsDirs(t, project)
	// Plain local dep tree outside the project (not snapshotted, relative source keeps the lock stable).
	WriteFile(t, filepath.Join(filepath.Dir(project), "dep-src", "SKILL.md"),
		"---\ndescription: vendored fixture skill\n---\n# vendored\n")
	// Stale recipe lock entry (legacy [recipes.*] shape).
	parityPut(t, project, "ai-specs/.ai-specs.lock",
		"# Managed by ai-specs. Do not edit by hand.\n\n"+
			"[recipes.obsolete-recipe.skills.some-skill]\n"+
			"SKILL.md = \"deadbeef\"\n")
	// In-project scope: stale orphan plus a stray file.
	parityPut(t, project, "ai-specs/.deps/obsolete-dep/SKILL.md", "stale\n")
	parityPut(t, project, "ai-specs/.deps/stray.txt", "keep me\n")
	// Cache scopes (outside the snapshotted tree): stale and live dirs plus stray files.
	cache := parityLegCacheRoot(t, project)
	for _, scope := range []string{".recipe", ".deps"} {
		WriteFile(t, filepath.Join(cache, scope, "stray.txt"), "keep me\n")
	}
	WriteFile(t, filepath.Join(cache, ".recipe/tdd-flow/SKILL.md"), "live\n")
	WriteFile(t, filepath.Join(cache, ".recipe/obsolete-recipe/SKILL.md"), "stale\n")
	WriteFile(t, filepath.Join(cache, ".deps/vendor-one/SKILL.md"), "live\n")
	WriteFile(t, filepath.Join(cache, ".deps/obsolete-dep/SKILL.md"), "stale\n")
}

func paritySetupBriefRenderFalse(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest(parityClaude(), nil, "\n[brief]\nrender = false\n"))
	parityAISpecsDirs(t, project)
}

const parityTwoSubrepoManifest = "[project]\n" +
	"name = 'parity-fixture'\n" +
	"subrepos = ['sub-a', 'sub-b']\n" +
	"\n[agents]\n" +
	"enabled = ['claude', 'pi']\n"

func paritySetupSyncAgentStandalone(t *testing.T, project string) {
	parityManifestPut(t, project, parityTwoSubrepoManifest)
	// AGENTS.md is seeded by hand: the same-root workspace guard requires it.
	parityPut(t, project, "AGENTS.md", "# hand-seeded root brief\n")
	parityAISpecsDirs(t, project)
	parityMkdirs(t, project, "sub-a", "sub-b")
}

func paritySetupNestedFanout(t *testing.T, project string) {
	parityManifestPut(t, project, parityTwoSubrepoManifest)
	parityAISpecsDirs(t, project)
	parityMkdirs(t, project, "sub-a", "sub-b")
}

func paritySetupFanoutMatrix(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest(
		[]string{"cursor", "opencode", "codex", "copilot", "gemini", "pi", "omp", "claude"}, nil, ""))
	parityAISpecsDirs(t, project)
	// Non-symlink occupancy on claude's instructions path: hard refusal.
	parityPut(t, project, "CLAUDE.md", "manual file — not a symlink\n")
	// User-owned command file in the cursor commands dir: preserved.
	parityPut(t, project, ".cursor/commands/user-own.md", "# mine\n")
}

func paritySetupSyncAgentArgContract(t *testing.T, project string) {
	parityManifestPut(t, project,
		"[project]\n"+
			"name = 'parity-fixture'\n"+
			"\n[agents]\n"+
			"enabled = [' claude', 'pi ', \"\\u001claude2\", \"x\\ny\", 1, true, '']\n")
	parityPut(t, project, "AGENTS.md", "# hand-seeded root brief\n")
	parityAISpecsDirs(t, project)
}

func paritySetupRecipeMCPMatrix(t *testing.T, project string) {
	parityManifestPut(t, project,
		"[project]\n"+
			"name = 'parity-fixture'\n"+
			"\n[agents]\n"+
			"enabled = ['claude']\n")
	parityPut(t, project, "AGENTS.md", "# hand-seeded root brief\n")
	parityAISpecsDirs(t, project)
	parityMkdirs(t, project, "sub-a", "recipe-mcp")
	parityPut(t, project, "recipe-mcp/list.json", "[1,2]\n")
	parityPut(t, project, "recipe-mcp/str.json", `"abc"`+"\n")
	parityPut(t, project, "recipe-mcp/obj.json", `{"only": {}}`+"\n")
	parityPut(t, project, "recipe-mcp/bad.json", "not json\n")
}

func paritySetupAbortShapes(t *testing.T, project string) {
	parityManifestPut(t, project,
		"[project]\n"+
			"name = 'parity-fixture'\n"+
			"subrepos = ['subA', 'subB', 'subC']\n"+
			"\n[agents]\n"+
			"enabled = ['claude']\n")
	parityPut(t, project, "AGENTS.md", "# hand-seeded root brief\n")
	parityPut(t, project, "ai-specs/commands/demo.md", "# managed command\n")
	parityMkdirs(t, project, ".claude/commands", "subA", "subC")
	parityChmod(t, filepath.Join(project, ".claude", "commands"), 0o555)
	parityPut(t, project, "subB/ai-specs/skills/child/f.md", "x\n")
	parityChmod(t, filepath.Join(project, "subB", "ai-specs", "skills"), 0o555)
	parityPut(t, project, "subC/ai-specs", "occupied\n")
}

func paritySetupUnreadableMirror(t *testing.T, project string) {
	parityManifestPut(t, project,
		"[project]\n"+
			"name = 'parity-fixture'\n"+
			"subrepos = ['subB']\n"+
			"\n[agents]\n"+
			"enabled = ['claude']\n")
	parityPut(t, project, "AGENTS.md", "# hand-seeded root brief\n")
	parityMkdirs(t, project, "ai-specs/commands", "subB/ai-specs/skills")
	parityChmod(t, filepath.Join(project, "subB", "ai-specs", "skills"), 0o333)
}

func paritySetupOccupiedPaths(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest([]string{"claude", "pi", "omp"}, nil, ""))
	parityPut(t, project, "AGENTS.md", "# hand-seeded root brief\n")
	parityAISpecsDirs(t, project)
	parityPut(t, project, ".pi", "occupied\n")
	parityPut(t, project, ".omp", "occupied\n")
}

func paritySetupROMirror(t *testing.T, project string) {
	parityManifestPut(t, project,
		"[project]\n"+
			"name = 'parity-fixture'\n"+
			"subrepos = ['sub-a']\n"+
			"\n[agents]\n"+
			"enabled = ['claude', 'pi']\n")
	parityPut(t, project, "AGENTS.md", "# hand-seeded root brief\n")
	parityMkdirs(t, project, "ai-specs/commands", "sub-a")
	parityPut(t, project, "ai-specs/skills/ro-skill/SKILL.md", "# read-only skill\n")
	parityChmod(t, filepath.Join(project, "ai-specs", "skills", "ro-skill"), 0o555)
}

// paritySetupDoctorHealthy deliberately excludes the tracker recipe: its
// required board_id makes sync write a board-scoped snapshot that can never
// agree between two scratch roots (an environment artifact, not behavior).
func paritySetupDoctorHealthy(t *testing.T, project string) {
	parityManifestPut(t, project, parityManifest([]string{"claude", "pi"},
		[]string{"tdd-flow", "session-context", "worktree-flow"}, ""))
	parityAISpecsDirs(t, project)
}

func parityTargetSync(target, recipeMCP string) parityStep {
	return parityNoRoot("sync-agent", "--source-root", ".", "--target", target, "--all", "--recipe-mcp", recipeMCP)
}

var parityCorpus = []parityFixture{
	{
		name:        "fresh-init",
		description: "Empty project: first `init` bootstraps ai-specs/.",
		setup:       paritySetupFresh,
		steps:       []parityStep{parityRoot("init")},
	},
	{
		name:        "idempotent-resync",
		description: "Pre-seeded manifest: `sync` then `sync` again; the second run must be idempotent.",
		setup:       paritySetupManifestOnly,
		steps:       []parityStep{parityRoot("sync"), parityRoot("sync")},
	},
	{
		name:        "all-recipes-enabled",
		description: "Every shipped catalog recipe enabled: full `sync`.",
		setup:       paritySetupAllRecipes,
		steps:       []parityStep{parityRoot("sync")},
	},
	{
		name:        "multi-agent-fanout",
		description: "All five runtimes enabled: `sync` then `sync-agent --all`.",
		setup:       paritySetupMultiAgent,
		steps:       []parityStep{parityRoot("sync"), parityRoot("sync-agent", "--all")},
	},
	{
		name:        "dirty-conflicted-project",
		description: "Git repo with modified AGENTS.md, untracked junk and conflict markers, then `doctor` and `sync`.",
		setup:       paritySetupDirtyGit,
		steps:       []parityStep{parityRoot("doctor"), parityRoot("sync")},
	},
	{
		name:        "missing-optional-deps",
		description: "Manifest [[deps]] pointing at a nonexistent local repo: `doctor` then `sync` degrade identically.",
		setup:       paritySetupMissingDep,
		steps:       []parityStep{parityRoot("doctor"), parityRoot("sync")},
	},
	{
		name: "deps-gitignore",
		description: "Two [[deps]] at nonexistent paths: sync renders both gitignore files before deps " +
			"materialization fails, so they must stay byte-identical.",
		setup: paritySetupDepsGitignore,
		steps: []parityStep{parityRoot("sync")},
	},
	{
		name:        "surface-verbs",
		description: "Dispatcher surface: `help`, `version`, an unknown verb, and `doctor` with an unknown flag.",
		setup:       paritySetupManifestOnly,
		steps: []parityStep{
			parityNoRoot("help"),
			parityNoRoot("version"),
			parityNoRoot("bogus-verb"),
			parityRoot("doctor", "--bogus-flag"),
		},
	},
	{
		name:        "recipe-surface",
		description: "Recipe verbs: list, init brief, add (writes the manifest) and list again.",
		setup:       paritySetupManifestOnly,
		steps: []parityStep{
			parityRoot("recipe", "list"),
			parityRoot("recipe", "init", "worktree-flow"),
			parityRoot("recipe", "add", "tdd-flow"),
			parityRoot("recipe", "list"),
		},
	},
	{
		name:        "doctor-broken",
		description: "Manifest without any sync: `doctor` must report the missing generated surface.",
		setup:       paritySetupManifestOnly,
		steps:       []parityStep{parityRoot("doctor")},
	},
	{
		name: "doctor-degraded",
		description: "Legacy recipe `version=`, `[brief].render = false` with the runtime-brief marker, " +
			"a stale managed `.envrc`, and declared MCP env missing from `ai-specs.env`.",
		setup: paritySetupDoctorDegraded,
		steps: []parityStep{parityRoot("doctor")},
	},
	{
		name:        "doctor-healthy",
		description: "Synced project: `sync`, `sync-agent --all`, then `doctor` must agree on the generated surface.",
		setup:       paritySetupDoctorHealthy,
		steps:       []parityStep{parityRoot("sync"), parityRoot("sync-agent", "--all"), parityRoot("doctor")},
	},
	{
		name:        "rules-audit-bare",
		description: "Empty project: `rules-audit` must emit the minimal inventory.",
		setup:       paritySetupRulesAuditBare,
		steps:       []parityStep{parityRoot("rules-audit")},
	},
	{
		name:        "rules-audit-inventory",
		description: "Rich legacy surface (cursor rules, AGENTS.md headings, manifest, local skill, lockfiles) yields the same inventory.",
		setup:       paritySetupRulesAuditInventory,
		steps:       []parityStep{parityRoot("rules-audit")},
	},
	{
		name:        "sync-adopt-brief",
		description: "User-owned AGENTS.md with no marker and no lock baseline: `sync --adopt-brief` adopts the bytes without overwriting them.",
		setup:       paritySetupAdoptBrief,
		steps:       []parityStep{parityRoot("sync", "--adopt-brief")},
	},
	{
		name:        "sync-brief-render-false",
		description: "[brief].render = false: sync's policy gate skips the AGENTS.md step entirely.",
		setup:       paritySetupBriefRenderFalse,
		steps:       []parityStep{parityRoot("sync")},
	},
	{
		name:        "mcp-per-agent",
		description: "All eight selectors with two [mcp.*] servers and pre-seeded foreign content: every mcp_key/path pair renders and foreign content is preserved.",
		setup:       paritySetupMCPPerAgent,
		steps:       []parityStep{parityRoot("sync"), parityRoot("sync-agent", "--all")},
	},
	{
		name:        "cache-layout",
		description: "Bundled + recipe + local commands: the per-project cache is materialized and local commands win a collision.",
		setup:       paritySetupCacheLayout,
		steps:       []parityStep{parityRoot("sync"), parityRoot("sync-agent", "--all")},
	},
	{
		name: "orphan-cleanup",
		description: "Stale artifacts in all three cleanup scopes plus a stale recipe lock entry, then one " +
			"`sync --verbose` (verbose is load-bearing: the removal lines are the only visible evidence for the cache scopes).",
		setup: paritySetupOrphanCleanup,
		steps: []parityStep{parityRoot("sync", "--verbose")},
	},
	{
		name:        "hooks-five-runtimes",
		description: "Five runtimes with the hook-declaring worktree-flow recipe: native hook wiring renders and foreign config and stale adapters survive.",
		setup:       paritySetupHooksFiveRuntimes,
		steps:       []parityStep{parityRoot("sync"), parityRoot("sync-agent", "--all")},
	},
	{
		name:        "sync-agent-standalone",
		description: "Standalone `sync-agent --all` on a never-synced multi-target root: fan-out banner, nested children, one parent footer.",
		setup:       paritySetupSyncAgentStandalone,
		steps:       []parityStep{parityRoot("sync-agent", "--all")},
	},
	{
		name:        "nested-fanout-suppression",
		description: "`sync` fans out to nested children with banner/footer suppressed, then standalone `sync-agent --all` re-runs with full framing.",
		setup:       paritySetupNestedFanout,
		steps:       []parityStep{parityRoot("sync"), parityRoot("sync-agent", "--all")},
	},
	{
		name:        "fanout-matrix",
		description: "Eight selectors with claude last behind a real CLAUDE.md: both verbs fail identically on rc, streams and the partial tree.",
		setup:       paritySetupFanoutMatrix,
		steps:       []parityStep{parityRoot("sync"), parityRoot("sync-agent", "--all")},
	},
	{
		name: "sync-agent-arg-contract",
		description: "[agents].enabled mixes padded strings, a separator prefix, an embedded newline, an int, a bool and an empty " +
			"string; then trailing `--target`/`--source-root` invocations die rc 1 with no output and no writes.",
		setup: paritySetupSyncAgentArgContract,
		steps: []parityStep{
			parityRoot("sync-agent", "--all"),
			parityNoRoot("sync-agent", "--target"),
			parityNoRoot("sync-agent", "--source-root"),
		},
	},
	{
		name:        "sync-agent-recipe-mcp-matrix",
		description: "The byte-comparable MCP_COUNT cases (list 2, string 3, object 1, malformed 0, missing 0) pinned by the banner's `mcp:` line.",
		setup:       paritySetupRecipeMCPMatrix,
		steps: []parityStep{
			parityTargetSync("sub-a", "recipe-mcp/list.json"),
			parityTargetSync("sub-a", "recipe-mcp/str.json"),
			parityTargetSync("sub-a", "recipe-mcp/obj.json"),
			parityTargetSync("sub-a", "recipe-mcp/bad.json"),
			parityTargetSync("sub-a", "recipe-mcp/missing.json"),
		},
	},
	{
		name:        "sync-agent-unreadable-mirror",
		description: "A subrepo whose ai-specs/skills directory is empty but unreadable (0333): the removal is silent, rc 0, full success.",
		setup:       paritySetupUnreadableMirror,
		steps: []parityStep{
			parityNoRoot("sync-agent", "--source-root", ".", "--target", "subB", "--all"),
		},
	},
	{
		name: "sync-agent-abort-shapes",
		description: "Three single-target invocations aborting at managed `cp` into a 0555 commands dir, mirror `rm -rf` " +
			"over a 0555 skills dir, and `mkdir -p` over an existing ai-specs file; stderr shapes and rc 1 are frozen.",
		setup: paritySetupAbortShapes,
		steps: []parityStep{
			parityNoRoot("sync-agent", "--source-root", ".", "--target", "subA", "--all"),
			parityNoRoot("sync-agent", "--source-root", ".", "--target", "subB", "--all"),
			parityNoRoot("sync-agent", "--source-root", ".", "--target", "subC", "--all"),
		},
	},
	{
		name:        "sync-agent-occupied-paths",
		description: "`.pi`/`.omp` exist as regular files while pi/omp are enabled: coreutils-shaped errors, symlink line still emitted, rc 0 with footer.",
		setup:       paritySetupOccupiedPaths,
		steps:       []parityStep{parityRoot("sync-agent", "--all")},
	},
	{
		name:        "sync-agent-ro-mirror",
		description: "A 0555 local skill directory flows through flatten into the cache and the subrepo mirror; the destination ends 0555.",
		setup:       paritySetupROMirror,
		steps: []parityStep{
			parityNoRoot("sync-agent", "--source-root", ".", "--target", "sub-a", "--all"),
		},
	},
	{
		name:        "hub-surface",
		description: "S3 gap `hub`: bare hub status and the hub help text.",
		setup:       paritySetupManifestOnly,
		steps:       []parityStep{parityRoot("hub"), parityRoot("hub", "--help")},
	},
	{
		name:        "upgrade-surface",
		description: "S3 gap `upgrade`: the help text and an unknown-option refusal.",
		setup:       paritySetupManifestOnly,
		steps:       []parityStep{parityNoRoot("upgrade", "--help"), parityNoRoot("upgrade", "--bogus")},
	},
	{
		name:        "skills-surface",
		description: "S3 gap `skills`: bare, help, list, remove of an absent skill and an unknown subcommand.",
		setup:       paritySetupManifestOnly,
		steps: []parityStep{
			parityNoRoot("skills"),
			parityNoRoot("skills", "--help"),
			parityRoot("skills", "list"),
			parityRoot("skills", "remove", "nope"),
			parityNoRoot("skills", "bogus"),
		},
	},
	{
		name:        "vendor-add-clone-failure",
		description: "S3 gap `add-dep`: add-dep and `skills add` against a nonexistent clone source (see N11).",
		setup:       paritySetupManifestOnly,
		steps: []parityStep{
			parityNoRoot("add-dep"),
			parityRoot("add-dep", "/nonexistent/skill-repo"),
			parityRoot("skills", "add", "/nonexistent/skill-repo"),
		},
	},
	{
		name:        "configure-recipes-surface",
		description: "S3 gap `configure-recipes`: help plus the uninitialized project refusal.",
		setup:       paritySetupFresh,
		steps:       []parityStep{parityNoRoot("configure-recipes", "--help"), parityRoot("configure-recipes")},
	},
	{
		name:        "recipe-remove-configure",
		description: "S3 gaps `recipe configure` and `recipe remove`: configure an enabled recipe, remove one, then list.",
		setup:       paritySetupLegacyAllRecipes,
		steps: []parityStep{
			parityRoot("recipe", "configure", "bitbucket-pr-flow"),
			parityRoot("recipe", "remove", "tdd-flow"),
			parityRoot("recipe", "list"),
		},
	},
}
