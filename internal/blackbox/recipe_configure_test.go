// Ported from tests/test_recipe_configure.py: `ai-specs recipe configure` observed at the CLI boundary.
//
// Exit codes: 0 ok/no-op/dry-run; 1 write/sync/doctor failure; 3 validation,
// unknown key or secret literal; 4 blocked by the [tool] CLI version pin.
//
// The package has no TOML parser, so where Python re-parsed the manifest the
// port asserts the exact manifest text, which is stronger.
package blackbox

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const recipeConfigureTrelloBase = "[project]\nname='fixture'\n\n" +
	"[recipes.tracker-flow]\nenabled=true\nversion='1.3.0'\n\n" +
	"[recipes.tracker-flow.config]\n" +
	"board_id = \"7WKHD7dO\"\n"

const recipeConfigureReconcileInline = recipeConfigureTrelloBase +
	`reconcile = { scope_field = "board_id", max_age_seconds = 900, ` +
	`expectations = [{ event = "delivery", property = "list", ` +
	`config_field = "default_list" }] }` + "\n"

const recipeConfigureReconcileSet = `reconcile={scope_field="board_id",max_age_seconds=900,` +
	`expectations=[{event="delivery",property="list",config_field="default_list"}]}`

// recipeConfigureEnv is a project manifest plus the install root it runs against.
type recipeConfigureEnv struct {
	home     string
	root     string
	manifest string
}

// recipeConfigureWorktreeManifest is the default fixture: worktree-flow with the given config body.
func recipeConfigureWorktreeManifest(config string) string {
	return "[project]\nname = 'fixture'\n\n" +
		"[recipes.worktree-flow]\nenabled = true\nversion = '1.4.0'\n\n" +
		"[recipes.worktree-flow.config]\n" + config
}

func recipeConfigureSetup(t *testing.T, manifest string) recipeConfigureEnv {
	t.Helper()
	root := TempDir(t)
	path := filepath.Join(root, "ai-specs", "ai-specs.toml")
	WriteFile(t, path, manifest)
	return recipeConfigureEnv{home: isolatedHomeIn(t, TempDir(t), true), root: root, manifest: path}
}

func (e recipeConfigureEnv) configure(t *testing.T, args ...string) Result {
	t.Helper()
	return RunWith(t, e.root, Options{Home: e.home}, append([]string{"recipe", "configure"}, args...)...)
}

// configureJSON runs configure with --json and decodes stdout.
func (e recipeConfigureEnv) configureJSON(t *testing.T, args ...string) (map[string]any, Result) {
	t.Helper()
	r := e.configure(t, append(args, "--json")...)
	return recipeConfigureDecode(t, r), r
}

func (e recipeConfigureEnv) text(t *testing.T) string {
	t.Helper()
	return ReadFile(t, e.manifest)
}

// syncFailHome lets sync acquire its lock, then fail rebuilding the bundled cache.
func (e *recipeConfigureEnv) useSyncFailHome(t *testing.T) {
	t.Helper()
	e.home = isolatedHomeIn(t, TempDir(t), true)
	cache := CacheProjectDir(t, e.root, e.home)
	WriteFile(t, filepath.Join(cache, ".bundled"), "") // a file prevents creating .bundled/skills
}

func recipeConfigureDecode(t *testing.T, r Result) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(r.Stdout), &doc); err != nil {
		t.Fatalf("stdout is not a JSON object (%v)\nexit %d\nstdout:\n%s\nstderr:\n%s", err, r.Code, r.Stdout, r.Stderr)
	}
	return doc
}

// recipeConfigureAt walks string keys (objects) and int indexes (arrays); a missing step fails.
func recipeConfigureAt(t *testing.T, doc any, path ...any) any {
	t.Helper()
	cur := doc
	for _, step := range path {
		switch s := step.(type) {
		case string:
			obj, ok := cur.(map[string]any)
			if !ok {
				t.Fatalf("at %v: %v is not an object in %v", path, cur, doc)
			}
			next, ok := obj[s]
			if !ok {
				t.Fatalf("at %v: missing key %q in %v", path, s, doc)
			}
			cur = next
		case int:
			arr, ok := cur.([]any)
			if !ok || s >= len(arr) {
				t.Fatalf("at %v: no index %d in %v", path, s, cur)
			}
			cur = arr[s]
		}
	}
	return cur
}

