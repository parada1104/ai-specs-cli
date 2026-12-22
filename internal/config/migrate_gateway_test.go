package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gatewayProject writes a manifest (and any other project files) and returns
// the manifest path.
func gatewayProject(t *testing.T, manifest string, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if files == nil {
		files = map[string]string{}
	}
	files["ai-specs/ai-specs.toml"] = "[project]\nname = \"gw\"\n\n" + manifest
	for rel, body := range files {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(root, "ai-specs", "ai-specs.toml")
}

func gatewayMigrate(t *testing.T, path string) (*GatewayMigration, string, error) {
	t.Helper()
	plan, err := MigrateGatewayRecipe(path)
	body, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	return plan, string(body), err
}

const gatewayBare = "[recipes.mcp-gateway]\nenabled = true\n"

func TestMigrateGatewayBareSection(t *testing.T) {
	lockRecord := map[string]string{"ai-specs/.ai-specs.lock": "[mcp.\".mcp.json\"]\ngateway = \"abc\"\n"}
	for name, tc := range map[string]struct {
		manifest string
		files    map[string]string
		old      bool
	}{
		"new project":           {gatewayBare, nil, false},
		"synced: lock record":   {gatewayBare, lockRecord, true},
		"synced: rendered url":  {gatewayBare, map[string]string{".cursor/mcp.json": `{"url": "http://127.0.0.1:4312/mcp"}`}, true},
		"synced: now metamcp":   {gatewayBare, map[string]string{".mcp.json": `{"url": "http://127.0.0.1:12010/metamcp/gw/mcp"}`, "ai-specs/.ai-specs.lock": lockRecord["ai-specs/.ai-specs.lock"]}, false},
		"mode endpoint":         {gatewayBare + "\n[recipes.mcp-gateway.config]\nmode = \"endpoint\"\n", nil, true},
		"recipe add leftover":   {gatewayBare + "\n[recipes.mcp-gateway.config]\nmode = \"endpoint\"\nprovider = \"\"  # REQUIRED\n", nil, false},
		"empty provider, plain": {gatewayBare + "\n[recipes.mcp-gateway.config]\nprovider = \"\"\n", nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			path := gatewayProject(t, tc.manifest, tc.files)
			plan, got, err := gatewayMigrate(t, path)
			if err != nil || plan == nil {
				t.Fatalf("plan=%+v err=%v", plan, err)
			}
			if tc.old {
				if plan.Provider != "executor" || !strings.Contains(got, "[mcp.gateway]\ntype = \"http\"\nurl = \"http://127.0.0.1:4312/mcp\"\n") || strings.Contains(got, "recipes.mcp-gateway") {
					t.Fatalf("provider=%q manifest:\n%s", plan.Provider, got)
				}
			} else if plan.Provider != "" || !strings.Contains(got, "provider = \"metamcp\"\n") || strings.Contains(got, "endpoint") || strings.Contains(got, "[mcp.") {
				t.Fatalf("provider=%q manifest:\n%s", plan.Provider, got)
			}
			if again, after, err := gatewayMigrate(t, path); again != nil || err != nil || after != got {
				t.Fatalf("second run: plan=%+v err=%v", again, err)
			}
		})
	}
}

func TestMigrateGatewayLeavesOtherSectionsAlone(t *testing.T) {
	for name, manifest := range map[string]string{
		"no recipe":   "[recipes.tdd-flow]\nenabled = true\n",
		"disabled":    "[recipes.mcp-gateway]\nenabled = false\n\n[recipes.mcp-gateway.config]\nprovider = \"composio\"\n",
		"metamcp":     gatewayBare + "\n[recipes.mcp-gateway.config]\nprovider = \"metamcp\"\n",
		"managed":     gatewayBare + "\n[recipes.mcp-gateway.config]\nmode = \"managed\"\n",
		"never valid": gatewayBare + "\n[recipes.mcp-gateway.config]\nmode = \"managed\"\nprovider = \"composio\"\n",
		"unknown":     gatewayBare + "\n[recipes.mcp-gateway.config]\nprovider = \"nope\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := gatewayProject(t, manifest, nil)
			before, _ := os.ReadFile(path)
			plan, got, err := gatewayMigrate(t, path)
			if plan != nil || err != nil || got != string(before) {
				t.Fatalf("plan=%+v err=%v manifest:\n%s", plan, err, got)
			}
		})
	}
}

