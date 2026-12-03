package blackbox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Ports of tests/test_worktree_gate_tokenizer.py and
// tests/test_worktree_root_propagation.py.
//
// Retired, not ported: test_corpus_is_pinned_against_reference. It asserted the
// local python3 shlex still yields the pinned answers, which only means
// something while Python is the oracle. The Go runner pins the corpus against
// the Go tokenizer (replay) and the fixture against itself (well-formed).

const wtTokPortCorpusRel = "tests/fixtures/worktree-gate-tokenizer-corpus.json"

type wtTokPortCase struct {
	Cmd     string
	Tokens  []string
	IsError bool
}

type wtTokPortDiag struct {
	Tokens *[]string `json:"tokens"`
	Error  bool      `json:"error"`
}

func wtTokPortRaw(t *testing.T) []map[string]json.RawMessage {
	t.Helper()
	var raw []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(ReadFile(t, filepath.Join(repoRoot, wtTokPortCorpusRel))), &raw); err != nil {
		t.Fatalf("corpus is not a JSON array of objects: %v", err)
	}
	return raw
}

func wtTokPortLoad(t *testing.T) []wtTokPortCase {
	t.Helper()
	var cases []struct {
		Cmd    string   `json:"cmd"`
		Tokens []string `json:"tokens"`
		Error  bool     `json:"error"`
	}
	if err := json.Unmarshal([]byte(ReadFile(t, filepath.Join(repoRoot, wtTokPortCorpusRel))), &cases); err != nil {
		t.Fatalf("decoding corpus: %v", err)
	}
	if len(cases) == 0 {
		t.Fatal("tokenizer corpus is empty")
	}
	out := make([]wtTokPortCase, len(cases))
	for i, c := range cases {
		tokens := c.Tokens
		if tokens == nil {
			tokens = []string{}
		}
		out[i] = wtTokPortCase{Cmd: c.Cmd, Tokens: tokens, IsError: c.Error}
	}
	return out
}

// wtTokPortTokenize runs `ai-specs worktree-gate --tokenize` on one command.
func wtTokPortTokenize(t *testing.T, home, tmp, cmd string) wtTokPortDiag {
	t.Helper()
	res := RunWith(t, "", Options{Home: home, TmpDir: tmp, NoProjectPath: true, Stdin: cmd},
		"worktree-gate", "--tokenize")
	if res.Code != 0 || res.Stderr != "" {
		t.Fatalf("--tokenize %q: exit %d stderr %q", cmd, res.Code, res.Stderr)
	}
	dec := json.NewDecoder(strings.NewReader(res.Stdout))
	dec.DisallowUnknownFields()
	var diag wtTokPortDiag
	if err := dec.Decode(&diag); err != nil {
		t.Fatalf("--tokenize %q: stdout %q is not the diagnostic: %v", cmd, res.Stdout, err)
	}
	if diag.Tokens == nil {
		t.Fatalf("--tokenize %q: tokens is null, want an array: %q", cmd, res.Stdout)
	}
	return diag
}

// test_worktree_gate_tokenizer.py: the fixture checked against itself, which
// replaces the retired shlex-drift guard.
func TestWtTokPortCorpusFixtureIsWellFormed(t *testing.T) {
	raw := wtTokPortRaw(t)
	if len(raw) == 0 {
		t.Fatal("tokenizer corpus is empty")
	}
	seen := map[string]bool{}
	var errors, clean int
	for i, entry := range raw {
		var cmd string
		if err := json.Unmarshal(entry["cmd"], &cmd); err != nil {
			t.Fatalf("entry %d: cmd is not a string: %v", i, err)
		}
		if seen[cmd] {
			t.Errorf("entry %d: duplicate cmd %q", i, cmd)
		}
		seen[cmd] = true
		tokens, hasTokens := entry["tokens"]
		errVal, hasError := entry["error"]
		switch {
		case len(entry) != 2 || hasTokens == hasError:
			t.Errorf("entry %d (%q): want exactly cmd plus one of tokens or error, got %d keys", i, cmd, len(entry))
		case hasError:
			errors++
			if string(errVal) != "true" {
				t.Errorf("entry %d (%q): error must be true, got %s", i, cmd, errVal)
			}
		default:
			clean++
			var list []string
			if string(tokens) == "null" || json.Unmarshal(tokens, &list) != nil {
				t.Errorf("entry %d (%q): tokens must be an array of strings, got %s", i, cmd, tokens)
			}
		}
	}
	if errors == 0 || clean == 0 {
		t.Errorf("corpus must carry both verdicts, got %d error and %d clean entries", errors, clean)
	}
}

