package config

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	playwrightRetiredID = "playwright-mcp"
	playwrightUIFlowID  = "playwright-ui-flow"
)

// MigratePlaywrightMCPRecipe rewrites the retired [recipes.playwright-mcp] section
// (ODD rob-8 L3a), modelled on MigrateVCSRecipe. Without a [recipes.playwright-ui-flow]
// section the old one is renamed and gets mcp = true. With one, the old section is
// dropped and, only when it was enabled, mcp = true is set in the ui-flow config.
// Bindings that name the old id are renamed; [mcp.playwright] is never touched.
// It returns whether the manifest was rewritten and whether that rewrite set
// mcp = true; a refused rewrite leaves the file byte-identical and returns an error.
func MigratePlaywrightMCPRecipe(manifestPath string) (migrated, mcpSet bool, err error) {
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
	if _, ok := recipes.Get(playwrightRetiredID); !ok {
		return false, false, nil
	}
	oldTable, ok := recipes.Table(playwrightRetiredID)
	if !ok || oldTable == nil {
		value, _ := recipes.Get(playwrightRetiredID)
		return false, false, fmt.Errorf("[recipes.%s] is not a table (found %T); fix or remove it by hand. ai-specs.toml was not modified.", playwrightRetiredID, value)
	}
	_, hasUI := recipes.Get(playwrightUIFlowID)
	var uiTable *toml.Table
	if hasUI {
		uiTable, ok = recipes.Table(playwrightUIFlowID)
		if !ok || uiTable == nil {
			value, _ := recipes.Get(playwrightUIFlowID)
			return false, false, fmt.Errorf("[recipes.%s] is not a table (found %T); fix or remove it by hand. ai-specs.toml was not modified.", playwrightUIFlowID, value)
		}
		if cfg, ok := uiTable.Table("config"); ok && cfg != nil {
			if _, ok := cfg.Get("mcp"); ok {
				return false, false, fmt.Errorf("[recipes.%s.config] already sets mcp; remove that key or the [recipes.%s] section by hand. ai-specs.toml was not modified.", playwrightUIFlowID, playwrightRetiredID)
			}
		}
	}
	enabled, _ := oldTable.Bool("enabled")
	if hasUI && enabled {
		// Merging would drop the active recipe and park mcp = true in a disabled one.
		if uiEnabled, ok := uiTable.Bool("enabled"); ok && !uiEnabled {
			return false, false, fmt.Errorf("[recipes.%s] is enabled but [recipes.%s] sets enabled = false; enable %s or remove [recipes.%s] by hand. ai-specs.toml was not modified.", playwrightRetiredID, playwrightUIFlowID, playwrightUIFlowID, playwrightRetiredID)
		}
	}
	setMCP := !hasUI || enabled

	headerRe := regexp.MustCompile(`^(\s*\[\s*recipes\s*\.\s*)` + playwrightRetiredID + `(\s*[.\]])`)
	configRe := regexp.MustCompile(`^\s*\[\s*recipes\s*\.\s*` + playwrightUIFlowID + `\s*\.\s*config\s*\]`)
	bindingRe := regexp.MustCompile(`^(\s*recipe\s*=\s*["'])` + playwrightRetiredID + `(["'])`)
	bindingsHeaderRe := regexp.MustCompile(`^\s*\[\[\s*bindings\s*\]\]`)

	var sb strings.Builder
	hasConfig := false
	for _, seg := range splitSegments(original) {
		if seg.hasHeader && hasUI && headerRe.MatchString(seg.header) {
			continue // the ui-flow section already exists: drop the retired one
		}
		inBindings := seg.hasHeader && bindingsHeaderRe.MatchString(seg.header)
		for i, line := range seg.lines {
			if i == 0 && seg.hasHeader {
				line = headerRe.ReplaceAllString(line, "${1}"+playwrightUIFlowID+"${2}")
				sb.WriteString(line)
				if setMCP && configRe.MatchString(line) {
					hasConfig = true
					if !strings.HasSuffix(line, "\n") {
						sb.WriteString("\n")
					}
					sb.WriteString("mcp = true\n")
				}
				continue
			}
			if inBindings {
				line = bindingRe.ReplaceAllString(line, "${1}"+playwrightUIFlowID+"${2}")
			}
			sb.WriteString(line)
		}
	}
	if setMCP && !hasConfig {
		text := sb.String()
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		sb.Reset()
		sb.WriteString(text + "\n[recipes." + playwrightUIFlowID + ".config]\nmcp = true\n")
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
	if _, stillOld := newRecipes.Get(playwrightRetiredID); stillOld {
		return false, false, fmt.Errorf("the rewrite still declares [recipes.%s]. ai-specs.toml was not modified.", playwrightRetiredID)
	}
	wantBindings := renameBindingRecipe(manifest.Any()["bindings"], playwrightRetiredID, playwrightUIFlowID)
	if !reflect.DeepEqual(parsed.Any()["bindings"], wantBindings) {
		return false, false, fmt.Errorf("the rewrite would leave [[bindings]] naming %s or change another binding; fix the bindings by hand. ai-specs.toml was not modified.", playwrightRetiredID)
	}
	want := oldTable.Any()
	if hasUI {
		want = uiTable.Any()
	}
	if setMCP {
		cfg, ok := want["config"].(map[string]any)
		if !ok {
			cfg = map[string]any{}
		}
		cfg["mcp"] = true
		want["config"] = cfg
	}
	got, ok := newRecipes.Table(playwrightUIFlowID)
	if !ok || got == nil || !reflect.DeepEqual(got.Any(), want) {
		return false, false, fmt.Errorf("the rewrite would change [recipes.%s] beyond the mcp key. ai-specs.toml was not modified.", playwrightUIFlowID)
	}
	if err := atomicWrite(manifestPath, newContent); err != nil {
		return false, false, err
	}
	return true, setMCP, nil
}
