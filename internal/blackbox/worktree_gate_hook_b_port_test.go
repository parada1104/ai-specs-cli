// Ported from tests/test_worktree_gate_hook.py lines 523-880 (scope matrix, URI
// allowlist, event cwd versus process cwd): stdin JSON into the real
// `ai-specs worktree-gate`, against real git repositories. It reuses the wtHookA
// helpers of worktree_gate_hook_a_port_test.go; the case map lives in the slice
// 12E report.
package blackbox

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type wtHookBOpts struct {
	scope    string            // --gate-scope; default auto
	topology string            // --repo-topology; default auto
	mode     string            // --gate-mode; default always
	env      map[string]string // extra environment
	dir      string            // process cwd; default a scratch directory
}

// wtHookBRun is wtHookARun with the scope, topology and process cwd the retired
// Python helper also controlled.
func wtHookBRun(t *testing.T, event any, o wtHookBOpts) Result {
	t.Helper()
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	scope, topology, mode := o.scope, o.topology, o.mode
	if scope == "" {
		scope = "auto"
	}
	if topology == "" {
		topology = "auto"
	}
	if mode == "" {
		mode = "always"
	}
	home := TempDir(t)
	cmd := exec.Command(binary, "worktree-gate",
		"--gate-mode", mode, "--gate-scope", scope, "--repo-topology", topology,
		"--protected", "main development")
	cmd.Dir = o.dir
	if cmd.Dir == "" {
		cmd.Dir = home
	}
	cmd.Env = wtHookAEnv(home, o.env)
	cmd.Stdin = bytes.NewReader(raw)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
}

// wtHookBModule builds a one-commit repository on main, for use as a submodule
// source or as a symlink target outside the central tree.
func wtHookBModule(t *testing.T, dir string) {
	t.Helper()
	mustMkdir(t, dir)
	wtHookAGit(t, dir, "init", "-q")
	wtHookAGit(t, dir, "config", "user.email", "t@t.t")
	wtHookAGit(t, dir, "config", "user.name", "t")
	WriteFile(t, filepath.Join(dir, "README.md"), "module\n")
	wtHookAGit(t, dir, "add", "-A")
	wtHookAGit(t, dir, "commit", "-qm", "init")
	wtHookAGit(t, dir, "checkout", "-q", "-B", "main")
}

// wtHookBSuper builds a superproject on main with one initialized submodule at
// apps/api, and returns the superproject and the submodule paths.
func wtHookBSuper(t *testing.T) (super, sub string) {
	t.Helper()
	root := TempDir(t)
	module := filepath.Join(root, "module-source")
	wtHookBModule(t, module)
	super = filepath.Join(root, "superrepo")
	mustMkdir(t, super)
	wtHookAGit(t, super, "init", "-q")
	wtHookAGit(t, super, "config", "user.email", "t@t.t")
	wtHookAGit(t, super, "config", "user.name", "t")
	WriteFile(t, filepath.Join(super, "ROOT"), "super\n")
	wtHookAGit(t, super, "add", "-A")
	wtHookAGit(t, super, "commit", "-qm", "root")
	wtHookAGit(t, super, "-c", "protocol.file.allow=always", "submodule", "add", "-q", module, "apps/api")
	wtHookAGit(t, super, "commit", "-qam", "add module")
	wtHookAGit(t, super, "checkout", "-q", "-B", "main")
	return super, filepath.Join(super, "apps", "api")
}

func wtHookBAppend(t *testing.T, path, extra string) {
	t.Helper()
	WriteFile(t, path, ReadFile(t, path)+extra)
}

// wtHookBMonoSubs is the stamped topology the retired helper used by default.
const wtHookBMonoSubs = "monorepo-submodules"