// test_go_tokenizer_matches_reference_token_for_token: every corpus entry,
// token for token, with a clean parse reporting error=false.
func TestWtTokPortCorpusReplayMatchesPinnedAnswers(t *testing.T) {
	home, tmp := IsolatedHome(t, true), TempDir(t)
	for i, c := range wtTokPortLoad(t) {
		t.Run(fmt.Sprintf("%03d", i), func(t *testing.T) {
			diag := wtTokPortTokenize(t, home, tmp, c.Cmd)
			if diag.Error != c.IsError {
				t.Errorf("error verdict for %q: got %v, want %v", c.Cmd, diag.Error, c.IsError)
			}
			if !reflect.DeepEqual(*diag.Tokens, c.Tokens) {
				t.Errorf("tokens for %q: got %q, want %q", c.Cmd, *diag.Tokens, c.Tokens)
			}
		})
	}
}

// test_error_maps_to_fail_open_verdict: an unparsable command is an explicit
// error verdict with an empty token array, never a corrupted token stream.
func TestWtTokPortErrorMapsToFailOpenVerdict(t *testing.T) {
	home, tmp := IsolatedHome(t, true), TempDir(t)
	checked := 0
	for _, c := range wtTokPortLoad(t) {
		if !c.IsError {
			continue
		}
		checked++
		diag := wtTokPortTokenize(t, home, tmp, c.Cmd)
		if !diag.Error {
			t.Errorf("error case reported clean: %q", c.Cmd)
		}
		if len(*diag.Tokens) != 0 {
			t.Errorf("error case must yield no tokens: %q got %q", c.Cmd, *diag.Tokens)
		}
	}
	if checked == 0 {
		t.Fatal("corpus has no error cases to check")
	}
}

// ---- root propagation -------------------------------------------------------

func wtTokPortGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t.t", "-c", "commit.gpgsign=false"}, args...)
	out, err := exec.Command("git", full...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func wtTokPortEnv(home, tmp string, extra ...string) []string {
	return append([]string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + filepath.Join(tmp, "home"),
		"TMPDIR=" + tmp,
		"AI_SPECS_HOME=" + home,
		"AI_SPECS_NO_NETWORK=1",
		"LC_ALL=C",
		"LANG=C",
	}, extra...)
}

// wtTokPortExec runs the CLI in dir, which the caller picks so that the process
// cwd is never the project under test.
func wtTokPortExec(t *testing.T, dir string, env []string, stdin string, args ...string) Result {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
}

type wtTokPortRepo struct {
	base, main, wt, home, tmp string
}

// wtTokPortNewRepo is a main checkout plus a linked worktree on branch feat.
func wtTokPortNewRepo(t *testing.T) wtTokPortRepo {
	t.Helper()
	base := TempDir(t)
	main := filepath.Join(base, "base")
	mustMkdir(t, main)
	wtTokPortGit(t, main, "init", "-q")
	WriteFile(t, filepath.Join(main, "README.md"), "main checkout\n")
	wtTokPortGit(t, main, "add", "-A")
	wtTokPortGit(t, main, "commit", "-qm", "init")
	wtTokPortGit(t, main, "checkout", "-q", "-B", "main")
	wt := filepath.Join(base, "wt")
	wtTokPortGit(t, main, "worktree", "add", "-q", "-b", "feat", wt)
	mustMkdir(t, filepath.Join(base, "outside"))
	return wtTokPortRepo{base: base, main: main, wt: wt, home: IsolatedHome(t, true), tmp: TempDir(t)}
}

const wtTokPortManifest = "[project]\n" +
	"name = 'worktree-root-fixture'\n" +
	"subrepos = []\n\n" +
	"[agents]\n" +
	"enabled = ['claude']\n\n" +
	"[recipes.worktree-flow]\n" +
	"enabled = true\n\n" +
	"[recipes.worktree-flow.config]\n" +
	"gate_impl = 'auto'\n" +
	"gate_mode = 'always'\n"

var wtTokPortDerived = []string{
	"AGENTS.md",
	"ai-specs/.gitignore",
	"ai-specs/.ai-specs.lock",
	".claude/settings.json",
}

