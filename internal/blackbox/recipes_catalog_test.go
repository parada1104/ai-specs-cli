// Ported from tests/test_recipes_catalog.py: docs/recipes-catalog.md and the
// VCS recipe docs guarded against drift from the catalog recipe.toml manifests.
package blackbox

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// catalogMCPRecipes maps recipe ids with bundled MCP presets to their MCP id.
var catalogMCPRecipes = []struct{ recipe, mcp string }{
	{"tracker-flow", "trello"},
	{"tracker-flow", "linear"},
	{"tracker-flow", "jinna"},
	{"tracker-flow", "jira"},
	{"vault-canonical-store", "vault-canonical"},
	{"playwright-ui-flow", "playwright"}, // the preset renders only when config mcp = true (ROB-8)
}

// catalogConfigKeys are the user-facing config keys the per-recipe section must document.
var catalogConfigKeys = []struct {
	recipe string
	keys   []string
}{
	{"worktree-flow", []string{"WORKTREE_GATE_PROTECTED"}},
	{"plan-build-flow", []string{"artifact_store_default"}},
	{"tracker-flow", []string{"board_id", "forbidden_tools", "card_validation_required"}},
	{"playwright-ui-flow", []string{"mcp", "playwright_config"}},
}

func catalogRecipesDir() string { return filepath.Join(repoRoot, "catalog", "recipes") }

func catalogDoc(t *testing.T) string {
	t.Helper()
	return ReadFile(t, filepath.Join(repoRoot, "docs", "recipes-catalog.md"))
}

func catalogCapabilitiesDoc(t *testing.T) string {
	t.Helper()
	return ReadFile(t, filepath.Join(repoRoot, "docs", "capabilities.md"))
}

// catalogReadme returns a recipe README, or "" when the file is missing.
func catalogReadme(t *testing.T, recipe string) (path, text string) {
	t.Helper()
	path = filepath.Join(catalogRecipesDir(), recipe, "README.md")
	if isFile(path) {
		text = ReadFile(t, path)
	}
	return path, text
}

// catalogSection returns the body of the "## <id>" section: the text after the
// first "## <id>\n" up to the next "\n## " or the end of the document.
func catalogSection(t *testing.T, catalog, id string) string {
	t.Helper()
	_, rest, ok := strings.Cut(catalog, "## "+id+"\n")
	if !ok {
		t.Fatalf("missing ## %s section", id)
	}
	body, _, _ := strings.Cut(rest, "\n## ")
	return body
}

// catalogAtAGlance returns the "At a glance" block, up to the next "\n---\n".
func catalogAtAGlance(t *testing.T, catalog string) string {
	t.Helper()
	start := strings.Index(catalog, "## At a glance")
	if start <= 0 {
		t.Fatal("At a glance section must exist")
	}
	if end := strings.Index(catalog[start:], "\n---\n"); end > 0 {
		return catalog[start : start+end]
	}
	return catalog[start:]
}

func catalogRequireAbsent(t *testing.T, text, unwanted string) {
	t.Helper()
	if strings.Contains(text, unwanted) {
		t.Errorf("text must not contain %q:\n%s", unwanted, text)
	}
}

func catalogRequireSection(t *testing.T, catalog, id string) {
	t.Helper()
	if !strings.Contains(catalog, "## "+id+"\n") {
		t.Errorf("recipes-catalog.md must have a ## %s section", id)
	}
}

func TestRecipesCatalogShippedCatalogHasNoInternalTestRecipes(t *testing.T) {
	entries, err := os.ReadDir(catalogRecipesDir())
	if err != nil {
		t.Fatal(err)
	}
	var leaked []string
	for _, e := range entries {
		info, err := os.Stat(filepath.Join(catalogRecipesDir(), e.Name()))
		if err == nil && info.IsDir() && strings.HasPrefix(e.Name(), "test-") {
			leaked = append(leaked, e.Name())
		}
	}
	if len(leaked) > 0 {
		t.Errorf("internal fixtures must not ship in catalog: %v", leaked)
	}
}

func TestRecipesCatalogAtAGlanceTableHasInstallsMCPColumn(t *testing.T) {
	requireContains(t, catalogDoc(t), "| Installs MCP |")
}

