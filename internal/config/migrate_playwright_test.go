package config

// [recipes.playwright-mcp] merged into [recipes.playwright-ui-flow] with mcp = true
// (ODD rob-8 L3a). Every refusal leaves ai-specs.toml byte-identical.

import (
	"strings"
	"testing"
)

// migratePlaywright writes body to a fresh manifest, runs the migration and
// returns the manifest text afterwards.
func migratePlaywright(t *testing.T, body string) (text string, migrated, mcpSet bool, err error) {
	t.Helper()
	path := writeVCSManifest(t, body)
	migrated, mcpSet, err = MigratePlaywrightMCPRecipe(path)
	return readVCSManifest(t, path), migrated, mcpSet, err
}

func TestMigratePlaywrightMCPRecipeIsANoOpWithoutTheOldSection(t *testing.T) {
	for name, body := range map[string]string{
		"no recipes":   "[project]\nname = 'x'\n",
		"ui-flow only": "[recipes.playwright-ui-flow]\nenabled = true\n",
	} {
		t.Run(name, func(t *testing.T) {
			text, migrated, mcpSet, err := migratePlaywright(t, body)
			if err != nil || migrated || mcpSet || text != body {
				t.Fatalf("migrate = (%v, %v, %v) text changed=%v, want a no-op", migrated, mcpSet, err, text != body)
			}
		})
	}
}

// TestMigratePlaywrightMCPRecipeRenamesTheOldSectionWithMCPOn: with no ui-flow
// section the old one is renamed and mcp = true is set, enabled or not.
func TestMigratePlaywrightMCPRecipeRenamesTheOldSectionWithMCPOn(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"enabled": {
			"[recipes.playwright-mcp]\nenabled = true\n",
			"[recipes.playwright-ui-flow]\nenabled = true\n\n[recipes.playwright-ui-flow.config]\nmcp = true\n",
		},
		"enabled false": {
			"[recipes.playwright-mcp]\nenabled = false\n",
			"[recipes.playwright-ui-flow]\nenabled = false\n\n[recipes.playwright-ui-flow.config]\nmcp = true\n",
		},
		"existing config table gets mcp on top": {
			"[recipes.playwright-mcp]\nenabled = true\n[recipes.playwright-mcp.config]\nui_smoke_command = 'npx playwright test --grep @smoke'\n",
			"[recipes.playwright-ui-flow]\nenabled = true\n[recipes.playwright-ui-flow.config]\nmcp = true\nui_smoke_command = 'npx playwright test --grep @smoke'\n",
		},
		"binding renamed too": {
			"[recipes.playwright-mcp]\nenabled = true\n[[bindings]]\ncapability = 'ui-browser-testing'\nrecipe = 'playwright-mcp'\n",
			"[recipes.playwright-ui-flow]\nenabled = true\n[[bindings]]\ncapability = 'ui-browser-testing'\nrecipe = 'playwright-ui-flow'\n\n[recipes.playwright-ui-flow.config]\nmcp = true\n",
		},
		"mcp override kept verbatim": {
			"[recipes.playwright-mcp]\nenabled = true\n[mcp.playwright]\ncommand = 'npx'\nargs = ['-y', '@playwright/mcp@latest', '--browser', 'chromium']\n",
			"[recipes.playwright-ui-flow]\nenabled = true\n[mcp.playwright]\ncommand = 'npx'\nargs = ['-y', '@playwright/mcp@latest', '--browser', 'chromium']\n\n[recipes.playwright-ui-flow.config]\nmcp = true\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			text, migrated, mcpSet, err := migratePlaywright(t, tc.in)
			if err != nil || !migrated || !mcpSet {
				t.Fatalf("migrate = (%v, %v, %v), want a migration that sets mcp", migrated, mcpSet, err)
			}
			if text != tc.want {
				t.Fatalf("ai-specs.toml:\n%s\nwant:\n%s", text, tc.want)
			}
		})
	}
}

// TestMigratePlaywrightMCPRecipeMergesIntoAnExistingUIFlowSection: when ui-flow is
// already declared, the old section is dropped; an enabled old section sets
// mcp = true in the ui-flow config, a disabled one leaves mcp unset.
func TestMigratePlaywrightMCPRecipeMergesIntoAnExistingUIFlowSection(t *testing.T) {
	for name, tc := range map[string]struct {
		in, want string
		mcpSet   bool
	}{
		"enabled, ui-flow config exists": {
			"[recipes.playwright-ui-flow]\nenabled = true\n[recipes.playwright-ui-flow.config]\nui_smoke_command = 'x'\n[recipes.playwright-mcp]\nenabled = true\n",
			"[recipes.playwright-ui-flow]\nenabled = true\n[recipes.playwright-ui-flow.config]\nmcp = true\nui_smoke_command = 'x'\n",
			true,
		},
		"enabled, no ui-flow config": {
			"[recipes.playwright-ui-flow]\nenabled = true\n[recipes.playwright-mcp]\nenabled = true\n",
			"[recipes.playwright-ui-flow]\nenabled = true\n\n[recipes.playwright-ui-flow.config]\nmcp = true\n",
			true,
		},
		"disabled old section": {
			"[recipes.playwright-ui-flow]\nenabled = true\n[recipes.playwright-mcp]\nenabled = false\n",
			"[recipes.playwright-ui-flow]\nenabled = true\n",
			false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			text, migrated, mcpSet, err := migratePlaywright(t, tc.in)
			if err != nil || !migrated || mcpSet != tc.mcpSet {
				t.Fatalf("migrate = (%v, %v, %v), want a migration with mcpSet=%v", migrated, mcpSet, err, tc.mcpSet)
			}
			if text != tc.want {
				t.Fatalf("ai-specs.toml:\n%s\nwant:\n%s", text, tc.want)
			}
		})
	}
}

// TestMigratePlaywrightMCPRecipeRefusesAndLeavesTheManifestUntouched covers the
// refusals: ui-flow config already sets mcp, and a playwright-mcp value that is not a table.
func TestMigratePlaywrightMCPRecipeRefusesAndLeavesTheManifestUntouched(t *testing.T) {
	for name, tc := range map[string]struct{ body, wantErr string }{
		"ui-flow config already sets mcp": {
			"[recipes.playwright-ui-flow]\nenabled = true\n[recipes.playwright-ui-flow.config]\nmcp = false\n[recipes.playwright-mcp]\nenabled = true\n",
			"already sets mcp",
		},
		"playwright-mcp is not a table": {
			"[recipes]\nplaywright-mcp = false\n",
			"[recipes.playwright-mcp] is not a table",
		},
		"enabled playwright-mcp with ui-flow explicitly disabled": {
			"[recipes.playwright-ui-flow]\nenabled = false\n[recipes.playwright-mcp]\nenabled = true\n",
			"[recipes.playwright-mcp] is enabled but [recipes.playwright-ui-flow] sets enabled = false",
		},
	} {
		t.Run(name, func(t *testing.T) {
			text, migrated, mcpSet, err := migratePlaywright(t, tc.body)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !strings.Contains(err.Error(), "ai-specs.toml was not modified") {
				t.Fatalf("migrate = (%v, %v, %v), want an error containing %q", migrated, mcpSet, err, tc.wantErr)
			}
			if migrated || mcpSet {
				t.Fatal("a refused migration reported a rewrite")
			}
			if text != tc.body {
				t.Fatalf("ai-specs.toml changed:\n%s\nwant:\n%s", text, tc.body)
			}
		})
	}
}
