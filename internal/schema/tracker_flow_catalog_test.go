package schema

import (
	"reflect"
	"regexp"
	"testing"
)

// ROB-14 C1: the shipped catalog/recipes/tracker-flow/recipe.toml carries the
// provider contract. Loaded through the real schema, so a drift in the catalog
// fails here.

func loadTrackerFlowCatalog(t *testing.T) *Recipe {
	t.Helper()
	recipe, err := LoadRecipeToml("../../catalog/recipes/tracker-flow/recipe.toml")
	if err != nil {
		t.Fatalf("tracker-flow recipe must load: %v", err)
	}
	return recipe
}

func TestTrackerFlowCatalogIdentityAndCapabilities(t *testing.T) {
	recipe := loadTrackerFlowCatalog(t)
	if recipe.ID != "tracker-flow" {
		t.Errorf("id = %q, want tracker-flow", recipe.ID)
	}
	if !reflect.DeepEqual(recipe.Tags, []string{"tracker"}) {
		t.Errorf("tags = %v, want [tracker]", recipe.Tags)
	}
	caps := []string{}
	for _, c := range recipe.Capabilities {
		caps = append(caps, c.ID)
	}
	if !reflect.DeepEqual(caps, []string{"tracker"}) {
		t.Errorf("capabilities = %v, want exactly [tracker] (no trello-* capabilities)", caps)
	}
	if recipe.Init != nil && len(recipe.Init.NeedsMCP) != 0 {
		t.Errorf("[init] needs_mcp must be dropped (it cannot be conditional), got %v", recipe.Init.NeedsMCP)
	}
}

func TestTrackerFlowCatalogProviderContract(t *testing.T) {
	recipe := loadTrackerFlowCatalog(t)
	provider := recipe.ConfigSchema.Fields["provider"]
	if provider == nil || provider.Required || provider.Default != "trello" {
		t.Fatalf("provider must be optional with default trello, got %+v", provider)
	}
	if !reflect.DeepEqual(provider.Enum, []string{"trello", "linear", "jinna", "jira"}) {
		t.Errorf("provider enum = %v, want trello|linear|jinna|jira", provider.Enum)
	}
	cases := map[string]map[string]string{
		"board_id":    {"provider": "trello"},
		"team_key":    {"provider": "linear"},
		"project_key": {"provider": "jira"},
	}
	for key, want := range cases {
		if got := recipe.ConfigSchema.Fields[key].RequiredWhen; !reflect.DeepEqual(got, want) {
			t.Errorf("%s required_when = %v, want %v", key, got, want)
		}
		if recipe.ConfigSchema.Fields[key].Required {
			t.Errorf("%s must not be unconditionally required", key)
		}
	}
	if !recipe.FieldRequiredFor("board_id", nil) {
		t.Error("board_id must be required under the default trello provider")
	}
	if recipe.FieldRequiredFor("board_id", map[string]any{"provider": "linear"}) {
		t.Error("board_id must not be required under linear")
	}
	if !recipe.FieldRequiredFor("team_key", map[string]any{"provider": "linear"}) {
		t.Error("team_key must be required under linear")
	}
	if !recipe.FieldRequiredFor("project_key", map[string]any{"provider": "jira"}) {
		t.Error("project_key must be required under jira")
	}
	if recipe.FieldRequiredFor("project_key", map[string]any{"provider": "trello"}) {
		t.Error("project_key must not be required under trello")
	}
}

