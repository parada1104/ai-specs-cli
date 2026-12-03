package blackbox

// Port of tests/test_worktree_gate_parity.py and tests/test_worktree_gate_metrics.py:
// the recorded event corpus replayed against the real `ai-specs worktree-gate`
// verb over real git fixtures, plus the git-call, interpreter-spawn and latency
// budgets.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

const wtCorpPortCorpusDir = "tests/fixtures/worktree-gate-corpus"

var wtCorpPortFlags = []string{
	"--gate-mode", "always", "--gate-scope", "auto",
	"--repo-topology", "auto", "--protected", "main development",
}

var wtCorpPortPlaceholder = regexp.MustCompile(`\{(\w+)\}`)

type wtCorpPortCase struct {
	Label          string          `json:"label"`
	Fixture        *string         `json:"fixture"`
	Target         *string         `json:"target"`
	Event          json.RawMessage `json:"event"`
	Stdin          *string         `json:"stdin"`
	Malformed      bool            `json:"malformed"`
	ExpectedExit   int             `json:"expected_exit"`
	ExpectedStderr *string         `json:"expected_stderr"`
	raw            string
	file           string
}

func wtCorpPortLoad(t *testing.T) []wtCorpPortCase {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(repoRoot, wtCorpPortCorpusDir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	var cases []wtCorpPortCase
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		c := wtCorpPortCase{raw: string(raw), file: filepath.Base(f)}
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		cases = append(cases, c)
	}
	return cases
}

func (c wtCorpPortCase) fixture() string {
	if c.Fixture == nil {
		return "none"
	}
	return *c.Fixture
}

// wtCorpPortValidate rejects metadata that could pass as an outside-repo allow:
// a "none" fixture that still references a placeholder would leave a literal
// path and rely on nonexistent-path fail-open.
func wtCorpPortValidate(fixture, raw string) error {
	allowed := map[string]bool{"protected-main": true, "feature-branch": true,
		"development-branch": true, "external-path": true, "linked-worktree": true}
	if fixture != "none" && !allowed[fixture] {
		return fmt.Errorf("unknown fixture type in corpus case: %q", fixture)
	}
	used := map[string]bool{}
	for _, m := range wtCorpPortPlaceholder.FindAllStringSubmatch(raw, -1) {
		used[m[1]] = true
	}
	if fixture == "none" && len(used) > 0 {
		return fmt.Errorf("fixture case 'none' must not reference placeholders (uses %v)", used)
	}
	for name := range used {
		if name != "repo" && name != "external" && name != "worktree" {
			return fmt.Errorf("case uses unknown placeholders: %s", name)
		}
	}
	return nil
}

