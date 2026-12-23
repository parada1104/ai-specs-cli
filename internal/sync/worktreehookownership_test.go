package sync

// post-merge gets the post-checkout ownership rule: a hook ai-specs did not write
// is preserved, and every body an earlier version generated is still ours.

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const userPostMergeHook = "#!/bin/sh\n# the project's own hook\nexec ./scripts/after-merge\n"

// legacyOneLineHook is the f3a53084 body.
const legacyOneLineHook = "#!/bin/sh\n" +
	`cli="${AI_SPECS_HOME:-$HOME/.ai-specs}/dist/ai-specs"; [ -x "$cli" ] || cli=ai-specs; ` +
	`command -v "$cli" >/dev/null 2>&1 || exit 0; exec "$cli" worktree-cleanup` + "\n"

// legacyProbingHook is the body of 11915d6f, 25c48380 and v1.0.0.
const legacyProbingHook = `#!/bin/sh
cli="${AI_SPECS_HOME:-$HOME/.ai-specs}/dist/ai-specs"
[ -x "$cli" ] || cli=ai-specs
command -v "$cli" >/dev/null 2>&1 || exit 0
"$cli" worktree-cleanup --help >/dev/null 2>&1 || {
	echo "post-merge: $cli does not serve 'worktree-cleanup'; reinstall a current ai-specs, then run: ai-specs sync" >&2
	exit 0
}
exec "$cli" worktree-cleanup
`

// stampedTemplateHook is what sync wrote before f3a53084: the catalog template
// with its three values filled in.
func stampedTemplateHook(t *testing.T) string {
	t.Helper()
	raw := readFileString(t, filepath.Join("..", "..", "catalog", "recipes", "worktree-flow", "templates", "post-merge.sh"))
	return strings.NewReplacer(
		"__WORKTREE_WORKTREES_DIR__", "trees/here",
		"__WORKTREE_INTEGRATION_BRANCH__", "release/2.x",
		"__WORKTREE_REPO_TOPOLOGY__", "monorepo-apps",
	).Replace(raw)
}

func earlierPostMergeHooks(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"one-line f3a53084":    legacyOneLineHook,
		"probing 11915d6f":     legacyProbingHook,
		"stamped template":     stampedTemplateHook(t),
		"marked but now stale": "#!/bin/sh\n" + worktreeHookMarker + "\n# stale\nexit 0\n",
	}
}

func editedPostMergeHooks(t *testing.T) map[string]string {
	t.Helper()
	stamped := stampedTemplateHook(t)
	return map[string]string{
		"edited one-line":         legacyOneLineHook + "./scripts/after-merge\n",
		"edited probing":          strings.Replace(legacyProbingHook, "|| exit 0", "|| exit 1", 1),
		"edited stamped template": strings.Replace(stamped, "set -uo pipefail", "set -euo pipefail", 1),
		"code after a value":      strings.Replace(stamped, `topology="monorepo-apps"`, `topology="monorepo-apps"; ./mine`, 1),
		"empty":                   "",
		"whitespace only":         " \n\t\n",
		"user":                    userPostMergeHook,
	}
}

func postMergePath(project string) string {
	return filepath.Join(project, ".git", "hooks", "post-merge")
}

func assertOurPostMerge(t *testing.T, path string) {
	t.Helper()
	got := readFileString(t, path)
	if got != string(worktreePostMergeHook()) || !strings.Contains(got, worktreeHookMarker) {
		t.Fatalf("%s is not the current marked hook:\n%s", path, got)
	}
	if info, err := os.Stat(path); err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("%s is not executable: %v %v", path, info, err)
	}
}

func assertUntouched(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if got := readFileString(t, path); got != body {
		t.Fatalf("%s = %q, want it byte-identical to %q", path, got, body)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
		t.Fatalf("%s mode changed, want %v: %v %v", path, mode, info, err)
	}
}