func TestTrackerFlowCatalogPresetsPerProvider(t *testing.T) {
	recipe := loadTrackerFlowCatalog(t)
	ids := func(presets []*McpPreset) []string {
		out := []string{}
		for _, p := range presets {
			out = append(out, p.ID)
		}
		return out
	}
	if got := ids(recipe.McpPresetsFor(nil)); !reflect.DeepEqual(got, []string{"trello"}) {
		t.Errorf("default provider presets = %v, want [trello]", got)
	}
	if got := ids(recipe.McpPresetsFor(map[string]any{"provider": "linear"})); !reflect.DeepEqual(got, []string{"linear"}) {
		t.Errorf("linear presets = %v, want [linear]", got)
	}
	if got := ids(recipe.McpPresetsFor(map[string]any{"provider": "jinna"})); !reflect.DeepEqual(got, []string{"jinna"}) {
		t.Errorf("jinna presets = %v, want [jinna]", got)
	}
	if got := ids(recipe.McpPresetsFor(map[string]any{"provider": "jira"})); !reflect.DeepEqual(got, []string{"jira"}) {
		t.Errorf("jira presets = %v, want [jira]", got)
	}
	if len(recipe.CliDeps) != 1 || recipe.CliDeps[0].Binary != "git" {
		t.Errorf("tracker-flow must declare git as its only cli_dep (zero npx across all providers), got %+v", recipe.CliDeps)
	}
	byID := map[string]*McpPreset{}
	for _, p := range recipe.MCP {
		byID[p.ID] = p
	}
	trello := byID["trello"]
	if trello == nil || trello.Config["type"] != "http" || trello.Config["url"] != "https://mcp.trello.com/v1" || trello.Config["timeout"] != int64(30000) {
		t.Errorf("trello preset = %+v, want http https://mcp.trello.com/v1 timeout=30000", trello)
	}
	if _, hasEnv := trello.Config["env"]; hasEnv {
		t.Errorf("trello preset must carry no env (OAuth 2.1 DCR), got %v", trello.Config["env"])
	}
	if _, hasOAuth := trello.Config["oauth"]; hasOAuth {
		t.Errorf("trello preset must carry no oauth block (DCR), got %v", trello.Config["oauth"])
	}
	linear := byID["linear"]
	if linear == nil || linear.Config["type"] != "http" || linear.Config["url"] != "https://mcp.linear.app/mcp" || linear.Config["timeout"] != int64(30000) {
		t.Errorf("linear preset = %+v, want http https://mcp.linear.app/mcp timeout=30000", linear)
	}
	if _, hasEnv := linear.Config["env"]; hasEnv {
		t.Errorf("linear preset must carry no env (OAuth 2.1 DCR), got %v", linear.Config["env"])
	}
	if _, hasOAuth := linear.Config["oauth"]; hasOAuth {
		t.Errorf("linear preset must carry no oauth block (DCR), got %v", linear.Config["oauth"])
	}
	jinna := byID["jinna"]
	if jinna == nil || jinna.Config["type"] != "http" || jinna.Config["url"] != "${OPENPROJECT_BASE_URL}/mcp" || jinna.Config["timeout"] != int64(30000) {
		t.Errorf("jinna preset = %+v, want http ${OPENPROJECT_BASE_URL}/mcp timeout=30000", jinna)
	}
	if _, hasOAuth := jinna.Config["oauth"]; !hasOAuth {
		t.Errorf("jinna preset must preserve its oauth block")
	}
	jira := byID["jira"]
	if jira == nil || jira.Config["type"] != "http" || jira.Config["url"] != "https://mcp.atlassian.com/v2/mcp" || jira.Config["timeout"] != int64(30000) {
		t.Errorf("jira preset = %+v, want http https://mcp.atlassian.com/v2/mcp timeout=30000", jira)
	}
	if _, hasEnv := jira.Config["env"]; hasEnv {
		t.Errorf("jira preset must carry no env (OAuth 2.1 DCR), got %v", jira.Config["env"])
	}
	if _, hasOAuth := jira.Config["oauth"]; hasOAuth {
		t.Errorf("jira preset must carry no oauth block (DCR), got %v", jira.Config["oauth"])
	}
}

func TestTrackerFlowCatalogBoardIDRegex(t *testing.T) {
	recipe := loadTrackerFlowCatalog(t)
	field := recipe.ConfigSchema.Fields["board_id"]
	if field == nil {
		t.Fatal("board_id field missing")
	}
	pattern, _ := field.Validation["regex"].(string)
	if pattern == "" {
		t.Fatalf("board_id validation.regex missing: %+v", field.Validation)
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		t.Fatalf("invalid board_id regex %q: %v", pattern, err)
	}
	valid := []string{
		"7WKHD7dO",
		"https://trello.com/b/7WKHD7dO",
		"https://trello.com/b/7WKHD7dO/",
		"https://trello.com/b/7WKHD7dO/my-board",
		"https://trello.com/b/7WKHD7dO?filter=open",
		"https://trello.com/b/7WKHD7dO/?menu=filter",
		"ari:cloud:trello::board/workspace/0123456789abcdef01234567/abcdef0123456789abcdef01",
	}
	for _, s := range valid {
		if !re.MatchString(s) {
			t.Errorf("board_id regex rejected valid input %q", s)
		}
	}
	invalid := []string{
		"",
		"69ec097f13e2d38ecd89a557",
		"https://trello.com/b/7WKHD7dOextra",
		"https://example.com/b/7WKHD7dO",
	}
	for _, s := range invalid {
		if re.MatchString(s) {
			t.Errorf("board_id regex accepted invalid input %q", s)
		}
	}
}
