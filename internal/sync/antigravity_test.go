package sync

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/lock"
)

func TestAntigravityMCPRenderStrictSchemaAndSkips(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "ai-specs.toml")
	manifest := `
[project]
name = "demo"

[agents]
enabled = ["antigravity"]

[mcp.stdio-srv]
command = "npx"
args = ["-y", "@example/server"]
env = { API_KEY = "$MY_KEY", LITERAL = "ok" }
timeout = 30000
enabled = true

[mcp.http-plain]
type = "http"
url = "https://mcp.example.com/mcp"
timeout = 30000
enabled = true
headers = { Authorization = "Bearer $TOKEN" }

[mcp.http-env]
type = "http"
url = "${OPENPROJECT_BASE_URL}/mcp"

[mcp.http-oauth]
type = "http"
url = "https://oauth.example.com/mcp"
[mcp.http-oauth.oauth]
client_id = "$OAUTH_CLIENT_ID"
scope = "mcp"

[mcp.legacy-sse]
type = "sse"
url = "https://sse.example.com/events"
`
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, ".agents", "plugins", "ai-specs", "mcp_config.json")
	var out, errBuf bytes.Buffer
	if rc := RenderMCPFile(manifestPath, "antigravity", target, "mcpServers", RenderMCPOptions{}, &out, &errBuf); rc != 0 {
		t.Fatalf("RenderMCPFile rc = %d, stderr=%s", rc, errBuf.String())
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, raw)
	}
	servers, ok := doc["mcpServers"].(map[string]any)
	if !ok {
		t.Fatalf("missing mcpServers object in %s", raw)
	}
	if len(servers) != 2 {
		t.Fatalf("got servers %v, want strictly stdio-srv and http-plain", servers)
	}
	stdio, _ := servers["stdio-srv"].(map[string]any)
	for k := range stdio {
		if k != "command" && k != "args" && k != "env" {
			t.Errorf("stdio-srv has unsupported key %q: %v", k, stdio)
		}
	}
	envMap, _ := stdio["env"].(map[string]any)
	if envMap["API_KEY"] != "${MY_KEY}" || envMap["LITERAL"] != "ok" {
		t.Errorf("stdio-srv env = %v", envMap)
	}
	httpPlain, _ := servers["http-plain"].(map[string]any)
	if len(httpPlain) != 1 || httpPlain["url"] != "https://mcp.example.com/mcp" {
		t.Errorf("http-plain = %v, want strictly {url}", httpPlain)
	}
	stderr := errBuf.String()
	for _, want := range []string{"http-env", "http-oauth", "legacy-sse"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing warning for skipped server %q:\n%s", want, stderr)
		}
	}
}

