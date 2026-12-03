package blackbox

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Port of tests/test_docs_drift_fixes.py (D25-D34), driving the native binary.
// NativeRouteGuardTests.test_module_drives_the_native_binary has no port: the
// package builds cmd/ai-specs once in TestMain, so there is no launcher to avoid.

// driftPortRun runs the CLI from dir (never the repo root, which is itself an
// ai-specs project and would make "Project not initialized" checks vacuous).
func driftPortRun(t *testing.T, bin, dir string, env []string, args ...string) Result {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	_ = cmd.Run() // a non-zero exit is a result
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
}

func driftPortEnv(t *testing.T, userHome, aiSpecsHome string) []string {
	t.Helper()
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + userHome,
		"TMPDIR=" + TempDir(t),
		"AI_SPECS_HOME=" + aiSpecsHome,
		"AI_SPECS_NO_NETWORK=1",
		"LC_ALL=C",
		"LANG=C",
	}
}

// driftPortHelp runs a verb that takes no project path and wants exit 0.
func driftPortHelp(t *testing.T, args ...string) string {
	t.Helper()
	r := RunWith(t, "", Options{NoProjectPath: true}, args...)
	if r.Code != 0 {
		t.Fatalf("%v exit = %d, want 0\nstdout:\n%s\nstderr:\n%s", args, r.Code, r.Stdout, r.Stderr)
	}
	return r.Stdout
}

func driftPortLinesWith(out, needle string) []string {
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, needle) {
			lines = append(lines, line)
		}
	}
	return lines
}

// HelpDiscoverabilityTests (3), D25/D26. The whole help is also compared with
// the frozen parity goldens (changes_test.go TestChangesRootHelpMatchesTheParityGoldens),
// but the hub line's tail is normalized away there, so the claims are asserted here.
func TestDriftPortHelpLists(t *testing.T) {
	help := driftPortHelp(t, "help")
	for _, want := range []string{"hub [path]", "recipe configure"} {
		if !strings.Contains(help, want) {
			t.Errorf("help does not list %q:\n%s", want, help)
		}
	}
}

func TestDriftPortHelpHubLineDoesNotImplyReadOnly(t *testing.T) {
	hub := driftPortLinesWith(driftPortHelp(t, "help"), "hub [path]")
	if len(hub) != 1 {
		t.Fatalf("hub lines = %q, want exactly one", hub)
	}
	if strings.Contains(strings.ToLower(hub[0]), "read-only") {
		t.Errorf("hub line implies a passive view: %q", hub[0])
	}
}

// ReadOnlyClaimTests (4), D26.
func TestDriftPortNoReadOnlyClaims(t *testing.T) {
	help := driftPortHelp(t, "help")
	t.Run("top-level help does not claim doctor is read-only", func(t *testing.T) {
		lines := driftPortLinesWith(help, "doctor")
		if len(lines) == 0 {
			t.Fatal("no doctor line in help")
		}
		for _, line := range lines {
			if strings.Contains(strings.ToLower(line), "read-only") {
				t.Errorf("doctor line claims read-only: %q", line)
			}
		}
	})
	t.Run("doctor --help does not claim read-only", func(t *testing.T) {
		if out := driftPortHelp(t, "doctor", "--help"); strings.Contains(strings.ToLower(out), "read-only") {
			t.Errorf("doctor --help claims read-only:\n%s", out)
		}
	})
	t.Run("top-level help does not claim refresh-bundled has no in-project writes", func(t *testing.T) {
		lines := driftPortLinesWith(help, "refresh-bundled")
		if len(lines) == 0 {
			t.Fatal("no refresh-bundled line in help")
		}
		for _, line := range lines {
			if strings.Contains(strings.ToLower(line), "no in-project writes") {
				t.Errorf("refresh-bundled line: %q", line)
			}
		}
	})
	t.Run("refresh-bundled --help does not claim zero in-project writes", func(t *testing.T) {
		if out := driftPortHelp(t, "refresh-bundled", "--help"); strings.Contains(strings.ToLower(out), "zero in-project writes") {
			t.Errorf("refresh-bundled --help:\n%s", out)
		}
	})
}

// InitForceDocTests (2), D27.
func TestDriftPortInitHelpForce(t *testing.T) {
	out := driftPortHelp(t, "init", "--help")
	t.Run("--force mentions .gitignore", func(t *testing.T) {
		lines := strings.Split(out, "\n")
		var idx []int
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "--force") {
				idx = append(idx, i)
			}
		}
		if len(idx) != 1 {
			t.Fatalf("--force lines at %v, want exactly one", idx)
		}
		end := min(idx[0]+3, len(lines))
		if block := strings.Join(lines[idx[0]:end], "\n"); !strings.Contains(block, ".gitignore") {
			t.Errorf("--force block does not mention .gitignore:\n%s", block)
		}
	})
	t.Run("--force does not claim an AGENTS.md regeneration", func(t *testing.T) {
		for _, bad := range []string{"Re-render templates", "Regenerate AGENTS.md"} {
			if strings.Contains(out, bad) {
				t.Errorf("init --help contains %q:\n%s", bad, out)
			}
		}
	})
}

