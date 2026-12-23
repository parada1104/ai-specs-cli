package cli

// Port of tests/test_init_native.py and tests/test_init_brief_route.py. The two
// frozen goldens (tests/fixtures/init-native/golden.json and
// tests/fixtures/init-brief/*) are read from their current paths. Every run goes
// through the native verb against an isolated install home that links the real
// catalog and bundled assets, so the goldens stay comparable byte for byte.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

type initPortGolden struct {
	ReturnCode int                 `json:"returncode"`
	Stdout     string              `json:"stdout"`
	Stderr     string              `json:"stderr"`
	Lock       string              `json:"lock"`
	Gitignore  string              `json:"gitignore"`
	RawTree    map[string][]string `json:"tree"`
}

var (
	initPortMCPTempLine = regexp.MustCompile(`(?m)^RECIPE_MCP_TEMP:[^\n]*\n?`)
	initPortMCPTempName = regexp.MustCompile(`ai-specs-recipe-mcp-[A-Za-z0-9_]+\.json`)
	initPortSHA256Row   = regexp.MustCompile(`(?m)^sha256 = "[0-9a-f]*"\n`)
)

const initPortLockRel = "ai-specs/.ai-specs.lock"

func initPortGoldenCase(t *testing.T, name string) initPortGolden {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "init-native", "golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]initPortGolden
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	g, ok := all[name]
	if !ok {
		t.Fatalf("golden case %q is missing", name)
	}
	return g
}

// initPortEnv is one isolated run: a resolved base dir, an install home linking
// the repository's catalog and bundled assets (cache stays a real directory in
// the base), a scratch TMPDIR/HOME and the target project `proj`.
type initPortEnv struct {
	base, home, tmp, target string
}

