package blackbox

// Port of tests/test_tracker_ledger_witness.py (13 cases): the durable tracker
// binding witness `sync` writes at <git-common-dir>/ai-specs/ledger/witness.json,
// driven through the compiled binary.
//
// Python case -> Go test:
//   test_bound_witness_names_the_resolved_recipe           TestTrackerLedgerWitnessBoundNamesTheResolvedRecipe
//   test_ambiguous_witness_records_candidates_...          TestTrackerLedgerWitnessAmbiguousRecordsCandidatesWithoutGuessing
//   test_unbound_witness_when_no_recipe_declares_tracker   TestTrackerLedgerWitnessUnboundWhenNoRecipeDeclaresTracker
//   test_declared_not_bound_witness_when_only_config_...   TestTrackerLedgerWitnessDeclaredNotBoundWhenOnlyConfigDeclares
//   test_witness_has_no_provider_vocabulary                TestTrackerLedgerWitnessHasNoProviderVocabulary
//   test_witness_survives_resolved_config_temp_deletion    RETIRED: the sync EXIT trap and RESOLVED_CONFIG_TEMP are
//                                                          the retired shell host; the Go sync writes no such file.
//                                                          Its bound/recipe_id assertions are TestTrackerLedgerWitnessBound...
//   test_atomic_write_leaves_no_temp_residue               TestTrackerLedgerWitnessAtomicWriteLeavesNoTempResidue
//   test_no_witness_outside_a_git_repo                     TestTrackerLedgerWitnessNoneOutsideAGitRepo
//   test_linked_worktree_reads_main_checkout_witness       TestTrackerLedgerWitnessLinkedWorktreeSharesTheWitness
//   test_explicit_binding_wins_over_two_declarers          TestTrackerLedgerWitnessExplicitBindingWinsOverTwoDeclarers
//   test_disabling_the_bound_recipe_overwrites_...         TestTrackerLedgerWitnessDisablingTheBoundRecipeOverwritesIt
//   test_go_ledger_reads_the_sync_witness_from_a_linked_.. TestTrackerLedgerWitnessWorktreeGateReadsItFromALinkedWorktree
//   test_real_sync_leaves_witness_after_trap               TestTrackerLedgerWitnessRealSyncLeavesTheFourStateWitness
//
// The in-process witness tests in internal/sync/bindings_test.go (the lines the
// batch plan names) pin the mechanism; these are the process-boundary form.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

const (
	tlwTracker         = "[recipes.test-tracker-ledger]\nenabled = true\nversion = \"1.0.0\"\n"
	tlwTrackerConflict = "[recipes.test-tracker-ledger-conflict]\nenabled = true\nversion = \"1.0.0\"\n"
	tlwNonTracker      = "[recipes.test-fixture]\nenabled = true\nversion = \"1.0.0\"\n"
	tlwDeclaration     = "schema: spec-driven\n\ntracking:\n  tracker: trello\n  board_id: \"69ec097f13e2d38ecd89a557\"\n"
)

// tlwWitness is the witness document; every key is decoded so a stray provider
// key is visible to the vocabulary test through the raw map.
type tlwWitness struct {
	V          int      `json:"v"`
	Capability string   `json:"capability"`
	State      string   `json:"state"`
	RecipeID   string   `json:"recipe_id"`
	Candidates []string `json:"candidates"`
	WrittenAt  string   `json:"written_at"`
}

func tlwGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return string(out)
}

