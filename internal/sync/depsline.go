package sync

// The one line sync prints about the host: which tools the enabled recipes
// need that are missing or unusable, and the command that helps. It never
// installs, asks, goes to the network or fails the sync.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/deps"
	"ai-specs.dev/ai-specs/internal/engram"
	"ai-specs.dev/ai-specs/internal/obsidian"
	"ai-specs.dev/ai-specs/internal/toml"
)

// PlaywrightMCPArgs are the args the Playwright MCP is rendered with (the
// manifest's [mcp.playwright].args over the recipe preset), nil when it is off.
func PlaywrightMCPArgs(projectRoot, home string) []string {
	raw, err := os.ReadFile(filepath.Join(projectRoot, "ai-specs", "ai-specs.toml"))
	if err != nil {
		return nil
	}
	manifest, err := toml.Parse(raw)
	if err != nil {
		return nil
	}
	if len(playwrightMCPRecipeIDs([]string{playwrightRecipeID}, manifest, io.Discard)) == 0 {
		return nil
	}
	recipe, err := deps.ReadCatalogRecipe(home, playwrightRecipeID)
	if err != nil {
		return nil
	}
	args := []string{}
	for _, preset := range recipe.McpPresetsFor(recipeConfigFor(manifest, playwrightRecipeID)) {
		if preset.ID == "playwright" {
			args = stringArgs(preset.Config["args"], args)
		}
	}
	if servers, ok := manifest.Table("mcp"); ok {
		if entry, ok := servers.Table("playwright"); ok {
			if v, ok := entry.Get("args"); ok {
				args = stringArgs(v, args)
			}
		}
	}
	return args
}

// stringArgs reads a TOML array as argv, keeping fallback when v is not one.
func stringArgs(v any, fallback []string) []string {
	list, ok := v.([]any)
	if !ok {
		return fallback
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, fmt.Sprint(item))
	}
	return out
}

// HostNeeds is deps.ProjectNeeds with the Playwright MCP args resolved.
func HostNeeds(projectRoot, home string) []deps.Need {
	needs := deps.ProjectNeeds(projectRoot, home, PlaywrightMCPArgs(projectRoot, home))
	for i := range needs {
		if needs[i].Binary == "obsidian" {
			describeObsidian(&needs[i])
		}
	}
	return needs
}

// obsidianHost is the machine describeObsidian looks at; tests replace it.
var obsidianHost = obsidian.DefaultHost

// describeObsidian replaces the PATH probe, which calls an installed app missing
// while its command is not registered, and takes the desktop binary Linux packages
// put on PATH for the command.
func describeObsidian(need *deps.Need) {
	binary, onPath, problem := obsidianHost().Find()
	switch {
	case problem == nil && onPath:
		need.State, need.Result.ResolvedPath = deps.StateOK, binary
	case problem == nil || problem.State == obsidian.CLIOff:
		need.State, need.Advice = "not registered", obsidian.EnableCLI
	case problem.State == obsidian.AppWithoutCLI:
		need.State, need.Advice = "without CLI", problem.Next
	default:
		need.State, need.Advice = deps.StateMissing, problem.Next
	}
}

// hostNeedsLine words the needs that are not met, "" when all are. Each tool
// appears once, with the recipes that need it.
func hostNeedsLine(needs []deps.Need, home string) string {
	var parts []string
	command := "ai-specs deps"
	for _, need := range needs {
		if need.State == deps.StateOK {
			continue
		}
		state := need.State
		if need.State == deps.StateTooOld && need.Result.Version != "" {
			state += ": " + need.Result.Version + " < " + need.Dep.MinVersion
		}
		parts = append(parts, fmt.Sprintf("%s %s (%s)", need.Binary, state, strings.Join(need.Recipes, ", ")))
		if installableNeed(need, home) {
			command = "ai-specs deps install"
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "  ! host needs: " + strings.Join(parts, "; ") + ". Run: " + command
}

// memoryLine names the project's agents that lack Engram's integration, "" when the
// recipe is off or nothing is missing. Setup is per user, so sync only says it.
func memoryLine(projectRoot string) string {
	path := filepath.Join(projectRoot, "ai-specs", "ai-specs.toml")
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	manifest, err := toml.Parse(raw)
	if err != nil {
		return ""
	}
	if _, enabled, _ := config.RecipeConfigState(manifest, engram.RecipeID); !enabled {
		return ""
	}
	host, err := engram.NewHost()
	if err != nil {
		return ""
	}
	ids, _ := config.EnabledAgents(path)
	var lacking []string
	for _, id := range ids {
		if agent, ok := engram.Find(id); ok && !host.Inspect(agent).Ready() {
			lacking = append(lacking, id)
		}
	}
	if len(lacking) == 0 {
		return ""
	}
	return "  ! Engram memory is not set up for you in: " + strings.Join(lacking, ", ") + ". Run: ai-specs setup"
}

func installableNeed(need deps.Need, home string) bool {
	if need.Browser != nil {
		return len(need.Browser.Install) > 0
	}
	if need.State == deps.StateNotOnPath || need.Advice != "" {
		return false // `ai-specs deps` prints the PATH line
	}
	plan, err := need.Plan(home)
	return err == nil && plan.Installable()
}
