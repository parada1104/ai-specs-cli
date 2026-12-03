// Ported from tests/test_sync_pipeline.py (slice 10G, lines 1362-2029): local skill
// resolution, pi/omp agent rendering, the skill-sync script and the missing-scenario
// brief cases, all through the CLI process boundary.
package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// spAgPortWorkspace runs init in a fresh workspace and returns it with the shared home.
func spAgPortWorkspace(t *testing.T) (string, Options) {
	t.Helper()
	ws := filepath.Join(TempDir(t), "workspace")
	mustMkdir(t, ws)
	o := Options{Home: IsolatedHome(t, true)}
	if r := RunWith(t, ws, o, "init"); r.Code != 0 {
		t.Fatalf("init exit %d: %s%s", r.Code, r.Stdout, r.Stderr)
	}
	return ws, o
}

// spAgPortManifest writes the manifest after init.
func spAgPortManifest(t *testing.T, ws, manifest string) {
	t.Helper()
	WriteFile(t, filepath.Join(ws, "ai-specs", "ai-specs.toml"), manifest)
}

func spAgPortMust(t *testing.T, ws string, o Options, args ...string) Result {
	t.Helper()
	r := RunWith(t, ws, o, args...)
	if r.Code != 0 {
		t.Fatalf("%s exit %d: %s%s", strings.Join(args, " "), r.Code, r.Stdout, r.Stderr)
	}
	return r
}

func spAgPortExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func spAgPortWantSymlink(t *testing.T, path string) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("%s must be a symlink (err=%v)", path, err)
	}
}

func spAgPortWantAbsent(t *testing.T, ws string, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		if spAgPortExists(filepath.Join(ws, filepath.FromSlash(rel))) {
			t.Errorf("%s must not exist", rel)
		}
	}
}

func spAgPortWantContains(t *testing.T, what, text string, needles ...string) {
	t.Helper()
	for _, n := range needles {
		if !strings.Contains(text, n) {
			t.Errorf("%s lacks %q:\n%s", what, n, text)
		}
	}
}

const spAgPortMcpBody = "[mcp.my-server]\ncommand = 'npx'\nargs = ['-y', '@example/server']\n"

func spAgPortHead(name, agents string) string {
	return "[project]\nname = '" + name + "'\n\n[agents]\nenabled = [" + agents + "]\n"
}

func TestSpAgPortSyncResolvesLocalSkillIntoCache(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	spAgPortManifest(t, ws, "[project]\nname = 'fixture-sync'\n")
	WriteFile(t, filepath.Join(ws, "ai-specs", "skills", "local-skill", "SKILL.md"),
		"---\nname: local-skill\ndescription: >\n  A local skill.\nlicense: Apache-2.0\nmetadata:\n"+
			"  author: fixture-suite\n  version: \"1.0\"\n  scope:\n    - \"root\"\n  auto_invoke:\n    - \"Do local thing\"\n---\n\n# local-skill\n")
	spAgPortMust(t, ws, o, "sync")

	resolved := filepath.Join(CacheProjectDir(t, ws, o.Home), "resolved-skills", "local-skill", "SKILL.md")
	if _, err := os.Stat(resolved); err != nil {
		t.Errorf("resolved-skills lacks the local skill: %v", err)
	}
	spAgPortWantAbsent(t, ws, "ai-specs/.skill-registry.md")
}

func TestSpAgPortSyncAgentAllIncludesPiWhenEnabled(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	spAgPortManifest(t, ws, spAgPortHead("fixture-pi-all", "'pi'"))
	spAgPortMust(t, ws, o, "sync-agent", "--all")

	spAgPortWantSymlink(t, filepath.Join(ws, ".pi", "skills"))
	spAgPortWantAbsent(t, ws, "PI.md", "pi.md")
}

func TestSpAgPortSyncAgentAllExcludesPiWhenNotEnabled(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	spAgPortManifest(t, ws, spAgPortHead("fixture-no-pi", "'claude'"))
	spAgPortMust(t, ws, o, "sync-agent", "--all")

	spAgPortWantAbsent(t, ws, ".pi/skills")
}

func TestSpAgPortPiMcpJSONRenderedWhenMcpsDeclared(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	spAgPortManifest(t, ws, spAgPortHead("fixture-pi-mcp", "'pi'")+"\n"+spAgPortMcpBody)
	spAgPortMust(t, ws, o, "sync-agent", "--pi")

	servers, ok := spMcpPortJSON(t, filepath.Join(ws, ".pi", "mcp.json"))["mcpServers"].(map[string]any)
	if !ok || servers["my-server"] == nil {
		t.Errorf(".pi/mcp.json must carry my-server under mcpServers, got %v", servers)
	}
	spAgPortWantAbsent(t, ws, ".mcp.json")
}

