package sync

// T2 (S3, S5): the playwright-ui-flow brief fragments interpolate the effective
// configured commands (with --config, and -- for npm run), and its
// mcp_descriptions fragment renders only when mcp = true and the managed
// mcp-gateway does not run in a container.

import "testing"

const (
	pwUsefulTemplate = "UI smoke: {config.ui_smoke_command}; full UI suite: {config.ui_test_command}."
	pwMCPDescription = "Interactive browser automation for UI exploration, debugging, and locator discovery."
)

// pwResolved builds the resolved-config shape the renderer consumes for
// playwright-ui-flow, optionally with an enabled mcp-gateway entry.
func pwResolved(cfg, gateway map[string]any) map[string]any {
	rcfg := map[string]any{
		"brief_fragments": map[string]any{
			"useful_commands": []any{map[string]any{"text": pwUsefulTemplate}},
			"mcp_descriptions": []any{
				map[string]any{"key": "playwright", "text": pwMCPDescription},
			},
		},
	}
	for k, v := range cfg {
		rcfg[k] = v
	}
	recipes := map[string]any{playwrightRecipeID: rcfg}
	enabled := []any{playwrightRecipeID}
	if gateway != nil {
		recipes["mcp-gateway"] = gateway
		enabled = append(enabled, "mcp-gateway")
	}
	return map[string]any{"recipes": recipes, "enabled": enabled, "bindings": map[string]any{}}
}

// pwUsefulLine renders the playwright useful_commands fragment text.
func pwUsefulLine(t *testing.T, resolved map[string]any) string {
	t.Helper()
	frags := collectRecipeBriefFragments(resolved, "useful_commands", nil)
	if len(frags) != 1 {
		t.Fatalf("useful_commands fragments = %d, want 1", len(frags))
	}
	return frags[0].text
}

func TestPlaywrightBriefUsefulCommandsRendering(t *testing.T) {
	cases := []struct {
		name string
		cfg  map[string]any
		want string
	}{
		{
			name: "npx without playwright_config",
			cfg: map[string]any{
				"ui_smoke_command": "npx playwright test --grep @smoke",
				"ui_test_command":  "npx playwright test",
			},
			want: "UI smoke: `npx playwright test --grep @smoke`; full UI suite: `npx playwright test`.",
		},
		{
			name: "npm run gets -- before --config",
			cfg: map[string]any{
				"ui_smoke_command":  "npm run e2e",
				"ui_test_command":   "npm run e2e",
				"playwright_config": "e2e/pw.config.ts",
			},
			want: "UI smoke: `npm run e2e -- --config e2e/pw.config.ts`; full UI suite: `npm run e2e -- --config e2e/pw.config.ts`.",
		},
		{
			name: "npm run with grep appends --config after the args",
			cfg: map[string]any{
				"ui_smoke_command":  "npm run e2e -- --grep @smoke",
				"ui_test_command":   "npm run e2e",
				"playwright_config": "e2e/pw.config.ts",
			},
			want: "UI smoke: `npm run e2e -- --grep @smoke --config e2e/pw.config.ts`; full UI suite: `npm run e2e -- --config e2e/pw.config.ts`.",
		},
		{
			name: "npx playwright test takes --config without --",
			cfg: map[string]any{
				"ui_smoke_command":  "npx playwright test --grep @smoke",
				"ui_test_command":   "npx playwright test",
				"playwright_config": "e2e/pw.config.ts",
			},
			want: "UI smoke: `npx playwright test --grep @smoke --config e2e/pw.config.ts`; full UI suite: `npx playwright test --config e2e/pw.config.ts`.",
		},
		{
			name: "command already carrying --config is unchanged",
			cfg: map[string]any{
				"ui_smoke_command":  "npx playwright test --config e2e/other.config.ts",
				"ui_test_command":   "npm run e2e -- --config e2e/other.config.ts",
				"playwright_config": "e2e/pw.config.ts",
			},
			want: "UI smoke: `npx playwright test --config e2e/other.config.ts`; full UI suite: `npm run e2e -- --config e2e/other.config.ts`.",
		},
		{
			name: "npm run quotes a playwright_config with spaces as one argument",
			cfg: map[string]any{
				"ui_smoke_command":  "npm run e2e",
				"ui_test_command":   "npm run-script e2e -- --grep @full",
				"playwright_config": "UI tests/pw.ts",
			},
			want: "UI smoke: `npm run e2e -- --config 'UI tests/pw.ts'`; full UI suite: `npm run-script e2e -- --grep @full --config 'UI tests/pw.ts'`.",
		},
		{
			name: "npx quotes a playwright_config with spaces and quotes as one argument",
			cfg: map[string]any{
				"ui_smoke_command":  "npx playwright test --grep @smoke",
				"ui_test_command":   "npx playwright test",
				"playwright_config": "UI tests/bob's pw.ts",
			},
			want: "UI smoke: `npx playwright test --grep @smoke --config 'UI tests/bob'\\''s pw.ts'`; full UI suite: `npx playwright test --config 'UI tests/bob'\\''s pw.ts'`.",
		},
		{
			name: "unset commands render the word unset",
			cfg:  map[string]any{},
			want: "UI smoke: unset; full UI suite: unset.",
		},
		{
			name: "empty commands count as unset even with playwright_config",
			cfg: map[string]any{
				"ui_smoke_command":  "",
				"ui_test_command":   "",
				"playwright_config": "e2e/pw.config.ts",
			},
			want: "UI smoke: unset; full UI suite: unset.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pwUsefulLine(t, pwResolved(tc.cfg, nil)); got != tc.want {
				t.Fatalf("useful_commands text\n got: %q\nwant: %q", got, tc.want)
			}
		})
	}
}

