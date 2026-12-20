package config

// ROB-14 C3: MigrateTrackerRecipe rewrites [recipes.trello-mcp-workflow] to
// [recipes.tracker-flow] with provider = "trello" and every other key verbatim;
// MigrateRetiredRecipeOverrides moves the project-owned overrides tree. Every
// refusal leaves ai-specs.toml and the overrides tree untouched.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/lock"
)

const trelloSection = "[project]\nname = 'fixture'\n\n" +
	"[recipes.trello-mcp-workflow]\nenabled = true\n\n" +
	"[recipes.trello-mcp-workflow.config]\n" +
	"board_id = \"69ec097f13e2d38ecd89a557\"  # the board\n" +
	"default_list = 'Doing'\n" +
	"board_isolation = { forbidden_tools = [\"trello_get_my_cards\"] }\n\n" +
	"# remote reconciliation\n" +
	"[recipes.trello-mcp-workflow.config.reconcile]\n" +
	"scope_field = \"board_id\"\nmax_age_seconds = 900\n\n" +
	"[[recipes.trello-mcp-workflow.config.reconcile.expectations]]\n" +
	"event = \"delivery\"\nproperty = \"list\"\nconfig_field = \"default_list\"\n"

// TestMigrateTrackerRecipeRenamesTheTrelloSectionVerbatim: the rewrite keeps every
// key, comment and sub-table, and adds provider = "trello" first in the config.
func TestMigrateTrackerRecipeRenamesTheTrelloSectionVerbatim(t *testing.T) {
	path := writeVCSManifest(t, trelloSection)
	oldID, provider, err := MigrateTrackerRecipe(path)
	if err != nil || oldID != "trello-mcp-workflow" || provider != "trello" {
		t.Fatalf("MigrateTrackerRecipe = (%q, %q, %v), want trello-mcp-workflow/trello", oldID, provider, err)
	}
	want := "[project]\nname = 'fixture'\n\n" +
		"[recipes.tracker-flow]\nenabled = true\n\n" +
		"[recipes.tracker-flow.config]\nprovider = \"trello\"\n" +
		"board_id = \"69ec097f13e2d38ecd89a557\"  # the board\n" +
		"default_list = 'Doing'\n" +
		"board_isolation = { forbidden_tools = [\"trello_get_my_cards\"] }\n\n" +
		"# remote reconciliation\n" +
		"[recipes.tracker-flow.config.reconcile]\n" +
		"scope_field = \"board_id\"\nmax_age_seconds = 900\n\n" +
		"[[recipes.tracker-flow.config.reconcile.expectations]]\n" +
		"event = \"delivery\"\nproperty = \"list\"\nconfig_field = \"default_list\"\n"
	if got := readVCSManifest(t, path); got != want {
		t.Fatalf("ai-specs.toml:\n%s\nwant:\n%s", got, want)
	}
}

// TestMigrateTrackerRecipeAddsAConfigTableWhenNoneIsDeclared: a bare section gets
// its provider from a new [recipes.tracker-flow.config] table at EOF.
func TestMigrateTrackerRecipeAddsAConfigTableWhenNoneIsDeclared(t *testing.T) {
	path := writeVCSManifest(t, "[recipes.trello-mcp-workflow]\nenabled = false\n")
	if _, _, err := MigrateTrackerRecipe(path); err != nil {
		t.Fatalf("MigrateTrackerRecipe: %v", err)
	}
	want := "[recipes.tracker-flow]\nenabled = false\n\n[recipes.tracker-flow.config]\nprovider = \"trello\"\n"
	if got := readVCSManifest(t, path); got != want {
		t.Fatalf("ai-specs.toml:\n%s\nwant:\n%s", got, want)
	}
}

// TestMigrateTrackerRecipeRewritesTheBindingNamingTheOldID: a [[bindings]] entry
// naming the retired id resolves to tracker-flow; other bindings are untouched.
func TestMigrateTrackerRecipeRewritesTheBindingNamingTheOldID(t *testing.T) {
	body := trelloSection + "\n[[bindings]]\ncapability = 'tracker'\nrecipe = 'trello-mcp-workflow'\n\n" +
		"[[bindings]]\ncapability = 'vcs-pr-flow'\nrecipe = 'vcs-flow'\n"
	path := writeVCSManifest(t, body)
	if _, _, err := MigrateTrackerRecipe(path); err != nil {
		t.Fatalf("MigrateTrackerRecipe: %v", err)
	}
	got := readVCSManifest(t, path)
	if strings.Contains(got, "recipe = 'trello-mcp-workflow'") {
		t.Fatalf("manifest still binds the retired id:\n%s", got)
	}
	if !strings.Contains(got, "[[bindings]]\ncapability = 'tracker'\nrecipe = 'tracker-flow'\n") ||
		!strings.Contains(got, "[[bindings]]\ncapability = 'vcs-pr-flow'\nrecipe = 'vcs-flow'\n") {
		t.Fatalf("bindings after migration:\n%s", got)
	}
}

