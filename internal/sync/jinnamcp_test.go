package sync

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/schema"
)

const jinnaRecipeTOML = "../../catalog/recipes/jinna-mcp-recipe/recipe.toml"

func jinnaFakeHome(t *testing.T, withBinary bool) string {
	t.Helper()
	home := t.TempDir()
	srcDir := filepath.Join("..", "..", "catalog", "recipes", "jinna-mcp-recipe")
	dstDir := filepath.Join(home, "catalog", "recipes", "jinna-mcp-recipe")
	if err := copyDirRecursive(srcDir, dstDir); err != nil {
		t.Fatalf("copy jinna recipe: %v", err)
	}
	gwSrc := filepath.Join("..", "..", "catalog", "recipes", "mcp-gateway")
	gwDst := filepath.Join(home, "catalog", "recipes", "mcp-gateway")
	if err := copyDirRecursive(gwSrc, gwDst); err != nil {
		t.Fatalf("copy mcp-gateway recipe: %v", err)
	}
	if withBinary {
		binDir := t.TempDir()
		binPath := filepath.Join(binDir, "jinna")
		script := "#!/bin/sh\nif [ \"$1\" = \"version\" ]; then echo \"jinna 0.2.0\"; exit 0; fi\nexit 0\n"
		if err := os.WriteFile(binPath, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	} else {
		t.Setenv("PATH", t.TempDir())
	}
	return home
}

func copyDirRecursive(src, dst string) error {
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

func jinnaMaterialize(t *testing.T, home, manifestBody string) (MaterializeResult, string, string, error) {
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

func parseRecipeMCPDoc(t *testing.T, doc string) map[string]map[string]any {
	t.Helper()
	var parsed map[string]map[string]any
	if err := json.Unmarshal([]byte(doc), &parsed); err != nil {
		t.Fatalf("parse recipe-mcp json: %v\n%s", err, doc)
	}
	return parsed
}

func TestJinnaRecipeConfigSchemaHasMode(t *testing.T) {
	recipe, err := schema.LoadRecipeToml(jinnaRecipeTOML)
	if err != nil {
		t.Fatalf("load jinna recipe: %v", err)
	}
	if recipe.ConfigSchema == nil {
		t.Fatalf("jinna-mcp-recipe must declare [config.mode]")
	}
	mode := recipe.ConfigSchema.Fields["mode"]
	if mode == nil || mode.Required || mode.Default != "local" || !reflect.DeepEqual(mode.Enum, []string{"local", "remote", "both"}) {
		t.Fatalf("mode field = %+v, want optional string default 'local' enum [local remote both]", mode)
	}
}

func TestJinnaRecipeModes(t *testing.T) {
	t.Run("default and explicit local keep only local stdio server", func(t *testing.T) {
		home := jinnaFakeHome(t, true)
		for _, cfg := range []string{"", "\n[recipes.jinna-mcp-recipe.config]\nmode = 'local'\n"} {
			manifest := "[project]\nname = 'jinna-test'\n\n[recipes.jinna-mcp-recipe]\nenabled = true\n" + cfg
			res, _, stderr, err := jinnaMaterialize(t, home, manifest)
			if err != nil {
				t.Fatalf("materialize failed: %v\nstderr: %s", err, stderr)
			}
			servers := parseRecipeMCPDoc(t, res.RecipeMCPDocument)
			if len(servers) != 1 || servers["jinna"] == nil || servers["jinna-remote"] != nil {
				t.Fatalf("servers = %v, want only jinna", servers)
			}
			if _, leaked := servers["jinna"]["env_optional"]; leaked {
				t.Fatalf("env_optional leaked into recipe-mcp.json: %v", servers["jinna"])
			}
			if servers["jinna"]["command"] != "jinna" {
				t.Fatalf("jinna command = %v, want jinna", servers["jinna"]["command"])
			}
		}
	})

	t.Run("remote registers only jinna-remote http without requiring local binary", func(t *testing.T) {
		home := jinnaFakeHome(t, false)
		manifest := `[project]
name = 'jinna-test'

[recipes.jinna-mcp-recipe]
enabled = true

[recipes.jinna-mcp-recipe.config]
mode = 'remote'
`
		res, _, stderr, err := jinnaMaterialize(t, home, manifest)
		if err != nil {
			t.Fatalf("materialize failed: %v\nstderr: %s", err, stderr)
		}
		if strings.Contains(stderr, "provider jinna") {
			t.Fatalf("remote mode must not warn about missing local jinna binary, stderr = %q", stderr)
		}
		servers := parseRecipeMCPDoc(t, res.RecipeMCPDocument)
		if len(servers) != 1 || servers["jinna-remote"] == nil {
			t.Fatalf("servers = %v, want only jinna-remote", servers)
		}
		remote := servers["jinna-remote"]
		if remote["type"] != "http" || remote["url"] != "${OPENPROJECT_BASE_URL}/mcp" {
			t.Fatalf("jinna-remote = %v", remote)
		}
		wantHeaders := map[string]any{"Authorization": "Bearer ${OPENPROJECT_API_TOKEN}"}
		if !reflect.DeepEqual(remote["headers"], wantHeaders) {
			t.Fatalf("jinna-remote headers = %v, want %v", remote["headers"], wantHeaders)
		}
	})

	t.Run("both registers jinna and jinna-remote explicitly", func(t *testing.T) {
		home := jinnaFakeHome(t, true)
		manifest := `[project]
name = 'jinna-test'

[recipes.jinna-mcp-recipe]
enabled = true

[recipes.jinna-mcp-recipe.config]
mode = 'both'
`
		res, _, stderr, err := jinnaMaterialize(t, home, manifest)
		if err != nil {
			t.Fatalf("materialize failed: %v\nstderr: %s", err, stderr)
		}
		servers := parseRecipeMCPDoc(t, res.RecipeMCPDocument)
		if len(servers) != 2 || servers["jinna"] == nil || servers["jinna-remote"] == nil {
			t.Fatalf("servers = %v, want both jinna and jinna-remote", servers)
		}
		if servers["jinna"]["command"] != "jinna" {
			t.Fatalf("jinna = %v", servers["jinna"])
		}
		if servers["jinna-remote"]["type"] != "http" || servers["jinna-remote"]["url"] != "${OPENPROJECT_BASE_URL}/mcp" {
			t.Fatalf("jinna-remote = %v", servers["jinna-remote"])
		}
	})

	t.Run("invalid mode fails cleanly", func(t *testing.T) {
		home := jinnaFakeHome(t, false)
		manifest := `[project]
name = 'jinna-test'

[recipes.jinna-mcp-recipe]
enabled = true

[recipes.jinna-mcp-recipe.config]
mode = 'proxy'
`
		_, _, _, err := jinnaMaterialize(t, home, manifest)
		if err == nil || !strings.Contains(err.Error(), "jinna-mcp-recipe") {
			t.Fatalf("error = %v, want jinna-mcp-recipe mode validation error", err)
		}
	})

	t.Run("remote mode preserves user manifest jinna and yields to manifest jinna-remote", func(t *testing.T) {
		home := jinnaFakeHome(t, false)
		manifest := `[project]
name = 'jinna-test'

[mcp.jinna]
command = 'custom-local'

[mcp.jinna-remote]
type = 'http'
url = 'https://custom.example/mcp'

[recipes.jinna-mcp-recipe]
enabled = true

[recipes.jinna-mcp-recipe.config]
mode = 'remote'
`
		res, _, stderr, err := jinnaMaterialize(t, home, manifest)
		if err != nil {
			t.Fatalf("materialize failed: %v\nstderr: %s", err, stderr)
		}
		servers := parseRecipeMCPDoc(t, res.RecipeMCPDocument)
		if servers["jinna"]["command"] != "custom-local" {
			t.Fatalf("manifest jinna overwritten: %v", servers["jinna"])
		}
		if servers["jinna-remote"]["url"] != "https://custom.example/mcp" {
			t.Fatalf("manifest jinna-remote overwritten: %v", servers["jinna-remote"])
		}
		if !strings.Contains(stderr, "jinna-remote") || !strings.Contains(stderr, "manifest wins") {
			t.Fatalf("expected jinna-remote manifest-wins warning, stderr = %q", stderr)
		}
		if strings.Contains(stderr, "mcp.id='jinna'") {
			t.Fatalf("remote mode must not merge local jinna preset, stderr = %q", stderr)
		}
	})

	t.Run("both mode integrates with managed MetaMCP resolving http and omitting missing env_optional", func(t *testing.T) {
		fake := newFakeMetaMCP(t)
		managedEnv(t)
		home := jinnaFakeHome(t, true)
		t.Setenv("OPENPROJECT_BASE_URL", "https://jinna.nnodes.com")
		t.Setenv("OPENPROJECT_API_TOKEN", "op-secret-tok")
		t.Setenv("OPENPROJECT_AUTH", "")

		root := t.TempDir()
		tomlPath := filepath.Join(root, "ai-specs", "ai-specs.toml")
		if err := os.MkdirAll(filepath.Dir(tomlPath), 0o755); err != nil {
			t.Fatal(err)
		}
		manifest := `[project]
name = 'Jinna App'

[recipes.jinna-mcp-recipe]
enabled = true

[recipes.jinna-mcp-recipe.config]
mode = 'both'

[recipes.mcp-gateway]
enabled = true

[recipes.mcp-gateway.config]
mode = 'managed'
provider = 'metamcp'
runtime = 'local'
url = '` + fake.srv.URL + `'
auth_env = 'GW_KEY'
`
		if err := os.WriteFile(tomlPath, []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		outPath := filepath.Join(t.TempDir(), "recipe-mcp.json")
		var stdout, stderr bytes.Buffer
		_, err := MaterializeRecipes(MaterializeRequest{
			ProjectRoot:  root,
			AISpecsHome:  home,
			RecipeMCPOut: &outPath,
			Stdout:       &stdout,
			Stderr:       &stderr,
		})
		if err != nil {
			t.Fatalf("materialize failed: %v\nstderr: %s", err, stderr.String())
		}
		localSrv := fake.server("jinna-app-jinna")
		if localSrv == nil || localSrv["type"] != "STDIO" {
			t.Fatalf("local server = %v", localSrv)
		}
		localEnv, _ := localSrv["env"].(map[string]any)
		if _, hasAuth := localEnv["OPENPROJECT_AUTH"]; hasAuth {
			t.Fatalf("unset optional OPENPROJECT_AUTH must be omitted from MetaMCP env, got %v", localEnv)
		}
		if localEnv["OPENPROJECT_BASE_URL"] != "https://jinna.nnodes.com" || localEnv["OPENPROJECT_API_TOKEN"] != "op-secret-tok" {
			t.Fatalf("localEnv = %v", localEnv)
		}
		remoteSrv := fake.server("jinna-app-jinna-remote")
		if remoteSrv == nil || remoteSrv["type"] != "STREAMABLE_HTTP" || remoteSrv["url"] != "https://jinna.nnodes.com/mcp" {
			t.Fatalf("remote server = %v", remoteSrv)
		}
		if !reflect.DeepEqual(remoteSrv["headers"], map[string]any{"Authorization": "Bearer op-secret-tok"}) {
			t.Fatalf("remote headers = %v", remoteSrv["headers"])
		}
		if strings.Contains(stderr.String(), "OPENPROJECT_AUTH") || strings.Contains(stdout.String()+stderr.String(), "op-secret-tok") {
			t.Fatalf("unexpected warning or secret leak:\nstdout: %s\nstderr: %s", stdout.String(), stderr.String())
		}
	})
}

func TestJinnaRecipeManagedTrailingSlashNormalization(t *testing.T) {
	for _, tc := range []struct {
		mode       string
		withBinary bool
	}{
		{mode: "remote", withBinary: false},
		{mode: "both", withBinary: true},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			fake := newFakeMetaMCP(t)
			managedEnv(t)
			home := jinnaFakeHome(t, tc.withBinary)
			t.Setenv("OPENPROJECT_BASE_URL", "https://jinna.nnodes.com/")
			t.Setenv("OPENPROJECT_API_TOKEN", "op-secret-tok")
			t.Setenv("OPENPROJECT_AUTH", "")

			root := t.TempDir()
			tomlPath := filepath.Join(root, "ai-specs", "ai-specs.toml")
			if err := os.MkdirAll(filepath.Dir(tomlPath), 0o755); err != nil {
				t.Fatal(err)
			}
			manifest := `[project]
name = 'Jinna App'

[recipes.jinna-mcp-recipe]
enabled = true

[recipes.jinna-mcp-recipe.config]
mode = '` + tc.mode + `'

[recipes.mcp-gateway]
enabled = true

[recipes.mcp-gateway.config]
mode = 'managed'
provider = 'metamcp'
runtime = 'local'
url = '` + fake.srv.URL + `'
auth_env = 'GW_KEY'
`
			if err := os.WriteFile(tomlPath, []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			outPath := filepath.Join(t.TempDir(), "recipe-mcp.json")
			var stdout, stderr bytes.Buffer
			_, err := MaterializeRecipes(MaterializeRequest{
				ProjectRoot:  root,
				AISpecsHome:  home,
				RecipeMCPOut: &outPath,
				Stdout:       &stdout,
				Stderr:       &stderr,
			})
			if err != nil {
				t.Fatalf("materialize failed: %v\nstderr: %s", err, stderr.String())
			}
			remoteSrv := fake.server("jinna-app-jinna-remote")
			if remoteSrv == nil || remoteSrv["type"] != "STREAMABLE_HTTP" {
				t.Fatalf("remote server = %v", remoteSrv)
			}
			if remoteSrv["url"] != "https://jinna.nnodes.com/mcp" {
				t.Fatalf("remote url = %q, want https://jinna.nnodes.com/mcp", remoteSrv["url"])
			}
			if tc.mode == "both" {
				localSrv := fake.server("jinna-app-jinna")
				if localSrv == nil || localSrv["type"] != "STDIO" {
					t.Fatalf("local server = %v", localSrv)
				}
				localEnv, _ := localSrv["env"].(map[string]any)
				if localEnv["OPENPROJECT_BASE_URL"] != "https://jinna.nnodes.com/" {
					t.Fatalf("stdio env OPENPROJECT_BASE_URL = %q, want original value preserved", localEnv["OPENPROJECT_BASE_URL"])
				}
			}
		})
	}
}
