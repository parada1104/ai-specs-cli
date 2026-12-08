package blackbox

// Regression for the tracker-ledger outage (odd/tasks/ledger-unbound.md, L3): a
// fixture project built INSIDE another ai-specs project's work tree, with no
// repository of its own, made `sync` write its tracker-less witness and its hooks
// into the enclosing project's .git. Driven through the compiled binary.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const tleWorktreeFlow = "[recipes.worktree-flow]\nenabled = true\n"

var tleHooks = []string{"pre-push", "post-merge", "post-checkout"}

// tleReason is the sentence every refusal and warning about an enclosed project shares.
func tleReason(root, top string) string {
	return root + " is an ai-specs project without its own git repository, and git resolves it to " +
		"the enclosing project " + top + "; run `git init` in " + root + " or move it outside " + top
}

// tleSnapshot is the bytes of a file, or its absence.
type tleSnapshot struct {
	data   string
	exists bool
}

func tleRead(path string) tleSnapshot {
	data, err := os.ReadFile(path)
	return tleSnapshot{data: string(data), exists: err == nil}
}

// tleOuter builds a synced outer project, bound to the test tracker, with its hooks.
func tleOuter(t *testing.T, rig *tlwRig) string {
	t.Helper()
	outer := filepath.Join(TempDir(t), "outer")
	WriteFile(t, filepath.Join(outer, "ai-specs", "ai-specs.toml"),
		tlwManifestHead+"\n"+tlwTracker+tleWorktreeFlow)
	tlwGit(t, outer, "init", "-q")
	tlwCommit(t, outer) // a born branch, so a ledger write has an identity to land on
	rig.sync(outer)
	if w := tlwReadWitness(t, outer); w.State != "bound" {
		t.Fatalf("outer witness = %+v, want bound", w)
	}
	for _, hook := range tleHooks {
		if !tleRead(filepath.Join(outer, ".git", "hooks", hook)).exists {
			t.Fatalf("outer hook %s was not materialized", hook)
		}
	}
	return outer
}

func tleNested(t *testing.T, outer string, recipes string) string {
	t.Helper()
	nested := filepath.Join(outer, "fixtures", "leg", "project")
	WriteFile(t, filepath.Join(nested, "ai-specs", "ai-specs.toml"), tlwManifestHead+"\n"+recipes)
	return nested
}

func TestTrackerLedgerEnclosingSyncLeavesTheEnclosingRepositoryAlone(t *testing.T) {
	rig := tlwNewRig(t)
	outer := tleOuter(t, rig)
	outerGit := filepath.Join(outer, ".git")
	witness := tleRead(filepath.Join(outerGit, "ai-specs", "ledger", "witness.json"))
	hooks := map[string]tleSnapshot{}
	for _, hook := range tleHooks {
		hooks[hook] = tleRead(filepath.Join(outerGit, "hooks", hook))
	}

	nested := tleNested(t, outer, tlwNonTracker+tleWorktreeFlow)
	res := rig.run(nested, "sync")

	if res.Code != 0 {
		t.Fatalf("nested sync exit = %d, want 0\nstdout:\n%s\nstderr:\n%s", res.Code, res.Stdout, res.Stderr)
	}
	if got := tleRead(filepath.Join(outerGit, "ai-specs", "ledger", "witness.json")); got != witness {
		t.Errorf("outer witness changed:\nwas: %q\nnow: %q", witness.data, got.data)
	}
	if w := tlwReadWitness(t, outer); w.State != "bound" || w.RecipeID != "test-tracker-ledger" {
		t.Errorf("outer witness = %+v, want still bound to test-tracker-ledger", w)
	}
	for _, hook := range tleHooks {
		if got := tleRead(filepath.Join(outerGit, "hooks", hook)); got != hooks[hook] {
			t.Errorf("outer hook %s changed", hook)
		}
	}
	want := "tracker witness not written: " + tleReason(nested, outer)
	if !strings.Contains(res.Output(), want) {
		t.Errorf("sync output lacks the warning %q\nstdout:\n%s\nstderr:\n%s", want, res.Stdout, res.Stderr)
	}
	// The project is treated as a non-git project: its hooks stay under its own root.
	for _, hook := range tleHooks {
		if !tleRead(filepath.Join(nested, ".git", "hooks", hook)).exists {
			t.Errorf("nested hook %s did not land under %s/.git/hooks", hook, nested)
		}
	}
	if _, err := os.Stat(filepath.Join(nested, ".git", "ai-specs")); err == nil {
		t.Errorf("nested project grew a witness under its own .git")
	}
}