func recipeConfigureWantAt(t *testing.T, doc any, want any, path ...any) {
	t.Helper()
	if got := recipeConfigureAt(t, doc, path...); !reflect.DeepEqual(got, want) {
		t.Errorf("%v = %#v, want %#v", path, got, want)
	}
}

func recipeConfigureWantExit(t *testing.T, r Result, code int) {
	t.Helper()
	if r.Code != code {
		t.Fatalf("exit = %d, want %d\nstdout:\n%s\nstderr:\n%s", r.Code, code, r.Stdout, r.Stderr)
	}
}

func recipeConfigureWantText(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("manifest =\n%s\nwant\n%s", got, want)
	}
}

// recipeConfigureAnyContains reports whether some string in list contains sub.
func recipeConfigureAnyContains(t *testing.T, list any, sub string) bool {
	t.Helper()
	items, ok := list.([]any)
	if !ok {
		t.Fatalf("not an array: %#v", list)
	}
	for _, item := range items {
		if s, ok := item.(string); ok && strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func recipeConfigureGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return string(out)
}

func TestRecipeConfigureInspectJSONIsDeterministicAndContainsSchemaState(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureWorktreeManifest("integration_branch = 'main'\nkeep_me = 'x'\nrepo_topology = 'auto'\n"))
	first := e.configure(t, "worktree-flow", "--inspect", "--json")
	second := e.configure(t, "worktree-flow", "--inspect", "--json")
	recipeConfigureWantExit(t, first, 0)
	if first.Stdout != second.Stdout {
		t.Errorf("inspect output differs between runs:\n%s\n---\n%s", first.Stdout, second.Stdout)
	}
	doc := recipeConfigureDecode(t, first)
	recipeConfigureWantAt(t, doc, float64(1), "schema_version")
	recipeConfigureWantAt(t, doc, "main", "current_config", "integration_branch")
	found := false
	for _, field := range recipeConfigureAt(t, doc, "schema", "fields").([]any) {
		if field.(map[string]any)["key"] == "repo_topology" {
			found = true
		}
	}
	if !found {
		t.Errorf("schema.fields has no repo_topology key:\n%s", first.Stdout)
	}
	recipeConfigureWantAt(t, doc, []any{"keep_me"}, "unknown_keys")
}

func TestRecipeConfigureInspectNeverOffersTheDeprecatedKeyToAManifestWithoutIt(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureWorktreeManifest(""))
	r := e.configure(t, "worktree-flow", "--inspect", "--json")
	recipeConfigureWantExit(t, r, 0)
	if strings.Contains(r.Stdout, `"key": "repo_topology"`) || strings.Contains(r.Stdout, "is deprecated") {
		t.Errorf("inspect offers or mentions the deprecated key:\n%s", r.Stdout)
	}
}

func TestRecipeConfigureTopologyGroundingUsesResolutionWithoutInitContract(t *testing.T) {
	root := TempDir(t)
	identity := []string{"-c", "user.email=test@example.test", "-c", "user.name=test", "-c", "commit.gpgsign=false"}
	core := filepath.Join(root, "libs", "core")
	recipeConfigureGit(t, root, "init", "-q")
	WriteFile(t, filepath.Join(core, "fixture.txt"), "x")
	recipeConfigureGit(t, core, "init", "-q")
	recipeConfigureGit(t, core, append(identity, "add", "-A")...)
	recipeConfigureGit(t, core, append(identity, "commit", "-qm", "init")...)
	sha := strings.TrimSpace(recipeConfigureGit(t, core, "rev-parse", "HEAD"))
	recipeConfigureGit(t, root, "update-index", "--add", "--cacheinfo", "160000,"+sha+",libs/core")
	WriteFile(t, filepath.Join(root, ".gitmodules"),
		"[submodule \"libs/core\"]\n\tpath = libs/core\n\turl = https://example.test/libs/core.git\n")
	recipeConfigureGit(t, root, "submodule", "init")
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'fixture'\n\n[recipes.worktree-flow]\nenabled = true\nversion = '1.4.0'\n")

	e := recipeConfigureEnv{home: isolatedHomeIn(t, TempDir(t), true), root: root}
	r := e.configure(t, "worktree-flow", "--inspect", "--json")
	recipeConfigureWantExit(t, r, 0)
	doc := recipeConfigureDecode(t, r)
	recipeConfigureWantAt(t, doc, "monorepo-submodules", "grounding", "topology", "resolved")
	recipeConfigureWantAt(t, doc, "auto", "grounding", "topology", "via")
	recipeConfigureWantAt(t, doc, []any{"libs/core"}, "grounding", "topology", "submodules")
}

