package doctor

// ROB-8 L3b: recipeMcpCount counts the playwright-ui-flow preset only when its
// [recipes.playwright-ui-flow.config].mcp is true, mirroring sync's rule.

import "testing"

const playwrightUIFlowPreset = "\n[[provides.mcp]]\nid = \"playwright\"\ncommand = \"npx\"\n"

func TestCheckEnabledAgentsPlaywrightPresetCountsOnlyWithMCPOn(t *testing.T) {
	const enabled = "[agents]\nenabled = [\"claude\"]\n[recipes.playwright-ui-flow]\nenabled = true\n"
	cases := map[string]struct {
		manifest string
		wantWarn bool
	}{
		"mcp unset": {enabled, true},
		"mcp false": {enabled + "[recipes.playwright-ui-flow.config]\nmcp = false\n", true},
		"mcp true":  {enabled + "[recipes.playwright-ui-flow.config]\nmcp = true\n", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root, home := t.TempDir(), t.TempDir()
			writeManifest(t, root, tc.manifest)
			writeCatalogRecipe(t, home, "playwright-ui-flow", catalogRecipe("playwright-ui-flow", "\n"+playwrightUIFlowPreset))
			d := New(root, home)
			d.checkEnabledAgents()
			warned := false
			for _, c := range d.Checks {
				if c.Name == "mcp" {
					warned = true
				}
			}
			if warned != tc.wantWarn {
				t.Fatalf("mcp WARN = %v, want %v; checks = %+v", warned, tc.wantWarn, d.Checks)
			}
		})
	}
}
