// Ported from tests/test_worktree_gate_hook.py lines 1-517 (path, shell and mode
// blocking): stdin JSON into the real `ai-specs worktree-gate`, against real git
// repositories. Cases a Go test already pins are not repeated here; the case map
// lives in the slice 12D report.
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

// wtHookAEnv is the hermetic environment for git and the gate: no user git
// config, and no inherited gate overrides.
func wtHookAEnv(home string, extra map[string]string) []string {
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"TMPDIR=" + home,
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"LC_ALL=C",
	}
	for k, v := range extra {
		env = append(env, k+"="+v)
	}
	return env
}

func wtHookAGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = wtHookAEnv(dir, nil)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// wtHookARepo builds a real repository with one commit, left on branch.
func wtHookARepo(t *testing.T, branch string) string {
	t.Helper()
	repo := filepath.Join(TempDir(t), "repo")
	mustMkdir(t, repo)
	wtHookAGit(t, repo, "init", "-q")
	wtHookAGit(t, repo, "config", "user.email", "t@t.t")
	wtHookAGit(t, repo, "config", "user.name", "t")
	WriteFile(t, filepath.Join(repo, "README.md"), "x\n")
	wtHookAGit(t, repo, "add", "-A")
	wtHookAGit(t, repo, "commit", "-qm", "init")
	wtHookAGit(t, repo, "checkout", "-q", "-B", branch)
	return repo
}

type wtHookAOpts struct {
	mode string            // --gate-mode; default always
	env  map[string]string // extra environment
}

// wtHookARun feeds stdin to `ai-specs worktree-gate` with the launcher flags the
// retired Python helper passed. stdin is a string or any JSON-encodable event.
func wtHookARun(t *testing.T, stdin any, o wtHookAOpts) Result {
	t.Helper()
	input, ok := stdin.(string)
	if !ok {
		raw, err := json.Marshal(stdin)
		if err != nil {
			t.Fatal(err)
		}
		input = string(raw)
	}
	mode := o.mode
	if mode == "" {
		mode = "always"
	}
	home := TempDir(t)
	cmd := exec.Command(binary, "worktree-gate",
		"--gate-mode", mode, "--gate-scope", "auto", "--repo-topology", "auto",
		"--protected", "main development")
	cmd.Dir = home
	cmd.Env = wtHookAEnv(home, o.env)
	cmd.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
}

func wtHookAPathEvent(repo, tool, file string) map[string]any {
	return map[string]any{
		"event": "pre-tool-use", "tool_name": tool,
		"tool_input": map[string]any{"file_path": file}, "cwd": repo,
	}
}

func wtHookAShellEvent(repo, command string) map[string]any {
	return map[string]any{
		"event": "pre-tool-use", "tool_name": "Bash",
		"tool_input": map[string]any{"command": command}, "cwd": repo,
	}
}

// wtHookACursorEvent is the Cursor beforeShellExecution payload: top-level command and cwd.
func wtHookACursorEvent(repo, command string) map[string]any {
	return map[string]any{"command": command, "cwd": repo}
}

func wtHookAAllowed(t *testing.T, r Result) {
	t.Helper()
	if r.Code != 0 || r.Stdout != "" || r.Stderr != "" {
		t.Fatalf("want allow (0, empty, empty), got exit=%d stdout=%q stderr=%q", r.Code, r.Stdout, r.Stderr)
	}
}

func wtHookABlocked(t *testing.T, r Result, stderrHas ...string) {
	t.Helper()
	if r.Code != 2 || r.Stdout != "" {
		t.Fatalf("want block (2, empty stdout), got exit=%d stdout=%q stderr=%q", r.Code, r.Stdout, r.Stderr)
	}
	for _, want := range append([]string{"worktree-gate"}, stderrHas...) {
		if !strings.Contains(r.Stderr, want) {
			t.Fatalf("stderr missing %q: %q", want, r.Stderr)
		}
	}
}

// Path mode wiring and fail-open inputs (py :159-:200 minus the cases Decide and
// the config tables already pin).
func TestWtHookAPathMode(t *testing.T) {
	main := wtHookARepo(t, "main")

	t.Run("claude settings allowed on protected branch", func(t *testing.T) {
		wtHookAAllowed(t, wtHookARun(t, wtHookAPathEvent(main, "Write", filepath.Join(main, ".claude", "settings.json")), wtHookAOpts{}))
	})
	t.Run("missing file_path fails open", func(t *testing.T) {
		wtHookAAllowed(t, wtHookARun(t, map[string]any{"event": "pre-tool-use", "tool_name": "Write", "tool_input": map[string]any{}}, wtHookAOpts{}))
	})
	t.Run("malformed stdin fails open", func(t *testing.T) {
		wtHookAAllowed(t, wtHookARun(t, "not json", wtHookAOpts{}))
	})
	t.Run("env mode off beats stamped always", func(t *testing.T) {
		r := wtHookARun(t, wtHookAPathEvent(main, "Write", filepath.Join(main, "src.py")),
			wtHookAOpts{mode: "always", env: map[string]string{"WORKTREE_GATE_MODE": "off"}})
		wtHookAAllowed(t, r)
	})
}

