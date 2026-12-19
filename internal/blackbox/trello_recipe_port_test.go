// Ported from tests/test_trello_mcp_workflow_recipe.py: the tracker-flow
// recipe observed through recipe add, sync and the catalog declaration.
package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

const trelloPortID = "tracker-flow"

const trelloPortBoardID = "69ec097f13e2d38ecd89a557"

var trelloPortNoise = regexp.MustCompile("[`*\\s]+")

// trelloPortNorm collapses markdown emphasis and whitespace so phrase checks survive wrapping.
func trelloPortNorm(text string) string {
	return strings.ToLower(strings.TrimSpace(trelloPortNoise.ReplaceAllString(text, " ")))
}

func trelloPortRead(t *testing.T, parts ...string) string {
	t.Helper()
	return ReadFile(t, filepath.Join(append([]string{repoRoot}, parts...)...))
}

func trelloPortRecipeFile(t *testing.T, parts ...string) string {
	t.Helper()
	return trelloPortRead(t, append([]string{"catalog", "recipes", trelloPortID}, parts...)...)
}

func trelloPortParse(t *testing.T, text string) *toml.Table {
	t.Helper()
	root, err := toml.Parse([]byte(text))
	if err != nil {
		t.Fatalf("parsing toml: %v", err)
	}
	return root
}

func trelloPortRecipe(t *testing.T) *toml.Table {
	t.Helper()
	return trelloPortParse(t, trelloPortRecipeFile(t, "recipe.toml"))
}

func trelloPortTable(t *testing.T, tbl *toml.Table, keys ...string) *toml.Table {
	t.Helper()
	for _, key := range keys {
		sub, ok := tbl.Table(key)
		if !ok {
			t.Fatalf("table %q missing (path %v, keys %v)", key, keys, tbl.Keys())
		}
		tbl = sub
	}
	return tbl
}

func trelloPortString(t *testing.T, tbl *toml.Table, key string) string {
	t.Helper()
	s, ok := tbl.String(key)
	if !ok {
		t.Fatalf("string %q missing (keys %v)", key, tbl.Keys())
	}
	return s
}

func trelloPortStrings(t *testing.T, tbl *toml.Table, key string) []string {
	t.Helper()
	arr, ok := tbl.Array(key)
	if !ok {
		t.Fatalf("array %q missing (keys %v)", key, tbl.Keys())
	}
	out := make([]string, len(arr))
	for i, v := range arr {
		s, ok := v.(string)
		if !ok {
			t.Fatalf("%s[%d] is %T, not a string", key, i, v)
		}
		out[i] = s
	}
	return out
}

// trelloPortTables reads an array of tables, written either as [[x]] or as an inline array.
func trelloPortTables(t *testing.T, tbl *toml.Table, key string) []*toml.Table {
	t.Helper()
	raw, ok := tbl.Get(key)
	if !ok {
		t.Fatalf("array of tables %q missing (keys %v)", key, tbl.Keys())
	}
	if tables, ok := raw.([]*toml.Table); ok {
		return tables
	}
	arr, ok := raw.([]any)
	if !ok {
		t.Fatalf("%q is %T, not an array of tables", key, raw)
	}
	out := make([]*toml.Table, len(arr))
	for i, v := range arr {
		sub, ok := v.(*toml.Table)
		if !ok {
			t.Fatalf("%s[%d] is %T, not a table", key, i, v)
		}
		out[i] = sub
	}
	return out
}

// trelloPortStringMap flattens a table whose values are all strings.
func trelloPortStringMap(t *testing.T, tbl *toml.Table) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, key := range tbl.Keys() {
		out[key] = trelloPortString(t, tbl, key)
	}
	return out
}

func trelloPortSorted(in []string) []string {
	out := slices.Clone(in)
	sort.Strings(out)
	return out
}

func trelloPortHooks(t *testing.T) map[string]*toml.Table {
	t.Helper()
	hooks := map[string]*toml.Table{}
	for _, h := range trelloPortTables(t, trelloPortTable(t, trelloPortRecipe(t), "provides"), "hooks") {
		hooks[trelloPortString(t, h, "id")] = h
	}
	return hooks
}

type trelloPortFixture struct {
	home, project string
}