// tlwCommonDir is the git common dir, "" outside a repository.
func tlwCommonDir(dir string) string {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// tlwHome is an isolated home whose catalog carries the two internal tracker
// fixture recipes beside the public ones.
func tlwHome(t *testing.T) string {
	t.Helper()
	home := IsolatedHome(t, true)
	for _, id := range []string{"test-tracker-ledger", "test-tracker-ledger-conflict", "test-fixture"} {
		fixture := filepath.Join(repoRoot, "tests", "fixtures", "recipes", id)
		dir := PopulateCatalog(t, home, id, ReadFile(t, filepath.Join(fixture, "recipe.toml")))
		// Link the whole fixture so its skills and assets resolve too.
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(fixture, dir); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

type tlwRig struct {
	t    *testing.T
	home string
	tmp  string
}

func tlwNewRig(t *testing.T) *tlwRig {
	t.Helper()
	return &tlwRig{t: t, home: tlwHome(t), tmp: TempDir(t)}
}

func (r *tlwRig) run(project string, args ...string) Result {
	r.t.Helper()
	return RunWith(r.t, project, Options{
		Home: r.home, TmpDir: r.tmp,
		Env: map[string]string{"AI_SPECS_ALLOW_INTERNAL_TEST_RECIPES": "1"},
	}, args...)
}

func (r *tlwRig) sync(project string) {
	r.t.Helper()
	if res := r.run(project, "sync"); res.Code != 0 {
		r.t.Fatalf("sync exit = %d\nstdout:\n%s\nstderr:\n%s", res.Code, res.Stdout, res.Stderr)
	}
}

const tlwManifestHead = "[project]\nname = 'witness'\n\n[agents]\nenabled = ['claude']\n"

// tlwProject builds <base>/repo with the manifest, an optional openspec
// declaration, and a git repository unless noGit is set.
func tlwProject(t *testing.T, base, recipes, declaration string, noGit bool) string {
	t.Helper()
	root := filepath.Join(base, "repo")
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), tlwManifestHead+"\n"+recipes)
	if declaration != "" {
		WriteFile(t, filepath.Join(root, "openspec", "config.yaml"), declaration)
	}
	if !noGit {
		tlwGit(t, root, "init", "-q")
	}
	return root
}

func tlwWitnessPath(t *testing.T, root string) string {
	t.Helper()
	common := tlwCommonDir(root)
	if common == "" {
		t.Fatalf("expected a git common dir for %s", root)
	}
	return filepath.Join(common, "ai-specs", "ledger", "witness.json")
}

func tlwReadWitness(t *testing.T, root string) tlwWitness {
	t.Helper()
	var w tlwWitness
	if err := json.Unmarshal([]byte(ReadFile(t, tlwWitnessPath(t, root))), &w); err != nil {
		t.Fatalf("witness is not JSON: %v", err)
	}
	return w
}

// tlwSyncedWitness syncs a fresh project and returns its witness.
func tlwSyncedWitness(t *testing.T, recipes, declaration string) tlwWitness {
	t.Helper()
	rig := tlwNewRig(t)
	root := tlwProject(t, TempDir(t), recipes, declaration, false)
	rig.sync(root)
	return tlwReadWitness(t, root)
}

func tlwCommit(t *testing.T, root string) {
	t.Helper()
	tlwGit(t, root, "config", "user.email", "t@t.t")
	tlwGit(t, root, "config", "user.name", "t")
	WriteFile(t, filepath.Join(root, "README.md"), "x\n")
	tlwGit(t, root, "add", "-A")
	tlwGit(t, root, "commit", "-qm", "init")
}

func TestTrackerLedgerWitnessBoundNamesTheResolvedRecipe(t *testing.T) {
	w := tlwSyncedWitness(t, tlwTracker, "")
	if w.V != 1 || w.Capability != "tracker" || w.State != "bound" || w.RecipeID != "test-tracker-ledger" {
		t.Fatalf("witness = %+v, want v1 tracker bound test-tracker-ledger", w)
	}
	if len(w.Candidates) != 0 {
		t.Fatalf("candidates = %v, want none", w.Candidates)
	}
	if !strings.HasSuffix(w.WrittenAt, "Z") {
		t.Fatalf("written_at = %q, want a UTC stamp ending in Z", w.WrittenAt)
	}
}

func TestTrackerLedgerWitnessAmbiguousRecordsCandidatesWithoutGuessing(t *testing.T) {
	w := tlwSyncedWitness(t, tlwTracker+tlwTrackerConflict, "")
	if w.State != "ambiguous" {
		t.Fatalf("state = %q, want ambiguous", w.State)
	}
	got := append([]string(nil), w.Candidates...)
	sort.Strings(got)
	if want := []string{"test-tracker-ledger", "test-tracker-ledger-conflict"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates = %v, want %v", got, want)
	}
	// No provider is guessed or selected (D6): no bound recipe id at all.
	if w.RecipeID != "" {
		t.Fatalf("recipe_id = %q, want empty", w.RecipeID)
	}
}

func TestTrackerLedgerWitnessUnboundWhenNoRecipeDeclaresTracker(t *testing.T) {
	w := tlwSyncedWitness(t, "", "")
	if w.State != "unbound" || w.RecipeID != "" || len(w.Candidates) != 0 {
		t.Fatalf("witness = %+v, want unbound with no recipe and no candidates", w)
	}
}

func TestTrackerLedgerWitnessDeclaredNotBoundWhenOnlyConfigDeclares(t *testing.T) {
	w := tlwSyncedWitness(t, tlwNonTracker, tlwDeclaration)
	if w.State != "declared-not-bound" || w.RecipeID != "" || len(w.Candidates) != 0 {
		t.Fatalf("witness = %+v, want declared-not-bound with no recipe and no candidates", w)
	}
}

func TestTrackerLedgerWitnessHasNoProviderVocabulary(t *testing.T) {
	rig := tlwNewRig(t)
	root := tlwProject(t, TempDir(t), tlwTracker, "", false)
	rig.sync(root)
	var raw map[string]any
	if err := json.Unmarshal([]byte(ReadFile(t, tlwWitnessPath(t, root))), &raw); err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"board_id", "board", "list", "trello", "provider"} {
		if _, ok := raw[banned]; ok {
			t.Errorf("witness carries provider key %q: %v", banned, raw)
		}
	}
}

