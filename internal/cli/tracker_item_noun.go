package cli

import (
	"os"
	"path/filepath"

	"ai-specs.dev/ai-specs/internal/toml"
)

// trackerItemNoun names the bound tracker's item. tracker-flow names it by the
// provider its config binds (trello card, linear issue, jinna work package); any
// other recipe id keeps the id-keyed trackerGateItemNoun mapping (ROB-14 C2).
func trackerItemNoun(root, recipeID string) string {
	if recipeID != "tracker-flow" {
		return trackerGateItemNoun(recipeID)
	}
	switch trackerFlowProviderAt(root) {
	case "trello":
		return "card"
	case "linear":
		return "issue"
	case "jinna":
		return "work package"
	}
	return "item"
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
