package sync

import (
	"os"
	"strings"
	"testing"
)

func passEnvServers(t *testing.T) *mcpObj {
	t.Helper()
	servers := newMCPObj()
	entry := newMCPObj()
	entry.set("type", "http")
	entry.set("url", "${DEMO_URL}/mcp")
	headers := newMCPObj()
	headers.set("x-api-key", "${DEMO_KEY}")
	entry.set("headers", headers)
	servers.set("demo", entry)
	plain := newMCPObj()
	plain.set("command", "node")
	servers.set("plain", plain)
	return servers
}

// Codex, Cursor and Gemini start a server without their own environment.
func TestLauncherNamesItsVariablesWhereTheAgentFiltersThem(t *testing.T) {
	for agent, want := range map[string]string{
		"codex":  `"env_vars": [`,
		"cursor": `"DEMO_KEY": "${env:DEMO_KEY}"`,
		"gemini": `"DEMO_KEY": "${DEMO_KEY}"`,
		"claude": "",
	} {
		servers := passEnvServers(t)
		launched := mcpLaunchServers(servers, "/project", "")
		mcpPassEnvironment(agent, servers, launched)
		got, err := mcpJSONDumpsIndent2(mcpTranslateServers(agent, launched))
		if err != nil {
			t.Fatal(err)
		}
		if want == "" && strings.Contains(got, "DEMO_") {
			t.Errorf("%s names variables it does not need:\n%s", agent, got)
		}
		if !strings.Contains(got, want) {
			t.Errorf("%s lacks %s:\n%s", agent, want, got)
		}
	}
}

func TestUnexpandedReferenceIsNotAValue(t *testing.T) {
	t.Setenv("DEMO_KEY", "${env:DEMO_KEY}")
	t.Setenv("DEMO_URL", "https://example.test")
	dropUnexpandedEnv([]string{"DEMO_KEY", "DEMO_URL"})
	if value, set := os.LookupEnv("DEMO_KEY"); set {
		t.Errorf("DEMO_KEY = %q, want unset", value)
	}
	if os.Getenv("DEMO_URL") == "" {
		t.Error("a real value was dropped")
	}
}
