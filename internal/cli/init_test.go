package cli

// The native `init` verb's contract, pinned rule by rule (odd/tasks/go-20-u4-init.md
// T1, T2, T5, T8). The end-to-end differential against the legacy script lives in
// tests/test_init_native.py; these tests own the pieces whose failure the black box
// would report only as "the tree differs".

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

func runInitArgs(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errW bytes.Buffer
	rc := runInit(append([]string{"init"}, args...), t.TempDir(), strings.NewReader(stdin), &out, &errW, "")
	return rc, out.String(), errW.String()
}

// TestInitArgumentContract pins the legacy parser: the flags, the two usage
// errors with their exact messages and exit code 2, and `--` discarding the
// rest of the line (init.sh `break`s).
func TestInitArgumentContract(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		args       []string
		wantRC     int
		wantStdout string
		wantStderr string
	}{
		{
			name:       "unknown flag",
			args:       []string{"--bogus"},
			wantRC:     2,
			wantStderr: "ERROR: unknown flag: --bogus\nRun 'ai-specs init --help' for usage.\n",
		},
		{
			name:       "extra positional",
			args:       []string{t.TempDir(), "second"},
			wantRC:     2,
			wantStderr: "ERROR: unexpected positional argument: second\n",
		},
		{
			name:       "trailing --name has no value",
			args:       []string{"--name"},
			wantRC:     1,
			wantStderr: errInitMissingNameValue,
		},
		{
			name:       "bare dash is an unknown flag",
			args:       []string{"-"},
			wantRC:     2,
			wantStderr: "ERROR: unknown flag: -\nRun 'ai-specs init --help' for usage.\n",
		},
		{
			name:       "help wins",
			args:       []string{"--help", "--bogus"},
			wantRC:     0,
			wantStdout: initUsage,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rc, stdout, stderr := runInitArgs(t, "", tc.args...)
			if rc != tc.wantRC {
				t.Errorf("exit = %d, want %d", rc, tc.wantRC)
			}
			if tc.wantStdout != "" && stdout != tc.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout, tc.wantStdout)
			}
			if stderr != tc.wantStderr {
				t.Errorf("stderr = %q, want %q", stderr, tc.wantStderr)
			}
		})
	}

	// `--name=` with an empty value IS a value: the shell takes `${1#*=}`.
	opts, rc, done := parseInitArgs([]string{"init", "--name=", "/p"}, &bytes.Buffer{}, &bytes.Buffer{})
	if done || rc != 0 || opts.name != "" || !opts.nameExplicit || opts.target != "/p" {
		t.Errorf("parseInitArgs(--name= /p) = (%+v, %d, done=%v), want an explicit empty name and target /p", opts, rc, done)
	}

	// The shell `break`s at `--`: everything after it is dropped, so a flag
	// there is never parsed and never becomes a usage error.
	opts, rc, done = parseInitArgs([]string{"init", "--", "--bogus"}, &bytes.Buffer{}, &bytes.Buffer{})
	if done || rc != 0 {
		t.Fatalf("parseInitArgs(-- --bogus) = (%+v, %d, done=%v), want a parsed target-free run", opts, rc, done)
	}
	if opts.target != "" || opts.name != "" || opts.force || opts.adoptBrief {
		t.Errorf("opts = %+v, want every field at its default (the tail is discarded)", opts)
	}
}

