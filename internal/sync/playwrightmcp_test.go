package sync

import (
	"bytes"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

func TestPlaywrightMCPRecipeIDs(t *testing.T) {
	const base = "[recipes.playwright-ui-flow]\nenabled = true\n"
	const gateway = "[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = \"managed\"\nprovider = \"metamcp\"\n"
	const warn = "playwright-ui-flow: mcp = true ignored: mcp-gateway runs in a container (no browsers, no access to the host's localhost); set [recipes.mcp-gateway.config].runtime = \"local\" to keep the Playwright MCP"
	ids := []string{"worktree-flow", "playwright-ui-flow"}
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
			if !slices.Contains(got, "worktree-flow") {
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

// R1 P2: a preset-dependent [mcp.playwright] override (no command, no url) is
// dropped from the effective manifest MCP when the preset is suppressed, so the
// gateway never receives an entry it cannot launch; ai-specs.toml is untouched.
func TestPlaywrightMCPInputsDropsAPresetDependentOverrideWhenThePresetIsSuppressed(t *testing.T) {
	const base = "[recipes.playwright-ui-flow]\nenabled = true\n\n[recipes.playwright-ui-flow.config]\nmcp = true\n\n"
	const gateway = "[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = \"managed\"\nprovider = \"metamcp\"\n"
	const override = "\n[mcp.playwright]\nargs = [\"-y\", \"@playwright/mcp@latest\", \"--browser\", \"chromium\"]\n"
	const full = "\n[mcp.playwright]\ncommand = \"my-pw\"\nargs = [\"--port\", \"9\"]\n"
	const drop = "playwright-ui-flow: [mcp.playwright] ignored: it sets neither command nor url and the playwright preset it overrides is not rendered"
	catalog := filepath.Join("..", "..", "catalog", "recipes")
	cases := []struct {
		name, manifest string
		wantCommand    any // nil: no playwright server
		wantArgs       []any
		wantDrop       bool
	}{
		{"container gateway drops the partial override", base + gateway + override, nil, nil, true},
		{"local gateway merges the partial override onto the preset", base + gateway + "runtime = \"local\"\n" + override, "npx", []any{"-y", "@playwright/mcp@latest", "--browser", "chromium"}, false},
		{"container gateway keeps a complete user-defined server", base + gateway + full, "my-pw", []any{"--port", "9"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manifest, err := toml.Parse([]byte(tc.manifest))
			if err != nil {
				t.Fatal(err)
			}
			manifestMCP := mcpReadServers(manifest)
			var stderr bytes.Buffer
			ids, effective := playwrightMCPInputs([]string{"playwright-ui-flow"}, manifest, manifestMCP, &stderr)
			got, err := BuildRecipeMCP(catalog, ids, effective, nil, &stderr)
			if err != nil {
				t.Fatal(err)
			}
			if _, still := manifestMCP.get("playwright"); !still {
				t.Fatal("the manifest MCP map lost [mcp.playwright]; only the effective set may drop it")
			}
			if strings.Contains(stderr.String(), drop) != tc.wantDrop {
				t.Errorf("stderr %q, want drop warning = %v", stderr.String(), tc.wantDrop)
			}
			server, present := got.get("playwright")
			if tc.wantCommand == nil {
				if present {
					t.Fatalf("playwright server rendered: %#v", server)
				}
				return
			}
			cfg, ok := server.(*mcpObj)
			if !present || !ok {
				t.Fatalf("playwright server missing: %#v", server)
			}
			if cmd, _ := cfg.get("command"); cmd != tc.wantCommand {
				t.Errorf("command = %v, want %v", cmd, tc.wantCommand)
			}
			if args, _ := cfg.get("args"); !reflect.DeepEqual(args, tc.wantArgs) {
				t.Errorf("args = %#v, want %#v", args, tc.wantArgs)
			}
		})
	}
}