func TestTrackerLedgerWitnessAtomicWriteLeavesNoTempResidue(t *testing.T) {
	rig := tlwNewRig(t)
	root := tlwProject(t, TempDir(t), tlwTracker, "", false)
	rig.sync(root)
	dir := filepath.Dir(tlwWitnessPath(t, root))
	if _, err := os.Stat(filepath.Join(dir, "witness.json")); err != nil {
		t.Fatalf("witness.json missing: %v", err)
	}
	residue, err := filepath.Glob(filepath.Join(dir, "witness.json.tmp.*"))
	if err != nil || len(residue) != 0 {
		t.Fatalf("temp residue = %v (err %v), want none", residue, err)
	}
}

func TestTrackerLedgerWitnessNoneOutsideAGitRepo(t *testing.T) {
	rig := tlwNewRig(t)
	root := tlwProject(t, TempDir(t), tlwTracker, "", true)
	rig.sync(root)
	if common := tlwCommonDir(root); common != "" {
		t.Fatalf("git common dir = %q, want none outside a repository", common)
	}
	// The Python case stopped at the rev-parse above; assert that no witness
	// landed anywhere under the project either.
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err == nil && info.Name() == "witness.json" {
			t.Errorf("unexpected witness at %s", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTrackerLedgerWitnessLinkedWorktreeSharesTheWitness(t *testing.T) {
	rig := tlwNewRig(t)
	base := TempDir(t)
	root := tlwProject(t, base, tlwTracker, "", false)
	tlwCommit(t, root)
	linked := filepath.Join(base, "linked")
	tlwGit(t, root, "worktree", "add", "-q", linked, "-b", "linked-branch")

	rig.sync(root)

	// The linked worktree has its own .git file but one shared common dir.
	if info, err := os.Stat(filepath.Join(linked, ".git")); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("linked/.git must be a file: %v", err)
	}
	if got, want := tlwCommonDir(linked), tlwCommonDir(root); got == "" || got != want {
		t.Fatalf("linked common dir = %q, want %q", got, want)
	}
	if w := tlwReadWitness(t, linked); w.State != "bound" {
		t.Fatalf("witness read from the linked worktree = %+v, want bound", w)
	}
	if _, err := os.Stat(filepath.Join(linked, ".git", "ai-specs")); err == nil {
		t.Fatal("the linked worktree grew its own ai-specs state")
	}
}

func TestTrackerLedgerWitnessExplicitBindingWinsOverTwoDeclarers(t *testing.T) {
	w := tlwSyncedWitness(t, tlwTracker+tlwTrackerConflict+
		"[[bindings]]\ncapability = \"tracker\"\nrecipe = \"test-tracker-ledger-conflict\"\n", "")
	if w.State != "bound" || w.RecipeID != "test-tracker-ledger-conflict" {
		t.Fatalf("witness = %+v, want bound to test-tracker-ledger-conflict", w)
	}
}

func TestTrackerLedgerWitnessDisablingTheBoundRecipeOverwritesIt(t *testing.T) {
	rig := tlwNewRig(t)
	root := tlwProject(t, TempDir(t), tlwTracker, "", false)
	rig.sync(root)
	if w := tlwReadWitness(t, root); w.State != "bound" {
		t.Fatalf("first witness = %+v, want bound", w)
	}
	// The recipe list shrinks to none: the next sync must deactivate the witness,
	// never leave a disabled provider active.
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), tlwManifestHead)
	rig.sync(root)
	if w := tlwReadWitness(t, root); w.State != "unbound" || w.RecipeID != "" {
		t.Fatalf("re-synced witness = %+v, want unbound with no recipe", w)
	}
}

