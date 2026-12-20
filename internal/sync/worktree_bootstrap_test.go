package sync

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/credentials"
)

func wtGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestDetectWorktreeLinkedNestedExternalAndSymlinkedRoot(t *testing.T) {
	// Non-git dir returns false.
	if _, ok := DetectWorktree(t.TempDir()); ok {
		t.Fatal("non-git dir must return ok=false")
	}

	realBase := evalSymlinksOrClean(t.TempDir())
	primary := filepath.Join(realBase, "repo")
	if err := os.MkdirAll(primary, 0o755); err != nil {
		t.Fatal(err)
	}
	wtGit(t, primary, "init", "-b", "development")
	spineWrite(t, filepath.Join(primary, "README.md"), "hello\n", 0o644)
	wtGit(t, primary, "add", "README.md")
	wtGit(t, primary, "commit", "-m", "init")

	// Primary checkout is not linked.
	info, ok := DetectWorktree(primary)
	if !ok || info.IsLinked || info.IsNested || info.PrimaryRoot != "" {
		t.Fatalf("primary checkout = %+v ok=%v, want unlinked", info, ok)
	}

	// Nested linked worktree.
	nested := filepath.Join(primary, ".worktrees", "feat-nested")
	wtGit(t, primary, "worktree", "add", nested, "-b", "feat/nested", "development")
	nInfo, ok := DetectWorktree(nested)
	if !ok || !nInfo.IsLinked || !nInfo.IsNested || nInfo.PrimaryRoot != primary {
		t.Fatalf("nested = %+v ok=%v, want linked+nested with primary=%s", nInfo, ok, primary)
	}

	// External linked worktree.
	external := filepath.Join(realBase, "external-wt")
	wtGit(t, primary, "worktree", "add", external, "-b", "feat/external", "development")
	eInfo, ok := DetectWorktree(external)
	if !ok || !eInfo.IsLinked || eInfo.IsNested || eInfo.PrimaryRoot != primary {
		t.Fatalf("external = %+v ok=%v, want linked+external with primary=%s", eInfo, ok, primary)
	}

	// macOS-style symlinked root (linkRoot -> realRoot).
	linkBase := filepath.Join(t.TempDir(), "link-base")
	if err := os.Symlink(realBase, linkBase); err != nil {
		t.Fatal(err)
	}
	linkNested := filepath.Join(linkBase, "repo", ".worktrees", "feat-nested")
	lnInfo, ok := DetectWorktree(linkNested)
	if !ok || !lnInfo.IsLinked || !lnInfo.IsNested || lnInfo.PrimaryRoot != primary {
		t.Fatalf("symlinked nested = %+v ok=%v, want linked+nested with primary=%s", lnInfo, ok, primary)
	}
	linkPrimary := filepath.Join(linkBase, "repo")
	lpInfo, ok := DetectWorktree(linkPrimary)
	if !ok || lpInfo.IsLinked {
		t.Fatalf("symlinked primary = %+v ok=%v, want unlinked", lpInfo, ok)
	}
}

