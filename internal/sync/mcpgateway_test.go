package sync

// mcp-gateway recipe: MetaMCP is the only provider. A project still declaring a
// retired one renders, before and after the manifest migration, exactly what
// v1.0.0 rendered (testdata/gateway_retired, produced by the v1.0.0 binary),
// except that an entry with a credential is started through `ai-specs mcp run`,
// which must reach the same URL with the same header.

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/toml"
)

const gatewayRecipeTOML = "../../catalog/recipes/mcp-gateway/recipe.toml"

func gatewayManifest(t *testing.T, body string) *toml.Table {
	t.Helper()
	m, err := toml.Parse([]byte("[project]\nname = 'gw'\n" + body))
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	return m
}

var gatewayGoldenTargets = []struct{ agent, file, target, key string }{
	{"claude", "claude.json", ".mcp.json", "mcpServers"},
	{"cursor", "cursor.json", ".cursor/mcp.json", "mcpServers"},
	{"opencode", "opencode.golden.json", "opencode.json", "mcp"},
	{"codex", "codex.toml", ".codex/config.toml", "mcp_servers"},
}

func assertGatewayGolden(t *testing.T, tomlPath, recipeMCP, golden string) {
	t.Helper()
	root := filepath.Dir(filepath.Dir(tomlPath))
	for _, tc := range gatewayGoldenTargets {
		target := filepath.Join(root, tc.target)
		_ = os.Remove(target)
		var stderr bytes.Buffer
		if rc := RenderMCPFile(tomlPath, tc.agent, target, tc.key, RenderMCPOptions{RecipeMCPPath: recipeMCP}, io.Discard, &stderr); rc != 0 {
			t.Fatalf("%s: rc=%d %s", tc.agent, rc, stderr.String())
		}
		got, _ := os.ReadFile(target)
		want, err := os.ReadFile(filepath.Join(golden, tc.file))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("%s differs from v1.0.0:\n%s\nwant:\n%s", tc.file, got, want)
		}
	}
}

// assertGatewayLaunched checks that every agent starts the connection through
// ai-specs and that it resolves to what v1.0.0 wrote into claude.json.
func assertGatewayLaunched(t *testing.T, tomlPath, recipeMCP, golden string) {
	t.Helper()
	root := filepath.Dir(filepath.Dir(tomlPath))
	raw, err := os.ReadFile(filepath.Join(golden, "claude.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v100 struct {
		MCPServers map[string]struct {
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &v100); err != nil {
		t.Fatal(err)
	}
	name := "gateway"
	if _, ok := v100.MCPServers[name]; !ok {
		name = "composio.tools"
	}
	want := v100.MCPServers[name]
	const placeholder = "test-placeholder-value"
	for header, value := range want.Headers {
		variable := value[strings.Index(value, "${")+2 : len(value)-1]
		t.Setenv(variable, placeholder)
		want.Headers[header] = strings.ReplaceAll(value, "${"+variable+"}", placeholder)
	}
	home, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	launch, err := ResolveMCPLaunch(root, home, name)
	if err != nil || launch.URL != want.URL || !reflect.DeepEqual(launch.Headers, want.Headers) {
		t.Fatalf("launch = %q (%d headers) err=%v, want v1.0.0's %q", launch.URL, len(launch.Headers), err, want.URL)
	}
	for _, tc := range gatewayGoldenTargets {
		target := filepath.Join(root, tc.target)
		_ = os.Remove(target)
		var stderr bytes.Buffer
		if rc := RenderMCPFile(tomlPath, tc.agent, target, tc.key, RenderMCPOptions{RecipeMCPPath: recipeMCP}, io.Discard, &stderr); rc != 0 {
			t.Fatalf("%s: rc=%d %s", tc.agent, rc, stderr.String())
		}
		body, _ := os.ReadFile(target)
		got := string(body)
		if strings.Contains(got, want.URL) || strings.Contains(got, placeholder) || !strings.Contains(got, "https://docs.example/mcp") ||
			!regexp.MustCompile(`"mcp",\s*"run",\s*"`+regexp.QuoteMeta(name)+`"`).MatchString(got) {
			t.Errorf("%s does not start the gateway through ai-specs:\n%s", tc.target, got)
		}
	}
}

func TestGatewayRetiredProvidersRenderLikeV100(t *testing.T) {
	for _, name := range []string{"executor", "executor-cloud", "composio", "custom", "old-default"} {
		t.Run(name, func(t *testing.T) {
			golden := filepath.Join("testdata", "gateway_retired", name)
			assertGateway := assertGatewayLaunched
			if name == "old-default" { // no credential: nothing to load, so the URL stays in the config
				assertGateway = assertGatewayGolden
			}
			source, err := os.ReadFile(filepath.Join(golden, "ai-specs.toml"))
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "ai-specs", "ai-specs.toml")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, source, 0o644); err != nil {
				t.Fatal(err)
			}

			// Before the migration: paths that never write compute it in memory.
			manifest, retired, err := gatewayEffectiveManifest(path)
			if err != nil || retired == nil || gatewayManagedActive(manifest) {
				t.Fatalf("retired=%+v err=%v", retired, err)
			}
			merged := newMCPObj()
			applyRetiredGateway(merged, retired, io.Discard)
			doc, err := mcpJSONDumpsIndent2(merged)
			if err != nil {
				t.Fatal(err)
			}
			recipeMCP := filepath.Join(t.TempDir(), "recipe-mcp.json")
			if err := os.WriteFile(recipeMCP, []byte(doc), 0o644); err != nil {
				t.Fatal(err)
			}
			assertGateway(t, path, recipeMCP, golden)

			// After it: the manifest entry alone.
			plan, err := config.MigrateGatewayRecipe(path)
			if err != nil || plan == nil {
				t.Fatalf("plan=%+v err=%v", plan, err)
			}
			assertGateway(t, path, "", golden)
			if again, err := config.MigrateGatewayRecipe(path); err != nil || again != nil {
				t.Fatalf("second run: plan=%+v err=%v", again, err)
			}
			if cfg := GatewayManagedConfigFor(filepath.Dir(filepath.Dir(path))); cfg.Active || cfg.Invalid != "" {
				t.Fatalf("migrated project: %+v", cfg)
			}
		})
	}
}

