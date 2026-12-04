// Ported from tests/test_sync_env_scaffold.py, tests/test_sync_recipe_capture.py,
// tests/test_gitignore_root_refresh.py and tests/test_envrc_scaffold.py (batch 10,
// slice 10I): the scaffold and capture layer around `sync`, at the process boundary.
package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// scafPortEnv points the vendor step at the offline kepano fixture.
func scafPortEnv() map[string]string {
	return map[string]string{
		"AI_SPECS_VENDOR_FIXTURE_ROOT": filepath.Join(repoRoot, "tests", "fixtures", "kepano-obsidian-skills"),
	}
}

func scafPortRun(t *testing.T, project, home string, args ...string) Result {
	t.Helper()
	return RunWith(t, project, Options{Home: home, Env: scafPortEnv()}, args...)
}

// scafPortInit inits an empty project against a shared home (a command
// sequence needs one home, see Options.Home).
func scafPortInit(t *testing.T) (project, home string) {
	t.Helper()
	base := TempDir(t)
	home = isolatedHomeIn(t, base, true)
	project = filepath.Join(base, "project")
	mustMkdir(t, project)
	if r := scafPortRun(t, project, home, "init"); r.Code != 0 {
		t.Fatalf("init exit = %d:\n%s", r.Code, r.Output())
	}
	return project, home
}

var scafPortVersionRe = regexp.MustCompile(`(?m)^version\s*=\s*"([^"]+)"`)

// scafPortEnableVault appends the vault recipe at the version the catalog ships.
func scafPortEnableVault(t *testing.T, project string) {
	t.Helper()
	recipe := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "vault-canonical-store", "recipe.toml"))
	m := scafPortVersionRe.FindStringSubmatch(recipe)
	if m == nil {
		t.Fatal("vault-canonical-store recipe.toml carries no version")
	}
	path := filepath.Join(project, "ai-specs", "ai-specs.toml")
	text := ReadFile(t, path)
	if strings.Contains(text, "[recipes.vault-canonical-store]") {
		return
	}
	WriteFile(t, path, text+"\n[recipes.vault-canonical-store]\nenabled = true\nversion = \""+m[1]+"\"\n")
}

func scafPortSync(t *testing.T, project, home string, args ...string) Result {
	t.Helper()
	return scafPortRun(t, project, home, append([]string{"sync"}, args...)...)
}

func scafPortWantOK(t *testing.T, what string, r Result) {
	t.Helper()
	if r.Code != 0 {
		t.Fatalf("%s exit = %d, want 0:\n%s", what, r.Code, r.Output())
	}
}

func scafPortContains(t *testing.T, what, text, want string) {
	t.Helper()
	if !strings.Contains(text, want) {
		t.Errorf("%s lacks %q:\n%s", what, want, text)
	}
}

func scafPortMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err == nil {
		t.Errorf("%s must not exist", path)
	}
}

// ── sync_env_scaffold ─────────────────────────────────────────────────────

func TestScafPortSyncRegeneratesEnvExampleForEnabledRecipe(t *testing.T) {
	project, home := scafPortInit(t)
	scafPortWantOK(t, "first sync", scafPortSync(t, project, home))
	example := filepath.Join(project, "ai-specs.env.example")
	if strings.Contains(ReadFile(t, example), "CANONICAL_VAULT_PATH") {
		t.Errorf("the example lists CANONICAL_VAULT_PATH before the vault recipe is enabled")
	}

	scafPortEnableVault(t, project)
	scafPortWantOK(t, "second sync", scafPortSync(t, project, home))
	text := ReadFile(t, example)
	scafPortContains(t, "ai-specs.env.example", text, "CANONICAL_VAULT_PATH=")
	scafPortContains(t, "ai-specs.env.example", text, "vault-canonical")
}

func TestScafPortSyncCreatesEnvrcManagedBlock(t *testing.T) {
	project, home := scafPortInit(t)
	scafPortMissing(t, filepath.Join(project, ".envrc"))
	scafPortWantOK(t, "sync", scafPortSync(t, project, home))
	envrc := ReadFile(t, filepath.Join(project, ".envrc"))
	for _, want := range []string{
		"# managed-by: ai-specs (do not remove block)",
		"dotenv_if_exists .env",
		"dotenv_if_exists ai-specs.env",
		"# end managed-by: ai-specs",
	} {
		scafPortContains(t, ".envrc", envrc, want)
	}
}

