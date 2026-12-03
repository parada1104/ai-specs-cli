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
	{"trello-mcp-workflow", "trello"},
	{"vault-canonical-store", "vault-canonical"},
	{"playwright-mcp", "playwright"},
	{"jinna-mcp-recipe", "jinna"},
}

// catalogConfigKeys are the user-facing config keys the per-recipe section must document.
var catalogConfigKeys = []struct {
	recipe string
	keys   []string
}{
	{"worktree-flow", []string{"WORKTREE_GATE_PROTECTED"}},
	{"plan-build-flow", []string{"artifact_store_default"}},
	{"trello-mcp-workflow", []string{"board_id", "forbidden_tools", "card_validation_required"}},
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
	for _, c := range catalogMCPRecipes {
		t.Run(c.recipe+"/"+c.mcp, func(t *testing.T) {
			requireContains(t, catalog, "| `"+c.mcp+"` |")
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

func TestGitlabMrFlowDocsReadmeExists(t *testing.T) {
	path, _ := catalogReadme(t, "gitlab-mr-flow")
	if !isFile(path) {
		t.Errorf("gitlab-mr-flow README.md must exist: %s", path)
	}
}

func TestGitlabMrFlowDocsReadmeIsNotPlaceholder(t *testing.T) {
	_, readme := catalogReadme(t, "gitlab-mr-flow")
	catalogRequireAbsent(t, readme, "Placeholder")
}

func TestGitlabMrFlowDocsReadmeHasOverview(t *testing.T) {
	_, readme := catalogReadme(t, "gitlab-mr-flow")
	requireContains(t, readme, "GitLab")
	requireContains(t, strings.ToLower(readme), "merge request")
}

func TestGitlabMrFlowDocsReadmeHasPrerequisites(t *testing.T) {
	_, readme := catalogReadme(t, "gitlab-mr-flow")
	requireContains(t, readme, "glab")
}

func TestGitlabMrFlowDocsReadmeHasConfigTable(t *testing.T) {
	_, readme := catalogReadme(t, "gitlab-mr-flow")
	requireContains(t, readme, "base_branch")
	catalogRequireAbsent(t, readme, "| `provider`")
}

func TestGitlabMrFlowDocsReadmeDocumentsVcsPrFlowCapability(t *testing.T) {
	_, readme := catalogReadme(t, "gitlab-mr-flow")
	requireContains(t, readme, "vcs-pr-flow")
}

func TestGitlabMrFlowDocsReadmeHasSafetyNote(t *testing.T) {
	_, readme := catalogReadme(t, "gitlab-mr-flow")
	requireContains(t, readme, "Safety")
	requireContains(t, strings.ToLower(readme), "explicit")
}

func TestGitlabMrFlowDocsReadmeReferencesSiblingGitPrFlow(t *testing.T) {
	_, readme := catalogReadme(t, "gitlab-mr-flow")
	requireContains(t, readme, "git-pr-flow")
}

func TestGitlabMrFlowDocsCatalogHasSection(t *testing.T) {
	catalogRequireSection(t, catalogDoc(t), "gitlab-mr-flow")
}

func TestGitlabMrFlowDocsCatalogAtAGlanceIncludesRecipe(t *testing.T) {
	catalog := catalogDoc(t)
	requireContains(t, catalog, "gitlab-mr-flow")
	requireContains(t, catalogAtAGlance(t, catalog), "gitlab-mr-flow")
}

func TestGitlabMrFlowDocsCatalogSectionHasConfigTable(t *testing.T) {
	section := catalogSection(t, catalogDoc(t), "gitlab-mr-flow")
	requireContains(t, section, "base_branch")
	catalogRequireAbsent(t, section, "| `provider`")
}

func TestGitlabMrFlowDocsCatalogSectionLinksReadme(t *testing.T) {
	requireContains(t, catalogSection(t, catalogDoc(t), "gitlab-mr-flow"), "README.md")
}

func TestGitlabMrFlowDocsCatalogSectionMentionsNoMCP(t *testing.T) {
	requireContains(t, catalogSection(t, catalogDoc(t), "gitlab-mr-flow"), "Installs no MCP server")
}

func TestGitlabMrFlowDocsCatalogSectionCrossLinksGitPrFlow(t *testing.T) {
	requireContains(t, catalogSection(t, catalogDoc(t), "gitlab-mr-flow"), "git-pr-flow")
}

func TestGitlabMrFlowDocsCapabilitiesMentionsRecipeAsProvider(t *testing.T) {
	requireContains(t, catalogCapabilitiesDoc(t), "gitlab-mr-flow")
}

var catalogNotPHPBBCLI = regexp.MustCompile(`(?i)not PHP bb-cli`)

func TestBitbucketPrFlowDocsReadmeExists(t *testing.T) {
	if path, _ := catalogReadme(t, "bitbucket-pr-flow"); !isFile(path) {
		t.Errorf("bitbucket-pr-flow README.md must exist: %s", path)
	}
}

func TestBitbucketPrFlowDocsReadmeHasConfigTableWithoutProvider(t *testing.T) {
	_, readme := catalogReadme(t, "bitbucket-pr-flow")
	requireContains(t, readme, "base_branch")
	catalogRequireAbsent(t, readme, "| `provider`")
}

func TestBitbucketPrFlowDocsReadmePHPIdentityVersionAndAuth(t *testing.T) {
	_, readme := catalogReadme(t, "bitbucket-pr-flow")
	requireContains(t, readme, "https://bb-cli.github.io")
	requireContains(t, readme, "bb-cli")
	requireContains(t, readme, `version = "1.3.0"`)
	catalogRequireAbsent(t, readme, `version = "1.1.0"`)
	requireContains(t, readme, "bb auth show")
	requireContains(t, readme, "bb auth save")
	catalogRequireAbsent(t, readme, "paulvanderlei")
	catalogRequireAbsent(t, readme, "@pilatos")
	catalogRequireAbsent(t, readme, "bb auth login")
	catalogRequireAbsent(t, readme, "bb pr view")
}

func TestBitbucketPrFlowDocsReadmeDocumentsHostMinVersionAndIdentityGuard(t *testing.T) {
	_, readme := catalogReadme(t, "bitbucket-pr-flow")
	requireContains(t, readme, "1.4.1")
	requireContains(t, readme, "bb --version")
	requireContains(t, readme, `version = "1.3.0"`)
	if !catalogNotPHPBBCLI.MatchString(strings.ReplaceAll(readme, "`", "")) {
		t.Error("README must state the host binary is not PHP bb-cli")
	}
}

func TestBitbucketPrFlowDocsCatalogHasSection(t *testing.T) {
	catalogRequireSection(t, catalogDoc(t), "bitbucket-pr-flow")
}

func TestBitbucketPrFlowDocsCatalogSectionHasBaseBranchOnly(t *testing.T) {
	section := catalogSection(t, catalogDoc(t), "bitbucket-pr-flow")
	requireContains(t, section, "base_branch")
	catalogRequireAbsent(t, section, "| `provider`")
}

func TestBitbucketPrFlowDocsCatalogSectionPHPIdentityAndVersion(t *testing.T) {
	section := catalogSection(t, catalogDoc(t), "bitbucket-pr-flow")
	requireContains(t, section, "bb-cli")
	requireContains(t, section, "https://bb-cli.github.io")
	requireContains(t, section, `version = "1.3.0"`)
	catalogRequireAbsent(t, section, "1.1.0")
	requireContains(t, section, "brew install bb-cli")
	catalogRequireAbsent(t, section, "paulvanderlei")
	catalogRequireAbsent(t, section, "@pilatos")
}

func TestBitbucketPrFlowDocsCatalogSectionDocumentsHostMinVersion(t *testing.T) {
	section := catalogSection(t, catalogDoc(t), "bitbucket-pr-flow")
	requireContains(t, section, "1.4.1")
	requireContains(t, section, "bb --version")
	requireContains(t, section, `version = "1.3.0"`)
}

func TestBitbucketPrFlowDocsSchemaMapsBBCLIAndProviderReleaseInstaller(t *testing.T) {
	schema := ReadFile(t, filepath.Join(repoRoot, "docs", "recipe-schema.md"))
	requireContains(t, schema, "bb-cli")
	requireContains(t, schema, "`npx` remains guidance-only")
	requireContains(t, schema, "github-release")
	catalogRequireAbsent(t, schema, "`npx` / `bb` stay guidance-only")
	catalogRequireAbsent(t, schema, "paulvanderlei")
}

func TestBitbucketPrFlowDocsCapabilitiesMentionsRecipe(t *testing.T) {
	requireContains(t, catalogCapabilitiesDoc(t), "bitbucket-pr-flow")
}

func TestGitPrFlowDocsReadmeExists(t *testing.T) {
	if path, _ := catalogReadme(t, "git-pr-flow"); !isFile(path) {
		t.Errorf("git-pr-flow README.md must exist: %s", path)
	}
}

func TestGitPrFlowDocsReadmeHasConfigTableWithoutProvider(t *testing.T) {
	_, readme := catalogReadme(t, "git-pr-flow")
	requireContains(t, readme, "base_branch")
	catalogRequireAbsent(t, readme, "| `provider`")
}

func TestGitPrFlowDocsCatalogHasSection(t *testing.T) {
	catalogRequireSection(t, catalogDoc(t), "git-pr-flow")
}

func TestGitPrFlowDocsCatalogSectionHasBaseBranchOnly(t *testing.T) {
	section := catalogSection(t, catalogDoc(t), "git-pr-flow")
	requireContains(t, section, "base_branch")
	catalogRequireAbsent(t, section, "| `provider`")
}

func TestGitPrFlowDocsCapabilitiesMentionsRecipe(t *testing.T) {
	requireContains(t, catalogCapabilitiesDoc(t), "git-pr-flow")
}

func TestVcsRecipesCatalogTierAtAGlanceMarksVcsRecipesAsSpecific(t *testing.T) {
	table := catalogAtAGlance(t, catalogDoc(t))
	for _, id := range []string{"git-pr-flow", "gitlab-mr-flow", "bitbucket-pr-flow"} {
		t.Run(id, func(t *testing.T) {
			line := ""
			for _, ln := range strings.Split(table, "\n") {
				if strings.Contains(ln, id) {
					line = ln
					break
				}
			}
			if !strings.Contains(line, "Specific") {
				t.Errorf("%s must be Specific tier in catalog, row: %q", id, line)
			}
		})
	}
}