func TestRecipeConfigureApplyRoutesRepoTopologyToProjectField(t *testing.T) {
	// The project owns topology; recipe config must not gain it.
	before := recipeConfigureWorktreeManifest("")
	e := recipeConfigureSetup(t, before)
	report, r := e.configureJSON(t, "worktree-flow", "--set", "repo_topology=monorepo-apps")
	recipeConfigureWantExit(t, r, 0)
	recipeConfigureWantAt(t, report, "ok", "status")
	// Exact text covers both Python checks: project.repo_topology is set and the
	// recipe config table is untouched. The writer inserts the key after the
	// blank line, so no blank line separates it from the next table.
	recipeConfigureWantText(t, e.text(t), "[project]\nname = 'fixture'\n\nrepo_topology = \"monorepo-apps\"\n"+
		"[recipes.worktree-flow]\nenabled = true\nversion = '1.4.0'\n\n"+
		"[recipes.worktree-flow.config]\n")
}

func TestRecipeConfigureGroundingReportsProjectSource(t *testing.T) {
	e := recipeConfigureSetup(t, "[project]\nrepo_topology = \"monorepo-apps\"\n"+
		strings.TrimPrefix(recipeConfigureWorktreeManifest(""), "[project]\n"))
	r := e.configure(t, "worktree-flow", "--inspect", "--json")
	recipeConfigureWantExit(t, r, 0)
	doc := recipeConfigureDecode(t, r)
	recipeConfigureWantAt(t, doc, "monorepo-apps", "grounding", "topology", "resolved")
	recipeConfigureWantAt(t, doc, "project", "grounding", "topology", "source")
}

func TestRecipeConfigureApplyRejectsUnknownKeyWithoutWrite(t *testing.T) {
	before := recipeConfigureWorktreeManifest("")
	e := recipeConfigureSetup(t, before)
	report, r := e.configureJSON(t, "worktree-flow", "--set", "not_in_schema=x")
	recipeConfigureWantExit(t, r, 3)
	recipeConfigureWantAt(t, report, "rejected", "status")
	recipeConfigureWantText(t, e.text(t), before)
}

func TestRecipeConfigurePinViolationBlocksBeforeWriterAndSync(t *testing.T) {
	before := recipeConfigureWorktreeManifest("") + "\n[tool]\nversion = '999.0.0'\n"
	e := recipeConfigureSetup(t, before)
	report, r := e.configureJSON(t, "worktree-flow", "--set", "integration_branch=dev", "--sync")
	recipeConfigureWantExit(t, r, 4)
	recipeConfigureWantAt(t, report, "blocked", "status")
	recipeConfigureWantText(t, e.text(t), before)
	recipeConfigureWantAt(t, report, false, "sync", "ran")
}

func TestRecipeConfigureSyncFailureIsPartialAfterSuccessfulWrite(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureWorktreeManifest(""))
	e.useSyncFailHome(t)
	report, r := e.configureJSON(t, "worktree-flow", "--set", "integration_branch=dev", "--sync")
	recipeConfigureWantExit(t, r, 1)
	if r.Stderr != "" {
		t.Errorf("stderr = %q, want empty", r.Stderr)
	}
	recipeConfigureWantAt(t, report, "partial", "status")
	recipeConfigureWantAt(t, report, true, "sync", "ran")
	recipeConfigureWantAt(t, report, float64(1), "sync", "exit_code")
	recipeConfigureWantAt(t, report, "bundled skills + commands", "sync", "failed_step")
	recipeConfigureWantAt(t, report, false, "sync", "rolled_back")
	recipeConfigureWantAt(t, report, false, "sync", "lock_stamped")
	if text := e.text(t); !strings.Contains(text, `integration_branch = "dev"`) {
		t.Errorf("manifest lacks the written key:\n%s", text)
	}
}