func newInitPortEnv(t *testing.T, targetName string) initPortEnv {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	e := initPortEnv{
		base:   base,
		home:   filepath.Join(base, "cli-home"),
		tmp:    filepath.Join(base, "tmp"),
		target: filepath.Join(base, targetName),
	}
	for _, dir := range []string{e.home, filepath.Join(e.home, "cache"), filepath.Join(e.tmp, "home"), e.target} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, entry := range []string{"catalog", "VERSION", "bundled-skills", "bundled-commands", "templates", "scripts", "bin"} {
		if _, err := os.Lstat(filepath.Join(repo, entry)); err != nil {
			continue
		}
		if err := os.Symlink(filepath.Join(repo, entry), filepath.Join(e.home, entry)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", filepath.Join(e.tmp, "home"))
	t.Setenv("TMPDIR", e.tmp)
	t.Setenv("AI_SPECS_HOME", e.home)
	t.Setenv("AI_SPECS_NO_NETWORK", "1")
	t.Setenv("LC_ALL", "C")
	t.Setenv("LANG", "C")
	return e
}

// run invokes the verb with an empty, non-TTY stdin.
func (e initPortEnv) run(args ...string) (rc int, stdout, stderr string) {
	var out, errW bytes.Buffer
	rc = runInit(append([]string{"init"}, args...), e.home, strings.NewReader(""), &out, &errW, "")
	return rc, out.String(), errW.String()
}

// norm maps the base dir to <TEMP> and drops the per-run RECIPE_MCP_TEMP lines.
func (e initPortEnv) norm(s string) string {
	return initPortMCPTempLine.ReplaceAllString(strings.ReplaceAll(s, e.base, "<TEMP>"), "")
}

func initPortSnapshot(t *testing.T, root string) map[string][2]string {
	t.Helper()
	snap := map[string][2]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			link, _ := os.Readlink(path)
			snap[rel] = [2]string{"symlink", link}
		case d.IsDir():
			snap[rel] = [2]string{"dir", ""}
		default:
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			snap[rel] = [2]string{"file", hex.EncodeToString(sum[:])}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func initPortWantEqual(t *testing.T, what, want, got string) {
	t.Helper()
	if got != want {
		t.Errorf("%s differs from the legacy golden:\n--- golden ---\n%s\n--- native ---\n%s", what, want, got)
	}
}

// Python: test_classic_init_is_byte_identical_to_the_legacy_golden.
func TestInitPortClassicInitIsByteIdenticalToTheLegacyGolden(t *testing.T) {
	e := newInitPortEnv(t, "proj")
	golden := initPortGoldenCase(t, "classic")

	rc, stdout, stderr := e.run(e.target)

	if rc != golden.ReturnCode || rc != 0 {
		t.Fatalf("exit = %d, want %d; stderr=%q", rc, golden.ReturnCode, stderr)
	}
	initPortWantEqual(t, "stdout", golden.Stdout, e.norm(stdout))
	initPortWantEqual(t, "stderr", golden.Stderr, e.norm(stderr))

	// Same relative tree and bytes, except the lock, whose sha256 rows cover
	// per-project content and are compared stripped below.
	got := initPortSnapshot(t, e.target)
	// env-sin-direnv: the manifest template's MCP comment no longer names .envrc.
	const manifestRel = "ai-specs/ai-specs.toml"
	frozenComment := strings.Replace(readFile(t, filepath.Join(e.target, manifestRel)),
		"# Entries that reference $VARIABLES are started with `ai-specs mcp run`, which\n# reads them from the environment, ai-specs.env or `ai-specs credentials`.\n",
		"# Environment variables are loaded from .envrc; agents interpolate at runtime.\n", 1)
	sum := sha256.Sum256([]byte(frozenComment))
	got[manifestRel] = [2]string{"file", hex.EncodeToString(sum[:])}
	var wantKeys, gotKeys []string
	for rel := range golden.RawTree {
		wantKeys = append(wantKeys, rel)
	}
	for rel := range got {
		gotKeys = append(gotKeys, rel)
	}
	sort.Strings(wantKeys)
	sort.Strings(gotKeys)
	if strings.Join(wantKeys, "\n") != strings.Join(gotKeys, "\n") {
		t.Fatalf("produced file trees differ from the golden:\nwant %v\n got %v", wantKeys, gotKeys)
	}
	for _, rel := range wantKeys {
		if rel == initPortLockRel {
			continue
		}
		if want := golden.RawTree[rel]; want[0] != got[rel][0] || want[1] != got[rel][1] {
			t.Errorf("%s differs from the legacy golden: want %v, got %v", rel, want, got[rel])
		}
	}

	lock := readFile(t, filepath.Join(e.target, initPortLockRel))
	if !strings.Contains(lock, `[managed."AGENTS.md"]`) || !strings.Contains(golden.Lock, `[managed."AGENTS.md"]`) {
		t.Errorf("the lock or its golden lost the AGENTS.md key:\n%s", lock)
	}
	initPortWantEqual(t, "lock (sha256 rows stripped)", golden.Lock, initPortSHA256Row.ReplaceAllString(lock, ""))
}

// Python: test_help_is_the_same_stdout_and_exit_0_as_the_legacy_golden.
func TestInitPortHelpIsTheGoldenStdoutAndExit0(t *testing.T) {
	golden := initPortGoldenCase(t, "help")
	rc, stdout, stderr := runInitArgs(t, "", "--help")

	if golden.ReturnCode != 0 || rc != 0 {
		t.Errorf("exit = %d (golden %d), want 0; stderr=%q", rc, golden.ReturnCode, stderr)
	}
	if !strings.Contains(golden.Stdout, "Usage: ai-specs init") {
		t.Errorf("the golden lost its usage line:\n%s", golden.Stdout)
	}
	initPortWantEqual(t, "help stdout", golden.Stdout, stdout)
	initPortWantEqual(t, "help stderr", golden.Stderr, stderr)
}

// Python: test_unknown_flag_and_extra_positional_exit_2_with_the_golden_stderr.
// TestInitArgumentContract pins the same two messages as literals; this one pins
// them against the frozen legacy bytes and the empty stdout.
func TestInitPortUnknownFlagAndExtraPositionalExit2WithTheGoldenStderr(t *testing.T) {
	for _, tc := range []struct {
		golden string
		args   []string
		marker string
	}{
		{"unknown_flag", []string{"--bogus-flag"}, "ERROR: unknown flag: --bogus-flag"},
		{"extra_positional", []string{t.TempDir(), "second-arg"}, "ERROR: unexpected positional argument: second-arg"},
	} {
		t.Run(tc.golden, func(t *testing.T) {
			golden := initPortGoldenCase(t, tc.golden)
			rc, stdout, stderr := runInitArgs(t, "", tc.args...)
			if golden.ReturnCode != 2 || rc != 2 {
				t.Errorf("exit = %d (golden %d), want 2", rc, golden.ReturnCode)
			}
			if !strings.Contains(golden.Stderr, tc.marker) {
				t.Errorf("the golden lost %q:\n%s", tc.marker, golden.Stderr)
			}
			initPortWantEqual(t, "stderr", golden.Stderr, stderr)
			if golden.Stdout != "" || stdout != "" {
				t.Errorf("stdout = %q (golden %q), want empty", stdout, golden.Stdout)
			}
		})
	}
}

// Python: test_missing_target_exits_1_with_the_golden_stderr.
func TestInitPortMissingTargetExits1WithTheGoldenStderr(t *testing.T) {
	e := newInitPortEnv(t, "proj")
	golden := initPortGoldenCase(t, "missing_target")

	rc, _, stderr := e.run(filepath.Join(e.base, "does-not-exist"))

	if golden.ReturnCode != 1 || rc != 1 {
		t.Errorf("exit = %d (golden %d), want 1", rc, golden.ReturnCode)
	}
	if !strings.Contains(golden.Stderr, "ERROR: target path does not exist or is not a directory") {
		t.Errorf("the golden lost the error line:\n%s", golden.Stderr)
	}
	initPortWantEqual(t, "missing-target stderr", golden.Stderr, e.norm(stderr))
}

// Python: test_second_run_keeps_stdout_and_user_owned_bytes.
func TestInitPortSecondRunKeepsStdoutAndUserOwnedBytes(t *testing.T) {
	e := newInitPortEnv(t, "proj")
	golden := initPortGoldenCase(t, "second_run")
	if rc, _, stderr := e.run(e.target); rc != 0 {
		t.Fatalf("first run exit = %d; stderr=%q", rc, stderr)
	}
	manifest := filepath.Join(e.target, "ai-specs", "ai-specs.toml")
	gitignore := filepath.Join(e.target, ".gitignore")
	manifestBefore, gitignoreBefore := readFile(t, manifest), readFile(t, gitignore)

	rc, stdout, stderr := e.run(e.target)

	if rc != golden.ReturnCode || rc != 0 {
		t.Fatalf("exit = %d, want %d; stderr=%q", rc, golden.ReturnCode, stderr)
	}
	initPortWantEqual(t, "second-run stdout", golden.Stdout, e.norm(stdout))
	if !strings.Contains(stdout, "keep   ai-specs/ai-specs.toml") {
		t.Errorf("stdout lacks the keep line:\n%s", stdout)
	}
	if got := readFile(t, manifest); got != manifestBefore {
		t.Errorf("the second run rewrote ai-specs/ai-specs.toml:\n%s", got)
	}
	if got := readFile(t, gitignore); got != gitignoreBefore {
		t.Errorf("the second run rewrote the root .gitignore:\n%s", got)
	}
}

// Python: test_force_refreshes_the_root_gitignore_block_to_the_golden.
func TestInitPortForceRefreshesTheRootGitignoreBlockToTheGolden(t *testing.T) {
	e := newInitPortEnv(t, "proj")
	golden := initPortGoldenCase(t, "force")
	if rc, _, stderr := e.run(e.target); rc != 0 {
		t.Fatalf("first run exit = %d; stderr=%q", rc, stderr)
	}
	path := filepath.Join(e.target, ".gitignore")
	if got := readFile(t, path); got != golden.Gitignore {
		t.Fatalf("first-run root .gitignore differs from the golden:\n%s", got)
	}

	// Corrupt a line INSIDE the managed block: --force must strip the marked
	// region and re-append the template over it.
	lines := strings.SplitAfter(readFile(t, path), "\n")
	at := -1
	for i, line := range lines {
		if strings.HasPrefix(line, initGitignoreMarkerBegin) {
			at = i
			break
		}
	}
	if at < 0 {
		t.Fatalf("no managed block marker in:\n%s", strings.Join(lines, ""))
	}
	lines = append(lines[:at+1], append([]string{"# injected junk — --force must remove this\n"}, lines[at+1:]...)...)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "")), 0o644); err != nil {
		t.Fatal(err)
	}

	rc, stdout, stderr := e.run("--force", e.target)

	if rc != golden.ReturnCode || rc != 0 {
		t.Fatalf("exit = %d, want %d; stderr=%q", rc, golden.ReturnCode, stderr)
	}
	if !strings.Contains(golden.Stdout, "✓ refresh .gitignore (agent block)") || !strings.Contains(stdout, "✓ refresh .gitignore (agent block)") {
		t.Errorf("the refresh line is missing:\n%s", stdout)
	}
	initPortWantEqual(t, "--force stdout", golden.Stdout, e.norm(stdout))
	if got := readFile(t, path); got != golden.Gitignore {
		t.Errorf("--force did not restore the golden agent block:\n%s", got)
	}
}

