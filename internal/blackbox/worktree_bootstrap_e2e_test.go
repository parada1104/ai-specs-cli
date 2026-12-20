package blackbox

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func wbGit(t *testing.T, dir string, args ...string) string {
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

func wbCLI(t *testing.T, home, dir string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "AI_SPECS_HOME="+home, "PATH="+filepath.Join(home, "bin")+":"+os.Getenv("PATH"))
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %v: %v", args, err)
		}
	}
	return code, out.String(), errOut.String()
}

func setupWBHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"catalog", "templates", "bundled-skills", "bundled-commands", "VERSION"} {
		if err := os.Symlink(filepath.Join(repoRoot, name), filepath.Join(home, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(home, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(binary, filepath.Join(home, "dist", "ai-specs")); err != nil {
		t.Fatal(err)
	}
	// Stub direnv on PATH so doctor reports 0 false WARN in minimal containers.
	binDir := filepath.Join(home, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "direnv"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return home
}

func setupWBRepo(t *testing.T, home, extraWFConfig, extraGitignore string) string {
	t.Helper()
	base := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(base); err == nil {
		base = resolved
	}
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	wbGit(t, repo, "init", "-b", "development")

	manifest := `[project]
name = "wb-demo"

[agents]
enabled = ["claude", "antigravity"]

[mcp.demo]
command = "echo"
args = ["ok"]

[recipes.worktree-flow]
enabled = true

[recipes.worktree-flow.config]
worktrees_dir = ".worktrees"
integration_branch = "development"
gate_mode = "ask"
` + extraWFConfig + "\n"
	if err := os.WriteFile(filepath.Join(repo, "ai-specs", "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	gitignore := `.claude/
.cursor/
.opencode/
opencode.json
.pi/
.omp/
.codex/
.gemini/
.agents/plugins/ai-specs/
.github/copilot-instructions.md
CLAUDE.md
GEMINI.md
.mcp.json
.worktrees/
` + extraGitignore
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(gitignore), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("# wb-demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "ai-specs.env"), []byte("DEMO_SECRET=from-primary\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".env"), []byte("APP_ENV=from-primary\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// First sync installs post-checkout hook, snapshot, and managed files.
	if code, out, errOut := wbCLI(t, home, repo, "sync"); code != 0 {
		t.Fatalf("initial sync failed (rc=%d):\nstdout:%s\nstderr:%s", code, out, errOut)
	}
	wbGit(t, repo, "add", ".")
	wbGit(t, repo, "commit", "-m", "initial")
	return repo
}

func wbRunGitWorktreeAdd(t *testing.T, home, repo, dest, branch string) {
	t.Helper()
	cmd := exec.Command("git", "-C", repo, "worktree", "add", dest, "-b", branch, "development")
	cmd.Env = append(os.Environ(),
		"AI_SPECS_HOME="+home,
		"PATH="+filepath.Join(home, "bin")+":"+os.Getenv("PATH"),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git worktree add %s failed: %v\n%s", dest, err, out)
	}
}

func assertZeroDirty(t *testing.T, dir string) {
	t.Helper()
	status := wbGit(t, dir, "status", "--porcelain")
	if status != "" {
		t.Fatalf("expected clean git status in %s, got:\n%s", dir, status)
	}
}

func TestWorktreeBootstrapNestedAndExternalE2E(t *testing.T) {
	home := setupWBHome(t)
	repo := setupWBRepo(t, home, `inherit_env = "ai-specs.env .env"`, ".env\n.envrc\nai-specs.env\n")

	// 1. Nested worktree (.worktrees/nested-wt)
	nested := filepath.Join(repo, ".worktrees", "nested-wt")
	wbRunGitWorktreeAdd(t, home, repo, nested, "feat/nested-wt")

	for _, rel := range []string{
		".agents/plugins/ai-specs/plugin.json",
		".agents/plugins/ai-specs/skills",
		".claude/commands",
		".claude/skills",
		".mcp.json",
		"CLAUDE.md",
	} {
		if _, err := os.Lstat(filepath.Join(nested, rel)); err != nil {
			t.Errorf("nested worktree missing bootstrapped %s: %v", rel, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(nested, ".envrc")); !os.IsNotExist(err) {
		t.Errorf("nested worktree MUST NOT create .envrc, stat err=%v", err)
	}
	assertZeroDirty(t, nested)

	// 2. External linked worktree (sibling dir outside primary repo)
	extParent := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(extParent); err == nil {
		extParent = resolved
	}
	external := filepath.Join(extParent, "ext-wt")
	wbRunGitWorktreeAdd(t, home, repo, external, "feat/ext-wt")

	for _, rel := range []string{
		".agents/plugins/ai-specs/plugin.json",
		".claude/commands",
		".mcp.json",
		".envrc",
	} {
		if _, err := os.Lstat(filepath.Join(external, rel)); err != nil {
			t.Errorf("external worktree missing bootstrapped %s: %v", rel, err)
		}
	}
	for _, envFile := range []string{"ai-specs.env", ".env"} {
		dst := filepath.Join(external, envFile)
		target, err := os.Readlink(dst)
		if err != nil {
			t.Fatalf("expected %s to be a symlink in external worktree: %v", envFile, err)
		}
		want := filepath.Join(repo, envFile)
		if target != want {
			t.Errorf("symlink %s -> %s, want %s", envFile, target, want)
		}
	}
	assertZeroDirty(t, external)

	// Doctor passes cleanly on both nested and external worktrees.
	for name, dir := range map[string]string{"nested": nested, "external": external} {
		code, out, errOut := wbCLI(t, home, dir, "doctor")
		if code != 0 {
			t.Fatalf("doctor %s failed (rc=%d):\nstdout:%s\nstderr:%s", name, code, out, errOut)
		}
		if strings.Contains(out, "[ERROR]") {
			t.Fatalf("doctor %s reported ERROR:\n%s", name, out)
		}
	}

	// Local regular file in external worktree is never overwritten on re-bootstrap.
	if err := os.Remove(filepath.Join(external, "ai-specs.env")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(external, "ai-specs.env"), []byte("DEMO_SECRET=local-override\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := wbCLI(t, home, external, "sync", "--worktree-bootstrap", "--root", external); code != 0 {
		t.Fatalf("re-bootstrap failed (rc=%d): %s %s", code, out, errOut)
	}
	fi, err := os.Lstat(filepath.Join(external, "ai-specs.env"))
	if err != nil || !fi.Mode().IsRegular() {
		t.Fatalf("local regular ai-specs.env was replaced: fi=%v err=%v", fi, err)
	}
	assertZeroDirty(t, external)
}

func TestWorktreeBootstrapDefaultInheritEnvSkipsDotenv(t *testing.T) {
	home := setupWBHome(t)
	repo := setupWBRepo(t, home, "", ".env\n.envrc\nai-specs.env\n")

	external := filepath.Join(t.TempDir(), "ext-default")
	wbRunGitWorktreeAdd(t, home, repo, external, "feat/ext-default")

	if _, err := os.Readlink(filepath.Join(external, "ai-specs.env")); err != nil {
		t.Fatalf("default inherit_env must symlink ai-specs.env: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(external, ".env")); !os.IsNotExist(err) {
		t.Fatalf("default inherit_env must NOT symlink .env, err=%v", err)
	}
	assertZeroDirty(t, external)
}

func TestWorktreeBootstrapSyncOnCreateFalseSkips(t *testing.T) {
	home := setupWBHome(t)
	repo := setupWBRepo(t, home, "sync_on_create = false", ".env\n.envrc\nai-specs.env\n")

	nested := filepath.Join(repo, ".worktrees", "skipped-wt")
	wbRunGitWorktreeAdd(t, home, repo, nested, "feat/skipped-wt")

	if _, err := os.Lstat(filepath.Join(nested, ".agents", "plugins", "ai-specs")); !os.IsNotExist(err) {
		t.Fatalf("sync_on_create=false must skip bootstrap, got err=%v", err)
	}
	if _, err := os.Lstat(filepath.Join(nested, ".claude", "commands")); !os.IsNotExist(err) {
		t.Fatalf("sync_on_create=false must skip .claude/commands, got err=%v", err)
	}
	assertZeroDirty(t, nested)
}

func TestWorktreeBootstrapFailOpenNonIgnoredAndInvalidConfig(t *testing.T) {
	home := setupWBHome(t)
	// Initial sync auto-appends templates/gitignore-root.tmpl; rewrite .gitignore
	// afterwards without ai-specs.env / .env / .envrc to verify bootstrap skips
	// creating non-ignored files and keeps git status clean.
	repo := setupWBRepo(t, home, "", "")
	minimalGI := `.claude/
.cursor/
.opencode/
opencode.json
.pi/
.omp/
.codex/
.gemini/
.agents/plugins/ai-specs/
.github/copilot-instructions.md
CLAUDE.md
GEMINI.md
.mcp.json
.worktrees/
`
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(minimalGI), 0o644); err != nil {
		t.Fatal(err)
	}
	wbGit(t, repo, "add", ".gitignore")
	wbGit(t, repo, "commit", "-m", "remove env entries from gitignore")

	external := filepath.Join(t.TempDir(), "ext-unignored")
	wbRunGitWorktreeAdd(t, home, repo, external, "feat/ext-unignored")

	if _, err := os.Lstat(filepath.Join(external, "ai-specs.env")); !os.IsNotExist(err) {
		t.Fatalf("non-ignored ai-specs.env must NOT be symlinked, err=%v", err)
	}
	if _, err := os.Lstat(filepath.Join(external, ".envrc")); !os.IsNotExist(err) {
		t.Fatalf("non-ignored .envrc must NOT be created, err=%v", err)
	}
	assertZeroDirty(t, external)

	// Invalid inherit_env values are rejected cleanly by sync.
	badManifest := filepath.Join(repo, "ai-specs", "ai-specs.toml")
	orig, err := os.ReadFile(badManifest)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"../secret", "foo.txt"} {
		updated := strings.Replace(string(orig), `gate_mode = "ask"`, "gate_mode = \"ask\"\ninherit_env = \""+bad+"\"", 1)
		if err := os.WriteFile(badManifest, []byte(updated), 0o644); err != nil {
			t.Fatal(err)
		}
		code, _, errOut := wbCLI(t, home, repo, "sync")
		if code == 0 || !strings.Contains(errOut, "inherit_env") {
			t.Fatalf("inherit_env=%q: rc=%d stderr=%q, want non-zero rejecting inherit_env", bad, code, errOut)
		}
	}
	if err := os.WriteFile(badManifest, orig, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWorktreeBootstrapNoOpWhenManifestMissing(t *testing.T) {
	home := setupWBHome(t)
	base := t.TempDir()
	repo := filepath.Join(base, "plain-repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	wbGit(t, repo, "init", "-b", "development")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wbGit(t, repo, "add", "README.md")
	wbGit(t, repo, "commit", "-m", "init")
	wt := filepath.Join(base, "plain-wt")
	wbGit(t, repo, "worktree", "add", wt, "-b", "feat/plain", "development")

	code, _, errOut := wbCLI(t, home, wt, "sync", "--worktree-bootstrap", "--root", wt)
	if code != 0 {
		t.Fatalf("expected exit 0 no-op without manifest, got rc=%d stderr=%s", code, errOut)
	}
	assertZeroDirty(t, wt)
}

func TestWorktreeBootstrapSymlinkedRoot(t *testing.T) {
	home := setupWBHome(t)
	repo := setupWBRepo(t, home, "", ".env\n.envrc\nai-specs.env\n")

	nested := filepath.Join(repo, ".worktrees", "sym-wt")
	wbRunGitWorktreeAdd(t, home, repo, nested, "feat/sym-wt")

	linkDir := filepath.Join(t.TempDir(), "sym-link")
	if err := os.Symlink(nested, linkDir); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := wbCLI(t, home, linkDir, "sync", "--worktree-bootstrap", "--root", linkDir)
	if code != 0 {
		t.Fatalf("symlinked root bootstrap failed: rc=%d stderr=%s", code, errOut)
	}
	assertZeroDirty(t, nested)
}

func TestWorktreeBootstrapManagedGatewayNoRawServerLeak(t *testing.T) {
	runCase := func(t *testing.T, authLine string, expectAntigravityFile bool) {
		t.Helper()
		home := setupWBHome(t)
		repo := setupWBRepo(t, home, "", ".env\n.envrc\nai-specs.env\n")

		// Switch manifest to managed mcp-gateway + local_api + vault-canonical-store
		// after initial sync (so no HTTP gateway is required during setup).
		manifestPath := filepath.Join(repo, "ai-specs", "ai-specs.toml")
		manifest := `[project]
name = "wb-demo"

[agents]
enabled = ["claude", "antigravity"]

[mcp.local_api]
command = "echo"
args = ["local"]

[recipes.worktree-flow]
enabled = true

[recipes.worktree-flow.config]
worktrees_dir = ".worktrees"
integration_branch = "development"
gate_mode = "ask"

[recipes.vault-canonical-store]
enabled = true

[recipes.mcp-gateway]
enabled = true

[recipes.mcp-gateway.config]
mode = "managed"
provider = "metamcp"
url = "http://localhost:12010"
` + authLine + "\n"
		if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		wbGit(t, repo, "add", "ai-specs/ai-specs.toml")
		wbGit(t, repo, "commit", "-m", "enable managed mcp-gateway")

		nested := filepath.Join(repo, ".worktrees", "gw-wt")
		wbRunGitWorktreeAdd(t, home, repo, nested, "feat/gw-wt")

		// .mcp.json must emit gateway and never leak raw servers.
		data, err := os.ReadFile(filepath.Join(nested, ".mcp.json"))
		if err != nil {
			t.Fatalf("missing .mcp.json: %v", err)
		}
		text := string(data)
		if !strings.Contains(text, `"gateway"`) {
			t.Errorf(".mcp.json missing gateway entry:\n%s", text)
		}
		if !strings.Contains(text, "http://localhost:12010/metamcp/wb-demo/mcp") {
			t.Errorf(".mcp.json missing managed gateway endpoint URL:\n%s", text)
		}
		for _, leaked := range []string{`"local_api"`, `"vault-canonical"`} {
			if strings.Contains(text, leaked) {
				t.Errorf(".mcp.json leaked raw server %s:\n%s", leaked, text)
			}
		}

		// Antigravity mcp_config.json skips servers with ${ENV} headers, so it is
		// written when auth_env is unset; either way, raw servers must never leak.
		agPath := filepath.Join(nested, ".agents", "plugins", "ai-specs", "mcp_config.json")
		agData, agErr := os.ReadFile(agPath)
		if expectAntigravityFile {
			if agErr != nil {
				t.Fatalf("missing %s: %v", agPath, agErr)
			}
			agText := string(agData)
			if !strings.Contains(agText, `"gateway"`) {
				t.Errorf("mcp_config.json missing gateway entry:\n%s", agText)
			}
			if !strings.Contains(agText, "http://localhost:12010/metamcp/wb-demo/mcp") {
				t.Errorf("mcp_config.json missing managed gateway endpoint URL:\n%s", agText)
			}
			for _, leaked := range []string{`"local_api"`, `"vault-canonical"`} {
				if strings.Contains(agText, leaked) {
					t.Errorf("mcp_config.json leaked raw server %s:\n%s", leaked, agText)
				}
			}
		} else if agErr == nil {
			agText := string(agData)
			for _, leaked := range []string{`"local_api"`, `"vault-canonical"`} {
				if strings.Contains(agText, leaked) {
					t.Errorf("mcp_config.json leaked raw server %s:\n%s", leaked, agText)
				}
			}
		}
		assertZeroDirty(t, nested)
	}

	t.Run("no-auth-env", func(t *testing.T) {
		runCase(t, "", true)
	})
	t.Run("with-auth-env", func(t *testing.T) {
		runCase(t, `auth_env = "METAMCP_API_KEY"`, false)
	})
}

func TestWorktreeBootstrapNestedEnvrcZeroDirty(t *testing.T) {
	minimalGI := `.claude/
.cursor/
.opencode/
opencode.json
.pi/
.omp/
.codex/
.gemini/
.agents/plugins/ai-specs/
.github/copilot-instructions.md
CLAUDE.md
GEMINI.md
.mcp.json
.worktrees/
`

	// Case A: tracked .env without .envrc in .gitignore must NOT create .envrc.
	t.Run("tracked-dotenv-no-envrc", func(t *testing.T) {
		home := setupWBHome(t)
		repo := setupWBRepo(t, home, "", "")
		if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(minimalGI), 0o644); err != nil {
			t.Fatal(err)
		}
		wbGit(t, repo, "add", ".gitignore")
		wbGit(t, repo, "add", "-f", ".env")
		wbGit(t, repo, "commit", "-m", "track dotenv without ignoring envrc")

		nested := filepath.Join(repo, ".worktrees", "nested-a")
		wbRunGitWorktreeAdd(t, home, repo, nested, "feat/nested-a")

		if _, err := os.Lstat(filepath.Join(nested, ".envrc")); !os.IsNotExist(err) {
			t.Fatalf("nested worktree must not create non-ignored .envrc, err=%v", err)
		}
		assertZeroDirty(t, nested)
	})

	// Case B: tracked .envrc without managed block must NOT be modified.
	t.Run("tracked-envrc-unmanaged", func(t *testing.T) {
		home := setupWBHome(t)
		repo := setupWBRepo(t, home, "", "")
		if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(minimalGI), 0o644); err != nil {
			t.Fatal(err)
		}
		const customEnvrc = "# project-owned envrc\nexport CUSTOM_FLAG=1\n"
		if err := os.WriteFile(filepath.Join(repo, ".envrc"), []byte(customEnvrc), 0o644); err != nil {
			t.Fatal(err)
		}
		wbGit(t, repo, "add", ".gitignore")
		wbGit(t, repo, "add", "-f", ".envrc")
		wbGit(t, repo, "commit", "-m", "track custom envrc")

		nested := filepath.Join(repo, ".worktrees", "nested-b")
		wbRunGitWorktreeAdd(t, home, repo, nested, "feat/nested-b")

		got, err := os.ReadFile(filepath.Join(nested, ".envrc"))
		if err != nil {
			t.Fatalf("read nested .envrc: %v", err)
		}
		if string(got) != customEnvrc {
			t.Fatalf("tracked .envrc was modified:\ngot:  %q\nwant: %q", string(got), customEnvrc)
		}
		assertZeroDirty(t, nested)
	})
}

func TestWorktreeBootstrapCopiesRootInprojectDepSkills(t *testing.T) {
	home := setupWBHome(t)
	repo := setupWBRepo(t, home, "", ".env\n.envrc\nai-specs.env\n")

	depSkillDir := filepath.Join(repo, "ai-specs", ".deps", "my-root-dep", "skills", "my-root-dep")
	if err := os.MkdirAll(depSkillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	skillBody := "---\nname: my-root-dep\ndescription: root dep skill\n---\n# my-root-dep\n"
	if err := os.WriteFile(filepath.Join(depSkillDir, "SKILL.md"), []byte(skillBody), 0o644); err != nil {
		t.Fatal(err)
	}

	nested := filepath.Join(repo, ".worktrees", "dep-wt")
	wbRunGitWorktreeAdd(t, home, repo, nested, "feat/dep-wt")

	for _, rel := range []string{
		".claude/skills/my-root-dep/SKILL.md",
		".agents/plugins/ai-specs/skills/my-root-dep/SKILL.md",
	} {
		data, err := os.ReadFile(filepath.Join(nested, rel))
		if err != nil {
			t.Fatalf("expected root dep skill at %s: %v", rel, err)
		}
		if !strings.Contains(string(data), "my-root-dep") {
			t.Fatalf("unexpected content at %s: %q", rel, string(data))
		}
	}
	assertZeroDirty(t, nested)
}

func TestWorktreeBootstrapAcceptsUppercaseNoneInheritEnv(t *testing.T) {
	home := setupWBHome(t)
	repo := setupWBRepo(t, home, `inherit_env = "NONE"`, ".env\n.envrc\nai-specs.env\n")

	external := filepath.Join(t.TempDir(), "ext-none")
	wbRunGitWorktreeAdd(t, home, repo, external, "feat/ext-none")

	if _, err := os.Lstat(filepath.Join(external, "ai-specs.env")); !os.IsNotExist(err) {
		t.Fatalf("inherit_env=NONE must not symlink ai-specs.env, err=%v", err)
	}
	assertZeroDirty(t, external)
}
