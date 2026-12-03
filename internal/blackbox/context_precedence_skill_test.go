// Ported from tests/test_context_precedence_skill.py: the bundled skill contract and its sync rendering.
package blackbox

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const contextPrecedenceOrder = "canonical docs > project skills > packs > handoffs > session memory > proposed context"

func contextPrecedenceGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func TestContextPrecedenceSkillStatesOrderSourcesExamplesAndBoundary(t *testing.T) {
	text := manifestDocsRead(t, "catalog", "skills", "context-precedence", "SKILL.md")

	if n := strings.Count(text, contextPrecedenceOrder); n != 1 {
		t.Errorf("order line count = %d, want 1", n)
	}
	manifestDocsContainsAll(t, text, []string{
		"# Context Precedence",
		"## Canonical Rule",
		"## Source Classes",
		"## Conflict Examples",
		"## Audit Checklist",
		"**canonical docs**",
		"**project skills**",
		"**packs**",
		"**handoffs**",
		"**session memory**",
		"**proposed context**",
		"Docs vs session memory",
		"Project skills vs packs",
		"Handoffs vs session memory",
		"Proposed context vs existing sources",
		"This MVP is a decision policy, not a runtime merge engine.",
		"MUST NOT require `[memory]`, `[precedence]`, `[packs]`, or any other new manifest section.",
	})
}

func TestReadmePointsToCatalogAndDoesNotDuplicatePrecedenceRule(t *testing.T) {
	readme := manifestDocsRead(t, "README.md")

	if n := strings.Count(readme, contextPrecedenceOrder); n != 0 {
		t.Errorf("README repeats the precedence order %d times, want 0", n)
	}
	manifestDocsRequireAbsent(t, readme, "README.md", "## Context precedence")
}

func TestSyncRendersAgentsReferenceWhenBundledSkillPresent(t *testing.T) {
	tmp := TempDir(t)
	workspace := filepath.Join(tmp, "workspace")
	upstream := filepath.Join(tmp, "upstream-catalog")
	home := isolatedHomeIn(t, tmp, true)

	// Same layout as tests/fixtures/sync-workspace/root.
	for _, keep := range []string{".gitkeep", "packages/a/.gitkeep", "packages/b/.gitkeep"} {
		WriteFile(t, filepath.Join(workspace, filepath.FromSlash(keep)), "")
	}
	init := RunWith(t, workspace, Options{Home: home}, "init")
	if init.Code != 0 {
		t.Fatalf("init exit %d:\n%s", init.Code, init.Output())
	}

	// Local `git clone` only sees committed files, so use a tiny upstream repo fixture.
	skillRel := "catalog/skills/context-precedence"
	for _, name := range []string{"SKILL.md"} {
		WriteFile(t, filepath.Join(upstream, filepath.FromSlash(skillRel), name),
			ReadFile(t, filepath.Join(repoRoot, filepath.FromSlash(skillRel), name)))
	}
	contextPrecedenceGit(t, upstream, "init", "-q")
	contextPrecedenceGit(t, upstream, "add", "catalog")
	contextPrecedenceGit(t, upstream, "commit", "-q", "-m", "init")

	toml := "[project]\n" +
		"name = 'fixture-precedence'\n\n" +
		"[[deps]]\n" +
		"id = \"context-precedence\"\n" +
		"source = " + strconv.Quote(upstream) + "\n" +
		"path = \"catalog/skills/context-precedence\"\n" +
		"scope = [\"root\"]\n" +
		"license = \"MIT\"\n" +
		"auto_invoke = [\"Resolving conflicts between documentation, skills, memory, and proposed context\"]\n"
	WriteFile(t, filepath.Join(workspace, "ai-specs", "ai-specs.toml"), toml)
	sync := RunWith(t, workspace, Options{Home: home}, "sync")
	if sync.Code != 0 {
		t.Fatalf("sync exit %d:\n%s", sync.Code, sync.Output())
	}

	manifestDocsRequireAbsent(t, ReadFile(t, filepath.Join(workspace, "AGENTS.md")), "AGENTS.md", "## Context Precedence")
	// The dep skill is flattened into the per-project CLI cache (frozen cache-key contract).
	resolved := filepath.Join(CacheProjectDir(t, workspace, home), "resolved-skills", "context-precedence", "SKILL.md")
	if !isFile(resolved) {
		t.Errorf("resolved skill missing: %s", resolved)
	}
}
