// ROB-9 T4: prose contracts for the trello-mcp-workflow recipe (S3-S7).
package blackbox

import (
	"regexp"
	"strings"
	"testing"
)

// trelloProseSurfaces is every recipe document the S3-S7 prose rules cover.
func trelloProseSurfaces(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"init.md":            trelloPortRecipeFile(t, "init.md"),
		"SKILL.md":           trelloPortRecipeFile(t, "skills", "trello-mcp-workflow", "SKILL.md"),
		"trello-workflow.md": trelloPortRecipeFile(t, "commands", "trello-workflow.md"),
		"README.md":          trelloPortRecipeFile(t, "README.md"),
		"recipe.toml":        trelloPortRecipeFile(t, "recipe.toml"),
	}
}

// S3: the MCP env block uses the $VAR reference form that sync renders per runtime,
// never the Cursor-header-only syntax.
func TestTrelloProseEnvRefsUseDollarVarForm(t *testing.T) {
	trelloPortContains(t, "init.md", trelloPortRecipeFile(t, "init.md"),
		`TRELLO_API_KEY = "$TRELLO_API_KEY"`, `TRELLO_TOKEN = "$TRELLO_TOKEN"`)
	for name, text := range trelloProseSurfaces(t) {
		t.Run(name, func(t *testing.T) {
			trelloPortLacks(t, name, text, "${env:")
		})
	}
}

// S4: the board guard is the single owner of trello_set_active_board. Bootstrap and
// the other capabilities never call it directly.
func TestTrelloProseBoardGuardIsSoleOwnerOfSetActiveBoard(t *testing.T) {
	skill := trelloPortRecipeFile(t, "skills", "trello-mcp-workflow", "SKILL.md")
	guardStart := strings.Index(skill, "### Board Guard")
	guardEnd := strings.Index(skill, "### Card idBoard Validation")
	bootstrapStart := strings.Index(skill, "## Capability: trello-session-bootstrap")
	bootstrapEnd := strings.Index(skill, "## Card link section")
	if guardStart < 0 || guardEnd < guardStart || bootstrapStart < 0 || bootstrapEnd < bootstrapStart {
		t.Fatalf("SKILL.md section markers moved: guard=%d..%d bootstrap=%d..%d",
			guardStart, guardEnd, bootstrapStart, bootstrapEnd)
	}
	guard := skill[guardStart:guardEnd]
	trelloPortContains(t, "SKILL.md board guard", guard, "trello_set_active_board(board_id)")
	trelloPortLacks(t, "SKILL.md bootstrap", skill[bootstrapStart:bootstrapEnd], "trello_set_active_board(")
	trelloPortLacks(t, "SKILL.md", skill, "MAY only be called", "explicit session setup", "bootstrap only", "Required once per session")
	if got, inGuard := strings.Count(skill, "trello_set_active_board("), strings.Count(guard, "trello_set_active_board("); got != inGuard {
		t.Errorf("SKILL.md calls trello_set_active_board( %d times, %d inside the board guard: only the guard may call it", got, inGuard)
	}
	command := trelloPortRecipeFile(t, "commands", "trello-workflow.md")
	trelloPortLacks(t, "trello-workflow.md", command, "bootstrap only", "Required once per session")
}

// S5: lists are named through the configured review_list (default Review), never hardcoded.
func TestTrelloProseReviewListIsConfiguredNotHardcoded(t *testing.T) {
	for name, text := range trelloProseSurfaces(t) {
		t.Run(name, func(t *testing.T) {
			trelloPortLacks(t, name, text, "In Review")
		})
	}
	trelloPortContains(t, "SKILL.md", trelloPortRecipeFile(t, "skills", "trello-mcp-workflow", "SKILL.md"), "`review_list`")
	trelloPortContains(t, "trello-workflow.md", trelloPortRecipeFile(t, "commands", "trello-workflow.md"), "`review_list`")
}

// S6: the npx server is pinned to an exact published version, never floating.
var (
	trelloPinnedMCPArgs      = regexp.MustCompile(`args = \["-y", "@delorenj/mcp-server-trello@\d+\.\d+\.\d+"\]`)
	trelloUnpinnedMCPPackage = regexp.MustCompile(`@delorenj/mcp-server-trello(@latest)?"`)
)

func TestTrelloProseMCPServerPackageIsExactlyPinned(t *testing.T) {
	if !trelloPinnedMCPArgs.MatchString(trelloPortRecipeFile(t, "recipe.toml")) {
		t.Errorf("recipe.toml mcp args do not pin @delorenj/mcp-server-trello to an exact version")
	}
	for name, text := range trelloProseSurfaces(t) {
		if trelloUnpinnedMCPPackage.MatchString(text) {
			t.Errorf("%s names @delorenj/mcp-server-trello without an exact version", name)
		}
	}
}

// trelloBareWorktreeGateLines lists lines that name worktree-gate without the ai-specs
// prefix. A quoted real stderr line (`worktree-gate: ...`) is evidence, not a command.
func trelloBareWorktreeGateLines(text string) []string {
	const verb = "worktree-gate"
	var bare []string
	for _, line := range strings.Split(text, "\n") {
		for from := 0; ; {
			i := strings.Index(line[from:], verb)
			if i < 0 {
				break
			}
			pos := from + i
			end := pos + len(verb)
			qualified := strings.HasSuffix(line[:pos], "ai-specs ")
			quotedStderr := strings.HasPrefix(line[end:], ":")
			if !qualified && !quotedStderr {
				bare = append(bare, strings.TrimSpace(line))
				break
			}
			from = end
		}
	}
	return bare
}

// S7: every worktree-gate command in the docs carries the ai-specs prefix.
func TestTrelloProseWorktreeGateCommandsCarryAISpecsPrefix(t *testing.T) {
	surfaces := trelloProseSurfaces(t)
	for _, name := range []string{"SKILL.md", "trello-workflow.md", "README.md"} {
		t.Run(name, func(t *testing.T) {
			if bare := trelloBareWorktreeGateLines(surfaces[name]); len(bare) > 0 {
				t.Errorf("%s: worktree-gate without the ai-specs prefix:\n  %s", name, strings.Join(bare, "\n  "))
			}
		})
	}
	// PRESERVE: the quoted real stderr string stays verbatim.
	trelloPortContains(t, "README.md", surfaces["README.md"], "worktree-gate: ledger --write failed:")
}

// S7: README used `--checkpoint archive-close` as a runnable write, which the host refuses.
// Closure is recorded by `ai-specs worktree-cleanup` after the merge.
func TestTrelloProseNoRunnableArchiveCloseCommand(t *testing.T) {
	for name, text := range trelloProseSurfaces(t) {
		for _, line := range strings.Split(text, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.Contains(trimmed, "--checkpoint archive-close") &&
				(strings.HasPrefix(trimmed, "worktree-gate") || strings.HasPrefix(trimmed, "ai-specs ")) {
				t.Errorf("%s: runnable archive-close command: %s", name, trimmed)
			}
		}
	}
	trelloPortContains(t, "README.md", trelloPortRecipeFile(t, "README.md"), "`ai-specs worktree-cleanup`")
}
