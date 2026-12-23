// Ported from tests/test_vault_canonical_store_recipe.py: the
// vault-canonical-store recipe observed through recipe add, sync and the catalog declaration.
package blackbox

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	vaultPortID  = "vault-canonical-store"
	vaultPortURL = "https://github.com/kepano/obsidian-skills.git"
	vaultPortRef = "43d0e1faa2c671b07264cfd5e2406d6f5745eba5"
	vaultPortCmd = "ai-specs"
)

var vaultPortArgs = []string{"mcp", "vault-fs"}

// vaultPortRunArgs is how the generated configs start the server, which reads
// CANONICAL_VAULT_PATH, followed by --root <project>.
var vaultPortRunArgs = []string{"mcp", "run", "vault-canonical"}

var vaultPortKepano = [][2]string{
	{"obsidian-markdown", "plugins/obsidian/skills/obsidian-markdown"},
	{"obsidian-bases", "plugins/obsidian/skills/obsidian-bases"},
	{"json-canvas", "plugins/obsidian/skills/json-canvas"},
	{"obsidian-cli", "plugins/obsidian/skills/obsidian-cli"},
	{"defuddle", "plugins/obsidian/skills/defuddle"},
}

func vaultPortRecipeFile(t *testing.T, parts ...string) string {
	t.Helper()
	return ReadFile(t, filepath.Join(append([]string{repoRoot, "catalog", "recipes", vaultPortID}, parts...)...))
}

func vaultPortRecipe(t *testing.T) *toml.Table {
	t.Helper()
	return trelloPortParse(t, vaultPortRecipeFile(t, "recipe.toml"))
}

func vaultPortFixtureRoot(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(repoRoot, "tests", "fixtures", "kepano-obsidian-skills")
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("missing offline fixture at %s", dir)
	}
	return dir
}

func vaultPortSync(t *testing.T, f trelloPortFixture, env map[string]string) Result {
	t.Helper()
	env["AI_SPECS_VENDOR_FIXTURE_ROOT"] = vaultPortFixtureRoot(t)
	res := RunWith(t, f.project, Options{Home: f.home, Env: env}, "sync")
	if res.Code != 0 {
		t.Fatalf("sync exit %d: %s%s", res.Code, res.Stdout, res.Stderr)
	}
	return res
}

func vaultPortSkills(t *testing.T) map[string]*toml.Table {
	t.Helper()
	by := map[string]*toml.Table{}
	for _, s := range trelloPortTables(t, trelloPortTable(t, vaultPortRecipe(t), "provides"), "skills") {
		by[trelloPortString(t, s, "id")] = s
	}
	return by
}

func vaultPortMCP(t *testing.T) *toml.Table {
	t.Helper()
	mcps := trelloPortTables(t, trelloPortTable(t, vaultPortRecipe(t), "provides"), "mcp")
	if len(mcps) != 1 {
		t.Fatalf("provides.mcp has %d entries, want 1", len(mcps))
	}
	return mcps[0]
}

func TestVaultPortRecipeValidatesAndProvidesCanonicalStore(t *testing.T) {
	f := trelloPortNewFixture(t)
	res := f.recipeAdd(t, vaultPortID)
	if !strings.Contains(res.Stdout, "Recipe '"+vaultPortID+"' added to the manifest.") {
		t.Errorf("recipe add must add by its exact id:\n%s", res.Stdout)
	}
	// The MCP is opt-in, so neither the plan nor the manifest turns it on.
	trelloPortLacks(t, "recipe add plan", res.Stdout, "- mcp: vault-canonical")
	trelloPortContains(t, "manifest", ReadFile(t, f.manifestPath()), "mcp = false")
	trelloPortContains(t, "recipe add next steps", res.Stdout, "ai-specs vault use")
	raw := vaultPortRecipe(t)
	if got := trelloPortString(t, trelloPortTable(t, raw, "recipe"), "id"); got != vaultPortID {
		t.Errorf("recipe id = %q", got)
	}
	found := false
	for _, c := range trelloPortTables(t, raw, "capabilities") {
		if id, _ := c.String("id"); id == "canonical-store" {
			found = true
		}
	}
	if !found {
		t.Errorf("capability canonical-store not declared")
	}
	if vaultPortSkills(t)["vault-context"] == nil {
		t.Errorf("skill vault-context not provided")
	}
}

