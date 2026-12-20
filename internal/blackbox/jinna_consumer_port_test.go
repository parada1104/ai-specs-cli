// Ported from tests/test_jinna_consumer_recipe.py: the standalone consumer
// lifecycle (init, recipe add, sync, doctor) materializes OpenProject's native
// HTTP MCP with OAuth and never runs a jinna CLI. The shared lifecycle test only
// checks the stdout; the per-runtime file shapes below have no other reader.
package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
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
	_ = os.Remove(filepath.Join(home, "dist"))
	mustMkdir(t, filepath.Join(home, "dist"))
	if err := os.Symlink(binary, filepath.Join(home, "dist", "ai-specs")); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(tmp, "jinna-invocations.log")
	binDir := filepath.Join(tmp, "bin")
	WriteFile(t, filepath.Join(binDir, "jinna"), jinnaConsumerFake)
	if err := os.Chmod(filepath.Join(binDir, "jinna"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(binary, filepath.Join(binDir, "ai-specs")); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"JINNA_FAKE_LOG": logPath,
		"PATH":           binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
	options := Options{Home: home, TmpDir: filepath.Join(tmp, "tmp"), Env: env}

	for _, args := range [][]string{
		{"init", "--no-tui"},
		{"recipe", "add", "tracker-flow"},
		{"recipe", "configure", "tracker-flow", "--set", "provider=jinna"},
	} {
		res := RunWith(t, consumer, options, args...)
		if res.Code != 0 {
			t.Fatalf("ai-specs %s exited %d\n--- stdout ---\n%s\n--- stderr ---\n%s",
				strings.Join(args, " "), res.Code, res.Stdout, res.Stderr)
		}
	}
	manifestPath := filepath.Join(consumer, "ai-specs", "ai-specs.toml")
	for _, args := range [][]string{
		{"sync"},
		{"doctor"},
	} {
		res := RunWith(t, consumer, options, args...)
		if res.Code != 0 {
			t.Fatalf("ai-specs %s exited %d\n--- stdout ---\n%s\n--- stderr ---\n%s",
				strings.Join(args, " "), res.Code, res.Stdout, res.Stderr)
		}
	}

	manifest, err := toml.Parse([]byte(ReadFile(t, manifestPath)))
	if err != nil {
		t.Fatal(err)
	}
	recipes, _ := manifest.Table("recipes")
	entry, _ := recipes.Table("tracker-flow")
	if enabled, _ := entry.Bool("enabled"); !enabled {
		t.Error("the consumer manifest must enable tracker-flow")
	}

	if _, err := os.Stat(filepath.Join(consumer, "ai-specs", "recipes", "tracker-flow", "README.md")); err == nil {
		t.Error("the recipe README is CLI-served, not materialized")
	}
	skill := filepath.Join(CacheProjectDir(t, consumer, home), "resolved-skills", "tracker-flow", "SKILL.md")
	if info, err := os.Stat(skill); err != nil || !info.Mode().IsRegular() {
		t.Errorf("the tracker-flow skill was not materialized: %s", skill)
	}

	t.Run(".mcp.json", func(t *testing.T) {
		// Claude Code registers jinna with `claude mcp add-json`; sync writes no entry.
		jinnaOPWantNoEntry(t, filepath.Join(consumer, ".mcp.json"))
	})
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
