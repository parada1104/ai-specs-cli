package sync

import (
	"bytes"
	"encoding/json"
	"path/filepath"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/toml"
	"ai-specs.dev/worktree-gate/shared"
)

// PlanReconcileStamps acquires each enabled recipe's declared
// [config.reconcile] table and its declared config-field defaults, then plans
// one stamp per recipe with the shared planner. It mirrors the Python stamp
// authority (_stamp_recipe_reconcile_defaults_python at
// lib/_internal/recipe-materialize.py:407-415), which catches every read
// failure and continues: a missing, unreadable, invalid, or structurally
// invalid recipe.toml, and a recipe without a [config.reconcile] table, all
// produce no stamp. A field default is acquired only when the declared default
// is present (Python's `field.default is not None`), so TOML false and 0
// survive while an absent default does not. Repeated ids dedupe on the first
// occurrence so first-seen enabled order is stable.
func PlanReconcileStamps(catalogDir string, recipeIDs []string) []shared.ReconcileStampEntry {
	return PlanReconcileStampsForManifest(catalogDir, recipeIDs, nil)
}

// PlanReconcileStampsForManifest selects a recipe's provider-scoped reconcile
// mapping from [config.reconcile_providers.<provider>] when declared and
// matching the manifest's configured provider (falling back to the recipe's
// default provider field), or otherwise uses [config.reconcile].
func PlanReconcileStampsForManifest(catalogDir string, recipeIDs []string, manifest *toml.Table) []shared.ReconcileStampEntry {
	out := []shared.ReconcileStampEntry{}
	seen := make(map[string]bool, len(recipeIDs))
	for _, rid := range recipeIDs {
		if seen[rid] {
			continue
		}
		seen[rid] = true
		recipe, err := schema.LoadRecipeToml(filepath.Join(catalogDir, rid, "recipe.toml"))
		if err != nil {
			continue
		}
		reconcileMap := resolveProviderReconcile(recipe, rid, manifest)
		if reconcileMap == nil {
			continue
		}
		source := shared.ReconcileStampSource{
			Reconcile: reconcileMap,
			Fields:    declaredFieldDefaults(recipe),
		}
		out = append(out, shared.ReconcileStampEntry{ID: rid, Stamp: shared.BuildReconcileStamp(source)})
	}
	return out
}

func resolveProviderReconcile(recipe *schema.Recipe, recipeID string, manifest *toml.Table) map[string]any {
	if recipe == nil || recipe.ConfigSchema == nil {
		return nil
	}
	if manifest != nil {
		if rawProviders, ok := recipe.ConfigSchema.Extra["reconcile_providers"]; ok {
			if providersMap, ok := rawProviders.(map[string]any); ok {
				provider := recipeProviderFromManifest(manifest, recipeID, recipe)
				if provider != "" {
					if rawChosen, exists := providersMap[provider]; exists {
						if chosen, ok := toml.PlainValue(rawChosen).(map[string]any); ok {
							return chosen
						}
					}
				}
			}
		}
	}
	declared, ok := recipe.ConfigSchema.Tables["reconcile"]
	if !ok || declared == nil {
		return nil
	}
	return plainReconcileValues(declared.Values)
}

func recipeProviderFromManifest(manifest *toml.Table, recipeID string, recipe *schema.Recipe) string {
	_, _, cfg := config.RecipeConfigState(manifest, recipeID)
	if cfg != nil {
		if p, ok := cfg.String("provider"); ok && p != "" {
			return p
		}
	}
	if recipe != nil && recipe.ConfigSchema != nil {
		if field, ok := recipe.ConfigSchema.Fields["provider"]; ok && field != nil {
			if p, ok := field.Default.(string); ok && p != "" {
				return p
			}
		}
	}
	return ""
}

// splitReconcileStamp is the S8 ownership split of one planned stamp: a key
// the project's [recipes.<id>.config] table already sets to a DIFFERENT value
// is the project's value, so it is returned in kept instead of in the write set
// and the caller reports it. A key the project never set stays stampable, and
// an explicit value that already equals the declared one stays in the write set
// (the shared writer then finds nothing pending). No ownership record exists
// for a previously stamped value, so the divergence is re-decided from the
// manifest on every run rather than remembered in the lock.
func splitReconcileStamp(manifest *toml.Table, recipeID string, stamp *shared.OrderedMap) (*shared.OrderedMap, []string, error) {
	_, _, config := config.RecipeConfigState(manifest, recipeID)
	write := shared.NewOrderedMap()
	kept := []string{}
	for _, key := range stamp.Keys() {
		value, _ := stamp.Get(key)
		if config != nil {
			if current, ok := config.Get(key); ok {
				same, err := sameStampValue(current, value)
				if err != nil {
					return nil, nil, err
				}
				if !same {
					kept = append(kept, key)
					continue
				}
			}
		}
		write.Set(key, value)
	}
	return write, kept, nil
}

// sameStampValue compares a parsed manifest value with a stamp value in the
// stamp's own JSON domain: the stamp reached the writer through one
// sorted-key JSON round trip, so both sides marshal to the same bytes exactly
// when the values are structurally equal.
func sameStampValue(manifestValue, stampValue any) (bool, error) {
	left, err := json.Marshal(toml.PlainValue(manifestValue))
	if err != nil {
		return false, err
	}
	right, err := json.Marshal(stampValue)
	if err != nil {
		return false, err
	}
	return bytes.Equal(left, right), nil
}

// plainReconcileValues normalizes the declared [config.reconcile] values one
// field at a time. The raw values arrive as *toml.Table and []*toml.Table, and
// toml.PlainValue never descends into an arbitrary map: normalizing the
// enclosing Values map would hand the shared planner raw tables, whose
// expectations type assertion fails and silently drops every used-field
// default. The same per-field rule applies to each declared field default
// below (a table or array-of-tables default must reach the planner plain).
func plainReconcileValues(values map[string]any) map[string]any {
	out := make(map[string]any, len(values))
	for name, value := range values {
		out[name] = toml.PlainValue(value)
	}
	return out
}

// declaredFieldDefaults collects every recognized config field whose declared
// default is present. The shared planner narrows this map to the field names
// the declared reconcile mapping actually uses.
func declaredFieldDefaults(recipe *schema.Recipe) map[string]any {
	fields := map[string]any{}
	for name, field := range recipe.ConfigSchema.Fields {
		if field != nil && field.Default != nil {
			fields[name] = toml.PlainValue(field.Default)
		}
	}
	return fields
}