func TestRecipesCatalogMCPRecipesDocumentedInCatalog(t *testing.T) {
	catalog := catalogDoc(t)
	// Ensure `jinna` and `jira` appear in the MCP column table assertion in docs/recipes-catalog.md.
	for _, c := range catalogMCPRecipes {
		t.Run(c.recipe+"/"+c.mcp, func(t *testing.T) {
			requireContains(t, catalog, "`"+c.mcp+"`")
			text := ReadFile(t, filepath.Join(catalogRecipesDir(), c.recipe, "recipe.toml"))
			var ids []string
			for _, m := range baselineMCPID.FindAllStringSubmatch(text, -1) {
				ids = append(ids, m[1])
			}
			for _, id := range ids {
				if id == c.mcp {
					return
				}
			}
			t.Errorf("%s provides mcp ids %v, want %s", c.recipe, ids, c.mcp)
		})
	}
}

func TestRecipesCatalogDocumentedConfigKeysExistInRecipeTOML(t *testing.T) {
	catalog := catalogDoc(t)
	for _, c := range catalogConfigKeys {
		text := ReadFile(t, filepath.Join(catalogRecipesDir(), c.recipe, "recipe.toml"))
		section := catalogSection(t, catalog, c.recipe)
		for _, key := range c.keys {
			t.Run(c.recipe+"/"+key, func(t *testing.T) {
				requireContains(t, text, key)
				requireContains(t, section, key)
			})
		}
	}
}

func TestRecipesCatalogWorktreeGateRuntimeHookDocumented(t *testing.T) {
	section := catalogSection(t, catalogDoc(t), "worktree-flow")
	requireContains(t, section, "worktree-gate")
	requireContains(t, section, "runtime-hooks.md")
}

func TestRecipesCatalogVaultRecipeNoLongerClaimsMCPIsExternalOnly(t *testing.T) {
	section := catalogSection(t, catalogDoc(t), "vault-canonical-store")
	catalogRequireAbsent(t, section, "does **not** declare the MCP server")
	requireContains(t, section, "vault-canonical")
}

// --- vcs-flow (ROB-6): one recipe replaces git-pr-flow, gitlab-mr-flow and
// bitbucket-pr-flow. The docs must describe the unified recipe and must not
// reintroduce the retired ids as catalog sections.

// vcsFlowRetiredIDs are the recipe ids removed by the unification.
var vcsFlowRetiredIDs = []string{"git-pr-flow", "gitlab-mr-flow", "bitbucket-pr-flow"}

func TestVcsFlowDocsReadmeExists(t *testing.T) {
	path, _ := catalogReadme(t, "vcs-flow")
	if !isFile(path) {
		t.Errorf("vcs-flow README.md must exist: %s", path)
	}
}

func TestVcsFlowDocsReadmeIsNotPlaceholder(t *testing.T) {
	_, readme := catalogReadme(t, "vcs-flow")
	catalogRequireAbsent(t, readme, "Placeholder")
}

func TestVcsFlowDocsReadmeHasOverviewForEveryProvider(t *testing.T) {
	_, readme := catalogReadme(t, "vcs-flow")
	requireContains(t, readme, "GitHub")
	requireContains(t, readme, "GitLab")
	requireContains(t, readme, "Bitbucket")
	requireContains(t, strings.ToLower(readme), "merge request")
}

func TestVcsFlowDocsReadmeHasProviderAndSharedConfigTable(t *testing.T) {
	_, readme := catalogReadme(t, "vcs-flow")
	requireContains(t, readme, "| `provider`")
	requireContains(t, readme, "| `base_branch`")
	requireContains(t, readme, "| `expected_owner`")
	requireContains(t, readme, "| `auto_switch_account`")
}

func TestVcsFlowDocsReadmeNamesEachProviderTransport(t *testing.T) {
	_, readme := catalogReadme(t, "vcs-flow")
	requireContains(t, readme, "`gh`")
	requireContains(t, readme, "`glab`")
	requireContains(t, readme, "`jq`")
	requireContains(t, readme, "https://mcp.atlassian.com/v2/mcp")
	catalogRequireAbsent(t, readme, "@pilatos/bitbucket-cli")
}

