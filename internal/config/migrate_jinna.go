package config

import (
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"ai-specs.dev/ai-specs/internal/toml"
)

const jinnaRetiredID = "jinna-mcp-recipe"

// MigrateJinnaMCPRecipe folds the retired [recipes.jinna-mcp-recipe] section
// into [recipes.tracker-flow] (provider = "jinna"), modeled on
// MigratePlaywrightMCPRecipe:
//   - Without [recipes.tracker-flow], the old section is renamed, retired `mode`
//     is dropped, and `provider = "jinna"` is set in [recipes.tracker-flow.config].
//   - With [recipes.tracker-flow] already present, the retired section is removed,
//     non-retired config keys not already set on [recipes.tracker-flow.config] are
//     copied verbatim (never clobbering existing tracker-flow settings), and
//     `provider = "jinna"` is set only when [recipes.tracker-flow.config] does not
//     already set `provider` and the retired section was enabled.
//   - A disabled [recipes.tracker-flow] next to an enabled [recipes.jinna-mcp-recipe]
//     is refused and leaves ai-specs.toml byte-for-byte intact.
//   - `[[bindings]]` naming jinna-mcp-recipe are rewritten to tracker-flow (or
//     dropped when an identical tracker-flow binding already exists).
//
// It returns whether the manifest was rewritten and whether that rewrite set
// provider = "jinna".
func MigrateJinnaMCPRecipe(manifestPath string) (migrated, setProvider bool, err error) {
	original, err := readManifestText(manifestPath)
	if err != nil {
		return false, false, err
	}
	manifest, err := toml.Parse([]byte(original))
	if err != nil {
		return false, false, err
	}
	recipes, ok := manifest.Table("recipes")
	if !ok || recipes == nil {
		return false, false, nil
	}
	if _, ok := recipes.Get(jinnaRetiredID); !ok {
		return false, false, nil
	}
	oldTable, ok := recipes.Table(jinnaRetiredID)
	if !ok || oldTable == nil {
		value, _ := recipes.Get(jinnaRetiredID)
		return false, false, fmt.Errorf("[recipes.%s] is not a table (found %T); fix or remove it by hand. ai-specs.toml was not modified.", jinnaRetiredID, value)
	}
	_, hasTracker := recipes.Get(TrackerRecipeID)
	var trackerTable *toml.Table
	if hasTracker {
		trackerTable, ok = recipes.Table(TrackerRecipeID)
		if !ok || trackerTable == nil {
			value, _ := recipes.Get(TrackerRecipeID)
			return false, false, fmt.Errorf("[recipes.%s] is not a table (found %T); fix or remove it by hand. ai-specs.toml was not modified.", TrackerRecipeID, value)
		}
	}
	oldEnabled, _ := oldTable.Bool("enabled")
	if hasTracker && oldEnabled {
		if trEnabled, ok := trackerTable.Bool("enabled"); ok && !trEnabled {
			return false, false, fmt.Errorf("[recipes.%s] is enabled but [recipes.%s] sets enabled = false; enable %s or remove [recipes.%s] by hand. ai-specs.toml was not modified.", jinnaRetiredID, TrackerRecipeID, TrackerRecipeID, jinnaRetiredID)
		}
	}

	oldCfg, _ := oldTable.Table("config")
	var trackerCfg *toml.Table
	if hasTracker {
		trackerCfg, _ = trackerTable.Table("config")
	}

	// Determine whether to set provider = "jinna" and which extra keys to carry over.
	// Never clobber an explicit provider (or an implicit trello/linear/jira binding
	// signalled by board_id/team_key/project_key on an existing tracker-flow table).
	providerAlreadySet := false
	if trackerCfg != nil {
		for _, k := range []string{"provider", "board_id", "team_key", "project_key"} {
			if _, exists := trackerCfg.Get(k); exists {
				providerAlreadySet = true
				break
			}
		}
	}
	setProvider = (!hasTracker || oldEnabled) && !providerAlreadySet

	// Collect non-retired config keys from jinna-mcp-recipe to insert into tracker-flow.config.
	// When !hasTracker, existing keys stay in place via section rename (only retired `mode` is dropped).
	var extraKeys []string
	extraValues := map[string]any{}
	if hasTracker && oldCfg != nil {
		for _, k := range oldCfg.Keys() {
			if k == "mode" || k == "provider" {
				continue
			}
			if trackerCfg != nil {
				if _, exists := trackerCfg.Get(k); exists {
					continue // never clobber existing tracker-flow setting
				}
			}
			v, _ := oldCfg.Get(k)
			if isSimpleTOMLLiteral(v) {
				extraKeys = append(extraKeys, k)
				extraValues[k] = v
			} else {
				return false, false, fmt.Errorf("[recipes.%s.config].%s has unsupported type %T for automatic migration; migrate it to [recipes.%s.config] by hand. ai-specs.toml was not modified.", jinnaRetiredID, k, v, TrackerRecipeID)
			}
		}
		sort.Strings(extraKeys)
	}

	headerRe := regexp.MustCompile(`^(\s*\[\s*recipes\s*\.\s*)` + regexp.QuoteMeta(jinnaRetiredID) + `(\s*[.\]])`)
	oldCfgHeaderRe := regexp.MustCompile(`^\s*\[\s*recipes\s*\.\s*` + regexp.QuoteMeta(jinnaRetiredID) + `\s*\.\s*config\s*\]`)
	trackerHeaderRe := regexp.MustCompile(`^\s*\[\s*recipes\s*\.\s*` + regexp.QuoteMeta(TrackerRecipeID) + `\s*\]`)
	trackerCfgHeaderRe := regexp.MustCompile(`^\s*\[\s*recipes\s*\.\s*` + regexp.QuoteMeta(TrackerRecipeID) + `\s*\.\s*config\s*\]`)
	modeLineRe := regexp.MustCompile(`^\s*mode\s*=`)
	bindingRe := regexp.MustCompile(`^(\s*recipe\s*=\s*["'])` + regexp.QuoteMeta(jinnaRetiredID) + `(["'])`)
	bindingsHeaderRe := regexp.MustCompile(`^\s*\[\[\s*bindings\s*\]\]`)

	var insertLines []string
	if setProvider {
		insertLines = append(insertLines, `provider = "jinna"`)
	}
	for _, k := range extraKeys {
		lit, lerr := formatSimpleTOMLValue(extraValues[k])
		if lerr != nil {
			return false, false, lerr
		}
		insertLines = append(insertLines, fmt.Sprintf("%s = %s", k, lit))
	}

	// Detect existing tracker-flow binding so rewriting doesn't duplicate it.
	hasTrackerBinding := bindingAlreadyNames(manifest.Any()["bindings"], TrackerRecipeID)

	// Filter kept segments first so we know whether [recipes.tracker-flow.config]
	// already exists (either natively or via renaming [recipes.jinna-mcp-recipe.config]).
	allSegments := splitSegments(original)
	kept := allSegments[:0]
	hasTrackerCfgHeader := false
	for _, seg := range allSegments {
		isOldSeg := seg.hasHeader && headerRe.MatchString(seg.header)
		inBindings := seg.hasHeader && bindingsHeaderRe.MatchString(seg.header)

		if isOldSeg && hasTracker {
			continue // tracker-flow already exists: drop retired section
		}
		if inBindings && hasTrackerBinding && segmentNamesRecipe(seg.lines, jinnaRetiredID) {
			continue // avoid duplicate binding naming tracker-flow
		}
		if seg.hasHeader {
			renamed := headerRe.ReplaceAllString(seg.header, "${1}"+TrackerRecipeID+"${2}")
			if trackerCfgHeaderRe.MatchString(renamed) {
				hasTrackerCfgHeader = true
			}
		}
		kept = append(kept, seg)
	}

	var sb strings.Builder
	wroteConfigInserts := false
	for idx, seg := range kept {
		isOldCfgSeg := seg.hasHeader && oldCfgHeaderRe.MatchString(seg.header)
		inBindings := seg.hasHeader && bindingsHeaderRe.MatchString(seg.header)
		renamedHeader := ""
		if seg.hasHeader {
			renamedHeader = headerRe.ReplaceAllString(seg.header, "${1}"+TrackerRecipeID+"${2}")
		}

		for i, line := range seg.lines {
			if i == 0 && seg.hasHeader {
				line = renamedHeader
				sb.WriteString(line)
				if len(insertLines) > 0 && hasTrackerCfgHeader && trackerCfgHeaderRe.MatchString(line) && !wroteConfigInserts {
					wroteConfigInserts = true
					if !strings.HasSuffix(line, "\n") {
						sb.WriteString("\n")
					}
					for _, ins := range insertLines {
						sb.WriteString(ins + "\n")
					}
				}
				continue
			}
			if isOldCfgSeg && !hasTracker && modeLineRe.MatchString(line) {
				continue // drop retired mode key during rename
			}
			if inBindings {
				line = bindingRe.ReplaceAllString(line, "${1}"+TrackerRecipeID+"${2}")
			}
			sb.WriteString(line)
		}

		// When no [recipes.tracker-flow.config] header exists, insert it
		// immediately after the [recipes.tracker-flow] segment so it stays
		// contiguous inside the tracker-flow recipe region.
		if len(insertLines) > 0 && !hasTrackerCfgHeader && !wroteConfigInserts && seg.hasHeader && trackerHeaderRe.MatchString(renamedHeader) {
			wroteConfigInserts = true
			text := sb.String()
			if !strings.HasSuffix(text, "\n") {
				text += "\n"
			}
			if strings.HasSuffix(text, "\n\n") {
				text = strings.TrimSuffix(text, "\n")
			}
			sb.Reset()
			sb.WriteString(text + "\n[recipes." + TrackerRecipeID + ".config]\n")
			for _, ins := range insertLines {
				sb.WriteString(ins + "\n")
			}
			if idx+1 < len(kept) {
				sb.WriteString("\n")
			}
		}
	}

	if len(insertLines) > 0 && !wroteConfigInserts {
		text := sb.String()
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		sb.Reset()
		sb.WriteString(text + "\n[recipes." + TrackerRecipeID + ".config]\n")
		for _, ins := range insertLines {
			sb.WriteString(ins + "\n")
		}
	}

	newContent := sb.String()
	parsed, err := toml.Parse([]byte(newContent))
	if err != nil {
		return false, false, fmt.Errorf("the rewrite would produce invalid TOML (%v). ai-specs.toml was not modified.", err)
	}
	newRecipes, ok := parsed.Table("recipes")
	if !ok || newRecipes == nil {
		return false, false, fmt.Errorf("the rewrite lost [recipes]. ai-specs.toml was not modified.")
	}
	if _, stillOld := newRecipes.Get(jinnaRetiredID); stillOld {
		return false, false, fmt.Errorf("the rewrite still declares [recipes.%s]. ai-specs.toml was not modified.", jinnaRetiredID)
	}
	gotTracker, ok := newRecipes.Table(TrackerRecipeID)
	if !ok || gotTracker == nil {
		return false, false, fmt.Errorf("the rewrite lost [recipes.%s]. ai-specs.toml was not modified.", TrackerRecipeID)
	}

	// Build expected tracker-flow table and verify exact equality.
	var want map[string]any
	if hasTracker {
		want = trackerTable.Any()
	} else {
		want = oldTable.Any()
	}
	wantCfg, _ := want["config"].(map[string]any)
	if !hasTracker && wantCfg != nil {
		delete(wantCfg, "mode")
	}
	if len(insertLines) > 0 {
		if wantCfg == nil {
			wantCfg = map[string]any{}
		}
		if setProvider {
			wantCfg["provider"] = "jinna"
		}
		for _, k := range extraKeys {
			wantCfg[k] = extraValues[k]
		}
		want["config"] = wantCfg
	}
	if !reflect.DeepEqual(gotTracker.Any(), want) {
		return false, false, fmt.Errorf("the rewrite would change [recipes.%s] unexpectedly. ai-specs.toml was not modified.", TrackerRecipeID)
	}

	if err := atomicWrite(manifestPath, newContent); err != nil {
		return false, false, err
	}
	return true, setProvider, nil
}

