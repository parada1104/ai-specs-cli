// Ported from tests/test_playwright_ui_flow_recipes.py: the playwright-ui-flow
// and playwright-mcp recipes observed through recipe add, sync, the catalog
// declaration and the docs tables. Shares recipeFixture with
// session_context_recipe_test.go.
package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	pwBaseID = "playwright-ui-flow"
	pwMCPID  = "playwright-mcp"
)

// pwRecipe parses a catalog recipe.toml into plain nested values.
func pwRecipe(t *testing.T, id string) map[string]any {
	t.Helper()
	tbl, err := toml.Parse([]byte(ReadFile(t, filepath.Join(catalogRecipesDir(), id, "recipe.toml"))))
	if err != nil {
		t.Fatalf("parsing %s recipe.toml: %v", id, err)
	}
	return tbl.Any()
}

func pwMap(v any) map[string]any { m, _ := v.(map[string]any); return m }

func pwList(v any) []any { l, _ := v.([]any); return l }

// pwIDs lists the "id" of every table in a list, as a set.
func pwIDs(v any) []string {
	var ids []string
	for _, e := range pwList(v) {
		id, _ := pwMap(e)["id"].(string)
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func pwWantIn(t *testing.T, text, why string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s: missing %q in:\n%s", why, want, text)
		}
	}
}

func pwWantNotIn(t *testing.T, text, why string, unwanted ...string) {
	t.Helper()
	for _, bad := range unwanted {
		if strings.Contains(text, bad) {
			t.Errorf("%s: found %q in:\n%s", why, bad, text)
		}
	}
}

func pwSyncOK(t *testing.T, f recipeFixture) Result {
	t.Helper()
	r := f.sync(t)
	if r.Code != 0 {
		t.Fatalf("sync exit %d: %s", r.Code, r.Output())
	}
	return r
}

func TestPlaywrightRecipePortBaseRecipeValidatesAndDeclaresCapability(t *testing.T) {
	f := newRecipeFixture(t)
	r := f.recipeAdd(t, pwBaseID)
	pwWantIn(t, r.Stdout, "recipe add",
		"Recipe '"+pwBaseID+"' added to the manifest.",
		"The next sync will materialize:",
		"- skills: ui-browser-testing, playwright-cli",
		"- commands: ui-smoke")

	raw := pwRecipe(t, pwBaseID)
	if id := pwMap(raw["recipe"])["id"]; id != pwBaseID {
		t.Errorf("recipe.id = %v, want %s", id, pwBaseID)
	}
	if got := pwIDs(raw["capabilities"]); !slices.Equal(got, []string{"ui-browser-testing"}) {
		t.Errorf("capabilities = %v", got)
	}
	provides := pwMap(raw["provides"])
	if got := pwIDs(provides["skills"]); !slices.Equal(got, []string{"playwright-cli", "ui-browser-testing"}) {
		t.Errorf("provides.skills = %v", got)
	}
	if got := pwIDs(provides["commands"]); !slices.Contains(got, "ui-smoke") {
		t.Errorf("provides.commands = %v, want ui-smoke", got)
	}
	config := pwMap(raw["config"])
	for _, key := range []string{"ui_test_command", "ui_smoke_command", "playwright_config"} {
		field, ok := config[key].(map[string]any)
		if !ok {
			t.Errorf("config.%s not declared", key)
			continue
		}
		if field["required"] != false {
			t.Errorf("config.%s required = %v, want false", key, field["required"])
		}
		if _, has := field["default"]; has {
			t.Errorf("config.%s must not carry an invented default", key)
		}
	}
	if _, has := provides["mcp"]; has {
		t.Error("base recipe must not ship Playwright MCP")
	}
}

func TestPlaywrightRecipePortMCPRecipeValidatesWithoutCapability(t *testing.T) {
	f := newRecipeFixture(t)
	r := f.recipeAdd(t, pwMCPID)
	pwWantIn(t, r.Stdout, "recipe add",
		"Recipe '"+pwMCPID+"' added to the manifest.",
		"- mcp: playwright")

	raw := pwRecipe(t, pwMCPID)
	if id := pwMap(raw["recipe"])["id"]; id != pwMCPID {
		t.Errorf("recipe.id = %v, want %s", id, pwMCPID)
	}
	if caps := pwList(raw["capabilities"]); len(caps) != 0 {
		t.Errorf("capabilities = %v, want none", caps)
	}
	provides := pwMap(raw["provides"])
	if got := pwIDs(provides["skills"]); !slices.Equal(got, []string{"playwright-mcp"}) {
		t.Errorf("provides.skills = %v", got)
	}
	mcps := pwList(provides["mcp"])
	if len(mcps) != 1 {
		t.Fatalf("provides.mcp has %d entries, want 1", len(mcps))
	}
	mcp := pwMap(mcps[0])
	if mcp["id"] != "playwright" || mcp["command"] != "npx" {
		t.Errorf("mcp = %v, want id playwright command npx", mcp)
	}
	hasPkg := false
	for _, a := range pwList(mcp["args"]) {
		if s, _ := a.(string); strings.Contains(s, "@playwright/mcp") {
			hasPkg = true
		}
	}
	if !hasPkg {
		t.Errorf("mcp args %v carry no @playwright/mcp", mcp["args"])
	}
}

