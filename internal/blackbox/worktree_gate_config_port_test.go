// Ported from tests/test_worktree_gate_dist_config.py,
// tests/test_worktree_gate_harness_phase4.py and
// tests/test_worktree_gate_release_phase4.py (slice 12A). The first two drive
// `sync` and the generated Cursor wrapper against the REAL gate; the third reads
// the release workflow.
package blackbox

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type wtCfgPortEnv struct {
	t       *testing.T
	base    string
	project string
	home    string
}

func wtCfgPortRecipeVersion(t *testing.T) string {
	t.Helper()
	body := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "worktree-flow", "recipe.toml"))
	m := regexp.MustCompile(`(?m)^version\s*=\s*"([^"]+)"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("worktree-flow recipe.toml has no version")
	}
	return m[1]
}

// wtCfgPortNew builds an unsynced project with worktree-flow enabled for the
// given agents; configBlock is appended verbatim after the recipe table.
func wtCfgPortNew(t *testing.T, configBlock string, agents ...string) *wtCfgPortEnv {
	t.Helper()
	base := TempDir(t)
	e := &wtCfgPortEnv{t: t, base: base, project: filepath.Join(base, "proj"), home: isolatedHomeIn(t, base, true)}
	mustMkdir(t, filepath.Join(e.project, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(e.project, "ai-specs", "commands"))
	quoted := make([]string, len(agents))
	for i, a := range agents {
		quoted[i] = "'" + a + "'"
	}
	text := "[project]\nname = 'fixture'\n\n[agents]\nenabled = [" + strings.Join(quoted, ", ") + "]\n\n" +
		"[recipes.worktree-flow]\nenabled = true\nversion = \"" + wtCfgPortRecipeVersion(t) + "\"\n"
	if configBlock != "" {
		text += configBlock + "\n"
	}
	WriteFile(t, filepath.Join(e.project, "ai-specs", "ai-specs.toml"), text)
	return e
}

func (e *wtCfgPortEnv) sync(args ...string) Result {
	e.t.Helper()
	return RunWith(e.t, e.project, Options{Home: e.home, TmpDir: e.base}, append([]string{"sync"}, args...)...)
}

func (e *wtCfgPortEnv) mustSync(args ...string) {
	e.t.Helper()
	if r := e.sync(args...); r.Code != 0 {
		e.t.Fatalf("sync %v exit %d: %s", args, r.Code, r.Output())
	}
}

func (e *wtCfgPortEnv) path(parts ...string) string {
	return filepath.Join(append([]string{e.project}, parts...)...)
}

func (e *wtCfgPortEnv) hooksDir() string {
	return e.path("ai-specs", "recipes", "worktree-flow", "hooks")
}

func wtCfgPortWantAbsent(t *testing.T, path, why string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s: %s exists (err=%v)", why, path, err)
	}
}

// --- test_worktree_gate_dist_config.py ---

func TestWtCfgPortGateImplDefaultsToAutoAcquiresNoBinary(t *testing.T) {
	e := wtCfgPortNew(t, "", "claude")
	e.mustSync()
	wtCfgPortWantAbsent(t, filepath.Join(e.hooksDir(), "worktree-gate.sh"), "the gate launcher is CLI-served, never materialized")
	wtCfgPortWantAbsent(t, filepath.Join(e.home, "cache", "bin", "worktree-gate"), "no separate gate binary may be acquired")
}

func TestWtCfgPortGateImplBashRejectedAtSync(t *testing.T) {
	e := wtCfgPortNew(t, "[recipes.worktree-flow.config]\ngate_impl = \"bash\"", "claude")
	r := e.sync()
	if r.Code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", r.Code, r.Output())
	}
	for _, want := range []string{"bash", "removed", "auto | go"} {
		if !strings.Contains(r.Output(), want) {
			t.Errorf("output lacks %q:\n%s", want, r.Output())
		}
	}
	wtCfgPortWantAbsent(t, filepath.Join(e.hooksDir(), "worktree-gate-legacy.sh"), "rejected bash must not materialize a legacy gate")
}

func TestWtCfgPortGateImplGoIsAccepted(t *testing.T) {
	e := wtCfgPortNew(t, "[recipes.worktree-flow.config]\ngate_impl = \"go\"", "claude")
	e.mustSync()
	wtCfgPortWantAbsent(t, filepath.Join(e.hooksDir(), "worktree-gate.sh"), "the gate launcher is CLI-served, never materialized")
	wtCfgPortWantAbsent(t, filepath.Join(e.hooksDir(), "worktree-gate-legacy.sh"), "ordinary sync must not write the legacy hook")
}

func TestWtCfgPortOrdinarySyncNeverCreatesLegacyHook(t *testing.T) {
	e := wtCfgPortNew(t, "", "claude")
	e.mustSync()
	wtCfgPortWantAbsent(t, filepath.Join(e.hooksDir(), "worktree-gate.sh"), "the gate is CLI-served")
	wtCfgPortWantAbsent(t, e.path("ai-specs", "recipes", "worktree-flow", "overrides", "bin", "worktree-cleanup.sh"),
		"cleanup is served by `ai-specs worktree-cleanup`")
	wtCfgPortWantAbsent(t, filepath.Join(e.hooksDir(), "worktree-gate-legacy.sh"), "ordinary sync must not write the legacy hook")
}

func TestWtCfgPortLeftoverLegacyHookIsNotRewritten(t *testing.T) {
	e := wtCfgPortNew(t, "", "claude")
	leftover := filepath.Join(e.hooksDir(), "worktree-gate-legacy.sh")
	const marker = "LEFTOVER-INERT-BYTES-MUST-STAY\n"
	WriteFile(t, leftover, marker)
	if err := os.Chmod(leftover, 0o644); err != nil {
		t.Fatal(err)
	}
	e.mustSync()
	if got := ReadFile(t, leftover); got != marker {
		t.Errorf("leftover bytes changed: %q", got)
	}
	info, err := os.Stat(leftover)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 != 0 {
		t.Errorf("leftover became executable (%v): it must not be refreshed to catalog bytes", info.Mode())
	}
}

func TestWtCfgPortInvalidGateImplRejectedAtSyncWithEnum(t *testing.T) {
	e := wtCfgPortNew(t, "[recipes.worktree-flow.config]\ngate_impl = \"rust\"", "claude")
	r := e.sync()
	if r.Code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", r.Code, r.Output())
	}
	for _, want := range []string{"rust", "auto | go"} {
		if !strings.Contains(r.Output(), want) {
			t.Errorf("output lacks %q:\n%s", want, r.Output())
		}
	}
	if strings.Contains(r.Output(), " | bash") {
		t.Errorf("error re-offers the retired bash leg:\n%s", r.Output())
	}
}

// --- test_worktree_gate_harness_phase4.py ---

var wtCfgPortAgents = []string{"claude", "cursor", "opencode", "pi", "omp"}

var wtCfgPortArtifacts = map[string][]string{
	"claude":   {".claude", "settings.json"},
	"cursor":   {".cursor", "hooks", "worktree-flow-worktree-gate-shell.sh"},
	"opencode": {".opencode", "plugin", "worktree-flow-worktree-gate.ts"},
	"pi":       {".pi", "extensions", "worktree-flow-worktree-gate.ts"},
	"omp":      {".omp", "extensions", "worktree-flow-worktree-gate.ts"},
}

const wtCfgPortCLIVerb = "worktree-gate --hook"

func TestWtCfgPortArtifactsWireCLIAndAreByteStableAcrossResync(t *testing.T) {
	e := wtCfgPortNew(t, "", wtCfgPortAgents...)
	e.mustSync()
	execFragment := `exec \"$cli\" ` + wtCfgPortCLIVerb
	fragments := map[string]string{
		"claude": wtCfgPortCLIVerb, "cursor": wtCfgPortCLIVerb,
		"opencode": execFragment, "pi": execFragment, "omp": execFragment,
	}
	first := map[string]string{}
	for _, agent := range wtCfgPortAgents {
		body := ReadFile(t, e.path(wtCfgPortArtifacts[agent]...))
		first[agent] = body
		if !strings.Contains(body, fragments[agent]) {
			t.Errorf("%s artifact lacks %q:\n%s", agent, fragments[agent], body)
		}
		if !strings.Contains(body, "dist/ai-specs") {
			t.Errorf("%s artifact does not resolve dist/ai-specs", agent)
		}
		if strings.Contains(body, "worktree-gate.sh") {
			t.Errorf("%s artifact references the retired launcher", agent)
		}
	}
	e.mustSync()
	for _, agent := range wtCfgPortAgents {
		if got := ReadFile(t, e.path(wtCfgPortArtifacts[agent]...)); got != first[agent] {
			t.Errorf("re-sync changed the %s artifact", agent)
		}
	}
}

