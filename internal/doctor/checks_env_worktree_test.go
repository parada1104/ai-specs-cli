package doctor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func doctorWTGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
	}
}

func setupDoctorWorktreeFixture(t *testing.T) (primary, home, nested, external string) {
	t.Helper()
	base := t.TempDir()
	primary = filepath.Join(base, "repo")
	home = t.TempDir()
	if err := os.MkdirAll(primary, 0o755); err != nil {
		t.Fatal(err)
	}
	doctorWTGit(t, primary, "init", "-b", "development")
	writeManifest(t, primary, "[recipes.demo]\nenabled = true\n")
	writeFile(t, filepath.Join(primary, ".gitignore"), ".envrc\nai-specs.env\n.env\n.worktrees/\n")
	doctorWTGit(t, primary, "add", ".")
	doctorWTGit(t, primary, "commit", "-m", "init")

	writeCatalogRecipe(t, home, "demo", catalogRecipe("demo",
		"\n[[provides.mcp]]\nid = \"demo-preset\"\nenv = { DEMO_KEY = \"$DEMO_KEY\" }\n"))
	writeFile(t, filepath.Join(primary, ".envrc"), canonicalEnvrc())
	writeOwnerOnlyEnv(t, primary, "DEMO_KEY=primary-val\n")
	origPath := os.Getenv("PATH")
	setDirenvOnPath(t)
	t.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+origPath)

	nested = filepath.Join(primary, ".worktrees", "nested-wt")
	doctorWTGit(t, primary, "worktree", "add", nested, "-b", "feat/nested", "development")

	external = filepath.Join(base, "external-wt")
	doctorWTGit(t, primary, "worktree", "add", external, "-b", "feat/external", "development")
	return primary, home, nested, external
}

func TestCheckHarnessEnvLayoutNestedWorktreeInheritsCleanly(t *testing.T) {
	primary, home, nested, _ := setupDoctorWorktreeFixture(t)
	d := New(nested, home)
	d.checkHarnessEnvLayout()

	for _, c := range d.Checks {
		if c.Severity == ERROR || c.Severity == WARN {
			t.Fatalf("unexpected %s check in nested worktree: %+v", c.Severity, c)
		}
	}
	var sawEnvrc, sawEnv bool
	for _, c := range d.Checks {
		if c.Name == "envrc-managed" && c.Severity == OK && strings.Contains(c.Message, "inheriting parent .envrc") && strings.Contains(c.Message, primary) {
			sawEnvrc = true
		}
		if c.Name == "harness-env" && c.Severity == OK && strings.Contains(c.Message, "inherited from") && strings.Contains(c.Message, primary) {
			sawEnv = true
		}
	}
	if !sawEnvrc || !sawEnv {
		t.Fatalf("expected inherited OK messages, got: %+v", d.Checks)
	}
}

func TestCheckHarnessEnvLayoutExternalWorktreeSymlinkedCleanly(t *testing.T) {
	primary, home, _, external := setupDoctorWorktreeFixture(t)
	writeFile(t, filepath.Join(external, ".envrc"), canonicalEnvrc())
	if err := os.Symlink(filepath.Join(primary, harnessEnvName), filepath.Join(external, harnessEnvName)); err != nil {
		t.Fatal(err)
	}

	d := New(external, home)
	d.checkHarnessEnvLayout()
	for _, c := range d.Checks {
		if c.Severity == ERROR || c.Severity == WARN {
			t.Fatalf("unexpected %s check in external worktree: %+v", c.Severity, c)
		}
	}
	var sawSymlink bool
	for _, c := range d.Checks {
		if c.Name == "harness-env" && c.Severity == OK && strings.Contains(c.Message, "symlinked from") {
			sawSymlink = true
		}
	}
	if !sawSymlink {
		t.Fatalf("expected symlinked OK provenance, got: %+v", d.Checks)
	}
}

func TestCheckHarnessEnvPermsReportsPrimaryPathWhenInherited(t *testing.T) {
	primary, home, nested, _ := setupDoctorWorktreeFixture(t)
	primaryEnv := filepath.Join(primary, harnessEnvName)
	if err := os.Chmod(primaryEnv, 0o644); err != nil {
		t.Fatal(err)
	}
	d := New(nested, home)
	d.checkHarnessEnvPerms()
	if len(d.Checks) != 1 || d.Checks[0].Severity != WARN || d.Checks[0].Name != "harness-env-perms" {
		t.Fatalf("expected harness-env-perms WARN, got %+v", d.Checks)
	}
	if !strings.Contains(d.Checks[0].Guidance, primaryEnv) {
		t.Fatalf("expected fix to reference real primary env path %s, got %q", primaryEnv, d.Checks[0].Guidance)
	}
}
