package blackbox

import (
	"path/filepath"
	"testing"
)

// The standalone sync-agent fallback runs materialize when --recipe-mcp is
// absent. materialize creates its recipe-MCP document in a temp file and
// returns the path; the caller reads it later and must delete it, the way it
// already deletes the capture temp. The Python case that named this contract
// was blind (it built a fresh TMPDIR per call), so this asserts it against a
// shared TMPDIR, which is what the CLI actually sees.
func TestSyncAgentStandaloneLeavesNoRecipeMCPTemp(t *testing.T) {
	base := TempDir(t)
	ws := filepath.Join(base, "workspace")
	mustMkdir(t, filepath.Join(ws, "ai-specs"))
	mustMkdir(t, filepath.Join(ws, "sub", "a"))
	home := isolatedHomeIn(t, base, true)
	opts := Options{Home: home, TmpDir: base}

	WriteFile(t, filepath.Join(ws, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'temp-leak'\nsubrepos = ['sub/a']\n\n"+
			"[agents]\nenabled = ['claude']\n\n"+
			"[recipes.trello-mcp-workflow]\nenabled = true\nversion = '1.2.0'\n"+
			"[recipes.trello-mcp-workflow.config]\nboard_id = 'aabbccddeeff001122334455'\n\n"+
			"[[bindings]]\ncapability = 'tracker'\nrecipe = 'trello-mcp-workflow'\n")

	if r := RunWith(t, ws, opts, "sync"); r.Code != 0 {
		t.Fatalf("sync exit %d:\n%s\n%s", r.Code, r.Stdout, r.Stderr)
	}
	if r := RunWith(t, ws, opts, "sync-agent", "--all"); r.Code != 0 {
		t.Fatalf("sync-agent --all exit %d:\n%s\n%s", r.Code, r.Stdout, r.Stderr)
	}

	leftovers, err := filepath.Glob(filepath.Join(base, "ai-specs-recipe-mcp-*.json"))
	if err != nil {
		t.Fatalf("globbing the temp dir: %v", err)
	}
	if len(leftovers) > 0 {
		t.Errorf("standalone sync-agent left %d recipe-mcp temp file(s) in TMPDIR %s: %v",
			len(leftovers), base, leftovers)
	}
}