// parse_doctor_summary's unparsable-output branch is not reachable through the
// CLI (the doctor always emits a Summary line when it runs). The closest
// observable equivalent is the partial-sync path: no doctor summary is parsed
// and the verify block carries no fabricated counts.
func TestRecipeConfigureUnparsedDoctorSummaryIsNotZero(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureWorktreeManifest(""))
	e.useSyncFailHome(t)
	report, r := e.configureJSON(t, "worktree-flow", "--set", "integration_branch=dev", "--sync")
	recipeConfigureWantExit(t, r, 1)
	recipeConfigureWantAt(t, report, "partial", "status")
	recipeConfigureWantAt(t, report, false, "verify", "parsed")
	recipeConfigureWantAt(t, report, nil, "verify", "warn")
	recipeConfigureWantAt(t, report, nil, "verify", "error")
}

func TestRecipeConfigureSecretLiteralIsRejectedAndEnvReferenceAllowed(t *testing.T) {
	home := isolatedHomeIn(t, TempDir(t), false)
	PopulateCatalog(t, home, "x",
		"[recipe]\nid = \"x\"\nname = \"X\"\ndescription = \"d\"\nversion = \"1.0.0\"\n\n"+
			"[config.api_token]\nrequired = false\ntype = \"string\"\n")
	root := TempDir(t)
	manifest := filepath.Join(root, "ai-specs", "ai-specs.toml")
	WriteFile(t, manifest, "[project]\nname = 'fixture'\n\n[recipes.x]\nenabled = true\nversion = '1.0.0'\n\n[recipes.x.config]\n")
	e := recipeConfigureEnv{home: home, root: root, manifest: manifest}

	report, r := e.configureJSON(t, "x", "--set", "api_token=literal")
	recipeConfigureWantExit(t, r, 3)
	recipeConfigureWantAt(t, report, "rejected", "status")
	if text := e.text(t); strings.Contains(text, "literal") {
		t.Errorf("manifest leaked the secret literal:\n%s", text)
	}

	report, r = e.configureJSON(t, "x", "--set", `api_token="${env:TRELLO_API_KEY}"`)
	recipeConfigureWantExit(t, r, 0)
	recipeConfigureWantAt(t, report, "ok", "status")
}

func TestRecipeConfigureParseAssignmentAcceptsStructuredTable(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureWorktreeManifest(""))
	report, r := e.configureJSON(t, "tracker-flow", "--set", recipeConfigureReconcileSet, "--dry-run")
	recipeConfigureWantExit(t, r, 0)
	recipeConfigureWantAt(t, report, "reconcile", "applied", "changed", 0, "key")
	report, r = e.configureJSON(t, "tracker-flow", "--set", "reconcile=not_toml", "--dry-run")
	recipeConfigureWantExit(t, r, 3)
	if reason, _ := recipeConfigureAt(t, report, "reason").(string); !strings.Contains(reason, "invalid TOML value") {
		t.Errorf("reason = %q, want it to contain %q", reason, "invalid TOML value")
	}
}

func TestRecipeConfigureNoGitmodulesSurfacesMonorepoAppsQuestion(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureWorktreeManifest(""))
	r := e.configure(t, "worktree-flow", "--inspect", "--json")
	recipeConfigureWantExit(t, r, 0)
	assumptions := recipeConfigureAt(t, recipeConfigureDecode(t, r), "assumptions")
	if !recipeConfigureAnyContains(t, assumptions, "monorepo-apps") {
		t.Errorf("no assumption mentions monorepo-apps: %v", assumptions)
	}
}

func TestRecipeConfigureEnumValueIsRejectedWithoutWrite(t *testing.T) {
	before := recipeConfigureWorktreeManifest("")
	e := recipeConfigureSetup(t, before)
	report, r := e.configureJSON(t, "worktree-flow", "--set", "gate_mode=invalid")
	recipeConfigureWantExit(t, r, 3)
	recipeConfigureWantAt(t, report, "rejected", "status")
	recipeConfigureWantText(t, e.text(t), before)
}

func TestRecipeConfigureLockStalenessIsInformationalGap(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureWorktreeManifest(""))
	WriteFile(t, filepath.Join(e.root, "ai-specs", ".ai-specs.lock"), "[meta]\ncli_version = '0.0.1'\n")
	report, r := e.configureJSON(t, "worktree-flow", "--set", "integration_branch=dev")
	recipeConfigureWantExit(t, r, 0)
	recipeConfigureWantAt(t, report, "ok", "status")
	if gaps := recipeConfigureAt(t, report, "gaps"); !recipeConfigureAnyContains(t, gaps, "0.0.1") {
		t.Errorf("no gap mentions 0.0.1: %v", gaps)
	}
}

