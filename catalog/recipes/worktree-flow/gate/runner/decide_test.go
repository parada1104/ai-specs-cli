package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitFixture builds a real git repository in a temp dir and returns its root.
// The repo is left on a branch named by wantBranch.
func gitFixture(t *testing.T, wantBranch string) string {
	t.Helper()
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("config", "user.email", "test@example.invalid")
	git("config", "user.name", "test")
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "README.md")
	git("commit", "-qm", "fixture")
	git("checkout", "-q", "-B", wantBranch)
	return root
}

func TestDecideProtectedMainBlocks(t *testing.T) {
	root := gitFixture(t, "main")
	d := Decide(filepath.Join(root, "src.py"), root, "auto", "auto", []string{"main", "development"})
	if d.Allow {
		t.Fatal("Decide on protected main = allow, want block")
	}
	if d.Branch != "main" {
		t.Fatalf("Decide block branch = %q, want main", d.Branch)
	}
}

func TestDecideFeatureBranchAllows(t *testing.T) {
	root := gitFixture(t, "feature-x")
	if d := Decide(filepath.Join(root, "src.py"), root, "auto", "auto", []string{"main", "development"}); !d.Allow {
		t.Fatalf("Decide on feature branch = block(%q), want allow", d.Branch)
	}
}

func TestDecideDevelopmentBlocks(t *testing.T) {
	root := gitFixture(t, "development")
	d := Decide(filepath.Join(root, "a.txt"), root, "auto", "auto", []string{"main", "development"})
	if d.Allow {
		t.Fatal("Decide on protected development = allow, want block")
	}
	if d.Branch != "development" {
		t.Fatalf("Decide block branch = %q, want development", d.Branch)
	}
}

func TestDecideOutsideRepoAllows(t *testing.T) {
	root := gitFixture(t, "main")
	external := t.TempDir()
	if d := Decide(filepath.Join(external, "out.txt"), root, "auto", "auto", []string{"main"}); !d.Allow {
		t.Fatalf("Decide outside any repo = block(%q), want allow", d.Branch)
	}
}

func TestDecideLinkedWorktreeAllows(t *testing.T) {
	root := gitFixture(t, "main")
	wt := filepath.Join(t.TempDir(), "wt")
	cmd := exec.Command("git", "-C", root, "worktree", "add", "-q", "-b", "feat", wt)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v\n%s", err, out)
	}
	if d := Decide(filepath.Join(wt, "x.py"), wt, "auto", "auto", []string{"main", "development"}); !d.Allow {
		t.Fatalf("Decide inside linked worktree = block(%q), want allow", d.Branch)
	}
}

func TestDecideNonexistentTargetInsideRepoBlocks(t *testing.T) {
	// A write target that does not exist yet is still a repo write and MUST
	// block on a protected branch (corpus correction 1.20: a nonexistent path
	// must not fail open). Legacy's existing_ancestor walks up to the repo
	// root, which exists.
	root := gitFixture(t, "main")
	ghost := filepath.Join(root, "does-not-exist", "deep", "x.py")
	d := Decide(ghost, root, "auto", "auto", []string{"main"})
	if d.Allow {
		t.Fatalf("Decide on nonexistent target inside protected repo = allow, want block")
	}
	if d.Branch != "main" {
		t.Fatalf("Decide block branch = %q, want main", d.Branch)
	}
}

func TestIsClaudeException(t *testing.T) {
	cases := []struct {
		raw  string
		abs  string
		want bool
	}{
		{".claude/settings.json", "/repo/.claude/settings.json", true},
		{"/repo/.claude/settings.local.json", "/repo/.claude/settings.local.json", true},
		{"x", "/repo/.claude/hooks/pre-commit", true},
		{"src.py", "/repo/src.py", false},
		{"settings.json", "/repo/settings.json", false},
		{".claude/settings.json", "/other/.claude/settings.json", true},
		{"src.py", "/repo/.claude/notes.txt", false},
	}
	for _, tc := range cases {
		if got := IsClaudeException(tc.raw, tc.abs); got != tc.want {
			t.Fatalf("IsClaudeException(%q, %q) = %v, want %v", tc.raw, tc.abs, got, tc.want)
		}
	}
}

func TestBlockMessageVerbatim(t *testing.T) {
	// createWorktree=true keeps the legacy /worktree-new sentence plus the named cwd.
	cwd := "/repo"
	want := "worktree-gate: refusing to Write '/repo/src.py' on protected branch 'main' in the main worktree (/repo). Create a dedicated worktree first (e.g. /worktree-new) and edit there — exploration ends at the first write."
	if got := BlockMessage(false, "Write", "/repo/src.py", "main", cwd, true); got != want {
		t.Fatalf("path block message:\n got %q\nwant %q", got, want)
	}
	wantShell := "worktree-gate: refusing shell command that writes '/repo/out.log' on protected branch 'main' in the main worktree (/repo) — using bash/shell to write here bypasses the worktree gate. Create a dedicated worktree first (e.g. /worktree-new) and run there — exploration ends at the first write."
	if got := BlockMessage(true, "Bash", "/repo/out.log", "main", cwd, true); got != wantShell {
		t.Fatalf("shell block message:\n got %q\nwant %q", got, wantShell)
	}
}

