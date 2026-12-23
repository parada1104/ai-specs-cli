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

// openProjectRecipeFakeHome copies tracker-flow and mcp-gateway catalog
// recipes into a fresh AI-Specs home. No provider binary is staged: the folded
// jinna preset inside tracker-flow must not need one.
func openProjectRecipeFakeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, id := range []string{"tracker-flow", "mcp-gateway"} {
		src := filepath.Join("..", "..", "catalog", "recipes", id)
		dst := filepath.Join(home, "catalog", "recipes", id)
		if err := copyTreeForOpenProject(src, dst); err != nil {
			t.Fatalf("copy %s recipe: %v", id, err)
		}
	}
	t.Setenv("PATH", t.TempDir())
	return home
}

func copyTreeForOpenProject(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode())
	})
}

func openProjectMaterialize(t *testing.T, home, manifestBody string) (MaterializeResult, string, string, error) {
	t.Helper()
	root := t.TempDir()
	tomlPath := filepath.Join(root, "ai-specs", "ai-specs.toml")
	if err := os.MkdirAll(filepath.Dir(tomlPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tomlPath, []byte(manifestBody), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(t.TempDir(), "recipe-mcp.json")
	var stdout, stderr bytes.Buffer
	res, err := MaterializeRecipes(MaterializeRequest{
		ProjectRoot:  root,
		AISpecsHome:  home,
		RecipeMCPOut: &outPath,
		Stdout:       &stdout,
		Stderr:       &stderr,
	})
	return res, stdout.String(), stderr.String(), err
}

const openProjectPresetJSON = `{
  "type": "http",
  "url": "${OPENPROJECT_BASE_URL}/mcp",
  "timeout": 30000,
  "env": {
    "OPENPROJECT_BASE_URL": "$OPENPROJECT_BASE_URL",
    "OPENPROJECT_OAUTH_CLIENT_ID": "$OPENPROJECT_OAUTH_CLIENT_ID",
    "OPENPROJECT_OAUTH_CLIENT_SECRET": "$OPENPROJECT_OAUTH_CLIENT_SECRET"
  },
  "oauth": {
    "client_id": "$OPENPROJECT_OAUTH_CLIENT_ID",
    "client_secret": "$OPENPROJECT_OAUTH_CLIENT_SECRET",
    "scope": "mcp",
    "redirect_uri": "http://localhost:8787/callback"
  }
}`

func openProjectServers(t *testing.T, doc string) map[string]any {
	t.Helper()
	var parsed map[string]any
	if err := json.Unmarshal([]byte(doc), &parsed); err != nil {
		t.Fatalf("parse recipe-mcp json: %v\n%s", err, doc)
	}
	return parsed
}

func TestOpenProjectRecipeRendersNativeHTTPPreset(t *testing.T) {
	home := openProjectRecipeFakeHome(t)
	res, _, stderr, err := openProjectMaterialize(t, home,
		"[project]\nname = 'openproject-test'\n\n[recipes.tracker-flow]\nenabled = true\n\n[recipes.tracker-flow.config]\nprovider = 'jinna'\n")
	if err != nil {
		t.Fatalf("materialize failed: %v\nstderr: %s", err, stderr)
	}
	if strings.Contains(stderr, "provider jinna") {
		t.Fatalf("the native recipe must not look for a local provider, stderr = %q", stderr)
	}
	servers := openProjectServers(t, res.RecipeMCPDocument)
	var want map[string]any
	if err := json.Unmarshal([]byte(openProjectPresetJSON), &want); err != nil {
		t.Fatal(err)
	}
	if len(servers) != 1 || !reflect.DeepEqual(servers["jinna"], want) {
		t.Fatalf("servers = %v, want only jinna = %v", servers, want)
	}
}

// The OAuth client secret is sent when it has a value and is never missed when it
// has none; the client ID is still required.
func TestOpenProjectRecipeLaunchesWithoutTheClientSecret(t *testing.T) {
	home := openProjectRecipeFakeHome(t)
	const id, secret = "OPENPROJECT_OAUTH_CLIENT_ID", "OPENPROJECT_OAUTH_CLIENT_SECRET"
	for name, tc := range map[string]struct {
		id, secret string
		missing    []string
	}{
		"public client":       {"cid", "", nil},
		"confidential client": {"cid", "csec", nil},
		"no client ID":        {"", "", []string{id}},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			spineWrite(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
				"[recipes.tracker-flow]\nenabled = true\n\n[recipes.tracker-flow.config]\nprovider = 'jinna'\n", 0o644)
			t.Setenv("OPENPROJECT_BASE_URL", "https://op.example.test")
			t.Setenv(id, tc.id)
			t.Setenv(secret, tc.secret)
			launch, err := ResolveMCPLaunch(root, home, "jinna")
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(launch.Missing, tc.missing) {
				t.Errorf("missing = %v, want %v", launch.Missing, tc.missing)
			}
			if launch.OAuth == nil || launch.OAuth.ClientID != tc.id || launch.OAuth.ClientSecret != tc.secret || launch.OAuth.SecretVariable != secret {
				t.Errorf("oauth = %+v", launch.OAuth)
			}
		})
	}
}

