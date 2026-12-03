// Ported from tests/test_sync_stamps.py: sync keeps an explicit
// [recipes.<id>.config] value and points at the wizard.
package blackbox

import (
	"path/filepath"
	"strings"
	"testing"
)

const syncStampsRecipe = "[recipe]\nid = 'demo'\nname = 'Demo'\ndescription = 'Fixture'\nversion = '1.0.0'\n" +
	"[config.reconcile]\nscope_field = 'workflow'\n" +
	"[config.workflow]\nrequired = true\ndefault = 'feature'\n"

const syncStampsNotice = "  ! recipe 'Demo': config 'workflow' differs from the declared value; " +
	"kept your value, review it with `ai-specs configure-recipes`"

// syncStampsNoticeCount counts stderr lines equal to the notice.
func syncStampsNoticeCount(stderr string) int {
	n := 0
	for _, line := range strings.Split(stderr, "\n") {
		if line == syncStampsNotice {
			n++
		}
	}
	return n
}

func TestSyncKeepsExplicitConfigValueAndReportsIt(t *testing.T) {
	tmp := TempDir(t)
	home := isolatedHomeIn(t, tmp, false)
	PopulateCatalog(t, home, "demo", syncStampsRecipe)

	root := filepath.Join(tmp, "project")
	manifest := filepath.Join(root, "ai-specs", "ai-specs.toml")
	WriteFile(t, manifest, "[project]\nname = 'demo'\n[brief]\nrender = false\n"+
		"[agents]\nenabled = ['claude']\n[recipes.demo]\nenabled = true\n")
	WriteFile(t, filepath.Join(root, "AGENTS.md"), "# Brief\n")

	options := Options{Home: home}

	// A value the project never set is still stamped, silently.
	first := RunWith(t, root, options, "sync")
	if first.Code != 0 {
		t.Fatalf("first sync exit %d: %s", first.Code, first.Stderr)
	}
	if strings.Contains(first.Stderr, syncStampsNotice) {
		t.Errorf("first sync must not report a notice:\n%s", first.Stderr)
	}
	if !strings.Contains(ReadFile(t, manifest), `workflow = "feature"`) {
		t.Fatalf("first sync did not stamp the default:\n%s", ReadFile(t, manifest))
	}

	// The user's explicit value survives byte-identically, with one notice.
	authored := strings.Replace(ReadFile(t, manifest), `workflow = "feature"`, `workflow = "mine"`, 1)
	if !strings.Contains(authored, `workflow = "mine"`) {
		t.Fatalf("authored manifest lacks the explicit value:\n%s", authored)
	}
	WriteFile(t, manifest, authored)
	for round := range 2 {
		synced := RunWith(t, root, options, "sync")
		if synced.Code != 0 {
			t.Fatalf("round %d: sync exit %d: %s", round, synced.Code, synced.Stderr)
		}
		if got := ReadFile(t, manifest); got != authored {
			t.Errorf("round %d: manifest changed:\n%s", round, got)
		}
		if n := syncStampsNoticeCount(synced.Stderr); n != 1 {
			t.Errorf("round %d: notice appeared %d times, want exactly 1:\n%s", round, n, synced.Stderr)
		}
		if strings.Contains(synced.Stderr, "not stamped") {
			t.Errorf("round %d: stderr mentions 'not stamped':\n%s", round, synced.Stderr)
		}
	}

	// Agreeing with the recipe is not a divergence: no notice.
	WriteFile(t, manifest, strings.ReplaceAll(authored, `workflow = "mine"`, `workflow = "feature"`))
	again := RunWith(t, root, options, "sync")
	if again.Code != 0 {
		t.Fatalf("agreeing sync exit %d: %s", again.Code, again.Stderr)
	}
	if strings.Contains(again.Stderr, syncStampsNotice) {
		t.Errorf("agreeing value must not report a notice:\n%s", again.Stderr)
	}
}
