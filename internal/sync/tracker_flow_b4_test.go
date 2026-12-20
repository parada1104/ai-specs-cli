package sync

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrackerFlowJiraAndBitbucketCoexistAllRuntimes(t *testing.T) {
	catalogDir := filepath.Join("..", "..", "catalog", "recipes")
	manifestText := `[project]
name = "bb-jira"

[agents]
enabled = ["claude", "cursor", "opencode", "codex", "pi", "omp", "antigravity"]

[recipes.vcs-flow]
enabled = true

[recipes.vcs-flow.config]
provider = "bitbucket"

[recipes.tracker-flow]
enabled = true

[recipes.tracker-flow.config]
provider = "jira"
project_key = "PROJ"
`
	manifest := parseTrackerFixtureManifest(t, manifestText)
	var stderr bytes.Buffer
	merged, err := BuildRecipeMCPFor(catalogDir, []string{"vcs-flow", "tracker-flow"}, manifest, nil, nil, &stderr)
	if err != nil {
		t.Fatalf("BuildRecipeMCPFor: %v", err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("unexpected stderr warnings:\n%s", stderr.String())
	}
	if len(merged.keys) != 2 {
		t.Fatalf("merged keys = %v, want [bitbucket jira]", merged.keys)
	}
	rawJSON, err := mcpJSONDumpsIndent2(merged)
	if err != nil {
		t.Fatalf("mcpJSONDumpsIndent2: %v", err)
	}
	if strings.Contains(rawJSON, "oauth") || strings.Contains(rawJSON, "$") {
		t.Fatalf("pure HTTP DCR presets leaked oauth or $VAR:\n%s", rawJSON)
	}

	const wantURL = "https://mcp.atlassian.com/v2/mcp"

	jsonRuntimes := []struct {
		agent    string
		target   string
		key      string
		wantType string
	}{
		{"claude", ".mcp.json", "mcpServers", "http"},
		{"cursor", ".cursor/mcp.json", "mcpServers", "http"},
		{"opencode", "opencode.json", "mcp", "remote"},
		{"pi", ".pi/mcp.json", "mcpServers", "http"},
		{"omp", ".omp/mcp.json", "mcpServers", "http"},
		{"antigravity", ".agents/plugins/ai-specs/mcp_config.json", "mcpServers", ""},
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
				t.Fatalf("RenderMCPFile %s rc=%d stderr=%s", rt.agent, rc, errW.String())
			}
			if errW.Len() != 0 {
				t.Errorf("%s unexpected stderr:\n%s", rt.agent, errW.String())
			}
			data, err := os.ReadFile(targetPath)
			if err != nil {
				t.Fatal(err)
			}
			var parsed map[string]any
			if err := json.Unmarshal(data, &parsed); err != nil {
				t.Fatalf("%s invalid JSON: %v\n%s", rt.agent, err, data)
			}
			servers, _ := parsed[rt.key].(map[string]any)
			for _, id := range []string{"bitbucket", "jira"} {
				entry, _ := servers[id].(map[string]any)
				if entry == nil {
					t.Fatalf("%s missing %q in %s", rt.agent, id, data)
				}
				if entry["url"] != wantURL {
					t.Errorf("%s %s url = %v, want %q", rt.agent, id, entry["url"], wantURL)
				}
				if rt.wantType != "" && entry["type"] != rt.wantType {
					t.Errorf("%s %s type = %v, want %q", rt.agent, id, entry["type"], rt.wantType)
				}
			}
		})
	}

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
			t.Fatalf("RenderMCPFile codex rc=%d stderr=%s", rc, errW.String())
		}
		data, err := os.ReadFile(targetPath)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for _, want := range []string{"[mcp_servers.bitbucket]", "[mcp_servers.jira]", `url = "` + wantURL + `"`} {
			if !strings.Contains(text, want) {
				t.Errorf("codex config missing %q:\n%s", want, text)
			}
		}
	})
}

func TestBuildRecipeMCPDeduplicatesIdenticalSharedPresetSilently(t *testing.T) {
	catalog := t.TempDir()
	for _, id := range []string{"r1", "r2"} {
		dir := filepath.Join(catalog, id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		body := "[recipe]\nid = \"" + id + "\"\nname = \"" + id + "\"\ndescription = \"d\"\nversion = \"1.0.0\"\n\n" +
			"[[provides.mcp]]\nid = \"atlassian\"\ntype = \"http\"\nurl = \"https://mcp.atlassian.com/v2/mcp\"\ntimeout = 30000\n"
		if err := os.WriteFile(filepath.Join(dir, "recipe.toml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var stderr bytes.Buffer
	merged, err := BuildRecipeMCPFor(catalog, []string{"r1", "r2"}, nil, nil, nil, &stderr)
	if err != nil {
		t.Fatalf("BuildRecipeMCPFor: %v", err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("identical shared preset must not warn, got stderr:\n%s", stderr.String())
	}
	if len(merged.keys) != 1 || merged.keys[0] != "atlassian" {
		t.Fatalf("merged keys = %v, want [atlassian]", merged.keys)
	}
}