// TestMigrateTrackerRecipeRefusesAndLeavesTheManifestUntouched covers the three
// fail-closed cases: provider already set, both ids declared, a non-table section.
func TestMigrateTrackerRecipeRefusesAndLeavesTheManifestUntouched(t *testing.T) {
	cases := map[string]struct{ body, wantErr string }{
		"provider already set": {
			body:    "[recipes.trello-mcp-workflow]\nenabled = true\n[recipes.trello-mcp-workflow.config]\nprovider = 'linear'\n",
			wantErr: "[recipes.trello-mcp-workflow.config] already sets provider",
		},
		"both ids declared": {
			body:    "[recipes.trello-mcp-workflow]\nenabled = true\n[recipes.tracker-flow]\nenabled = true\n",
			wantErr: "declares both [recipes.trello-mcp-workflow] and [recipes.tracker-flow]",
		},
		"not a table": {
			body:    "[recipes]\ntrello-mcp-workflow = false\n",
			wantErr: "[recipes.trello-mcp-workflow] is not a table",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			path := writeVCSManifest(t, tc.body)
			oldID, provider, err := MigrateTrackerRecipe(path)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) ||
				!strings.Contains(err.Error(), "ai-specs.toml was not modified") {
				t.Fatalf("MigrateTrackerRecipe = (%q, %q, %v), want an error containing %q", oldID, provider, err, tc.wantErr)
			}
			if got := readVCSManifest(t, path); got != tc.body {
				t.Fatalf("ai-specs.toml changed:\n%s\nwant:\n%s", got, tc.body)
			}
		})
	}
}

// TestMigrateTrackerRecipeIsANoOpWithoutTheTrelloSection: a manifest without the
// retired id (including one that already declares tracker-flow) is not rewritten.
func TestMigrateTrackerRecipeIsANoOpWithoutTheTrelloSection(t *testing.T) {
	cases := map[string]string{
		"no recipes":        "[project]\nname = 'x'\n",
		"tracker-flow only": "[recipes.tracker-flow]\nenabled = true\n[recipes.tracker-flow.config]\nprovider = 'linear'\n",
		"jinna-mcp-recipe":  "[recipes.jinna-mcp-recipe]\nenabled = true\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			path := writeVCSManifest(t, body)
			oldID, provider, err := MigrateTrackerRecipe(path)
			if err != nil || oldID != "" || provider != "" {
				t.Fatalf("MigrateTrackerRecipe = (%q, %q, %v), want a no-op", oldID, provider, err)
			}
			if got := readVCSManifest(t, path); got != body {
				t.Fatalf("ai-specs.toml changed:\n%s", got)
			}
		})
	}
}

// TestMigrateTrackerRecipeNeverMigratesJinnaMCPRecipe: jinna-mcp-recipe stays a
// standalone MCP recipe, even next to a migrated trello section.
func TestMigrateTrackerRecipeNeverMigratesJinnaMCPRecipe(t *testing.T) {
	body := "[recipes.jinna-mcp-recipe]\nenabled = true\n[recipes.jinna-mcp-recipe.config]\nproject = 'x'\n" + trelloSection
	path := writeVCSManifest(t, body)
	if _, _, err := MigrateTrackerRecipe(path); err != nil {
		t.Fatalf("MigrateTrackerRecipe: %v", err)
	}
	got := readVCSManifest(t, path)
	if !strings.HasPrefix(got, "[recipes.jinna-mcp-recipe]\nenabled = true\n[recipes.jinna-mcp-recipe.config]\nproject = 'x'\n") {
		t.Fatalf("jinna-mcp-recipe was rewritten:\n%s", got)
	}
}

