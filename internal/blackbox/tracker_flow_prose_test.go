// ROB-14 (T1b): prose contracts for the provider-neutral tracker-flow recipe.
// The shared skill, the command, the README and the item templates are
// provider-neutral; the S5 rule (no migration of Trello boards or cards to another
// provider) must be stated by the shared surfaces and by every adapter. Mirrors
// the vcs-flow port tests: read the catalog surfaces directly.
package blackbox

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// tfpFile reads a file under catalog/recipes/tracker-flow.
func tfpFile(t *testing.T, parts ...string) string {
	t.Helper()
	return ReadFile(t, filepath.Join(append([]string{repoRoot, "catalog", "recipes", "tracker-flow"}, parts...)...))
}

func tfpContains(t *testing.T, what, text string, needles ...string) {
	t.Helper()
	for _, needle := range needles {
		if !strings.Contains(text, needle) {
			t.Errorf("%s: missing %q", what, needle)
		}
	}
}

func tfpLacks(t *testing.T, what, text string, needles ...string) {
	t.Helper()
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			t.Errorf("%s: must not contain %q", what, needle)
		}
	}
}

// tfpAdapters are the per-provider adapters under the skill.
var tfpAdapters = []string{"trello.md", "linear.md", "jinna.md", "jira.md"}

// tfpSharedSurfaces are the provider-neutral documents the S5 and neutrality rules
// cover (the adapters are included per test where they apply).
func tfpSharedSurfaces(t *testing.T) map[string]string {
	t.Helper()
	surfaces := map[string]string{
		"SKILL.md":            tfpFile(t, "skills", "tracker-flow", "SKILL.md"),
		"tracker-workflow.md": tfpFile(t, "commands", "tracker-workflow.md"),
		"init.md":             tfpFile(t, "init.md"),
		"README.md":           tfpFile(t, "README.md"),
		"recipe.toml":         tfpFile(t, "recipe.toml"),
	}
	for _, name := range tfpAdapters {
		surfaces["adapters/"+name] = tfpFile(t, "skills", "tracker-flow", "adapters", name)
	}
	return surfaces
}

// S5: the adapters and the README state that tracker-flow never migrates or
// copies existing items to another provider, and the shared skill says so too.
var tfpS5Statement = regexp.MustCompile(`(?i)never migrates(,| or) copies`)

func TestTrackerFlowProseS5NeverMigratesTrelloItems(t *testing.T) {
	for _, name := range tfpAdapters {
		t.Run(name, func(t *testing.T) {
			text := tfpFile(t, "skills", "tracker-flow", "adapters", name)
			if !tfpS5Statement.MatchString(text) {
				t.Errorf("adapters/%s: S5 statement missing (tracker-flow never migrates or copies items)", name)
			}
		})
	}
	tfpContains(t, "README.md", tfpFile(t, "README.md"), "S5: no migration between providers")
	if !tfpS5Statement.MatchString(tfpFile(t, "skills", "tracker-flow", "SKILL.md")) {
		t.Errorf("SKILL.md: S5 statement missing")
	}
}

// S5 offers no command, hook or doc that copies or moves items between providers.
var tfpCopyOffer = regexp.MustCompile(`(?i)(copy|move|migrate)\w* (the )?(trello )?(boards?|cards?|issues?) (to|into) (linear|openproject|jinna)`)

func TestTrackerFlowProseOffersNoCrossProviderCopy(t *testing.T) {
	for name, text := range tfpSharedSurfaces(t) {
		t.Run(name, func(t *testing.T) {
			if m := tfpCopyOffer.FindString(text); m != "" {
				t.Errorf("%s offers a cross-provider copy: %q", name, m)
			}
		})
	}
}

// The shared surfaces are provider-neutral: the provider's item vocabulary belongs
// to the adapters, so the shared skill names it only as a table row or a reference.
func TestTrackerFlowProseSharedSkillIsProviderNeutral(t *testing.T) {
	skill := tfpFile(t, "skills", "tracker-flow", "SKILL.md")
	tfpContains(t, "SKILL.md", skill, "tracker item", "`provider`", "adapters/trello.md", "adapters/linear.md", "adapters/jinna.md", "adapters/jira.md")
	tfpLacks(t, "SKILL.md", skill, "trello_get_my_cards", "trello_list_boards", "trello_set_active_board",
		"trelloReadWorkspace", "trelloReadInbox", "trelloWriteInbox", "trelloReadPlanner", "trelloWritePlanner")
	tfpLacks(t, "command tracker-workflow.md", tfpFile(t, "commands", "tracker-workflow.md"), "bootstrap only", "Required once per session")
}

