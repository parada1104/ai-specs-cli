package sync

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/lock"
	"ai-specs.dev/ai-specs/internal/projectcache"
)

const commandRecipeEnabled = "[recipes.command-demo]\nenabled = true\n"
const commandRecipe = "[recipe]\nid = 'command-demo'\nname = 'Demo'\ndescription = 'Fixture'\nversion = '1.0.0'\n"

func commandPruneFixture(t *testing.T) (root, home, base string, run func() (int, string, string)) {
	t.Helper()
	home, _ = spineEnv(t)
	if err := os.Rename(filepath.Join(home, "catalog"), filepath.Join(home, "original-catalog")); err != nil {
		t.Fatal(err)
	}
	base = "[project]\nname = 'commands'\n[brief]\nrender = false\n[agents]\nenabled = ['claude', 'cursor', 'opencode', 'omp']\n"
	root = spinePlan(t, spineProject(t, base+commandRecipeEnabled)).Root
	recipe := filepath.Join(home, "catalog/recipes/command-demo")
	spineWrite(t, filepath.Join(recipe, "recipe.toml"), commandRecipe+"[provides]\ncommands = [{id = 'demo', path = 'demo.md'}]\n", 0o644)
	spineWrite(t, filepath.Join(recipe, "demo.md"), "# generated\n", 0o644)
	return root, home, base, func() (int, string, string) {
		var out, errW bytes.Buffer
		rc := Run([]string{"sync", root}, home, strings.NewReader(""), &out, &errW)
		return rc, out.String(), errW.String()
	}
}

func TestSyncPrunesRecipeCommands(t *testing.T) {
	for _, variant := range []string{"disabled", "removed", "dropped"} {
		t.Run(variant, func(t *testing.T) {
			root, home, base, run := commandPruneFixture(t)
			check := func(wantErr string) {
				t.Helper()
				if rc, out, errW := run(); rc != 0 || !strings.HasSuffix(out, "\n✓ ai-specs sync complete\n") || errW != wantErr {
					t.Errorf("sync rc=%d, stderr=%q, want %q; stdout=%s", rc, errW, wantErr, out)
				}
			}
			check("")
			cache := projectcache.CacheRoot(root, home)
			dirs := []string{cache + "/commands", cache + "/merged-commands", root + "/.claude/commands", root + "/.cursor/commands", root + "/.opencode/commands", root + "/.omp/commands"}
			for _, dir := range dirs {
				if !isRegularFilePath(filepath.Join(dir, "demo.md")) {
					t.Fatalf("seed missed %s", dir)
				}
			}
			for _, sym := range []string{root + "/.claude/commands", root + "/.cursor/commands", root + "/.omp/commands"} {
				if info, err := os.Lstat(sym); err != nil || info.Mode()&os.ModeSymlink == 0 {
					t.Fatalf("%s must be a symlink to merged-commands", sym)
				}
			}
			if info, err := os.Lstat(root + "/.opencode/commands"); err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				t.Fatalf(".opencode/commands must be a real synced directory copy")
			}
			manifest := map[string]string{"disabled": "[recipes.command-demo]\nenabled = false\n", "dropped": commandRecipeEnabled}[variant]
			spineWrite(t, materializeManifestPath(root), base+manifest, 0o644)
			if variant == "dropped" {
				spineWrite(t, filepath.Join(home, "catalog/recipes/command-demo/recipe.toml"), commandRecipe, 0o644)
			}
			for range 2 {
				check("")
				for _, dir := range dirs {
					if _, err := os.Lstat(filepath.Join(dir, "demo.md")); !os.IsNotExist(err) {
						t.Errorf("stale command survived in %s: %v", dir, err)
					}
				}
			}
		})
	}
}