// wtCfgPortCursor is a synced project plus a git repo on main, with the REAL
// CLI installed at the home's dist/ai-specs so the wrapper runs the real gate.
type wtCfgPortCursor struct {
	*wtCfgPortEnv
	repo string
}

func wtCfgPortGit(t *testing.T, cwd string, args ...string) {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", cwd}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func wtCfgPortCursorNew(t *testing.T) *wtCfgPortCursor {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skipf("bash not available: %v", err)
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git not available: %v", err)
	}
	c := &wtCfgPortCursor{wtCfgPortEnv: wtCfgPortNew(t, "", wtCfgPortAgents...)}
	c.mustSync()
	c.repo = c.path("repo")
	mustMkdir(t, c.repo)
	wtCfgPortGit(t, c.repo, "init", "-q")
	wtCfgPortGit(t, c.repo, "config", "user.email", "t@t.t")
	wtCfgPortGit(t, c.repo, "config", "user.name", "t")
	WriteFile(t, filepath.Join(c.repo, "README.md"), "x\n")
	wtCfgPortGit(t, c.repo, "add", "-A")
	wtCfgPortGit(t, c.repo, "commit", "-qm", "init")
	wtCfgPortGit(t, c.repo, "checkout", "-q", "-B", "main")

	bin, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	mustMkdir(t, filepath.Join(c.home, "dist"))
	if err := os.WriteFile(filepath.Join(c.home, "dist", "ai-specs"), bin, 0o755); err != nil {
		t.Fatal(err)
	}
	return c
}