// Python: test_name_with_ampersand_lands_literally_on_the_native_route (S8).
// TestInitManifestRendersTheNameLiterally pins the writer; this pins that
// `--name` reaches it through the verb. The legacy output is deliberately not
// asserted: sed mangled `&`, so there is no golden here.
func TestInitPortNameWithAmpersandLandsLiterallyThroughTheVerb(t *testing.T) {
	e := newInitPortEnv(t, "proj")

	rc, _, stderr := e.run("--name", "R&D", e.target)

	if rc != 0 {
		t.Fatalf("exit = %d; stderr=%q", rc, stderr)
	}
	manifest := readFile(t, filepath.Join(e.target, "ai-specs", "ai-specs.toml"))
	if !strings.Contains(manifest, `name = "R&D"`) {
		t.Errorf("manifest lacks the literal name:\n%s", firstLines(manifest, 30))
	}
	if strings.Contains(manifest, "R{{PROJECT_NAME}}D") {
		t.Errorf("the legacy sed mangling is back:\n%s", firstLines(manifest, 30))
	}
}

// Python: test_manifest_directory_is_never_destroyed_and_exits_1. The writer-level
// pin is TestInitManifestDirectoryIsNotDestroyed; this adds the verb's exit code,
// that nothing lands inside the directory, and the stdout up to the abort.
func TestInitPortManifestDirectoryExits1AndStaysUntouched(t *testing.T) {
	e := newInitPortEnv(t, "proj")
	golden := initPortGoldenCase(t, "tomldir")
	tomlPath := filepath.Join(e.target, "ai-specs", "ai-specs.toml")
	if err := os.MkdirAll(tomlPath, 0o755); err != nil {
		t.Fatal(err)
	}

	rc, stdout, _ := e.run(e.target)

	if golden.ReturnCode != 1 || rc != 1 {
		t.Errorf("exit = %d (golden %d), want 1", rc, golden.ReturnCode)
	}
	if fi, err := os.Stat(tomlPath); err != nil || !fi.IsDir() {
		t.Fatalf("the directory was replaced: fi=%v err=%v", fi, err)
	}
	if entries := mustReadDir(t, tomlPath); len(entries) != 0 {
		t.Errorf("something was written inside the directory: %v", entries)
	}
	// stderr text is exempt: the golden holds bash's own redirection error.
	initPortWantEqual(t, "stdout", golden.Stdout, e.norm(stdout))
}