func TestVaultPortRecipeDeclaresKepanoDepSkills(t *testing.T) {
	by := vaultPortSkills(t)
	if by["vault-context"] == nil {
		t.Fatalf("vault-context not provided")
	}
	if got := trelloPortString(t, by["vault-context"], "source"); got != "bundled" {
		t.Errorf("vault-context source = %q, want bundled", got)
	}
	for _, kv := range vaultPortKepano {
		skill := by[kv[0]]
		if skill == nil {
			t.Errorf("missing kepano skill %s", kv[0])
			continue
		}
		if got := trelloPortString(t, skill, "source"); got != "dep" {
			t.Errorf("%s source = %q, want dep", kv[0], got)
		}
		if got := trelloPortString(t, skill, "url"); got != vaultPortURL {
			t.Errorf("%s url = %q", kv[0], got)
		}
		if got := trelloPortString(t, skill, "path"); got != kv[1] {
			t.Errorf("%s path = %q, want %q", kv[0], got, kv[1])
		}
		if got := trelloPortString(t, skill, "ref"); got != vaultPortRef {
			t.Errorf("%s ref = %q, want the shared pin %q", kv[0], got, vaultPortRef)
		}
	}
}

func TestVaultPortRecipeMCPUsesEnvOwnedVerbNotPathArg(t *testing.T) {
	mcp := vaultPortMCP(t)
	if got := trelloPortString(t, mcp, "id"); got != "vault-canonical" {
		t.Errorf("mcp id = %q", got)
	}
	if got := trelloPortString(t, mcp, "command"); got != vaultPortCmd {
		t.Errorf("mcp command = %q", got)
	}
	args := trelloPortStrings(t, mcp, "args")
	if !reflect.DeepEqual(args, vaultPortArgs) {
		t.Errorf("mcp args = %v, want %v", args, vaultPortArgs)
	}
	// The path must not appear as an argv placeholder: the verb reads env.
	joined := strings.Join(args, " ")
	trelloPortLacks(t, "mcp args", joined, "CANONICAL_VAULT_PATH", "server-filesystem")
	env := trelloPortTable(t, mcp, "env")
	if keys := env.Keys(); !reflect.DeepEqual(keys, []string{"CANONICAL_VAULT_PATH"}) {
		t.Errorf("mcp env keys = %v, want [CANONICAL_VAULT_PATH]", keys)
	}
	for _, key := range env.Keys() {
		trelloPortLacks(t, "mcp env", key+" "+trelloPortString(t, env, key), "OBSIDIAN")
	}
	// The retired wrapper target survives only as the migration marker sync keys on.
	var targets []string
	for _, tpl := range trelloPortTables(t, trelloPortTable(t, vaultPortRecipe(t), "provides"), "templates") {
		targets = append(targets, trelloPortString(t, tpl, "target"))
	}
	if want := []string{"ai-specs/recipes/vault-canonical-store/bin/vault-fs-mcp.sh"}; !reflect.DeepEqual(targets, want) {
		t.Errorf("template targets = %v, want %v", targets, want)
	}
	// The npx pins live in the verb: filesystem 2025.7.1 plus zod 3.
	verb := ReadFile(t, filepath.Join(repoRoot, "internal", "cli", "mcp_vaultfs.go"))
	trelloPortContains(t, "mcp_vaultfs.go", verb,
		"@modelcontextprotocol/server-filesystem@2025.7.1", `"zod@3"`, "CANONICAL_VAULT_PATH")
	trelloPortLacks(t, "mcp_vaultfs.go", verb, "OBSIDIAN_VAULT_PATH")
}