// TestInitTargetRules pins the target errors and the name derived from the
// basename (init.sh L109-120).
func TestInitTargetRules(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "nope")
	rc, _, stderr := runInitArgs(t, "", missing)
	if rc != 1 {
		t.Errorf("exit = %d, want 1", rc)
	}
	want := "ERROR: target path does not exist or is not a directory: " + missing + "\n"
	if stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}

	dir := filepath.Join(t.TempDir(), "my-app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, rc := resolveInitTarget(dir, &bytes.Buffer{}); rc != 0 || got != dir {
		t.Errorf("resolveInitTarget = (%q, %d), want (%q, 0)", got, rc, dir)
	}
	// The derived name is asserted through the verb, not through filepath.Base
	// on a literal this test built itself (JD-A-006): a run with no --name must
	// bake the directory's basename into the manifest. The home carries a stub
	// refresh-bundled so the run reaches its end without a real CLI install.
	home := t.TempDir()
	stubDir := filepath.Join(home, "lib", "_internal")
	if err := os.MkdirAll(stubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stubDir, "refresh-bundled.py"), []byte("import sys\nsys.exit(0)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errW bytes.Buffer
	if rc := runInit([]string{"init", dir, "--no-tui"}, home, strings.NewReader(""), &out, &errW, ""); rc != 0 {
		t.Fatalf("runInit = %d, want 0; stderr=%q", rc, errW.String())
	}
	body, err := os.ReadFile(filepath.Join(dir, "ai-specs", "ai-specs.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `name = "my-app"`) {
		t.Errorf("manifest does not carry the basename:\n%s", firstLines(string(body), 30))
	}
}

// TestInitManifestIsNeverOverwritten pins S4: the manifest is user-owned, so a
// second run keeps it byte for byte whatever the name says.
func TestInitManifestIsNeverOverwritten(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ai-specs.toml")
	if err := os.WriteFile(path, []byte("name = \"hand-edited\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errW bytes.Buffer
	if rc := writeInitManifest("other", initDefaultAgents, path, &out, &errW); rc != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", rc, errW.String())
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "name = \"hand-edited\"\n" {
		t.Errorf("manifest = %q, want the user's bytes untouched", body)
	}
	if !strings.Contains(out.String(), "✓ keep   ai-specs/ai-specs.toml") {
		t.Errorf("stdout = %q, want the keep line", out.String())
	}
}

// TestInitManifestRendersTheNameLiterally pins S8, the recorded divergence: the
// shell's `sed s/{{PROJECT_NAME}}/<name>/g` mangles a name carrying `&` (sed's
// whole-match reference), so the port substitutes literally.
func TestInitManifestRendersTheNameLiterally(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ai-specs.toml")
	var out, errW bytes.Buffer
	if rc := writeInitManifest("R&D/app", initDefaultAgents, path, &out, &errW); rc != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", rc, errW.String())
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `name = "R&D/app"`) {
		t.Errorf("manifest name line missing or mangled:\n%s", firstLines(string(body), 30))
	}
	if !strings.Contains(out.String(), "✓ wrote  ai-specs/ai-specs.toml") {
		t.Errorf("stdout = %q, want the wrote line", out.String())
	}
}

// TestInitManifestEscapesTheName pins the other half of S8: the name lands in a
// TOML basic string, so a backslash, a quote or a control character must be
// escaped or the manifest is invalid and, because init never overwrites it, the
// damage is permanent (JD-A-003).
func TestInitManifestEscapesTheName(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		`a\q`:  `name = "a\\q"`,
		`a"b`:  `name = "a\"b"`,
		"a\nb": `name = "a\nb"`,
	}
	for name, want := range cases {
		path := filepath.Join(t.TempDir(), "ai-specs.toml")
		var out, errW bytes.Buffer
		if rc := writeInitManifest(name, initDefaultAgents, path, &out, &errW); rc != 0 {
			t.Fatalf("name %q: exit = %d; stderr=%q", name, rc, errW.String())
		}
		body := readFile(t, path)
		if !strings.Contains(body, want) {
			t.Errorf("name %q: manifest does not carry %q:\n%s", name, want, firstLines(body, 30))
		}
	}
}

// TestInitManifestDirectoryIsNotDestroyed pins the S4 invariant the verifier
// probed: when ai-specs.toml is not a regular file, init fails and leaves the
// path exactly as it found it.
func TestInitManifestDirectoryIsNotDestroyed(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ai-specs.toml")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errW bytes.Buffer
	if rc := writeInitManifest("x", initDefaultAgents, path, &out, &errW); rc != 1 {
		t.Fatalf("exit = %d, want 1", rc)
	}
	fi, err := os.Stat(path)
	if err != nil || !fi.IsDir() {
		t.Fatalf("the directory was replaced: stat=%v err=%v", fi, err)
	}
}

// TestInitRootGitignoreBlock pins init.sh's append/strip pair, which is NOT
// gitignore-root-refresh.py's algorithm: one separating newline at most, keep
// when the marker is present, and on --force strip the marked region only.
func TestInitRootGitignoreBlock(t *testing.T) {
	t.Parallel()
	template := []byte(initGitignoreMarkerBegin + "\n.claude/\n" + initGitignoreMarkerEnd + "\n")

	t.Run("append to a missing file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), ".gitignore")
		action, err := applyRootGitignoreBlock(path, template, false)
		if err != nil || action != gitignoreAppended {
			t.Fatalf("action=%v err=%v, want appended", action, err)
		}
		if got := readFile(t, path); got != string(template) {
			t.Errorf("file = %q, want %q", got, template)
		}
	})

	t.Run("append after content without a trailing newline", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), ".gitignore")
		if err := os.WriteFile(path, []byte("node_modules/"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := applyRootGitignoreBlock(path, template, false); err != nil {
			t.Fatal(err)
		}
		want := "node_modules/\n" + string(template)
		if got := readFile(t, path); got != want {
			t.Errorf("file = %q, want %q", got, want)
		}
	})

	t.Run("keep when the marker is present", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), ".gitignore")
		before := "keepme/\n" + initGitignoreMarkerBegin + "\nold\n" + initGitignoreMarkerEnd + "\n"
		if err := os.WriteFile(path, []byte(before), 0o644); err != nil {
			t.Fatal(err)
		}
		action, err := applyRootGitignoreBlock(path, template, false)
		if err != nil || action != gitignoreKept {
			t.Fatalf("action=%v err=%v, want kept", action, err)
		}
		if got := readFile(t, path); got != before {
			t.Errorf("file = %q, want it untouched", got)
		}
	})

	t.Run("force strips the marked region and appends again", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), ".gitignore")
		before := "keepme/\n" + initGitignoreMarkerBegin + "\nold\n" + initGitignoreMarkerEnd + "\nafter/\n"
		if err := os.WriteFile(path, []byte(before), 0o644); err != nil {
			t.Fatal(err)
		}
		action, err := applyRootGitignoreBlock(path, template, true)
		if err != nil || action != gitignoreRefreshed {
			t.Fatalf("action=%v err=%v, want refreshed", action, err)
		}
		want := "keepme/\nafter/\n" + string(template)
		if got := readFile(t, path); got != want {
			t.Errorf("file = %q, want %q", got, want)
		}
	})
}