func TestBlockMessageNoCreateWorktreeNamesCwd(t *testing.T) {
	other := "/other/primary"
	got := BlockMessage(true, "Bash", "f.txt", "main", other, false)
	if !strings.Contains(got, other) {
		t.Fatalf("must name command cwd %q: %q", other, got)
	}
	if strings.Contains(got, "/worktree-new") {
		t.Fatalf("non-session primary must not suggest /worktree-new: %q", got)
	}
	if !strings.Contains(got, "bash/shell") {
		t.Fatalf("shell variant must name bash-bypass risk: %q", got)
	}
	gotPath := BlockMessage(false, "Write", "f.txt", "main", other, false)
	if strings.Contains(gotPath, "/worktree-new") || !strings.Contains(gotPath, other) {
		t.Fatalf("path createWorktree=false: %q", gotPath)
	}
}

func TestBlockMessageDefaultTool(t *testing.T) {
	got := BlockMessage(false, "", "/repo/x", "main", "/repo", true)
	if !strings.HasPrefix(got, "worktree-gate: refusing to edit '/repo/x' on protected branch 'main'") {
		t.Fatalf("default-tool message = %q, want 'edit' fallback", got)
	}
}

func TestAskMessagePresentsThreeDestinationsAndNoSelfBypass(t *testing.T) {
	got := AskMessage(false, "Write", "/repo/src.py", "development", "/repo", true)
	for _, want := range []string{
		"worktree-gate: refusing to Write '/repo/src.py' on protected branch 'development' in the main worktree (/repo).",
		"(1) create a dedicated worktree (recommended)",
		"(2) create a feature branch here",
		"(3) write on the protected branch with the user's explicit override",
		"Ask the user where to put this work",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("ask message missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "WORKTREE_GATE_MODE=off") || strings.Contains(got, "to bypass") {
		t.Fatalf("ask message must not advertise a self-bypass: %q", got)
	}
	if !strings.Contains(got, "refusing") {
		t.Fatalf("ask message must refuse the write: %q", got)
	}
}

func TestAskMessageWithoutCreateWorktree(t *testing.T) {
	got := AskMessage(true, "Bash", "f.txt", "main", "/other/primary", false)
	if strings.Contains(got, "WORKTREE_GATE_MODE=off") {
		t.Fatalf("ask must not advertise off: %q", got)
	}
	if strings.Contains(got, "/worktree-new") {
		t.Fatalf("ask createWorktree=false must not contain /worktree-new: %q", got)
	}
	if !strings.Contains(got, "/other/primary") {
		t.Fatalf("ask must name cwd: %q", got)
	}
	for _, want := range []string{"(1)", "(2)", "(3)", "Ask the user where to put this work"} {
		if !strings.Contains(got, want) {
			t.Fatalf("ask missing three-destination guidance %q: %s", want, got)
		}
	}
}

func TestAskMessageShellVariant(t *testing.T) {
	got := AskMessage(true, "Bash", "/repo/out.log", "main", "/repo", true)
	if !strings.HasPrefix(got, "worktree-gate: refusing shell command that writes '/repo/out.log' on protected branch 'main'") {
		t.Fatalf("shell ask message prefix = %q", got)
	}
	if !strings.Contains(got, "Ask the user where to put this work") {
		t.Fatalf("shell ask message missing the user prompt: %q", got)
	}
	if strings.Contains(got, "WORKTREE_GATE_MODE=off") {
		t.Fatalf("shell ask message must not advertise self-bypass: %q", got)
	}
}

func TestAskMessageDefaultTool(t *testing.T) {
	got := AskMessage(false, "", "/repo/x", "main", "/repo", true)
	if !strings.HasPrefix(got, "worktree-gate: refusing to edit '/repo/x' on protected branch 'main'") {
		t.Fatalf("default-tool ask message = %q, want 'edit' fallback", got)
	}
}

func TestDegradeMessage(t *testing.T) {
	for _, mode := range []string{"always", "ask"} {
		got := DegradeMessage(mode)
		if strings.Contains(got, "/worktree-new") || strings.Contains(got, "WORKTREE_GATE_MODE=off") || strings.Contains(got, "to bypass") {
			t.Fatalf("DegradeMessage(%s) leaked bypass/worktree-new: %q", mode, got)
		}
		if !strings.Contains(got, "command cwd") {
			t.Fatalf("DegradeMessage(%s) must mention unrecoverable command cwd: %q", mode, got)
		}
	}
	always := DegradeMessage("always")
	ask := DegradeMessage("ask")
	if always == ask {
		t.Fatal("always vs ask degrade wording may differ")
	}
}

func TestDefaultTool(t *testing.T) {
	if got := defaultTool(""); got != "edit" {
		t.Fatalf("defaultTool(empty) = %q, want edit", got)
	}
	if got := defaultTool("Write"); got != "Write" {
		t.Fatalf("defaultTool(Write) = %q, want Write", got)
	}
}

func TestDecideSuperrepoCentralPlanningExemptions(t *testing.T) {
	remote := makeRemoteModule(t)
	super := makeSuper(t, remote)
	cmd := exec.Command("git", "-C", super, "checkout", "-q", "-B", "main")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git checkout main: %v\n%s", err, out)
	}

	allowed := []string{
		filepath.Join(super, "openspec", "changes", "c1", "plan.md"),
		filepath.Join(super, "odd", "changes", "c1", "plan.md"),
		filepath.Join(super, "odd", "tasks", "t1.md"),
	}
	for _, p := range allowed {
		if d := Decide(p, super, "auto", "auto", []string{"main", "development"}); !d.Allow {
			t.Fatalf("Decide(%q) on superrepo main = block(%q), want allow", p, d.Branch)
		}
	}

	blocked := []string{
		filepath.Join(super, "odd", "specs", "s1", "spec.md"),
		filepath.Join(super, "odd", "changes-evil", "x.md"),
		filepath.Join(super, "src.py"),
	}
	for _, p := range blocked {
		d := Decide(p, super, "auto", "auto", []string{"main", "development"})
		if d.Allow || d.Branch != "main" {
			t.Fatalf("Decide(%q) on superrepo main = %+v, want block(main)", p, d)
		}
	}
}