func TestScafPortSyncPreservesCustomEnvrc(t *testing.T) {
	project, home := scafPortInit(t)
	WriteFile(t, filepath.Join(project, ".envrc"), "use nix\n")
	scafPortWantOK(t, "sync", scafPortSync(t, project, home))
	text := ReadFile(t, filepath.Join(project, ".envrc"))
	if !strings.HasPrefix(text, "use nix\n") {
		t.Errorf(".envrc lost the user's line:\n%s", text)
	}
	scafPortContains(t, ".envrc", text, "# managed-by: ai-specs (do not remove block)")
}

func TestScafPortSyncWarnsMissingEnvValuesNonFatal(t *testing.T) {
	project, home := scafPortInit(t)
	scafPortEnableVault(t, project)
	WriteFile(t, filepath.Join(project, "ai-specs.env"), "UNRELATED=1\n")
	WriteFile(t, filepath.Join(project, ".env"), "APP=keep\n")

	r := scafPortSync(t, project, home)
	scafPortWantOK(t, "sync", r)
	scafPortContains(t, "sync output", r.Output(), "CANONICAL_VAULT_PATH has no value in ai-specs.env")
	scafPortContains(t, "sync output", r.Output(), "configure-recipes")
	if got := ReadFile(t, filepath.Join(project, ".env")); got != "APP=keep\n" {
		t.Errorf(".env = %q, want untouched", got)
	}
	if got := ReadFile(t, filepath.Join(project, "ai-specs.env")); got != "UNRELATED=1\n" {
		t.Errorf("ai-specs.env = %q, want untouched", got)
	}
}

func TestScafPortSyncDoesNotCreateAiSpecsEnvOrNestedExamples(t *testing.T) {
	project, home := scafPortInit(t)
	scafPortEnableVault(t, project)
	WriteFile(t, filepath.Join(project, ".env"), "APP=keep\n")
	scafPortMissing(t, filepath.Join(project, "ai-specs.env"))

	scafPortWantOK(t, "sync", scafPortSync(t, project, home))
	scafPortMissing(t, filepath.Join(project, "ai-specs.env"))
	if got := ReadFile(t, filepath.Join(project, ".env")); got != "APP=keep\n" {
		t.Errorf(".env = %q, want untouched", got)
	}
	scafPortMissing(t, filepath.Join(project, "ai-specs", ".env.example"))
	scafPortMissing(t, filepath.Join(project, "ai-specs", ".envrc.example"))
	if info, err := os.Stat(filepath.Join(project, "ai-specs.env.example")); err != nil || !info.Mode().IsRegular() {
		t.Errorf("ai-specs.env.example must be a regular file (err=%v)", err)
	}
}

// ── envrc_scaffold: catalog help_text ─────────────────────────────────────

func TestScafPortCatalogConfigFieldsHaveHelpText(t *testing.T) {
	required := []struct {
		recipe string
		keys   []string
	}{
		{"trello-mcp-workflow", []string{"board_id", "default_list", "epic_list"}},
		{"worktree-flow", []string{"integration_branch", "worktrees_dir", "gate_mode"}},
		{"git-pr-flow", []string{"base_branch", "expected_owner", "auto_switch_account"}},
		{"gitlab-mr-flow", []string{"base_branch", "expected_owner", "auto_switch_account"}},
		{"bitbucket-pr-flow", []string{"base_branch", "expected_owner", "auto_switch_account"}},
		{"vault-canonical-store", []string{"vault_scope", "decisions_folder", "sessions_folder"}},
		{"tdd-flow", []string{"test_command"}},
	}
	project := filepath.Join(TempDir(t), "project")
	WriteFile(t, filepath.Join(project, "ai-specs", "ai-specs.toml"), "[project]\nname = \"p\"\n")
	home := IsolatedHome(t, true)
	for _, tc := range required {
		r := RunWith(t, project, Options{Home: home}, "recipe", "configure", tc.recipe, "--inspect", "--json")
		if r.Code != 0 {
			t.Fatalf("%s: exit %d:\n%s", tc.recipe, r.Code, r.Output())
		}
		var doc struct {
			Schema struct {
				Fields []struct {
					Key      string  `json:"key"`
					HelpText *string `json:"help_text"`
				} `json:"fields"`
			} `json:"schema"`
		}
		if err := json.Unmarshal([]byte(r.Stdout), &doc); err != nil {
			t.Fatalf("%s: stdout is not JSON: %v\n%s", tc.recipe, err, r.Stdout)
		}
		help := map[string]*string{}
		for _, f := range doc.Schema.Fields {
			help[f.Key] = f.HelpText
		}
		for _, key := range tc.keys {
			text, ok := help[key]
			if !ok {
				t.Errorf("%s.%s missing from schema", tc.recipe, key)
			} else if text == nil || strings.TrimSpace(*text) == "" {
				t.Errorf("%s.%s missing help_text", tc.recipe, key)
			}
		}
	}
}

