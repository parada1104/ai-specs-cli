// Ported from tests/test_trello_consolidation.py: the PM contract folded into
// the trello-mcp-workflow recipe, observed as catalog files and through sync.
package blackbox

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func trelloRecipeDir() string {
	return filepath.Join(repoRoot, "catalog", "recipes", "trello-mcp-workflow")
}

func TestTrelloConsolidationCardFeatureHasNoExternalSkillPath(t *testing.T) {
	text := ReadFile(t, filepath.Join(trelloRecipeDir(), "templates", "card-feature.md"))
	if strings.Contains(text, "ai-specs/skills/trello-pm-workflow") {
		t.Errorf("card-feature.md references the external dogfood skill path")
	}
}

func TestTrelloConsolidationBundledSkillCarriesPMContract(t *testing.T) {
	text := ReadFile(t, filepath.Join(trelloRecipeDir(), "skills", "trello-mcp-workflow", "SKILL.md"))
	markers := []string{"Card Contract", "Acceptance Criteria",
		"feature", "bug", "spike", "epic", "handoff", "decision"}
	for _, marker := range markers {
		if !strings.Contains(text, marker) {
			t.Errorf("bundled SKILL.md is missing %q", marker)
		}
	}
}

func TestTrelloConsolidationNoRecipeTemplateReferencesDogfoodSkillPath(t *testing.T) {
	offenders := []string{}
	catalogRecipes := filepath.Join(repoRoot, "catalog", "recipes")
	err := filepath.WalkDir(catalogRecipes, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".md" || filepath.Base(filepath.Dir(path)) != "templates" {
			return nil
		}
		if strings.Contains(ReadFile(t, path), "ai-specs/skills/") {
			rel, relErr := filepath.Rel(repoRoot, path)
			if relErr != nil {
				return relErr
			}
			offenders = append(offenders, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", catalogRecipes, err)
	}
	if len(offenders) != 0 {
		t.Errorf("templates with dangling skill paths: %v", offenders)
	}
}

var recipeVersionLine = regexp.MustCompile(`(?m)^version\s*=\s*"([^"]*)"\s*$`)

// trelloRecipeVersion reads [recipe].version: the first version line before the next table.
func trelloRecipeVersion(t *testing.T) string {
	t.Helper()
	text := ReadFile(t, filepath.Join(trelloRecipeDir(), "recipe.toml"))
	_, afterHeader, found := strings.Cut(text, "[recipe]\n")
	if !found {
		t.Fatalf("recipe.toml has no [recipe] table")
	}
	section, _, _ := strings.Cut(afterHeader, "\n[")
	match := recipeVersionLine.FindStringSubmatch(section)
	if match == nil {
		t.Fatalf("recipe.toml [recipe] has no version")
	}
	return match[1]
}

func TestTrelloConsolidationCardDecisionTemplateMaterializes(t *testing.T) {
	base := TempDir(t)
	root := filepath.Join(base, "project")
	mustMkdir(t, filepath.Join(root, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(root, "ai-specs", "commands"))
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'fixture'\n\n"+
			"[agents]\nenabled = ['claude']\n\n"+
			"[recipes.trello-mcp-workflow]\nenabled = true\nversion = \""+trelloRecipeVersion(t)+"\"\n"+
			"[recipes.trello-mcp-workflow.config]\n"+
			"board_id = '69ec097f13e2d38ecd89a557'\n")
	home := isolatedHomeIn(t, base, true)

	result := RunWith(t, root, Options{Home: home}, "sync")
	if result.Code != 0 {
		t.Fatalf("sync exit %d: %s", result.Code, result.Output())
	}
	dest := filepath.Join(root, "ai-specs", "recipes", "trello-mcp-workflow",
		"overrides", "templates", "card-decision.md")
	if info, err := os.Stat(dest); err != nil || !info.Mode().IsRegular() {
		t.Errorf("card-decision template should materialize at %s (err=%v)", dest, err)
	}
}
