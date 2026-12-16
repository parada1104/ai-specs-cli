// Ported from tests/test_jinna_consumer_recipe.py: the standalone consumer
// lifecycle (init, recipe add, sync, doctor) materializes OpenProject's native
// HTTP MCP with OAuth and never runs a jinna CLI. The shared lifecycle test only
// checks the stdout; the per-runtime file shapes below have no other reader.
package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

// jinnaConsumerFake is a jinna binary on PATH that records every invocation; the
// native recipe must never run it.
const jinnaConsumerFake = `#!/usr/bin/env bash
printf '%s\n' "$*" >> "$JINNA_FAKE_LOG"
echo "unexpected jinna invocation: $*" >&2
exit 3
`

func jinnaConsumerJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("%s was not materialized", path)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(ReadFile(t, path)), &doc); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return doc
}

func TestJinnaConsumerPortStandaloneLifecycleMaterializesOpenProjectHTTPMcp(t *testing.T) {
	dogfood := filepath.Join(repoRoot, "ai-specs", "ai-specs.toml")
	dogfoodBefore := ReadFile(t, dogfood)

	tmp := TempDir(t)
	consumer := filepath.Join(tmp, "consumer")
	mustMkdir(t, consumer)
	if rel, err := filepath.Rel(repoRoot, consumer); err == nil && !strings.HasPrefix(rel, "..") {
		t.Fatalf("the consumer project must live outside the repository: %s", consumer)
	}
	home := isolatedHomeIn(t, tmp, true)
	logPath := filepath.Join(tmp, "jinna-invocations.log")
	binDir := filepath.Join(tmp, "bin")
	WriteFile(t, filepath.Join(binDir, "jinna"), jinnaConsumerFake)
	if err := os.Chmod(filepath.Join(binDir, "jinna"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"JINNA_FAKE_LOG": logPath,
		"PATH":           binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
	options := Options{Home: home, TmpDir: filepath.Join(tmp, "tmp"), Env: env}

	for _, args := range [][]string{
		{"init", "--no-tui"},
		{"recipe", "add", jinnaPortRecipeID},
		{"sync"},
		{"doctor"},
	} {
		res := RunWith(t, consumer, options, args...)
		if res.Code != 0 {
			t.Fatalf("ai-specs %s exited %d\n--- stdout ---\n%s\n--- stderr ---\n%s",
				strings.Join(args, " "), res.Code, res.Stdout, res.Stderr)
		}
	}

	manifest, err := toml.Parse([]byte(ReadFile(t, filepath.Join(consumer, "ai-specs", "ai-specs.toml"))))
	if err != nil {
		t.Fatal(err)
	}
	recipes, _ := manifest.Table("recipes")
	entry, _ := recipes.Table(jinnaPortRecipeID)
	if enabled, _ := entry.Bool("enabled"); !enabled {
		t.Error("the consumer manifest must enable the jinna recipe")
	}

	if _, err := os.Stat(filepath.Join(consumer, "ai-specs", "recipes", jinnaPortRecipeID, "README.md")); err == nil {
		t.Error("the recipe README is CLI-served, not materialized")
	}
	skill := filepath.Join(CacheProjectDir(t, consumer, home), "resolved-skills", jinnaPortRecipeID, "SKILL.md")
	if info, err := os.Stat(skill); err != nil || !info.Mode().IsRegular() {
		t.Errorf("the Jinna recipe skill was not materialized: %s", skill)
	}

	want := map[string]any{
		".mcp.json": map[string]any{
			"type": "http", "url": "${OPENPROJECT_BASE_URL}/mcp", "timeout": float64(30000),
			"oauth": map[string]any{"clientId": "${OPENPROJECT_OAUTH_CLIENT_ID}", "callbackPort": float64(8787)},
		},
	}
	for rel, wantServer := range want {
		t.Run(rel, func(t *testing.T) {
			server := jinnaConsumerServer(t, filepath.Join(consumer, rel), "mcpServers")
			if !reflect.DeepEqual(server, wantServer) {
				t.Errorf("server = %v, want %v", server, wantServer)
			}
		})
	}
	t.Run("cursor", func(t *testing.T) {
		server := jinnaConsumerServer(t, filepath.Join(consumer, ".cursor", "mcp.json"), "mcpServers")
		if server["url"] != "${env:OPENPROJECT_BASE_URL}/mcp" || server["command"] != nil || server["env"] != nil {
			t.Errorf("cursor server = %v", server)
		}
	})
	t.Run("opencode.json", func(t *testing.T) {
		server := jinnaConsumerServer(t, filepath.Join(consumer, "opencode.json"), "mcp")
		if server["url"] != "{env:OPENPROJECT_BASE_URL}/mcp" || server["command"] != nil || server["environment"] != nil {
			t.Errorf("opencode server = %v", server)
		}
	})

	if logged, _ := os.ReadFile(logPath); len(logged) != 0 {
		t.Errorf("the native lifecycle must never run the jinna CLI, got %q", logged)
	}

	if ReadFile(t, dogfood) != dogfoodBefore {
		t.Error("the isolated consumer flow must not mutate this worktree's manifest")
	}
}

func jinnaConsumerServer(t *testing.T, path, key string) map[string]any {
	t.Helper()
	servers, _ := jinnaConsumerJSON(t, path)[key].(map[string]any)
	server, ok := servers["jinna"].(map[string]any)
	if !ok {
		t.Fatalf("%s has no %s.jinna entry", path, key)
	}
	return server
}