// wtTokPortInitAndSync inits the worktree, writes the manifest, then syncs with
// the process cwd in an unrelated directory: the explicit path is the root.
func (r wtTokPortRepo) initAndSync(t *testing.T) Result {
	t.Helper()
	env := wtTokPortEnv(r.home, r.tmp,
		"AI_SPECS_VENDOR_FIXTURE_ROOT="+filepath.Join(repoRoot, "tests", "fixtures", "kepano-obsidian-skills"))
	outside := filepath.Join(r.base, "outside")
	if res := wtTokPortExec(t, outside, env, "", "init", r.wt); res.Code != 0 {
		t.Fatalf("init exit %d\n%s%s", res.Code, res.Stdout, res.Stderr)
	}
	WriteFile(t, filepath.Join(r.wt, "ai-specs", "ai-specs.toml"), wtTokPortManifest)
	return wtTokPortExec(t, outside, env, "", "sync", r.wt)
}

func wtTokPortSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			rel, _ := filepath.Rel(root, path)
			out[rel] = ReadFile(t, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return out
}

func wtTokPortWantSyncOK(t *testing.T, res Result) {
	t.Helper()
	if res.Code != 0 {
		t.Fatalf("sync exit %d\nstdout:\n%s\nstderr:\n%s", res.Code, res.Stdout, res.Stderr)
	}
}

// test_sync_explicit_worktree_lands_derived_artifacts_only_in_worktree:
// the Git common root (the main checkout) stays byte-identical.
func TestWtTokPortSyncLandsDerivedArtifactsOnlyInWorktree(t *testing.T) {
	r := wtTokPortNewRepo(t)
	beforeMain := wtTokPortSnapshot(t, r.main)
	beforeWt := wtTokPortSnapshot(t, r.wt)
	wtTokPortWantSyncOK(t, r.initAndSync(t))

	for _, rel := range wtTokPortDerived {
		if info, err := os.Stat(filepath.Join(r.wt, rel)); err != nil || !info.Mode().IsRegular() {
			t.Errorf("missing derived artifact %s in worktree: %v", rel, err)
		}
	}
	afterWt := wtTokPortSnapshot(t, r.wt)
	if reflect.DeepEqual(afterWt, beforeWt) {
		t.Error("sync must have written derived artifacts into the worktree")
	}
	for rel, data := range beforeWt {
		if afterWt[rel] != data {
			t.Errorf("sync modified pre-existing worktree file %s", rel)
		}
	}
	if got := wtTokPortSnapshot(t, r.main); !reflect.DeepEqual(got, beforeMain) {
		t.Errorf("sync with an explicit worktree path touched the Git common root:\nbefore %v\nafter  %v", beforeMain, got)
	}
}

// test_sync_wires_the_cli_hook_and_builds_no_gate_binary
func TestWtTokPortSyncWiresCLIHookAndAcquiresNoGateBinary(t *testing.T) {
	r := wtTokPortNewRepo(t)
	wtTokPortWantSyncOK(t, r.initAndSync(t))

	if _, err := os.Lstat(filepath.Join(r.wt, "ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh")); !os.IsNotExist(err) {
		t.Errorf("the gate launcher is never materialized: %v", err)
	}
	settings := ReadFile(t, filepath.Join(r.wt, ".claude/settings.json"))
	for _, want := range []string{"worktree-gate --hook", "dist/ai-specs"} {
		if !strings.Contains(settings, want) {
			t.Errorf("settings.json lacks %q:\n%s", want, settings)
		}
	}
	if _, err := os.Lstat(filepath.Join(r.home, "cache", "bin", "worktree-gate")); !os.IsNotExist(err) {
		t.Errorf("sync must not acquire a separate gate binary: %v", err)
	}
}

