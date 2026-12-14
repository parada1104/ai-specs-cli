// Core session skills (ROB-7): the single context precedence and the bilingual
// session bootstrap ship as bundled skills, not as a recipe.
package blackbox

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const contextPrecedenceOrder = "canonical docs > project skills > packs > handoffs > session memory > proposed context"

// contextPrecedenceGit runs git in dir with a fixed identity (shared by the dep fixtures).
func contextPrecedenceGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func TestCoreContextPrecedenceStatesTheSingleOrder(t *testing.T) {
	text := manifestDocsRead(t, "bundled-skills", "context-precedence", "SKILL.md")

	if n := strings.Count(text, contextPrecedenceOrder); n != 1 {
		t.Errorf("order line count = %d, want 1", n)
	}
	manifestDocsContainsAll(t, text, []string{
		"name: context-precedence",
		"# Context Precedence",
		"## Canonical Rule",
		"## Scope and work state",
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
	// One policy: no vendor-specific or recipe-specific variant survives.
	for _, stale := range []string{"Obsidian", "vault-context", "session-context", "## Adapting the stack"} {
		manifestDocsRequireAbsent(t, text, "context-precedence", stale)
	}
}

func TestCoreSessionBootstrapIsBilingualAndDefersToPrecedence(t *testing.T) {
	text := manifestDocsRead(t, "bundled-skills", "session-bootstrap", "SKILL.md")

	for _, vendor := range []string{"Engram", "Trello", "Obsidian", "session-context"} {
		manifestDocsRequireAbsent(t, text, "session-bootstrap", vendor)
	}
	manifestDocsContainsAll(t, text, []string{
		"name: session-bootstrap",
		"memory", "tracker", "canonical-store",
		"`context-precedence`",
		// Bilingual referential-ambiguity triggers: each Spanish trigger has its English pair.
		`"siguiente" / "next"`,
		`"continuar" / "continue"`,
		`"la otra card" / "the other card"`,
		`"avanzar" / "move on"`,
		`"verificar" / "verify"`,
		`"archivar" / "archive"`,
		`"eso" / "that"`,
		`"la pendiente" / "the pending one"`,
		`"mover a Ready" / "move to Ready"`,
		"in the user's language",
	})
	// The bootstrap no longer carries its own source hierarchy.
	for _, stale := range []string{"work-state truth", "spec truth", "decision truth"} {
		manifestDocsRequireAbsent(t, text, "session-bootstrap", stale)
	}
	if strings.Contains(text, contextPrecedenceOrder) {
		t.Errorf("session-bootstrap repeats the precedence order; it must defer to context-precedence")
	}
}

func TestReadmeDoesNotDuplicatePrecedenceRule(t *testing.T) {
	readme := manifestDocsRead(t, "README.md")

	if n := strings.Count(readme, contextPrecedenceOrder); n != 0 {
		t.Errorf("README repeats the precedence order %d times, want 0", n)
	}
	manifestDocsRequireAbsent(t, readme, "README.md", "## Context precedence")
}

func TestSyncMaterializesCoreSessionSkillsWithoutRecipes(t *testing.T) {
	f := newRecipeFixture(t)
	result := f.sync(t)
	if result.Code != 0 {
		t.Fatalf("sync exit %d: %s", result.Code, result.Output())
	}
	bundled := filepath.Join(f.cache(t), ".bundled", "skills")
	for _, id := range []string{"context-precedence", "session-bootstrap"} {
		md := filepath.Join(bundled, id, "SKILL.md")
		if !isFile(md) {
			t.Errorf("core skill %s not materialized at %s", id, md)
			continue
		}
		if got, want := ReadFile(t, md), ReadFile(t, filepath.Join(repoRoot, "bundled-skills", id, "SKILL.md")); got != want {
			t.Errorf("materialized %s differs from bundled-skills source", id)
		}
	}
	agents := ReadFile(t, filepath.Join(f.project, "AGENTS.md"))
	if strings.Contains(agents, contextPrecedenceOrder) {
		t.Errorf("AGENTS.md must not repeat the precedence order")
	}
}
