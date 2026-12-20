// Ported from tests/test_sync_commands.py: stale legacy recipe command
// diagnostics observed at the CLI boundary.
package blackbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const staleCommandNotice = ".claude/commands/example.md looks like a stale ai-specs command " +
	"but has no ownership record; delete it if you did not write it"

func TestSyncWarnsForUntrackedRecipeCommand(t *testing.T) {
	tmp := TempDir(t)
	home := isolatedHomeIn(t, tmp, false)
	PopulateCatalog(t, home, "demo", "[recipe]\nid='demo'\nname='Demo'\ndescription='Fixture'\n"+
		"version='1.0.0'\n[provides]\ncommands=[{id='example', path='example.md'}]\n")

	root := filepath.Join(tmp, "project")
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname='demo'\n[brief]\nrender=false\n[agents]\nenabled=['claude']\n"+
			"[recipes.demo]\nenabled=false\n")
	WriteFile(t, filepath.Join(root, "AGENTS.md"), "# Brief\n")

	stale := filepath.Join(root, ".claude", "commands", "example.md")
	WriteFile(t, stale, "# Legacy\n")
	cached := filepath.Join(CacheProjectDir(t, root, home), "commands", "example.md")
	WriteFile(t, cached, "# Legacy\n")

	options := Options{Home: home, TmpDir: tmp}

	for round := range 2 {
		synced := RunWith(t, root, options, "sync")
		if synced.Code != 0 {
			t.Fatalf("round %d: sync exit %d: %s", round, synced.Code, synced.Stderr)
		}
		if !strings.HasSuffix(synced.Stdout, "\n✓ ai-specs sync complete\n") {
			t.Errorf("round %d: sync stdout does not end with the completion line:\n%s", round, synced.Stdout)
		}
		if _, err := os.Stat(cached); !os.IsNotExist(err) {
			t.Errorf("round %d: stale cache entry survived sync: %s", round, cached)
		}
		cmdsLink := filepath.Join(root, ".claude", "commands")
		if info, err := os.Lstat(cmdsLink); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("round %d: .claude/commands must be a symlink after migration (err=%v)", round, err)
		}
		if _, err := os.Stat(stale); !os.IsNotExist(err) {
			t.Errorf("round %d: legacy stale command survived migration: %s", round, stale)
		}

		doctor := RunWith(t, root, options, "doctor")
		if doctor.Code != 0 {
			t.Fatalf("round %d: doctor exit %d:\n%s", round, doctor.Code, doctor.Output())
		}
		if doctor.Stderr != "" {
			t.Errorf("round %d: doctor stderr = %q, want empty", round, doctor.Stderr)
		}
		if !strings.Contains(doctor.Stdout, "OK     .claude/commands  symlink valid") {
			t.Errorf("round %d: doctor stdout missing OK symlink valid row:\n%s", round, doctor.Stdout)
		}
		if strings.Contains(doctor.Stdout, "stale command(s): example.md") {
			t.Errorf("round %d: stale-command summary printed:\n%s", round, doctor.Stdout)
		}
	}
}