func trelloPortNewFixture(t *testing.T, agents ...string) trelloPortFixture {
	t.Helper()
	if len(agents) == 0 {
		agents = []string{"claude"}
	}
	return trelloPortFixture{
		home:    isolatedHomeIn(t, TempDir(t), true),
		project: TempProject(t, "fixture", agents...),
	}
}

func (f trelloPortFixture) manifestPath() string {
	return filepath.Join(f.project, "ai-specs", "ai-specs.toml")
}

func (f trelloPortFixture) recipeAdd(t *testing.T, id string) Result {
	t.Helper()
	res := RunWith(t, f.project, Options{Home: f.home}, "recipe", "add", id)
	if res.Code != 0 {
		t.Fatalf("recipe add %s exit %d: %s%s", id, res.Code, res.Stdout, res.Stderr)
	}
	return res
}

func (f trelloPortFixture) sync(t *testing.T) Result {
	t.Helper()
	res := RunWith(t, f.project, Options{Home: f.home}, "sync")
	if res.Code != 0 {
		t.Fatalf("sync exit %d: %s%s", res.Code, res.Stdout, res.Stderr)
	}
	return res
}

// editManifest replaces old with new once and fails when old is absent.
func (f trelloPortFixture) editManifest(t *testing.T, old, repl string) {
	t.Helper()
	text := ReadFile(t, f.manifestPath())
	if !strings.Contains(text, old) {
		t.Fatalf("manifest lacks %q:\n%s", old, text)
	}
	WriteFile(t, f.manifestPath(), strings.ReplaceAll(text, old, repl))
}

func (f trelloPortFixture) configureBoardID(t *testing.T) {
	t.Helper()
	f.editManifest(t, `board_id = ""  # REQUIRED`, `board_id = "`+trelloPortBoardID+`"`)
}

func (f trelloPortFixture) gateScript() string {
	return filepath.Join(f.project, "ai-specs", "recipes", trelloPortID, "hooks", "tracker-card-gate.sh")
}

func (f trelloPortFixture) runtimeSnapshot(t *testing.T) *toml.Table {
	t.Helper()
	return trelloPortParse(t, ReadFile(t, filepath.Join(CacheProjectDir(t, f.project, f.home), "runtime.toml")))
}

func (f trelloPortFixture) recipeConfig(t *testing.T) *toml.Table {
	t.Helper()
	root := trelloPortParse(t, ReadFile(t, f.manifestPath()))
	return trelloPortTable(t, root, "recipes", trelloPortID, "config")
}

func trelloPortContains(t *testing.T, what, text string, needles ...string) {
	t.Helper()
	for _, needle := range needles {
		if !strings.Contains(text, needle) {
			t.Errorf("%s lacks %q", what, needle)
		}
	}
}

func trelloPortLacks(t *testing.T, what, text string, needles ...string) {
	t.Helper()
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			t.Errorf("%s must not contain %q", what, needle)
		}
	}
}