func TestVcsFlowDocsReadmeDocumentsVcsPrFlowCapability(t *testing.T) {
	_, readme := catalogReadme(t, "vcs-flow")
	requireContains(t, readme, "vcs-pr-flow")
}

func TestVcsFlowDocsReadmeHasSafetyNote(t *testing.T) {
	_, readme := catalogReadme(t, "vcs-flow")
	requireContains(t, readme, "Safety")
	requireContains(t, strings.ToLower(readme), "explicit")
}

func TestVcsFlowDocsReadmeCarriesNoPhpBbCli(t *testing.T) {
	_, readme := catalogReadme(t, "vcs-flow")
	catalogRequireAbsent(t, readme, "PHP")
	catalogRequireAbsent(t, readme, "bb auth show")
	catalogRequireAbsent(t, readme, "brew install bb-cli")
}

func TestVcsFlowDocsReadmeDocumentsMigrationOfRetiredIds(t *testing.T) {
	_, readme := catalogReadme(t, "vcs-flow")
	for _, id := range vcsFlowRetiredIDs {
		requireContains(t, readme, id)
	}
	requireContains(t, readme, "provider")
}

func TestVcsFlowDocsCatalogHasSection(t *testing.T) {
	catalogRequireSection(t, catalogDoc(t), "vcs-flow")
}

func TestVcsFlowDocsCatalogRetiredIDsHaveNoSection(t *testing.T) {
	catalog := catalogDoc(t)
	for _, id := range vcsFlowRetiredIDs {
		if strings.Contains(catalog, "\n## "+id+"\n") {
			t.Errorf("retired recipe %s must not have its own catalog section", id)
		}
	}
}

func TestVcsFlowDocsCatalogAtAGlanceIncludesRecipe(t *testing.T) {
	catalog := catalogDoc(t)
	requireContains(t, catalog, "vcs-flow")
	requireContains(t, catalogAtAGlance(t, catalog), "vcs-flow")
}

func TestVcsFlowDocsCatalogSectionHasProviderConfig(t *testing.T) {
	section := catalogSection(t, catalogDoc(t), "vcs-flow")
	requireContains(t, section, "`provider`")
	requireContains(t, section, "base_branch")
	requireContains(t, section, "https://mcp.atlassian.com/v2/mcp")
	catalogRequireAbsent(t, section, "PHP bb-cli")
	catalogRequireAbsent(t, section, "@pilatos/bitbucket-cli")
}

func TestVcsFlowDocsCatalogSectionLinksReadmeAndMentionsBitbucketMCP(t *testing.T) {
	section := catalogSection(t, catalogDoc(t), "vcs-flow")
	requireContains(t, section, "README.md")
	requireContains(t, section, "https://mcp.atlassian.com/v2/mcp")
	catalogRequireAbsent(t, section, "Installs no MCP server")
}

func TestVcsFlowDocsCapabilitiesMentionsRecipe(t *testing.T) {
	requireContains(t, catalogCapabilitiesDoc(t), "vcs-flow")
}

func TestVcsFlowDocsSchemaDocumentsWhenConfig(t *testing.T) {
	schema := ReadFile(t, filepath.Join(repoRoot, "docs", "recipe-schema.md"))
	requireContains(t, schema, "when_config")
	catalogRequireAbsent(t, schema, "PHP `bb-cli`")
}

func TestVcsFlowDocsTierAtAGlanceMarksVcsFlowAsSpecific(t *testing.T) {
	table := catalogAtAGlance(t, catalogDoc(t))
	line := ""
	for _, ln := range strings.Split(table, "\n") {
		if strings.Contains(ln, "vcs-flow") {
			line = ln
			break
		}
	}
	if !strings.Contains(line, "Specific") {
		t.Errorf("vcs-flow must be Specific tier in catalog, row: %q", line)
	}
}

var catalogBBPHP = regexp.MustCompile(`(?i)PHP bb-cli`)

// The capability doc may name the bound host, but must not claim PHP bb-cli.
func TestVcsFlowDocsCapabilitiesCarryNoPhpBbCli(t *testing.T) {
	if m := catalogBBPHP.FindString(catalogCapabilitiesDoc(t)); m != "" {
		t.Errorf("capabilities.md must not reference %q", m)
	}
}