// ── sync_recipe_capture (the cases that need no mktemp shim) ──────────────

// scafPortRecipeProject is a minimal network-free project; extra is appended to
// the manifest.
func scafPortRecipeProject(t *testing.T, extra string) (project, home string) {
	t.Helper()
	project = TempProject(t, "stub-probe", "claude")
	if extra != "" {
		path := filepath.Join(project, "ai-specs", "ai-specs.toml")
		WriteFile(t, path, ReadFile(t, path)+extra)
	}
	return project, isolatedHomeIn(t, TempDir(t), true)
}

func TestScafPortRecipeNamesAreExtractedFromTheNativeStdout(t *testing.T) {
	project, home := scafPortRecipeProject(t, "\n[recipes.session-context]\nenabled = true\n")
	r := scafPortSync(t, project, home)
	scafPortWantOK(t, "sync", r)
	scafPortContains(t, "stdout", r.Stdout, "  syncing recipes → session-context\n")
}

func TestScafPortNoRecipesPrintsABareSyncingLine(t *testing.T) {
	project, home := scafPortRecipeProject(t, "")
	r := scafPortSync(t, project, home)
	scafPortWantOK(t, "sync", r)
	scafPortContains(t, "stdout", r.Stdout, "  syncing recipes\n")
	if strings.Contains(r.Stdout, "  syncing recipes →") {
		t.Errorf("a bare syncing line was expected:\n%s", r.Stdout)
	}
}

func TestScafPortSuccessReplaysFilteredOutput(t *testing.T) {
	project, home := scafPortRecipeProject(t, "")
	r := scafPortSync(t, project, home)
	scafPortWantOK(t, "sync", r)
	scafPortContains(t, "stdout (the plain notice must survive the compact filter)", r.Stdout,
		"  (no [recipes.*] enabled — skipping)\n")
	if strings.Contains(r.Stdout, "✓ wrote resolved-config") {
		t.Errorf("compact must drop the glyph line:\n%s", r.Stdout)
	}
	if r.Stderr != "" {
		t.Errorf("a successful native step writes no stderr, got %q", r.Stderr)
	}
}

func TestScafPortFailingCaptureReturnsStatusOneAndReplaysBothStreams(t *testing.T) {
	project, home := scafPortRecipeProject(t, "\n[recipes.test-ghost]\nenabled = true\n")
	r := scafPortSync(t, project, home)
	if r.Code != 1 {
		t.Fatalf("exit = %d, want 1:\n%s", r.Code, r.Output())
	}
	scafPortContains(t, "stdout", r.Stdout, "  syncing recipes\n")
	want := "  ✗ Recipe 'test-ghost' is an internal test fixture and is not part of the public catalog.\n"
	if r.Stderr != want {
		t.Errorf("stderr = %q, want %q", r.Stderr, want)
	}
}

