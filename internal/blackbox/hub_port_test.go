// Ported from tests/test_hub.py: the non-interactive hub cases, driven through the
// process boundary with the bare `ai-specs` verb run from the project directory.
// The PTY-driven cases live in hub_pty_port_test.go.
//
// Retired, with their carrier:
//   - TestHubImportContract is folded into TestHubPortHealthyInitProject: the Python
//     import-time contract has no Go meaning, what survives is "the status runs with
//     no Python anywhere" (Summary and Commands render, exit 0).
//   - TestDelegateRunner.test_extra_args_appended is carried by
//     TestHubTuiRecipeAddUsesPicker (hub_tui_pty_test.go): same stages, same
//     "done", catalog id and "[recipes.<id>]" manifest assertions.
package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// hubPortRun runs `ai-specs [args...]` with cwd as the working directory and no
// project argument (bare == hub), stdin empty and not a terminal.
func hubPortRun(t *testing.T, cwd, home, tmp string, env map[string]string, args ...string) Result {
	t.Helper()
	homeDir := filepath.Join(tmp, "home")
	mustMkdir(t, homeDir)
	cmd := exec.Command(binary, args...)
	cmd.Dir = cwd
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + homeDir,
		"TMPDIR=" + tmp,
		"AI_SPECS_HOME=" + home,
		"AI_SPECS_NO_NETWORK=1",
		"LC_ALL=C",
		"LANG=C",
	}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Stdin = strings.NewReader("")
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
}

func (w hubTuiWorkspace) bare(t *testing.T) Result {
	t.Helper()
	return hubPortRun(t, w.root, w.home, w.base, nil)
}

var hubPortSummaryOK = regexp.MustCompile(`Summary:\s+[1-9]\d* OK`)

// hubPortSummaryLine is the rendered "Summary:" line; its absence fails the test.
func hubPortSummaryLine(t *testing.T, out string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "Summary:") {
			return line
		}
	}
	t.Fatalf("no Summary line in hub status output:\n%s", out)
	return ""
}

// hubPortVersionFile replaces the symlinked VERSION of an isolated home with a regular file.
func hubPortVersionFile(t *testing.T, home, content string) {
	t.Helper()
	if err := os.Remove(filepath.Join(home, "VERSION")); err != nil {
		t.Fatalf("removing VERSION: %v", err)
	}
	if content != "" {
		WriteFile(t, filepath.Join(home, "VERSION"), content)
	}
}

func TestHubPortHealthyInitProject(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.bare(t)
	if res.Code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", res.Code, res.Output())
	}
	summary := hubPortSummaryLine(t, res.Stdout)
	if !hubPortSummaryOK.MatchString(summary) {
		t.Errorf("Summary line has no OK count >= 1: %q", summary)
	}
	initTuiWantHas(t, "summary", summary, "0 ERROR")
	if !regexp.MustCompile(`ai-specs status — .+`).MatchString(res.Stdout) {
		t.Errorf("no 'ai-specs status — ' title in:\n%s", res.Stdout)
	}
	initTuiWantHas(t, "stdout", res.Stdout, "Commands")
}

func TestHubPortWarnWhenNoAgents(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.bare(t)
	if res.Code != 0 {
		t.Fatalf("a WARN must not fail the status: exit %d:\n%s", res.Code, res.Output())
	}
	initTuiWantHas(t, "stdout", res.Stdout, "WARN", "warning")
}

func TestHubPortInitializedPipedPrintsStatusAndCommands(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.bare(t)
	if res.Code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", res.Code, res.Output())
	}
	initTuiWantHas(t, "stdout", res.Stdout, "Summary", "Sync", "Doctor", "Quit", "Version")
}

func TestHubPortUninitializedPipedExits2(t *testing.T) {
	w := hubTuiNew(t, true)
	res := w.bare(t)
	if res.Code != 2 {
		t.Fatalf("exit %d, want 2:\n%s", res.Code, res.Output())
	}
	initTuiWantHas(t, "stderr", strings.ToLower(res.Stderr), "init")
	initTuiWantHas(t, "stderr", res.Stderr, "no ai-specs project")
}

// An empty PATH proves the uninitialized non-TTY guard needs no helper process at all.
func TestHubPortUninitializedPipedExits2WithEmptyPath(t *testing.T) {
	w := hubTuiNew(t, true)
	res := hubPortRun(t, w.root, w.home, w.base, map[string]string{"PATH": ""})
	if res.Code != 2 {
		t.Fatalf("exit %d, want 2:\n%s", res.Code, res.Output())
	}
	initTuiWantHas(t, "stderr", res.Stderr, "no ai-specs project")
}

// Presence of the manifest drives the mode; a hand-written one is not doctor-green,
// so the status renders and the exit code carries the doctor verdict.
func TestHubPortHandWrittenManifestGatesHub(t *testing.T) {
	w := hubTuiNew(t, true)
	if res := w.bare(t); res.Code != 2 || !strings.Contains(res.Stderr, "no ai-specs project") {
		t.Fatalf("bare dir: exit %d, want 2 with 'no ai-specs project':\n%s", res.Code, res.Output())
	}
	WriteFile(t, filepath.Join(w.root, "ai-specs", "ai-specs.toml"), "[project]\nname = 'x'\n")
	res := w.bare(t)
	if res.Code != 1 {
		t.Fatalf("exit %d, want 1 (doctor ERROR findings):\n%s", res.Code, res.Output())
	}
	initTuiWantHas(t, "stdout", res.Stdout, "Summary")
}