// TestInitRootGitignoreKeepsASymlink pins the round-two regression: the shell
// appended with `>>`, which writes THROUGH a symlinked .gitignore. An atomic
// rename must resolve the link and replace its target, or the link becomes a
// regular file and the user's real one is stranded (JD-B-003).
func TestInitRootGitignoreKeepsASymlink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	real := filepath.Join(dir, "shared.gitignore")
	if err := os.WriteFile(real, []byte("shared/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, ".gitignore")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	template := []byte(initGitignoreMarkerBegin + "\n.claude/\n" + initGitignoreMarkerEnd + "\n")
	if _, err := applyRootGitignoreBlock(link, template, false); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the symlink was replaced by a regular file")
	}
	body := readFile(t, real)
	if body != "shared/\n"+string(template) {
		t.Errorf("the link's target = %q, want the block appended through it", body)
	}
}

// TestInitRootGitignoreCreatesADanglingLinksTarget pins the same rule for a
// link whose target does not exist yet: `>>` would create it.
func TestInitRootGitignoreCreatesADanglingLinksTarget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	real := filepath.Join(dir, "not-yet.gitignore")
	link := filepath.Join(dir, ".gitignore")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	template := []byte(initGitignoreMarkerBegin + "\n.claude/\n" + initGitignoreMarkerEnd + "\n")
	if _, err := applyRootGitignoreBlock(link, template, false); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the dangling symlink was replaced: fi=%v err=%v", fi, err)
	}
	if body := readFile(t, real); body != string(template) {
		t.Errorf("the created target = %q, want the template", body)
	}
}