// writeOverridesTree places a user template under ai-specs/recipes/<id>/overrides.
func writeOverridesTree(t *testing.T, root, id, body string) string {
	t.Helper()
	dir := filepath.Join(root, "ai-specs", "recipes", id, "overrides", "templates")
	mustMkdirAll(t, dir)
	file := filepath.Join(dir, "card-bug.md")
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

// TestMigrateRetiredRecipeOverridesMovesTheTree: the old overrides tree is renamed
// to the new id with its bytes intact; a second call is a no-op.
func TestMigrateRetiredRecipeOverridesMovesTheTree(t *testing.T) {
	root := t.TempDir()
	const body = "# my card\n"
	writeOverridesTree(t, root, "trello-mcp-workflow", body)

	moved, err := MigrateRetiredRecipeOverrides(root, "trello-mcp-workflow", "tracker-flow")
	if err != nil || !moved {
		t.Fatalf("MigrateRetiredRecipeOverrides = (%v, %v), want (true, nil)", moved, err)
	}
	if _, err := os.Lstat(filepath.Join(root, "ai-specs/recipes/trello-mcp-workflow/overrides")); !os.IsNotExist(err) {
		t.Fatalf("old overrides still present (err=%v)", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "ai-specs/recipes/tracker-flow/templates/card-bug.md"))
	if err != nil || string(got) != body {
		t.Fatalf("moved template = %q, %v; want %q", got, err, body)
	}
	moved, err = MigrateRetiredRecipeOverrides(root, "trello-mcp-workflow", "tracker-flow")
	if err != nil || moved {
		t.Fatalf("second MigrateRetiredRecipeOverrides = (%v, %v), want (false, nil)", moved, err)
	}
}

// TestMigrateRetiredRecipeOverridesIsANoOpWhenTheOldTreeIsAbsent.
func TestMigrateRetiredRecipeOverridesIsANoOpWhenTheOldTreeIsAbsent(t *testing.T) {
	root := t.TempDir()
	moved, err := MigrateRetiredRecipeOverrides(root, "trello-mcp-workflow", "tracker-flow")
	if err != nil || moved {
		t.Fatalf("MigrateRetiredRecipeOverrides = (%v, %v), want (false, nil)", moved, err)
	}
}

// TestMigrateRetiredRecipeOverridesKeepsBothTreesWhenTheNewOneExists: nothing
// moves, the error sentinel lets sync print the keep notice, and both trees stay.
func TestMigrateRetiredRecipeOverridesKeepsBothTreesWhenTheNewOneExists(t *testing.T) {
	root := t.TempDir()
	oldFile := writeOverridesTree(t, root, "trello-mcp-workflow", "old\n")
	newDir := filepath.Join(root, "ai-specs", "recipes", "tracker-flow", "templates")
	mustMkdirAll(t, newDir)
	newFile := filepath.Join(newDir, "card-bug.md")
	if err := os.WriteFile(newFile, []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	moved, err := MigrateRetiredRecipeOverrides(root, "trello-mcp-workflow", "tracker-flow")
	if moved || !errors.Is(err, ErrOverridesBothExist) {
		t.Fatalf("MigrateRetiredRecipeOverrides = (%v, %v), want (false, ErrOverridesBothExist)", moved, err)
	}
	for file, want := range map[string]string{oldFile: "old\n", newFile: "new\n"} {
		if got, rerr := os.ReadFile(file); rerr != nil || string(got) != want {
			t.Fatalf("%s = %q, %v; want %q", file, got, rerr, want)
		}
	}
}

// TestMigrateRetiredRecipeOverridesRefusesASymlinkAndMovesNothing: a symlink at the
// old overrides dir, the old recipe dir (an ancestor), the new overrides dir or the
// new recipe dir is refused before any rename. Each case returns the real file that
// must survive where it was.
func TestMigrateRetiredRecipeOverridesRefusesASymlinkAndMovesNothing(t *testing.T) {
	cases := map[string]func(t *testing.T, root, outside string) string{
		"old overrides is a symlink": func(t *testing.T, root, outside string) string {
			real := writeOverridesTree(t, outside, "trello-mcp-workflow", "x\n")
			mustSymlink(t, filepath.Join(outside, "ai-specs/recipes/trello-mcp-workflow/overrides"),
				filepath.Join(root, "ai-specs/recipes/trello-mcp-workflow/overrides"))
			return real
		},
		"old recipe dir is a symlink": func(t *testing.T, root, outside string) string {
			real := writeOverridesTree(t, outside, "trello-mcp-workflow", "x\n")
			mustSymlink(t, filepath.Join(outside, "ai-specs/recipes/trello-mcp-workflow"),
				filepath.Join(root, "ai-specs/recipes/trello-mcp-workflow"))
			return real
		},
		"new overrides is a symlink": func(t *testing.T, root, outside string) string {
			real := writeOverridesTree(t, root, "trello-mcp-workflow", "x\n")
			mustMkdirAll(t, filepath.Join(outside, "elsewhere"))
			mustSymlink(t, filepath.Join(outside, "elsewhere"), filepath.Join(root, "ai-specs/recipes/tracker-flow/templates"))
			return real
		},
		"new recipe dir is a symlink": func(t *testing.T, root, outside string) string {
			real := writeOverridesTree(t, root, "trello-mcp-workflow", "x\n")
			mustMkdirAll(t, filepath.Join(outside, "elsewhere"))
			mustSymlink(t, filepath.Join(outside, "elsewhere"), filepath.Join(root, "ai-specs/recipes/tracker-flow"))
			return real
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			outside := t.TempDir()
			mustMkdirAll(t, filepath.Join(root, "ai-specs/recipes"))
			survivor := setup(t, root, outside)

			moved, err := MigrateRetiredRecipeOverrides(root, "trello-mcp-workflow", "tracker-flow")
			if err == nil || moved {
				t.Fatalf("MigrateRetiredRecipeOverrides = (%v, %v), want a symlink refusal", moved, err)
			}
			if _, serr := os.Stat(survivor); serr != nil {
				t.Fatalf("the overrides tree was moved: %v", serr)
			}
		})
	}
}

func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	mustMkdirAll(t, filepath.Dir(link))
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func mustMkdirAll(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

// trkLockText is a lock with two card records under the old overrides path and one
// record outside it that must not move.
const trkLockText = "[managed.\"ai-specs/recipes/trello-mcp-workflow/overrides/templates/card-bug.md\"]\n" +
	"sha256 = \"aaaa\"\nrecipe = \"trello-mcp-workflow\"\nsource = \"templates/card-bug.md\"\nkind = \"template\"\npolicy = \"auto\"\n\n" +
	"[managed.\"ai-specs/recipes/trello-mcp-workflow/overrides/templates/card-feature.md\"]\n" +
	"sha256 = \"bbbb\"\nrecipe = \"trello-mcp-workflow\"\nsource = \"templates/card-feature.md\"\nkind = \"template\"\npolicy = \"confirm\"\n\n" +
	"[managed.\"ai-specs/recipes/trello-mcp-workflow/README.md\"]\n" +
	"sha256 = \"cccc\"\nrecipe = \"trello-mcp-workflow\"\nkind = \"doc\"\n"

// trkLockPath is the lock sync reads for a project root.
func trkLockPath(root string) string { return filepath.Join(root, "ai-specs", ".ai-specs.lock") }

// TestMigrateRetiredRecipeOverridesRekeysTheLockRecords: every record under the old
// overrides path is re-keyed under the new one with recipe set to the new id and its
// sha256, source, kind and policy kept; the record outside the overrides tree is untouched.
func TestMigrateRetiredRecipeOverridesRekeysTheLockRecords(t *testing.T) {
	root := t.TempDir()
	writeOverridesTree(t, root, "trello-mcp-workflow", "# my card\n")
	if err := os.WriteFile(trkLockPath(root), []byte(trkLockText), 0o644); err != nil {
		t.Fatal(err)
	}

	moved, err := MigrateRetiredRecipeOverrides(root, "trello-mcp-workflow", "tracker-flow")
	if err != nil || !moved {
		t.Fatalf("MigrateRetiredRecipeOverrides = (%v, %v), want (true, nil)", moved, err)
	}
	lk, err := lock.LoadLock(trkLockPath(root))
	if err != nil {
		t.Fatalf("LoadLock: %v", err)
	}
	want := map[string]map[string]any{
		"ai-specs/recipes/tracker-flow/templates/card-bug.md": {
			"sha256": "aaaa", "recipe": "tracker-flow", "source": "templates/card-bug.md", "kind": "user-file", "policy": "auto"},
		"ai-specs/recipes/tracker-flow/templates/card-feature.md": {
			"sha256": "bbbb", "recipe": "tracker-flow", "source": "templates/card-feature.md", "kind": "user-file", "policy": "confirm"},
		"ai-specs/recipes/trello-mcp-workflow/README.md": {
			"sha256": "cccc", "recipe": "trello-mcp-workflow", "kind": "doc"},
	}
	if len(lk.Managed) != len(want) {
		t.Fatalf("lock has %d managed records, want %d: %v", len(lk.Managed), len(want), lk.Managed)
	}
	for key, fields := range want {
		got, ok := lk.Managed[key]
		if !ok {
			t.Fatalf("lock lacks %q: %v", key, lk.Managed)
		}
		for field, value := range fields {
			if got[field] != value {
				t.Errorf("%s.%s = %v, want %v", key, field, got[field], value)
			}
		}
	}
}

// TestMigrateRetiredRecipeOverridesRollsBackOnLockWriteFailureAndRecovers: if the
// lock write fails after renaming, the rename (and newly created recipe dir) is
// rolled back and moved = false is returned; a subsequent call once the lock is
// writable again moves the tree and re-keys the lock with path, hash, and policy
// preserved.
func TestMigrateRetiredRecipeOverridesRollsBackOnLockWriteFailureAndRecovers(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	root := t.TempDir()
	const body = "# my card\n"
	writeOverridesTree(t, root, "trello-mcp-workflow", body)
	if err := os.WriteFile(trkLockPath(root), []byte(trkLockText), 0o644); err != nil {
		t.Fatal(err)
	}
	ai := filepath.Join(root, "ai-specs")
	if err := os.Chmod(ai, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(ai, 0o755) })

	moved, err := MigrateRetiredRecipeOverrides(root, "trello-mcp-workflow", "tracker-flow")
	if moved || err == nil {
		t.Fatalf("MigrateRetiredRecipeOverrides = (%v, %v), want (false, a lock write error)", moved, err)
	}
	if got, rerr := os.ReadFile(filepath.Join(root, "ai-specs/recipes/trello-mcp-workflow/overrides/templates/card-bug.md")); rerr != nil || string(got) != body {
		t.Fatalf("old template after rollback = %q, %v; want %q", got, rerr, body)
	}
	if _, lerr := os.Lstat(filepath.Join(root, "ai-specs/recipes/tracker-flow")); !os.IsNotExist(lerr) {
		t.Fatalf("new recipe dir should be cleaned up on rollback (err=%v)", lerr)
	}
	if data, _ := os.ReadFile(trkLockPath(root)); string(data) != trkLockText {
		t.Fatalf("lock changed after a failed write:\n%s", data)
	}

	if err := os.Chmod(ai, 0o755); err != nil {
		t.Fatal(err)
	}
	moved, err = MigrateRetiredRecipeOverrides(root, "trello-mcp-workflow", "tracker-flow")
	if !moved || err != nil {
		t.Fatalf("retry MigrateRetiredRecipeOverrides = (%v, %v), want (true, nil)", moved, err)
	}
	if got, rerr := os.ReadFile(filepath.Join(root, "ai-specs/recipes/tracker-flow/templates/card-bug.md")); rerr != nil || string(got) != body {
		t.Fatalf("moved template after retry = %q, %v; want %q", got, rerr, body)
	}
	lk, err := lock.LoadLock(trkLockPath(root))
	if err != nil {
		t.Fatalf("LoadLock after retry: %v", err)
	}
	for key, want := range map[string]map[string]string{
		"ai-specs/recipes/tracker-flow/templates/card-bug.md":     {"sha256": "aaaa", "policy": "auto", "recipe": "tracker-flow", "kind": "user-file"},
		"ai-specs/recipes/tracker-flow/templates/card-feature.md": {"sha256": "bbbb", "policy": "confirm", "recipe": "tracker-flow", "kind": "user-file"},
	} {
		got, ok := lk.Managed[key]
		if !ok {
			t.Fatalf("lock lacks %q after retry: %v", key, lk.Managed)
		}
		for field, wv := range want {
			if got[field] != wv {
				t.Errorf("%s.%s = %v, want %v", key, field, got[field], wv)
			}
		}
	}
}

// TestMigrateRetiredRecipeOverridesRefusesAnUnreadableLockAndMovesNothing: the lock is
// read before the rename, so an unreadable lock refuses the whole move.
func TestMigrateRetiredRecipeOverridesRefusesAnUnreadableLockAndMovesNothing(t *testing.T) {
	root := t.TempDir()
	writeOverridesTree(t, root, "trello-mcp-workflow", "# my card\n")
	if err := os.WriteFile(trkLockPath(root), []byte("[managed\n= not toml\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	moved, err := MigrateRetiredRecipeOverrides(root, "trello-mcp-workflow", "tracker-flow")
	if moved || err == nil {
		t.Fatalf("MigrateRetiredRecipeOverrides = (%v, %v), want (false, a lock read error)", moved, err)
	}
	if _, serr := os.Stat(filepath.Join(root, "ai-specs/recipes/trello-mcp-workflow/overrides")); serr != nil {
		t.Fatalf("the overrides tree moved despite the unreadable lock: %v", serr)
	}
}