// Python: test_missing_name_value_refuses_without_writing. The exit code and the
// message are pinned by TestInitArgumentContract; the no-write half is not.
func TestInitPortMissingNameValueRefusesWithoutWriting(t *testing.T) {
	e := newInitPortEnv(t, "proj")
	golden := initPortGoldenCase(t, "noname")
	t.Chdir(e.target) // no positional: the verb would read cwd as the project

	rc, _, stderr := e.run("--name")

	if golden.ReturnCode != 1 || rc != 1 {
		t.Errorf("exit = %d (golden %d), want 1", rc, golden.ReturnCode)
	}
	if !strings.Contains(stderr, "--name requires a value") {
		t.Errorf("stderr = %q, want the missing-value message", stderr)
	}
	if entries := mustReadDir(t, e.target); len(entries) != 0 {
		t.Errorf("the aborted run wrote files: %v", entries)
	}
}

// Python: test_forced_tui_without_a_tty_falls_back_to_classic_as_the_golden. The
// verb-level pin only checks the fallback line first; this is the whole output.
func TestInitPortForcedTUIWithoutATTYFallsBackToClassicAsTheGolden(t *testing.T) {
	e := newInitPortEnv(t, "proj")
	golden := initPortGoldenCase(t, "tui_nontty")

	rc, stdout, stderr := e.run("--tui", e.target)

	if rc != golden.ReturnCode || rc != 0 {
		t.Fatalf("exit = %d, want %d; stderr=%q", rc, golden.ReturnCode, stderr)
	}
	if !strings.Contains(golden.Stderr, "falling back to classic init") || !strings.Contains(stderr, "falling back to classic init") {
		t.Errorf("the fallback line is missing: %q", stderr)
	}
	if strings.Contains(stdout+stderr, "Project name") {
		t.Errorf("a prompt was drawn without a TTY:\n%s%s", stdout, stderr)
	}
	initPortWantEqual(t, "stdout", golden.Stdout, e.norm(stdout))
	initPortWantEqual(t, "stderr", golden.Stderr, e.norm(stderr))
	if _, err := os.Stat(filepath.Join(e.target, "ai-specs", "ai-specs.toml")); err != nil {
		t.Errorf("the classic path did not write the manifest: %v", err)
	}
}