func TestSpAgPortClaudeMcpJSONStaysAtRootWhenPiAlsoEnabled(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	spAgPortManifest(t, ws, spAgPortHead("fixture-claude-pi-mcp", "'claude', 'pi'")+"\n"+spAgPortMcpBody)
	spAgPortMust(t, ws, o, "sync-agent", "--all")

	if !spAgPortExists(filepath.Join(ws, ".mcp.json")) {
		t.Error("claude must keep rendering the root .mcp.json")
	}
	servers, ok := spMcpPortJSON(t, filepath.Join(ws, ".pi", "mcp.json"))["mcpServers"].(map[string]any)
	if !ok || servers["my-server"] == nil {
		t.Errorf("pi must render .pi/mcp.json alongside claude, got %v", servers)
	}
}

func TestSpAgPortSyncAgentOmpFlagAccepted(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	spAgPortMust(t, ws, o, "sync-agent", "--omp")

	spAgPortWantSymlink(t, filepath.Join(ws, ".omp", "skills"))
}

func TestSpAgPortSyncAgentHelpListsOmp(t *testing.T) {
	r := RunWith(t, "", Options{NoProjectPath: true}, "sync-agent", "--help")
	spAgPortWantContains(t, "sync-agent --help", r.Stdout, "--omp")
}

func TestSpAgPortSyncAgentAllIncludesOmpWhenEnabled(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	spAgPortManifest(t, ws, spAgPortHead("fixture-omp-all", "'omp'"))
	spAgPortMust(t, ws, o, "sync-agent", "--all")

	spAgPortWantSymlink(t, filepath.Join(ws, ".omp", "skills"))
	// omp's brief lives in its native slot .omp/AGENTS.md, not a root OMP.md.
	spAgPortWantSymlink(t, filepath.Join(ws, ".omp", "AGENTS.md"))
	spAgPortWantAbsent(t, ws, "OMP.md", "omp.md")
}

func TestSpAgPortSyncAgentAllExcludesOmpWhenNotEnabled(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	spAgPortManifest(t, ws, spAgPortHead("fixture-no-omp", "'claude'"))
	spAgPortMust(t, ws, o, "sync-agent", "--all")

	spAgPortWantAbsent(t, ws, ".omp/skills")
}

func TestSpAgPortOmpMcpJSONRenderedWhenMcpsDeclared(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	spAgPortManifest(t, ws, spAgPortHead("fixture-omp-mcp", "'omp'")+"\n"+spAgPortMcpBody)
	spAgPortMust(t, ws, o, "sync-agent", "--omp")

	parsed := spMcpPortJSON(t, filepath.Join(ws, ".omp", "mcp.json"))
	if _, ok := parsed["mcpServers"]; !ok {
		t.Errorf(".omp/mcp.json must have mcpServers key, got %v", parsed)
	}
}

func TestSpAgPortOmpMcpJSONAbsentWhenNoMcps(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	spAgPortManifest(t, ws, spAgPortHead("fixture-omp-no-mcp", "'omp'"))
	spAgPortMust(t, ws, o, "sync-agent", "--omp")

	spAgPortWantAbsent(t, ws, ".omp/mcp.json")
}

func TestSpAgPortOmpCommandsPopulated(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	spAgPortMust(t, ws, o, "sync-agent", "--omp")

	files, err := filepath.Glob(filepath.Join(ws, ".omp", "commands", "*.md"))
	if err != nil || len(files) == 0 {
		t.Errorf(".omp/commands/ must contain at least one command file (files=%v err=%v)", files, err)
	}
}

func TestSpAgPortOmpNoInstructionSymlink(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	spAgPortMust(t, ws, o, "sync-agent", "--omp")

	spAgPortWantAbsent(t, ws, "OMP.md", "omp.md")
}

func TestSpAgPortOmpGitignoreContainsOmpDir(t *testing.T) {
	ws, _ := spAgPortWorkspace(t)

	spAgPortWantContains(t, ".gitignore", ReadFile(t, filepath.Join(ws, ".gitignore")), ".omp/")
}

func TestSpAgPortExistingAgentsUnchangedAfterOmpAdded(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	spAgPortManifest(t, ws, spAgPortHead("fixture-compat", "'claude'"))
	spAgPortMust(t, ws, o, "sync-agent", "--all")
	claudeMd := filepath.Join(ws, "CLAUDE.md")
	var before string
	hadBefore := spAgPortExists(claudeMd)
	if hadBefore {
		before = ReadFile(t, claudeMd)
	}

	spAgPortManifest(t, ws, spAgPortHead("fixture-compat", "'claude', 'omp'"))
	spAgPortMust(t, ws, o, "sync-agent", "--all")

	if got := spAgPortExists(claudeMd); got != hadBefore {
		t.Fatalf("CLAUDE.md existence changed: before=%v after=%v", hadBefore, got)
	}
	if hadBefore {
		if after := ReadFile(t, claudeMd); after != before {
			t.Errorf("CLAUDE.md must be byte-identical after adding omp\n--- before ---\n%s\n--- after ---\n%s", before, after)
		}
	}
	spAgPortWantSymlink(t, filepath.Join(ws, ".claude", "skills"))
}