// run feeds a shell-command event to the generated wrapper; it returns stdout and stderr.
func (c *wtCfgPortCursor) run(command, cwd string) (int, string, string) {
	c.t.Helper()
	event, err := json.Marshal(map[string]string{"command": command, "cwd": cwd})
	if err != nil {
		c.t.Fatal(err)
	}
	cmd := exec.Command("bash", c.path(".cursor", "hooks", "worktree-flow-worktree-gate-shell.sh"))
	cmd.Dir = c.project
	cmd.Stdin = bytes.NewReader(event)
	cmd.Env = []string{}
	for _, kv := range os.Environ() {
		switch {
		case strings.HasPrefix(kv, "WORKTREE_GATE_BIN="), strings.HasPrefix(kv, "WORKTREE_GATE_MODE="),
			strings.HasPrefix(kv, "WORKTREE_GATE_SCOPE="), strings.HasPrefix(kv, "WORKTREE_GATE_PROTECTED="),
			strings.HasPrefix(kv, "AI_SPECS_HOME="), strings.HasPrefix(kv, "CURSOR_PROJECT_DIR="):
		default:
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "WORKTREE_GATE_PROTECTED=main development",
		"AI_SPECS_HOME="+c.home, "CURSOR_PROJECT_DIR="+c.project)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	return cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()
}

func wtCfgPortDecode(t *testing.T, stdout string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("wrapper stdout is not JSON: %v\n%q", err, stdout)
	}
	return out
}

func TestWtCfgPortCursorBlockedWriteMapsToPermissionDeny(t *testing.T) {
	c := wtCfgPortCursorNew(t)
	code, stdout, stderr := c.run("echo hi > "+filepath.Join(c.repo, "src.py"), c.repo)
	if code != 0 {
		t.Fatalf("wrapper must always exit 0, got %d\n%s", code, stderr)
	}
	if got := wtCfgPortDecode(t, stdout)["permission"]; got != "deny" {
		t.Errorf("permission = %v, want deny\nstdout: %s\nstderr: %s", got, stdout, stderr)
	}
}

func TestWtCfgPortCursorAllowedWriteMapsToPermissionAllow(t *testing.T) {
	c := wtCfgPortCursorNew(t)
	wt := c.path("wt")
	wtCfgPortGit(t, c.repo, "worktree", "add", "-q", "-b", "feat", wt)
	code, stdout, stderr := c.run("echo hi > "+filepath.Join(wt, "f.txt"), wt)
	if code != 0 {
		t.Fatalf("wrapper exit = %d\n%s", code, stderr)
	}
	if got := wtCfgPortDecode(t, stdout)["permission"]; got != "allow" {
		t.Errorf("permission = %v, want allow\nstdout: %s\nstderr: %s", got, stdout, stderr)
	}
}