func TestTrelloPortRecipeValidatesWithDualHooksAndGateMode(t *testing.T) {
	f := trelloPortNewFixture(t)
	res := f.recipeAdd(t, trelloPortID)
	if !strings.Contains(res.Stdout, "Recipe '"+trelloPortID+"' added to the manifest.") {
		t.Errorf("recipe add must add by its exact id:\n%s", res.Stdout)
	}
	raw := trelloPortRecipe(t)
	if got := trelloPortString(t, trelloPortTable(t, raw, "recipe"), "id"); got != trelloPortID {
		t.Errorf("recipe id = %q", got)
	}
	if got := trelloPortString(t, trelloPortTable(t, raw, "recipe"), "version"); got != "2.0.0" {
		t.Errorf("recipe version = %q, want 2.0.0", got)
	}
	gateMode := trelloPortTable(t, raw, "config", "gate_mode")
	if got := trelloPortString(t, gateMode, "default"); got != "warn" {
		t.Errorf("gate_mode default = %q, want warn", got)
	}
	if got := trelloPortSorted(trelloPortStrings(t, gateMode, "enum")); !reflect.DeepEqual(got, []string{"always", "off", "warn"}) {
		t.Errorf("gate_mode enum = %v", got)
	}
	hooks := trelloPortHooks(t)
	if len(hooks) != 2 || hooks["tracker-card-gate"] == nil || hooks["tracker-card-gate-shell"] == nil {
		t.Fatalf("hook ids = %v, want tracker-card-gate and tracker-card-gate-shell", len(hooks))
	}
	want := map[string]string{
		"tracker-card-gate":       "Edit|Write|MultiEdit|NotebookEdit",
		"tracker-card-gate-shell": "Bash|Shell|Execute|Terminal",
	}
	for id, matcher := range want {
		if got := trelloPortString(t, hooks[id], "matcher"); got != matcher {
			t.Errorf("%s matcher = %q, want %q", id, got, matcher)
		}
		if got := trelloPortString(t, hooks[id], "script"); got != "hooks/tracker-card-gate.sh" {
			t.Errorf("%s script = %q", id, got)
		}
		// Tracker hooks are advisory metadata: they never claim blocking = true.
		if blocking, ok := hooks[id].Bool("blocking"); !ok || blocking {
			t.Errorf("%s blocking = %v (present %v), want false", id, blocking, ok)
		}
	}
	rules := strings.Join(trelloPortStrings(t, trelloPortTable(t, raw, "provides", "brief"), "workflow_rules"), " ")
	trelloPortContains(t, "workflow_rules", rules,
		"ai-specs changes tracker --root <root> --link <id>", "ai-specs changes tracker --root <root> --skip")
	trelloPortLacks(t, "workflow_rules", rules, "tracker.none")
	trelloPortContains(t, "workflow_rules", strings.ToLower(rules), "never bypass", "phase")
}

func TestTrelloPortTrackerHooksAndGateModeAreMetadataAdvisory(t *testing.T) {
	raw := trelloPortRecipe(t)
	hooks := trelloPortHooks(t)
	for _, id := range []string{"tracker-card-gate", "tracker-card-gate-shell"} {
		t.Run(id, func(t *testing.T) {
			hook := hooks[id]
			if hook == nil {
				t.Fatalf("hook %s not declared", id)
			}
			if blocking, ok := hook.Bool("blocking"); !ok || blocking {
				t.Errorf("tracker hooks must not claim blocking (blocking=%v present=%v)", blocking, ok)
			}
			desc, _ := hook.String("description")
			if !strings.Contains(strings.ToLower(desc), "advisory") {
				t.Errorf("description %q is not advisory", desc)
			}
		})
	}
	cfg := trelloPortTable(t, raw, "config")
	ledger := trelloPortTable(t, cfg, "ledger_mode")
	if got := trelloPortSorted(trelloPortStrings(t, ledger, "enum")); !reflect.DeepEqual(got, []string{"always", "ask", "off", "warn"}) {
		t.Errorf("ledger_mode enum = %v: the one provider-generic mode is always|ask|off, with warn deprecated", got)
	}
	if got := trelloPortString(t, ledger, "default"); got != "ask" {
		t.Errorf("ledger_mode default = %q, want ask once a tracker is enabled", got)
	}
	help, _ := trelloPortTable(t, cfg, "gate_mode").String("help_text")
	if !strings.Contains(strings.ToLower(help), "deprecated") {
		t.Errorf("gate_mode help_text is not marked deprecated: %q", help)
	}
}

func TestTrelloPortTrackingDeclarationNamesASupportedTracker(t *testing.T) {
	manifest := trelloPortParse(t, trelloPortRead(t, "ai-specs", "ai-specs.toml"))
	recipe := trelloPortRecipe(t)
	if got := trelloPortString(t, trelloPortTable(t, manifest, "tracking"), "tracker"); got != "trello" {
		t.Errorf("tracking.tracker = %q, want trello", got)
	}
	configured := trelloPortTable(t, manifest, "recipes", trelloPortID, "config")
	if board, _ := configured.String("board_id"); board == "" {
		t.Errorf("recipes.%s.config.board_id is empty", trelloPortID)
	}
	enum := trelloPortStrings(t, trelloPortTable(t, recipe, "config", "gate_mode"), "enum")
	if !reflect.DeepEqual(enum, []string{"off", "warn", "always"}) {
		t.Errorf("gate_mode enum = %v, want [off warn always]", enum)
	}
	if mode := trelloPortString(t, configured, "gate_mode"); !slices.Contains(enum, mode) {
		t.Errorf("configured gate_mode %q not in %v", mode, enum)
	}
}