func TestSpAgPortSkillSyncScriptValidatesMetadata(t *testing.T) {
	root := TempDir(t)
	script := filepath.Join(root, "ai-specs", "skills", "skill-sync", "assets", "sync.sh")
	src, err := os.ReadFile(filepath.Join(repoRoot, "bundled-skills", "skill-sync", "assets", "sync.sh"))
	if err != nil {
		t.Fatalf("reading sync.sh: %v", err)
	}
	WriteFile(t, script, string(src))
	WriteFile(t, filepath.Join(root, ".melon-monorepo"), "1\n")
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), "[project]\nname = 'test'\n")
	skill := func(name, desc, extra string) {
		WriteFile(t, filepath.Join(root, "ai-specs", "skills", name, "SKILL.md"),
			"---\nname: "+name+"\ndescription: "+desc+"\nlicense: Apache-2.0\nmetadata:\n  author: fixture-suite\n  version: \"1.0\"\n"+
				extra+"---\n\n# "+name+"\n")
	}
	skill("root-auto", "Root auto invoke skill.", "  scope:\n    - \"root\"\n  auto_invoke:\n    - \"Do root thing\"\n")
	skill("back-auto", "Back-only skill.", "  scope:\n    - \"back_web\"\n  auto_invoke:\n    - \"Do back thing\"\n")
	skill("manual-only", "Manual-only skill.", "")

	cmd := exec.Command("bash", script)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "AI_SPECS_HOME="+IsolatedHome(t, true), "AI_SPECS_GO_BIN="+binary)
	cmd.Stdin = strings.NewReader("")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sync.sh failed: %v\n%s", err, out)
	}
	spAgPortWantAbsent(t, root, "ai-specs/.skill-registry.md")
	spAgPortWantContains(t, "sync.sh output", string(out), "manual-only")
}

func TestSpAgPortPartialBriefRendersPresentKeys(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	spAgPortManifest(t, ws, spAgPortHead("partial-brief-fixture", "'claude'")+
		"\n[brief]\nworkflow_rules = [\"No direct merges without approval.\"]\n")
	spAgPortMust(t, ws, o, "sync")

	agents := ReadFile(t, filepath.Join(ws, "AGENTS.md"))
	spAgPortWantContains(t, "AGENTS.md", agents, "partial-brief-fixture", "No direct merges without approval.")
	if strings.Contains(agents, "None.") {
		t.Errorf("absent brief keys must not produce 'None.' placeholders:\n%s", agents)
	}
}

func TestSpAgPortNoTrackerBindingOmitsTrelloSection(t *testing.T) {
	ws, o := spAgPortWorkspace(t)
	// tdd-flow has no tracker capability, so nothing binds to 'tracker'.
	spAgPortManifest(t, ws, spAgPortHead("no-tracker-fixture", "'claude'")+
		"\n[brief]\nintro = \"No tracker section expected.\"\n\n[recipes.tdd-flow]\ntest_command = './tests/run.sh'\n")
	spAgPortMust(t, ws, o, "sync")

	agents := ReadFile(t, filepath.Join(ws, "AGENTS.md"))
	if strings.Contains(agents, "## Trello Tracking") {
		t.Errorf("Trello Tracking section must be omitted when no tracker is bound:\n%s", agents)
	}
	spAgPortWantContains(t, "AGENTS.md", agents, "No tracker section expected.")
}

const spAgPortSubrepoManifest = "subrepos = ['sub/a']\n\n[agents]\nenabled = ['claude']\n\n[brief]\n" +
	"intro = \"Resolved-config parity test.\"\n\n" +
	"[recipes.trello-mcp-workflow]\nenabled = true\nversion = '1.2.0'\n" +
	"[recipes.trello-mcp-workflow.config]\nboard_id = 'aabbccddeeff001122334455'\n\n" +
	"[recipes.tdd-flow]\nenabled = true\nversion = '1.0.0'\n" +
	"[recipes.tdd-flow.config]\ntest_command = './tests/validate.sh'\n"

// spAgPortSubrepoSynced runs the full sync then the standalone sync-agent --all.
func spAgPortSubrepoSynced(t *testing.T, name string) string {
	t.Helper()
	ws, o := spAgPortWorkspace(t)
	spAgPortManifest(t, ws, "[project]\nname = '"+name+"'\n"+spAgPortSubrepoManifest)
	mustMkdir(t, filepath.Join(ws, "sub", "a"))
	spAgPortMust(t, ws, o, "sync")
	spAgPortMust(t, ws, o, "sync-agent", "--all")
	return ws
}

func TestSpAgPortSubrepoSyncAgentForwardsResolvedConfig(t *testing.T) {
	ws := spAgPortSubrepoSynced(t, "subrepo-structured-fields")

	spAgPortWantContains(t, "sub/a/AGENTS.md", ReadFile(t, filepath.Join(ws, "sub", "a", "AGENTS.md")),
		"aabbccddeeff001122334455", "./tests/validate.sh")
}

func TestSpAgPortResolvedConfigOnlyMatchesFullMaterializePath(t *testing.T) {
	ws := spAgPortSubrepoSynced(t, "rc-only-parity")

	for _, rel := range []string{"AGENTS.md", "sub/a/AGENTS.md"} {
		spAgPortWantContains(t, rel, ReadFile(t, filepath.Join(ws, filepath.FromSlash(rel))),
			"aabbccddeeff001122334455", "./tests/validate.sh")
	}
}