// The AGENTS.md Useful Commands section carries the interpolated line verbatim.
func TestPlaywrightBriefRendersInAgentsUsefulCommands(t *testing.T) {
	resolved := pwResolved(map[string]any{
		"ui_smoke_command":  "npm run e2e -- --grep @smoke",
		"ui_test_command":   "npm run e2e",
		"playwright_config": "e2e/pw.config.ts",
	}, nil)
	lines := sectionUsefulCommands(nil, nil, resolved)
	want := "- UI smoke: `npm run e2e -- --grep @smoke --config e2e/pw.config.ts`; full UI suite: `npm run e2e -- --config e2e/pw.config.ts`."
	if !stringInSlice(lines, want) {
		t.Fatalf("Useful Commands section lacks %q; got %q", want, lines)
	}
}

func TestPlaywrightBriefMCPDescriptionGating(t *testing.T) {
	managedContainer := map[string]any{"mode": "managed", "provider": "metamcp", "runtime": "container"}
	cases := []struct {
		name    string
		cfg     map[string]any
		gateway map[string]any
		want    bool
	}{
		{name: "mcp = true renders the description", cfg: map[string]any{"mcp": true}, want: true},
		{name: "mcp = false omits it", cfg: map[string]any{"mcp": false}, want: false},
		{name: "mcp absent omits it", cfg: map[string]any{}, want: false},
		{
			name:    "managed container gateway drops it",
			cfg:     map[string]any{"mcp": true},
			gateway: managedContainer,
			want:    false,
		},
		{
			name:    "managed gateway without runtime defaults to container and drops it",
			cfg:     map[string]any{"mcp": true},
			gateway: map[string]any{"mode": "managed", "provider": "metamcp"},
			want:    false,
		},
		{
			name:    "managed local gateway keeps it",
			cfg:     map[string]any{"mcp": true},
			gateway: map[string]any{"mode": "managed", "provider": "metamcp", "runtime": "local"},
			want:    true,
		},
		{
			name:    "endpoint gateway keeps it",
			cfg:     map[string]any{"mcp": true},
			gateway: map[string]any{"mode": "endpoint"},
			want:    true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frags := collectRecipeBriefFragments(pwResolved(tc.cfg, tc.gateway), "mcp_descriptions", nil)
			got := false
			for _, f := range frags {
				if f.key != nil && *f.key == "playwright" && f.text == pwMCPDescription {
					got = true
				}
			}
			if got != tc.want {
				t.Fatalf("playwright mcp_descriptions present = %v, want %v (fragments %d)", got, tc.want, len(frags))
			}
		})
	}
}

// PRESERVE: a non-playwright recipe's mcp_descriptions and useful_commands
// fragments still render unchanged next to the playwright special case.
func TestPlaywrightBriefLeavesOtherRecipesUnchanged(t *testing.T) {
	resolved := map[string]any{
		"recipes": map[string]any{
			"trello-mcp-workflow": map[string]any{
				"brief_fragments": map[string]any{
					"mcp_descriptions": []any{map[string]any{"key": "trello", "text": "Project tracking."}},
					"useful_commands":  []any{map[string]any{"text": "Run tests: `{config.test_command}`"}},
				},
				"test_command": "./tests/run.sh",
			},
		},
		"enabled":  []any{"trello-mcp-workflow"},
		"bindings": map[string]any{},
	}
	descs := collectRecipeBriefFragments(resolved, "mcp_descriptions", nil)
	if len(descs) != 1 || descs[0].key == nil || *descs[0].key != "trello" || descs[0].text != "Project tracking." {
		t.Fatalf("trello mcp_descriptions changed: %+v", descs)
	}
	useful := collectRecipeBriefFragments(resolved, "useful_commands", nil)
	if len(useful) != 1 || useful[0].text != "Run tests: `./tests/run.sh`" {
		t.Fatalf("trello useful_commands changed: %+v", useful)
	}
}