func TestVaultPortRecipeVersionIs200(t *testing.T) {
	if got := trelloPortString(t, trelloPortTable(t, vaultPortRecipe(t), "recipe"), "version"); got != "2.0.0" {
		t.Errorf("recipe version = %q, want 2.0.0", got)
	}
}

func TestVaultPortMaterializesVaultContextSkill(t *testing.T) {
	f := trelloPortNewFixture(t)
	f.recipeAdd(t, vaultPortID)
	vaultPortSync(t, f, map[string]string{})
	skill := filepath.Join(CacheProjectDir(t, f.project, f.home), ".recipe", vaultPortID, "skills", "vault-context", "SKILL.md")
	if info, err := os.Stat(skill); err != nil || !info.Mode().IsRegular() {
		t.Errorf("missing bundled skill at %s (err %v)", skill, err)
	}
}

func TestVaultPortMaterializesKepanoDepSkillsFromFixture(t *testing.T) {
	f := trelloPortNewFixture(t)
	f.recipeAdd(t, vaultPortID)
	vaultPortSync(t, f, map[string]string{})
	cache := CacheProjectDir(t, f.project, f.home)
	for _, kv := range vaultPortKepano {
		md := filepath.Join(cache, ".deps", kv[0], "skills", kv[0], "SKILL.md")
		if info, err := os.Stat(md); err != nil || !info.Mode().IsRegular() {
			t.Errorf("missing dep skill %s (err %v)", md, err)
		}
	}
}

func TestVaultPortVaultContextCrossLinksObsidianSkills(t *testing.T) {
	text := vaultPortRecipeFile(t, "skills", "vault-context", "SKILL.md")
	trelloPortContains(t, "vault-context SKILL.md", text,
		"obsidian-markdown", "obsidian-bases", "json-canvas", "obsidian-cli", "defuddle", "Do not hardcode")
}

func TestVaultPortReadmeDocumentsMCPAndSpacedPaths(t *testing.T) {
	readme := vaultPortRecipeFile(t, "README.md")
	trelloPortContains(t, "README", readme, "vault-canonical", "CANONICAL_VAULT_PATH", "Mobile Documents")
	for _, kv := range vaultPortKepano {
		trelloPortContains(t, "README", readme, kv[0])
	}
}

// A project synced by the version that always rendered the MCP keeps it, with the
// choice written down; a project that never had it does not get it.
func TestVaultPortSyncKeepsTheMCPOfAProjectThatUsedIt(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		example      string
		want         bool
	}{
		{name: "used", example: "CANONICAL_VAULT_PATH=\n", want: true},
		{name: "never used", example: "", want: false},
		{name: "switched off", config: "mcp = false\n", example: "CANONICAL_VAULT_PATH=\n", want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := trelloPortNewFixture(t)
			WriteFile(t, f.manifestPath(), "[project]\nname = 'fixture-vault-upgrade'\n\n[agents]\nenabled = ['claude']\n\n"+
				"[recipes."+vaultPortID+"]\nenabled = true # keep me\n\n"+
				"[recipes."+vaultPortID+".config]\nvault_scope = 'work/fixture'\n"+tc.config)
			WriteFile(t, filepath.Join(f.project, "ai-specs.env.example"), tc.example)
			env := map[string]string{"CANONICAL_VAULT_PATH": "/tmp/vault"}
			first := vaultPortSync(t, f, env)
			_, err := os.Stat(filepath.Join(f.project, ".mcp.json"))
			if got := err == nil; got != tc.want {
				t.Errorf(".mcp.json rendered = %v, want %v:\n%s", got, tc.want, first.Output())
			}
			manifest := ReadFile(t, f.manifestPath())
			if got := strings.Contains(manifest, "mcp = true"); got != tc.want {
				t.Errorf("mcp = true written = %v, want %v:\n%s", got, tc.want, manifest)
			}
			if got := strings.Contains(first.Stdout, "kept the vault-canonical MCP"); got != tc.want {
				t.Errorf("notice = %v, want %v:\n%s", got, tc.want, first.Stdout)
			}
			trelloPortContains(t, "manifest", manifest, "enabled = true # keep me")

			second := vaultPortSync(t, f, env)
			trelloPortLacks(t, "second sync", second.Stdout, "kept the vault-canonical MCP")
			if got := ReadFile(t, f.manifestPath()); got != manifest {
				t.Errorf("the second sync changed the manifest:\n%s", got)
			}
		})
	}
}