func TestPlaywrightRecipePortHybridEnablementHasNoFatalPrimitiveConflicts(t *testing.T) {
	f := newRecipeFixture(t)
	f.recipeAdd(t, pwBaseID)
	f.recipeAdd(t, pwMCPID)
	r := pwSyncOK(t, f)
	pwWantNotIn(t, r.Stderr, "hybrid pair must not claim the same primitive", "recipe conflict:")
	pwWantNotIn(t, r.Stderr, "tag overlap between the pair would WARN on hybrid enablement",
		"tag overlap: recipes "+pwMCPID+", "+pwBaseID)

	// Tags must not overlap (design D1/D8): the declared shapes confirm it.
	baseTags := pwList(pwMap(pwRecipe(t, pwBaseID)["recipe"])["tags"])
	mcpTags := pwList(pwMap(pwRecipe(t, pwMCPID)["recipe"])["tags"])
	for _, tag := range baseTags {
		if slices.Contains(mcpTags, tag) {
			t.Errorf("tag %v overlaps between the pair", tag)
		}
	}
}

func TestPlaywrightRecipePortHybridHasSingleCapabilityProvider(t *testing.T) {
	f := newRecipeFixture(t)
	f.recipeAdd(t, pwBaseID)
	f.recipeAdd(t, pwMCPID)
	r := pwSyncOK(t, f)
	pwWantNotIn(t, r.Stderr, "ui-browser-testing must have a single provider",
		"capability ambiguity: capability.id='ui-browser-testing'")
}

func TestPlaywrightRecipePortMaterializeCLIOnlySkillsWithoutMCP(t *testing.T) {
	f := newRecipeFixture(t)
	f.recipeAdd(t, pwBaseID)
	pwSyncOK(t, f)

	for _, skill := range []string{"ui-browser-testing", "playwright-cli"} {
		if p := filepath.Join(f.cache(t), ".recipe", pwBaseID, "skills", skill, "SKILL.md"); !isFile(p) {
			t.Errorf("missing %s", p)
		}
	}
	if p := filepath.Join(f.cache(t), "commands", "ui-smoke.md"); !isFile(p) {
		t.Errorf("missing command at %s", p)
	}
	if p := filepath.Join(f.project, "ai-specs", "recipes", pwBaseID, "README.md"); exists(p) {
		t.Errorf("README must not be materialized at %s", p)
	}
	mcpJSON := filepath.Join(f.project, ".mcp.json")
	if exists(mcpJSON) && strings.Contains(ReadFile(t, mcpJSON), "playwright") {
		t.Error("claude must not get a playwright MCP entry without playwright-mcp")
	}
}

