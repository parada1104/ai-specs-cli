// Ported from tests/test_jinna_consumer_recipe.py: the standalone consumer
// lifecycle (init, recipe add, sync, doctor) materializes the local Jinna MCP and
// keeps the provider passive. The shared lifecycle test only checks the stdout and
// the .mcp.json env keys; the per-runtime file shapes below have no other reader.
package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

const jinnaConsumerFake = `#!/usr/bin/env bash
printf '%s\n' "$1" >> "$JINNA_FAKE_LOG"
if [ "${1:-}" = "version" ]; then
  echo "jinna version 0.1.0"
  exit 0
fi
echo "unexpected jinna invocation: $*" >&2
exit 3
`

var jinnaConsumerEnv = map[string]string{
	"OPENPROJECT_BASE_URL":  "https://openproject.example.com",
	"OPENPROJECT_API_TOKEN": "dummy-token",
	"OPENPROJECT_AUTH":      "basic",
}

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

func TestJinnaConsumerPortStandaloneLifecycleMaterializesLocalJinnaMcp(t *testing.T) {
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
	for key, value := range jinnaConsumerEnv {
		env[key] = value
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

	for _, rel := range []string{".mcp.json", filepath.Join(".cursor", "mcp.json")} {
		t.Run(rel, func(t *testing.T) {
			server := jinnaConsumerServer(t, filepath.Join(consumer, rel), "mcpServers")
			if server["command"] != "jinna" || !slices.Equal(jinnaConsumerStrings(server["args"]), []string{"mcp"}) || server["timeout"] != float64(30000) {
				t.Errorf("server = %v", server)
			}
			envBlock, _ := server["env"].(map[string]any)
			for name := range jinnaConsumerEnv {
				if envBlock[name] != "${"+name+"}" {
					t.Errorf("env[%s] = %v, want ${%s}", name, envBlock[name], name)
				}
			}
		})
	}

	t.Run("opencode.json", func(t *testing.T) {
		server := jinnaConsumerServer(t, filepath.Join(consumer, "opencode.json"), "mcp")
		if !slices.Equal(jinnaConsumerStrings(server["command"]), []string{"jinna", "mcp"}) || server["timeout"] != float64(30000) {
			t.Errorf("server = %v", server)
		}
		envBlock, _ := server["environment"].(map[string]any)
		for name := range jinnaConsumerEnv {
			if envBlock[name] != "{env:"+name+"}" {
				t.Errorf("environment[%s] = %v, want {env:%s}", name, envBlock[name], name)
			}
		}
	})

	logged, _ := os.ReadFile(logPath)
	invocations := strings.Fields(string(logged))
	if len(invocations) == 0 {
		t.Fatal("the fake jinna version check never ran")
	}
	for _, inv := range invocations {
		if inv != "version" {
			t.Errorf("the passive lifecycle must only ask the provider for its version, got %q in %v", inv, invocations)
		}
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

func jinnaConsumerStrings(v any) []string {
	var out []string
	items, _ := v.([]any)
	for _, item := range items {
		s, _ := item.(string)
		out = append(out, s)
	}
	return out
}