// The paths that never write the manifest apply both pending migrations, the
// retired gateway provider and the vault MCP, before a full sync records them.
func TestVaultPortNonWritingSyncsKeepTheMCPWithAGatewayMigrationPending(t *testing.T) {
	for _, command := range [][]string{{"sync-agent"}, {"sync", "--worktree-bootstrap"}} {
		t.Run(command[0], func(t *testing.T) {
			f := trelloPortNewFixture(t)
			manifest := "[project]\nname = 'fixture-two-migrations'\n\n[agents]\nenabled = ['claude']\n\n" +
				"[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nprovider = 'executor'\n\n" +
				"[recipes." + vaultPortID + "]\nenabled = true\n\n[recipes." + vaultPortID + ".config]\nvault_scope = 'work/fixture'\n"
			WriteFile(t, f.manifestPath(), manifest)
			WriteFile(t, filepath.Join(f.project, "ai-specs.env.example"), "CANONICAL_VAULT_PATH=\n")
			env := map[string]string{"CANONICAL_VAULT_PATH": "/tmp/vault"}

			// A full sync fills the caches; the manifest then goes back to what is committed.
			vaultPortSync(t, f, env)
			want := ReadFile(t, filepath.Join(f.project, ".mcp.json"))
			for _, server := range []string{"\"gateway\"", "\"vault-canonical\""} {
				trelloPortContains(t, "full sync .mcp.json", want, server)
			}
			WriteFile(t, f.manifestPath(), manifest)

			root := f.project
			if command[0] == "sync" {
				wbGit(t, f.project, "init", "-b", "development")
				wbGit(t, f.project, "add", "ai-specs", "ai-specs.env.example", ".gitignore")
				wbGit(t, f.project, "commit", "-m", "initial")
				root = filepath.Join(TempDir(t), "new-worktree")
				wbGit(t, f.project, "worktree", "add", root, "-b", "feat/x")
			}
			// Each entry names the project it is started for.
			want = strings.ReplaceAll(want, f.project, root)
			env["AI_SPECS_VENDOR_FIXTURE_ROOT"] = vaultPortFixtureRoot(t)
			res := RunWith(t, root, Options{Home: f.home, Env: env}, command...)
			if res.Code != 0 {
				t.Fatalf("%v exit %d: %s%s", command, res.Code, res.Stdout, res.Stderr)
			}
			var gotDoc, wantDoc any
			got := ReadFile(t, filepath.Join(root, ".mcp.json"))
			if err := errors.Join(json.Unmarshal([]byte(got), &gotDoc), json.Unmarshal([]byte(want), &wantDoc)); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotDoc, wantDoc) {
				t.Errorf("%v rendered other servers than the full sync:\n%s\nwant:\n%s\n%s", command, got, want, res.Output())
			}
			if got := ReadFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml")); got != manifest {
				t.Errorf("%v rewrote the manifest:\n%s", command, got)
			}
		})
	}
}