// A manifest written before the native recipe still carries the retired mode
// key; sync ignores it and renders the one native entry.
func TestOpenProjectRecipeIgnoresStaleModeKey(t *testing.T) {
	var want map[string]any
	if err := json.Unmarshal([]byte(openProjectPresetJSON), &want); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"local", "remote", "both"} {
		t.Run(mode, func(t *testing.T) {
			home := openProjectRecipeFakeHome(t)
			res, _, stderr, err := openProjectMaterialize(t, home, "[project]\nname = 'openproject-test'\n\n"+
				"[recipes.tracker-flow]\nenabled = true\n\n[recipes.tracker-flow.config]\nprovider = 'jinna'\nmode = '"+mode+"'\n")
			if err != nil {
				t.Fatalf("stale mode = %q must still sync: %v\nstderr: %s", mode, err, stderr)
			}
			servers := openProjectServers(t, res.RecipeMCPDocument)
			if len(servers) != 1 || !reflect.DeepEqual(servers["jinna"], want) {
				t.Fatalf("servers = %v, want only the native jinna preset", servers)
			}
		})
	}
}

// A server whose preset carries an oauth block cannot be registered in the
// managed MetaMCP gateway: a per-user interactive login cannot run there, and an
// unauthenticated registration is wrong. It bypasses the gateway and renders
// directly in each runtime exactly as in unmanaged mode, with one warning. A
// previously registered owned row for it is removed on the next sync.
func TestOpenProjectRecipeManagedGatewayBypassesOAuthServer(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	home := openProjectRecipeFakeHome(t)
	t.Setenv("OPENPROJECT_BASE_URL", "https://jinna.nnodes.com/")
	t.Setenv("OPENPROJECT_OAUTH_CLIENT_ID", "placeholder-client-id")
	t.Setenv("OPENPROJECT_OAUTH_CLIENT_SECRET", "placeholder-client-secret")
	// A row a previous sync registered through the gateway, owned by this project.
	fake.seedServer("jinna-app-jinna", gatewayOwnerMarker("jinna-app"))

	manifest := `[project]
name = 'Jinna App'

[recipes.tracker-flow]
enabled = true

[recipes.tracker-flow.config]
provider = 'jinna'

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

	t.Run("not registered in the gateway", func(t *testing.T) {
		if srv := fake.server("jinna-app-jinna"); srv != nil {
			t.Errorf("the OAuth server must not be a gateway registration, got %v", srv)
		}
		if strings.Contains(stderr, "created server jinna-app-jinna") {
			t.Errorf("the OAuth server must not be created in the gateway, stderr = %q", stderr)
		}
	})

	t.Run("rendered directly with its oauth block declared", func(t *testing.T) {
		servers := openProjectServers(t, res.RecipeMCPDocument)
		var want map[string]any
		if err := json.Unmarshal([]byte(openProjectPresetJSON), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(servers["jinna"], want) {
			t.Errorf("runtime jinna = %v, want the unmanaged preset %v", servers["jinna"], want)
		}
	})

	t.Run("per-runtime shape matches unmanaged mode", func(t *testing.T) {
		unmanaged, _, ustderr, err := openProjectMaterialize(t, home,
			"[project]\nname = 'Jinna App'\n\n[recipes.tracker-flow]\nenabled = true\n\n[recipes.tracker-flow.config]\nprovider = 'jinna'\n")
		if err != nil {
			t.Fatalf("unmanaged materialize failed: %v\nstderr: %s", err, ustderr)
		}
		parsed, err := mcpParseJSONOrdered([]byte(res.RecipeMCPDocument))
		if err != nil {
			t.Fatal(err)
		}
		launched := mcpLaunchServers(parsed.(*mcpObj), "/project", "")
		for _, agent := range []string{"claude", "codex", "cursor", "opencode", "omp", "pi"} {
			got := openProjectAgentJinna(t, res.RecipeMCPDocument, agent)
			want := openProjectAgentJinna(t, unmanaged.RecipeMCPDocument, agent)
			if got != want {
				t.Errorf("%s: managed bypass rendered\n%s\nwant unmanaged\n%s", agent, got, want)
			}
			if !mcpTranslateServers(agent, launched).has("jinna") {
				t.Errorf("%s must receive the OAuth server", agent)
			}
		}
	})

	t.Run("warns once, naming the server", func(t *testing.T) {
		want := "mcp-gateway: server 'jinna' uses OAuth; rendered directly in each runtime, not through the gateway"
		if n := strings.Count(stderr, want); n != 1 {
			t.Errorf("warning count = %d, want 1; stderr = %q", n, stderr)
		}
	})

	t.Run("stale owned gateway row is removed", func(t *testing.T) {
		if srv := fake.server("jinna-app-jinna"); srv != nil {
			t.Errorf("the owned row from the previous sync must be deleted, got %v", srv)
		}
	})
}

// openProjectAgentJinna renders the jinna entry the way one runtime writes it.
func openProjectAgentJinna(t *testing.T, doc, agent string) string {
	t.Helper()
	parsed, err := mcpParseJSONOrdered([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	servers := parsed.(*mcpObj)
	translated := mcpTranslateServers(agent, mcpLaunchServers(servers, "/project", ""))
	cfg, ok := translated.vals["jinna"].(*mcpObj)
	if !ok {
		t.Fatalf("%s: no jinna entry in %s", agent, doc)
	}
	out, err := mcpJSONDumpsIndent2(mcpSlimConfigForWrite(cfg))
	if err != nil {
		t.Fatal(err)
	}
	return out
}
