package blackbox

// Port of tests/test_tracker_card_gate_hook.py for the contract the live
// classifier holds. The retired bash script is not driven: every test runs the
// shipped `ai-specs tracker-card-gate` hook through the binary against a repository
// with a bound tracker witness, so a graded command surfaces as the advisory
// `blocked at <checkpoint>` line on stderr and an ungraded one leaves stderr empty.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type tcgPortEnv struct {
	repo, common, home, tmp string
}

func tcgPortGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, out)
	}
}

// tcgPortNewEnv builds a committed repository on main whose tracker witness is
// bound and whose ledger holds no item, so every graded checkpoint reports
// needs-item.
func tcgPortNewEnv(t *testing.T) *tcgPortEnv {
	t.Helper()
	repo := filepath.Join(TempDir(t), "repo")
	mustMkdir(t, repo)
	tcgPortGit(t, repo, "init", "-q", "-b", "main")
	tcgPortGit(t, repo, "commit", "-q", "--allow-empty", "-m", "init")
	common := filepath.Join(repo, ".git")
	body, err := json.Marshal(map[string]any{
		"v": 1, "capability": "tracker", "state": "bound",
		"recipe_id": "tracker-flow", "candidates": []string{},
		"written_at": "2026-09-13T00:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	WriteFile(t, filepath.Join(common, "ai-specs", "ledger", "witness.json"), string(body))
	return &tcgPortEnv{repo: repo, common: common, home: IsolatedHome(t, true), tmp: TempDir(t)}
}

// run feeds one pre-tool-use event to the hook in mode always.
func (e *tcgPortEnv) run(t *testing.T, event any) Result {
	t.Helper()
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	return RunWith(t, "", Options{
		Home: e.home, TmpDir: e.tmp, NoProjectPath: true, Stdin: string(payload),
		Env: map[string]string{"TRACKER_LEDGER_MODE": "always", "AI_SPECS_HOOK_AGENT": "pi"},
	}, "tracker-card-gate")
}

func (e *tcgPortEnv) pathEvent(file string) map[string]any {
	return map[string]any{"event": "pre-tool-use", "tool_name": "Edit",
		"tool_input": map[string]any{"file_path": file}, "cwd": e.repo}
}

func (e *tcgPortEnv) shellEvent(command string) map[string]any {
	return map[string]any{"event": "pre-tool-use", "tool_name": "Bash",
		"tool_input": map[string]any{"command": command}, "cwd": e.repo}
}

func tcgPortBlocked(checkpoint string) string {
	return "tracker-card-gate: blocked at " + checkpoint + " — needs-item" +
		" (Tracker advisory: reported, not enforced).\n"
}

// wantGraded requires exit 0 (the host is advisory) and the block line of checkpoint.
func tcgPortWantGraded(t *testing.T, label string, r Result, checkpoint string) {
	t.Helper()
	if r.Code != 0 || r.Stdout != "" || r.Stderr != tcgPortBlocked(checkpoint) {
		t.Fatalf("%s: got (%d, %q, %q), want (0, %q, %q)", label, r.Code, r.Stdout, r.Stderr, "", tcgPortBlocked(checkpoint))
	}
}

// wantUngraded requires exit 0 and complete silence: nothing reached the ledger.
func tcgPortWantUngraded(t *testing.T, label string, r Result) {
	t.Helper()
	if r.Code != 0 || r.Stdout != "" || r.Stderr != "" {
		t.Fatalf("%s: got (%d, %q, %q), want (0, %q, %q)", label, r.Code, r.Stdout, r.Stderr, "", "")
	}
}

// wantWorkStartOnce writes twice on a branch with no item: the first production write
// gets the work-start advisory, the next one nothing.
func tcgPortWantWorkStartOnce(t *testing.T, label string, e *tcgPortEnv, file string) {
	t.Helper()
	r := e.run(t, e.pathEvent(file))
	if r.Code != 0 || r.Stdout != "" || !strings.HasPrefix(r.Stderr, "tracker-card-gate: needs-item at work-start for ") ||
		!strings.HasSuffix(r.Stderr, "(Tracker advisory).\n") {
		t.Fatalf("%s: got (%d, %q, %q), want the work-start advisory", label, r.Code, r.Stdout, r.Stderr)
	}
	tcgPortWantUngraded(t, label+", second write", e.run(t, e.pathEvent(file)))
}

// test_symlink_into_outside_never_grades
func TestTrackerCardGatePortSymlinkIntoOutsideNeverGrades(t *testing.T) {
	e := tcgPortNewEnv(t)
	outside := filepath.Join(TempDir(t), "outside-secret.py")
	WriteFile(t, outside, "x\n")
	WriteFile(t, filepath.Join(e.repo, "lib", "real.py"), "x\n")
	if err := os.Symlink(outside, filepath.Join(e.repo, "lib", "link.py")); err != nil {
		t.Fatal(err)
	}
	tcgPortWantUngraded(t, "symlink to outside", e.run(t, e.pathEvent(filepath.Join(e.repo, "lib", "link.py"))))
	// The control proves the fixture grades a product path in this repository.
	tcgPortWantWorkStartOnce(t, "control lib/real.py", e, filepath.Join(e.repo, "lib", "real.py"))
}

// test_cursor_native_shell_pr_create_grades
func TestTrackerCardGatePortCursorNativeShellPRCreateGrades(t *testing.T) {
	e := tcgPortNewEnv(t)
	r := e.run(t, map[string]any{"command": "gh pr create --fill", "cwd": e.repo})
	tcgPortWantGraded(t, "cursor top-level command", r, "pr-review")
}

// test_ambiguous_shell_commands_fail_open
func TestTrackerCardGatePortAmbiguousShellCommandsFailOpen(t *testing.T) {
	e := tcgPortNewEnv(t)
	tcgPortWantGraded(t, "control", e.run(t, e.shellEvent("gh pr create --fill")), "pr-review")
	for _, cmd := range []string{"gh pr view 1", "git status", "ls lib"} {
		tcgPortWantUngraded(t, cmd, e.run(t, e.shellEvent(cmd)))
	}
}

// test_archive_commands_are_not_gated_here: the Python name is kept; no archive
// spelling reaches any checkpoint.
func TestTrackerCardGatePortArchiveCommandsAreNotGated(t *testing.T) {
	e := tcgPortNewEnv(t)
	tcgPortWantGraded(t, "control", e.run(t, e.shellEvent("gh pr create --fill")), "pr-review")
	for _, cmd := range []string{
		"openspec archive needs-card",
		"ai-specs archive needs-card",
		"mv openspec/changes/needs-card openspec/changes/archive/needs-card",
		"git mv openspec/changes/needs-card openspec/changes/archive/needs-card",
		"mv -t openspec/changes/archive/ openspec/changes/needs-card",
		"set -e\n# archive\nopenspec archive needs-card",
	} {
		tcgPortWantUngraded(t, cmd, e.run(t, e.shellEvent(cmd)))
	}
}

// test_heredoc_bodies_are_not_gated
func TestTrackerCardGatePortHeredocBodiesAreNotGated(t *testing.T) {
	e := tcgPortNewEnv(t)
	tcgPortWantGraded(t, "control", e.run(t, e.shellEvent("gh pr create --fill")), "pr-review")
	for _, cmd := range []string{
		"cat > docs/x.md <<'EOF'\ngh pr create --fill\nEOF",
		"cat > docs/a <<'A'\ngh pr create --fill\nA\ncat > docs/b <<-B\n\topenspec archive x\n\tB",
		"printf '%s\n' \\\n  gh pr create --fill",
	} {
		tcgPortWantUngraded(t, cmd, e.run(t, e.shellEvent(cmd)))
	}
}

// test_shell_tokenizer_pr_create_matrix: true is Python's expected_rc 2 (detected).
func TestTrackerCardGatePortShellTokenizerPRCreateMatrix(t *testing.T) {
	cases := []struct {
		label, command string
		detected       bool
	}{
		{"comment-only-pr", "# create the PR\ngh pr create --fill", true},
		{"inline-comment-pr", "echo hi  # note\ngh pr create --fill", true},
		{"herestring", "cat <<< \"hello\"\ngh pr create --fill", true},
		{"quoted-shift", "echo \"a << b\"\ngh pr create --fill", true},
		{"quoted-heredoc-text", "echo '<<EOF'\ngh pr create --fill\nEOF", true},
		{"comment-heredoc-text", "# heredoc note <<EOF\ngh pr create --fill", true},
		{"gated-opener-command", "gh pr create --fill --body-file - <<'EOF'\nbody\nEOF", true},
		{"docs-heredoc-pr-body", "cat > docs/x.md <<'EOF'\ngh pr create --fill\nEOF", false},
		{"docs-heredoc-shift-body", "cat > docs/x.md <<-EOF\n\tgh pr create --fill\n\tEOF", false},
		{"inline-comment-semicolon", "echo hi  # note ; gh pr create --fill", false},
		{"inline-comment-and", "make test  # lint && gh pr create", false},
		{"comment-fallback", "echo a\n# fallback ; gh pr create", false},
		{"mid-word-hash-gated", "echo foo#bar; gh pr create --fill", true},
		{"escaped-hash-gated", "echo foo\\#bar; gh pr create --fill", true},
		{"quoted-hash-gh", "git commit -m \"fix #123 and gh pr create\"", false},
		{"quoted-gh", "echo 'gh pr create'", false},
		{"lone-cr-comment", "echo hi # note\rgh pr create --fill", false},
		{"vertical-tab-comment", "echo hi # note\vgh pr create --fill", false},
		{"crlf-heredoc-unquoted-then-gated", "cat > docs/x <<EOF\r\nbody\r\nEOF\r\ngh pr create --fill\r\n", true},
		{"crlf-heredoc-strip-tabs-then-gated", "cat > docs/x <<-EOF\r\n\tbody\r\n\tEOF\r\ngh pr create --fill\r\n", true},
		{"crlf-quoted-single-heredoc", "cat > docs/x <<'EOF'\r\nbody\r\nEOF\r\ngh pr create --fill\r\n", true},
		{"mixed-endings-heredoc-swallowed", "cat > docs/x <<EOF\r\nbody\r\nEOF\ngh pr create --fill\n", false},
		{"quoted-delimiter-prefix-suffix", "cat > docs/x <<'EO'F\nbody\nEOF\ngh pr create --fill", true},
		{"vertical-tab-delimiter", "cat > docs/x <<\vEOF\nbody\nEOF\ngh pr create --fill", false},
		{"vertical-tab-word-hash-gated", "echo a\v#note; gh pr create --fill", true},
		{"fold-midword-hash-continuation", "echo foo\\\n#bar \\\ngh pr create --fill", false},
		{"fold-space-backslash-comment-continuation", "echo foo \\\n#bar \\\ngh pr create --fill", true},
		{"comment-continuation-inline", "echo hi # note \\\ngh pr create --fill", true},
		{"comment-continuation-draft", "# gh pr create --draft \\\ngh pr create --fill", true},
		{"unquoted-heredoc-body-fold", "cat > docs/x <<EOF\nbody\\\nEOF\ngh pr create --fill", false},
		{"quoted-heredoc-body-literal", "cat > docs/x <<'EOF'\nbody\\\nEOF\ngh pr create --fill", true},
		{"joined-gated-command", "gh pr \\\ncreate --fill", true},
		{"joined-argv-not-command", "printf '%s\n' \\\n  gh pr create --fill", false},
		{"backslash-quoted-delimiter", "cat > docs/x <<\\EOF\nbody\nEOF\ngh pr create --fill", true},
		{"backslash-dq-escape-preserved", "cat > docs/x <<\"EO\\OF\"\nbody\nEO\\OF\ngh pr create --fill", true},
		{"backslash-dq-escape-literal", "cat > docs/x <<\"EO\\\\OF\"\nbody\nEOOF\ngh pr create --fill", false},
		{"eol-semicolon-pr", "echo a;\ngh pr create --fill", true},
		{"eol-ampersand-pr", "echo hi &\ngh pr create --fill", true},
		{"eol-pipe-pr", "echo hi |\ngh pr create --fill", true},
		{"eol-and-pr", "echo hi &&\ngh pr create --fill", true},
		{"bare-amp-inline-pr", "echo a & gh pr create --fill", true},
		{"compound-separator-pipe-amp", "echo a |& gh pr create --fill", true},
		{"compound-separator-case-amp", "case x in x) echo hit;& *) gh pr create --fill;; esac", true},
		{"compound-separator-case-inline-double-semicolon", "case y in x) echo hit;; *) gh pr create --fill;; esac", true},
		{"subshell-pr", "( gh pr create --fill )", true},
		{"subshell-unspaced-pr", "(gh pr create --fill)", true},
		{"coproc-named-subshell-pr", "coproc CO ( gh pr create --fill )", true},
		{"compound-separator-inline-double-semicolon", "echo a ;; gh pr create --fill", false},
		{"compound-separator-inline-semicolon-amp", "echo a ;& gh pr create --fill", false},
		{"case-reserved-word-pr", "case x in x) gh pr create --fill;; esac", true},
		{"case-glued-pattern-pr", "case x in x)gh pr create --fill;; esac", true},
		{"if-reserved-word-pr", "if true; then gh pr create --fill; fi", true},
		{"coproc-named-pr", "coproc CO { gh pr create --fill; }", true},
		{"coproc-gh-pr-create", "coproc gh pr create --fill", true},
		{"arith-command-shift", "((1<<2))\ngh pr create --fill", true},
		{"single-quote-backslash-pr", "echo 'a\\'\ngh pr create --fill\necho \"oops", true},
		{"single-quote-open-after-gated", "x='a\\'\ngh pr create --fill\ny='oops", true},
		{"dollar-bracket-shift-midword", "x=$[1<<2]\ngh pr create --fill", true},
		{"same-unit-unbalanced-double", "gh pr create --title \"My PR --body x", false},
		{"same-unit-unbalanced-single", "gh pr create --fill '", false},
		{"earlier-line-unbalanced-quote", "echo start\ngh pr create --title 'unterminated", false},
		{"trailing-backslash-gated", "gh pr create --fill \\", true},
		{"unbalanced-quote-after-gated", "gh pr create --fill\necho 'oops", true},
	}
	if len(cases) != 63 {
		t.Fatalf("the Python matrix has 63 rows, this table has %d", len(cases))
	}
	e := tcgPortNewEnv(t)
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			r := e.run(t, e.shellEvent(tc.command))
			if tc.detected {
				tcgPortWantGraded(t, tc.command, r, "pr-review")
				return
			}
			tcgPortWantUngraded(t, tc.command, r)
		})
	}
}