func TestVaultPortSyncVaultMCPUsesTheCLIVerbAcrossAgents(t *testing.T) {
	f := trelloPortNewFixture(t)
	if res := RunWith(t, f.project, Options{Home: f.home}, "init"); res.Code != 0 {
		t.Fatalf("init exit %d: %s%s", res.Code, res.Stdout, res.Stderr)
	}
	WriteFile(t, f.manifestPath(), "[project]\nname = 'fixture-vault-mcp'\n\n"+
		"[agents]\nenabled = ['claude', 'cursor', 'opencode', 'pi', 'omp']\n\n"+
		"[recipes."+vaultPortID+"]\nenabled = true\n\n"+
		"[recipes."+vaultPortID+".config]\nvault_scope = 'nnodes/proyectos/fixture'\nmcp = true\n")
	vaultPortSync(t, f, map[string]string{"CANONICAL_VAULT_PATH": "/tmp/Mobile Documents/vault scope"})

	wrapper := filepath.Join(f.project, "ai-specs", "recipes", vaultPortID, "bin", "vault-fs-mcp.sh")
	if _, err := os.Stat(wrapper); err == nil {
		t.Errorf("the vault MCP is CLI-served; no script is materialized, but %s exists", wrapper)
	}

	// The suite's PATH has no ai-specs: the entries name the CLI home's launcher.
	launcher := filepath.Join(f.home, "bin", "ai-specs")
	targets := map[string]string{
		"claude": filepath.Join(f.project, ".mcp.json"),
		"cursor": filepath.Join(f.project, ".cursor", "mcp.json"),
		"omp":    filepath.Join(f.project, ".omp", "mcp.json"),
	}
	for agent, path := range targets {
		t.Run(agent, func(t *testing.T) {
			var parsed map[string]map[string]struct {
				Command string            `json:"command"`
				Args    []string          `json:"args"`
				Env     map[string]string `json:"env"`
			}
			if err := json.Unmarshal([]byte(ReadFile(t, path)), &parsed); err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			servers := parsed["mcpServers"]
			if len(servers) == 0 {
				servers = parsed["mcp"]
			}
			cfg, ok := servers["vault-canonical"]
			if !ok {
				t.Fatalf("%s lacks vault-canonical: %v", path, servers)
			}
			if cfg.Command != launcher {
				t.Errorf("command = %q, want %q", cfg.Command, launcher)
			}
			if !reflect.DeepEqual(cfg.Args[:min(3, len(cfg.Args))], vaultPortRunArgs) {
				t.Errorf("args = %v, want %v --root <project>", cfg.Args, vaultPortRunArgs)
			}
			// The spaced path must not be baked into rendered MCP args.
			trelloPortLacks(t, "args", strings.Join(cfg.Args, " "), "Mobile", "${CANONICAL_VAULT_PATH}")
			// Cursor does not forward its environment, so its entry names the variable.
			want := map[string]string(nil)
			if agent == "cursor" {
				want = map[string]string{"CANONICAL_VAULT_PATH": "${env:CANONICAL_VAULT_PATH}"}
			}
			if !reflect.DeepEqual(cfg.Env, want) {
				t.Errorf("env = %v, want %v", cfg.Env, want)
			}
		})
	}

	var opencode struct {
		MCP map[string]struct {
			Command     []string          `json:"command"`
			Environment map[string]string `json:"environment"`
		} `json:"mcp"`
	}
	if err := json.Unmarshal([]byte(ReadFile(t, filepath.Join(f.project, "opencode.json"))), &opencode); err != nil {
		t.Fatalf("opencode.json: %v", err)
	}
	demo, ok := opencode.MCP["vault-canonical"]
	if !ok {
		t.Fatalf("opencode.json lacks vault-canonical")
	}
	want := append([]string{launcher}, vaultPortRunArgs...)
	if !reflect.DeepEqual(demo.Command[:min(len(want), len(demo.Command))], want) {
		t.Errorf("opencode command = %v, want %v --root <project>", demo.Command, want)
	}
	trelloPortLacks(t, "opencode command", strings.Join(demo.Command, " "), "$CANONICAL_VAULT_PATH")
	if len(demo.Environment) != 0 {
		t.Errorf("opencode environment = %v, want none", demo.Environment)
	}
}
