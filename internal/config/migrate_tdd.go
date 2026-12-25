package config

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"ai-specs.dev/ai-specs/internal/toml"
)

// TDDFlowRecipeID is the retired tdd-flow recipe. Sync still moves the test_command
// an old manifest declares under it to [project] before it drops the section.
const TDDFlowRecipeID = "tdd-flow"

var (
	tddConfigHeaderRe = regexp.MustCompile(`^\s*\[\s*(?:recipes|"recipes"|'recipes')\s*\.\s*(?:tdd-flow|"tdd-flow"|'tdd-flow')\s*\.\s*(?:config|"config"|'config')\s*\]`)
	projectHeaderRe   = regexp.MustCompile(`^\s*\[\s*project\s*\]`)
	testCommandKeyRe  = regexp.MustCompile(`^\s*test_command\s*=`)
	tomlBasicEscapeRe = regexp.MustCompile(`[\x00-\x1f"\\]`)
)

// MigrateTDDFlowTestCommand moves [recipes.tdd-flow.config].test_command to
// [project].test_command (C2). It returns "migrated" when the value was moved,
// "dropped" when [project].test_command already held the same value (only the
// recipe key is removed), and "" when there is nothing to migrate. A different
// [project].test_command is refused and the manifest is left untouched. Comments
// and every other key are kept verbatim; the rewrite is parsed and compared with
// the expected tree before anything is written.
func MigrateTDDFlowTestCommand(manifestPath string) (string, error) {
	original, err := readManifestText(manifestPath)
	if err != nil {
		return "", err
	}
	manifest, err := toml.Parse([]byte(original))
	if err != nil {
		return "", err
	}
	recipes, _ := manifest.Table("recipes")
	if recipes == nil {
		return "", nil
	}
	tdd, _ := recipes.Table(TDDFlowRecipeID)
	if tdd == nil {
		return "", nil
	}
	cfg, _ := tdd.Table("config")
	if cfg == nil {
		return "", nil
	}
	raw, ok := cfg.Get("test_command")
	if !ok {
		return "", nil
	}
	command, isString := raw.(string)
	if !isString {
		return "", fmt.Errorf("[recipes.%s.config].test_command must be a string", TDDFlowRecipeID)
	}

	action := "migrated"
	project, _ := manifest.Table("project")
	if project != nil {
		if existing, ok := project.Get("test_command"); ok {
			if s, isStr := existing.(string); !isStr || s != command {
				return "", fmt.Errorf("[project].test_command already set to a different value")
			}
			action = "dropped"
		}
	}

	// Drop the recipe key; drop its header too when nothing but blanks and
	// comments remain under it.
	segments := splitSegments(original)
	for i := range segments {
		seg := &segments[i]
		if !seg.hasHeader || !tddConfigHeaderRe.MatchString(seg.header) {
			continue
		}
		var kept []string
		removed := false
		for j, line := range seg.lines {
			if j > 0 && !removed && testCommandKeyRe.MatchString(line) {
				removed = true
				continue
			}
			kept = append(kept, line)
		}
		if !hasTOMLContent(kept[1:]) {
			kept = kept[1:]
		}
		seg.lines = kept
		seg.hasHeader = len(kept) > 0 && tddConfigHeaderRe.MatchString(kept[0])
	}

	if action == "migrated" {
		value := "test_command = " + tomlBasicString(command) + "\n"
		segments = insertProjectKey(segments, value)
	}
	newContent := joinSegments(segments)

	// The parsed rewrite must equal the original tree with the two keys moved.
	parsed, err := toml.Parse([]byte(newContent))
	if err != nil {
		return "", fmt.Errorf("the rewrite would produce invalid TOML (%v)", err)
	}
	want, err := toml.Parse([]byte(original))
	if err != nil {
		return "", err
	}
	wantTree := want.Any()
	wantRecipes := wantTree["recipes"].(map[string]any)
	wantTDD := wantRecipes[TDDFlowRecipeID].(map[string]any)
	wantCfg := wantTDD["config"].(map[string]any)
	delete(wantCfg, "test_command")
	if len(wantCfg) == 0 {
		delete(wantTDD, "config")
	}
	if action == "migrated" {
		wantProject, _ := wantTree["project"].(map[string]any)
		if wantProject == nil {
			wantProject = map[string]any{}
			wantTree["project"] = wantProject
		}
		wantProject["test_command"] = command
	}
	if !reflect.DeepEqual(parsed.Any(), wantTree) {
		return "", fmt.Errorf("the rewrite would change other keys of the manifest")
	}
	if err := atomicWrite(manifestPath, newContent); err != nil {
		return "", err
	}
	return action, nil
}

// insertProjectKey adds one key line at the end of the [project] table, creating the
// table when the manifest has none.
func insertProjectKey(segments []segment, line string) []segment {
	for i := range segments {
		seg := &segments[i]
		if !seg.hasHeader || !projectHeaderRe.MatchString(seg.header) {
			continue
		}
		at := 0
		for j, line := range seg.lines {
			if j > 0 && hasTOMLContent([]string{line}) {
				at = j + 1
			}
		}
		if at == 0 {
			at = 1
		}
		if !strings.HasSuffix(seg.lines[at-1], "\n") {
			seg.lines[at-1] += "\n"
		}
		seg.lines = append(seg.lines[:at:at], append([]string{line}, seg.lines[at:]...)...)
		return segments
	}
	text := joinSegments(segments)
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if !strings.HasSuffix(text, "\n\n") {
		text += "\n"
	}
	return splitSegments(text + "[project]\n" + line)
}

// hasTOMLContent reports whether any line is more than a blank or a comment.
func hasTOMLContent(lines []string) bool {
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if t != "" && !strings.HasPrefix(t, "#") {
			return true
		}
	}
	return false
}

// tomlBasicString renders s as a TOML basic string.
func tomlBasicString(s string) string {
	escaped := tomlBasicEscapeRe.ReplaceAllStringFunc(s, func(c string) string {
		switch c {
		case "\"":
			return `\"`
		case "\\":
			return `\\`
		case "\n":
			return `\n`
		case "\t":
			return `\t`
		case "\r":
			return `\r`
		}
		return fmt.Sprintf(`\u%04X`, c[0])
	})
	return "\"" + escaped + "\""
}