// test_no_derived_artifact_escapes_into_git_common_root
func TestWtTokPortNoDerivedArtifactEscapesIntoCommonRoot(t *testing.T) {
	r := wtTokPortNewRepo(t)
	wtTokPortWantSyncOK(t, r.initAndSync(t))

	for _, rel := range wtTokPortDerived {
		if _, err := os.Lstat(filepath.Join(r.main, rel)); !os.IsNotExist(err) {
			t.Errorf("derived artifact %s leaked into the main checkout: %v", rel, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(r.main, "ai-specs")); !os.IsNotExist(err) {
		t.Errorf("sync must not bootstrap ai-specs/ into the main checkout: %v", err)
	}
}

func wtTokPortEvent(t *testing.T, filePath, cwd string) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"event":      "pre-tool-use",
		"tool_name":  "Write",
		"tool_input": map[string]string{"file_path": filePath},
		"cwd":        cwd,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func wtTokPortGateEnv(r wtTokPortRepo) []string {
	return append(wtTokPortEnv(r.home, r.tmp), "WORKTREE_GATE_PROTECTED=main development")
}

func wtTokPortGateArgs(extra ...string) []string {
	return append([]string{"worktree-gate", "--gate-mode", "always", "--gate-scope", "auto",
		"--repo-topology", "auto"}, extra...)
}

// test_event_cwd_worktree_allows: the candidate is relative, so the event cwd is
// the sole resolver; the process runs from the main checkout.
func TestWtTokPortEventCwdWorktreeAllows(t *testing.T) {
	r := wtTokPortNewRepo(t)
	res := wtTokPortExec(t, r.main, wtTokPortGateEnv(r), wtTokPortEvent(t, "f.txt", r.wt),
		wtTokPortGateArgs("--protected", "main development")...)
	if res.Code != 0 || res.Stderr != "" {
		t.Errorf("relative write with worktree event cwd must allow: exit %d stdout %q stderr %q", res.Code, res.Stdout, res.Stderr)
	}
}

// test_event_cwd_main_checkout_blocks: the opposite side, with the process
// running from the linked worktree.
func TestWtTokPortEventCwdMainCheckoutBlocks(t *testing.T) {
	r := wtTokPortNewRepo(t)
	res := wtTokPortExec(t, r.wt, wtTokPortGateEnv(r), wtTokPortEvent(t, "src.py", r.main),
		wtTokPortGateArgs("--protected", "main development")...)
	if res.Code != 2 {
		t.Errorf("relative write with main event cwd must block: exit %d stdout %q stderr %q", res.Code, res.Stdout, res.Stderr)
	}
	if !strings.Contains(res.Stderr, "protected branch") {
		t.Errorf("stderr lacks %q: %q", "protected branch", res.Stderr)
	}
}

// test_explain_echoes_event_cwd_verbatim
func TestWtTokPortExplainEchoesEventCwdVerbatim(t *testing.T) {
	r := wtTokPortNewRepo(t)
	res := wtTokPortExec(t, filepath.Join(r.base, "outside"), wtTokPortGateEnv(r),
		wtTokPortEvent(t, filepath.Join(r.main, "src.py"), r.main), wtTokPortGateArgs("--explain")...)
	if res.Code != 0 {
		t.Fatalf("--explain exit %d stderr %q", res.Code, res.Stderr)
	}
	var diag struct {
		Cwd      string `json:"cwd"`
		Decision string `json:"decision"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(res.Stdout)), &diag); err != nil {
		t.Fatalf("--explain stdout is not JSON: %v\n%s", err, res.Stdout)
	}
	if diag.Cwd != r.main {
		t.Errorf("the gate must propagate the event cwd verbatim, not the process cwd: got %q want %q", diag.Cwd, r.main)
	}
	if diag.Decision != "block" {
		t.Errorf("decision = %q, want block", diag.Decision)
	}
}

// ---- submodule request context ----------------------------------------------

type wtTokPortSuper struct {
	super, sub string
}

// wtTokPortNewSuper builds the absorbed file:// layout the central-root proof
// requires: a bare remote, then `submodule add file://<remote>`.
func wtTokPortNewSuper(t *testing.T) wtTokPortSuper {
	t.Helper()
	root := TempDir(t)
	source := filepath.Join(root, "api-source")
	mustMkdir(t, source)
	wtTokPortGit(t, source, "init", "-q")
	WriteFile(t, filepath.Join(source, "README.md"), "api\n")
	wtTokPortGit(t, source, "add", "-A")
	wtTokPortGit(t, source, "commit", "-qm", "init")
	wtTokPortGit(t, source, "checkout", "-q", "-B", "main")
	remote := filepath.Join(root, "remote.git")
	wtTokPortGit(t, root, "clone", "--bare", "-q", source, remote)

	super := filepath.Join(root, "super")
	mustMkdir(t, super)
	wtTokPortGit(t, super, "init", "-q")
	WriteFile(t, filepath.Join(super, "README.md"), "super\n")
	wtTokPortGit(t, super, "add", "-A")
	wtTokPortGit(t, super, "commit", "-qm", "init")
	wtTokPortGit(t, super, "-c", "protocol.file.allow=always", "submodule", "add", "-q", "file://"+remote, "apps/api")
	wtTokPortGit(t, super, "commit", "-qm", "add submodule")
	return wtTokPortSuper{super: super, sub: filepath.Join(super, "apps", "api")}
}

func wtTokPortCentralRoot(t *testing.T, cwd string) Result {
	t.Helper()
	return wtTokPortExec(t, cwd, []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C", "LANG=C"}, "",
		"worktree-gate", "--resolve-central-root")
}

// test_subrepo_cwd_resolves_subrepo_owner_and_super_planning_root: through the
// real CLI route; it is also the control that the fixture is a proven topology.
func TestWtTokPortSubrepoCwdResolvesSuperPlanningRoot(t *testing.T) {
	s := wtTokPortNewSuper(t)
	res := wtTokPortCentralRoot(t, s.sub)
	if res.Code != 0 {
		t.Fatalf("exit %d stderr %q", res.Code, res.Stderr)
	}
	var proof struct {
		CentralRoot string `json:"central_root"`
		Submodule   string `json:"submodule"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(res.Stdout)), &proof); err != nil {
		t.Fatalf("stdout is not one JSON object: %v\n%s", err, res.Stdout)
	}
	if proof.CentralRoot != s.super {
		t.Errorf("central_root = %q, want %q", proof.CentralRoot, s.super)
	}
	if proof.Submodule != "apps/api" {
		t.Errorf("submodule = %q, want apps/api", proof.Submodule)
	}
}

// test_git_dash_c_create_yields_subrepo_owned_worktree: this pins git's own
// ownership of a worktree created with `git -C <subrepo>`, which the planner
// relies on; no ai-specs code runs.
func TestWtTokPortGitDashCCreateYieldsSubrepoOwnedWorktree(t *testing.T) {
	s := wtTokPortNewSuper(t)
	dest := filepath.Join(s.super, ".worktrees", "apps-api-feat-x")
	wtTokPortGit(t, s.sub, "worktree", "add", "-q", "-b", "feat-x", dest, "main")
	if list := wtTokPortGit(t, s.sub, "worktree", "list"); !strings.Contains(list, dest) {
		t.Errorf("subrepo worktree list must register the linked worktree:\n%s", list)
	}
	if list := wtTokPortGit(t, s.super, "worktree", "list"); strings.Contains(list, dest) {
		t.Errorf("the linked worktree is owned by the submodule, not the superproject:\n%s", list)
	}
}

// test_superrepo_cwd_without_subrepo_hard_errors_before_any_create: fails closed
// (exit 1, "unproven") and leaves the worktree list untouched.
func TestWtTokPortSuperrepoCwdWithoutSubrepoHardErrors(t *testing.T) {
	s := wtTokPortNewSuper(t)
	before := wtTokPortGit(t, s.super, "worktree", "list")
	res := wtTokPortCentralRoot(t, s.super)
	if res.Code != 1 {
		t.Errorf("exit %d, want 1; stdout %q stderr %q", res.Code, res.Stdout, res.Stderr)
	}
	if !strings.Contains(res.Stderr, "unproven") {
		t.Errorf("stderr lacks %q: %q", "unproven", res.Stderr)
	}
	if res.Stdout != "" {
		t.Errorf("a hard error must not emit a proof: %q", res.Stdout)
	}
	if after := wtTokPortGit(t, s.super, "worktree", "list"); after != before {
		t.Errorf("hard error must precede any git worktree add:\nbefore %q\nafter  %q", before, after)
	}
}

// test_superrepo_cwd_with_explicit_subrepo_keeps_super_planning_root: the
// Python name overstated it. No CLI verb exposes resolve_request_context, so
// this pins only the git facts that path consumes (recorded gap, program S7).
func TestWtTokPortSuperrepoGitFactsForExplicitSubrepo(t *testing.T) {
	s := wtTokPortNewSuper(t)
	top := strings.TrimSpace(wtTokPortGit(t, s.super, "rev-parse", "--show-toplevel"))
	if top != s.super {
		t.Errorf("toplevel = %q, want %q", top, s.super)
	}
	entries := wtTokPortGit(t, s.super, "config", "-f", ".gitmodules", "--get-regexp", `submodule\..*\.path`)
	if !strings.Contains(entries, "apps/api") {
		t.Errorf(".gitmodules does not register apps/api:\n%s", entries)
	}
	status := strings.TrimSpace(wtTokPortGit(t, s.super, "submodule", "status", "--", "apps/api"))
	if status == "" {
		t.Error("apps/api must be an initialized submodule")
	}
	if strings.HasPrefix(status, "-") {
		t.Errorf("apps/api must be initialized, not just registered: %q", status)
	}
}