func wtCorpPortGit(t *testing.T, cwd string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", cwd}, args...)...)
	cmd.Env = wtCorpPortEnv(os.Getenv("PATH"), "")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// wtCorpPortEnv is a hermetic environment: no inherited WORKTREE_GATE_* or git config.
func wtCorpPortEnv(path, home string) []string {
	if home == "" {
		home = os.TempDir()
	}
	return []string{"PATH=" + path, "HOME=" + home, "LC_ALL=C", "LANG=C",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
}

// wtCorpPortBuild builds the named fixture and returns its logical locations.
// The repo is left on "main" unless the fixture moves it.
func wtCorpPortBuild(t *testing.T, root, fixture string) map[string]string {
	t.Helper()
	repo := filepath.Join(root, "repo")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	wtCorpPortGit(t, repo, "init", "-q")
	wtCorpPortGit(t, repo, "config", "user.email", "test@example.invalid")
	wtCorpPortGit(t, repo, "config", "user.name", "test")
	WriteFile(t, filepath.Join(repo, "README.md"), "fixture\n")
	wtCorpPortGit(t, repo, "add", "README.md")
	wtCorpPortGit(t, repo, "commit", "-qm", "fixture")
	wtCorpPortGit(t, repo, "checkout", "-q", "-B", "main")
	loc := map[string]string{"repo": repo}
	switch fixture {
	case "protected-main":
	case "feature-branch":
		wtCorpPortGit(t, repo, "checkout", "-q", "-B", "feature-x")
	case "development-branch":
		wtCorpPortGit(t, repo, "checkout", "-q", "-B", "development")
	case "external-path":
		loc["external"] = filepath.Join(root, "external")
		mustMkdir(t, loc["external"])
	case "linked-worktree":
		loc["worktree"] = filepath.Join(root, "wt")
		wtCorpPortGit(t, repo, "worktree", "add", "-q", "-b", "feat", loc["worktree"])
	default:
		t.Fatalf("unknown fixture type: %q", fixture)
	}
	return loc
}

// wtCorpPortSubstitute replaces {name} with the location path plus "/" when a
// path component follows; a bare "{repo}" at the end or before ")" stays bare
// so block messages can name the cwd as "the main worktree ({repo})".
func wtCorpPortSubstitute(text string, loc map[string]string) string {
	for name, path := range loc {
		marker := "{" + name + "}"
		for strings.Contains(text, marker) {
			head, tail, _ := strings.Cut(text, marker)
			switch {
			case tail == "":
				text = head + path
			case strings.HasPrefix(tail, ")"):
				text = head + path + tail
			default:
				text = head + path + "/" + strings.TrimLeft(tail, "/")
			}
		}
	}
	return text
}

// wtCorpPortSubstituteAny substitutes every string inside a decoded JSON value.
func wtCorpPortSubstituteAny(v any, loc map[string]string) any {
	switch x := v.(type) {
	case string:
		return wtCorpPortSubstitute(x, loc)
	case map[string]any:
		for k, e := range x {
			x[k] = wtCorpPortSubstituteAny(e, loc)
		}
	case []any:
		for i, e := range x {
			x[i] = wtCorpPortSubstituteAny(e, loc)
		}
	}
	return v
}

// wtCorpPortRun runs the real gate verb with the stamped flags; it returns the
// exit code and both streams. cwd is the process cwd, env nil means hermetic.
func wtCorpPortRun(t *testing.T, stdin, cwd string, env []string) (int, string, string) {
	t.Helper()
	if env == nil {
		env = wtCorpPortEnv(os.Getenv("PATH"), "")
	}
	cmd := exec.Command(binary, append([]string{"worktree-gate"}, wtCorpPortFlags...)...)
	cmd.Dir = cwd
	cmd.Env = env
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	if cmd.ProcessState == nil {
		t.Fatal("gate did not start")
	}
	return cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()
}

// wtCorpPortPayload returns the stdin for a case with its placeholders resolved.
func wtCorpPortPayload(t *testing.T, c wtCorpPortCase, loc map[string]string) string {
	t.Helper()
	if c.Stdin != nil {
		return *c.Stdin
	}
	var event any
	if err := json.Unmarshal(c.Event, &event); err != nil {
		t.Fatalf("%s: event: %v", c.file, err)
	}
	out, err := json.Marshal(wtCorpPortSubstituteAny(event, loc))
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// wtCorpPortSetup builds the fixture for a case and returns locations and the process cwd.
func wtCorpPortSetup(t *testing.T, c wtCorpPortCase) (map[string]string, string) {
	t.Helper()
	root := TempDir(t)
	if c.fixture() == "none" {
		return map[string]string{}, root
	}
	loc := wtCorpPortBuild(t, root, c.fixture())
	return loc, loc["repo"]
}

func TestWtCorpPortCorpusHas16Cases(t *testing.T) {
	if n := len(wtCorpPortLoad(t)); n != 16 {
		t.Fatalf("corpus has %d cases, want 16", n)
	}
}

// Every case: exit code, empty stdout, and exact stderr (the pinned message on
// block, exactly empty on allow).
func TestWtCorpPortEveryCaseRunsAgainstRealFixture(t *testing.T) {
	for _, c := range wtCorpPortLoad(t) {
		t.Run(c.file, func(t *testing.T) {
			if err := wtCorpPortValidate(c.fixture(), c.raw); err != nil {
				t.Fatal(err)
			}
			loc, cwd := wtCorpPortSetup(t, c)
			code, stdout, stderr := wtCorpPortRun(t, wtCorpPortPayload(t, c, loc), cwd, nil)
			if code != c.ExpectedExit {
				t.Fatalf("exit = %d, want %d; stderr=%q", code, c.ExpectedExit, stderr)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty", stdout)
			}
			want := ""
			if c.ExpectedStderr != nil {
				want = wtCorpPortSubstitute(*c.ExpectedStderr, loc) + "\n"
			}
			if stderr != want {
				t.Fatalf("stderr = %q, want %q", stderr, want)
			}
		})
	}
}

// Malformed input must fail open with no gate message: a leaked warning or a
// non-zero exit would wedge editing.
func TestWtCorpPortMalformedInputFailsOpenSilently(t *testing.T) {
	n := 0
	for _, c := range wtCorpPortLoad(t) {
		if !c.Malformed {
			continue
		}
		n++
		t.Run(c.file, func(t *testing.T) {
			if c.ExpectedExit != 0 {
				t.Fatalf("malformed case expects exit %d, want 0 (fail open)", c.ExpectedExit)
			}
			loc, cwd := wtCorpPortSetup(t, c)
			code, _, stderr := wtCorpPortRun(t, wtCorpPortPayload(t, c, loc), cwd, nil)
			if code != 0 || stderr != "" {
				t.Fatalf("exit = %d stderr = %q, want 0 and empty", code, stderr)
			}
		})
	}
	if n == 0 {
		t.Fatal("corpus must contain malformed-input cases")
	}
}

// The dangerous shape — fixture "none" with a {repo} placeholder — leaves a
// literal path the gate fails open on, so the case would pass for the wrong
// reason. Prove the gate allows it, then that the validator rejects it.
func TestWtCorpPortMalformedFixtureCannotPassAsOutsideRepoAllow(t *testing.T) {
	bad := map[string]any{
		"fixture": "none",
		"event": map[string]any{
			"event": "pre-tool-use", "tool_name": "Write",
			"tool_input": map[string]any{"file_path": "{repo}src.py"}, "cwd": "{repo}",
		},
		"expected_exit": 0,
	}
	event, err := json.Marshal(wtCorpPortSubstituteAny(bad["event"], map[string]string{}))
	if err != nil {
		t.Fatal(err)
	}
	code, _, stderr := wtCorpPortRun(t, string(event), TempDir(t), nil)
	if code != 0 {
		t.Fatalf("literal-placeholder event exit = %d, want 0 (the fail-open the validator guards): %s", code, stderr)
	}
	raw, _ := json.Marshal(bad)
	err = wtCorpPortValidate("none", string(raw))
	if err == nil || !strings.Contains(err.Error(), "fixture case 'none' must not reference placeholders") {
		t.Fatalf("validator error = %v, want the 'none' placeholder rejection", err)
	}
}

// Corpus cases declare a fixture, reference only placeholders it provides, never
// hardcode "/repo", and a fixture case declares a target (unless it carries a command).
func TestWtCorpPortNoIllustrativeRepoPathsInCorpus(t *testing.T) {
	for _, c := range wtCorpPortLoad(t) {
		t.Run(c.file, func(t *testing.T) {
			if c.Fixture == nil {
				t.Fatal("corpus case must declare fixture metadata")
			}
			if err := wtCorpPortValidate(c.fixture(), c.raw); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(c.raw, "/repo") {
				t.Fatal("corpus case must not hardcode an absolute repo path")
			}
			if c.fixture() != "none" && !strings.Contains(c.raw, "command") && c.Target == nil {
				t.Fatal("fixture case must declare a target")
			}
		})
	}
}

// Process cwd is an ALLOWING context (linked worktree on a feature branch) while
// the event cwd is a whitespace-wrapped PROTECTED main checkout. Relative
// candidates resolve against the event cwd: trimming blocks; a non-trimming
// gate would fall back to the allowing process cwd and let the write through.
func TestWtCorpPortTrimmedProtectedEventCwdBlocks(t *testing.T) {
	events := []struct {
		mode  string
		input map[string]any
		tool  string
	}{
		{"path", map[string]any{"file_path": "src.py"}, "Write"},
		{"shell", map[string]any{"command": "echo x > src.py"}, "Bash"},
	}
	for _, e := range events {
		t.Run(e.mode, func(t *testing.T) {
			loc := wtCorpPortBuild(t, TempDir(t), "linked-worktree")
			payload, _ := json.Marshal(map[string]any{
				"event": "pre-tool-use", "tool_name": e.tool,
				"tool_input": e.input, "cwd": "   " + loc["repo"] + "   ",
			})
			code, _, stderr := wtCorpPortRun(t, string(payload), loc["worktree"], nil)
			if code != 2 {
				t.Fatalf("exit = %d, want 2 (block after trim): %s", code, stderr)
			}
			if !strings.HasPrefix(stderr, "worktree-gate: refusing") {
				t.Fatalf("stderr = %q, want a worktree-gate block message", stderr)
			}
		})
	}
}

// Whitespace-only, relative or nonexistent event cwd falls back to the allowing
// worktree process cwd.
func TestWtCorpPortInvalidEventCwdFallsBackToProcessCwd(t *testing.T) {
	for _, c := range []struct{ label, cwd string }{
		{"whitespace-only", "     "},
		{"relative", "relative/dir"},
		{"nonexistent", "{repo}/does-not-exist"},
	} {
		t.Run(c.label, func(t *testing.T) {
			loc := wtCorpPortBuild(t, TempDir(t), "linked-worktree")
			payload, _ := json.Marshal(map[string]any{
				"event": "pre-tool-use", "tool_name": "Write",
				"tool_input": map[string]any{"file_path": "src.py"},
				"cwd":        wtCorpPortSubstitute(c.cwd, map[string]string{"repo": loc["repo"]}),
			})
			code, _, stderr := wtCorpPortRun(t, string(payload), loc["worktree"], nil)
			if code != 0 {
				t.Fatalf("exit = %d, want 0: %s", code, stderr)
			}
		})
	}
}

// A shell event with a whitespace-wrapped protected cwd blocks even when the
// process runs from the worktree.
func TestWtCorpPortShellEventTrimBlocksProtected(t *testing.T) {
	loc := wtCorpPortBuild(t, TempDir(t), "linked-worktree")
	payload, _ := json.Marshal(map[string]any{
		"event": "pre-tool-use", "tool_name": "Bash",
		"tool_input": map[string]any{"command": "echo x > out.log"},
		"cwd":        "  " + loc["repo"] + "  ",
	})
	code, _, stderr := wtCorpPortRun(t, string(payload), loc["worktree"], nil)
	if code != 2 {
		t.Fatalf("exit = %d, want 2: %s", code, stderr)
	}
}

// wtCorpPortSuperrepo builds a repo on protected main with two initialized
// submodules (file:// remotes so `submodule add` materializes .git/modules/<rel>).
func wtCorpPortSuperrepo(t *testing.T, root string) string {
	t.Helper()
	module := func(name string) string {
		src := filepath.Join(root, "src-"+name)
		mustMkdir(t, src)
		wtCorpPortGit(t, src, "init", "-q")
		wtCorpPortGit(t, src, "config", "user.email", "t@t.t")
		wtCorpPortGit(t, src, "config", "user.name", "t")
		WriteFile(t, filepath.Join(src, "README.md"), name+"\n")
		wtCorpPortGit(t, src, "add", "-A")
		wtCorpPortGit(t, src, "commit", "-qm", "init")
		wtCorpPortGit(t, src, "checkout", "-q", "-B", "main")
		remote := filepath.Join(root, name+".git")
		wtCorpPortGit(t, root, "clone", "--bare", "-q", src, remote)
		return "file://" + remote
	}
	super := filepath.Join(root, "super")
	mustMkdir(t, super)
	wtCorpPortGit(t, super, "init", "-q")
	wtCorpPortGit(t, super, "config", "user.email", "t@t.t")
	wtCorpPortGit(t, super, "config", "user.name", "t")
	WriteFile(t, filepath.Join(super, "ROOT"), "super\n")
	wtCorpPortGit(t, super, "add", "-A")
	wtCorpPortGit(t, super, "commit", "-qm", "root")
	for _, name := range []string{"m1", "m2"} {
		wtCorpPortGit(t, super, "-c", "protocol.file.allow=always",
			"submodule", "add", "-q", module(name), "apps/"+name)
	}
	wtCorpPortGit(t, super, "commit", "-qam", "add modules")
	wtCorpPortGit(t, super, "checkout", "-q", "-B", "main")
	return super
}

// Four candidates in the central openspec/changes exception path: each walks the
// git-fact resolution and the submodule proof, nothing short-circuits.
func wtCorpPortFourCandidateEvent(super string) string {
	central := filepath.Join(super, "openspec", "changes")
	var parts []string
	for _, n := range []string{"a", "b", "c", "d"} {
		parts = append(parts, "echo x > "+central+"/"+n+"/file.py")
	}
	out, _ := json.Marshal(map[string]any{
		"event": "pre-tool-use", "tool_name": "Bash",
		"tool_input": map[string]any{"command": strings.Join(parts, "; ")},
		"cwd":        super,
	})
	return string(out)
}

// wtCorpPortShim writes an executable counting shim named name that delegates to
// real, and returns the shim dir and the counter file path.
func wtCorpPortShim(t *testing.T, root, name, real string) (string, string) {
	t.Helper()
	dir, counter := filepath.Join(root, name+"-shim"), filepath.Join(root, name+"-count")
	mustMkdir(t, dir)
	script := fmt.Sprintf("#!/usr/bin/env bash\necho x >> %q\nexec %q \"$@\"\n", counter, real)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, counter
}

func wtCorpPortCount(t *testing.T, counter string) int {
	t.Helper()
	data, err := os.ReadFile(counter)
	if os.IsNotExist(err) {
		return 0
	} else if err != nil {
		t.Fatal(err)
	}
	return len(strings.Fields(string(data)))
}

// Git facts are memoized across candidates: a four-candidate event over a
// superrepo with two submodules stays at or under 24 git calls (4 candidates x
// 6 facts, the naive unmemoized upper bound).
func TestWtCorpPortGitFactsMemoizedUnderInvocationCeiling(t *testing.T) {
	root := TempDir(t)
	super := wtCorpPortSuperrepo(t, root)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not on PATH")
	}
	dir, counter := wtCorpPortShim(t, root, "git", realGit)
	env := wtCorpPortEnv(dir+string(os.PathListSeparator)+os.Getenv("PATH"), "")
	code, _, stderr := wtCorpPortRun(t, wtCorpPortFourCandidateEvent(super), super, env)
	if code != 0 || stderr != "" {
		t.Fatalf("exit = %d stderr = %q, want 0 and empty", code, stderr)
	}
	gits := wtCorpPortCount(t, counter)
	if gits == 0 {
		t.Fatal("gate made no git calls")
	}
	if gits > 24 {
		t.Fatalf("git invocations = %d, exceeded the memoization ceiling of 24 for a four-candidate event", gits)
	}
}

// One process per invocation: a four-candidate event spawns no interpreter.
func TestWtCorpPortSingleProcessSpawnsNoPython(t *testing.T) {
	root := TempDir(t)
	super := wtCorpPortSuperrepo(t, root)
	// Delegate to a real python3 when present; the spawn is counted either way.
	real, err := exec.LookPath("python3")
	if err != nil {
		real = "/usr/bin/false"
	}
	dir, counter := wtCorpPortShim(t, root, "python3", real)
	env := wtCorpPortEnv(dir+string(os.PathListSeparator)+os.Getenv("PATH"), "")
	code, _, stderr := wtCorpPortRun(t, wtCorpPortFourCandidateEvent(super), super, env)
	if code != 0 {
		t.Fatalf("exit = %d, want 0: %s", code, stderr)
	}
	if n := wtCorpPortCount(t, counter); n != 0 {
		t.Fatalf("python3 spawns = %d, want 0 for a four-candidate event", n)
	}
}

// Latency sanity over the first four corpus cases: 1 warm-up + 3 timed runs
// each; only a hung or pathologically slow gate (median >= 5s) fails.
func TestWtCorpPortLatencyBoundForFirstFourCases(t *testing.T) {
	cases := wtCorpPortLoad(t)
	if len(cases) < 4 {
		t.Fatalf("corpus has %d cases, want at least 4", len(cases))
	}
	var timings []time.Duration
	for _, c := range cases[:4] {
		loc, cwd := wtCorpPortSetup(t, c)
		payload := wtCorpPortPayload(t, c, loc)
		for i := 0; i < 4; i++ {
			start := time.Now()
			code, _, stderr := wtCorpPortRun(t, payload, cwd, nil)
			elapsed := time.Since(start)
			if code != c.ExpectedExit {
				t.Fatalf("%s: exit = %d, want %d: %s", c.file, code, c.ExpectedExit, stderr)
			}
			if i > 0 {
				timings = append(timings, elapsed)
			}
		}
	}
	if len(timings) != 12 {
		t.Fatalf("timings = %d, want 12", len(timings))
	}
	sort.Slice(timings, func(i, j int) bool { return timings[i] < timings[j] })
	if median := timings[len(timings)/2]; median >= 5*time.Second {
		t.Fatalf("median %v exceeded the 5s sanity bound", median)
	}
}