// preservedLine is the one output line about a preserved post-merge.
func preservedLine(t *testing.T, output, shown string) {
	t.Helper()
	want := "preserved " + shown + ": it is not managed by ai-specs; to opt in, add: exec ai-specs worktree-cleanup\n"
	if strings.Count(output, want) != 1 || strings.Count(output, "post-merge") != 1 {
		t.Fatalf("output = %q, want exactly one line %q", output, want)
	}
}

func TestSyncPreservesAUserPostMergeHook(t *testing.T) {
	home, _ := spineEnv(t)
	project := spineProject(t, cliServedManifest)
	spineWrite(t, postMergePath(project), userPostMergeHook, 0o700)
	// Twice: the second run is as safe as the first.
	for range 2 {
		rc, stdout, stderr := runCLIServedSync(t, home, project)
		if rc != 0 {
			t.Fatalf("sync rc=%d\n%s\n%s", rc, stdout, stderr)
		}
		assertUntouched(t, postMergePath(project), userPostMergeHook, 0o700)
		preservedLine(t, stderr, ".git/hooks/post-merge")
	}
}

func TestSyncPreservesAVersionedHuskyPostMerge(t *testing.T) {
	home, _ := spineEnv(t)
	project := spineProject(t, cliServedManifest)
	resolvedConfigGit(t, project, "init", "-q")
	resolvedConfigGit(t, project, "config", "core.hooksPath", ".husky")
	hook := filepath.Join(project, ".husky", "post-merge")
	spineWrite(t, hook, userPostMergeHook, 0o755)

	rc, stdout, stderr := runCLIServedSync(t, home, project)
	if rc != 0 {
		t.Fatalf("sync rc=%d\n%s\n%s", rc, stdout, stderr)
	}
	assertUntouched(t, hook, userPostMergeHook, 0o755)
	preservedLine(t, stderr, ".husky/post-merge")
}

func TestSyncRefreshesEarlierPostMergeHooks(t *testing.T) {
	for name, body := range earlierPostMergeHooks(t) {
		t.Run(name, func(t *testing.T) {
			home, _ := spineEnv(t)
			project := spineProject(t, cliServedManifest)
			spineWrite(t, postMergePath(project), body, 0o755)
			for range 2 {
				rc, stdout, stderr := runCLIServedSync(t, home, project)
				if rc != 0 || strings.Contains(stderr, "post-merge") {
					t.Fatalf("sync rc=%d\n%s\n%s", rc, stdout, stderr)
				}
				assertOurPostMerge(t, postMergePath(project))
			}
		})
	}
}

func TestPostMergeHookThatIsNotOursIsPreserved(t *testing.T) {
	for name, body := range editedPostMergeHooks(t) {
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			resolvedConfigGit(t, repo, "init", "-q")
			spineWrite(t, postMergePath(repo), body, 0o755)
			var out bytes.Buffer
			if err := materializeWorktreePostMergeHook(repo, &out); err != nil {
				t.Fatal(err)
			}
			assertUntouched(t, postMergePath(repo), body, 0o755)
			preservedLine(t, out.String(), ".git/hooks/post-merge")
			if err := retireWorktreeFlowGitHooks(repo, &out); err != nil {
				t.Fatal(err)
			}
			assertUntouched(t, postMergePath(repo), body, 0o755)
		})
	}
}

func TestDisableRemovesEveryPostMergeHookThatIsOurs(t *testing.T) {
	ours := earlierPostMergeHooks(t)
	ours["current"] = string(worktreePostMergeHook())
	for name, body := range ours {
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			resolvedConfigGit(t, repo, "init", "-q")
			spineWrite(t, postMergePath(repo), body, 0o755)
			var out bytes.Buffer
			if err := retireWorktreeFlowGitHooks(repo, &out); err != nil {
				t.Fatal(err)
			}
			assertAbsent(t, postMergePath(repo))
		})
	}
}

