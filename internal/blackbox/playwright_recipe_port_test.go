// Ported from tests/test_playwright_ui_flow_recipes.py: the single playwright-ui-flow
// recipe (ROB-8 merged playwright-mcp into it behind mcp = true), observed through
// recipe add, sync, the catalog declaration and the docs tables. Shares recipeFixture
// with session_context_recipe_test.go.
package blackbox

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	pwBaseID        = "playwright-ui-flow"
	pwManifestHead  = "[project]\nname = 'fixture'\n\n[agents]\nenabled = ['claude']\n\n"
	pwMigrationNote = "  ✓ migrated [recipes.playwright-mcp] to [recipes.playwright-ui-flow] (mcp = true) in ai-specs/ai-specs.toml"
	pwRemovedNote   = "  ✓ removed retired [recipes.playwright-mcp] from ai-specs/ai-specs.toml"
)

// pwServer is one entry of .mcp.json's mcpServers.
type pwServer struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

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

// pwWriteManifest replaces the project manifest with the fixture head plus body.
func pwWriteManifest(t *testing.T, f recipeFixture, body string) {
	t.Helper()
	WriteFile(t, filepath.Join(f.project, "ai-specs", "ai-specs.toml"), pwManifestHead+body)
}

// pwMCPServer reads the playwright entry of the claude .mcp.json; ok is false when
// the file or the entry is absent.
func pwMCPServer(t *testing.T, f recipeFixture) (pwServer, bool) {
	t.Helper()
	path := filepath.Join(f.project, ".mcp.json")
	if !isFile(path) {
		return pwServer{}, false
	}
	var data struct {
		MCPServers map[string]pwServer `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(ReadFile(t, path)), &data); err != nil {
		t.Fatal(err)
	}
	server, ok := data.MCPServers["playwright"]
	return server, ok
}

func TestPlaywrightRecipePortRecipeAddDeclaresOneRecipe(t *testing.T) {
	f := newRecipeFixture(t)
	r := f.recipeAdd(t, pwBaseID)
	pwWantIn(t, r.Stdout, "recipe add",
		"Recipe '"+pwBaseID+"' added to the manifest.",
		"The next sync will materialize:",
		"- skills: ui-browser-testing, playwright-cli, playwright-mcp",
		"- mcp: playwright",
		"- commands: ui-smoke")

	if _, ok := pwMCPServer(t, f); ok {
		t.Error("recipe add alone must not render the playwright MCP server")
	}
	// Only the recipe manifest is the recipe: an empty leftover directory is not git-tracked.
	if isFile(filepath.Join(catalogRecipesDir(), "playwright-mcp", "recipe.toml")) {
		t.Error("catalog/recipes/playwright-mcp/recipe.toml must be gone: the recipe is merged into playwright-ui-flow")
	}
}

func TestPlaywrightRecipePortDeclaresConfigKeysAndMCPPreset(t *testing.T) {
	raw := pwRecipe(t, pwBaseID)
	if id := pwMap(raw["recipe"])["id"]; id != pwBaseID {
		t.Errorf("recipe.id = %v, want %s", id, pwBaseID)
	}
	if got := pwIDs(pwMap(raw["capabilities"])["id"]); len(got) != 0 {
		t.Errorf("capabilities table shape unexpected: %v", got)
	}
	if got := pwIDs(pwMap(raw["provides"])["skills"]); !slices.Equal(got, []string{"playwright-cli", "playwright-mcp", "ui-browser-testing"}) {
		t.Errorf("provides.skills = %v", got)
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
	mcpField := pwMap(config["mcp"])
	if mcpField["type"] != "bool" || mcpField["default"] != false || mcpField["required"] != false {
		t.Errorf("config.mcp = %v, want type bool, default false, required false", mcpField)
	}

	mcps := pwList(pwMap(raw["provides"])["mcp"])
	if len(mcps) != 1 {
		t.Fatalf("provides.mcp has %d entries, want 1", len(mcps))
	}
	preset := pwMap(mcps[0])
	if preset["id"] != "playwright" || preset["command"] != "npx" {
		t.Errorf("mcp preset = %v, want id playwright command npx", preset)
	}
	var args []string
	for _, a := range pwList(preset["args"]) {
		s, _ := a.(string)
		args = append(args, s)
	}
	if !slices.Contains(args, "@playwright/mcp@latest") || !slices.Contains(args, "--headless") {
		t.Errorf("mcp args = %v, want @playwright/mcp@latest and --headless", args)
	}
}

func TestPlaywrightRecipePortMCPUnsetRendersNoPlaywrightServer(t *testing.T) {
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
	if server, ok := pwMCPServer(t, f); ok {
		t.Errorf("mcp unset must not render a playwright server, got %+v", server)
	}
}

func TestPlaywrightRecipePortMCPTrueRendersNPXHeadlessServer(t *testing.T) {
	f := newRecipeFixture(t)
	pwWriteManifest(t, f, "[recipes."+pwBaseID+"]\nenabled = true\n\n[recipes."+pwBaseID+".config]\nmcp = true\n")
	r := pwSyncOK(t, f)
	pwWantNotIn(t, r.Stderr, "mcp = true must not conflict with the base recipe", "recipe conflict:")

	server, ok := pwMCPServer(t, f)
	if !ok {
		t.Fatal("mcp = true must render the playwright MCP server")
	}
	if server.Command != "npx" {
		t.Errorf("command = %q, want npx", server.Command)
	}
	if !slices.Contains(server.Args, "--headless") || !slices.Contains(server.Args, "@playwright/mcp@latest") {
		t.Errorf("args = %v, want @playwright/mcp@latest and --headless", server.Args)
	}
}

func TestPlaywrightRecipePortMCPOverrideKeepsCommandAndReplacesArgs(t *testing.T) {
	f := newRecipeFixture(t)
	pwWriteManifest(t, f, "[recipes."+pwBaseID+"]\nenabled = true\n\n[recipes."+pwBaseID+".config]\nmcp = true\n\n"+
		"[mcp.playwright]\nargs = [\"-y\", \"@playwright/mcp@latest\", \"--browser\", \"chromium\"]\n")
	pwSyncOK(t, f)

	server, ok := pwMCPServer(t, f)
	if !ok {
		t.Fatal("mcp = true with a partial [mcp.playwright] must still render the server")
	}
	if server.Command != "npx" {
		t.Errorf("command = %q, want the inherited npx", server.Command)
	}
	want := []string{"-y", "@playwright/mcp@latest", "--browser", "chromium"}
	if !slices.Equal(server.Args, want) {
		t.Errorf("args = %v, want the override %v", server.Args, want)
	}
}

func TestPlaywrightRecipePortLegacyPlaywrightMCPSectionMigrates(t *testing.T) {
	f := newRecipeFixture(t)
	pwWriteManifest(t, f, "[recipes.playwright-mcp]\nenabled = true\n")
	r := pwSyncOK(t, f)
	pwWantIn(t, r.Stdout, "sync must print the migration notice", pwMigrationNote)

	manifest := ReadFile(t, filepath.Join(f.project, "ai-specs", "ai-specs.toml"))
	pwWantIn(t, manifest, "migrated manifest", "[recipes."+pwBaseID+"]", "[recipes."+pwBaseID+".config]", "mcp = true")
	pwWantNotIn(t, manifest, "migrated manifest", "[recipes.playwright-mcp]")

	server, ok := pwMCPServer(t, f)
	if !ok || server.Command != "npx" {
		t.Errorf("migrated sync must render the playwright server with command npx, got %+v (present %v)", server, ok)
	}
}

// A disabled retired section next to an existing ui-flow section is removed without
// enabling mcp, so the notice must not claim mcp = true.
func TestPlaywrightRecipePortDisabledRetiredSectionIsRemovedWithoutMCP(t *testing.T) {
	f := newRecipeFixture(t)
	pwWriteManifest(t, f, "[recipes.playwright-ui-flow]\nenabled = true\n[recipes.playwright-mcp]\nenabled = false\n")
	r := pwSyncOK(t, f)
	pwWantIn(t, r.Stdout, "sync must print the removal notice", pwRemovedNote)
	pwWantNotIn(t, r.Stdout, "removal must not claim a migration", "migrated [recipes.playwright-mcp]", "(mcp = true)")

	manifest := ReadFile(t, filepath.Join(f.project, "ai-specs", "ai-specs.toml"))
	pwWantNotIn(t, manifest, "removed manifest", "[recipes.playwright-mcp]", "mcp = true")
	if _, ok := pwMCPServer(t, f); ok {
		t.Error("a disabled retired section must not render the playwright MCP server")
	}
}

func TestPlaywrightRecipePortValidateConfigPassesWithUnsetCommands(t *testing.T) {
	f := newRecipeFixture(t)
	f.recipeAdd(t, pwBaseID)
	pwSyncOK(t, f) // unset optional commands must pass validate-config
}

func TestPlaywrightRecipePortBriefUsesUISmokeConfigPlaceholder(t *testing.T) {
	raw := pwRecipe(t, pwBaseID)
	brief := pwMap(pwMap(raw["provides"])["brief"])
	var commands []string
	for _, c := range pwList(brief["useful_commands"]) {
		if s, _ := c.(string); s != "" {
			commands = append(commands, s)
		}
	}
	pwWantIn(t, strings.Join(commands, "\n"), "useful_commands must reference the config placeholder",
		"{config.ui_smoke_command}")

	// Real {config.KEY} substitution through sync: the configured command reaches AGENTS.md.
	f := newRecipeFixture(t)
	pwWriteManifest(t, f, "[recipes."+pwBaseID+"]\nenabled = true\n\n[recipes."+pwBaseID+".config]\n"+
		"ui_smoke_command = 'npx playwright test --grep @smoke-sentinel'\n")
	pwSyncOK(t, f)
	agents := ReadFile(t, filepath.Join(f.project, "AGENTS.md"))
	pwWantIn(t, agents, "supplied ui_smoke_command must be rendered into AGENTS.md",
		"npx playwright test --grep @smoke-sentinel")
	pwWantNotIn(t, agents, "the placeholder must be substituted, not re-emitted verbatim",
		"{config.ui_smoke_command}")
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
	preset := pwMap(pwList(pwMap(pwRecipe(t, pwBaseID)["provides"])["mcp"])[0])
	blob, err := json.Marshal(preset)
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{"sk-", "password", "SECRET=", "API_KEY=abc"} {
		if strings.Contains(strings.ToLower(string(blob)), strings.ToLower(needle)) {
			t.Errorf("mcp preset carries %q: %s", needle, blob)
		}
	}
	readme := ReadFile(t, filepath.Join(catalogRecipesDir(), pwBaseID, "README.md"))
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
	skill := func(id string) string {
		return ReadFile(t, filepath.Join(catalogRecipesDir(), pwBaseID, "skills", id, "SKILL.md"))
	}
	discipline := skill("ui-browser-testing")
	cliAdapter := skill("playwright-cli")
	mcpAdapter := skill("playwright-mcp")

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
	pwWantIn(t, mcpAdapter, "playwright-mcp must name the base recipe", pwBaseID)
	pwWantIn(t, mcpAdapter, "playwright-mcp must state how the MCP is enabled", "[recipes."+pwBaseID+".config].mcp = true")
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

// TestPlaywrightRecipePortRecipesCatalogDocumentsUIFlow asserts only the merged recipe.
// docs/recipes-catalog.md is T4's; this test does not pin a playwright-mcp heading.
func TestPlaywrightRecipePortRecipesCatalogDocumentsUIFlow(t *testing.T) {
	text := catalogDoc(t)
	pwWantIn(t, catalogAtAGlance(t, text), "At a glance table", pwBaseID)
	pwWantIn(t, text, "recipes catalog", "## "+pwBaseID+"\n", "| `playwright` |")
}