func TestRecipeConfigureIgnoreCLIVersionIsRecordedAndForwarded(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureWorktreeManifest("")+"\n[tool]\nversion = '999.0.0'\n")
	// Without the flag the pin blocks the whole apply (exit 4).
	report, r := e.configureJSON(t, "worktree-flow", "--set", "integration_branch=dev")
	recipeConfigureWantExit(t, r, 4)
	recipeConfigureWantAt(t, report, false, "preflight", "ignore_cli_version")
	// With the flag the apply proceeds and sync runs to completion: the flag is
	// recorded in preflight and forwarded to sync (the final doctor
	// verification then fails on the pin, exit 1).
	report, r = e.configureJSON(t, "worktree-flow", "--set", "integration_branch=dev", "--sync", "--ignore-cli-version")
	recipeConfigureWantExit(t, r, 1)
	recipeConfigureWantAt(t, report, "failed", "status")
	recipeConfigureWantAt(t, report, true, "preflight", "ignore_cli_version")
	recipeConfigureWantAt(t, report, true, "sync", "ran")
	recipeConfigureWantAt(t, report, float64(0), "sync", "exit_code")
}

func TestRecipeConfigureNoopReportHasNoChangedKeys(t *testing.T) {
	before := recipeConfigureWorktreeManifest("integration_branch='main'\n")
	e := recipeConfigureSetup(t, before)
	report, r := e.configureJSON(t, "worktree-flow", "--set", "integration_branch=main")
	recipeConfigureWantExit(t, r, 0)
	recipeConfigureWantAt(t, report, "no-op", "status")
	recipeConfigureWantAt(t, report, []any{}, "applied", "changed")
	recipeConfigureWantText(t, e.text(t), before)
}

func TestRecipeConfigureRecipeSubcommandHelpListsConfigure(t *testing.T) {
	r := RunWith(t, "", Options{NoProjectPath: true}, "recipe", "--help")
	recipeConfigureWantExit(t, r, 0)
	if !strings.Contains(r.Stdout, "configure <id>") {
		t.Errorf("recipe --help does not list %q:\n%s", "configure <id>", r.Stdout)
	}
}

func TestRecipeConfigureTrelloInspectSurfacesInitAndSecretEnvNames(t *testing.T) {
	e := recipeConfigureSetup(t, "[project]\nname='fixture'\n\n"+
		"[recipes.tracker-flow]\nenabled=true\nversion='1.3.0'\n\n"+
		"[recipes.tracker-flow.config]\n")
	r := e.configure(t, "tracker-flow", "--inspect", "--json")
	recipeConfigureWantExit(t, r, 0)
	doc := recipeConfigureDecode(t, r)
	recipeConfigureWantAt(t, doc, true, "grounding", "init", "present")
	// C1: [init] needs_mcp is dropped (it cannot be conditional on provider), and
	// Atlassian's official Trello Remote MCP uses OAuth 2.1 DCR with no env vars.
	recipeConfigureWantAt(t, doc, []any{}, "grounding", "init", "needs_mcp")
	recipeConfigureWantAt(t, doc, []any{}, "grounding", "mcp", "env_vars")
	if strings.Contains(r.Stdout, "TRELLO_API_KEY") || strings.Contains(r.Stdout, "TRELLO_TOKEN") {
		t.Errorf("stdout must not reference legacy Trello env vars:\n%s", r.Stdout)
	}
}

func TestRecipeConfigureTrelloInspectListsReconcileTableAndNotUnknown(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureTrelloBase+
		"\n[recipes.tracker-flow.config.reconcile]\n"+
		"scope_field = \"board_id\"\n"+
		"max_age_seconds = 900\n\n"+
		"[[recipes.tracker-flow.config.reconcile.expectations]]\n"+
		"event = \"delivery\"\nproperty = \"list\"\nconfig_field = \"default_list\"\n")
	r := e.configure(t, "tracker-flow", "--inspect", "--json")
	recipeConfigureWantExit(t, r, 0)
	doc := recipeConfigureDecode(t, r)
	var reconcileType any
	for _, field := range recipeConfigureAt(t, doc, "schema", "fields").([]any) {
		if f := field.(map[string]any); f["key"] == "reconcile" {
			reconcileType = f["type"]
		}
	}
	if reconcileType != "table" {
		t.Errorf("schema type of reconcile = %#v, want %q", reconcileType, "table")
	}
	for _, key := range recipeConfigureAt(t, doc, "unknown_keys").([]any) {
		if key == "reconcile" {
			t.Errorf("reconcile listed under unknown_keys: %v", doc["unknown_keys"])
		}
	}
	recipeConfigureWantAt(t, doc, "board_id", "current_config", "reconcile", "scope_field")
}

