package target

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// setupSuperrepoWithWorktree creates a superrepo with a registered submodule
// "sub" and a fresh git worktree where "sub" is uninitialized ('-' prefix in
// `git submodule status`). Returns (super, worktree).
func setupSuperrepoWithWorktree(t *testing.T) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	child := filepath.Join(tmp, "child")
	super := filepath.Join(tmp, "super")
	wt := filepath.Join(tmp, "wt")

	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, "lib.txt"), []byte("c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, child, "init", "-q", ".")
	gitRun(t, child, "add", "-A")
	gitRun(t, child, "commit", "-q", "-m", "child init")

	if err := os.MkdirAll(super, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(super, "README.md"), []byte("s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, super, "init", "-q", ".")
	gitRun(t, super, "add", "-A")
	gitRun(t, super, "commit", "-q", "-m", "super init")
	gitRun(t, super, "-c", "protocol.file.allow=always", "submodule", "add", child, "sub")
	gitRun(t, super, "add", "-A")
	gitRun(t, super, "commit", "-q", "-m", "add sub")

	gitRun(t, super, "worktree", "add", "-q", "-b", "feat/wt", wt)
	return super, wt
}

func TestUninitializedSubmoduleWorktreeTopologyAuto(t *testing.T) {
	_, wt := setupSuperrepoWithWorktree(t)

	res := resolveRepoTopology(wt, "auto")
	if res.Resolved != "monorepo-submodules" {
		t.Fatalf("resolveRepoTopology(wt, auto).Resolved = %q, want %q", res.Resolved, "monorepo-submodules")
	}
	if res.Via != "auto" {
		t.Errorf("Via = %q, want %q", res.Via, "auto")
	}
	if !res.GitmodulesPresent {
		t.Errorf("GitmodulesPresent = false, want true")
	}
	if len(res.Submodules) != 0 {
		t.Errorf("Submodules = %v, want empty (uninitialized)", res.Submodules)
	}

	pt := ProjectRepoTopology(wt, nil)
	if pt.Resolved != "monorepo-submodules" {
		t.Fatalf("ProjectRepoTopology(wt, nil).Resolved = %q, want %q", pt.Resolved, "monorepo-submodules")
	}
}

func TestUninitializedSubmoduleSubrepoOmittedWithWarning(t *testing.T) {
	_, wt := setupSuperrepoWithWorktree(t)

	// Add an initialized/regular subrepo alongside the uninitialized submodule.
	buildTree(t, wt, tree{
		manifest: "[project]\nname = \"super\"\nsubrepos = [\"sub\", \"apps/api\"]\n",
		dirs:     []string{"apps/api"},
	})

	res := runGoCLI(t, wt)
	if res.code != 0 {
		t.Fatalf("Run(%s) code = %d, want 0; stderr = %s", wt, res.code, res.stderr)
	}
	if !strings.Contains(res.stderr, "WARN:") || !strings.Contains(res.stderr, "sub") {
		t.Errorf("stderr = %q, want warning mentioning uninitialized submodule %q", res.stderr, "sub")
	}

	var plan struct {
		Topology struct {
			Resolved string `json:"resolved"`
			Via      string `json:"via"`
		} `json:"topology"`
		Fanout  []string `json:"fanout_targets"`
		Targets []struct {
			Name string `json:"name"`
			Rel  string `json:"rel"`
			Kind string `json:"kind"`
		} `json:"targets"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &plan); err != nil {
		t.Fatalf("decode plan JSON: %v\nstdout: %s", err, res.stdout)
	}
	if plan.Topology.Resolved != "monorepo-submodules" {
		t.Errorf("topology.resolved = %q, want monorepo-submodules", plan.Topology.Resolved)
	}
	if !slices.Equal(plan.Fanout, []string{"apps/api"}) {
		t.Errorf("fanout_targets = %v, want [apps/api] (uninitialized sub must be omitted)", plan.Fanout)
	}
	for _, tgt := range plan.Targets {
		if tgt.Rel == "sub" {
			t.Errorf("targets still includes uninitialized submodule %q: %+v", "sub", plan.Targets)
		}
	}
}

func TestUninitializedSubmoduleDoesNotMaskMissingNonSubmodule(t *testing.T) {
	_, wt := setupSuperrepoWithWorktree(t)

	buildTree(t, wt, tree{
		manifest: "[project]\nname = \"super\"\nsubrepos = [\"sub\", \"ghost\"]\n",
	})

	res := runGoCLI(t, wt)
	if res.code != 1 {
		t.Fatalf("Run(%s) code = %d, want 1; stdout = %s", wt, res.code, res.stdout)
	}
	if !strings.Contains(res.stderr, `"path": "ghost"`) || !strings.Contains(res.stderr, `"reason": "directory does not exist"`) {
		t.Errorf("stderr = %q, want ResolutionError for ghost", res.stderr)
	}
}

func setupSuperrepoWithSpaceSubmodule(t *testing.T, subPath string) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	child := filepath.Join(tmp, "child")
	super := filepath.Join(tmp, "super")
	wt := filepath.Join(tmp, "wt")

	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, "lib.txt"), []byte("c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, child, "init", "-q", ".")
	gitRun(t, child, "add", "-A")
	gitRun(t, child, "commit", "-q", "-m", "child init")

	if err := os.MkdirAll(super, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(super, "README.md"), []byte("s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, super, "init", "-q", ".")
	gitRun(t, super, "add", "-A")
	gitRun(t, super, "commit", "-q", "-m", "super init")
	gitRun(t, super, "-c", "protocol.file.allow=always", "submodule", "add", child, subPath)
	gitRun(t, super, "add", "-A")
	gitRun(t, super, "commit", "-q", "-m", "add space submodule")

	gitRun(t, super, "worktree", "add", "-q", "-b", "feat/wt", wt)
	return super, wt
}

func TestSubmoduleWithSpacesInitializedAndUninitialized(t *testing.T) {
	const subPath = "packages/my sub"
	super, wt := setupSuperrepoWithSpaceSubmodule(t, subPath)

	t.Run("initialized submodule with spaces is detected", func(t *testing.T) {
		res := resolveRepoTopology(super, "auto")
		if res.Resolved != "monorepo-submodules" {
			t.Fatalf("resolveRepoTopology(super, auto).Resolved = %q, want monorepo-submodules", res.Resolved)
		}
		if !slices.Equal(res.Submodules, []string{subPath}) {
			t.Fatalf("Submodules = %#v, want [%q]", res.Submodules, subPath)
		}

		buildTree(t, super, tree{
			manifest: "[project]\nname = \"super\"\nsubrepos = [\"packages/my sub\"]\n",
		})
		cliRes := runGoCLI(t, super)
		if cliRes.code != 0 {
			t.Fatalf("Run(%s) code = %d, want 0; stderr = %s", super, cliRes.code, cliRes.stderr)
		}
		var plan struct {
			Topology struct {
				Resolved string `json:"resolved"`
			} `json:"topology"`
			Fanout []string `json:"fanout_targets"`
		}
		if err := json.Unmarshal([]byte(cliRes.stdout), &plan); err != nil {
			t.Fatalf("decode plan JSON: %v\nstdout: %s", err, cliRes.stdout)
		}
		if plan.Topology.Resolved != "monorepo-submodules" {
			t.Errorf("topology.resolved = %q, want monorepo-submodules", plan.Topology.Resolved)
		}
		if !slices.Equal(plan.Fanout, []string{subPath}) {
			t.Errorf("fanout_targets = %v, want [%q]", plan.Fanout, subPath)
		}
	})

	t.Run("uninitialized submodule with spaces preserves monorepo-submodules and warns", func(t *testing.T) {
		res := resolveRepoTopology(wt, "auto")
		if res.Resolved != "monorepo-submodules" {
			t.Fatalf("resolveRepoTopology(wt, auto).Resolved = %q, want monorepo-submodules", res.Resolved)
		}
		if !res.GitmodulesPresent || len(res.Submodules) != 0 {
			t.Fatalf("unexpected topology result: %+v", res)
		}

		buildTree(t, wt, tree{
			manifest: "[project]\nname = \"super\"\nsubrepos = [\"packages/my sub\", \"apps/api\"]\n",
			dirs:     []string{"apps/api"},
		})
		cliRes := runGoCLI(t, wt)
		if cliRes.code != 0 {
			t.Fatalf("Run(%s) code = %d, want 0; stderr = %s", wt, cliRes.code, cliRes.stderr)
		}
		if !strings.Contains(cliRes.stderr, "WARN:") || !strings.Contains(cliRes.stderr, subPath) {
			t.Errorf("stderr = %q, want warning mentioning %q", cliRes.stderr, subPath)
		}
		var plan struct {
			Topology struct {
				Resolved string `json:"resolved"`
			} `json:"topology"`
			Fanout []string `json:"fanout_targets"`
		}
		if err := json.Unmarshal([]byte(cliRes.stdout), &plan); err != nil {
			t.Fatalf("decode plan JSON: %v\nstdout: %s", err, cliRes.stdout)
		}
		if plan.Topology.Resolved != "monorepo-submodules" {
			t.Errorf("topology.resolved = %q, want monorepo-submodules", plan.Topology.Resolved)
		}
		if !slices.Equal(plan.Fanout, []string{"apps/api"}) {
			t.Errorf("fanout_targets = %v, want [apps/api]", plan.Fanout)
		}
	})
}

func TestParseSubmoduleStatusLinePreservesSpacesAndParens(t *testing.T) {
	registered := map[string]bool{
		"packages/my sub":   true,
		"packages/app (v1)": true,
		"plain":             true,
	}
	cases := []struct {
		name       string
		line       string
		wantPrefix byte
		wantPath   string
		wantOK     bool
	}{
		{"uninit spaces", "-0123456789abcdef packages/my sub", '-', "packages/my sub", true},
		{"init spaces with describe", " 0123456789abcdef packages/my sub (heads/main)", ' ', "packages/my sub", true},
		{"dirty spaces with tag", "+0123456789abcdef packages/my sub (v1.2.3-4-gabc)", '+', "packages/my sub", true},
		{"parens path uninit", "-0123456789abcdef packages/app (v1)", '-', "packages/app (v1)", true},
		{"parens path init with describe", " 0123456789abcdef packages/app (v1) (heads/main)", ' ', "packages/app (v1)", true},
		{"unregistered ignored", "-0123456789abcdef packages/unknown sub", 0, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prefix, path, ok := parseSubmoduleStatusLine(tc.line, registered)
			if ok != tc.wantOK || prefix != tc.wantPrefix || path != tc.wantPath {
				t.Fatalf("parseSubmoduleStatusLine(%q) = (%q, %q, %v), want (%q, %q, %v)",
					tc.line, prefix, path, ok, tc.wantPrefix, tc.wantPath, tc.wantOK)
			}
		})
	}
}