func TestParseInheritEnv(t *testing.T) {
	valid := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"   ", nil},
		{"none", nil},
		{"NONE", nil},
		{"ai-specs.env", []string{"ai-specs.env"}},
		{".env", []string{".env"}},
		{"ai-specs.env .env", []string{"ai-specs.env", ".env"}},
		{"ai-specs.env, .env", []string{"ai-specs.env", ".env"}},
		{".env,ai-specs.env", []string{".env", "ai-specs.env"}},
		{"ai-specs.env, ai-specs.env .env", []string{"ai-specs.env", ".env"}},
	}
	for _, tc := range valid {
		got, err := ParseInheritEnv(tc.in)
		if err != nil {
			t.Errorf("ParseInheritEnv(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ParseInheritEnv(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}

	invalid := []string{
		"../secret",
		"../ai-specs.env",
		"/etc/passwd",
		"/tmp/.env",
		"foo.txt",
		"ai-specs.env foo.txt",
		"none ai-specs.env",
		"none, .env",
		"./.env",
		"ai-specs.env.example",
	}
	for _, in := range invalid {
		if got, err := ParseInheritEnv(in); err == nil {
			t.Errorf("ParseInheritEnv(%q) = %v, want error", in, got)
		}
	}
}

func TestParseFlagsWorktreeBootstrapAndRoot(t *testing.T) {
	var out, errOut bytes.Buffer
	opts, code, done := parseFlags([]string{"--worktree-bootstrap", "--root", "/some/dir"}, &out, &errOut)
	if done || code != 0 {
		t.Fatalf("done=%v code=%d err=%s", done, code, errOut.String())
	}
	if !opts.worktreeBootstrap || opts.target != "/some/dir" {
		t.Fatalf("opts = %+v", opts)
	}

	out.Reset()
	errOut.Reset()
	opts, code, done = parseFlags([]string{"--worktree-bootstrap", "--root=/other/dir"}, &out, &errOut)
	if done || code != 0 || !opts.worktreeBootstrap || opts.target != "/other/dir" {
		t.Fatalf("opts = %+v done=%v code=%d", opts, done, code)
	}

	out.Reset()
	errOut.Reset()
	_, code, done = parseFlags([]string{"--root"}, &out, &errOut)
	if !done || code != 2 {
		t.Fatalf("missing --root arg: done=%v code=%d, want true/2", done, code)
	}

	out.Reset()
	errOut.Reset()
	_, code, done = parseFlags([]string{"--help"}, &out, &errOut)
	if !done || code != 0 || !strings.Contains(out.String(), "--worktree-bootstrap") {
		t.Fatalf("--help must advertise --worktree-bootstrap: done=%v code=%d out=%q", done, code, out.String())
	}
}

func TestWorktreePostCheckoutHookBootstrapsInitialCheckout(t *testing.T) {
	const zeroSHA = "0000000000000000000000000000000000000000"

	// 1. Hook invokes sync --worktree-bootstrap --root "$PWD" when $1 is zero SHA.
	repo, hook := hookRepoAt(t, "post-checkout", worktreePostCheckoutHook())
	cliHome := t.TempDir()
	logFile := filepath.Join(cliHome, "calls.log")
	script := "#!/bin/sh\n" +
		"echo \"$*\" >> " + shellQuote(logFile) + "\n" +
		"if [ \"$1\" = \"sync\" ] && [ \"$2\" = \"--help\" ]; then echo \"--worktree-bootstrap\"; exit 0; fi\n" +
		"exit 0\n"
	spineWrite(t, filepath.Join(cliHome, "dist", "ai-specs"), script, 0o755)

	_, stderr := runCleanupHookArgs(t, repo, hook, cliHome, zeroSHA, "abc123", "1")
	if stderr != "" {
		t.Fatalf("unexpected stderr: %s", stderr)
	}
	calls := readFileString(t, logFile)
	resolvedRepo := evalSymlinksOrClean(repo)
	if !strings.Contains(calls, "sync --worktree-bootstrap --root "+resolvedRepo) {
		t.Fatalf("calls = %q, want sync --worktree-bootstrap --root %s", calls, resolvedRepo)
	}
	if strings.Contains(calls, "worktree-cleanup") {
		t.Fatalf("initial checkout must not run worktree-cleanup: %q", calls)
	}

	// 2. Fail-open when bootstrap command fails.
	logFile2 := filepath.Join(cliHome, "calls2.log")
	scriptFail := "#!/bin/sh\n" +
		"echo \"$*\" >> " + shellQuote(logFile2) + "\n" +
		"if [ \"$1\" = \"sync\" ] && [ \"$2\" = \"--help\" ]; then echo \"--worktree-bootstrap\"; exit 0; fi\n" +
		"if [ \"$1\" = \"sync\" ] && [ \"$2\" = \"--worktree-bootstrap\" ]; then exit 1; fi\n" +
		"exit 0\n"
	spineWrite(t, filepath.Join(cliHome, "dist", "ai-specs"), scriptFail, 0o755)

	_, stderr = runCleanupHookArgs(t, repo, hook, cliHome, zeroSHA, "abc123", "1")
	if !strings.Contains(stderr, "worktree-bootstrap failed") {
		t.Fatalf("expected concise fail-open stderr line, got %q", stderr)
	}

	// 3. Older CLI without --worktree-bootstrap in sync --help is a silent no-op.
	logFile3 := filepath.Join(cliHome, "calls3.log")
	scriptOld := "#!/bin/sh\n" +
		"echo \"$*\" >> " + shellQuote(logFile3) + "\n" +
		"if [ \"$1\" = \"sync\" ] && [ \"$2\" = \"--help\" ]; then echo \"Usage: ai-specs sync [path]\"; exit 0; fi\n" +
		"exit 0\n"
	spineWrite(t, filepath.Join(cliHome, "dist", "ai-specs"), scriptOld, 0o755)

	_, stderr = runCleanupHookArgs(t, repo, hook, cliHome, zeroSHA, "abc123", "1")
	if stderr != "" {
		t.Fatalf("old CLI must stay silent, got %q", stderr)
	}
	if calls3 := readFileString(t, logFile3); strings.Contains(calls3, "--worktree-bootstrap") {
		t.Fatalf("old CLI must not be called with --worktree-bootstrap: %q", calls3)
	}
}

func TestLoadHarnessEnvLinkedWorktreeInheritanceAndOverride(t *testing.T) {
	t.Setenv("AI_SPECS_HOME", t.TempDir())
	store := credentials.Store{Dir: credentials.DefaultDir()}
	if err := store.Set("CRED_ONLY", "from-cred"); err != nil {
		t.Fatal(err)
	}
	if err := store.Set("OVERRIDE_ALL", "from-cred"); err != nil {
		t.Fatal(err)
	}

	base := evalSymlinksOrClean(t.TempDir())
	primary := filepath.Join(base, "repo")
	if err := os.MkdirAll(primary, 0o755); err != nil {
		t.Fatal(err)
	}
	wtGit(t, primary, "init", "-b", "development")
	spineWrite(t, filepath.Join(primary, "README.md"), "hi\n", 0o644)
	wtGit(t, primary, "add", "README.md")
	wtGit(t, primary, "commit", "-m", "init")
	spineWrite(t, HarnessEnvPath(primary), "PRIMARY_ONLY=from-primary\nSHARED=from-primary\nBLANK_TEST=from-primary\nOVERRIDE_ALL=from-primary\n", 0o600)

	nested := filepath.Join(primary, ".worktrees", "wt1")
	wtGit(t, primary, "worktree", "add", nested, "-b", "feat/wt1", "development")

	// Inherits from primary when local ai-specs.env is absent.
	env := LoadHarnessEnv(nested)
	if env["PRIMARY_ONLY"] != "from-primary" || env["SHARED"] != "from-primary" {
		t.Fatalf("inherited env = %+v", env)
	}
	if got := GatewayEnvValue(nested, "CRED_ONLY"); got != "from-cred" {
		t.Fatalf("CRED_ONLY = %q, want from-cred", got)
	}
	if got := GatewayEnvValue(nested, "PRIMARY_ONLY"); got != "from-primary" {
		t.Fatalf("PRIMARY_ONLY = %q, want from-primary", got)
	}

	// Local worktree ai-specs.env overrides primary, blank does not erase primary.
	spineWrite(t, HarnessEnvPath(nested), "SHARED=from-worktree\nBLANK_TEST=\nOVERRIDE_ALL=from-worktree\n", 0o600)
	env = LoadHarnessEnv(nested)
	if env["PRIMARY_ONLY"] != "from-primary" || env["SHARED"] != "from-worktree" || env["BLANK_TEST"] != "from-primary" {
		t.Fatalf("overlaid env = %+v", env)
	}
	if got := GatewayEnvValue(nested, "OVERRIDE_ALL"); got != "from-worktree" {
		t.Fatalf("OVERRIDE_ALL = %q, want from-worktree", got)
	}

	// Process env beats everything.
	t.Setenv("OVERRIDE_ALL", "from-process")
	if got := GatewayEnvValue(nested, "OVERRIDE_ALL"); got != "from-process" {
		t.Fatalf("OVERRIDE_ALL with process env = %q, want from-process", got)
	}
}