func TestPlaywrightRecipePortMaterializeHybridAddsMCPSkillAndPreset(t *testing.T) {
	f := newRecipeFixture(t)
	f.recipeAdd(t, pwBaseID)
	f.recipeAdd(t, pwMCPID)
	pwSyncOK(t, f)

	if p := filepath.Join(f.cache(t), ".recipe", pwMCPID, "skills", "playwright-mcp", "SKILL.md"); !isFile(p) {
		t.Errorf("missing mcp skill at %s", p)
	}
	mcpJSON := filepath.Join(f.project, ".mcp.json")
	if !isFile(mcpJSON) {
		t.Fatal("hybrid sync must render the MCP preset")
	}
	var data struct {
		MCPServers map[string]struct {
			Command string `json:"command"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(ReadFile(t, mcpJSON)), &data); err != nil {
		t.Fatal(err)
	}
	server, ok := data.MCPServers["playwright"]
	if !ok || server.Command != "npx" {
		t.Errorf("mcpServers.playwright = %+v (present %v), want command npx", server, ok)
	}

	// The discipline skill resolves from the base recipe only (one physical owner).
	if p := filepath.Join(f.cache(t), ".recipe", pwBaseID, "skills", "ui-browser-testing", "SKILL.md"); !isFile(p) {
		t.Errorf("missing base discipline skill %s", p)
	}
	if p := filepath.Join(f.cache(t), ".recipe", pwMCPID, "skills", "ui-browser-testing", "SKILL.md"); exists(p) {
		t.Errorf("discipline skill must not materialize from the mcp recipe: %s", p)
	}
}

func TestPlaywrightRecipePortValidateConfigPassesWithUnsetCommands(t *testing.T) {
	f := newRecipeFixture(t)
	f.recipeAdd(t, pwBaseID)
	pwSyncOK(t, f) // unset optional commands must pass validate-config
}

func TestPlaywrightRecipePortConfigAndBriefFragmentsPresent(t *testing.T) {
	raw := pwRecipe(t, pwBaseID)
	brief := pwMap(pwMap(raw["provides"])["brief"])
	rulesList := pwList(brief["workflow_rules"])
	if len(rulesList) == 0 {
		t.Fatal("brief.workflow_rules is empty")
	}
	var rules []string
	for _, r := range rulesList {
		if m, ok := r.(map[string]any); ok {
			text, _ := m["text"].(string)
			rules = append(rules, text)
		} else if s, ok := r.(string); ok {
			rules = append(rules, s)
		}
	}
	if !strings.Contains(strings.Join(rules, " "), "CLI") {
		t.Errorf("workflow_rules %v do not mention CLI", rules)
	}
	refsKey := false
	for _, c := range pwList(brief["useful_commands"]) {
		if s, _ := c.(string); strings.Contains(s, "ui_smoke_command") {
			refsKey = true
		}
	}
	if !refsKey {
		t.Error("useful_commands fragment must reference ui_smoke_command")
	}

	// Guard against a false green: exercise the real {config.KEY} substitution
	// through sync with a fresh-id copy whose useful-command uses the placeholder
	// (the catalog prose references the key by name only).
	const freshID = "pw-ui-fragcheck"
	prose := "  \"Run UI smokes via the command configured at " +
		"`[recipes.playwright-ui-flow.config].ui_smoke_command` " +
		"(or `ui_test_command` for the full suite); if unset, discover " +
		"the project's Playwright script and propose a config value.\","
	f := newRecipeFixture(t)
	pwFreshIDCopy(t, f, freshID, [][2]string{
		{`id = "` + pwBaseID + `"`, `id = "` + freshID + `"`},
		{prose, `  "Run UI smokes: ` + "`{config.ui_smoke_command}`" + `",`},
	})
	WriteFile(t, filepath.Join(f.project, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'fixture'\n\n[agents]\nenabled = ['claude']\n\n"+
			"[recipes."+freshID+"]\nenabled = true\n\n"+
			"[recipes."+freshID+".config]\n"+
			"ui_smoke_command = 'npx playwright test --grep @smoke-sentinel'\n")
	pwSyncOK(t, f)
	agents := ReadFile(t, filepath.Join(f.project, "AGENTS.md"))
	pwWantIn(t, agents, "supplied ui_smoke_command must be rendered into AGENTS.md",
		"npx playwright test --grep @smoke-sentinel")
	pwWantNotIn(t, agents, "the placeholder must be substituted, not re-emitted verbatim",
		"{config.ui_smoke_command}")
}

// pwFreshIDCopy seeds a fresh-id copy of the base recipe into the isolated
// catalog. Assets stay linked to the real recipe so the only delta is the
// replaced recipe.toml text; init.md is a real copy because the sync validator
// rejects init prompt paths that leave the recipe dir.
func pwFreshIDCopy(t *testing.T, f recipeFixture, freshID string, replacements [][2]string) {
	t.Helper()
	PopulateCatalog(t, f.home, "bootstrap", "")
	src := filepath.Join(catalogRecipesDir(), pwBaseID)
	text := ReadFile(t, filepath.Join(src, "recipe.toml"))
	for _, r := range replacements {
		if !strings.Contains(text, r[0]) {
			t.Fatalf("replacement source not found: %q", r[0])
		}
		text = strings.Replace(text, r[0], r[1], 1)
	}
	dir := filepath.Join(f.home, "catalog", "recipes", freshID)
	WriteFile(t, filepath.Join(dir, "recipe.toml"), text)
	for _, asset := range []string{"skills", "commands", "README.md"} {
		if err := os.Symlink(filepath.Join(src, asset), filepath.Join(dir, asset)); err != nil {
			t.Fatal(err)
		}
	}
	WriteFile(t, filepath.Join(dir, "init.md"), ReadFile(t, filepath.Join(src, "init.md")))
}

func TestPlaywrightRecipePortTDDFlowPlusBaseMaterializes(t *testing.T) {
	f := newRecipeFixture(t)
	f.recipeAdd(t, "tdd-flow")
	f.recipeAdd(t, pwBaseID)
	pwSyncOK(t, f)
	if p := filepath.Join(f.cache(t), ".recipe", "tdd-flow", "skills", "tdd-flow", "SKILL.md"); !isFile(p) {
		t.Errorf("tdd-flow skill must materialize alongside the base recipe: %s", p)
	}
	if p := filepath.Join(f.cache(t), ".recipe", pwBaseID, "skills", "ui-browser-testing", "SKILL.md"); !isFile(p) {
		t.Errorf("base discipline skill must materialize alongside tdd-flow: %s", p)
	}
}

func TestPlaywrightRecipePortMCPPresetHasNoLiteralSecrets(t *testing.T) {
	preset := pwMap(pwList(pwMap(pwRecipe(t, pwMCPID)["provides"])["mcp"])[0])
	blob, err := json.Marshal(preset)
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{"sk-", "password", "SECRET=", "API_KEY=abc"} {
		if strings.Contains(strings.ToLower(string(blob)), strings.ToLower(needle)) {
			t.Errorf("mcp preset carries %q: %s", needle, blob)
		}
	}
	readme := ReadFile(t, filepath.Join(catalogRecipesDir(), pwMCPID, "README.md"))
	if m := regexp.MustCompile(`(?i)(api[_-]?key|token)\s*[:=]\s*['"]?[a-z0-9]{16,}`).FindString(readme); m != "" {
		t.Errorf("README carries a secret-shaped literal: %q", m)
	}
}

var pwFrontmatterBlock = regexp.MustCompile(`(?s)^---\n(.*?)\n---\n`)

// pwFrontmatter parses the simple "key: value" frontmatter of a catalog SKILL.md.
func pwFrontmatter(t *testing.T, text string) map[string]string {
	t.Helper()
	m := pwFrontmatterBlock.FindStringSubmatch(text)
	if m == nil {
		t.Fatal("catalog skill must open with YAML frontmatter")
	}
	fields := map[string]string{}
	for _, line := range strings.Split(m[1], "\n") {
		key, value, _ := strings.Cut(line, ":")
		if key, value = strings.TrimSpace(key), strings.TrimSpace(value); key != "" && value != "" {
			fields[key] = value
		}
	}
	return fields
}

func TestPlaywrightRecipePortSkillFrontmatterAndAdapterDeferral(t *testing.T) {
	skill := func(recipe, id string) string {
		return ReadFile(t, filepath.Join(catalogRecipesDir(), recipe, "skills", id, "SKILL.md"))
	}
	discipline := skill(pwBaseID, "ui-browser-testing")
	cliAdapter := skill(pwBaseID, "playwright-cli")
	mcpAdapter := skill(pwMCPID, "playwright-mcp")

	for name, text := range map[string]string{
		"ui-browser-testing": discipline, "playwright-cli": cliAdapter, "playwright-mcp": mcpAdapter,
	} {
		fm := pwFrontmatter(t, text)
		if fm["name"] == "" {
			t.Errorf("%s: frontmatter has no name", name)
		}
		if fm["description"] == "" && fm["description_summary"] == "" {
			t.Errorf("%s: frontmatter has no description or description_summary", name)
		}
	}

	defer_ := regexp.MustCompile(`(?i)defer`)
	head := func(s string) string { return s[:min(800, len(s))] }
	for name, adapter := range map[string]string{"playwright-cli": cliAdapter, "playwright-mcp": mcpAdapter} {
		pwWantIn(t, adapter, name+" must name the discipline skill", "ui-browser-testing")
		if !defer_.MatchString(head(adapter)) {
			t.Errorf("%s must defer to the discipline skill within its first 800 bytes", name)
		}
	}
	pwWantIn(t, mcpAdapter, "playwright-mcp must name the base recipe", "playwright-ui-flow")
	pwWantIn(t, strings.ToLower(discipline), "discipline skill must bind evidence", "evidence")
	pwWantIn(t, discipline, "discipline skill must bind TDD", "tdd-flow")
}

func TestPlaywrightRecipePortCapabilitiesDocListsUIBrowserTesting(t *testing.T) {
	// The capability id and its provider must share one capability-table row.
	row := regexp.MustCompile(`(?m)^\|.*ui-browser-testing.*playwright-ui-flow.*$`)
	if !row.MatchString(catalogCapabilitiesDoc(t)) {
		t.Error("docs/capabilities.md has no table row naming ui-browser-testing and playwright-ui-flow")
	}
}

func TestPlaywrightRecipePortRecipesCatalogDocumentsBoth(t *testing.T) {
	text := catalogDoc(t)
	table := catalogAtAGlance(t, text)
	pwWantIn(t, table, "At a glance table", pwBaseID, pwMCPID)
	pwWantIn(t, text, "recipes catalog", "## "+pwBaseID+"\n", "## "+pwMCPID+"\n", "| `playwright` |")
}