// tcgPortTrackerNone plants the human-authored exemption file and returns its path.
func tcgPortTrackerNone(t *testing.T, e *tcgPortEnv) string {
	t.Helper()
	WriteFile(t, filepath.Join(e.repo, "openspec", "changes", "demo-change", "proposal.md"),
		"## Tracker\n\n- **card_id**: `6aa703fdcf61a90ec702d58b`\n")
	none := filepath.Join(e.repo, "openspec", "changes", "demo-change", "tracker.none")
	WriteFile(t, none, "\nno tracker card for this spike\n")
	return none
}

// tcgPortLedgerFiles snapshots every file under the ledger directory by path.
func tcgPortLedgerFiles(t *testing.T, e *tcgPortEnv) map[string]string {
	t.Helper()
	files := map[string]string{}
	root := filepath.Join(e.common, "ai-specs")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, readErr := os.ReadFile(path)
		files[path] = string(data)
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func tcgPortSameFiles(t *testing.T, label string, before, after map[string]string) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatalf("%s: ledger files %d -> %d", label, len(before), len(after))
	}
	for path, content := range before {
		if got, ok := after[path]; !ok || got != content {
			t.Fatalf("%s: %s changed (present=%v)", label, path, ok)
		}
	}
}

// test_tracker_none_never_becomes_a_host_owned_write, and
// test_tracker_none_never_reaches_the_write_surface (the Python stub's failing
// write surface is the same claim: the host issues no exemption write).
func TestTrackerCardGatePortTrackerNoneNeverBecomesAHostWrite(t *testing.T) {
	e := tcgPortNewEnv(t)
	none := tcgPortTrackerNone(t, e)
	before := tcgPortLedgerFiles(t, e)
	tcgPortWantWorkStartOnce(t, "tracker.none present", e, filepath.Join(e.repo, "lib", "foo.py"))
	tcgPortSameFiles(t, "tracker.none present", before, tcgPortLedgerFiles(t, e))
	if got, err := os.ReadFile(none); err != nil || string(got) != "\nno tracker card for this spike\n" {
		t.Fatalf("the host touched the human-authored tracker.none: %q, %v", got, err)
	}
}

// test_tracker_none_cannot_unlock_a_checkpoint_and_block_is_advisory
func TestTrackerCardGatePortTrackerNoneCannotUnlockACheckpoint(t *testing.T) {
	e := tcgPortNewEnv(t)
	tcgPortTrackerNone(t, e)
	before := tcgPortLedgerFiles(t, e)
	tcgPortWantWorkStartOnce(t, "tracker.none", e, filepath.Join(e.repo, "lib", "foo.py"))
	r := e.run(t, e.shellEvent("gh pr create --fill"))
	tcgPortWantGraded(t, "pr-review", r, "pr-review")
	if !strings.Contains(strings.ToLower(r.Stderr), "advisory") {
		t.Fatalf("the block is not reported as advisory: %q", r.Stderr)
	}
	tcgPortSameFiles(t, "tracker.none block", before, tcgPortLedgerFiles(t, e))
}