// Shell writes the extractor must catch, from the shell-string pass 1 and the
// interpreter-body pass 2 (py :286-:350), plus the heredoc/perl/mv gaps.
func TestWtHookAShellBlocks(t *testing.T) {
	main := wtHookARepo(t, "main")
	src := func(name string) string { return filepath.Join(main, name) }
	WriteFile(t, src("cfg.yaml"), "a\n")

	cases := []struct {
		name    string
		command string
		cursor  bool
	}{
		{"cursor native payload command extracted", "echo x > " + src("src.py"), true},
		{"cursor shell redirect", "echo x > " + src("src.py"), true},
		{"redirect gt", "echo x > " + src("src.py"), false},
		{"redirect append", "echo x >> " + src("notes.md"), false},
		{"tee", "echo x | tee " + src("out.log"), false},
		{"tee -a", "echo x | tee -a " + src("out.log"), false},
		{"sed -i relative path via event cwd", "sed -i 's/a/b/' cfg.yaml", false},
		{"perl -i", "perl -i -pe 's/a/b/' " + src("Makefile"), false},
		{"cp dest", "cp /tmp/src.py " + src("src.py"), false},
		{"mv dest", "mv /tmp/src.py " + src("src.py"), false},
		{"python -c open w", `python3 -c "open('` + src("src.py") + `','w').write('x')"`, false},
		{"python heredoc write_text", "python3 <<'PY'\nfrom pathlib import Path\nPath('" + src("gen.py") + "').write_text('x')\nPY", false},
		{"node writeFileSync", `node -e "require('fs').writeFileSync('` + src("dist.js") + `','x')"`, false},
		{"ruby File.write", `ruby -e "File.write('` + src("x.txt") + `','s')"`, false},
		// Not in the Python suite: a plain heredoc feeding a redirect.
		{"cat heredoc redirect", "cat > " + src("note.txt") + " <<'EOF'\nhello\nEOF", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			event := wtHookAShellEvent(main, tc.command)
			if tc.cursor {
				event = wtHookACursorEvent(main, tc.command)
			}
			wtHookABlocked(t, wtHookARun(t, event, wtHookAOpts{}))
		})
	}
}

// Shell commands that must not block on a protected branch (py :353-:517).
func TestWtHookAShellFailOpen(t *testing.T) {
	main := wtHookARepo(t, "main")
	feature := wtHookARepo(t, "feature-shell")
	wt := filepath.Join(TempDir(t), "wt")
	wtHookAGit(t, main, "worktree", "add", "-q", "-b", "feat-shell", wt)

	cases := []struct {
		name  string
		event map[string]any
	}{
		{"missing command", map[string]any{"event": "pre-tool-use", "tool_name": "Bash", "tool_input": map[string]any{}, "cwd": main}},
		{"git status", wtHookAShellEvent(main, "git status --porcelain")},
		{"ls", wtHookAShellEvent(main, "ls -la")},
		{"cat", wtHookAShellEvent(main, "cat "+filepath.Join(main, "README.md"))},
		{"quoted false redirect", wtHookAShellEvent(main, "echo 'a > b'")},
		{"fd dup", wtHookAShellEvent(main, "echo hi 2>&1")},
		{"ambiguous python variable path", wtHookAShellEvent(main, `python3 -c "open(dst,'w')"`)},
		{"write outside repo", wtHookAShellEvent(main, "echo x > /tmp/out.txt")},
		{"write inside linked worktree", wtHookAShellEvent(main, "echo x > "+filepath.Join(wt, "x.py"))},
		{"unbalanced quote non-write", wtHookAShellEvent(main, `echo "unterminated`)},
		{"read-only heredoc", wtHookAShellEvent(main, "python3 <<'PY'\nprint(open('README.md').read())\nPY")},
		{"write on feature branch", wtHookAShellEvent(feature, "echo x > "+filepath.Join(feature, "src.py"))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wtHookAAllowed(t, wtHookARun(t, tc.event, wtHookAOpts{}))
		})
	}
}

// Shell block messages and gate_mode (py :481-:517).
func TestWtHookAShellMessages(t *testing.T) {
	main := wtHookARepo(t, "main")
	event := wtHookAShellEvent(main, "echo x > "+filepath.Join(main, "src.py"))

	t.Run("block message names bash bypass and worktree-new", func(t *testing.T) {
		wtHookABlocked(t, wtHookARun(t, event, wtHookAOpts{}), "bash/shell", "/worktree-new")
	})
	t.Run("ask offers user destinations and no bypass", func(t *testing.T) {
		r := wtHookARun(t, event, wtHookAOpts{mode: "ask"})
		wtHookABlocked(t, r,
			"Ask the user where to put this work",
			"create a dedicated worktree (recommended)")
		if strings.Contains(r.Stderr, "WORKTREE_GATE_MODE=off") {
			t.Fatalf("ask message advertises the off bypass: %q", r.Stderr)
		}
	})
}