// driftPortInstall builds a minimal fake global install (a git checkout under
// ~/.ai-specs with the native binary copied in and ~/.local/bin/ai-specs
// symlinked to it). Batch 15's upgrade ports need the same fixture.
func driftPortInstall(t *testing.T) (home, aiSpecs string) {
	t.Helper()
	home = TempDir(t)
	aiSpecs = filepath.Join(home, ".ai-specs")
	mustMkdir(t, filepath.Join(aiSpecs, "bin"))
	mustMkdir(t, filepath.Join(aiSpecs, "lib", "_internal"))

	src, err := os.Open(binary)
	if err != nil {
		t.Fatalf("opening the CLI under test: %v", err)
	}
	defer src.Close()
	exe := filepath.Join(aiSpecs, "bin", "ai-specs")
	dst, err := os.OpenFile(exe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		t.Fatalf("creating %s: %v", exe, err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		t.Fatalf("copying the binary: %v", err)
	}
	if err := dst.Close(); err != nil {
		t.Fatalf("closing %s: %v", exe, err)
	}
	WriteFile(t, filepath.Join(aiSpecs, ".gitignore"), "bin/\n")
	WriteFile(t, filepath.Join(aiSpecs, "VERSION"), "0.21.0\n")

	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"config", "user.email", "t@t.com"},
		{"config", "user.name", "T"},
		{"add", "."},
		{"commit", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = aiSpecs
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "LC_ALL=C"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	localBin := filepath.Join(home, ".local", "bin")
	mustMkdir(t, localBin)
	if err := os.Symlink(exe, filepath.Join(localBin, "ai-specs")); err != nil {
		t.Fatalf("linking the launcher: %v", err)
	}
	return home, aiSpecs
}

func driftPortUpgrade(t *testing.T, home string, args ...string) Result {
	t.Helper()
	exe := filepath.Join(home, ".ai-specs", "bin", "ai-specs")
	return driftPortRun(t, exe, home, driftPortEnv(t, home, filepath.Join(home, ".ai-specs")),
		append([]string{"upgrade"}, args...)...)
}

// UpgradeMessageAndExitCodeTests (2), D28/D30. The unknown-argument parse is
// also pinned in-process by internal/upgrade TestParseArgsUnknown; the dirty-tree
// text had no Go pin (only a "dirty" substring).
func TestDriftPortUpgradeDirtyTreeRendersRealNewline(t *testing.T) {
	home, aiSpecs := driftPortInstall(t)
	WriteFile(t, filepath.Join(aiSpecs, "foo.txt"), "dirty")
	r := driftPortUpgrade(t, home)
	if r.Code != 3 {
		t.Fatalf("exit = %d, want 3\nstderr:\n%s", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stderr, "use --force.\n?? foo.txt") {
		t.Errorf("stderr = %q, want the porcelain listing on its own line", r.Stderr)
	}
	if strings.Contains(r.Stderr, `\n`) {
		t.Errorf("stderr carries a literal backslash-n: %q", r.Stderr)
	}
}

func TestDriftPortUpgradeUnknownArgumentExits2(t *testing.T) {
	home, _ := driftPortInstall(t)
	r := driftPortUpgrade(t, home, "--nonsense")
	if r.Code != 2 {
		t.Errorf("exit = %d, want 2 (1 is reserved for a broken installation)\nstderr:\n%s", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stderr, "Unknown argument") {
		t.Errorf("stderr = %q, want it to contain %q", r.Stderr, "Unknown argument")
	}
}

// VersionMissingFileTests (1), D32. In-process twin: internal/cli
// TestRunVersionMissingFilePrintsUnknown.
func TestDriftPortVersionMissingFilePrintsUnknown(t *testing.T) {
	home := TempDir(t) // an install root with no VERSION file
	r := RunWith(t, "", Options{Home: home, NoProjectPath: true}, "version")
	if r.Code != 0 {
		t.Errorf("exit = %d, want 0\nstderr:\n%s", r.Code, r.Stderr)
	}
	if strings.TrimSpace(r.Stdout) != "unknown" {
		t.Errorf("stdout = %q, want %q", r.Stdout, "unknown")
	}
}

// AddDepNamingTests (3), D34. `add-dep --help` is also pinned by internal/cli
// TestSkillsAddNativeNeedsNoBashOrPython; the missing-URL hint had no Go pin.
func TestDriftPortAddDepNaming(t *testing.T) {
	t.Run("add-dep --help names add-dep", func(t *testing.T) {
		out := driftPortHelp(t, "add-dep", "--help")
		if !strings.Contains(out, "Usage: ai-specs add-dep") {
			t.Errorf("stdout = %q", out)
		}
		if strings.Contains(out, "Usage: ai-specs skills add") {
			t.Errorf("add-dep help names skills add: %q", out)
		}
	})
	t.Run("missing url hint names add-dep", func(t *testing.T) {
		r := RunWith(t, "", Options{NoProjectPath: true}, "add-dep")
		if r.Code == 0 {
			t.Error("exit = 0, want non-zero without a URL")
		}
		if want := "Run 'ai-specs add-dep --help' for usage."; !strings.Contains(r.Stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", r.Stderr, want)
		}
	})
	t.Run("skills add --help still names skills add", func(t *testing.T) {
		if out := driftPortHelp(t, "skills", "add", "--help"); !strings.Contains(out, "Usage: ai-specs skills add") {
			t.Errorf("stdout = %q", out)
		}
	})
}

// DoubleDashPositionalTests (6), D29: `--` must not swallow positionals, with
// the cwd a non-project directory so only the passed path can satisfy the verb.
// Every verb is also pinned byte-for-byte by a frozen-golden differential in
// internal/cli (list/remove/add/skills) and internal/recipe (init); these run
// through the binary's own dispatch.
func TestDriftPortDoubleDashPositionals(t *testing.T) {
	home := IsolatedHome(t, true)
	cwd := TempDir(t)
	env := driftPortEnv(t, filepath.Join(cwd, "home"), home)
	run := func(args ...string) Result { return driftPortRun(t, binary, cwd, env, args...) }
	project := func(manifest string) string {
		root := filepath.Join(TempDir(t), "proj")
		mustMkdir(t, filepath.Join(root, "ai-specs"))
		if manifest != "" {
			WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), manifest)
		}
		return root
	}
	const manifest = "[agents]\nenabled = []\n\n[meta]\nname = \"p\"\n"

	t.Run("skills list", func(t *testing.T) {
		proj := project("")
		r := run("skills", "list", "--", proj)
		if r.Code != 0 {
			t.Fatalf("exit = %d\nstderr:\n%s", r.Code, r.Stderr)
		}
		if want := "Project: " + proj; !strings.Contains(r.Stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, r.Stdout)
		}
	})
	t.Run("recipe list", func(t *testing.T) {
		r := run("recipe", "list", "--", project(manifest))
		if out := r.Output(); strings.Contains(out, "Project not initialized") {
			t.Errorf("the path after -- was ignored:\n%s", out)
		}
	})
	t.Run("skills remove", func(t *testing.T) {
		proj := project("")
		r := run("skills", "remove", "--", "some-dep", proj)
		if r.Code == 0 {
			t.Error("exit = 0, want non-zero without a manifest")
		}
		if strings.Contains(r.Stderr, "missing skill id") {
			t.Errorf("the id after -- was ignored: %q", r.Stderr)
		}
		if !strings.Contains(r.Stderr, proj) {
			t.Errorf("stderr = %q, want it to name %s", r.Stderr, proj)
		}
	})
	t.Run("recipe add", func(t *testing.T) {
		out := run("recipe", "add", "--", "no-such-recipe", project(manifest)).Output()
		if strings.Contains(out, "Project not initialized") {
			t.Errorf("the path after -- was ignored:\n%s", out)
		}
		if !strings.Contains(out, "not found in catalog") {
			t.Errorf("output lacks %q:\n%s", "not found in catalog", out)
		}
	})
	t.Run("recipe init", func(t *testing.T) {
		out := run("recipe", "init", "--", "no-such-recipe", project(manifest)).Output()
		for _, bad := range []string{"Project not initialized", "missing recipe id"} {
			if strings.Contains(out, bad) {
				t.Errorf("output contains %q:\n%s", bad, out)
			}
		}
	})
	t.Run("recipe remove", func(t *testing.T) {
		out := run("recipe", "remove", "--", "no-such-recipe", project(manifest)).Output()
		for _, bad := range []string{"Project not initialized", "missing recipe id"} {
			if strings.Contains(out, bad) {
				t.Errorf("output contains %q:\n%s", bad, out)
			}
		}
	})
}

