package runner

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runCLI invokes run() with an empty stdin and returns exit code, stdout and
// stderr so the whole flag/exit contract is testable in-process.
func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestVersionFlag(t *testing.T) {
	code, stdout, stderr := runCLI(t, "--version")
	if code != 0 {
		t.Fatalf("--version exit = %d, want 0", code)
	}
	if stdout == "" {
		t.Fatalf("--version printed empty stdout, want a version")
	}
	if stderr != "" {
		t.Fatalf("--version stderr = %q, want empty", stderr)
	}
}

func TestRunUsesSuppliedVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"--version"}, strings.NewReader(""), &stdout, &stderr, "injected")
	if code != 0 || stdout.String() != "injected\n" || stderr.String() != "" {
		t.Fatalf("Run version: exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSelftestOK(t *testing.T) {
	if _, err := os.Stat("/usr/bin/git"); err != nil {
		if _, err2 := os.Stat("/bin/git"); err2 != nil {
			t.Skip("git not at a standard path; environment-dependent")
		}
	}
	code, stdout, stderr := runCLI(t, "--selftest")
	if code != 0 {
		t.Fatalf("--selftest exit = %d, want 0; stderr: %s", code, stderr)
	}
	if strings.TrimSpace(stdout) != "ok" {
		t.Fatalf("--selftest stdout = %q, want %q", stdout, "ok\n")
	}
	if stderr != "" {
		t.Fatalf("--selftest stderr = %q, want empty", stderr)
	}
}

func TestSelftestFailsWithoutGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // empty PATH: git unresolvable
	code, stdout, stderr := runCLI(t, "--selftest")
	if code != 1 {
		t.Fatalf("--selftest without git exit = %d, want 1", code)
	}
	if stdout != "" {
		t.Fatalf("--selftest without git stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "selftest") {
		t.Fatalf("--selftest without git stderr = %q, want a selftest failure", stderr)
	}
}

func TestUnknownFlagFailsOpen(t *testing.T) {
	code, stdout, stderr := runCLI(t, "--bogus")
	if code != 0 {
		t.Fatalf("unknown flag exit = %d, want 0 (fail-open)", code)
	}
	if stdout != "" {
		t.Fatalf("unknown flag stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "warning") {
		t.Fatalf("unknown flag stderr = %q, want a warning", stderr)
	}
}

func TestPlainRunFailsOpenWithEmptyStdout(t *testing.T) {
	code, stdout, stderr := runCLI(t)
	if code != 0 {
		t.Fatalf("plain run exit = %d, want 0", code)
	}
	if stdout != "" {
		t.Fatalf("plain run stdout = %q, want empty (only --version/--selftest/--explain write stdout)", stdout)
	}
	if stderr != "" {
		t.Fatalf("plain run stderr = %q, want empty", stderr)
	}
}

func TestGateModeOffExitsZero(t *testing.T) {
	code, stdout, _ := runCLI(t, "--gate-mode", "off")
	if code != 0 {
		t.Fatalf("--gate-mode off exit = %d, want 0", code)
	}
	if stdout != "" {
		t.Fatalf("--gate-mode off stdout = %q, want empty", stdout)
	}
}

func TestExplainEmitsJSONDiagnostic(t *testing.T) {
	code, stdout, stderr := runCLI(t, "--explain", "--gate-mode", "always", "--gate-scope", "auto")
	if code != 0 {
		t.Fatalf("--explain exit = %d, want 0", code)
	}
	if stderr != "" {
		t.Fatalf("--explain stderr = %q, want empty", stderr)
	}
	var diag explainOutput
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &diag); err != nil {
		t.Fatalf("--explain stdout is not valid JSON: %v\nstdout: %s", err, stdout)
	}
	if diag.GateMode != "always" || diag.GateScope != "auto" {
		t.Fatalf("--explain diag = %+v, want gate_mode=always gate_scope=auto", diag)
	}
	if diag.Decision != "allow" {
		t.Fatalf("--explain decision = %q, want %q (Phase 0 skeleton)", diag.Decision, "allow")
	}
}

func TestFlagParseErrorFailsOpen(t *testing.T) {
	// A malformed flag VALUE must not abort either: warn and exit 0.
	code, stdout, stderr := runCLI(t, "--gate-mode")
	if code != 0 {
		t.Fatalf("missing flag value exit = %d, want 0 (fail-open)", code)
	}
	if stdout != "" {
		t.Fatalf("missing flag value stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "warning") {
		t.Fatalf("missing flag value stderr = %q, want a warning", stderr)
	}
}

func TestEffectiveBase(t *testing.T) {
	base, degrade := effectiveBase(WriteCandidate{Path: "/abs/file", Source: cwdSourceNone})
	if degrade || base != "" {
		t.Fatalf("absolute: base=%q degrade=%v, want no base no degrade", base, degrade)
	}
	base, degrade = effectiveBase(WriteCandidate{Path: "rel", Base: "/wt", Source: cwdSourceCommand})
	if degrade || base != "/wt" {
		t.Fatalf("command source: base=%q degrade=%v", base, degrade)
	}
	base, degrade = effectiveBase(WriteCandidate{Path: "rel", Base: "/evt", Source: cwdSourceEvent})
	if degrade || base != "/evt" {
		t.Fatalf("event source: base=%q degrade=%v", base, degrade)
	}
	base, degrade = effectiveBase(WriteCandidate{Path: "rel", Source: cwdSourceNone})
	if !degrade || base != "" {
		t.Fatalf("none+relative: base=%q degrade=%v, want degrade", base, degrade)
	}
}

func runEvent(t *testing.T, args []string, payload map[string]interface{}) (int, string, string) {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run(args, bytes.NewReader(data), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func shellEvent(cwd interface{}, command string) map[string]interface{} {
	m := map[string]interface{}{
		"tool_name":  "Bash",
		"tool_input": map[string]interface{}{"command": command},
	}
	if cwd != nil {
		m["cwd"] = cwd
	}
	return m
}

func pathEvent(cwd interface{}, filePath string) map[string]interface{} {
	m := map[string]interface{}{
		"tool_name":  "Write",
		"tool_input": map[string]interface{}{"file_path": filePath},
	}
	if cwd != nil {
		m["cwd"] = cwd
	}
	return m
}

func withCwd(t *testing.T, dir string) {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
}

func TestRunCwdFidelityMatrix(t *testing.T) {
	primary := gitFixture(t, "main")
	wt := filepath.Join(t.TempDir(), "wt")
	if out, err := exec.Command("git", "-C", primary, "worktree", "add", "-q", "-b", "feat", wt).CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v\n%s", err, out)
	}
	argsAlways := []string{"--gate-mode", "always", "--gate-scope", "auto", "--protected", "main development"}

	t.Run("git -C worktree relative allow", func(t *testing.T) {
		code, _, stderr := runEvent(t, argsAlways, shellEvent(primary, "git -C "+wt+" mv rel-a rel-b"))
		if code != 0 {
			t.Fatalf("exit %d stderr=%q, want allow", code, stderr)
		}
		if strings.Contains(stderr, "protected-branch") {
			t.Fatalf("stderr=%q", stderr)
		}
	})

	t.Run("cd worktree relative allow", func(t *testing.T) {
		code, _, stderr := runEvent(t, argsAlways, shellEvent(primary, "cd "+wt+" && echo x > rel"))
		if code != 0 {
			t.Fatalf("exit %d stderr=%q, want allow", code, stderr)
		}
	})

	t.Run("cd worktree then git -C primary blocks", func(t *testing.T) {
		code, _, stderr := runEvent(t, argsAlways, shellEvent(primary, "cd "+wt+" && git -C "+primary+" mv a b"))
		if code != 2 {
			t.Fatalf("exit %d stderr=%q, want block", code, stderr)
		}
		if !strings.Contains(stderr, "/worktree-new") {
			t.Fatalf("primary block must keep /worktree-new: %q", stderr)
		}
	})

	t.Run("git -C A && echo rel uses event cwd and blocks", func(t *testing.T) {
		code, _, stderr := runEvent(t, argsAlways, shellEvent(primary, "git -C "+wt+" && echo x > rel"))
		if code != 2 {
			t.Fatalf("overlay trap: exit %d stderr=%q, want block on event cwd", code, stderr)
		}
	})

	t.Run("cd - degrades in always", func(t *testing.T) {
		code, _, stderr := runEvent(t, argsAlways, shellEvent(primary, "cd - && echo x > rel"))
		if code != 0 {
			t.Fatalf("cd - exit %d stderr=%q, want 0", code, stderr)
		}
		if strings.Contains(stderr, "protected-branch") || strings.Contains(stderr, "/worktree-new") {
			t.Fatalf("degrade must not block: %q", stderr)
		}
		if stderr == "" || !strings.Contains(stderr, DegradeMessage("always")) && !strings.Contains(stderr, "command cwd") {
			t.Fatalf("want DegradeMessage: %q", stderr)
		}
	})

	t.Run("cd dollar WT degrades", func(t *testing.T) {
		code, _, stderr := runEvent(t, argsAlways, shellEvent(primary, `cd "$WT" && echo x > rel`))
		if code != 0 {
			t.Fatalf("exit %d stderr=%q, want degrade", code, stderr)
		}
	})

	t.Run("echo rel trusted event cwd still blocks", func(t *testing.T) {
		code, _, stderr := runEvent(t, argsAlways, shellEvent(primary, "echo x > rel"))
		if code != 2 {
			t.Fatalf("exit %d stderr=%q, want 2", code, stderr)
		}
	})

	t.Run("omitted event cwd relative does not block on PWD", func(t *testing.T) {
		withCwd(t, primary)
		code, _, stderr := runEvent(t, argsAlways, shellEvent(nil, "echo x > rel"))
		if code != 0 {
			t.Fatalf("omitted cwd exit %d stderr=%q, want 0 (not $PWD block)", code, stderr)
		}
		if strings.Contains(stderr, "protected-branch") {
			t.Fatalf("must not block-on-guess: %q", stderr)
		}
	})

	t.Run("cd protected primary blocks with worktree-new", func(t *testing.T) {
		code, _, stderr := runEvent(t, argsAlways, shellEvent(primary, "cd "+primary+" && echo x > f"))
		if code != 2 {
			t.Fatalf("exit %d stderr=%q, want 2", code, stderr)
		}
		if !strings.Contains(stderr, "/worktree-new") || !strings.Contains(stderr, primary) {
			t.Fatalf("must name cwd and /worktree-new: %q", stderr)
		}
	})

	t.Run("absolute path inside primary blocks unchanged", func(t *testing.T) {
		abs := filepath.Join(primary, "abs.txt")
		code, _, stderr := runEvent(t, argsAlways, shellEvent(primary, "echo x > "+abs))
		if code != 2 {
			t.Fatalf("abs shell exit %d stderr=%q, want 2", code, stderr)
		}
		code, _, stderr = runEvent(t, argsAlways, pathEvent(nil, abs))
		if code != 2 {
			t.Fatalf("abs path-mode exit %d stderr=%q, want 2", code, stderr)
		}
	})

	t.Run("ask mode degrade exits 0 with DegradeMessage", func(t *testing.T) {
		args := []string{"--gate-mode", "ask", "--gate-scope", "auto", "--protected", "main development"}
		code, _, stderr := runEvent(t, args, shellEvent(primary, "cd - && echo x > rel"))
		if code != 0 {
			t.Fatalf("ask degrade exit %d, want 0", code)
		}
		if !strings.Contains(stderr, DegradeMessage("ask")) {
			t.Fatalf("stderr=%q, want ask DegradeMessage", stderr)
		}
		if strings.Contains(stderr, "WORKTREE_GATE_MODE=off") {
			t.Fatalf("degrade must not advertise off: %q", stderr)
		}
	})

	t.Run("gate_mode off exits 0 before recovery", func(t *testing.T) {
		args := []string{"--gate-mode", "off", "--protected", "main development"}
		code, stdout, stderr := runEvent(t, args, shellEvent(primary, "echo x > rel"))
		if code != 0 || stdout != "" {
			t.Fatalf("off exit %d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if strings.Contains(stderr, "command cwd") || strings.Contains(stderr, "refusing") {
			t.Fatalf("off must not evaluate: %q", stderr)
		}
	})

	t.Run("path relative trusted event still gates", func(t *testing.T) {
		code, _, stderr := runEvent(t, argsAlways, pathEvent(primary, "a.py"))
		if code != 2 {
			t.Fatalf("path relative exit %d stderr=%q, want 2", code, stderr)
		}
	})

	t.Run("blocked extra primary names cwd no worktree-new", func(t *testing.T) {
		other := gitFixture(t, "main")
		code, _, stderr := runEvent(t, argsAlways, shellEvent(primary, "cd "+other+" && echo x > f"))
		if code != 2 {
			t.Fatalf("extra primary exit %d stderr=%q, want 2", code, stderr)
		}
		if !strings.Contains(stderr, other) {
			t.Fatalf("must name other cwd: %q", stderr)
		}
		if strings.Contains(stderr, "/worktree-new") {
			t.Fatalf("non-session primary must not suggest /worktree-new: %q", stderr)
		}
	})
}

// centralRootProof is the read-only proof `--resolve-central-root` emits: the
// absolute superproject root and the registered submodule path, or nothing at
// all when the topology is standalone, uninitialized or ambiguous. Mirroring
// the shell proof it replaces (plan-build-gate.sh resolve_central_root), the
// submodule field carries the registered relative path used in diagnostics.
type centralRootProof struct {
	CentralRoot string `json:"central_root"`
	Submodule   string `json:"submodule"`
}

func decodeCentralRootProof(t *testing.T, stdout string) centralRootProof {
	t.Helper()
	var proof centralRootProof
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &proof); err != nil {
		t.Fatalf("--resolve-central-root stdout is not one JSON object: %v\nstdout: %q", err, stdout)
	}
	return proof
}

// requireNoCentralRootProof pins the negative contract: no proof means no
// central_root on stdout. An empty or non-JSON diagnostic is fine; a JSON
// object carrying a central_root is not.
func requireNoCentralRootProof(t *testing.T, stdout string) {
	t.Helper()
	trimmed := strings.TrimSpace(stdout)
	if trimmed == "" {
		return
	}
	var proof centralRootProof
	if json.Unmarshal([]byte(trimmed), &proof) == nil && proof.CentralRoot != "" {
		t.Fatalf("unproven topology emitted a proof: central_root=%q submodule=%q", proof.CentralRoot, proof.Submodule)
	}
}

// TestResolveCentralRootProvenSubmodule pins the positive read-only query: run
// from a proven initialized submodule, it prints one JSON object with the
// absolute central root and the registered submodule path and exits 0.
func TestResolveCentralRootProvenSubmodule(t *testing.T) {
	super := makeSuper(t, makeRemoteModule(t))
	withCwd(t, filepath.Join(super, "apps", "api"))

	code, stdout, stderr := runCLI(t, "--resolve-central-root")
	if code != 0 {
		t.Fatalf("--resolve-central-root exit = %d, want 0; stderr: %s", code, stderr)
	}
	proof := decodeCentralRootProof(t, stdout)
	if !filepath.IsAbs(proof.CentralRoot) {
		t.Fatalf("central_root = %q, want an absolute path", proof.CentralRoot)
	}
	if got, want := RealPath(proof.CentralRoot), RealPath(super); got != want {
		t.Fatalf("central_root = %q, want %q", got, want)
	}
	if proof.Submodule != "apps/api" {
		t.Fatalf("submodule = %q, want %q", proof.Submodule, "apps/api")
	}
}

// TestResolveCentralRootLinkedSubmoduleWorktree pins the production path: Plan
// Build runs from a linked worktree of the submodule, where the worktree path
// is not the registered module path, so only the absorbed .git/modules layout
// proves the relationship.
func TestResolveCentralRootLinkedSubmoduleWorktree(t *testing.T) {
	super := makeSuper(t, makeRemoteModule(t))
	sub := filepath.Join(super, "apps", "api")
	linked := filepath.Join(t.TempDir(), "linked")
	gitTest(t, sub, "worktree", "add", "-q", "-b", "feat", linked, "HEAD")
	if got := RealPath(git(linked, "rev-parse", "--show-toplevel")); got != RealPath(linked) {
		t.Fatalf("linked worktree top-level = %q, want %q", got, RealPath(linked))
	}

	withCwd(t, linked)
	code, stdout, stderr := runCLI(t, "--resolve-central-root")
	if code != 0 {
		t.Fatalf("--resolve-central-root exit = %d, want 0; stderr: %s", code, stderr)
	}
	proof := decodeCentralRootProof(t, stdout)
	if got, want := RealPath(proof.CentralRoot), RealPath(super); got != want {
		t.Fatalf("central_root = %q, want %q", got, want)
	}
	if proof.Submodule != "apps/api" {
		t.Fatalf("submodule = %q, want %q", proof.Submodule, "apps/api")
	}
}

// TestResolveCentralRootStandaloneFails pins the fail-closed negative: a
// standalone repository proves nothing, so the query must not fabricate a
// central root and must exit nonzero.
func TestResolveCentralRootStandaloneFails(t *testing.T) {
	withCwd(t, gitFixture(t, "main"))
	code, stdout, stderr := runCLI(t, "--resolve-central-root")
	if code == 0 {
		t.Fatalf("standalone --resolve-central-root exit = 0, want nonzero; stdout: %q stderr: %q", stdout, stderr)
	}
	requireNoCentralRootProof(t, stdout)
}

// TestResolveCentralRootUninitializedSubmoduleFails pins the fail-closed
// negative for an uninitialized registration: deinit leaves .gitmodules in
// place but no backed module, so the relation is unproven.
func TestResolveCentralRootUninitializedSubmoduleFails(t *testing.T) {
	super := makeSuper(t, makeRemoteModule(t))
	gitTest(t, super, "submodule", "deinit", "-f", "--", "apps/api")

	withCwd(t, super)
	code, stdout, stderr := runCLI(t, "--resolve-central-root")
	if code == 0 {
		t.Fatalf("uninitialized submodule exit = 0, want nonzero; stdout: %q stderr: %q", stdout, stderr)
	}
	requireNoCentralRootProof(t, stdout)
}

// TestResolveCentralRootAmbiguousRegistrationFails pins the fail-closed
// negative for nested/duplicate registrations (worktree-gate-legacy.sh:431-434):
// an overlapping pair makes the whole set unproven, so the query must not pick
// either candidate.
func TestResolveCentralRootAmbiguousRegistrationFails(t *testing.T) {
	super := makeSuper(t, makeRemoteModule(t))
	sub := filepath.Join(super, "apps", "api")

	gm := filepath.Join(super, ".gitmodules")
	f, err := os.OpenFile(gm, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n[submodule.duplicate]\n\tpath = apps/api\n[submodule.nested]\n\tpath = apps/api/nested\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()

	withCwd(t, sub)
	code, stdout, stderr := runCLI(t, "--resolve-central-root")
	if code == 0 {
		t.Fatalf("ambiguous topology exit = 0, want nonzero; stdout: %q stderr: %q", stdout, stderr)
	}
	requireNoCentralRootProof(t, stdout)
}

func TestExplainRunCommandCwdSource(t *testing.T) {
	primary := gitFixture(t, "main")
	wt := filepath.Join(t.TempDir(), "wt")
	if out, err := exec.Command("git", "-C", primary, "worktree", "add", "-q", "-b", "feat", wt).CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v\n%s", err, out)
	}
	args := []string{"--explain", "--gate-mode", "always", "--gate-scope", "auto", "--protected", "main development"}
	code, stdout, stderr := runEvent(t, args, shellEvent(primary, "git -C "+wt+" mv rel-a rel-b"))
	if code != 0 {
		t.Fatalf("explain exit %d stderr=%q", code, stderr)
	}
	var diag explainOutput
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &diag); err != nil {
		t.Fatalf("explain json: %v\n%s", err, stdout)
	}
	if diag.Decision != "allow" {
		t.Fatalf("decision=%q reason=%q, want allow", diag.Decision, diag.Reason)
	}
	if diag.CwdSource != string(cwdSourceCommand) {
		t.Fatalf("cwd_source=%q, want command", diag.CwdSource)
	}
	if diag.CommandCwd != wt {
		t.Fatalf("command_cwd=%q, want %s", diag.CommandCwd, wt)
	}
	if diag.Cwd != primary {
		t.Fatalf("Cwd diagnostic=%q, want event cwd %s", diag.Cwd, primary)
	}
	if diag.Reason == "protected-branch" {
		t.Fatal("explain must not report protected-branch for linked worktree git -C")
	}
}

func TestRunRedirectOffsetsAndNoclobberVerdicts(t *testing.T) {
	primary := gitFixture(t, "main")
	wt := filepath.Join(t.TempDir(), "wt")
	if out, err := exec.Command("git", "-C", primary, "worktree", "add", "-q", "-b", "feat", wt).CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v\n%s", err, out)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	args := []string{"--gate-mode", "always", "--gate-scope", "auto", "--protected", "main development"}

	cases := []struct {
		name     string
		cmd      string
		wantCode int
	}{
		{"quoted prefix foo'bar'>out blocks on main", `foo'bar'>out`, 2},
		{"quoted prefix echo 'a'>out.txt blocks on main", `echo 'a'>out.txt`, 2},
		{"quoted redirect before real redirect blocks on main", `echo "1>/tmp/fake">README.md`, 2},
		{"noclobber cd wt then redirect to main blocks", "cd " + wt + " && echo x >| " + filepath.Join(primary, "README.md"), 2},
		{"noclobber outside repo from main allows", "echo x >| " + outside, 0},
		{"noclobber attached target on main blocks", `echo x >|target`, 2},
		{"noclobber quoted pipe writes literal file on main", `echo x >'|' ` + outside, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runEvent(t, args, shellEvent(primary, tc.cmd))
			if code != tc.wantCode {
				t.Fatalf("cmd %q: exit %d, want %d; stdout=%q stderr=%q", tc.cmd, code, tc.wantCode, stdout, stderr)
			}
		})
	}
}

func TestRunCompoundWrappersAttachedOpsAndHeredocVerdicts(t *testing.T) {
	primary := gitFixture(t, "main")
	args := []string{"--gate-mode", "always", "--gate-scope", "auto", "--protected", "main development"}

	cases := []struct {
		name     string
		cmd      string
		wantCode int
	}{
		{"if then cp blocks", `if true; then cp src README.md; fi`, 2},
		{"brace group tee blocks", `{ tee README.md; }`, 2},
		{"bang mv blocks", `! mv a README.md`, 2},
		{"if then git mv blocks", `if true; then git mv a README.md; fi`, 2},
		{"sudo -E tee blocks", `sudo -E tee README.md`, 2},
		{"env -i FOO=1 cp blocks", `env -i FOO=1 cp a README.md`, 2},
		{"command -p cp blocks", `command -p cp a README.md`, 2},
		{"rg attached semicolon python blocks", `rg foo;python3 -c 'open("README.md","w").write("x")'`, 2},
		{"rg attached && cp blocks", `rg foo&&cp a README.md`, 2},
		{"multiline heredoc open blocks", "python3 - <<'EOF'\nopen(\n  \"README.md\",\n  \"w\"\n).write(\"x\")\nEOF", 2},
		{"rg quoted semicolon allows", `rg 'foo;cp a README.md'`, 0},
		{"rg escaped semicolon allows", `rg foo\;cp a README.md`, 0},
		{"echo if cp allows", `echo if cp a README.md`, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runEvent(t, args, shellEvent(primary, tc.cmd))
			if code != tc.wantCode {
				t.Fatalf("cmd %q: exit %d, want %d; stdout=%q stderr=%q", tc.cmd, code, tc.wantCode, stdout, stderr)
			}
		})
	}
}