func TestTrelloPortRecipeDeclaresFirstClassReconcileTable(t *testing.T) {
	f := trelloPortNewFixture(t)
	f.recipeAdd(t, trelloPortID)
	reconcile := trelloPortTable(t, trelloPortRecipe(t), "config", "reconcile")
	if got := trelloPortSorted(reconcile.Keys()); !reflect.DeepEqual(got, []string{"expectations", "max_age_seconds", "scope_field"}) {
		t.Errorf("reconcile keys = %v", got)
	}
	if _, ok := reconcile.String("scope_field"); !ok {
		t.Errorf("scope_field is not a string")
	}
	if _, ok := reconcile.Int64("max_age_seconds"); !ok {
		t.Errorf("max_age_seconds is not an int")
	}
	// Every expectation is a subset of these four fields and the merge entry uses all of them.
	declared := map[string]bool{}
	for _, e := range trelloPortTables(t, reconcile, "expectations") {
		for _, key := range e.Keys() {
			declared[key] = true
		}
	}
	want := map[string]bool{"event": true, "property": true, "config_field": true, "config_field_when_set": true}
	if !reflect.DeepEqual(declared, want) {
		t.Errorf("declared expectation keys = %v, want %v", declared, want)
	}
}

func TestTrelloPortRecipeDeclaresLifecycleEventDefaults(t *testing.T) {
	cfg := trelloPortTable(t, trelloPortRecipe(t), "config")
	if got := trelloPortString(t, trelloPortTable(t, cfg, "review_list"), "default"); got != "Review" {
		t.Errorf("review_list default = %q", got)
	}
	if got := trelloPortString(t, trelloPortTable(t, cfg, "done_list"), "default"); got != "Done" {
		t.Errorf("done_list default = %q", got)
	}
	byEvent := map[string]map[string]string{}
	for _, e := range trelloPortTables(t, trelloPortTable(t, cfg, "reconcile"), "expectations") {
		m := trelloPortStringMap(t, e)
		byEvent[m["event"]] = m
	}
	if want := map[string]string{"event": "review", "property": "list", "config_field": "review_list"}; !reflect.DeepEqual(byEvent["review"], want) {
		t.Errorf("review expectation = %v, want %v", byEvent["review"], want)
	}
	want := map[string]string{"event": "merge", "property": "list", "config_field": "done_list", "config_field_when_set": "published_list"}
	if !reflect.DeepEqual(byEvent["merge"], want) {
		t.Errorf("merge expectation = %v, want %v", byEvent["merge"], want)
	}
}

func TestTrelloPortRecipeDeclaresOptionalPublishedListWithoutInventedDefault(t *testing.T) {
	cfg := trelloPortTable(t, trelloPortRecipe(t), "config")
	published := trelloPortTable(t, cfg, "published_list")
	if _, ok := published.Get("default"); ok {
		t.Errorf("published_list must not carry a fabricated default")
	}
	if required, _ := published.Bool("required"); required {
		t.Errorf("published_list must not be required")
	}
}

func trelloPortMergeEntry(t *testing.T, cfg *toml.Table) *toml.Table {
	t.Helper()
	for _, e := range trelloPortTables(t, trelloPortTable(t, cfg, "reconcile"), "expectations") {
		if event, _ := e.String("event"); event == "merge" {
			return e
		}
	}
	t.Fatalf("no merge expectation stamped")
	return nil
}

func TestTrelloPortSyncStampsConditionalMergeMappingWithoutPublishedList(t *testing.T) {
	f := trelloPortNewFixture(t)
	f.recipeAdd(t, trelloPortID)
	f.configureBoardID(t)
	f.sync(t)
	cfg := f.recipeConfig(t)
	merge := trelloPortMergeEntry(t, cfg)
	if got := trelloPortString(t, merge, "config_field"); got != "done_list" {
		t.Errorf("merge config_field = %q", got)
	}
	if got := trelloPortString(t, merge, "config_field_when_set"); got != "published_list" {
		t.Errorf("merge config_field_when_set = %q", got)
	}
	if _, ok := cfg.Get("published_list"); ok {
		t.Errorf("no Published list may be fabricated: the project never configured one")
	}
}