// TestInitTUIDecision pins the gate: --tui forces the questions, --no-tui
// skips them, and auto needs a terminal, no manifest and something to ask.
func TestInitTUIDecision(t *testing.T) {
	t.Parallel()
	tomlPath := filepath.Join(t.TempDir(), "ai-specs.toml")
	agents := []string{"claude"}

	cases := []struct {
		name string
		opts initOptions
		in   bool
		want bool
	}{
		{"tui on is unconditional", initOptions{tuiMode: "on"}, false, true},
		{"tui off is unconditional", initOptions{tuiMode: "off"}, true, false},
		{"auto with both TTYs", initOptions{tuiMode: "auto"}, true, true},
		{"auto without a TTY", initOptions{tuiMode: "auto"}, false, false},
		{"auto with a name", initOptions{tuiMode: "auto", nameExplicit: true}, true, true},
		{"auto with agents", initOptions{tuiMode: "auto", agents: agents}, true, true},
		{"auto with both answered", initOptions{tuiMode: "auto", nameExplicit: true, agents: agents}, true, false},
	}
	for _, tc := range cases {
		if got := shouldInitTUI(tc.opts, tc.in, tomlPath); got != tc.want {
			t.Errorf("%s: shouldInitTUI = %v, want %v", tc.name, got, tc.want)
		}
	}

	if err := os.WriteFile(tomlPath, []byte("name = \"x\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if shouldInitTUI(initOptions{tuiMode: "auto"}, true, tomlPath) {
		t.Error("auto must not ask over an existing manifest")
	}
}

// --- T4b-1: the wizard behind the verb -------------------------------------

// wizardTestHome is the isolated home whose only stub is the seam S9 keeps
// (refresh-bundled), so a run reaches its end without a real CLI install.
func wizardTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	stubDir := filepath.Join(home, "lib", "_internal")
	if err := os.MkdirAll(stubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stubDir, "refresh-bundled.py"), []byte("import sys\nsys.exit(0)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return home
}

// TestInitForcedTUIWithoutATTYFallsBack: --tui without a terminal says so and
// runs the classic path.
func TestInitForcedTUIWithoutATTYFallsBack(t *testing.T) {
	home := wizardTestHome(t)
	dir := filepath.Join(t.TempDir(), "no-tty-app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errW bytes.Buffer
	if rc := runInit([]string{"init", "--tui", dir}, home, strings.NewReader(""), &out, &errW, ""); rc != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", rc, errW.String())
	}
	lines := strings.Split(errW.String(), "\n")
	if lines[0] != "  · TUI unavailable — falling back to classic init" {
		t.Errorf("stderr = %q, want the fallback line first", errW.String())
	}
	if !strings.Contains(out.String(), "  tui:     no") {
		t.Errorf("banner lacks the no row:\n%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "ai-specs", "ai-specs.toml")); err != nil {
		t.Errorf("the classic path did not write the manifest: %v", err)
	}
}

// TestInitTUIWithExistingManifestSkipsTheWizard: --tui over a user-owned
// manifest says it skips the questions and keeps the bytes.
func TestInitTUIWithExistingManifestSkipsTheWizard(t *testing.T) {
	home := wizardTestHome(t)
	dir := filepath.Join(t.TempDir(), "has-manifest")
	tomlPath := filepath.Join(dir, "ai-specs", "ai-specs.toml")
	if err := os.MkdirAll(filepath.Dir(tomlPath), 0o755); err != nil {
		t.Fatal(err)
	}
	user := []byte("# hand-edited\nname = \"keepme\"\n")
	if err := os.WriteFile(tomlPath, user, 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errW bytes.Buffer
	if rc := runInit([]string{"init", "--tui", dir}, home, strings.NewReader(""), &out, &errW, ""); rc != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", rc, errW.String())
	}
	want := "  · skip TUI — ai-specs.toml already exists (never overwritten by init)\n"
	if !strings.HasPrefix(out.String(), want) {
		t.Errorf("stdout must start with the skip line:\n%s", out.String())
	}
	if got := readFile(t, tomlPath); got != string(user) {
		t.Errorf("the manifest changed:\n%s", got)
	}
	if errW.String() != "" {
		t.Errorf("stderr = %q, want nothing", errW.String())
	}
}

// TestInitTUIEnvSeamNoLongerDelegates pins S5 of odd/tasks/go-20-u2b-init.md:
// AI_SPECS_INIT_TUI_PY is retired, so with the variable set init behaves exactly
// as without it — it never hands the whole verb to lib/init.sh. The stub
// writes a marker, which must stay absent.
func TestInitTUIEnvSeamNoLongerDelegates(t *testing.T) {
	home := t.TempDir()
	libDir := filepath.Join(home, "lib")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "init.sh-ran")
	stub := "#!/usr/bin/env bash\nprintf ran > " + marker + "\nexit 0\n"
	if err := os.WriteFile(filepath.Join(libDir, "init.sh"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AI_SPECS_INIT_TUI_PY", "/tmp/some-init-tui.py")
	dir := filepath.Join(t.TempDir(), "seam-app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errW bytes.Buffer
	if rc := runInit([]string{"init", "--tui", dir}, home, strings.NewReader(""), &out, &errW, ""); rc != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", rc, errW.String())
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Errorf("init executed the legacy lib/init.sh (marker stat err=%v); stdout=%q", err, out.String())
	}
	if !strings.Contains(out.String(), "✓ ai-specs initialized at ") {
		t.Errorf("the native verb did not reach its closing line:\n%s", out.String())
	}
}

// TestInitRefreshBundledRunsNative pins S3/S4 of odd/tasks/go-20-u2b-init.md:
// the init refresh step runs the native sync.RefreshBundled — its header line
// stays, the flatten lines come from the native flatten — and spawns no
// python3. python3 is shadowed on PATH and logs every invocation.
func TestInitRefreshBundledRunsNative(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "bundled-skills", "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "bundled-skills", "alpha", "SKILL.md"), []byte("# alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "bundled-commands"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "bundled-commands", "demo.md"), []byte("# demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "refresh-app")
	if err := os.MkdirAll(filepath.Join(dir, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}

	logPath := filepath.Join(t.TempDir(), "python3.log")
	binDir := t.TempDir()
	shadow := "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> " + logPath + "\nexit 0\n"
	if err := os.WriteFile(filepath.Join(binDir, "python3"), []byte(shadow), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	var out, errW bytes.Buffer
	if rc := refreshBundledAtInit(home, dir, &out, &errW); rc != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", rc, errW.String())
	}
	stdout := out.String()
	header := "▸ refresh-bundled --init"
	skills := "⇢ flattened 1 bundled skill(s) → cache/.bundled/skills"
	commands := "⇢ flattened 1 bundled command(s) → cache/.bundled/commands"
	for _, want := range []string{header, skills, commands} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	if h, s := strings.Index(stdout, header), strings.Index(stdout, skills); h >= 0 && s >= 0 && h > s {
		t.Errorf("the header line came after the flatten line:\n%s", stdout)
	}
	if data, err := os.ReadFile(logPath); err == nil {
		if logged := strings.TrimSpace(string(data)); logged != "" {
			t.Errorf("the step spawned python3:\n%s", logged)
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// mustReadDir lists a directory the test just created.
func mustReadDir(t *testing.T, dir string) []os.DirEntry {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func firstLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}

// TestInitRenderFailureWritesThePlaceholder drives the native init verb into a
// real baseline-render failure: TMPDIR names a missing directory, so the render's
// resolved-config temp file cannot be created and renderInitBrief takes the
// fallback branch. (The default template enables no recipe, so the render no
// longer fails on the catalog.) The fallback contract is then observed end to end: exit 0, the warning, the placeholder when
// AGENTS.md was missing, and the user's bytes when it was present. The Python
// row test_native_chain_failure_writes_the_placeholder (bash seam) is retired
// only with lib/ in PR4b; this test is its native route equivalent.
func TestInitRenderFailureWritesThePlaceholder(t *testing.T) {
	const warning = "  ! render skipped — fallback placeholder written\n"
	const placeholder = "# AGENTS.md - Runtime context\n"

	const kept = "  ! render skipped — AGENTS.md left as it is\n"

	run := func(t *testing.T, preexisting []byte) (dir string, stdout, stderr string) {
		t.Helper()
		base := t.TempDir()
		home := wizardTestHome(t)
		dir = filepath.Join(base, "app")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("TMPDIR", filepath.Join(base, "no-such-tmp"))
		if preexisting != nil {
			if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), preexisting, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		var out, errW bytes.Buffer
		if rc := runInit([]string{"init", dir}, home, strings.NewReader(""), &out, &errW, ""); rc != 0 {
			t.Fatalf("exit = %d, want 0; stderr=%q", rc, errW.String())
		}
		if strings.Contains(out.String(), "render AGENTS.md (baseline brief)") {
			t.Fatalf("the render succeeded; the fallback path was not exercised:\n%s", out.String())
		}
		return dir, out.String(), errW.String()
	}

	t.Run("no AGENTS.md writes the placeholder", func(t *testing.T) {
		dir, _, stderr := run(t, nil)
		if !strings.Contains(stderr, warning) {
			t.Errorf("stderr lacks the warning:\n%q", stderr)
		}
		got, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != placeholder {
			t.Errorf("AGENTS.md = %q, want the placeholder %q", got, placeholder)
		}
	})

	t.Run("a user AGENTS.md is kept byte for byte", func(t *testing.T) {
		user := []byte("# hand-written brief\n")
		dir, _, stderr := run(t, user)
		if !strings.Contains(stderr, kept) {
			t.Errorf("stderr lacks the warning:\n%q", stderr)
		}
		got, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, user) {
			t.Errorf("AGENTS.md was overwritten: %q", got)
		}
	})
}

// TestInitTemplateDefaultEnablesNoRecipeWithoutDogfoodTokens pins the shipped
// manifest template: a fresh init enables no recipe (session-context retired into
// the core bundled skills, ROB-7) and carries no token from the ai-specs-cli
// dogfood project. The retired Python suite read the resolved-config JSON the
// materializer wrote to a temp file; the template's own bytes are the contract.
func TestInitTemplateDefaultEnablesNoRecipeWithoutDogfoodTokens(t *testing.T) {
	home := wizardTestHome(t)
	dir := filepath.Join(t.TempDir(), "tmpl-default")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errW bytes.Buffer
	if rc := runInit([]string{"init", dir}, home, strings.NewReader(""), &out, &errW, ""); rc != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", rc, errW.String())
	}
	manifestPath := filepath.Join(dir, "ai-specs", "ai-specs.toml")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}

	manifest, err := toml.Parse(data)
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if rawRecipes, present := manifest.Get("recipes"); present {
		t.Errorf("the default template must enable no recipe, found [recipes] = %v", rawRecipes)
	}

	// The retired assertion ran against the resolved-config JSON, which carries
	// no comments; scan only the value lines so the template's own doc comments
	// (it names the published CLI repository) never count as a leak.
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		for _, token := range []string{"69ec097f13e2d38ecd89a557", "nnodes/proyectos", "ai-specs-cli"} {
			if strings.Contains(line, token) {
				t.Errorf("the default manifest leaks the dogfood token %q in %q", token, line)
			}
		}
	}
}
