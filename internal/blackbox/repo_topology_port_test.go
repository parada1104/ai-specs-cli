// Ported from tests/test_hub.py::TestTopologySurfacing: the hub's `topology:` line
// through a real `init` + `sync` + bare status, at the process boundary.
//
// tests/test_repo_topology.py is retired: its two cases only pin the Python fixture
// builder make_super_with_submodule (".gitmodules" present, `git submodule status`
// prefix). The Go carrier is fragModePortSuper (brief_fragments_modes_port_test.go),
// which rebuilds the same superproject and is exercised by the monorepo-submodules
// test below and by TestFragModePortRepoTopologyLineInProjectSection.
package blackbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type repoTopoPortEnv struct {
	home string
	tmp  string
}

// repoTopoPortNew is an isolated home whose dist/ai-specs is the built CLI, because
// doctor self-tests the installed CLI when worktree-flow is enabled.
func repoTopoPortNew(t *testing.T) repoTopoPortEnv {
	t.Helper()
	tmp := TempDir(t)
	home := isolatedHomeIn(t, tmp, true)
	data, err := os.ReadFile(binary)
	if err != nil {
		t.Fatalf("reading the built CLI: %v", err)
	}
	dist := filepath.Join(home, "dist", "ai-specs")
	mustMkdir(t, filepath.Dir(dist))
	if err := os.WriteFile(dist, data, 0o755); err != nil {
		t.Fatalf("installing the CLI under the isolated home: %v", err)
	}
	return repoTopoPortEnv{home: home, tmp: tmp}
}

func repoTopoPortManifest(topology string) string {
	return "[project]\nname = 'topo'\n\n[agents]\nenabled = ['claude']\n\n" +
		"[recipes.worktree-flow]\nenabled = true\n\n" +
		"[recipes.worktree-flow.config]\nrepo_topology = \"" + topology + "\"\n"
}

// green makes the fixture doctor-green first (real init, optional rewrite, then sync),
// so the exit 0 of the status is honest and not a swallowed doctor ERROR.
func (e repoTopoPortEnv) green(t *testing.T, root, topology string, rewrite func(manifest string) string) {
	t.Helper()
	manifest := filepath.Join(root, "ai-specs", "ai-specs.toml")
	WriteFile(t, manifest, repoTopoPortManifest(topology))
	opts := Options{Home: e.home, TmpDir: e.tmp}
	if res := RunWith(t, root, opts, "init", "--name", filepath.Base(root)); res.Code != 0 {
		t.Fatalf("init exit %d:\n%s", res.Code, res.Output())
	}
	if rewrite != nil {
		WriteFile(t, manifest, rewrite(ReadFile(t, manifest)))
	}
	if res := RunWith(t, root, opts, "sync"); res.Code != 0 {
		t.Fatalf("sync exit %d:\n%s", res.Code, res.Output())
	}
}

func (e repoTopoPortEnv) line(t *testing.T, root string) string {
	t.Helper()
	res := hubPortRun(t, root, e.home, e.tmp, nil)
	if res.Code != 0 {
		t.Fatalf("status exit %d, want 0:\n%s", res.Code, res.Output())
	}
	if res.Stderr != "" {
		t.Errorf("stderr = %q, want empty", res.Stderr)
	}
	var lines []string
	for _, ln := range strings.Split(res.Stdout, "\n") {
		if strings.HasPrefix(strings.TrimSpace(ln), "topology:") {
			lines = append(lines, strings.TrimSpace(ln))
		}
	}
	if len(lines) != 1 {
		t.Fatalf("want exactly one topology line, got %d in:\n%s", len(lines), res.Stdout)
	}
	return lines[0]
}

func repoTopoPortWant(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("topology line = %q, want %q", got, want)
	}
}

func TestRepoTopoPortAutoMonorepoSubmodules(t *testing.T) {
	e := repoTopoPortNew(t)
	super := fragModePortSuper(t)
	e.green(t, super, "auto", nil)
	repoTopoPortWant(t, e.line(t, super), "topology: monorepo-submodules (auto)")
}

func TestRepoTopoPortExplicitStandaloneViaConfig(t *testing.T) {
	e := repoTopoPortNew(t)
	root := filepath.Join(e.tmp, "standalone-prj")
	e.green(t, root, "standalone", nil)
	repoTopoPortWant(t, e.line(t, root), "topology: standalone (config)")
}

// [project].repo_topology still surfaces with worktree-flow disabled.
func TestRepoTopoPortProjectTopologyWithWorktreeFlowDisabled(t *testing.T) {
	e := repoTopoPortNew(t)
	root := filepath.Join(e.tmp, "wf-disabled-prj")
	e.green(t, root, "standalone", func(m string) string {
		m = strings.Replace(m, "[recipes.worktree-flow]\nenabled = true", "[recipes.worktree-flow]\nenabled = false", 1)
		return strings.Replace(m, "name = 'topo'", "name = 'topo'\nrepo_topology = \"monorepo-apps\"", 1)
	})
	repoTopoPortWant(t, e.line(t, root), "topology: monorepo-apps (config)")
}

func TestRepoTopoPortProjectTopologyWinsOverLegacyRecipeAlias(t *testing.T) {
	e := repoTopoPortNew(t)
	root := filepath.Join(e.tmp, "wins-prj")
	e.green(t, root, "standalone", func(m string) string {
		return strings.Replace(m, "name = 'topo'", "name = 'topo'\nrepo_topology = \"monorepo-apps\"", 1)
	})
	repoTopoPortWant(t, e.line(t, root), "topology: monorepo-apps (config)")
}
