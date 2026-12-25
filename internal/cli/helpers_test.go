package cli

// Repository fixtures shared by the CLI tests.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-specs.dev/ai-specs/internal/planledger"
	"ai-specs.dev/worktree-gate/ledger"
)

// flowRun executes the built CLI in dir and returns stdout, stderr and the exit
// code, with the data home pinned away from the developer's real one.
func flowRun(t *testing.T, bin, dir string, stdin string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "AI_SPECS_HOME="+t.TempDir())
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatalf("run %v: %v", args, err)
	}
	return stdout.String(), stderr.String(), code
}

func flowGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// flowRepo is a committed repository on branch feat/thing with an uncommitted
// manifest.
func flowRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	flowGit(t, repo, "init", "-b", "main")
	flowGit(t, repo, "config", "user.email", "flow@example.invalid")
	flowGit(t, repo, "config", "user.name", "flow")
	flowGit(t, repo, "commit", "--allow-empty", "-m", "base")
	flowWrite(t, repo, "ai-specs/ai-specs.toml", "[project]\nname = \"flow\"\n")
	flowGit(t, repo, "checkout", "-b", "feat/thing")
	return repo
}

func flowWrite(t *testing.T, root, path, content string) {
	t.Helper()
	changesWrite(t, filepath.Join(root, filepath.FromSlash(path)), content)
}

func flowEvent(repo, target string) string {
	return `{"tool_name":"Write","cwd":"` + repo + `","tool_input":{"file_path":"` + target + `"}}`
}

// workstreamRepo is a repository on feat/thing with one committed baseline, so the
// diff against main is a fact the verbs read.
func workstreamRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	workstreamGit(t, root, "init", "-q", "-b", "main")
	workstreamGit(t, root, "config", "user.email", "workstream@example.invalid")
	workstreamGit(t, root, "config", "user.name", "workstream")
	changesWrite(t, filepath.Join(root, "README.md"), "# base\n")
	workstreamGit(t, root, "add", "-A")
	workstreamGit(t, root, "commit", "-q", "-m", "base")
	workstreamGit(t, root, "checkout", "-q", "-b", "feat/thing")
	return root
}

func workstreamGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v (%s)", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func workstreamCommit(t *testing.T, root, rel, message string) {
	t.Helper()
	changesWrite(t, filepath.Join(root, filepath.FromSlash(rel)), "package src\n")
	workstreamGit(t, root, "add", "-A")
	workstreamGit(t, root, "commit", "-q", "-m", message)
}

// recordWorkstream writes what the retired `changes workstream` verb recorded: a
// declaration (ledger.PlanKindWorkstream) or its end. Projects still carry them.
func recordWorkstream(t *testing.T, root, kind, reason string) {
	t.Helper()
	ident := ledger.PlanIdentityAt(root, nil)
	loc := ledger.LedgerAt(ident.CommonDir).WithPlanSource(planledger.File(root), ident)
	if _, err := ledger.RecordPlanDecision(loc, ident, ledger.PlanDecision{
		At: time.Now().UTC().Format(time.RFC3339), Kind: kind, Reason: reason,
	}); err != nil {
		t.Fatal(err)
	}
}