func TestHubPortHelpUnchanged(t *testing.T) {
	w := hubTuiNew(t, true)
	res := RunWith(t, w.root, Options{Home: w.home, TmpDir: w.base, NoProjectPath: true}, "help")
	if res.Code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", res.Code, res.Output())
	}
	initTuiWantHas(t, "stdout", res.Stdout,
		"ai-specs — declarative per-project AI agent config", "Usage: ai-specs <command> [args]", "doctor")
}

func TestHubPortUnknownCommandExits2(t *testing.T) {
	w := hubTuiNew(t, true)
	res := RunWith(t, w.root, Options{Home: w.home, TmpDir: w.base, NoProjectPath: true}, "definitely-not-a-command")
	if res.Code != 2 {
		t.Fatalf("exit %d, want 2:\n%s", res.Code, res.Output())
	}
	initTuiWantHas(t, "stderr", res.Stderr, "unknown command")
}

func TestHubPortExplicitHubTarget(t *testing.T) {
	w := hubTuiInitialized(t)
	res := RunWith(t, w.root, Options{Home: w.home, TmpDir: w.base}, "hub")
	if res.Code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", res.Code, res.Output())
	}
	initTuiWantHas(t, "stdout", res.Stdout, "Summary")
}

func TestHubPortHubHelp(t *testing.T) {
	w := hubTuiNew(t, true)
	res := RunWith(t, w.root, Options{Home: w.home, TmpDir: w.base, NoProjectPath: true}, "hub", "--help")
	if res.Code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", res.Code, res.Output())
	}
	initTuiWantHas(t, "stdout", res.Stdout, "Usage: ai-specs hub")
}

func TestHubPortReadVersionFromHome(t *testing.T) {
	w := hubTuiNew(t, true)
	hubPortVersionFile(t, w.home, "9.9.9-test\n")
	w.init(t)
	res := w.bare(t)
	if res.Code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", res.Code, res.Output())
	}
	initTuiWantHas(t, "stdout", res.Stdout, "version: 9.9.9-test")
}

func TestHubPortReadVersionMissingFileIsUnknown(t *testing.T) {
	w := hubTuiNew(t, true)
	hubPortVersionFile(t, w.home, "")
	w.init(t)
	res := w.bare(t)
	if res.Code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", res.Code, res.Output())
	}
	initTuiWantHas(t, "stdout", res.Stdout, "version: unknown")
}

func TestHubPortStatusSummaryIncludesVersion(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.bare(t)
	if res.Code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", res.Code, res.Output())
	}
	m := regexp.MustCompile(`(?m)^\s+version: (.+)$`).FindStringSubmatch(res.Stdout)
	if m == nil {
		t.Fatalf("no 'version:' line in:\n%s", res.Stdout)
	}
	want := strings.TrimSpace(ReadFile(t, filepath.Join(w.home, "VERSION")))
	if got := strings.TrimSpace(m[1]); got != want {
		t.Errorf("version line = %q, want %q", got, want)
	}
}

func TestHubPortNoninteractivePrintsVersion(t *testing.T) {
	w := hubTuiInitialized(t)
	res := w.bare(t)
	if res.Code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", res.Code, res.Output())
	}
	initTuiWantHas(t, "stdout", res.Stdout, "version:", strings.TrimSpace(ReadFile(t, filepath.Join(w.home, "VERSION"))))
}

func TestHubPortSkillsListBundledNotUnderLocal(t *testing.T) {
	w := hubTuiNew(t, true)
	WriteFile(t, filepath.Join(w.root, "ai-specs", "ai-specs.toml"), "[project]\nname = \"t\"\n")
	skill := func(dir, name string) {
		WriteFile(t, filepath.Join(dir, name, "SKILL.md"),
			"---\nname: "+name+"\ndescription: desc-"+name+"\n---\n# "+name+"\n")
	}
	for _, name := range []string{"skill-creator", "skill-sync", "my-local"} {
		skill(filepath.Join(w.root, "ai-specs", "skills"), name)
	}
	// Bundled skills live in the per-project cache tier, never in the project.
	bundled := filepath.Join(CacheProjectDir(t, w.root, w.home), ".bundled", "skills")
	for _, name := range []string{"skill-creator", "skill-sync"} {
		skill(bundled, name)
	}
	res := RunWith(t, w.root, Options{Home: w.home, TmpDir: w.base}, "skills", "list")
	if res.Code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", res.Code, res.Output())
	}
	out := res.Stdout
	initTuiWantHas(t, "stdout", out, "Bundled skills", "Local skills", "Available catalog")
	section := func(start, end string) string {
		a := strings.Index(out, start)
		b := strings.Index(out[a+len(start):], end)
		if a < 0 || b < 0 {
			t.Fatalf("sections %q..%q not found in:\n%s", start, end, out)
		}
		return out[a+len(start) : a+len(start)+b]
	}
	initTuiWantHas(t, "Bundled section", section("Bundled skills", "Local skills"),
		"skill-creator", "desc-skill-creator", "skill-sync", "desc-skill-sync")
	local := section("Local skills", "Available catalog")
	initTuiWantLacks(t, "Local section", local, "skill-creator", "skill-sync")
	initTuiWantHas(t, "Local section", local, "my-local")
}