func TestGatewayRecipeConfigShape(t *testing.T) {
	recipe, err := schema.LoadRecipeToml(gatewayRecipeTOML)
	if err != nil {
		t.Fatalf("load recipe: %v", err)
	}
	fields := recipe.ConfigSchema.Fields
	want := []string{"admin_email_env", "admin_password_env", "auth_env", "image", "mode", "provider", "runtime", "server_name", "url"}
	got := make([]string, 0, len(fields))
	for name := range fields {
		got = append(got, name)
	}
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("config fields = %v, want %v", got, want)
	}
	for name, only := range map[string]string{"mode": "managed", "provider": "metamcp"} {
		f := fields[name]
		if f == nil || f.Required || f.Default != only || !reflect.DeepEqual(f.Enum, []string{only}) {
			t.Fatalf("%s field = %+v, want optional, only %q", name, f, only)
		}
	}
	if rt := fields["runtime"]; rt == nil || rt.Default != "container" || rt.Validation == nil {
		t.Fatalf("runtime field = %+v", rt)
	}
	for _, name := range []string{"admin_email_env", "admin_password_env"} {
		f := fields[name]
		if f == nil || f.Required || f.Default == nil || f.Validation == nil || !strings.Contains(f.HelpText, "ai-specs credentials") {
			t.Fatalf("%s field = %+v, want optional with a default, a name regex and the credentials store help", name, f)
		}
	}
	if f := fields["auth_env"]; f == nil || f.Validation == nil || !strings.Contains(f.HelpText, "ai-specs.env") {
		t.Fatalf("auth_env must validate a name and point at ai-specs.env: %+v", f)
	}
	for values, binaries := range map[string]string{"": "docker", "container": "docker", "local": "node pnpm", "remote": ""} {
		cfg := map[string]any{}
		if values != "" {
			cfg["runtime"] = values
		}
		var names []string
		for _, dep := range recipe.CliDepsFor(cfg) {
			names = append(names, dep.Binary)
		}
		if got := strings.Join(names, " "); got != binaries {
			t.Fatalf("runtime %q deps = %q, want %q", values, got, binaries)
		}
	}
}

func TestGatewayRetiredEntryYieldsToTheManifest(t *testing.T) {
	merged := mcpReadServers(gatewayManifest(t, "\n[mcp.gateway]\ncommand = 'mine'\n"))
	applyRetiredGateway(merged, &config.GatewayMigration{Provider: "composio", ServerName: "gateway", URL: "https://x/mcp"}, io.Discard)
	entry, _ := merged.vals["gateway"].(*mcpObj)
	if entry == nil || entry.has("url") {
		t.Fatalf("manifest entry was touched: %v", merged.vals)
	}
}
