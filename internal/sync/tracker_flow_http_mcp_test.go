package sync

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTrackerFlowHTTPMCPRendersCleanlyAcrossAllRuntimes verifies that both
// tracker-flow remote HTTP OAuth 2.1 DCR presets (trello and linear) render
// cleanly with type=http (remote for opencode, STREAMABLE_HTTP for metamcp),
// their exact URL, and no oauth block, env vars, or npx/mcp-remote/delorenj
// references across every supported runtime.
func TestTrackerFlowHTTPMCPRendersCleanlyAcrossAllRuntimes(t *testing.T) {
	cases := []struct {
		provider string
		serverID string
		url      string
		config   string
	}{
		{
			provider: "trello",
			serverID: "trello",
			url:      "https://mcp.trello.com/v1",
			config:   "provider = \"trello\"\nboard_id = \"7WKHD7dO\"\n",
		},
		{
			provider: "linear",
			serverID: "linear",
			url:      "https://mcp.linear.app/mcp",
			config:   "provider = \"linear\"\nteam_key = \"ROB\"\n",
		},
	}

	catalogDir := filepath.Join("..", "..", "catalog", "recipes")

	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			manifestText := "[project]\nname = \"http-mcp-check\"\n\n" +
				"[recipes.tracker-flow]\nenabled = true\n\n" +
				"[recipes.tracker-flow.config]\n" + tc.config
			manifest := parseTrackerFixtureManifest(t, manifestText)

			var stderr bytes.Buffer
			merged, err := BuildRecipeMCPFor(catalogDir, []string{"tracker-flow"}, manifest, nil, nil, &stderr)
			if err != nil {
				t.Fatalf("BuildRecipeMCPFor: %v", err)
			}
			if len(merged.keys) != 1 || merged.keys[0] != tc.serverID {
				t.Fatalf("merged keys = %v, want [%s]", merged.keys, tc.serverID)
			}
			rawJSON, err := mcpJSONDumpsIndent2(merged)
			if err != nil {
				t.Fatalf("mcpJSONDumpsIndent2: %v", err)
			}

			for _, forbidden := range []string{"oauth", "$TRELLO", "TRELLO_API_KEY", "TRELLO_TOKEN", "npx", "mcp-remote", "delorenj"} {
				if strings.Contains(rawJSON, forbidden) {
					t.Errorf("merged JSON for %s contains forbidden token %q:\n%s", tc.provider, forbidden, rawJSON)
				}
			}

			// Verify JSON runtimes: claude, pi, opencode, cursor
			jsonRuntimes := []struct {
				agent    string
				target   string
				key      string
				wantType string
			}{
				{"claude", ".mcp.json", "mcpServers", "http"},
				{"pi", ".pi/mcp.json", "mcpServers", "http"},
				{"opencode", "opencode.json", "mcp", "remote"},
				{"cursor", ".cursor/mcp.json", "mcpServers", "http"},
			}
			for _, rt := range jsonRuntimes {
				t.Run(rt.agent, func(t *testing.T) {
					dir := t.TempDir()
					recipePath := filepath.Join(dir, "recipe-mcp.json")
					if err := os.WriteFile(recipePath, []byte(rawJSON), 0o644); err != nil {
						t.Fatal(err)
					}
					manifestPath := filepath.Join(dir, "ai-specs.toml")
					if err := os.WriteFile(manifestPath, []byte(manifestText), 0o644); err != nil {
						t.Fatal(err)
					}
					targetPath := filepath.Join(dir, rt.target)
					if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
						t.Fatal(err)
					}
					var out, errW bytes.Buffer
					if rc := RenderMCPFile(manifestPath, rt.agent, targetPath, rt.key, RenderMCPOptions{RecipeMCPPath: recipePath}, &out, &errW); rc != 0 {
						t.Fatalf("RenderMCPFile %s rc=%d stdout=%s stderr=%s", rt.agent, rc, out.String(), errW.String())
					}
					if errW.Len() != 0 {
						t.Errorf("%s unexpected stderr:\n%s", rt.agent, errW.String())
					}
					data, err := os.ReadFile(targetPath)
					if err != nil {
						t.Fatal(err)
					}
					content := string(data)
					var parsed map[string]any
					if err := json.Unmarshal(data, &parsed); err != nil {
						t.Fatalf("%s invalid JSON: %v\n%s", rt.agent, err, content)
					}
					servers, _ := parsed[rt.key].(map[string]any)
					entry, _ := servers[tc.serverID].(map[string]any)
					if entry == nil {
						t.Fatalf("%s missing server %q:\n%s", rt.agent, tc.serverID, content)
					}
					entryBytes, err := json.Marshal(entry)
					if err != nil {
						t.Fatal(err)
					}
					if strings.Contains(string(entryBytes), "oauth") || strings.Contains(string(entryBytes), "$") {
						t.Errorf("%s entry unexpectedly contains oauth or $VAR: %s", rt.agent, entryBytes)
					}
					if entry["url"] != tc.url {
						t.Errorf("%s server url = %v, want %q", rt.agent, entry["url"], tc.url)
					}
					if entry["type"] != rt.wantType {
						t.Errorf("%s server type = %v, want %q", rt.agent, entry["type"], rt.wantType)
					}
				})
			}

			// Verify codex TOML rendering
			t.Run("codex", func(t *testing.T) {
				dir := t.TempDir()
				recipePath := filepath.Join(dir, "recipe-mcp.json")
				if err := os.WriteFile(recipePath, []byte(rawJSON), 0o644); err != nil {
					t.Fatal(err)
				}
				manifestPath := filepath.Join(dir, "ai-specs.toml")
				if err := os.WriteFile(manifestPath, []byte(manifestText), 0o644); err != nil {
					t.Fatal(err)
				}
				targetPath := filepath.Join(dir, ".codex", "config.toml")
				if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
					t.Fatal(err)
				}
				var out, errW bytes.Buffer
				if rc := RenderMCPFile(manifestPath, "codex", targetPath, "mcp_servers", RenderMCPOptions{RecipeMCPPath: recipePath}, &out, &errW); rc != 0 {
					t.Fatalf("RenderMCPFile codex rc=%d stdout=%s stderr=%s", rc, out.String(), errW.String())
				}
				if errW.Len() != 0 {
					t.Errorf("codex unexpected stderr:\n%s", errW.String())
				}
				data, err := os.ReadFile(targetPath)
				if err != nil {
					t.Fatal(err)
				}
				content := string(data)
				if !strings.Contains(content, "[mcp_servers."+tc.serverID+"]") || !strings.Contains(content, `url = "`+tc.url+`"`) {
					t.Errorf("codex config missing server %s / %s:\n%s", tc.serverID, tc.url, content)
				}
				if strings.Contains(content, "oauth") || strings.Contains(content, "$") {
					t.Errorf("codex config unexpectedly contains oauth or $VAR:\n%s", content)
				}
			})

			// Verify metamcp gateway rendering using the real BuildRecipeMCPFor output
			t.Run("metamcp", func(t *testing.T) {
				fake := newFakeMetaMCP(t)
				managedEnv(t)
				rtHome(t)
				rtPathDir(t)
				srvObj, ok := merged.vals[tc.serverID].(*mcpObj)
				if !ok {
					t.Fatalf("merged server %q missing or wrong type: %#v", tc.serverID, merged.vals[tc.serverID])
				}
				builtURL, _ := srvObj.get("url")
				builtURLStr, ok := builtURL.(string)
				if !ok || builtURLStr == "" {
					t.Fatalf("merged server %q missing url: %#v", tc.serverID, builtURL)
				}
				mcpBlock := "\n[mcp." + tc.serverID + "]\nurl = '" + builtURLStr + "'\n"
				root := rtProject(t, fake, rtRuntimeConfig("remote"), mcpBlock)
				mustManaged(t, root, fake)
				row := fake.server("my-app-" + tc.serverID)
				if row == nil || row["type"] != "STREAMABLE_HTTP" || row["url"] != builtURLStr {
					t.Fatalf("metamcp %s server = %v, want type=STREAMABLE_HTTP url=%q", tc.serverID, row, builtURLStr)
				}
			})
		})
	}
}
