package schema

import "testing"

func TestEnvOptionalPredicate(t *testing.T) {
	declared := []any{"OPT_A", " OPT_B "}
	for variable, want := range map[string]bool{"OPT_A": true, "OPT_B": true, "REQ": false} {
		if got := EnvOptional(declared, variable); got != want {
			t.Errorf("EnvOptional(%v, %q) = %v, want %v", declared, variable, got, want)
		}
	}
	if EnvOptional(nil, "OPT_A") {
		t.Error("an absent env_optional must leave every variable required")
	}
}

func TestEnvOptionalValidation(t *testing.T) {
	const mcp = "[[provides.mcp]]\nid = \"m\"\nenv = { A = \"$A\" }\n"
	recipe, err := validateRecipeSrc(t, mcp+"env_optional = [\"A\"]\n")
	if err != nil {
		t.Fatal(err)
	}
	if !EnvOptional(recipe.MCP[0].Config["env_optional"], "A") {
		t.Error("a declared env_optional must reach the preset config")
	}
	for body, want := range map[string]string{
		mcp + "env_optional = \"A\"\n":      "[provides].mcp[0].env_optional: expected list, got str",
		mcp + "env_optional = [\"A\", 5]\n": "[provides].mcp[0].env_optional[1]: expected non-empty string, got int",
		mcp + "env_optional = [\" \"]\n":    "[provides].mcp[0].env_optional[0]: expected non-empty string, got str",
	} {
		if _, err := validateRecipeSrc(t, body); err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	}
}

// The shipped OpenProject preset (inside tracker-flow) requires the instance base
// URL and the OAuth client ID. The secret is optional: only a confidential OAuth
// application has to send it.
func TestJinnaRecipeOnlyTheClientSecretIsOptional(t *testing.T) {
	recipe, err := LoadRecipeToml("../../catalog/recipes/tracker-flow/recipe.toml")
	if err != nil {
		t.Fatal(err)
	}
	var cfg any
	found := false
	for _, p := range recipe.MCP {
		if p.ID == "jinna" {
			cfg = p.Config["env_optional"]
			found = true
			break
		}
	}
	if !found {
		t.Fatal("tracker-flow must declare the jinna MCP preset")
	}
	for variable, want := range map[string]bool{"OPENPROJECT_OAUTH_CLIENT_ID": false, "OPENPROJECT_OAUTH_CLIENT_SECRET": true, "OPENPROJECT_BASE_URL": false, "OPENPROJECT_AUTH": false} {
		if got := EnvOptional(cfg, variable); got != want {
			t.Errorf("EnvOptional(%q) = %v, want %v", variable, got, want)
		}
	}
}