func TestRunLeadingRedirectionsAndShellHeredocVerdicts(t *testing.T) {
	primary := gitFixture(t, "main")
	wt := filepath.Join(t.TempDir(), "wt")
	if out, err := exec.Command("git", "-C", primary, "worktree", "add", "-q", "-b", "feat", wt).CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v\n%s", err, out)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	args := []string{"--gate-mode", "always", "--gate-scope", "auto", "--protected", "main development"}

	cases := []struct {
		name     string
		cmd      string
		wantCode int
	}{
		// Hallazgo 1: leading redirections
		{"attached less tee blocks", `<entrada tee README.md`, 2},
		{"spaced less tee blocks", `< entrada tee README.md`, 2},
		{"quoted operand less tee blocks", `<'entrada' tee README.md`, 2},
		{"fd less cp blocks", `0<entrada cp src README.md`, 2},
		{"fd devnull cp blocks", `2>/dev/null cp src README.md`, 2},
		{"fd devnull sudo tee blocks", `2>/dev/null sudo -E tee README.md`, 2},
		{"if then less tee blocks", `if true; then <entrada tee README.md; fi`, 2},
		{"less git mv blocks", `<entrada git mv a README.md`, 2},
		{"leading output redirect cp blocks", `>out.txt cp src README.md`, 2},
		{"quoted less prefix allows", `'<entrada' tee README.md`, 0},
		{"echo quoted less tee allows", `echo '<entrada' tee README.md`, 0},
		{"less rg allows", `<entrada rg foo`, 0},
		// Hallazgo 2: shell heredocs
		{"bash heredoc cp blocks", "bash <<EOF\ncp src README.md\nEOF", 2},
		{"sh single-quoted heredoc redirect blocks", "sh <<'EOF'\necho x > README.md\nEOF", 2},
		{"bash -euo pipefail heredoc sed blocks", "bash -euo pipefail << EOF\nsed -i 's/a/b/' README.md\nEOF", 2},
		{"sh tab-stripped heredoc tee blocks", "sh <<-EOF\n\ttee README.md\n\tEOF", 2},
		{"sudo -E bash -s heredoc mv blocks", "sudo -E bash -s arg1 <<EOF\nmv a README.md\nEOF", 2},
		{"cd wt bash heredoc cd main cp blocks", "cd " + wt + " && bash <<EOF\ncd " + primary + " && cp src README.md\nEOF", 2},
		{"cd wt bash heredoc cp allows", "cd " + wt + " && bash <<EOF\ncp src README.md\nEOF", 0},
		{"python heredoc pass2 still blocks", "python3 - <<'EOF'\nopen(\"README.md\",\"w\").write(\"x\")\nEOF", 2},
		{"cat heredoc allows", "cat <<EOF\ncp src README.md\n> README.md\nEOF", 0},
		{"cat heredoc outside redirect allows", "cat <<EOF > " + outside + "\ncp src README.md\n> README.md\nEOF", 0},
		{"cat heredoc repo redirect blocks", "cat <<EOF > README.md\nhello\nEOF", 2},
		{"bash -c heredoc allows", "bash -c 'echo ok' <<EOF\ncp src README.md\nEOF", 0},
		{"bash script.sh heredoc allows", "bash script.sh <<EOF\ncp src README.md\nEOF", 0},
		{"bash -- script.sh heredoc allows", "bash -- script.sh <<EOF\ncp src README.md\nEOF", 0},
		// Follow-up pre-push edge cases
		{"bash -- heredoc blocks", "bash -- <<EOF\ncp src README.md\nEOF", 2},
		{"bash attached heredoc blocks", "bash<<EOF\ncp src README.md\nEOF", 2},
		{"sh attached single-quoted heredoc blocks", "sh<<'EOF'\necho x > README.md\nEOF", 2},
		{"bash -e attached heredoc blocks", "bash -e<<doc\ncp src README.md\ndoc", 2},
		{"tee attached less blocks", `tee<entrada README.md`, 2},
		{"cp attached less blocks", `cp<entrada src README.md`, 2},
		{"cp trailing fd devnull blocks", `cp src README.md 2>/dev/null`, 2},
		{"cp trailing outside redirect blocks", "cp src README.md > " + outside, 2},
		{"sed -i trailing fd devnull blocks", `sed -i 's/a/b/' README.md 2>/dev/null`, 2},
		{"tee outside trailing less allows", "tee " + outside + " <entrada", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runEvent(t, args, shellEvent(primary, tc.cmd))
			if code != tc.wantCode {
				t.Fatalf("cmd %q: exit %d, want %d; stdout=%q stderr=%q", tc.cmd, code, tc.wantCode, stdout, stderr)
			}
		})
	}
}