func TestSyncFromALinkedWorktreeKeepsTheSharedPostMerge(t *testing.T) {
	home, _ := spineEnv(t)
	project := spineProject(t, cliServedManifest)
	resolvedConfigGit(t, project, "init", "-q")
	resolvedConfigGit(t, project, "add", "-A")
	resolvedConfigGit(t, project, "-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-qm", "init")
	linked := filepath.Join(t.TempDir(), "linked")
	resolvedConfigGit(t, project, "worktree", "add", "-q", linked, "-b", "linked")
	spineWrite(t, postMergePath(project), userPostMergeHook, 0o755)

	rc, stdout, stderr := runCLIServedSync(t, home, linked)
	if rc != 0 {
		t.Fatalf("sync rc=%d\n%s\n%s", rc, stdout, stderr)
	}
	assertUntouched(t, postMergePath(project), userPostMergeHook, 0o755)
	if strings.Count(stderr, "post-merge: it is not managed by ai-specs") != 1 {
		t.Fatalf("sync stderr = %q, want the preserved notice", stderr)
	}

	spineWrite(t, postMergePath(project), legacyProbingHook, 0o755)
	if rc, stdout, stderr := runCLIServedSync(t, home, linked); rc != 0 {
		t.Fatalf("sync rc=%d\n%s\n%s", rc, stdout, stderr)
	}
	assertOurPostMerge(t, postMergePath(project))
}

// A hook that is not a plain readable file is handled like post-checkout: a link
// to the user's script is left alone, a directory or unreadable file
// refuses without writing.
func TestPostMergeHookThatIsNotAPlainFile(t *testing.T) {
	newRepo := func(t *testing.T) (string, string) {
		t.Helper()
		repo := t.TempDir()
		resolvedConfigGit(t, repo, "init", "-q")
		if err := os.MkdirAll(filepath.Join(repo, ".git", "hooks"), 0o755); err != nil {
			t.Fatal(err)
		}
		return repo, filepath.Join(repo, "script")
	}
	link := func(t *testing.T, target, path string) {
		t.Helper()
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
	}
	// Every link is left in place and its target unwritten, whatever it points at.
	for name, body := range map[string]string{
		"symlink to a user script":   userPostMergeHook,
		"symlink to a marked script": "#!/bin/sh\n" + worktreeHookMarker + "\n",
		"symlink to an old hook":     legacyProbingHook,
		"dangling symlink":           "",
	} {
		t.Run(name, func(t *testing.T) {
			repo, script := newRepo(t)
			if body != "" {
				spineWrite(t, script, body, 0o755)
			}
			checkout := filepath.Join(repo, ".git", "hooks", "post-checkout")
			link(t, script, postMergePath(repo))
			link(t, script, checkout)
			var out bytes.Buffer
			if err := materializeWorktreePostMergeHook(repo, &out); err != nil {
				t.Fatal(err)
			}
			if strings.Count(out.String(), "is not managed by ai-specs") != 2 {
				t.Fatalf("output = %q, want both links reported", out.String())
			}
			if err := retireWorktreeFlowGitHooks(repo, &out); err != nil {
				t.Fatal(err)
			}
			for _, hook := range []string{postMergePath(repo), checkout} {
				if got, err := os.Readlink(hook); err != nil || got != script {
					t.Fatalf("link replaced: %q %v", got, err)
				}
			}
			if body == "" {
				assertAbsent(t, script)
				return
			}
			assertUntouched(t, script, body, 0o755)
		})
	}
	t.Run("directory", func(t *testing.T) {
		repo, _ := newRepo(t)
		if err := os.Mkdir(postMergePath(repo), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := materializeWorktreePostMergeHook(repo, io.Discard); err == nil || !strings.Contains(err.Error(), "cannot inspect .git/hooks/post-merge") {
			t.Fatalf("err = %v, want the inspection refusal", err)
		}
	})
	t.Run("unreadable", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores file permissions")
		}
		repo, _ := newRepo(t)
		spineWrite(t, postMergePath(repo), userPostMergeHook, 0o200)
		if err := materializeWorktreePostMergeHook(repo, io.Discard); err == nil || !strings.Contains(err.Error(), "cannot inspect .git/hooks/post-merge") {
			t.Fatalf("err = %v, want the inspection refusal", err)
		}
	})
}