func TestTrelloPortSyncPreservesProjectPublishedListOverride(t *testing.T) {
	f := trelloPortNewFixture(t)
	f.recipeAdd(t, trelloPortID)
	f.editManifest(t, `board_id = ""  # REQUIRED`, `board_id = "`+trelloPortBoardID+"\"\npublished_list = \"Published\"")
	f.sync(t)
	cfg := f.recipeConfig(t)
	if got := trelloPortString(t, cfg, "published_list"); got != "Published" {
		t.Errorf("published_list = %q, want Published", got)
	}
	if got := trelloPortString(t, trelloPortMergeEntry(t, cfg), "config_field_when_set"); got != "published_list" {
		t.Errorf("merge config_field_when_set = %q", got)
	}
}

func TestTrelloPortSyncStampsDeclaredReconcileAndLifecycleDefaults(t *testing.T) {
	f := trelloPortNewFixture(t)
	f.recipeAdd(t, trelloPortID)
	f.configureBoardID(t)
	f.sync(t)
	cfg := f.recipeConfig(t)
	if got := trelloPortString(t, cfg, "review_list"); got != "Review" {
		t.Errorf("review_list = %q", got)
	}
	if got := trelloPortString(t, cfg, "done_list"); got != "Done" {
		t.Errorf("done_list = %q", got)
	}
	events := []string{}
	for _, e := range trelloPortTables(t, trelloPortTable(t, cfg, "reconcile"), "expectations") {
		events = append(events, trelloPortString(t, e, "event"))
	}
	if got := trelloPortSorted(events); !reflect.DeepEqual(got, []string{"delivery", "merge", "review"}) {
		t.Errorf("stamped events = %v, want delivery, review, merge", got)
	}
}

func TestTrelloPortSyncAcceptsDeclaredReconcileBlockWithoutWarning(t *testing.T) {
	f := trelloPortNewFixture(t)
	f.recipeAdd(t, trelloPortID)
	f.configureBoardID(t)
	block := "[recipes." + trelloPortID + ".config.reconcile]\n" +
		"scope_field = \"board_id\"\nmax_age_seconds = 900\n\n" +
		"[[recipes." + trelloPortID + ".config.reconcile.expectations]]\n" +
		"event = \"delivery\"\nproperty = \"list\"\nconfig_field = \"default_list\"\n"
	WriteFile(t, f.manifestPath(), ReadFile(t, f.manifestPath())+"\n"+block)
	res := f.sync(t)
	if strings.Contains(res.Stderr, "unknown config key") {
		t.Errorf("sync warned about the declared reconcile block:\n%s", res.Stderr)
	}
}

func TestTrelloPortSyncStampsTrackerGateModeDefaultWarn(t *testing.T) {
	f := trelloPortNewFixture(t)
	f.recipeAdd(t, trelloPortID)
	f.configureBoardID(t)
	f.sync(t)
	if _, err := os.Stat(f.gateScript()); err == nil {
		t.Errorf("tracker-card-gate is CLI-served, never materialized: %s exists", f.gateScript())
	}
	// The verb reads the ledger hint from the sync snapshot, not the toml.
	if got := trelloPortString(t, trelloPortTable(t, f.runtimeSnapshot(t), "tracker_gate"), "gate_mode"); got != "warn" {
		t.Errorf("tracker_gate.gate_mode = %q, want warn", got)
	}
}

func TestTrelloPortSyncStampsTrackerGateModeOverride(t *testing.T) {
	f := trelloPortNewFixture(t)
	f.recipeAdd(t, trelloPortID)
	f.configureBoardID(t)
	f.editManifest(t, `gate_mode = "warn"`, `gate_mode = "always"`)
	f.sync(t)
	if got := trelloPortString(t, trelloPortTable(t, f.runtimeSnapshot(t), "tracker_gate"), "gate_mode"); got != "always" {
		t.Errorf("tracker_gate.gate_mode = %q, want always", got)
	}
}