func TestTrackerLedgerEnclosingChangesTrackerRefusesBeforeAnyWrite(t *testing.T) {
	rig := tlwNewRig(t)
	outer := tleOuter(t, rig)
	state := filepath.Join(outer, ".git", "ai-specs", "ledger", "state.json")
	before := tleRead(state)
	nested := tleNested(t, outer, tlwNonTracker+tleWorktreeFlow)

	res := RunWith(t, nested, Options{
		Home: rig.home, TmpDir: rig.tmp, NoProjectPath: true,
		Env: map[string]string{"AI_SPECS_ALLOW_INTERNAL_TEST_RECIPES": "1"},
	}, "changes", "tracker", "--root", nested, "--link", "CARD1")

	want := "changes tracker: refusing to write the ledger: " + tleReason(nested, outer) + "\n"
	if res.Code == 0 || res.Stderr != want {
		t.Fatalf("changes tracker --link = (%d, stderr %q), want non-zero with stderr %q\nstdout:\n%s",
			res.Code, res.Stderr, want, res.Stdout)
	}
	if got := tleRead(state); got != before {
		t.Fatalf("outer ledger state changed:\nwas: %+v\nnow: %+v", before, got)
	}
}

// The other ledger write verbs share the refusal: the gate's machine write and the
// plan ledger's workstream record refuse before any IO, and the outer ledger is intact.
func TestTrackerLedgerEnclosingLedgerWriteVerbsRefuseBeforeAnyWrite(t *testing.T) {
	rig := tlwNewRig(t)
	outer := tleOuter(t, rig)
	state := filepath.Join(outer, ".git", "ai-specs", "ledger", "state.json")
	before := tleRead(state)
	nested := tleNested(t, outer, tlwNonTracker+tleWorktreeFlow)

	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"worktree-gate", "--ledger", "--checkpoint", "pr-review", "--project-root", nested,
			"--write", `{"kind":"close"}`}, 2, "worktree-gate: refusing to write the ledger: "},
		{[]string{"changes", "workstream", "--root", nested, "--reason", "probe"}, 1, "refusing to write the ledger: "},
	} {
		res := RunWith(t, nested, Options{
			Home: rig.home, TmpDir: rig.tmp, NoProjectPath: true,
			Env: map[string]string{"AI_SPECS_ALLOW_INTERNAL_TEST_RECIPES": "1"},
		}, tc.args...)
		if res.Code != tc.code || !strings.Contains(res.Stderr, tc.want+tleReason(nested, outer)) {
			t.Fatalf("%v = (%d, stderr %q), want %d with %q\nstdout:\n%s",
				tc.args, res.Code, res.Stderr, tc.code, tc.want+tleReason(nested, outer), res.Stdout)
		}
		if got := tleRead(state); got != before {
			t.Fatalf("%v changed the outer ledger state:\nwas: %+v\nnow: %+v", tc.args, before, got)
		}
	}
}

// The control: a nested project with its own repository keeps its own witness.
func TestTrackerLedgerEnclosingNestedProjectWithItsOwnRepositoryKeepsItsOwnWitness(t *testing.T) {
	rig := tlwNewRig(t)
	outer := tleOuter(t, rig)
	outerWitness := tleRead(filepath.Join(outer, ".git", "ai-specs", "ledger", "witness.json"))

	nested := tleNested(t, outer, tlwTracker+tleWorktreeFlow)
	tlwGit(t, nested, "init", "-q")
	rig.sync(nested)

	if got := tlwCommonDir(nested); got != filepath.Join(nested, ".git") {
		t.Fatalf("nested common dir = %q, want its own .git", got)
	}
	if w := tlwReadWitness(t, nested); w.State != "bound" || w.RecipeID != "test-tracker-ledger" {
		t.Fatalf("nested witness = %+v, want bound to test-tracker-ledger in its own .git", w)
	}
	if got := tleRead(filepath.Join(outer, ".git", "ai-specs", "ledger", "witness.json")); got != outerWitness {
		t.Fatalf("outer witness changed by a nested project with its own repository")
	}
}
