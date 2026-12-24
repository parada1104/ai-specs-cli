package config

import (
	"fmt"
	"reflect"
	"strings"

	"ai-specs.dev/ai-specs/internal/toml"
)

// PlanBuildRecipeID is the retired plan-build-flow recipe. Sync still moves the
// product_exclude an old manifest declares under it to [project] before it drops the
// section.
const PlanBuildRecipeID = "plan-build-flow"

// MigrateProductExclude copies [recipes.plan-build-flow.config].product_exclude to
// [project].product_exclude; the recipe's section is dropped afterwards with the rest
// of the retired recipe. It returns "migrated" when it wrote the key, "invalid" when
// the declared value is not a list of strings, and "" when there is nothing to do: a
// value already in [project] wins. The rewrite is parsed and compared with the expected
// tree before anything is written.
func MigrateProductExclude(manifestPath string) (string, error) {
	const key = "product_exclude"
	original, err := readManifestText(manifestPath)
	if err != nil {
		return "", err
	}
	manifest, err := toml.Parse([]byte(original))
	if err != nil {
		return "", err
	}
	_, _, cfg := RecipeConfigState(manifest, PlanBuildRecipeID)
	raw, ok := LookupNestedConfig(cfg, key)
	if !ok {
		return "", nil
	}
	if project, _ := manifest.Table("project"); project != nil {
		if _, ok := project.Get(key); ok {
			return "", nil
		}
	}
	items, ok := raw.([]any)
	if !ok {
		return "invalid", nil
	}
	patterns := make([]string, 0, len(items))
	for _, item := range items {
		pattern, ok := item.(string)
		if !ok {
			return "invalid", nil
		}
		patterns = append(patterns, tomlBasicString(pattern))
	}
	newContent := joinSegments(insertProjectKey(splitSegments(original), key+" = ["+strings.Join(patterns, ", ")+"]\n"))

	parsed, err := toml.Parse([]byte(newContent))
	if err != nil {
		return "", fmt.Errorf("the rewrite would produce invalid TOML (%v)", err)
	}
	want := manifest.Any()
	project, _ := want["project"].(map[string]any)
	if project == nil {
		project = map[string]any{}
		want["project"] = project
	}
	project[key] = items
	if !reflect.DeepEqual(parsed.Any(), want) {
		return "", fmt.Errorf("the rewrite would change other keys of the manifest")
	}
	if err := atomicWrite(manifestPath, newContent); err != nil {
		return "", err
	}
	return "migrated", nil
}