// Each adapter names its own MCP surface and reconcile state.
func TestTrackerFlowProseAdaptersNameTheirMCPAndReconcile(t *testing.T) {
	tfpContains(t, "adapters/trello.md", tfpFile(t, "skills", "tracker-flow", "adapters", "trello.md"),
		"https://mcp.trello.com/v1", "OAuth 2.1 DCR", "board_id", "shortLink", "ari:cloud:trello::board/workspace/")
	tfpLacks(t, "adapters/trello.md", tfpFile(t, "skills", "tracker-flow", "adapters", "trello.md"),
		"mcp-server-trello", "trello_set_active_board", "trello_get_my_cards", "trello_list_boards")
	tfpContains(t, "adapters/linear.md", tfpFile(t, "skills", "tracker-flow", "adapters", "linear.md"),
		"https://mcp.linear.app/mcp", "OAuth 2.1 DCR", "team_key", "ROB-14", "[config.reconcile_providers.linear]")
	tfpLacks(t, "adapters/linear.md", tfpFile(t, "skills", "tracker-flow", "adapters", "linear.md"),
		"mcp-remote", "npx -y")
	tfpContains(t, "adapters/jinna.md", tfpFile(t, "skills", "tracker-flow", "adapters", "jinna.md"),
		"OPENPROJECT_BASE_URL", "OpenProject", "work package", "[config.reconcile_providers.jinna]", "work-package-template.md")
	tfpContains(t, "adapters/jira.md", tfpFile(t, "skills", "tracker-flow", "adapters", "jira.md"),
		"https://mcp.atlassian.com/v2/mcp", "OAuth 2.1 DCR", "project_key", "PROJ-123", "[config.reconcile_providers.jira]", "issue-template.md")
	tfpLacks(t, "adapters/jira.md", tfpFile(t, "skills", "tracker-flow", "adapters", "jira.md"),
		"JIRA_API_TOKEN", "mcp-remote", "npx -y")
}

// The Linear provider needs no API key, so no env var reference names one.
func TestTrackerFlowProseLinearNeedsNoEnvKey(t *testing.T) {
	linear := tfpFile(t, "skills", "tracker-flow", "adapters", "linear.md")
	tfpContains(t, "adapters/linear.md", linear, "No API key is stored in `ai-specs.env`")
	tfpLacks(t, "adapters/linear.md", linear, "LINEAR_API_KEY", "$LINEAR")
}

// Env references use the $VAR form that sync renders, never the Cursor-only syntax.
func TestTrackerFlowProseEnvRefsUseDollarVarForm(t *testing.T) {
	for name, text := range tfpSharedSurfaces(t) {
		t.Run(name, func(t *testing.T) {
			tfpLacks(t, name, text, "${env:")
		})
	}
}

// Both Trello and Linear presets use native Streamable HTTP OAuth 2.1 DCR with no npx or API keys.
func TestTrackerFlowProseRemoteHTTPPresets(t *testing.T) {
	recipe := tfpFile(t, "recipe.toml")
	tfpContains(t, "recipe.toml", recipe,
		`url = "https://mcp.trello.com/v1"`,
		`url = "https://mcp.linear.app/mcp"`,
		`url = "https://mcp.atlassian.com/v2/mcp"`,
		`url = "${OPENPROJECT_BASE_URL}/mcp"`,
		`type = "http"`)
	if strings.Count(recipe, "[[deps.cli]]") != 1 || !strings.Contains(recipe, `binary = "git"`) {
		t.Errorf("recipe.toml must declare git as its only CLI dependency:\n%s", recipe)
	}
	tfpLacks(t, "recipe.toml", recipe,
		"@delorenj/mcp-server-trello",
		"mcp-remote",
		"TRELLO_API_KEY",
		"TRELLO_TOKEN")
}

// Every worktree-gate command in the shared docs carries the ai-specs prefix; a
// quoted real stderr line (`worktree-gate: ...`) is evidence, not a command.
func tfpBareWorktreeGateLines(text string) []string {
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

func TestTrackerFlowProseWorktreeGateCommandsCarryAISpecsPrefix(t *testing.T) {
	surfaces := tfpSharedSurfaces(t)
	for name, text := range surfaces {
		t.Run(name, func(t *testing.T) {
			if bare := tfpBareWorktreeGateLines(text); len(bare) > 0 {
				t.Errorf("%s: worktree-gate without the ai-specs prefix:\n  %s", name, strings.Join(bare, "\n  "))
			}
		})
	}
}

// `--checkpoint archive-close` is a usage error; closure is `ai-specs worktree-cleanup`.
func TestTrackerFlowProseNoRunnableArchiveCloseCommand(t *testing.T) {
	for name, text := range tfpSharedSurfaces(t) {
		for _, line := range strings.Split(text, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.Contains(trimmed, "--checkpoint archive-close") &&
				(strings.HasPrefix(trimmed, "worktree-gate") || strings.HasPrefix(trimmed, "ai-specs ")) {
				t.Errorf("%s: runnable archive-close command: %s", name, trimmed)
			}
		}
	}
	tfpContains(t, "README.md", tfpFile(t, "README.md"), "`ai-specs worktree-cleanup`")
}

// The old recipe id is gone from the shared skill, the adapters, the command and
// the templates; only the README's migration note names it.
func TestTrackerFlowProseNoLegacyRecipeIDInLiveSurfaces(t *testing.T) {
	surfaces := tfpSharedSurfaces(t)
	delete(surfaces, "README.md")
	delete(surfaces, "recipe.toml")
	for name, text := range surfaces {
		tfpLacks(t, name, text, "trello-mcp-workflow")
	}
	for _, name := range []string{"card-feature.md", "card-bug.md", "card-spike.md", "card-epic.md", "card-handoff.md", "card-decision.md"} {
		tfpLacks(t, "templates/"+name, tfpFile(t, "templates", name), "Board:", "trello", "Trello")
	}
}