func TestAntigravityHooksRenderSchemaMatchersAndPreserveUser(t *testing.T) {
	project := t.TempDir()
	hooksPath := filepath.Join(project, ".agents", "plugins", "ai-specs", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(hooksPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hooksPath, []byte(`{"custom-user-hook":{"PreToolUse":[{"matcher":"foo","hooks":[{"type":"command","command":"echo hi"}]}]}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resolved := filepath.Join(project, "resolved-hooks.json")
	blob := `{
  "hooks": [
    {"recipe":"worktree-flow","id":"worktree-gate","event":"pre-tool-use","matcher":"Edit|Write|MultiEdit|NotebookEdit","command":"ai-specs worktree-gate --hook worktree-gate"},
    {"recipe":"worktree-flow","id":"worktree-gate-shell","event":"pre-tool-use","matcher":"Bash|Shell|Execute|Terminal","command":"ai-specs worktree-gate --hook worktree-gate-shell"},
    {"recipe":"plan-build-flow","id":"plan-build-gate","event":"pre-tool-use","matcher":"Edit|Write|MultiEdit|NotebookEdit","command":"ai-specs plan-build-gate"},
    {"recipe":"tracker-flow","id":"tracker-card-gate","event":"pre-tool-use","matcher":"Edit|Write|MultiEdit|NotebookEdit","command":"ai-specs tracker-card-gate"},
    {"recipe":"demo","id":"on-start","event":"session-start","command":"echo start"}
  ]
}`
	if err := os.WriteFile(resolved, []byte(blob), 0o644); err != nil {
		t.Fatal(err)
	}
	written := map[string]string{}
	var errBuf bytes.Buffer
	if rc := renderHooksRecording(resolved, "antigravity", project, project, &errBuf, true, written); rc != 0 {
		t.Fatalf("renderHooksRecording rc=%d stderr=%s", rc, errBuf.String())
	}
	if written[hooksPath] != hooksAntigravityOwner {
		t.Errorf("written[%q] = %q, want %q", hooksPath, written[hooksPath], hooksAntigravityOwner)
	}
	raw, err := os.ReadFile(hooksPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]map[string][]map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, raw)
	}
	if _, ok := doc["custom-user-hook"]; !ok {
		t.Errorf("custom-user-hook was not preserved: %s", raw)
	}
	check := func(key, event, wantMatcher, wantCmd string) {
		t.Helper()
		entries := doc[key][event]
		if len(entries) != 1 {
			t.Fatalf("%s.%s entries = %v", key, event, entries)
		}
		gotMatcher, _ := entries[0]["matcher"].(string)
		if gotMatcher != wantMatcher {
			t.Errorf("%s matcher = %q, want %q", key, gotMatcher, wantMatcher)
		}
		hooks, _ := entries[0]["hooks"].([]any)
		if len(hooks) != 1 {
			t.Fatalf("%s hooks = %v", key, hooks)
		}
		h, _ := hooks[0].(map[string]any)
		if h["type"] != "command" || h["command"] != wantCmd {
			t.Errorf("%s command hook = %v, want type=command command=%q", key, h, wantCmd)
		}
	}
	check("ai-specs-worktree-gate", "PreToolUse", "write_file|edit_file", "ai-specs worktree-gate --format antigravity")
	check("ai-specs-worktree-gate-shell", "PreToolUse", "run_command", "ai-specs worktree-gate --format antigravity")
	check("ai-specs-plan-build-gate", "PreToolUse", "write_file|edit_file", "ai-specs plan-build-gate --format antigravity")
	check("ai-specs-tracker-card-gate", "PreToolUse", "write_file|edit_file", "ai-specs tracker-card-gate --format antigravity")
	check("ai-specs-on-start", "SessionStart", "", "echo start")
}

func TestAntigravitySyncAndRetirePreservesUserFiles(t *testing.T) {
	home, project := agentLeftoverFixture(t, "['antigravity']")
	if stderr := runSyncCase(t, home, project); stderr != "" {
		t.Fatalf("seed sync stderr = %q", stderr)
	}

	pluginDir := filepath.Join(project, ".agents", "plugins", "ai-specs")
	pluginJSON := filepath.Join(pluginDir, "plugin.json")
	skillsLink := filepath.Join(pluginDir, "skills")
	mcpJSON := filepath.Join(pluginDir, "mcp_config.json")
	hooksJSON := filepath.Join(pluginDir, "hooks.json")

	for _, p := range []string{pluginJSON, mcpJSON, hooksJSON} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected %s to exist: %v", p, err)
		}
	}
	if info, err := os.Lstat(skillsLink); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected %s to be a symlink: info=%v err=%v", skillsLink, info, err)
	}
	rawPlugin, _ := os.ReadFile(pluginJSON)
	var pDoc map[string]any
	if err := json.Unmarshal(rawPlugin, &pDoc); err != nil || pDoc["name"] != "ai-specs" {
		t.Fatalf("plugin.json = %q, want {\"name\": \"ai-specs\"}", rawPlugin)
	}

	lk, err := lock.LoadLock(filepath.Join(project, bundledLockRel))
	if err != nil {
		t.Fatal(err)
	}
	if lk.Managed[AntigravityPluginJSONRel]["kind"] != AgentPluginKind {
		t.Errorf("lock missing plugin.json managed entry: %v", lk.Managed)
	}
	if lk.Links[".agents/plugins/ai-specs/skills"] != lock.LinkMarker {
		t.Errorf("lock missing skills symlink entry: %v", lk.Links)
	}
	if _, ok := lk.MCP[".agents/plugins/ai-specs/mcp_config.json"]; !ok {
		t.Errorf("lock missing mcp_config.json entry: %v", lk.MCP)
	}
	if lk.Hooks[".agents/plugins/ai-specs/hooks.json"] != hooksAntigravityOwner {
		t.Errorf("lock missing hooks.json entry: %v", lk.Hooks)
	}

	// Add user-owned files elsewhere under .agents/.
	userNote := filepath.Join(project, ".agents", "user-note.txt")
	userSkill := filepath.Join(project, ".agents", "skills", "mine", "SKILL.md")
	userHooks := filepath.Join(project, ".agents", "hooks.json")
	spineWrite(t, userNote, "keep me\n", 0o644)
	spineWrite(t, userSkill, "# mine\n", 0o644)
	spineWrite(t, userHooks, "{}\n", 0o644)

	// Retire antigravity (leave claude enabled so [agents].enabled is non-empty).
	manifestPath := filepath.Join(project, "ai-specs", "ai-specs.toml")
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(manifestBytes), "['antigravity']", "['claude']", 1)
	if updated == string(manifestBytes) {
		t.Fatalf("failed to replace enabled agents in:\n%s", manifestBytes)
	}
	spineWrite(t, manifestPath, updated, 0o644)

	if stderr := runSyncCase(t, home, project); stderr != "" {
		t.Fatalf("retire sync stderr = %q", stderr)
	}
	if _, err := os.Lstat(pluginDir); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be removed, got err=%v", pluginDir, err)
	}
	for _, keep := range []string{userNote, userSkill, userHooks} {
		if _, err := os.Stat(keep); err != nil {
			t.Errorf("user file %s was touched/removed: %v", keep, err)
		}
	}
}