func TestWtCfgPortCursorDenyMessageNotDegradedByEmptyBinaryStdout(t *testing.T) {
	c := wtCfgPortCursorNew(t)
	_, stdout, stderr := c.run("echo hi > "+filepath.Join(c.repo, "src.py"), c.repo)
	out := wtCfgPortDecode(t, stdout)
	if out["permission"] != "deny" {
		t.Errorf("permission = %v, want deny", out["permission"])
	}
	// The wrapper builds agent_message from the (empty) binary stdout, so only its type is pinned.
	if _, ok := out["agent_message"].(string); !ok {
		t.Errorf("agent_message is not a string: %v", out["agent_message"])
	}
	if !strings.Contains(stderr, "refusing") {
		t.Errorf("the gate message must travel on stderr, got %q", stderr)
	}
	if strings.Contains(stdout, "refusing") {
		t.Errorf("the gate must never write its message to stdout: %q", stdout)
	}
}

// --- test_worktree_gate_release_phase4.py ---

var wtCfgPortGoVersion = regexp.MustCompile(`go-version:\s*"([0-9]+\.[0-9]+\.[0-9]+)"`)

func wtCfgPortWorkflow(t *testing.T) string {
	t.Helper()
	return ReadFile(t, filepath.Join(repoRoot, ".github", "workflows", "release-binaries.yml"))
}

func TestWtCfgPortReleaseWorkflowPinsToolchainWithoutBrokenCache(t *testing.T) {
	wf := wtCfgPortWorkflow(t)
	if !strings.Contains(wf, "go-version:") {
		t.Error("workflow has no go-version")
	}
	if !wtCfgPortGoVersion.MatchString(wf) {
		t.Error("release workflow must pin an EXACT Go version (no .x): the CLI trust root is toolchain-specific")
	}
	if regexp.MustCompile(`(?m)^\s*cache-dependency-path:`).MatchString(wf) {
		t.Error("release workflow must not key setup-go's cache on a go.sum: the module has zero third-party deps and no go.sum exists")
	}
}

func TestWtCfgPortLocalToolchainMatchesPinnedReleaseToolchain(t *testing.T) {
	m := wtCfgPortGoVersion.FindStringSubmatch(wtCfgPortWorkflow(t))
	if m == nil {
		t.Fatal("workflow must pin an exact Go version")
	}
	out, err := exec.Command("go", "version").Output()
	if err != nil {
		t.Fatalf("go version: %v", err)
	}
	local := regexp.MustCompile(`go([0-9]+\.[0-9]+\.[0-9]+)`).FindStringSubmatch(string(out))
	if local == nil {
		t.Fatalf("cannot parse local go version: %q", out)
	}
	if local[1] != m[1] {
		t.Errorf("local Go toolchain %s must match the release workflow pin %s", local[1], m[1])
	}
}

// The parity module and its Python invocation were retired in slice 12B; the
// hook module's in slice 12E. Assert the Go steps that replaced them, so the
// job still proves something and this assertion moves with the workflow.
func TestWtCfgPortReleaseWorkflowRunsGateParityBeforePublishing(t *testing.T) {
	wf := wtCfgPortWorkflow(t)
	for _, want := range []string{
		"worktree-gate-parity:",
		"-run 'TestWtCorpPort' ./internal/blackbox/",
	} {
		if !strings.Contains(wf, want) {
			t.Errorf("workflow lacks %q", want)
		}
	}
	if strings.Contains(wf, "tests.test_worktree_gate_parity") {
		t.Error("workflow still runs the retired Python parity module")
	}
	if !regexp.MustCompile(`needs: \[build-cli, worktree-gate-parity\]`).MatchString(wf) {
		t.Error("checksum job must need [build-cli, worktree-gate-parity]")
	}
}

func TestWtCfgPortReleaseWorkflowVetsAndTestsNestedGateModule(t *testing.T) {
	_, after, ok := strings.Cut(wtCfgPortWorkflow(t), "\n  worktree-gate-parity:\n")
	if !ok {
		t.Fatal("workflow has no worktree-gate-parity job")
	}
	job, _, _ := strings.Cut(after, "\n  checksum:\n")
	for _, cmd := range []string{"vet", "test"} {
		want := "run: go -C catalog/recipes/worktree-flow/gate " + cmd + " ./..."
		if !strings.Contains(job, want) {
			t.Errorf("gate job lacks %q", want)
		}
	}
}