func TestTrelloPortEachCLIServedRecipeKeepsItsOwnGateMode(t *testing.T) {
	f := trelloPortNewFixture(t)
	f.recipeAdd(t, "worktree-flow")
	f.editManifest(t, `gate_mode = "always"`, `gate_mode = "ask"`)
	f.sync(t)
	wtHook := filepath.Join(f.project, "ai-specs", "recipes", "worktree-flow", "hooks", "worktree-gate.sh")
	if _, err := os.Stat(wtHook); err == nil {
		t.Errorf("the worktree gate is CLI-served too: %s exists", wtHook)
	}
	snap := f.runtimeSnapshot(t)
	if got := trelloPortString(t, trelloPortTable(t, snap, "worktree_gate"), "gate_mode"); got != "ask" {
		t.Errorf("worktree_gate.gate_mode = %q, want ask", got)
	}
	// tracker-flow is not enabled here: the tracker hint is empty and the verb falls back to warn at run time.
	if got := trelloPortString(t, trelloPortTable(t, snap, "tracker_gate"), "gate_mode"); got != "" {
		t.Errorf("tracker_gate.gate_mode = %q, want empty", got)
	}
}

func TestTrelloPortClaudeDualPreToolUseSameVerb(t *testing.T) {
	f := trelloPortNewFixture(t)
	f.recipeAdd(t, trelloPortID)
	f.configureBoardID(t)
	f.sync(t)
	var settings struct {
		Hooks struct {
			PreToolUse []map[string]any `json:"PreToolUse"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(ReadFile(t, filepath.Join(f.project, ".claude", "settings.json"))), &settings); err != nil {
		t.Fatalf("settings.json: %v", err)
	}
	var managed []map[string]any
	for _, entry := range settings.Hooks.PreToolUse {
		blob, _ := json.Marshal(entry)
		if strings.Contains(string(blob), "tracker-card-gate") {
			managed = append(managed, entry)
		}
	}
	if len(managed) != 2 {
		t.Fatalf("managed PreToolUse entries = %d, want 2: %v", len(managed), managed)
	}
	matchers := []string{}
	for _, entry := range managed {
		hooks, _ := entry["hooks"].([]any)
		if len(hooks) == 0 {
			t.Fatalf("entry has no hooks: %v", entry)
		}
		first, _ := hooks[0].(map[string]any)
		command, _ := first["command"].(string)
		trelloPortContains(t, "claude command", command, "exec", "tracker-card-gate")
		trelloPortLacks(t, "claude command", command, "tracker-card-gate.sh")
		matcher, _ := entry["matcher"].(string)
		matchers = append(matchers, matcher)
	}
	for _, want := range []string{"Edit|Write|MultiEdit|NotebookEdit", "Bash|Shell|Execute|Terminal"} {
		if !slices.Contains(matchers, want) {
			t.Errorf("matchers %v lack %q", matchers, want)
		}
	}
}

func TestTrelloPortCursorShellRegistersFileWriteSkipped(t *testing.T) {
	f := trelloPortNewFixture(t, "cursor")
	f.recipeAdd(t, trelloPortID)
	f.configureBoardID(t)
	res := f.sync(t)
	hooksDir := filepath.Join(f.project, ".cursor", "hooks")
	if _, err := os.Stat(filepath.Join(hooksDir, trelloPortID+"-tracker-card-gate.sh")); err == nil {
		t.Errorf("cursor skips the file-write matcher, but its wrapper exists")
	}
	shell := filepath.Join(hooksDir, trelloPortID+"-tracker-card-gate-shell.sh")
	if info, err := os.Stat(shell); err != nil || !info.Mode().IsRegular() {
		t.Errorf("cursor registers the shell id: %s (err %v)", shell, err)
	}
	if hooksJSON := ReadFile(t, filepath.Join(f.project, ".cursor", "hooks.json")); !strings.Contains(hooksJSON, "beforeShellExecution") {
		t.Errorf("hooks.json lacks beforeShellExecution:\n%s", hooksJSON)
	}
	// The skipped file-write hook is reported as a warning naming the hook id.
	if !strings.Contains(strings.ToLower(res.Stderr), "tracker-card-gate") {
		t.Errorf("stderr does not name the skipped hook:\n%s", res.Stderr)
	}
}

func TestTrelloPortOmpBothMatchersCaseInsensitive(t *testing.T) {
	f := trelloPortNewFixture(t, "omp")
	f.recipeAdd(t, trelloPortID)
	f.configureBoardID(t)
	f.sync(t)
	files, _ := filepath.Glob(filepath.Join(f.project, ".omp", "extensions", "*.ts"))
	if len(files) == 0 {
		t.Fatalf("omp extensions should be generated")
	}
	var blob strings.Builder
	for _, file := range files {
		blob.WriteString(ReadFile(t, file) + "\n")
	}
	lower := strings.ToLower(blob.String())
	if !strings.Contains(lower, "write") && !strings.Contains(lower, "edit") {
		t.Errorf("omp extensions name neither a write nor an edit tool")
	}
	if !strings.Contains(lower, "bash") && !strings.Contains(lower, "shell") {
		t.Errorf("omp extensions name neither bash nor shell")
	}
}

func TestTrelloPortSkillDocumentsRecipeDefaultLifecycleEvents(t *testing.T) {
	skill := trelloPortRecipeFile(t, "skills", "tracker-flow", "SKILL.md")
	trelloPortContains(t, "SKILL.md", skill, "review_list", "done_list", "review", "merge", "overrides it")
}

func TestTrelloPortSkillAndCapabilitiesDocumentPublishedAndClosedItemBinding(t *testing.T) {
	skill := trelloPortRecipeFile(t, "skills", "tracker-flow", "SKILL.md")
	capabilities := trelloPortRead(t, "docs", "capabilities.md")
	trelloPortContains(t, "SKILL.md", skill, "published_list", "config_field_when_set")
	trelloPortContains(t, "SKILL.md", strings.ToLower(skill), "corroborat")
	trelloPortContains(t, "capabilities.md", capabilities, "config_field_when_set", "closed row", "unbound-identity")
}

func trelloPortSurfaces(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"skill":   trelloPortRecipeFile(t, "skills", "tracker-flow", "SKILL.md"),
		"command": trelloPortRecipeFile(t, "commands", "tracker-workflow.md"),
		"README":  trelloPortRecipeFile(t, "README.md"),
		"brief":   trelloPortRecipeFile(t, "recipe.toml"),
	}
}

func TestTrelloPortTrackerLifecycleHostIsDocumentedAsPlanBuildIndependent(t *testing.T) {
	surfaces := trelloPortSurfaces(t)
	for _, name := range []string{"skill", "command", "README", "brief"} {
		t.Run(name, func(t *testing.T) {
			text := surfaces[name]
			trelloPortContains(t, name, text, "ai-specs tracker-card-gate", "--checkpoint")
			if name != "brief" {
				// The declaration keeps its historical script path as the CLI-served marker; prose names the verb.
				trelloPortLacks(t, name, text, "tracker-card-gate.sh")
			}
			trelloPortLacks(t, name, text, "tracker_ledger_host.py")
		})
	}
	for _, name := range []string{"skill", "README"} {
		t.Run(name+"-closure", func(t *testing.T) {
			trelloPortContains(t, name, strings.ToLower(surfaces[name]), "archive-close", "tracker item closure")
		})
	}
	// Provider recipes only map native state; they never own the ledger.
	trelloPortContains(t, "README", surfaces["README"], "[config.reconcile]", "do not enable")
}

func TestTrelloPortSkillAndCommandDocumentProviderBackedBindPayload(t *testing.T) {
	surfaces := trelloPortSurfaces(t)
	for _, name := range []string{"skill", "command"} {
		t.Run(name, func(t *testing.T) {
			trelloPortContains(t, name, trelloPortNorm(surfaces[name]),
				`"kind":"bind"`, "--ledger-mode", "--project-root", "native_type", `"card"`,
				"provider", "artifact sugar", "never opens or binds")
		})
	}
}

func TestTrelloPortSkillAndCommandDocumentReconcileObservationSeam(t *testing.T) {
	surfaces := trelloPortSurfaces(t)
	for _, name := range []string{"skill", "command"} {
		t.Run(name, func(t *testing.T) {
			trelloPortContains(t, name, trelloPortNorm(surfaces[name]),
				"--reconcile", "--reconcile-event",
				"provider_id", "scope", "item_id", "observed_at", "properties",
				"only agree is provider-backed compliance", "provider-neutral", "no provider write")
		})
	}
}

// trello_get_card is a Trello-only tool: the shared skill stays provider-neutral, so the
// command names it in its trello section and the Trello adapter owns the observation read.
func TestTrelloPortTrelloOnlyObservationToolLivesInTrelloAdapter(t *testing.T) {
	surfaces := trelloPortSurfaces(t)
	trelloPortContains(t, "command", trelloPortNorm(surfaces["command"]), "trello_get_card")
	trelloPortContains(t, "adapters/trello.md", trelloPortNorm(trelloPortRecipeFile(t, "skills", trelloPortID, "adapters", "trello.md")), "trello_get_card")
}

func TestTrelloPortSkillAndCommandDocumentNeedsItemAskPath(t *testing.T) {
	surfaces := trelloPortSurfaces(t)
	for _, name := range []string{"skill", "command"} {
		t.Run(name, func(t *testing.T) {
			trelloPortContains(t, name, trelloPortNorm(surfaces[name]),
				"needs-item", "create or link", "then bind", "lifecycle-scoped", "not repeated", "opt-out")
		})
	}
}

func TestTrelloPortReadmeAndBriefKeepProviderNeutralBoundary(t *testing.T) {
	surfaces := trelloPortSurfaces(t)
	trelloPortContains(t, "README", trelloPortNorm(surfaces["README"]),
		"provider-neutral", "by mapping", "never by grading", "--ledger-mode", `"kind":"bind"`,
		"provider recipes do not enable")
	trelloPortContains(t, "brief", trelloPortNorm(surfaces["brief"]),
		"map native state", "never enable", "never grade")
}

func TestTrelloPortBindAndReconcileSurfacesRejectLocalOnlyCompliance(t *testing.T) {
	surfaces := trelloPortSurfaces(t)
	for _, name := range []string{"skill", "command", "README"} {
		t.Run(name+"-mode-aware-bind", func(t *testing.T) {
			trelloPortContains(t, name, trelloPortNorm(surfaces[name]),
				"--ledger --checkpoint apply-start --ledger-mode")
		})
	}
	for _, name := range []string{"skill", "command"} {
		t.Run(name+"-pending-decision", func(t *testing.T) {
			trelloPortContains(t, name, trelloPortNorm(surfaces[name]), "pending decision")
		})
	}
}

func TestTrelloPortRecipeVersionAndMigrationSurface(t *testing.T) {
	if got := trelloPortString(t, trelloPortTable(t, trelloPortRecipe(t), "recipe"), "version"); got != "2.0.0" {
		t.Errorf("recipe version = %q, want 2.0.0", got)
	}
	trelloPortContains(t, "README", trelloPortRecipeFile(t, "README.md"), `version = "2.0.0"`)
	trelloPortContains(t, "recipes-catalog.md", trelloPortRead(t, "docs", "recipes-catalog.md"), `version = "2.0.0"`)
	unreleased, _, _ := strings.Cut(trelloPortRead(t, "CHANGELOG.md"), "## [0.21.0]")
	trelloPortContains(t, "unreleased CHANGELOG", unreleased, "1.3.0` → `1.4.0")
}

func TestTrelloPortSkillDocContentContract(t *testing.T) {
	skill := trelloPortRecipeFile(t, "skills", "tracker-flow", "SKILL.md")
	trelloPortLacks(t, "SKILL.md", skill, "Allow the agent to skip card creation")
	trelloPortContains(t, "SKILL.md", skill, "## Tracker", "ledger/state.json", "--compact", "cache/projects/",
		"New structured change or feature request", "missing a linked tracker item")
	trelloPortLacks(t, "SKILL.md", skill, "openspec/changes/<slug>/tracker.none")
	trelloPortContains(t, "SKILL.md", strings.ToLower(skill), "missing link", "availability failure", "do not claim")
	trelloPortContains(t, "tracker-workflow.md", trelloPortRecipeFile(t, "commands", "tracker-workflow.md"), "## Tracker")
	boot := trelloPortRead(t, "bundled-skills", "session-bootstrap", "SKILL.md")
	trelloPortContains(t, "session-bootstrap", strings.ToLower(boot), "mandatory")
	trelloPortContains(t, "session-bootstrap", boot, "## Tracker")
	trelloPortLacks(t, "session-bootstrap", boot, "only if needed")
}