// The flag no longer reaches an argv (the step is in-process); what stays
// observable here is acceptance: a fresh project syncs identically with and
// without it. The forwarding is pinned by internal/sync/materialize_loop_test.go.
func TestScafPortRefreshGatesIsAcceptedAndAFreshSyncIsUnchanged(t *testing.T) {
	var outs [2]string
	for i, args := range [][]string{nil, {"--refresh-gates"}} {
		project, home := scafPortRecipeProject(t, "")
		r := scafPortSync(t, project, home, args...)
		scafPortWantOK(t, "sync "+strings.Join(args, " "), r)
		outs[i] = strings.ReplaceAll(r.Stdout, filepath.Dir(project), "<BASE>")
	}
	if outs[0] != outs[1] {
		t.Errorf("a fresh project must sync identically with and without the flag:\n--- without ---\n%s\n--- with ---\n%s", outs[0], outs[1])
	}
}

// ── gitignore_root_refresh ────────────────────────────────────────────────

const scafPortStaleBlockGitignore = "node_modules/\n" +
	"\n" +
	"# --- ai-specs: agent-generated files (managed by ai-specs sync-agent) ---\n" +
	".claude/\n" +
	".cursor/\n" +
	"# --- end ai-specs ---\n" +
	"\n" +
	"dist/\n"

// scafPortGitignoreSync hand-writes the manifest (no init: sync must be the only
// writer of the managed block), optionally seeds .gitignore, and runs `sync -v`.
func scafPortGitignoreSync(t *testing.T, gitignore *string) (project string, r Result) {
	t.Helper()
	project = TempProject(t, "gitignore-fixture")
	if gitignore != nil {
		WriteFile(t, filepath.Join(project, ".gitignore"), *gitignore)
	}
	r = RunWith(t, project, Options{Home: IsolatedHome(t, true)}, "sync", "-v")
	scafPortWantOK(t, "sync -v", r)
	return project, r
}

func TestScafPortGitignoreRefreshUpdatesStaleAgentBlockWithPi(t *testing.T) {
	seed := scafPortStaleBlockGitignore
	project, r := scafPortGitignoreSync(t, &seed)
	scafPortContains(t, "stdout", r.Stdout, "refreshed root .gitignore (agent block)")
	text := ReadFile(t, filepath.Join(project, ".gitignore"))
	for _, want := range []string{".pi/", ".omp/", "node_modules/", "dist/"} {
		scafPortContains(t, ".gitignore", text, want)
	}
	if n := strings.Count(text, "# --- end ai-specs ---"); n != 1 {
		t.Errorf("end markers = %d, want 1:\n%s", n, text)
	}
}

func TestScafPortGitignoreRefreshAppendsBlockWhenMissing(t *testing.T) {
	seed := "*.log\n"
	project, r := scafPortGitignoreSync(t, &seed)
	scafPortContains(t, "stdout", r.Stdout, "appended root .gitignore (agent block)")
	text := ReadFile(t, filepath.Join(project, ".gitignore"))
	if !strings.HasPrefix(text, "*.log\n") {
		t.Errorf(".gitignore lost the user's line:\n%s", text)
	}
	scafPortContains(t, ".gitignore", text, ".pi/")
	scafPortContains(t, ".gitignore", text, "# --- ai-specs: agent-generated files (managed by ai-specs sync-agent) ---")
}

// Covers test_root_template_ignores_harness_env_secrets and
// test_refresh_appends_ai_specs_env_ignore: with no .gitignore at all, sync
// appends the block and every harness-env ignore lands in it.
func TestScafPortGitignoreTemplateIgnoresHarnessEnvSecrets(t *testing.T) {
	project, r := scafPortGitignoreSync(t, nil)
	scafPortContains(t, "stdout", r.Stdout, "appended root .gitignore (agent block)")
	text := ReadFile(t, filepath.Join(project, ".gitignore"))
	for _, want := range []string{"ai-specs.env", "ai-specs/.env", "ai-specs/.env.bak", "ai-specs/.envrc.bak"} {
		scafPortContains(t, ".gitignore", text, want)
	}
	lines := strings.Split(text, "\n")
	for _, want := range []string{".env", ".envrc"} {
		found := false
		for _, line := range lines {
			found = found || line == want
		}
		if !found {
			t.Errorf(".gitignore has no whole line %q:\n%s", want, text)
		}
	}
}