// Scope matrix (py :523-:690): central path allowed, production blocked,
// subrepo/superrepo/auto, fail-safe registrations, topology and overrides.
func TestWtHookBScope(t *testing.T) {
	t.Run("invalid scope and topology stamps warn and fall back to auto", func(t *testing.T) {
		main := wtHookARepo(t, "main")
		r := wtHookBRun(t, wtHookAPathEvent(main, "Write", filepath.Join(main, "src.py")),
			wtHookBOpts{scope: "__WORKTREE_GATE_SCOPE__", topology: "__WORKTREE_REPO_TOPOLOGY__"})
		wtHookABlocked(t, r)
		if !strings.Contains(strings.ToLower(r.Stderr), "scope") {
			t.Fatalf("stderr does not mention scope: %q", r.Stderr)
		}
	})

	// py :523 and :675 assert the same thing.
	t.Run("invalid scope override falls back to the stamped superrepo", func(t *testing.T) {
		_, sub := wtHookBSuper(t)
		r := wtHookBRun(t, wtHookAPathEvent(sub, "Write", filepath.Join(sub, "production.py")),
			wtHookBOpts{scope: "superrepo", topology: wtHookBMonoSubs, env: map[string]string{"WORKTREE_GATE_SCOPE": "repository"}})
		if r.Code != 0 || r.Stdout != "" || !strings.Contains(r.Stderr, "invalid WORKTREE_GATE_SCOPE") {
			t.Fatalf("want allow with the invalid-scope warning, got exit=%d stdout=%q stderr=%q", r.Code, r.Stdout, r.Stderr)
		}
	})

	t.Run("valid scope override selects subrepo enforcement", func(t *testing.T) {
		super, _ := wtHookBSuper(t)
		r := wtHookBRun(t, wtHookAPathEvent(super, "Write", filepath.Join(super, "src", "generated.py")),
			wtHookBOpts{scope: "superrepo", topology: wtHookBMonoSubs, env: map[string]string{"WORKTREE_GATE_SCOPE": "subrepo"}})
		wtHookAAllowed(t, r)
	})

	t.Run("proven superrepo allows central path and blocks production", func(t *testing.T) {
		super, sub := wtHookBSuper(t)
		central := filepath.Join(super, "openspec", "changes", "demo", "tasks.md")
		wtHookAAllowed(t, wtHookBRun(t, wtHookAPathEvent(super, "Write", central), wtHookBOpts{}))
		wtHookABlocked(t, wtHookBRun(t, wtHookAPathEvent(super, "Write", filepath.Join(super, "src", "generated.py")), wtHookBOpts{}))
		wtHookABlocked(t, wtHookBRun(t, wtHookAPathEvent(sub, "Write", filepath.Join(sub, "src.py")), wtHookBOpts{}))
	})

	t.Run("scope matrix keeps the central and production floor", func(t *testing.T) {
		super, sub := wtHookBSuper(t)
		central := filepath.Join(super, "openspec", "changes", "matrix", "tasks.md")
		superProd := filepath.Join(super, "src", "generated.py")
		subProd := filepath.Join(sub, "src.py")
		for _, scope := range []string{"auto", "superrepo", "subrepo"} {
			o := wtHookBOpts{scope: scope, topology: wtHookBMonoSubs}
			wtHookAAllowed(t, wtHookBRun(t, wtHookAPathEvent(super, "Write", central), o))
			if scope == "subrepo" {
				wtHookAAllowed(t, wtHookBRun(t, wtHookAPathEvent(super, "Write", superProd), o))
			} else {
				wtHookABlocked(t, wtHookBRun(t, wtHookAPathEvent(super, "Write", superProd), o))
			}
			if scope == "superrepo" {
				wtHookAAllowed(t, wtHookBRun(t, wtHookAPathEvent(sub, "Write", subProd), o))
			} else {
				wtHookABlocked(t, wtHookBRun(t, wtHookAPathEvent(sub, "Write", subProd), o))
			}
		}
	})

	t.Run("shell central and non-central share the scope decision", func(t *testing.T) {
		super, _ := wtHookBSuper(t)
		o := wtHookBOpts{topology: wtHookBMonoSubs}
		central := filepath.Join(super, "openspec", "changes", "shell", "tasks.md")
		wtHookAAllowed(t, wtHookBRun(t, wtHookAShellEvent(super, "echo x > "+central), o))
		wtHookABlocked(t, wtHookBRun(t, wtHookAShellEvent(super, "echo x > "+filepath.Join(super, "src", "generated.py")), o))
	})

	t.Run("uninitialized module does not prove central scope", func(t *testing.T) {
		super, sub := wtHookBSuper(t)
		wtHookAGit(t, super, "submodule", "deinit", "-f", "--", "apps/api")
		if err := os.RemoveAll(sub); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(super, "openspec", "changes", "uninitialized", "tasks.md")
		wtHookABlocked(t, wtHookBRun(t, wtHookAPathEvent(super, "Write", target), wtHookBOpts{topology: wtHookBMonoSubs}))
	})

	// No Go counterpart: only ResolveCentralRoot is pinned, never the decision.
	t.Run("symlink escape does not receive the central exception", func(t *testing.T) {
		super, _ := wtHookBSuper(t)
		outside := filepath.Join(TempDir(t), "outside")
		wtHookBModule(t, outside)
		centralRoot := filepath.Join(super, "openspec", "changes")
		mustMkdir(t, centralRoot)
		if err := os.Symlink(outside, filepath.Join(centralRoot, "escape")); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(centralRoot, "escape", "tasks.md")
		wtHookABlocked(t, wtHookBRun(t, wtHookAPathEvent(super, "Write", target), wtHookBOpts{topology: wtHookBMonoSubs}))
	})

	t.Run("duplicate and nested registrations fail safe", func(t *testing.T) {
		super, _ := wtHookBSuper(t)
		wtHookBAppend(t, filepath.Join(super, ".gitmodules"), "\n[submodule.duplicate]\n\tpath = apps/api\n[submodule.nested]\n\tpath = apps/api/nested\n")
		central := filepath.Join(super, "openspec", "changes", "ambiguous", "tasks.md")
		wtHookABlocked(t, wtHookBRun(t, wtHookAPathEvent(super, "Write", central), wtHookBOpts{scope: "superrepo", topology: wtHookBMonoSubs}))
	})

	t.Run("nested registration fails safe even when the outer one is initialized", func(t *testing.T) {
		super, _ := wtHookBSuper(t)
		wtHookBAppend(t, filepath.Join(super, ".gitmodules"), "\n[submodule.nested]\n\tpath = apps/api/nested\n")
		central := filepath.Join(super, "openspec", "changes", "nested", "tasks.md")
		wtHookABlocked(t, wtHookBRun(t, wtHookAPathEvent(super, "Write", central), wtHookBOpts{topology: wtHookBMonoSubs}))
	})

	t.Run("relative git-common fallback anchors to the owner root", func(t *testing.T) {
		super, _ := wtHookBSuper(t)
		realGit, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		fakeBin := filepath.Join(TempDir(t), "fake-bin")
		mustMkdir(t, fakeBin)
		// Emulates a git without `rev-parse --path-format=absolute`.
		script := "#!/bin/sh\n" +
			`if [ "$1" = "-C" ] && [ "$3" = "rev-parse" ] && [ "$4" = "--path-format=absolute" ]; then` + "\n" +
			`  root="$2"; shift 4; exec ` + realGit + ` -C "$root" rev-parse "$@"` + "\n" +
			"fi\n" +
			"exec " + realGit + ` "$@"` + "\n"
		if err := os.WriteFile(filepath.Join(fakeBin, "git"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		unrelated := filepath.Join(TempDir(t), "unrelated-cwd")
		mustMkdir(t, unrelated)
		target := filepath.Join(super, "openspec", "changes", "legacy-git", "tasks.md")
		r := wtHookBRun(t, wtHookAPathEvent(unrelated, "Write", target), wtHookBOpts{
			topology: wtHookBMonoSubs,
			env:      map[string]string{"PATH": fakeBin + string(os.PathListSeparator) + os.Getenv("PATH")},
		})
		wtHookAAllowed(t, r)
	})

	t.Run("explicit vendored topology disables scope classification", func(t *testing.T) {
		super, _ := wtHookBSuper(t)
		target := filepath.Join(super, "openspec", "changes", "vendored", "tasks.md")
		for _, topology := range []string{"standalone", "monorepo-apps"} {
			wtHookABlocked(t, wtHookBRun(t, wtHookAPathEvent(super, "Write", target), wtHookBOpts{topology: topology}))
		}
	})
}

// Internal URI allowlist (py :694-:780): path mode only, twelve schemes; masked
// paths and unknown schemes stay gated.
func TestWtHookBURI(t *testing.T) {
	repos := map[string]string{"main": wtHookARepo(t, "main"), "development": wtHookARepo(t, "development")}

	t.Run("internal schemes allowed on protected branches", func(t *testing.T) {
		for branch, repo := range repos {
			for _, uri := range []string{
				"xd://resolve", "artifact://abc123", "local://plan.md",
				"vault://hermes-vault/doc.md", "skill://testing/init",
				"rule://worktree-gate", "agent://abc123", "history://abc123",
				"mcp://trello/get_health", "issue://42", "pr://42", "omp://",
			} {
				r := wtHookBRun(t, wtHookAPathEvent(repo, "Write", uri), wtHookBOpts{})
				if r.Code != 0 || r.Stdout != "" || r.Stderr != "" {
					t.Errorf("%s %s: want allow, got exit=%d stdout=%q stderr=%q", branch, uri, r.Code, r.Stdout, r.Stderr)
				}
			}
		}
	})

	main := repos["main"]
	t.Run("shell mode literal URI target stays gated", func(t *testing.T) {
		wtHookABlocked(t, wtHookBRun(t, wtHookAShellEvent(main, "echo x > xd://"+main+"/src.py"), wtHookBOpts{}))
	})
	t.Run("shell mode bare URI literal stays gated", func(t *testing.T) {
		wtHookABlocked(t, wtHookBRun(t, wtHookAShellEvent(main, "echo x > xd://out.txt"), wtHookBOpts{}))
	})
	t.Run("traversal-masked path stays gated", func(t *testing.T) {
		name := filepath.Base(main)
		wtHookABlocked(t, wtHookBRun(t, wtHookAPathEvent(main, "Write", "xd://"+name+"/../"+name+"/src/app.py"), wtHookBOpts{}))
	})
	t.Run("absolute path after the scheme stays gated", func(t *testing.T) {
		wtHookABlocked(t, wtHookBRun(t, wtHookAPathEvent(main, "Write", "xd://"+main+"/src/app.py"), wtHookBOpts{}))
	})
	for name, uri := range map[string]string{
		"https":  "https://example.com/src.py",
		"file":   "file:///etc/hosts",
		"custom": "custom://thing",
	} {
		t.Run("unknown scheme "+name+" stays gated", func(t *testing.T) {
			wtHookABlocked(t, wtHookBRun(t, wtHookAPathEvent(main, "Write", uri), wtHookBOpts{}))
		})
	}
}

const (
	wtHookBDegrade1 = "command cwd could not be recovered"
	wtHookBDegrade2 = "not classified against the host process cwd"
)

// wtHookBDegraded asserts the honest degrade: allow, say so, never block on the
// host process cwd.
func wtHookBDegraded(t *testing.T, r Result) {
	t.Helper()
	if r.Code != 0 || r.Stdout != "" {
		t.Fatalf("want degrade allow, got exit=%d stdout=%q stderr=%q", r.Code, r.Stdout, r.Stderr)
	}
	for _, want := range []string{wtHookBDegrade1, wtHookBDegrade2} {
		if !strings.Contains(r.Stderr, want) {
			t.Fatalf("stderr missing %q: %q", want, r.Stderr)
		}
	}
	if strings.Contains(r.Stderr, "refusing") {
		t.Fatalf("stderr must not refuse: %q", r.Stderr)
	}
}

// Event cwd versus process cwd (py :783-:880). The process runs inside the
// protected repository so a wrong fallback would block.
func TestWtHookBEventCwd(t *testing.T) {
	main := wtHookARepo(t, "main")
	external := filepath.Join(TempDir(t), "external")
	mustMkdir(t, external)
	mustMkdir(t, filepath.Join(filepath.Dir(main), "outside"))
	inRepo := wtHookBOpts{dir: main}

	withCwd := func(event map[string]any, cwd any) map[string]any {
		if cwd == nil {
			delete(event, "cwd")
		} else {
			event["cwd"] = cwd
		}
		return event
	}
	pathRel := func() map[string]any { return wtHookAPathEvent(main, "Write", "src/app.py") }
	shellRel := func() map[string]any { return wtHookAShellEvent(main, "echo x > out.log") }

	t.Run("relative path uses the event cwd, not the process cwd", func(t *testing.T) {
		wtHookAAllowed(t, wtHookBRun(t, withCwd(wtHookAPathEvent(main, "Write", "out.txt"), external), inRepo))
	})
	t.Run("relative path with the event cwd inside the protected repo blocks", func(t *testing.T) {
		wtHookABlocked(t, wtHookBRun(t, wtHookAPathEvent(main, "Write", "src/app.py"), wtHookBOpts{dir: external}))
	})
	t.Run("absolute candidate is unchanged by the event cwd", func(t *testing.T) {
		wtHookABlocked(t, wtHookBRun(t, withCwd(wtHookAPathEvent(main, "Write", filepath.Join(main, "src.py")), external), inRepo))
	})
	t.Run("relative shell write uses the event cwd", func(t *testing.T) {
		wtHookAAllowed(t, wtHookBRun(t, withCwd(shellRel(), external), inRepo))
	})

	degrades := []struct {
		name  string
		event map[string]any
	}{
		{"missing event cwd", withCwd(pathRel(), nil)},
		{"relative event cwd", withCwd(pathRel(), "relative/dir")},
		{"relative event cwd traversal to an existing sibling", withCwd(pathRel(), "../outside")},
		{"nonexistent event cwd", withCwd(pathRel(), filepath.Join(external, "does-not-exist"))},
		{"relative shell write, missing event cwd", withCwd(shellRel(), nil)},
		{"relative shell write, nonexistent event cwd", withCwd(shellRel(), filepath.Join(external, "does-not-exist"))},
	}
	for _, tc := range degrades {
		t.Run(tc.name+" degrades", func(t *testing.T) {
			wtHookBDegraded(t, wtHookBRun(t, tc.event, inRepo))
		})
	}
}