func TestDecideCentralPlanningSymlinkEscapeRejected(t *testing.T) {
	newMainSuper := func(t *testing.T) string {
		t.Helper()
		remote := makeRemoteModule(t)
		super := makeSuper(t, remote)
		cmd := exec.Command("git", "-C", super, "checkout", "-q", "-B", "main")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git checkout main: %v\n%s", err, out)
		}
		for _, dir := range []string{"src", "outside", "internal"} {
			if err := os.MkdirAll(filepath.Join(super, dir), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		return super
	}

	t.Run("real planning directory allowed", func(t *testing.T) {
		super := newMainSuper(t)
		if err := os.MkdirAll(filepath.Join(super, "odd", "changes", "c1"), 0o755); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(super, "odd", "changes", "c1", "plan.md")
		if d := Decide(p, super, "auto", "auto", []string{"main", "development"}); !d.Allow {
			t.Fatalf("Decide(%q) = block(%q), want allow", p, d.Branch)
		}
	})

	exemptRootSymlinks := []struct {
		name    string
		parent  string
		link    string
		target  string
		writeTo string
	}{
		{"odd/changes -> ../src", "odd", "changes", "../src", "odd/changes/pwn.go"},
		{"openspec/changes -> ../outside", "openspec", "changes", "../outside", "openspec/changes/pwn.go"},
		{"odd -> ../outside", "", "odd", "outside", "odd/changes/pwn.go"},
		{"odd/tasks -> ../internal", "odd", "tasks", "../internal", "odd/tasks/pwn.go"},
	}
	for _, tc := range exemptRootSymlinks {
		t.Run("exempt root symlink "+tc.name, func(t *testing.T) {
			super := newMainSuper(t)
			parentDir := filepath.Join(super, tc.parent)
			if err := os.MkdirAll(parentDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(tc.target, filepath.Join(parentDir, tc.link)); err != nil {
				t.Fatal(err)
			}
			cand := filepath.Join(super, tc.writeTo)
			d := Decide(cand, super, "auto", "auto", []string{"main", "development"})
			if d.Allow || d.Branch != "main" {
				t.Fatalf("Decide(%q) via symlink %s = %+v, want block(main)", cand, tc.name, d)
			}
		})
	}

	t.Run("internal symlink escaping planning rejected", func(t *testing.T) {
		super := newMainSuper(t)
		changesDir := filepath.Join(super, "odd", "changes")
		if err := os.MkdirAll(changesDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("../../src", filepath.Join(changesDir, "escape")); err != nil {
			t.Fatal(err)
		}
		cand := filepath.Join(changesDir, "escape", "pwn.go")
		d := Decide(cand, super, "auto", "auto", []string{"main", "development"})
		if d.Allow || d.Branch != "main" {
			t.Fatalf("Decide(%q) via internal symlink = %+v, want block(main)", cand, d)
		}
	})
}