func TestMigrateGatewayKeepsCommentsAndUnrelatedBytes(t *testing.T) {
	path := gatewayProject(t, `# docs
[mcp.docs]
url  =  "https://docs.example/mcp"

# why the gateway
[recipes.mcp-gateway]
enabled = true

[recipes.mcp-gateway.config]
# token from the team vault
provider = "composio"
auth_env = "K"

# next section
[recipes.tdd-flow]
enabled = true

[[bindings]]
capability = "x"
recipe = "mcp-gateway"

[[bindings]]
capability = "tracker"
recipe = "tracker-flow"
`, nil)
	plan, got, err := gatewayMigrate(t, path)
	want := `[project]
name = "gw"

# docs
[mcp.docs]
url  =  "https://docs.example/mcp"

# why the gateway
[mcp.gateway]
type = "http"
url = "https://connect.composio.dev/mcp"
headers = { x-consumer-api-key = "${K}" }

# token from the team vault

# next section
[recipes.tdd-flow]
enabled = true

[[bindings]]
capability = "tracker"
recipe = "tracker-flow"
`
	if err != nil || plan == nil || got != want {
		t.Fatalf("err=%v manifest:\n%s\nwant:\n%s", err, got, want)
	}
}

func TestMigrateGatewayDeclaredEntryWins(t *testing.T) {
	path := gatewayProject(t, "[mcp.gateway]\ncommand = \"mine\"\n\n"+gatewayBare+"\n[recipes.mcp-gateway.config]\nprovider = \"composio\"\n", nil)
	plan, got, err := gatewayMigrate(t, path)
	if err != nil || plan == nil || !plan.Declared || strings.Contains(got, "composio") || strings.Contains(got, "recipes") || !strings.Contains(got, "command = \"mine\"") {
		t.Fatalf("plan=%+v err=%v manifest:\n%s", plan, err, got)
	}
}

func TestMigrateGatewayRefusesWithoutLosingData(t *testing.T) {
	for name, tc := range map[string]struct{ manifest, want string }{
		"custom without url": {gatewayBare + "\n[recipes.mcp-gateway.config]\nprovider = \"custom\"\n", "has no url"},
		"inline config":      {"[recipes]\nmcp-gateway = { enabled = true, config = { provider = \"composio\" } }\n", "by hand"},
	} {
		t.Run(name, func(t *testing.T) {
			path := gatewayProject(t, tc.manifest, nil)
			before, _ := os.ReadFile(path)
			plan, got, err := gatewayMigrate(t, path)
			if plan != nil || err == nil || !strings.Contains(err.Error(), tc.want) || got != string(before) {
				t.Fatalf("plan=%+v err=%v", plan, err)
			}
		})
	}
}

// An own [mcp.gateway] leaves the same lock record a v1.0.0 executor did, so
// the record proves nothing: sync neither removes the section nor enables it.
func TestMigrateGatewayOwnEntryIsNotAnExecutor(t *testing.T) {
	const own = "[mcp.gateway]\ntype = \"http\"\nurl = \"https://mine.example/mcp\"\n\n"
	section := gatewayBare + "\n[recipes.mcp-gateway.config]\nauth_env = \"GW_KEY\"\n"
	lockRecord := "[mcp.\".mcp.json\"]\ngateway = \"abc\"\n"
	path := gatewayProject(t, own+section, map[string]string{
		"ai-specs/.ai-specs.lock": lockRecord, ".mcp.json": `{"url": "https://mine.example/mcp"}`,
	})
	before, _ := os.ReadFile(path)
	plan, got, err := gatewayMigrate(t, path)
	if err != nil || plan == nil || !plan.Undecided || plan.Provider != "" || got != string(before) {
		t.Fatalf("plan=%+v err=%v manifest:\n%s", plan, err, got)
	}
	if strings.Contains(plan.Content, "recipes.mcp-gateway") || !strings.Contains(plan.Content, "mine.example") {
		t.Fatalf("effective manifest:\n%s", plan.Content)
	}

	// The executor URL in a rendered config is proof.
	path = gatewayProject(t, own+section, map[string]string{".mcp.json": `{"url": "http://127.0.0.1:4312/mcp"}`})
	if plan, _, err = gatewayMigrate(t, path); err != nil || plan == nil || plan.Provider != "executor" || plan.Undecided {
		t.Fatalf("plan=%+v err=%v", plan, err)
	}
}