func TestRunAttachedOutputRedirectsVerdicts(t *testing.T) {
	primary := gitFixture(t, "main")
	args := []string{"--gate-mode", "always", "--gate-scope", "auto", "--protected", "main development"}

	cases := []struct {
		name     string
		cmd      string
		wantCode int
	}{
		{"tee > blocks", `tee>/dev/null README.md`, 2},
		{"tee >> blocks", `tee>>/dev/null README.md`, 2},
		{"tee >| blocks", `tee>|/dev/null README.md`, 2},
		{"tee &> blocks", `tee&>/dev/null README.md`, 2},
		{"tee &>> blocks", `tee&>>/dev/null README.md`, 2},
		{"tee >&2 blocks", `tee>&2 README.md`, 2},
		{"cp > blocks", `cp>/dev/null src README.md`, 2},
		{"cp trailing arg > blocks", `cp src README.md>/dev/null`, 2},
		{"mv trailing arg > blocks", `mv src README.md>/dev/null`, 2},
		{"sed -i trailing arg > blocks", `sed -i 's/a/b/' README.md>/dev/null`, 2},
		{"bash > heredoc blocks", "bash>/dev/null <<EOF\ncp src README.md\nEOF", 2},
		{"fd 2> cp blocks", `2>/dev/null cp src README.md`, 2},
		{"echo '&'>README.md blocks", `echo '&'>README.md`, 2},
		{"quoted tee>/dev/null allows", `'tee>/dev/null' README.md`, 0},
		{"echo quoted tee>/dev/null allows", `echo 'tee>/dev/null' README.md`, 0},
		{"echo quoted 2 >/dev/null allows", `echo "2">/dev/null`, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runEvent(t, args, shellEvent(primary, tc.cmd))
			if code != tc.wantCode {
				t.Fatalf("cmd %q: exit %d, want %d; stdout=%q stderr=%q", tc.cmd, code, tc.wantCode, stdout, stderr)
			}
		})
	}
}