func isSimpleTOMLLiteral(v any) bool {
	switch x := v.(type) {
	case string, bool, int64, int, float64:
		return true
	case []any:
		for _, elem := range x {
			if !isSimpleTOMLLiteral(elem) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func formatSimpleTOMLValue(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return strconv.Quote(x), nil
	case bool:
		return strconv.FormatBool(x), nil
	case int64:
		return strconv.FormatInt(x, 10), nil
	case int:
		return strconv.Itoa(x), nil
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64), nil
	case []any:
		parts := make([]string, len(x))
		for i, elem := range x {
			s, err := formatSimpleTOMLValue(elem)
			if err != nil {
				return "", err
			}
			parts[i] = s
		}
		return "[" + strings.Join(parts, ", ") + "]", nil
	default:
		return "", fmt.Errorf("unsupported TOML value type %T", v)
	}
}

func bindingAlreadyNames(bindings any, recipeID string) bool {
	list, ok := bindings.([]any)
	if !ok {
		return false
	}
	for _, entry := range list {
		if m, ok := entry.(map[string]any); ok {
			if r, _ := m["recipe"].(string); r == recipeID {
				return true
			}
		}
	}
	return false
}

func segmentNamesRecipe(lines []string, recipeID string) bool {
	re := regexp.MustCompile(`^\s*recipe\s*=\s*["']` + regexp.QuoteMeta(recipeID) + `["']`)
	for _, line := range lines {
		if re.MatchString(line) {
			return true
		}
	}
	return false
}
