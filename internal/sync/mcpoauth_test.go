package sync

import (
	"testing"
)

// oauthServers is one HTTP preset carrying the recipe-neutral oauth block
// (values are `$VAR` references, never literals) plus the env table a recipe
// uses only to declare its variables.
const oauthServers = `{"jinna": {
  "type": "http",
  "url": "${OPENPROJECT_BASE_URL}/mcp",
  "timeout": 30000,
  "env": {"OPENPROJECT_BASE_URL": "$OPENPROJECT_BASE_URL"},
  "oauth": {
    "client_id": "$OPENPROJECT_OAUTH_CLIENT_ID",
    "client_secret": "$OPENPROJECT_OAUTH_CLIENT_SECRET",
    "scope": "mcp",
    "redirect_uri": "http://localhost:8787/callback"
  }
}}`

func renderOAuthForWrite(t *testing.T, agent string) string {
	t.Helper()
	parsed, err := mcpParseJSONOrdered([]byte(oauthServers))
	if err != nil {
		t.Fatal(err)
	}
	translated := mcpTranslateServers(agent, parsed.(*mcpObj))
	cfg := translated.vals["jinna"].(*mcpObj)
	out, err := mcpJSONDumpsIndent2(mcpSlimConfigForWrite(cfg))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMCPRenderOAuthPerRuntime(t *testing.T) {
	cases := map[string]string{
		"claude": `{
  "type": "http",
  "url": "${OPENPROJECT_BASE_URL}/mcp",
  "timeout": 30000,
  "oauth": {
    "clientId": "${OPENPROJECT_OAUTH_CLIENT_ID}",
    "callbackPort": 8787
  }
}`,
		"cursor": `{
  "type": "http",
  "url": "${env:OPENPROJECT_BASE_URL}/mcp",
  "timeout": 30000,
  "auth": {
    "CLIENT_ID": "${env:OPENPROJECT_OAUTH_CLIENT_ID}",
    "CLIENT_SECRET": "${env:OPENPROJECT_OAUTH_CLIENT_SECRET}",
    "scopes": [
      "mcp"
    ]
  }
}`,
		"opencode": `{
  "type": "remote",
  "url": "{env:OPENPROJECT_BASE_URL}/mcp",
  "timeout": 30000,
  "oauth": {
    "clientId": "{env:OPENPROJECT_OAUTH_CLIENT_ID}",
    "clientSecret": "{env:OPENPROJECT_OAUTH_CLIENT_SECRET}",
    "scope": "mcp",
    "callbackPort": 8787,
    "redirectUri": "http://localhost:8787/callback"
  }
}`,
		"pi": `{
  "type": "http",
  "url": "${OPENPROJECT_BASE_URL}/mcp",
  "timeout": 30000,
  "auth": "oauth",
  "oauth": {
    "clientId": "${OPENPROJECT_OAUTH_CLIENT_ID}",
    "clientSecret": "${OPENPROJECT_OAUTH_CLIENT_SECRET}",
    "scope": "mcp",
    "redirectUri": "http://localhost:8787/callback"
  }
}`,
		"omp": `{
  "type": "http",
  "url": "${OPENPROJECT_BASE_URL}/mcp",
  "timeout": 30000,
  "oauth": {
    "clientId": "${OPENPROJECT_OAUTH_CLIENT_ID}",
    "clientSecret": "${OPENPROJECT_OAUTH_CLIENT_SECRET}",
    "scope": "mcp",
    "redirectUri": "http://localhost:8787/callback",
    "callbackPort": 8787,
    "callbackPath": "/callback"
  }
}`,
		// codex has no pre-registered OAuth client config: the block is dropped.
		"codex": `{
  "type": "http",
  "url": "${OPENPROJECT_BASE_URL}/mcp",
  "timeout": 30000
}`,
	}
	for agent, want := range cases {
		t.Run(agent, func(t *testing.T) {
			if got := renderOAuthForWrite(t, agent); got != want {
				t.Fatalf("render for %s:\n%s\nwant:\n%s", agent, got, want)
			}
		})
	}
}

// An HTTP entry without oauth keeps its previous shape on every runtime.
func TestMCPRenderHTTPWithoutOAuthUnchanged(t *testing.T) {
	parsed, err := mcpParseJSONOrdered([]byte(`{"gw": {"type": "http", "url": "http://localhost:12008/metamcp/x/mcp", "headers": {"Authorization": "Bearer ${TOKEN}"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"claude", "cursor", "pi", "omp", "codex"} {
		translated := mcpTranslateServers(agent, parsed.(*mcpObj))
		got, _ := mcpJSONDumpsIndent2(mcpSlimConfigForWrite(translated.vals["gw"].(*mcpObj)))
		want := `{
  "type": "http",
  "url": "http://localhost:12008/metamcp/x/mcp",
  "headers": {
    "Authorization": "Bearer ${TOKEN}"
  }
}`
		if got != want {
			t.Fatalf("%s:\n%s", agent, got)
		}
	}
}