// Python: test_tui_over_an_existing_manifest_skips_as_the_golden.
func TestInitPortTUIOverAnExistingManifestSkipsAsTheGolden(t *testing.T) {
	e := newInitPortEnv(t, "proj")
	golden := initPortGoldenCase(t, "tui_skip")
	user := "# hand-edited\nname = \"keepme\"\n"
	path := filepath.Join(e.target, "ai-specs", "ai-specs.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(user), 0o644); err != nil {
		t.Fatal(err)
	}

	rc, stdout, stderr := e.run("--tui", e.target)

	if rc != golden.ReturnCode || rc != 0 {
		t.Fatalf("exit = %d, want %d; stderr=%q", rc, golden.ReturnCode, stderr)
	}
	skip := "  · skip TUI — ai-specs.toml already exists (never overwritten by init)"
	if skipAt, bannerAt := strings.Index(stdout, skip), strings.Index(stdout, "ai-specs init\n"); skipAt < 0 || bannerAt < skipAt {
		t.Errorf("the skip line must precede the banner:\n%s", stdout)
	}
	if !strings.Contains(stdout, "tui:     no") {
		t.Errorf("banner lacks the no row:\n%s", stdout)
	}
	if got := readFile(t, path); got != user {
		t.Errorf("the user's manifest changed:\n%s", got)
	}
	initPortWantEqual(t, "stdout", golden.Stdout, e.norm(stdout))
	initPortWantEqual(t, "stderr", golden.Stderr, e.norm(stderr))
}

// Python (test_init_brief_route.py): InitBriefGoldenTests.test_native_init_matches_the_legacy_golden.
// The seam tests of that file are NOT ported: both are @expectedFailure and
// dead (see the slice report). Placeholder-on-render-failure is already
// TestInitRenderFailureWritesThePlaceholder.
func TestInitPortNativeInitMatchesTheBriefGolden(t *testing.T) {
	e := newInitPortEnv(t, "project")
	dir := filepath.Join("..", "..", "tests", "fixtures", "init-brief")
	wantOut := readFile(t, filepath.Join(dir, "stdout.golden.txt"))
	wantErr := readFile(t, filepath.Join(dir, "stderr.golden.txt"))
	wantAgents := readFile(t, filepath.Join(dir, "AGENTS.md.golden"))

	rc, stdout, stderr := e.run(e.target)

	if rc != 0 {
		t.Fatalf("exit = %d; stderr=%q", rc, stderr)
	}
	// Keeps the RECIPE_MCP_TEMP line (the temp name is the only masked part),
	// unlike e.norm, which drops it for the init-native goldens.
	brief := func(s string) string {
		s = strings.ReplaceAll(s, e.target, "<TARGET>")
		return initPortMCPTempName.ReplaceAllString(strings.ReplaceAll(s, e.base, "<BASE>"), "<MCP_TEMP>")
	}
	initPortWantEqual(t, "stdout", wantOut, brief(stdout))
	initPortWantEqual(t, "stderr", wantErr, brief(stderr))
	initPortWantEqual(t, "AGENTS.md", wantAgents, readFile(t, filepath.Join(e.target, "AGENTS.md")))
}