func TestRecipeConfigureParseAssignmentAcceptsDottedStructuredKey(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureWorktreeManifest(""))
	report, r := e.configureJSON(t, "tracker-flow", "--set", "reconcile.max_age_seconds=1200", "--dry-run")
	recipeConfigureWantExit(t, r, 0)
	recipeConfigureWantAt(t, report, "reconcile.max_age_seconds", "applied", "changed", 0, "key")
	report, r = e.configureJSON(t, "tracker-flow", "--set",
		`reconcile.expectations=[{event="merge",property="list",config_field="done_list"}]`, "--dry-run")
	recipeConfigureWantExit(t, r, 0)
	recipeConfigureWantAt(t, report,
		[]any{map[string]any{"event": "merge", "property": "list", "config_field": "done_list"}},
		"applied", "changed", 0, "to")
	_, r = e.configureJSON(t, "tracker-flow", "--set", "reconcile.max_age_seconds=not_a_number", "--dry-run")
	recipeConfigureWantExit(t, r, 3)
	_, r = e.configureJSON(t, "tracker-flow", "--set", "not_a_table.thing=1", "--dry-run")
	recipeConfigureWantExit(t, r, 3)
}

func TestRecipeConfigureApplyDottedUpdateEditsExistingReconcileTable(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureReconcileInline)
	report, r := e.configureJSON(t, "tracker-flow", "--set", "reconcile.max_age_seconds=1200")
	recipeConfigureWantExit(t, r, 0)
	recipeConfigureWantAt(t, report, "ok", "status")
	recipeConfigureWantAt(t, report, "reconcile.max_age_seconds", "applied", "changed", 0, "key")
	// Exact text covers the parsed values: max_age_seconds is 1200 while
	// scope_field and expectations[0].config_field survive.
	recipeConfigureWantText(t, e.text(t), recipeConfigureTrelloBase+
		`reconcile = { scope_field = "board_id", max_age_seconds = 1200, `+
		`expectations = [{ event = "delivery", property = "list", `+
		`config_field = "default_list" }] }`+"\n")
}

func TestRecipeConfigureApplyDottedUpdateRejectsWrongTypeWithoutWrite(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureReconcileInline)
	report, r := e.configureJSON(t, "tracker-flow", "--set", `reconcile.max_age_seconds="soon"`)
	recipeConfigureWantExit(t, r, 3)
	recipeConfigureWantAt(t, report, "rejected", "status")
	recipeConfigureWantText(t, e.text(t), recipeConfigureReconcileInline)
}

func TestRecipeConfigureApplyDottedNoopPreservesBytes(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureReconcileInline)
	report, r := e.configureJSON(t, "tracker-flow", "--set", "reconcile.max_age_seconds=900")
	recipeConfigureWantExit(t, r, 0)
	recipeConfigureWantAt(t, report, "no-op", "status")
	recipeConfigureWantText(t, e.text(t), recipeConfigureReconcileInline)
}

func TestRecipeConfigureApplyAcceptsStructuredTableKey(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureTrelloBase)
	report, r := e.configureJSON(t, "tracker-flow", "--set", recipeConfigureReconcileSet)
	recipeConfigureWantExit(t, r, 0)
	recipeConfigureWantAt(t, report, "ok", "status")
	// Exact text covers the parsed reconcile table Python compared by value.
	recipeConfigureWantText(t, e.text(t), recipeConfigureTrelloBase+
		`reconcile = { scope_field = "board_id", max_age_seconds = 900, `+
		`expectations = [{ event = "delivery", property = "list", `+
		`config_field = "default_list" }] }`+"\n")
}

func TestRecipeConfigureApplyRejectsMalformedStructuredTable(t *testing.T) {
	e := recipeConfigureSetup(t, recipeConfigureTrelloBase)
	report, r := e.configureJSON(t, "tracker-flow", "--set", `reconcile={scope_field="board_id",bogus=1}`)
	recipeConfigureWantExit(t, r, 3)
	recipeConfigureWantAt(t, report, "rejected", "status")
	recipeConfigureWantText(t, e.text(t), recipeConfigureTrelloBase)
}
