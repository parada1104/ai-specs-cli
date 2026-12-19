package sync

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const bitbucketMCPURL = "https://mcp.atlassian.com/v2/mcp"

// bitbucketRecipeFakeHome copies vcs-flow and mcp-gateway into a fresh AI-Specs home
// with an empty PATH so no CLI binary (including bb) can be found.
func bitbucketRecipeFakeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, id := range []string{"vcs-flow", "mcp-gateway"} {
		src := filepath.Join("..", "..", "catalog", "recipes", id)
		dst := filepath.Join(home, "catalog", "recipes", id)
		if err := copyTreeForOpenProject(src, dst); err != nil {
			t.Fatalf("copy %s recipe: %v", id, err)
		}
	}
	t.Setenv("PATH", t.TempDir())
	return home
}

func TestVCSFlowBitbucketMaterializesPureHTTPPreset(t *testing.T) {
	home := bitbucketRecipeFakeHome(t)
	res, _, stderr, err := openProjectMaterialize(t, home,
		"[project]\nname = 'bb-test'\n\n[recipes.vcs-flow]\nenabled = true\n\n[recipes.vcs-flow.config]\nprovider = 'bitbucket'\n")
	if err != nil {
		t.Fatalf("materialize failed: %v\nstderr: %s", err, stderr)
	}
	var servers map[string]any
	if err := json.Unmarshal([]byte(res.RecipeMCPDocument), &servers); err != nil {
		t.Fatalf("parse recipe-mcp json: %v\n%s", err, res.RecipeMCPDocument)
	}
	want := map[string]any{
		"type":    "http",
		"url":     bitbucketMCPURL,
		"timeout": float64(30000),
	}
	if len(servers) != 1 || !reflect.DeepEqual(servers["bitbucket"], want) {
		t.Fatalf("servers = %#v, want only bitbucket = %#v", servers, want)
	}
	if strings.Contains(res.RecipeMCPDocument, "oauth") || strings.Contains(res.RecipeMCPDocument, "$") || strings.Contains(res.RecipeMCPDocument, "when_config") {
		t.Fatalf("pure HTTP DCR preset leaked unexpected field:\n%s", res.RecipeMCPDocument)
	}

	// github and gitlab must not materialize the bitbucket preset.
	for _, provider := range []string{"github", "gitlab"} {
		t.Run(provider, func(t *testing.T) {
			res2, _, stderr2, err2 := openProjectMaterialize(t, home,
				"[project]\nname = 'bb-test'\n\n[recipes.vcs-flow]\nenabled = true\n\n[recipes.vcs-flow.config]\nprovider = '"+provider+"'\n")
			if err2 != nil {
				t.Fatalf("materialize (%s) failed: %v\nstderr: %s", provider, err2, stderr2)
			}
			if strings.Contains(res2.RecipeMCPDocument, "bitbucket") || strings.Contains(res2.RecipeMCPDocument, bitbucketMCPURL) {
				t.Fatalf("provider %s must not materialize bitbucket MCP:\n%s", provider, res2.RecipeMCPDocument)
			}
		})
	}
}