func TestSyncRecipeCommandPruneDistinguishesLegacyAndEditedManaged(t *testing.T) {
	for _, legacy := range []bool{true, false} {
		name := "edited-generated"
		if legacy {
			name = "untracked-identical"
		}
		t.Run(name, func(t *testing.T) {
			root, _, base, run := commandPruneFixture(t)
			path := filepath.Join(root, ".opencode/commands/demo.md")
			if legacy {
				spineWrite(t, path, "# generated\n", 0o644)
			}
			if rc, _, stderr := run(); rc != 0 {
				t.Fatalf("seed sync rc=%d: %s", rc, stderr)
			}
			if !legacy {
				spineWrite(t, path, "# generated\n\nLocal edit.\n", 0o644)
			}
			spineWrite(t, materializeManifestPath(root), base, 0o644)
			rc, _, stderr := run()
			if rc != 0 {
				t.Fatalf("retirement sync rc=%d: %s", rc, stderr)
			}
			// Under B1, opencode's synced copy and legacy migration remove known/managed
			// recipe commands cleanly in both cases.
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Errorf("retired command survived in .opencode/commands: %v", err)
			}
			if stderr != "" {
				t.Errorf("unexpected stderr=%q", stderr)
			}
		})
	}
}

func TestSyncRecipeCommandPruneRefusal(t *testing.T) {
	root, home, base, run := commandPruneFixture(t)
	if rc, _, errW := run(); rc != 0 {
		t.Fatal(errW)
	}
	spineWrite(t, materializeManifestPath(root), base, 0o644)
	cache := projectcache.CacheRoot(root, home)
	leaf := filepath.Join(root, ".opencode/commands/demo.md")
	if err := os.Remove(leaf); err != nil {
		t.Fatal(err)
	}
	spineWrite(t, filepath.Join(leaf, "user"), "keep", 0o644)
	for _, dir := range []string{root, cache} {
		before, modes := hooksSnapshot(t, dir)
		t.Cleanup(func() {
			after, afterModes := hooksSnapshot(t, dir)
			if !hooksTreeEqual(before, after) || !hooksModesEqual(modes, afterModes) {
				t.Errorf("refusal changed %s:\n%s", dir, hooksTreeDiff(before, after))
			}
		})
	}
	if rc, out, errW := run(); rc != 1 || !strings.Contains(errW, "demo.md") || strings.Contains(out, "  syncing ") {
		t.Errorf("refusal rc=%d, stderr=%q; stdout=%s", rc, errW, out)
	}
}

func TestSyncCommandPrunePreservesReplacementTemplateOwnership(t *testing.T) {
	root, home, base, run := commandPruneFixture(t)
	sync := func() {
		t.Helper()
		if rc, _, stderr := run(); rc != 0 {
			t.Fatalf("sync rc=%d: %s", rc, stderr)
		}
	}
	sync()

	const rel = ".opencode/commands/demo.md"
	const payload = "# Replacement command\n"
	recipe := filepath.Join(home, "catalog/recipes/replacement")
	spineWrite(t, filepath.Join(recipe, "recipe.toml"),
		"[recipe]\nid='replacement'\nname='Replacement'\ndescription='Fixture'\nversion='1.0.0'\n"+
			"[[provides.templates]]\nsource='new.md'\ntarget='"+rel+"'\ncondition='always'\n", 0o644)
	spineWrite(t, filepath.Join(recipe, "new.md"), payload, 0o644)

	for _, manifest := range []string{base + "[recipes.replacement]\nenabled=true\n", base} {
		spineWrite(t, materializeManifestPath(root), manifest, 0o644)
		sync()
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil || string(data) != payload {
			t.Fatalf("replacement lost: %q (%v)", data, err)
		}
		lk, err := lock.LoadLock(filepath.Join(root, bundledLockRel))
		if err != nil {
			t.Fatal(err)
		}
		record := lk.Managed[rel]
		if record["recipe"] != "replacement" || record["kind"] != "template" ||
			record["sha256"] != lock.Sha256Bytes(data) {
			t.Fatalf("replacement ownership disagrees with file: %v", record)
		}
	}
}
