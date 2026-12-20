package cli

import (
	"os"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/toml"
)

// trackerItemNoun names the bound tracker's item. tracker-flow names it by the
// provider its config binds (trello card, linear issue, jinna work-package); any
// other recipe id uses the shared id-keyed mapping.
func trackerItemNoun(root, recipeID string) string {
	if recipeID == "tracker-flow" {
		return trackerProviderNoun(trackerFlowProviderAt(root))
	}
	return trackerProviderNoun(recipeID)
}

// trackerProviderNoun maps a provider or recipe id to its canonical native_type
// ("card" | "issue" | "work-package" | "item").
func trackerProviderNoun(provider string) string {
	p := strings.ToLower(strings.TrimSpace(provider))
	switch {
	case strings.Contains(p, "trello"):
		return "card"
	case strings.Contains(p, "linear"), strings.Contains(p, "jira"):
		return "issue"
	case strings.Contains(p, "jinna"), strings.Contains(p, "openproject"):
		return "work-package"
	}
	return "item"
}

// trackerItemProvider resolves the concrete provider name ("trello" | "linear" |
// "jinna" | "jira") for the bound tracker recipe, or "" when unknown.
func trackerItemProvider(root, recipeID string) string {
	if recipeID == "tracker-flow" {
		switch p := strings.ToLower(strings.TrimSpace(trackerFlowProviderAt(root))); p {
		case "trello", "linear", "jinna", "jira":
			return p
		default:
			return ""
		}
	}
	p := strings.ToLower(strings.TrimSpace(recipeID))
	switch {
	case strings.Contains(p, "trello"):
		return "trello"
	case strings.Contains(p, "linear"):
		return "linear"
	case strings.Contains(p, "jinna"):
		return "jinna"
	case strings.Contains(p, "jira"):
		return "jira"
	}
	return ""
}

// trackerFlowProviderAt reads recipes.tracker-flow.config.provider from the
// project manifest. An absent or unreadable value takes the recipe default.
func trackerFlowProviderAt(root string) string {
	const recipeDefault = "trello"
	raw, err := os.ReadFile(filepath.Join(root, "ai-specs", "ai-specs.toml"))
	if err != nil {
		return recipeDefault
	}
	doc, err := toml.Parse(raw)
	if err != nil {
		return recipeDefault
	}
	recipes, ok := doc.Table("recipes")
	if !ok || recipes == nil {
		return recipeDefault
	}
	entry, ok := recipes.Table("tracker-flow")
	if !ok || entry == nil {
		return recipeDefault
	}
	cfg, ok := entry.Table("config")
	if !ok || cfg == nil {
		return recipeDefault
	}
	if provider, ok := cfg.String("provider"); ok {
		return provider
	}
	return recipeDefault
}
