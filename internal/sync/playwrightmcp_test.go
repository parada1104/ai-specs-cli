package sync

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

func TestPlaywrightMCPRecipeIDs(t *testing.T) {
	const base = "[recipes.playwright-ui-flow]\nenabled = true\n"
	const gateway = "[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = \"managed\"\nprovider = \"metamcp\"\n"
	const warn = "playwright-ui-flow: mcp = true ignored: mcp-gateway runs in a container (no browsers, no access to the host's localhost); set [recipes.mcp-gateway.config].runtime = \"local\" to keep the Playwright MCP"
	ids := []string{"tdd-flow", "playwright-ui-flow"}
	cases := []struct {
		name, manifest string
		keep           bool
		warn           string
	}{
		{"mcp unset defaults to off", base, false, ""},
		{"mcp false", base + "\n[recipes.playwright-ui-flow.config]\nmcp = false\n", false, ""},
		{"mcp true", base + "\n[recipes.playwright-ui-flow.config]\nmcp = true\n", true, ""},
		{"mcp true behind a container gateway", base + "\n[recipes.playwright-ui-flow.config]\nmcp = true\n\n" + gateway, false, warn},
		{"mcp true behind a local gateway", base + "\n[recipes.playwright-ui-flow.config]\nmcp = true\n\n" + gateway + "runtime = \"local\"\n", true, ""},
		{"mcp false behind a container gateway stays silent", base + "\n" + gateway, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manifest, err := toml.Parse([]byte(tc.manifest))
			if err != nil {
				t.Fatal(err)
			}
			var stderr bytes.Buffer
			got := playwrightMCPRecipeIDs(ids, manifest, &stderr)
			if kept := slices.Contains(got, "playwright-ui-flow"); kept != tc.keep {
				t.Errorf("kept playwright-ui-flow = %v, want %v (got %v)", kept, tc.keep, got)
			}
			if !slices.Contains(got, "tdd-flow") {
				t.Errorf("other recipes must be kept: %v", got)
			}
			if tc.warn == "" && stderr.Len() != 0 {
				t.Errorf("unexpected stderr %q", stderr.String())
			}
			if tc.warn != "" && !strings.Contains(stderr.String(), tc.warn) {
				t.Errorf("stderr %q, want %q", stderr.String(), tc.warn)
			}
		})
	}
}