// SkillsListTomlParseTests (1), D33: a [meta] id must not hide a local skill.
func TestDriftPortSkillsListParsesTomlForDepIDs(t *testing.T) {
	root := filepath.Join(TempDir(t), "proj")
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[meta]\nid = \"phantom\"\n\n[[deps]]\nid = \"real-dep\"\nsource = \"https://example.com/real-dep\"\n")
	for _, name := range []string{"phantom", "other-local"} {
		WriteFile(t, filepath.Join(root, "ai-specs", "skills", name, "SKILL.md"),
			"---\nname: "+name+"\ndescription: d\n---\n# "+name+"\n\nBody.\n")
	}
	r := Run(t, root, "skills", "list")
	if r.Code != 0 {
		t.Fatalf("exit = %d\nstderr:\n%s", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stdout, "real-dep") {
		t.Errorf("the dep section lost real-dep:\n%s", r.Stdout)
	}
	_, afterLocal, ok := strings.Cut(r.Stdout, "Local skills")
	if !ok {
		t.Fatalf("no \"Local skills\" section:\n%s", r.Stdout)
	}
	local, _, _ := strings.Cut(afterLocal, "Available catalog")
	for _, want := range []string{"phantom", "other-local"} {
		if !strings.Contains(local, want) {
			t.Errorf("local section lacks %q:\n%s", want, local)
		}
	}
}