func TestMCPRenderPureHTTPDCRServerAllRuntimes(t *testing.T) {
	doc := `{"bitbucket": {"type": "http", "url": "https://mcp.atlassian.com/v2/mcp", "timeout": 30000}}`
	manifest := "[project]\nname = \"bb-render\"\n\n[agents]\nenabled = [\"claude\"]\n"

	cases := []struct {
		agent, target, key string
		wantContains       []string
		wantAbsent         []string
	}{
		{
			agent: "claude", target: ".mcp.json", key: "mcpServers",
			wantContains: []string{`"bitbucket"`, `"type": "http"`, `"url": "` + bitbucketMCPURL + `"`, `"timeout": 30000`},
			wantAbsent:   []string{`"oauth"`, `"auth"`, "$"},
		},
		{
			agent: "pi", target: ".pi/mcp.json", key: "mcpServers",
			wantContains: []string{`"bitbucket"`, `"type": "http"`, `"url": "` + bitbucketMCPURL + `"`, `"timeout": 30000`},
			wantAbsent:   []string{`"oauth"`, `"auth"`, "$"},
		},
		{
			agent: "cursor", target: ".cursor/mcp.json", key: "mcpServers",
			wantContains: []string{`"bitbucket"`, `"type": "http"`, `"url": "` + bitbucketMCPURL + `"`, `"timeout": 30000`},
			wantAbsent:   []string{`"oauth"`, `"auth"`, "$"},
		},
		{
			agent: "omp", target: ".omp/mcp.json", key: "mcpServers",
			wantContains: []string{`"bitbucket"`, `"type": "http"`, `"url": "` + bitbucketMCPURL + `"`, `"timeout": 30000`},
			wantAbsent:   []string{`"oauth"`, `"auth"`, "$"},
		},
		{
			agent: "opencode", target: "opencode.json", key: "mcp",
			wantContains: []string{`"bitbucket"`, `"type": "remote"`, `"url": "` + bitbucketMCPURL + `"`, `"timeout": 30000`},
			wantAbsent:   []string{`"oauth"`, `"auth"`, `"{env:`, `"${`},
		},
		{
			agent: "codex", target: ".codex/config.toml", key: "mcp_servers",
			wantContains: []string{`[mcp_servers.bitbucket]`, `type = "http"`, `url = "` + bitbucketMCPURL + `"`, `timeout = 30000`},
			wantAbsent:   []string{`oauth`, `auth`, `$`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.agent, func(t *testing.T) {
			// Even for agents where OmitsMCPOAuth is true (pre-registered oauth blocks),
			// a pure HTTP DCR server with no oauth block MUST still be rendered.
			dir := t.TempDir()
			recipe := filepath.Join(dir, "recipe-mcp.json")
			if err := os.WriteFile(recipe, []byte(doc), 0o644); err != nil {
				t.Fatal(err)
			}
			manifestPath := filepath.Join(dir, "ai-specs.toml")
			if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(dir, tc.target)
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatal(err)
			}
			var out, errBuf bytes.Buffer
			if rc := RenderMCPFile(manifestPath, tc.agent, target, tc.key, RenderMCPOptions{RecipeMCPPath: recipe}, &out, &errBuf); rc != 0 {
				t.Fatalf("rc=%d stderr=%q", rc, errBuf.String())
			}
			if strings.Contains(errBuf.String(), "uses OAuth; not written") {
				t.Fatalf("%s unexpectedly omitted pure HTTP DCR server: %q", tc.agent, errBuf.String())
			}
			written, err := os.ReadFile(target)
			if err != nil {
				t.Fatalf("read %s: %v", tc.target, err)
			}
			text := string(written)
			for _, want := range tc.wantContains {
				if !strings.Contains(text, want) {
					t.Errorf("%s output missing %q:\n%s", tc.agent, want, text)
				}
			}
			for _, bad := range tc.wantAbsent {
				if strings.Contains(text, bad) {
					t.Errorf("%s output must not contain %q:\n%s", tc.agent, bad, text)
				}
			}
		})
	}
}

func TestVCSFlowBitbucketManagedMetaMCPGatewayRegistersHTTPServer(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	home := bitbucketRecipeFakeHome(t)

	manifest := `[project]
name = 'BB App'

[recipes.vcs-flow]
enabled = true

[recipes.vcs-flow.config]
provider = 'bitbucket'

[recipes.mcp-gateway]
enabled = true

[recipes.mcp-gateway.config]
mode = 'managed'
provider = 'metamcp'
runtime = 'local'
url = '` + fake.srv.URL + `'
auth_env = 'GW_KEY'
`
	res, _, stderr, err := openProjectMaterialize(t, home, manifest)
	if err != nil {
		t.Fatalf("materialize failed: %v\nstderr: %s", err, stderr)
	}
	srv := fake.server("bb-app-bitbucket")
	if srv == nil {
		t.Fatalf("expected bb-app-bitbucket registered in MetaMCP gateway; stderr=%s", stderr)
	}
	headers, _ := srv["headers"].(map[string]any)
	if srv["type"] != metamcpServerHTTP || srv["url"] != bitbucketMCPURL || len(headers) != 0 {
		t.Fatalf("unexpected gateway row: %+v", srv)
	}
	if strings.Contains(stderr, "uses OAuth; rendered directly") {
		t.Fatalf("pure HTTP DCR server without oauth block should go through gateway; stderr=%s", stderr)
	}
	if strings.Contains(res.RecipeMCPDocument, bitbucketMCPURL) {
		t.Fatalf("gatewayed server should not render directly alongside gateway endpoint:\n%s", res.RecipeMCPDocument)
	}
}
