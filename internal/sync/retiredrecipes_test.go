package sync

// ROB-17 (Checo R1 on PR #794): a retired recipe is invisible to the prune
// plan without a manifest write, the drop lands only after the prune
// preflight, and a retired entry the remover cannot cut never aborts sync.

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLoadPruneInputsTreatsARetiredRecipeAsRemoved(t *testing.T) {
	root := t.TempDir()
	manifest := "[recipes.\"session-context\"]\nenabled = true\nversion = \"2.0.0\"\n"
	spineWrite(t, materializeManifestPath(root), manifest, 0o644)

	// The empty home has no catalog: reading session-context's recipe.toml
	// would fail, and the prune plan would be skipped.
	enabled, hooks, commands, err := loadPruneInputs(root, t.TempDir())
	if err != nil {
		t.Fatalf("loadPruneInputs: %v", err)
	}
	if slices.Contains(enabled, "session-context") || len(hooks) != 0 || len(commands) != 0 {
		t.Fatalf("retired recipe reached the prune inputs: enabled=%v hooks=%v commands=%v", enabled, hooks, commands)
	}
	if got, _ := os.ReadFile(materializeManifestPath(root)); string(got) != manifest {
		t.Fatalf("loadPruneInputs wrote the manifest:\n%s", got)
	}
}

func TestSyncKeepsARetiredRecipeWhenThePrunePreflightFails(t *testing.T) {
	home, project := agentLeftoverFixture(t, "['claude', 'cursor', 'pi']")
	if stderr := runSyncCase(t, home, project); stderr != "" {
		t.Fatalf("seed sync stderr = %q", stderr)
	}
	// A retired agent whose directory resolves outside the project makes the
	// prune preflight refuse (TestSyncRetiredAgentRefusalPrecedesEveryDelete).
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.Rename(filepath.Join(project, ".pi"), outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(project, ".pi")); err != nil {
		t.Fatal(err)
	}
	retireAgents(t, project, "['cursor']")
	manifestPath := materializeManifestPath(project)
	before, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	withRetired := string(before) + "\n[recipes.session-context]\nenabled = true\n"
	spineWrite(t, manifestPath, withRetired, 0o644)

	var out, stderr bytes.Buffer
	if rc := Run([]string{"sync", project}, home, strings.NewReader(""), &out, &stderr); rc != 1 {
		t.Fatalf("sync rc=%d, want 1 (stdout=%s stderr=%s)", rc, out.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "ERROR: cannot prune agent leftovers: refuse to write ") {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if got, _ := os.ReadFile(manifestPath); string(got) != withRetired {
		t.Fatalf("a failed preflight still rewrote the manifest:\n%s", got)
	}
	if strings.Contains(out.String(), "is retired") {
		t.Fatalf("the retirement notice was printed before the preflight passed:\n%s", out.String())
	}
}

func TestDropRetiredRecipesWarnsWhenItCannotCutTheEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ai-specs.toml")
	manifest := "[recipes]\nsession-context = { enabled = true }\n"
	spineWrite(t, path, manifest, 0o644)
	var out, stderr bytes.Buffer
	dropRetiredRecipes(path, &out, &stderr)
	if out.Len() != 0 {
		t.Fatalf("stdout = %q", out.String())
	}
	want := "  ! recipe 'session-context' is retired (now core: session-bootstrap, context-precedence) but could not be removed from ai-specs/ai-specs.toml; delete it by hand:"
	if !strings.HasPrefix(stderr.String(), want) {
		t.Fatalf("stderr = %q, want prefix %q", stderr.String(), want)
	}
	if got, _ := os.ReadFile(path); string(got) != manifest {
		t.Fatalf("manifest changed:\n%s", got)
	}
}

func TestSyncWarnsAndSucceedsOnUncuttableRetiredRecipe(t *testing.T) {
	home, project := agentLeftoverFixture(t, "['claude']")
	manifestPath := materializeManifestPath(project)
	before, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	withInline := string(before) + "\n[recipes]\nsession-context = { enabled = true }\n"
	spineWrite(t, manifestPath, withInline, 0o644)

	var out, stderr bytes.Buffer
	if rc := Run([]string{"sync", project}, home, strings.NewReader(""), &out, &stderr); rc != 0 {
		t.Fatalf("sync rc=%d, want 0 (stdout=%s stderr=%s)", rc, out.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "  ! recipe 'session-context' is retired") {
		t.Fatalf("stderr = %q, want the retirement warning", stderr.String())
	}
	if got, _ := os.ReadFile(manifestPath); string(got) != withInline {
		t.Fatalf("manifest changed:\n%s", got)
	}
}

// ROB-7 R2 (Checo on PR #794): when the prune inputs are invalid the prune plan
// is skipped, so the retired-recipe drop must be skipped too and sync must not
// touch the manifest before materialization fails.
func TestSyncKeepsARetiredRecipeWhenThePruneInputsAreInvalid(t *testing.T) {
	home, project := agentLeftoverFixture(t, "['claude']")
	manifestPath := materializeManifestPath(project)
	before, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	// "ghost" has no recipe.toml in the catalog, so loadPruneInputs fails.
	withRetired := string(before) + "\n[recipes.session-context]\nenabled = true\n\n[recipes.ghost]\nenabled = true\n"
	spineWrite(t, manifestPath, withRetired, 0o644)

	var out, stderr bytes.Buffer
	if rc := Run([]string{"sync", project}, home, strings.NewReader(""), &out, &stderr); rc == 0 {
		t.Fatalf("sync rc=0, want a failure (stdout=%s stderr=%s)", out.String(), stderr.String())
	}
	if got, _ := os.ReadFile(manifestPath); string(got) != withRetired {
		t.Fatalf("invalid prune inputs still rewrote the manifest:\n%s", got)
	}
	if strings.Contains(out.String(), "is retired") {
		t.Fatalf("the retirement notice was printed although the prune plan was skipped:\n%s", out.String())
	}
}