func TestTrackerLedgerWitnessWorktreeGateReadsItFromALinkedWorktree(t *testing.T) {
	rig := tlwNewRig(t)
	base := TempDir(t)
	root := tlwProject(t, base, tlwTracker, "", false)
	tlwCommit(t, root)
	linked := filepath.Join(base, "linked")
	tlwGit(t, root, "worktree", "add", "-q", linked, "-b", "linked-branch")

	rig.sync(root)

	res := rig.run(linked, "worktree-gate", "--ledger", "--checkpoint", "apply-start",
		"--ledger-mode", "warn", "--project-root")
	if res.Code != 0 || res.Stderr != "" {
		t.Fatalf("worktree-gate --ledger = (%d, stderr %q), want (0, empty)\n%s", res.Code, res.Stderr, res.Stdout)
	}
	var verdict struct {
		Active   bool   `json:"active"`
		Decision string `json:"decision"`
		Identity struct {
			Branch string `json:"branch"`
		} `json:"identity"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &verdict); err != nil {
		t.Fatalf("verdict is not JSON: %v\n%s", err, res.Stdout)
	}
	if !verdict.Active || verdict.Decision != "allow" || verdict.Identity.Branch != "linked-branch" {
		t.Fatalf("verdict = %+v, want active allow on linked-branch\n%s", verdict, res.Stdout)
	}
}

func TestTrackerLedgerWitnessRealSyncLeavesTheFourStateWitness(t *testing.T) {
	home := IsolatedHome(t, true)
	tmp := TempDir(t)
	workspace := filepath.Join(TempDir(t), "workspace")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	opts := Options{Home: home, TmpDir: tmp}
	if res := RunWith(t, workspace, opts, "init"); res.Code != 0 {
		t.Fatalf("init exit = %d\n%s", res.Code, res.Output())
	}
	WriteFile(t, filepath.Join(workspace, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'witness-e2e'\n\n[agents]\nenabled = ['claude']\n\n"+
			"[recipes.trello-mcp-workflow]\nenabled = true\n"+
			"[recipes.trello-mcp-workflow.config]\nboard_id = '69ec097f13e2d38ecd89a557'\n")
	tlwGit(t, workspace, "init", "-q")
	if res := RunWith(t, workspace, opts, "sync"); res.Code != 0 {
		t.Fatalf("sync exit = %d\n%s", res.Code, res.Output())
	}
	if tlwCommonDir(workspace) == "" {
		t.Fatal("expected a git common dir after sync")
	}
	if _, err := os.Stat(tlwWitnessPath(t, workspace)); err != nil {
		t.Fatalf("witness must exist after a real sync: %v", err)
	}
	if w := tlwReadWitness(t, workspace); w.State != "bound" || w.RecipeID != "trello-mcp-workflow" {
		t.Fatalf("witness = %+v, want bound to trello-mcp-workflow", w)
	}
}
