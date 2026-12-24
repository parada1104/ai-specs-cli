package sync

// Contract tests for the native sync-agent fan-out port (epic [Go 07.S15]).
//
// The oracle is lib/sync-agent.sh at the frozen revision: its source-structure
// facts (the two cd line numbers and the usage heredoc) live in the frozen
// bundle testdata/sync_agent_sh_golden.json (lib/sync-agent.sh @ fba37a4, blob
// 9c6c4133), and the platform.sh matrix reads the frozen bundle
// testdata/platform_sh_golden.json (lib/_internal/platform.sh @ f798526, blob
// c03817f1). No test reads lib/ live, so deleting the shell tree cannot turn a
// pin into a silent skip. The behavioral semantics (symlink kinds, refusals,
// D3/D22/D24, banner/footer framing) are pinned through the same entry points
// the CLI route uses.
// Python-dependent paths (standalone target resolution, the materialize
// seams) are gated on python3 like the rest of the port's differentials.

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"ai-specs.dev/ai-specs/internal/projectcache"
)

// ── Source-structure pins ─────────────────────────────────────────────────

// syncAgentShGoldenFile is the frozen oracle for the source-structure facts of
// lib/sync-agent.sh at base fba37a4 (git blob 9c6c4133): the two cd statements
// with the 1-based line bash reports, and the byte-exact usage heredoc body.
// The shell file is deleted in PR4b, so the facts the pins consume live here.
const syncAgentShGoldenFile = "sync_agent_sh_golden.json"

// syncAgentShGoldenPinNames is the hard-coded identity inventory of the frozen
// sync-agent.sh bundle: the two cd statements and the usage heredoc.
var syncAgentShGoldenPinNames = []string{
	"cd_line_target", "cd_line_source", "usage_heredoc",
}

// syncAgentShGoldenPin is one frozen fact: a cd statement with its line, or
// the usage heredoc body.
type syncAgentShGoldenPin struct {
	Name   string `json:"name"`
	Needle string `json:"needle,omitempty"`
	Line   int    `json:"line,omitempty"`
	Text   string `json:"text,omitempty"`
}

// carriesItsOwnPayload says whether the pin holds the facts its name promises:
// a cd pin freezes its statement and line, the usage pin the heredoc body.
func (p syncAgentShGoldenPin) carriesItsOwnPayload() bool {
	if p.Name == "usage_heredoc" {
		return p.Text != "" && p.Needle == "" && p.Line == 0
	}
	return p.Needle != "" && p.Line > 0 && p.Text == ""
}

// syncAgentShGolden is the shape of the frozen bundle.
type syncAgentShGolden struct {
	Oracle map[string]string      `json:"oracle"`
	Pins   []syncAgentShGoldenPin `json:"pins"`
}

// loadSyncAgentShGolden validates the frozen oracle's metadata and pin
// inventory before any comparison runs, then indexes the pins by name. A
// missing bundle fails; it never skips.
func loadSyncAgentShGolden(t *testing.T) map[string]syncAgentShGoldenPin {
	t.Helper()
	raw := readGoldenBundle(t, syncAgentShGoldenFile)
	for _, leak := range []string{"/Users/", "/private/", "/var/folders"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("frozen oracle %s leaks the host path segment %q", syncAgentShGoldenFile, leak)
		}
	}
	var bundle syncAgentShGolden
	if err := json.Unmarshal(raw, &bundle); err != nil {
		t.Fatalf("parse frozen oracle %s: %v", syncAgentShGoldenFile, err)
	}
	for _, key := range []string{"source", "blob", "base", "driver", "note"} {
		if bundle.Oracle[key] == "" {
			t.Fatalf("frozen oracle %s carries no %s metadata", syncAgentShGoldenFile, key)
		}
	}
	if bundle.Oracle["source"] != "lib/sync-agent.sh" {
		t.Fatalf("frozen oracle %s names source %q, want lib/sync-agent.sh", syncAgentShGoldenFile, bundle.Oracle["source"])
	}
	names := make([]string, len(bundle.Pins))
	for i, pin := range bundle.Pins {
		names[i] = pin.Name
	}
	validateGoldenIdentity(t, "sync-agent.sh", names, syncAgentShGoldenPinNames)
	pins := make(map[string]syncAgentShGoldenPin, len(bundle.Pins))
	for _, pin := range bundle.Pins {
		// A record missing its own payload is a capture mistake, not an oracle.
		if !pin.carriesItsOwnPayload() {
			t.Fatalf("frozen pin %q carries the wrong payload shape", pin.Name)
		}
		pins[pin.Name] = pin
	}
	return pins
}

// TestSyncAgentCDLineMatchesShellSource pins the two cd line numbers bash
// reports in its failing-cd diagnostic (lib/sync-agent.sh:108/:110).
func TestSyncAgentCDLineMatchesShellSource(t *testing.T) {
	pins := loadSyncAgentShGolden(t)
	for _, tc := range []struct {
		name string
		pin  int
	}{
		{"cd_line_target", syncAgentCDLineTarget},
		{"cd_line_source", syncAgentCDLineSource},
	} {
		frozen := pins[tc.name]
		if frozen.Line != tc.pin {
			t.Errorf("%s: pinned line %d, but the frozen lib/sync-agent.sh:%d carries %s", tc.name, tc.pin, frozen.Line, frozen.Needle)
		}
	}
}

// TestSyncAgentUsageMatchesShellHeredoc pins the byte-exact usage() body to
// the quoted heredoc in lib/sync-agent.sh.
func TestSyncAgentUsageMatchesShellHeredoc(t *testing.T) {
	pin := loadSyncAgentShGolden(t)["usage_heredoc"]
	if syncAgentUsage != pin.Text {
		t.Errorf("syncAgentUsage drifts from the frozen lib/sync-agent.sh heredoc\n--- pinned heredoc ---\n%s--- go constant ---\n%s", pin.Text, syncAgentUsage)
	}
}

// ── Flag parsing ──────────────────────────────────────────────────────────

func TestParseAgentFlagsHelpPrintsUsageAndStops(t *testing.T) {
	for _, flag := range []string{"-h", "--help"} {
		var out, errOut bytes.Buffer
		_, code, done := parseAgentFlags([]string{flag}, &out, &errOut)
		if !done || code != 0 {
			t.Errorf("%s: done=%v code=%d, want done=true code=0", flag, done, code)
		}
		if out.String() != syncAgentUsage {
			t.Errorf("%s: stdout drifts from usage", flag)
		}
		if errOut.Len() != 0 {
			t.Errorf("%s: stderr = %q, want empty", flag, errOut.String())
		}
	}
}

func TestParseAgentFlagsUnknownFlagIsExit2(t *testing.T) {
	var out, errOut bytes.Buffer
	_, code, done := parseAgentFlags([]string{"--agentx"}, &out, &errOut)
	if !done || code != 2 {
		t.Errorf("done=%v code=%d, want done=true code=2", done, code)
	}
	want := "ERROR: unknown flag: --agentx\nRun 'ai-specs sync-agent --help' for usage.\n"
	if errOut.String() != want {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
}

func TestParseAgentFlagsSecondPositionalIsExit2(t *testing.T) {
	var out, errOut bytes.Buffer
	opts, code, done := parseAgentFlags([]string{"a", "b"}, &out, &errOut)
	if !done || code != 2 {
		t.Errorf("done=%v code=%d, want done=true code=2", done, code)
	}
	if opts.target != "a" {
		t.Errorf("target = %q, want %q", opts.target, "a")
	}
	want := "ERROR: unexpected positional argument: b\n"
	if errOut.String() != want {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
}

func TestParseAgentFlagsAcceptsEveryDocumentedFlag(t *testing.T) {
	var out, errOut bytes.Buffer
	opts, code, done := parseAgentFlags([]string{
		"--source-root", "/r", "--target", "/t", "--recipe-mcp", "/m",
		"--resolved-config", "/c", "--resolved-hooks", "/h", "--adopt-brief",
		"--all", "--cursor", "--omp", "--verbose",
	}, &out, &errOut)
	if done || code != 0 {
		t.Fatalf("done=%v code=%d, want false/0", done, code)
	}
	if opts.sourceRoot != "/r" || !opts.explicitSourceRoot {
		t.Errorf("sourceRoot = %q explicit=%v, want /r true", opts.sourceRoot, opts.explicitSourceRoot)
	}
	if opts.target != "/t" || !opts.explicitTarget {
		t.Errorf("target = %q explicit=%v, want /t true", opts.target, opts.explicitTarget)
	}
	if opts.recipeMCP != "/m" || opts.resolvedConfig != "/c" || opts.resolvedHooks != "/h" {
		t.Errorf("seam paths not recorded: %+v", opts)
	}
	if !opts.adoptBrief || !opts.selectAll || !opts.verbose {
		t.Errorf("boolean flags not recorded: %+v", opts)
	}
	if strings.Join(opts.selected, ",") != "cursor,omp" {
		t.Errorf("selected = %v, want [cursor omp]", opts.selected)
	}
}

// TestParseAgentFlagsPositionalAfterTargetIsExit2 pins the shell's
// second-positional guard: --target already fills TARGET_PATH, so a
// positional after it is rejected (lib/sync-agent.sh:96-101).
func TestParseAgentFlagsPositionalAfterTargetIsExit2(t *testing.T) {
	var out, errOut bytes.Buffer
	opts, code, done := parseAgentFlags([]string{"--target", "/t", "/p"}, &out, &errOut)
	if !done || code != 2 {
		t.Fatalf("done=%v code=%d, want done=true code=2", done, code)
	}
	if opts.target != "/t" {
		t.Errorf("target = %q, want /t", opts.target)
	}
	want := "ERROR: unexpected positional argument: /p\n"
	if errOut.String() != want {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
}

func TestParseAgentFlagsDashDashStopsParsing(t *testing.T) {
	var out, errOut bytes.Buffer
	opts, _, done := parseAgentFlags([]string{"proj", "--", "--all"}, &out, &errOut)
	if done {
		t.Errorf("done = true, want false")
	}
	if opts.target != "proj" || opts.selectAll {
		t.Errorf("opts = %+v, want target=proj selectAll=false", opts)
	}
}

// TestParseAgentFlagsFlagLastDiesSilently pins the shell's shift failure: a
// value-taking flag as the LAST argument makes `shift 2` fail under set -e
// (rc 1, no output, no writes — lib/sync-agent.sh:66-70; measured rc=1 with
// empty stderr). Reproducing it as an empty value instead would trigger
// writes where the oracle refuses (D20 defect class).
func TestParseAgentFlagsFlagLastDiesSilently(t *testing.T) {
	for _, flag := range []string{"--target", "--source-root", "--recipe-mcp", "--resolved-config", "--resolved-hooks"} {
		var out, errOut bytes.Buffer
		_, code, done := parseAgentFlags([]string{flag}, &out, &errOut)
		if !done || code != 1 {
			t.Errorf("%s: done=%v code=%d, want done=true code=1", flag, done, code)
		}
		if out.Len() != 0 || errOut.Len() != 0 {
			t.Errorf("%s: output not empty: stdout=%q stderr=%q", flag, out.String(), errOut.String())
		}
	}
}

// TestReadEnabledAgentsNormalizesLikeTomlRead pins the toml-read.py
// normalization (_normalize_string_list): keep only stripped non-empty
// strings; non-string items are DROPPED, not repr'd (lib/_internal/toml-read.py:47-58).
func TestReadEnabledAgentsNormalizesLikeTomlRead(t *testing.T) {
	root := t.TempDir()
	manifest := filepath.Join(root, "ai-specs", "ai-specs.toml")
	if err := os.MkdirAll(filepath.Dir(manifest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte("[project]\nname = 't'\n\n[agents]\nenabled = [' claude', 'pi ', 1, true, '']\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, rc := readEnabledAgents(manifest, io.Discard)
	if rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	want := []string{"claude", "pi"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("enabled = %q, want %q (toml-read drops non-strings and strips)", got, want)
	}
}

// ── Platform matrix ───────────────────────────────────────────────────────

// platformShGoldenFile is the frozen oracle for the per-agent case blocks of
// lib/_internal/platform.sh at base f798526 (git blob c03817f1, captured with
// the splitter `(?m)^        (\w+)\)$`, one record per block in source order).
// The live shell file is gone, so the blocks the matrix test consumes live here.
const platformShGoldenFile = "platform_sh_golden.json"

// platformShGoldenNames is the hard-coded identity inventory of the frozen
// platform.sh bundle: the agent case blocks in source order.
var platformShGoldenNames = []string{
	"claude", "cursor", "opencode", "codex", "copilot", "gemini", "pi", "omp", "antigravity",
}

// platformShGoldenCase is one frozen agent case block, verbatim.
type platformShGoldenCase struct {
	Agent string `json:"agent"`
	Block string `json:"block"`
}

// platformShGolden is the shape of the frozen bundle.
type platformShGolden struct {
	Oracle map[string]string      `json:"oracle"`
	Cases  []platformShGoldenCase `json:"cases"`
}

// loadPlatformShGolden validates the frozen oracle's metadata and agent
// inventory before any comparison runs, then indexes the blocks by agent. A
// missing bundle fails; it never skips.
func loadPlatformShGolden(t *testing.T) map[string]string {
	t.Helper()
	raw := readGoldenBundle(t, platformShGoldenFile)
	for _, leak := range []string{"/Users/", "/private/", "/var/folders"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("frozen oracle %s leaks the host path segment %q", platformShGoldenFile, leak)
		}
	}
	var bundle platformShGolden
	if err := json.Unmarshal(raw, &bundle); err != nil {
		t.Fatalf("parse frozen oracle %s: %v", platformShGoldenFile, err)
	}
	for _, key := range []string{"source", "blob", "base", "driver", "note"} {
		if bundle.Oracle[key] == "" {
			t.Fatalf("frozen oracle %s carries no %s metadata", platformShGoldenFile, key)
		}
	}
	if bundle.Oracle["source"] != "lib/_internal/platform.sh" {
		t.Fatalf("frozen oracle %s names source %q, want lib/_internal/platform.sh", platformShGoldenFile, bundle.Oracle["source"])
	}
	names := make([]string, len(bundle.Cases))
	for i, rec := range bundle.Cases {
		names[i] = rec.Agent
	}
	validateGoldenIdentity(t, "platform.sh", names, platformShGoldenNames)
	blocks := make(map[string]string, len(bundle.Cases))
	for _, rec := range bundle.Cases {
		// A frozen block runs from the end of its own agent line to the start of
		// the next one; every block carries its own field echoes, so a capture
		// sliced on the wrong boundaries fails here.
		if !strings.Contains(rec.Block, `instructions_path)`) {
			t.Fatalf("frozen case %q block carries no field echoes", rec.Agent)
		}
		blocks[rec.Agent] = rec.Block
	}
	return blocks
}

// TestAgentPlatformMatchesPlatformSh pins every agent × field value against
// the Go table. Drift in the shell matrix must fail here instead of silently
// breaking the fan-out.
func TestAgentPlatformMatchesPlatformSh(t *testing.T) {
	blocks := loadPlatformShGolden(t)
	fields := []string{
		"instructions_path", "skills_dir", "mcp_config_path", "mcp_key",
		"native", "commands_dir", "runtime_hooks_target",
	}
	for agent, block := range blocks {
		for _, field := range fields {
			re := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(field) + `\)\s*echo "([^"]*)"`)
			m := re.FindStringSubmatch(block)
			if m == nil {
				t.Errorf("agent %s: field %s not found in its platform.sh block", agent, field)
				continue
			}
			got, ok := platformGet(agent, field)
			if !ok {
				t.Errorf("agent %s: platformGet(%q) unknown", agent, field)
				continue
			}
			if got != m[1] {
				t.Errorf("agent %s field %s: go = %q, platform.sh = %q", agent, field, got, m[1])
			}
		}
	}
}

// TestAgentPlatformCoversEightAgents pins the agent set (selection order
// comes from the manifest/flags, not from the table).
func TestAgentPlatformCoversEightAgents(t *testing.T) {
	want := []string{"claude", "cursor", "opencode", "codex", "copilot", "gemini", "pi", "omp", "antigravity"}
	if len(agentPlatformMatrix) != len(want) {
		t.Fatalf("matrix has %d agents, want %d", len(agentPlatformMatrix), len(want))
	}
	for _, a := range want {
		if _, ok := platformGet(a, "native"); !ok {
			t.Errorf("agent %q missing from the matrix", a)
		}
	}
	if _, ok := platformGet("warp", "native"); ok {
		t.Errorf("unknown agent accepted by the matrix")
	}
}

// ── Symlink helpers ───────────────────────────────────────────────────────

func TestMakeRelativeSymlinkCreatesRelativeLink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "AGENTS.md")
	if err := os.WriteFile(target, []byte("# brief\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, ".omp", "AGENTS.md")
	var out, errOut bytes.Buffer
	if rc, _, _ := makeRelativeSymlinkWithRefusal(root, target, link, &out, &errOut); rc != 0 {
		t.Fatalf("rc = %d, stderr=%s", rc, errOut.String())
	}
	if got, err := os.Readlink(link); err != nil || got != "../AGENTS.md" {
		t.Fatalf("link target = %q (%v), want ../AGENTS.md", got, err)
	}
	if out.String() != "    ✓ symlink created "+link+" → ../AGENTS.md\n" {
		t.Errorf("stdout = %q", out.String())
	}
}

// TestMirrorDirectoryReadOnlySource pins cp -R's mode application order: a
// read-only SOURCE directory still mirrors (cp writes children first and
// applies the source mode afterwards; measured rc=0 with dest 0555 and its
// contents present).
func TestMirrorDirectoryReadOnlySource(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "cache", "resolved-skills")
	if err := os.MkdirAll(filepath.Join(src, "skill-a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "skill-a", "SKILL.md"), []byte("# a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(src, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(src, 0o755) })
	dest := filepath.Join(base, "proj", "ai-specs", "skills")
	// The mirrored destination ends read-only (cp semantics); make it
	// removable again before the TempDir cleanup runs.
	t.Cleanup(func() {
		filepath.WalkDir(dest, func(p string, d os.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				os.Chmod(p, 0o755)
			}
			return nil
		})
	})
	var errOut bytes.Buffer
	if rc := mirrorDirectory(base, src, dest, &errOut); rc != 0 {
		t.Fatalf("rc = %d, stderr=%s", rc, errOut.String())
	}
	data, err := os.ReadFile(filepath.Join(dest, "skill-a", "SKILL.md"))
	if err != nil || string(data) != "# a\n" {
		t.Fatalf("mirrored content missing: %q %v", data, err)
	}
	if info, err := os.Stat(dest); err != nil || info.Mode().Perm() != 0o555 {
		t.Errorf("dest mode = %v, want 0555 (cp applies the source mode)", info.Mode().Perm())
	}
}

func TestMakeRelativeSymlinkIdempotent(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "AGENTS.md")
	if err := os.WriteFile(target, []byte("# brief\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "CLAUDE.md")
	var out bytes.Buffer
	if rc, _, _ := makeRelativeSymlinkWithRefusal(root, target, link, &out, io.Discard); rc != 0 {
		t.Fatalf("first rc = %d", rc)
	}
	out.Reset()
	if rc, _, created := makeRelativeSymlinkWithRefusal(root, target, link, &out, io.Discard); rc != 0 {
		t.Fatalf("second rc = %d", rc)
	} else if created {
		t.Fatal("an existing matching link must not be reported as created")
	}
	if out.String() != "    · symlink ok      "+link+" → AGENTS.md\n" {
		t.Errorf("stdout = %q", out.String())
	}
}

func TestMakeRelativeSymlinkRefusesNonSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "AGENTS.md")
	if err := os.WriteFile(target, []byte("# brief\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "CLAUDE.md")
	if err := os.WriteFile(link, []byte("manual file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if rc, refused, _ := makeRelativeSymlinkWithRefusal(root, target, link, &out, &errOut); rc != 1 || !refused {
		t.Fatalf("rc = %d, want 1", rc)
	}
	if errOut.String() != "    ✗ refuse to overwrite non-symlink: "+link+"\n" {
		t.Errorf("stderr = %q", errOut.String())
	}
	if data, err := os.ReadFile(link); err != nil || string(data) != "manual file\n" {
		t.Errorf("occupied file was modified: %q %v", data, err)
	}
}

// TestMakeRelativeSymlinkOsFailureContinues pins the shell's errexit-off
// behavior inside sync_one_agent: mkdir/ln failures print the coreutils-style
// error, the helper still echoes `✓ symlink created` and returns 0
// (lib/sync-agent.sh:318-355 have no `|| return`; measured rc=0 with the
// failure lines on stderr and the ✓ line on stdout).
// TestMakeRelativeSymlinkOsFailureContinues pins the shell's errexit-off
// behavior inside sync_one_agent: mkdir/ln failures print the coreutils-style
// error, the helper still echoes `✓ symlink created` and returns 0
// (lib/sync-agent.sh:318-355 have no `|| return`; measured rc=0 with the
// failure lines on stderr and the ✓ line on stdout). Both measured mkdir -p
// shapes are pinned: an existing non-directory LEAF is `File exists`
// (measured: `mkdir: o1/file: File exists`), an INTERMEDIATE component is
// `Not a directory` (measured: `mkdir: o1/file: Not a directory` for a deeper
// argument); ln prints only the linkpath (measured: `ln: .pi/skills: Not a
// directory`).
func TestMakeRelativeSymlinkOsFailureContinues(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "AGENTS.md")
	if err := os.WriteFile(target, []byte("# brief\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Leaf shape (omp agent instructions): .omp is a regular file, so
	// mkdir -p <root>/.omp reports File exists and ln -s ... .omp/AGENTS.md
	// reports Not a directory; the helper still echoes ✓ and returns 0.
	if err := os.WriteFile(filepath.Join(root, ".omp"), []byte("occupied\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, ".omp", "AGENTS.md")
	var out, errOut bytes.Buffer
	if rc, _, _ := makeRelativeSymlinkWithRefusal(root, target, link, &out, &errOut); rc != 0 {
		t.Fatalf("rc = %d, want 0 (the shell continues after mkdir/ln failures)", rc)
	}
	if !strings.Contains(errOut.String(), "mkdir: "+filepath.Join(root, ".omp")+": File exists\n") {
		t.Errorf("stderr missing coreutils mkdir line: %q", errOut.String())
	}
	if !strings.Contains(errOut.String(), "ln: "+link+": Not a directory\n") {
		t.Errorf("stderr missing coreutils ln line: %q", errOut.String())
	}
	if out.String() != "    ✓ symlink created "+link+" → ../AGENTS.md\n" {
		t.Errorf("stdout = %q (the ✓ line must still be emitted)", out.String())
	}

	// Pi-agent skills shape (measured oracle bytes: mkdir -p <root>/.pi —
	// the linkDir IS the occupied leaf — reports File exists; ln reports
	// the linkpath with Not a directory).
	root2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(root2, ".pi"), []byte("occupied\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	skillsLink := filepath.Join(root2, ".pi", "skills")
	var out2, errOut2 bytes.Buffer
	if rc, _ := makeSkillsSymlink(root2, target, skillsLink, &out2, &errOut2); rc != 0 {
		t.Fatalf("rc = %d, want 0", rc)
	}
	if !strings.Contains(errOut2.String(), "mkdir: "+filepath.Join(root2, ".pi")+": File exists\n") {
		t.Errorf("stderr2 missing mkdir line: %q", errOut2.String())
	}
	if !strings.Contains(errOut2.String(), "ln: "+skillsLink+": Not a directory\n") {
		t.Errorf("stderr2 missing ln line: %q", errOut2.String())
	}
	if !strings.Contains(out2.String(), "    ✓ symlink created "+skillsLink+" → ") {
		t.Errorf("stdout2 = %q", out2.String())
	}
}

// TestMkdirPMirrorShapes pins mkdirPMirror's two measured `mkdir -p` shapes
// directly: an existing non-directory LEAF is File exists, an INTERMEDIATE
// component is Not a directory (measured on this platform's BSD mkdir).
func TestMkdirPMirrorShapes(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var errOut bytes.Buffer
	err := mkdirPMirror(filepath.Join(root, "file"))
	if err == nil {
		t.Fatal("leaf case: want an error")
	}
	printChildErr(&errOut, "mkdir", err)
	if !strings.Contains(errOut.String(), "mkdir: "+filepath.Join(root, "file")+": File exists\n") {
		t.Errorf("leaf: %q", errOut.String())
	}
	errOut.Reset()
	err = mkdirPMirror(filepath.Join(root, "file", "sub"))
	if err == nil {
		t.Fatal("intermediate case: want an error")
	}
	printChildErr(&errOut, "mkdir", err)
	if !strings.Contains(errOut.String(), "mkdir: "+filepath.Join(root, "file")+": Not a directory\n") {
		t.Errorf("intermediate: %q", errOut.String())
	}
	// A symlink to a directory counts as a directory, like mkdir -p.
	if err := os.MkdirAll(filepath.Join(root, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := mkdirPMirror(filepath.Join(root, "link", "inside")); err != nil {
		t.Errorf("symlink-to-dir: unexpected error %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "real", "inside")); err != nil {
		t.Errorf("directory not created through the symlink: %v", err)
	}
}

func TestMakeSkillsSymlinkUsesAbsoluteRealpathTarget(t *testing.T) {
	// The cache dir sits behind a symlink to prove the target is realpath'd
	// (os.path.realpath resolves /var → /private/var on this platform).
	base := t.TempDir()
	realCache := filepath.Join(base, "real-cache")
	if err := os.MkdirAll(realCache, 0o755); err != nil {
		t.Fatal(err)
	}
	linkHome := filepath.Join(base, "link-home")
	if err := os.Symlink(realCache, linkHome); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(linkHome, "resolved-skills")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	want := projectcache.ResolvePath(source)
	project := t.TempDir()
	link := filepath.Join(project, ".claude", "skills")
	var out, errOut bytes.Buffer
	if rc, _ := makeSkillsSymlink(project, source, link, &out, &errOut); rc != 0 {
		t.Fatalf("rc = %d, stderr=%s", rc, errOut.String())
	}
	got, err := os.Readlink(link)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("link target = %q, want the realpath %q", got, want)
	}
	if out.String() != "    ✓ symlink created "+link+" → "+want+"\n" {
		t.Errorf("stdout = %q", out.String())
	}
}

// ── sync_one_agent semantics ──────────────────────────────────────────────

// newAgentRun builds a minimal single-agent run against a temp project: a
// manifest enabling claude, an AGENTS.md, cache-shaped source dirs, and no
// recipe-mcp/hooks unless the caller overrides them. No python3 is needed:
// every step the body reaches is a native port.
func newAgentRun(t *testing.T, project string) *agentRun {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(project, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(project, "ai-specs", "ai-specs.toml")
	if err := os.WriteFile(manifest, []byte("[project]\nname = 't'\n\n[agents]\nenabled = ['claude']\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "AGENTS.md"), []byte("# brief\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	skills := filepath.Join(project, "cache", "resolved-skills")
	commands := filepath.Join(project, "cache", "merged-commands")
	for _, dir := range []string{filepath.Join(skills, "demo"), commands} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(skills, "demo", "SKILL.md"), []byte("# demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(commands, "demo.md"), []byte("# demo command\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return &agentRun{
		r:                 &runner{home: project, env: childEnv(project)},
		sourceRoot:        project,
		targetPath:        project,
		tomlPath:          manifest,
		skillsSource:      skills,
		commandsSource:    commands,
		resolvedSkillsDir: skills,
		mergedCommandsDir: commands,
		enabledAgents:     []string{"claude"},
	}
}

func TestSyncOneAgentUnknownAgentIsCountedForFinalFailure(t *testing.T) {
	run := newAgentRun(t, t.TempDir())
	var out, errOut bytes.Buffer
	if rc := run.syncOneAgent("warp", &out, &errOut); rc != 0 {
		t.Fatalf("rc = %d, want 0 (the loop goes on with the remaining agents)", rc)
	}
	if errOut.String() != "  ✗ unknown agent: warp\n" {
		t.Errorf("stderr = %q", errOut.String())
	}
	if run.unknownAgents != 1 {
		t.Errorf("unknownAgents = %d, want 1 (the run must end nonzero)", run.unknownAgents)
	}
}

func TestReadEnabledAgentsRejectsNonList(t *testing.T) {
	manifest := filepath.Join(t.TempDir(), "ai-specs.toml")
	if err := os.WriteFile(manifest, []byte("[project]\nname = 't'\n\n[agents]\nenabled = \"claude\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var errOut bytes.Buffer
	if _, rc := readEnabledAgents(manifest, &errOut); rc != 1 {
		t.Fatalf("rc = %d, want 1", rc)
	}
	if !strings.Contains(errOut.String(), "[agents].enabled must be a list") {
		t.Errorf("stderr = %q", errOut.String())
	}
}

func TestRequireProjectTable(t *testing.T) {
	dir := t.TempDir()
	for body, want := range map[string]int{"": 1, "[agents]\nenabled = []\n": 1, "[project]\nname = 't'\n": 0} {
		path := filepath.Join(dir, "m.toml")
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		var errOut bytes.Buffer
		if rc := requireProjectTable(path, &errOut); rc != want {
			t.Errorf("manifest %q: rc = %d, want %d (stderr %q)", body, rc, want, errOut.String())
		}
	}
}

func TestSyncOneAgentNotEnabledWarnsAndSyncs(t *testing.T) {
	run := newAgentRun(t, t.TempDir())
	var out, errOut bytes.Buffer
	if rc := run.syncOneAgent("cursor", &out, &errOut); rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	if !strings.HasPrefix(out.String(), "  ! cursor not in [agents].enabled — syncing anyway\n") {
		t.Errorf("stdout = %q", out.String())
	}
	if _, err := os.Readlink(filepath.Join(run.targetPath, ".cursor", "skills")); err != nil {
		t.Errorf("cursor skills link not created: %v", err)
	}
}

func TestRunBodyBlockedInstructionsContinueOtherAgents(t *testing.T) {
	for _, tc := range []struct {
		agents []string
		files  map[string]string
	}{
		{agents: []string{"claude", "pi"}, files: map[string]string{"CLAUDE.md": "manual claude\n"}},
		{agents: []string{"claude", "gemini"}, files: map[string]string{
			"CLAUDE.md": "manual claude\n",
			"GEMINI.md": "manual gemini\n",
		}},
	} {
		run := newAgentRun(t, t.TempDir())
		run.enabledAgents = tc.agents
		manifest := "[project]\nname = 't'\n\n[agents]\nenabled = ['" + strings.Join(tc.agents, "', '") + "']\n"
		if err := os.WriteFile(run.tomlPath, []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		for path, content := range tc.files {
			if err := os.WriteFile(filepath.Join(run.targetPath, path), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}

		var out, errOut bytes.Buffer
		run.out, run.errW = &out, &errOut
		if rc := run.runBody(); rc != 1 {
			t.Errorf("agents %v: rc = %d, want 1; stdout=%q stderr=%q", tc.agents, rc, out.String(), errOut.String())
		}
		for path, want := range tc.files {
			if got, err := os.ReadFile(filepath.Join(run.targetPath, path)); err != nil || string(got) != want {
				t.Errorf("agents %v: %s changed: %q (%v)", tc.agents, path, got, err)
			}
		}
		blockedAgents := "claude"
		blockedCount := 1
		if len(tc.agents) == 2 && tc.agents[1] == "gemini" {
			blockedAgents = "claude,gemini"
			blockedCount = 2
		}
		for path := range tc.files {
			refusal := "    ✗ refuse to overwrite non-symlink: " + filepath.Join(run.targetPath, path) + "\n"
			if !strings.Contains(errOut.String(), refusal) {
				t.Errorf("agents %v: refusal missing for %s: %q", tc.agents, path, errOut.String())
			}
		}
		if len(tc.agents) == 2 && tc.agents[1] == "pi" {
			if _, err := os.Readlink(filepath.Join(run.targetPath, ".pi", "skills")); err != nil {
				t.Errorf("pi skills link not created after claude refusal: %v", err)
			}
		} else {
			if _, err := os.Readlink(filepath.Join(run.targetPath, ".claude", "skills")); err == nil {
				t.Errorf("claude later steps ran after its instructions refusal")
			}
			if _, err := os.Readlink(filepath.Join(run.targetPath, ".gemini", "skills")); err == nil {
				t.Errorf("gemini later steps ran after its instructions refusal")
			}
		}
		if !strings.Contains(errOut.String(), "    → move its lines to AGENTS.md, delete it, then run ai-specs sync (step 6 of ai-specs guide init)\n") {
			t.Errorf("agents %v: remediation hint missing: %q", tc.agents, errOut.String())
		}
		if !strings.Contains(errOut.String(), "ERROR: "+strconv.Itoa(blockedCount)+" agent instruction file(s) were left untouched ("+blockedAgents+"); the other agents were synced.\n") {
			t.Errorf("agents %v: blocked summary missing: %q", tc.agents, errOut.String())
		}
		if strings.Contains(out.String(), "✓ sync-agent complete") {
			t.Errorf("agents %v: success footer printed after blocked instruction file", tc.agents)
		}
	}
}

func TestSyncOneAgentClaudeFullFanout(t *testing.T) {
	run := newAgentRun(t, t.TempDir())
	var out, errOut bytes.Buffer
	if rc := run.syncOneAgent("claude", &out, &errOut); rc != 0 {
		t.Fatalf("rc = %d, stderr=%s", rc, errOut.String())
	}
	// Instructions link is RELATIVE.
	if got, _ := os.Readlink(filepath.Join(run.targetPath, "CLAUDE.md")); got != "AGENTS.md" {
		t.Errorf("CLAUDE.md link = %q, want AGENTS.md", got)
	}
	// Skills link is ABSOLUTE into the cache (realpath'd).
	if got, _ := os.Readlink(filepath.Join(run.targetPath, ".claude", "skills")); got != projectcache.ResolvePath(run.skillsSource) {
		t.Errorf("skills link = %q, want %q", got, projectcache.ResolvePath(run.skillsSource))
	}
	// Commands link is ABSOLUTE into merged-commands cache (realpath'd).
	if got, _ := os.Readlink(filepath.Join(run.targetPath, ".claude", "commands")); got != projectcache.ResolvePath(run.commandsSource) {
		t.Errorf("commands link = %q, want %q", got, projectcache.ResolvePath(run.commandsSource))
	}
	data, err := os.ReadFile(filepath.Join(run.targetPath, ".claude", "commands", "demo.md"))
	if err != nil || string(data) != "# demo command\n" {
		t.Errorf("managed command not reachable via symlink: %q %v", data, err)
	}
	for _, line := range []string{
		"    ✓ symlink created " + run.targetPath + "/CLAUDE.md → AGENTS.md\n",
		"    ℹ mcp skipped (no [mcp.*] in manifest)\n",
		"    ✓ symlink created " + run.targetPath + "/.claude/commands → " + projectcache.ResolvePath(run.commandsSource) + "\n",
	} {
		if !strings.Contains(out.String(), line) {
			t.Errorf("stdout missing %q in:\n%s", line, out.String())
		}
	}
}

func TestSyncOneAgentMcpSkippedNotice(t *testing.T) {
	run := newAgentRun(t, t.TempDir())
	var out, errOut bytes.Buffer
	if rc := run.syncOneAgent("claude", &out, &errOut); rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	if !strings.Contains(out.String(), "    ℹ mcp skipped (no [mcp.*] in manifest)\n") {
		t.Errorf("stdout = %q", out.String())
	}
}

func TestSyncOneAgentMcpRendersWhenCountPositive(t *testing.T) {
	run := newAgentRun(t, t.TempDir())
	// The manifest must declare [mcp.*]: MCP_COUNT gates the call, but the
	// renderer itself skips agents when the manifest has no mcp entries.
	if err := os.WriteFile(run.tomlPath, []byte("[project]\nname = 't'\n\n[agents]\nenabled = ['claude']\n\n[mcp.alpha]\ncommand = 'npx'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	recipeMCP := filepath.Join(run.targetPath, "recipe-mcp.json")
	if err := os.WriteFile(recipeMCP, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run.mcpCount = 2
	run.recipeMCP = recipeMCP
	var out, errOut bytes.Buffer
	if rc := run.syncOneAgent("claude", &out, &errOut); rc != 0 {
		t.Fatalf("rc = %d, stderr=%s", rc, errOut.String())
	}
	data, err := os.ReadFile(filepath.Join(run.targetPath, ".mcp.json"))
	if err != nil {
		t.Fatalf("mcp file not written: %v", err)
	}
	if !strings.Contains(string(data), "mcpServers") || !strings.Contains(string(data), "alpha") {
		t.Errorf(".mcp.json = %q", data)
	}
}

func TestSyncOneAgentCommandsPreserveNonManagedFiles(t *testing.T) {
	run := newAgentRun(t, t.TempDir())
	cmdDir := filepath.Join(run.targetPath, ".claude", "commands")
	if err := os.MkdirAll(cmdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cmdDir, "user-own.md"), []byte("# mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if rc := run.syncOneAgent("claude", &out, &errOut); rc != 1 {
		t.Fatalf("rc = %d, want 1", rc)
	}
	if !strings.Contains(errOut.String(), "user-own.md") || !strings.Contains(errOut.String(), "ai-specs/commands/") {
		t.Errorf("stderr = %q, want actionable refusal naming user-own.md", errOut.String())
	}
	data, err := os.ReadFile(filepath.Join(cmdDir, "user-own.md"))
	if err != nil || string(data) != "# mine\n" {
		t.Errorf("user file not preserved: %q %v", data, err)
	}
}

func TestSyncOneAgentCommandsNeverWriteThroughSymlink(t *testing.T) {
	run := newAgentRun(t, t.TempDir())
	cmdDir := filepath.Join(run.targetPath, ".opencode", "commands")
	if err := os.MkdirAll(cmdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(run.targetPath, "outside.md")
	if err := os.WriteFile(outside, []byte("victim\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(cmdDir, "demo.md")); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if rc := run.syncOneAgent("opencode", &out, &errOut); rc != 1 {
		t.Fatalf("rc = %d, want refusal on unrecognized symlink", rc)
	}
	if got, _ := os.ReadFile(outside); string(got) != "victim\n" {
		t.Errorf("wrote through symlink: %q", got)
	}
}

func TestSyncOneAgentHooksOnlyWithResolvedHooks(t *testing.T) {
	// D22: without --resolved-hooks nothing hook-related runs, and the step
	// still succeeds.
	run := newAgentRun(t, t.TempDir())
	var out, errOut bytes.Buffer
	if rc := run.syncOneAgent("claude", &out, &errOut); rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	if strings.Contains(out.String(), "runtime hooks") {
		t.Errorf("hooks rendered without --resolved-hooks: %q", out.String())
	}
}

// ── ensure_target_workspace + D24 ─────────────────────────────────────────

func TestEnsureTargetWorkspaceSubrepoReceivesArtifacts(t *testing.T) {
	root := t.TempDir()
	run := newAgentRun(t, root)
	sub := filepath.Join(root, "packages", "a")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	run.targetPath = sub
	var out, errOut bytes.Buffer
	if rc := run.ensureTargetWorkspace(&out, &errOut); rc != 0 {
		t.Fatalf("rc = %d, stderr=%s", rc, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(sub, "ai-specs", ".gitignore")); err != nil {
		t.Errorf("subrepo gitignore missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sub, "ai-specs", "skills", "demo", "SKILL.md")); err != nil {
		t.Errorf("subrepo mirrored skill missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sub, "AGENTS.md")); err != nil {
		t.Errorf("subrepo AGENTS.md missing: %v", err)
	}
}

func TestEnsureTargetWorkspaceSameRootRequiresAgentsMD(t *testing.T) {
	root := t.TempDir()
	run := newAgentRun(t, root)
	if err := os.Remove(filepath.Join(root, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if rc := run.ensureTargetWorkspace(&out, &errOut); rc != 1 {
		t.Fatalf("rc = %d, want 1", rc)
	}
	want := "ERROR: " + filepath.Join(root, "AGENTS.md") + " not found. Run 'ai-specs init " + root + "' first.\n"
	if errOut.String() != want {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
}

func TestEnsureTargetWorkspaceBriefRenderFalseKeepsExistingAgentsMD(t *testing.T) {
	root := t.TempDir()
	run := newAgentRun(t, root)
	manifest := filepath.Join(root, "ai-specs", "ai-specs.toml")
	if err := os.WriteFile(manifest, []byte("[project]\nname = 't'\n\n[agents]\nenabled = ['claude']\n\n[brief]\nrender = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "AGENTS.md"), []byte("# hand written\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run.tomlPath = manifest
	run.targetPath = sub
	var out, errOut bytes.Buffer
	if rc := run.ensureTargetWorkspace(&out, &errOut); rc != 0 {
		t.Fatalf("rc = %d, stderr=%s", rc, errOut.String())
	}
	if !strings.Contains(out.String(), "    ℹ skipped AGENTS.md (brief.render = false)\n") {
		t.Errorf("stdout = %q", out.String())
	}
	data, err := os.ReadFile(filepath.Join(sub, "AGENTS.md"))
	if err != nil || string(data) != "# hand written\n" {
		t.Errorf("existing AGENTS.md was touched: %q %v", data, err)
	}
}

func TestAgentRunD24NoAgentsEnsuresWorkspaceThenExitZero(t *testing.T) {
	root := t.TempDir()
	run := newAgentRun(t, root)
	if err := os.WriteFile(filepath.Join(root, "ai-specs", "ai-specs.toml"), []byte("[project]\nname = 't'\n\n[agents]\nenabled = []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run.enabledAgents = nil
	var out, errOut bytes.Buffer
	run.out, run.errW = &out, &errOut
	if rc := run.runBody(); rc != 0 {
		t.Fatalf("rc = %d, want 0 (D24)", rc)
	}
	if errOut.String() != "WARNING: no agents to sync. Set [agents].enabled in ai-specs.toml.\n" {
		t.Errorf("stderr = %q", errOut.String())
	}
	if strings.Contains(out.String(), "ai-specs sync-agent") {
		t.Errorf("D24 must return before the banner: %q", out.String())
	}
}

// ── Framing (banner/footer) and nested suppression ────────────────────────

func TestAgentRunStandaloneSingleTargetPrintsFraming(t *testing.T) {
	root := t.TempDir()
	run := newAgentRun(t, root)
	var out, errOut bytes.Buffer
	run.out, run.errW = &out, &errOut
	if rc := run.runBody(); rc != 0 {
		t.Fatalf("rc = %d, stderr=%s", rc, errOut.String())
	}
	for _, needle := range []string{
		"\nai-specs sync-agent\n",
		"  source root: " + root + "\n",
		"  target:      " + root + "\n",
		"  agents:      claude\n",
		"  enabled:     claude\n",
		"  mcp:         0 server(s)\n",
		"  derived artifacts: AGENTS.md, ai-specs/.gitignore, ai-specs/skills/**, ai-specs/commands/**, agent-configs\n",
		"\n✓ sync-agent complete\n",
	} {
		if !strings.Contains(out.String(), needle) {
			t.Errorf("framing missing %q in:\n%s", needle, out.String())
		}
	}
}

func TestAgentRunNestedSuppressesFraming(t *testing.T) {
	root := t.TempDir()
	run := newAgentRun(t, root)
	run.nested = true
	var out, errOut bytes.Buffer
	run.out, run.errW = &out, &errOut
	if rc := run.runBody(); rc != 0 {
		t.Fatalf("rc = %d, stderr=%s", rc, errOut.String())
	}
	if strings.Contains(out.String(), "ai-specs sync-agent") ||
		strings.Contains(out.String(), "sync-agent complete") {
		t.Errorf("nested run leaked framing:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "  syncing claude\n") {
		t.Errorf("nested run lost the step label:\n%s", out.String())
	}
}

// ── Remediation batch 2 (JD follow-ups, human-authorized) ─────────────────

// TestAgentsReadLoopSplitting pins the full enabled-agents pipeline:
// toml-read strip → print(a) per element → `while IFS= read -r`. Measured
// against the actual bash read loop over the printed bytes: internal blank
// lines are dropped, a CR is retained inside a piece, whitespace-only
// INTERNAL pieces survive, and the information separators strip like space.
func TestAgentsReadLoopSplitting(t *testing.T) {
	raw := []any{
		"a\n\nb", "x\n", "a\r\nb", "a\n  \nb",
		"\x1cclaude", "pad ", "a b", "q\r", "  ",
	}
	want := []string{"a", "b", "x", "a\r", "b", "a", "  ", "b", "claude", "pad", "a b", "q"}
	got := normalizedStringList(raw)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("normalizedStringList = %q, want %q (measured while-read oracle)", got, want)
	}
}

// TestPyStrStripSeparators pins Python str.strip()'s isspace set: the
// information separators U+001C–U+001F strip like space (measured RED:
// "\x1cclaude" synced in legacy but reached platformGet unstripped in Go).
func TestPyStrStripSeparators(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"\x1cclaude", "claude"},
		{"\x1d\x1ex\x1f", "x"},
		{"\u0085x\u00a0", "x"},
		{"a\x1cb", "a\x1cb"}, // internal separator survives (strip trims ends only)
	} {
		if got := pyStrStrip(tc.in); got != tc.want {
			t.Errorf("pyStrStrip(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestMCPCountMatrix pins mcpServerCount's recipe-mcp len/catch behavior to
// the measured oracle (lib/sync-agent.sh:412-425) AND the human-accepted
// portable class diagnostics (final bounded round F3): missing file and
// malformed/empty JSON count as empty; dict/list/string contribute their len
// (string in code points); a non-ENOENT read error (directory) dies with the
// IsADirectoryError class; number/bool/null die with the TypeError class —
// the two death classes are DISTINCT and neither invents a meaningless
// message.
func TestMCPCountMatrix(t *testing.T) {
	run := newAgentRun(t, t.TempDir())
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cases := []struct {
		name      string
		path      string
		want      int
		wantErr   bool
		wantClass string // substring the diagnostic MUST contain
		forbidden string // invented/leaked text the diagnostic MUST NOT contain
	}{
		{"missing", filepath.Join(dir, "nope.json"), 0, false, "", ""},
		{"malformed", write("bad.json", "not json"), 0, false, "", ""},
		{"empty", write("empty.json", ""), 0, false, "", ""},
		{"object", write("obj.json", `{"r":{"s":1}}`), 1, false, "", ""},
		{"list", write("list.json", "[1,2]"), 2, false, "", ""},
		{"string", write("str.json", `"abc"`), 3, false, "", ""},
		{"string-runes", write("runes.json", `"aé"`), 2, false, "", ""},
		{"number", write("num.json", "123"), 0, true, "TypeError", "object of unsized type"},
		{"bool", write("bool.json", "true"), 0, true, "TypeError", ""},
		{"null", write("null.json", "null"), 0, true, "TypeError", ""},
		{"directory", dir, 0, true, "IsADirectoryError", "object of unsized type"},
	}
	seenClasses := map[string]bool{}
	for _, tc := range cases {
		run.recipeMCP = tc.path
		got, err := run.mcpServerCount()
		if tc.wantErr {
			if err == nil {
				t.Errorf("%s: want death (uncaught in oracle), got count %d", tc.name, got)
				continue
			}
			if tc.wantClass != "" && !strings.Contains(err.Error(), tc.wantClass) {
				t.Errorf("%s: diagnostic %q lacks the correct class %q", tc.name, err.Error(), tc.wantClass)
			}
			if tc.forbidden != "" && strings.Contains(err.Error(), tc.forbidden) {
				t.Errorf("%s: diagnostic %q contains forbidden text %q", tc.name, err.Error(), tc.forbidden)
			}
			if tc.wantClass != "" {
				seenClasses[tc.wantClass] = true
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: unexpected error %v", tc.name, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s: count = %d, want %d", tc.name, got, tc.want)
		}
	}
	if len(seenClasses) < 2 {
		t.Errorf("the IsADirectoryError/read-error and TypeError classes must be DISTINCT; seen: %v", seenClasses)
	}
}

// TestRemoveTreeUnreadableDirSilentSuccess pins the SANCTIONED-MEASURED
// oracle semantics for the unreadable-dir shape (parity fixture
// sync-agent-unreadable-mirror, which the harness measured against the live
// legacy rm): a 0333 EMPTY directory is removed SILENTLY — no stderr, rc 0,
// dir gone (rm attempts the removal without reporting the read failure).
// The manual rm probe was safety-blocked and honestly reported; this unit
// test pins the harness-measured outcome.
func TestRemoveTreeUnreadableDirSilentSuccess(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "skills")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o333); err != nil {
		t.Fatal(err)
	}
	var errOut bytes.Buffer
	if rc := removeTree(target, &errOut); rc != 0 {
		t.Errorf("rc = %d, want 0 (measured: silent success)", rc)
	}
	if errOut.Len() != 0 {
		t.Errorf("stderr = %q, want empty (measured: no report)", errOut.String())
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("dir should be removed, stat err = %v", err)
	}
}

// TestSyncCommandsCpAbortShape pins the measured oracle bytes for the managed
// `cp ... || return $?` (RED probe P5): `cp: <dest>: Permission denied` and
// rc 1 — the cp binary names the DEST when open-for-write fails.
func TestSyncCommandsCpAbortShape(t *testing.T) {
	run := newAgentRun(t, t.TempDir())
	cmdDir := filepath.Join(run.targetPath, ".opencode", "commands")
	if err := os.MkdirAll(cmdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cmdDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(cmdDir, 0o755) })
	var out, errOut bytes.Buffer
	if rc := run.syncOneAgent("opencode", &out, &errOut); rc != 1 {
		t.Fatalf("rc = %d, want 1", rc)
	}
	want := "cp: " + filepath.Join(cmdDir, "demo.md") + ": Permission denied\n"
	if errOut.String() != want {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
}

// TestMktempFailureReplaysStderr pins the fallback mktemp's death behavior:
// the oracle's `$(mktemp ...)` lets the child's stderr pass through before
// the set -e death (rc 1, nothing else runs). The live trigger is
// unreachable on this platform (macOS `mktemp -t` ignores TMPDIR), so this
// uses the established PATH-stub seam — stub/oracle justification recorded
// here, NOT claimed as a live RED.
func TestMktempFailureReplaysStderr(t *testing.T) {
	bin := t.TempDir()
	stub := filepath.Join(bin, "mktemp")
	script := "#!/bin/sh\necho 'mktemp: failed to create file via template: stub-die' >&2\nexit 1\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ai-specs", "ai-specs.toml"), []byte("[project]\nname = 't'\n\n[agents]\nenabled = ['claude']\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// exec.Command resolves via the process PATH, so the stub is seeded with
	// t.Setenv (both LookPath and the child env see it first).
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	r := &runner{home: root, env: childEnv(root)}
	opts := agentOptions{sourceRoot: root, target: root, selectAll: true}
	var out, errOut bytes.Buffer
	if _, rc := buildAgentRun(r, opts, agentStreams{out: &out, errW: &errOut}, false); rc != 1 {
		t.Fatalf("rc = %d, want 1", rc)
	}
	if !strings.Contains(errOut.String(), "mktemp: failed to create file via template: stub-die\n") {
		t.Errorf("stderr = %q (want mktemp's own diagnostic replayed)", errOut.String())
	}
	if strings.Contains(out.String(), "  syncing flatten resolved skills") {
		t.Errorf("death must happen before any step work: %q", out.String())
	}
}

// TestStandalonePlanDiagnostics pins the STABLE PORTABLE diagnostics for the
// standalone plan extraction (human decision 2026-10-04): a malformed body dies
// with the JSONDecodeError-class diagnostic, a body without "root" with the
// KeyError-class one, a wrong-typed root with the JSONDecodeError class again,
// and a null root collapses to the shell's None without dying. The bytes are
// environment-independent by design — the portability guard below rejects any
// local python install path, version string or traceback frame leak.
//
// Since GO-07 S17 the plan is produced in process, so the extraction is driven
// directly here (no stub can inject a plan body any more) and the end-to-end
// ordering — a resolution failure precedes any banner or write — is pinned by
// the "resolution failure precedes the banner" subtest.
func TestStandalonePlanDiagnostics(t *testing.T) {
	assertPortable := func(t *testing.T, stderr string) {
		t.Helper()
		for _, banned := range []string{"/opt/homebrew", "/usr/local", "/Library/", "Cellar", "Frameworks", "Traceback", "3.14", "3.13", "3.9"} {
			if strings.Contains(stderr, banned) {
				t.Errorf("diagnostic leaks environment-specific bytes %q: %q", banned, stderr)
			}
		}
	}

	t.Run("malformed plan body", func(t *testing.T) {
		var errOut bytes.Buffer
		if _, ok := extractStandalonePlan([]byte("not json"), &errOut); ok {
			t.Fatal("a malformed plan body must fail the extraction")
		}
		if errOut.String() != pyJSONDecodeErrPlanBytes {
			t.Errorf("stderr = %q\nwant = %q", errOut.String(), pyJSONDecodeErrPlanBytes)
		}
		assertPortable(t, errOut.String())
	})
	t.Run("missing root", func(t *testing.T) {
		var errOut bytes.Buffer
		planBody := `{"targets":[{"path":"x"},{"path":"y"}]}`
		if _, ok := extractStandalonePlan([]byte(planBody), &errOut); ok {
			t.Fatal("a plan without \"root\" must fail the extraction")
		}
		if errOut.String() != pyKeyErrRootBytes {
			t.Errorf("stderr = %q\nwant = %q", errOut.String(), pyKeyErrRootBytes)
		}
		assertPortable(t, errOut.String())
	})
	t.Run("untyped root", func(t *testing.T) {
		var errOut bytes.Buffer
		if _, ok := extractStandalonePlan([]byte(`{"root":[]}`), &errOut); ok {
			t.Fatal("a root of the wrong type must fail the extraction")
		}
		if errOut.String() != pyJSONDecodeErrPlanBytes {
			t.Errorf("stderr = %q\nwant = %q", errOut.String(), pyJSONDecodeErrPlanBytes)
		}
	})
	t.Run("null root adopts the shell's None", func(t *testing.T) {
		var errOut bytes.Buffer
		p, ok := extractStandalonePlan([]byte(`{"root":null}`), &errOut)
		if !ok {
			t.Fatalf("a null root is not a key error: %q", errOut.String())
		}
		if p.Root != "None" {
			t.Errorf("Root = %q, want %q", p.Root, "None")
		}
	})
	t.Run("resolution failure precedes the banner", func(t *testing.T) {
		logPath := failingPythonStub(t)
		root := t.TempDir() // no ai-specs/ai-specs.toml: the resolver fails
		var out, errOut bytes.Buffer
		rc := RunAgent([]string{"sync-agent", root}, root, nil, &out, &errOut)
		if rc != 1 {
			t.Fatalf("rc = %d, want 1 (%s)", rc, errOut.String())
		}
		if !strings.HasSuffix(errOut.String(), "ERROR: target resolution failed before any writes.\n") {
			t.Errorf("stderr = %q, want the port's own framing last", errOut.String())
		}
		if strings.Contains(out.String(), "ai-specs sync-agent") {
			t.Errorf("banner must not print: %q", out.String())
		}
		assertNoPythonInvocation(t, logPath)
	})
	t.Run("classes are distinguishable", func(t *testing.T) {
		if pyJSONDecodeErrPlanBytes == pyKeyErrRootBytes {
			t.Errorf("the two failure classes must stay distinguishable")
		}
	})
}

// TestPrintStepOutputOracleBytes pins printStepOutput and replayRaw against
// the MEASURED bash print_step_output + `[[ -s ]] && cat` oracle over crafted
// capture files (including the judge-B empty/blank-line cases): verbose is
// cat, compact drops blank and ✓·⇢▸ lines, a final unterminated line gains
// its newline, an all-blank capture prints nothing, and the failure replay
// prints empty captures as nothing and blank-only captures as the bare
// newline.
func TestPrintStepOutputOracleBytes(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		content string
	}{
		{"label", "  syncing x\n"},
		{"blanks-then-warn", "\n\n  ! warn\n"},
		{"no-trailing-newline", "no-trailing"},
		{"blank-only", "\n"},
		{"empty", ""},
		{"success-detail", "    ✓ ok\n    · noise\n  ✗ keep\n"},
	}
	for _, tc := range cases {
		p := filepath.Join(dir, tc.name)
		if err := os.WriteFile(p, []byte(tc.content), 0o644); err != nil {
			t.Fatal(err)
		}
		var got bytes.Buffer
		printStepOutput(&got, p, true)
		if got.String() != tc.content {
			t.Errorf("%s verbose: got %q, want verbatim %q", tc.name, got.String(), tc.content)
		}
	}
	// Compact: blanks and ✓/· lines dropped, ✗ and content lines kept, a
	// final unterminated line gains its newline.
	p := filepath.Join(dir, "mixed")
	content := "\n  syncing x\n    ✓ ok\n  ✗ keep\n\nno-eol"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	printStepOutput(&got, p, false)
	want := "  syncing x\n  ✗ keep\nno-eol\n"
	if got.String() != want {
		t.Errorf("compact: got %q, want %q", got.String(), want)
	}
	// Failure replay: empty capture prints nothing, blank-only prints "\n".
	var out, errOut bytes.Buffer
	replayRaw(&out, filepath.Join(dir, "empty"))
	if out.Len() != 0 {
		t.Errorf("empty replay: %q", out.String())
	}
	replayRaw(&errOut, filepath.Join(dir, "blank-only"))
	if errOut.String() != "\n" {
		t.Errorf("blank replay: %q", errOut.String())
	}
}

// ── Maintainer closure round (distinct human authorization) ───────────────

// TestMCPReadClass pins the errno→Python-exception-class mapping for the
// recipe-mcp fatal diagnostic (maintainer closure MC1): the OSError
// subclasses open() actually raises — EISDIR → IsADirectoryError, ENOTDIR →
// NotADirectoryError, EACCES and EPERM → PermissionError — with any other
// errno falling back to OSError. RED at closure time: ENOTDIR and EPERM were
// unmapped and fell through to "OSError".
func TestMCPReadClass(t *testing.T) {
	cases := []struct {
		errno syscall.Errno
		want  string
	}{
		{syscall.EISDIR, "IsADirectoryError"},
		{syscall.ENOTDIR, "NotADirectoryError"},
		{syscall.EACCES, "PermissionError"},
		{syscall.EPERM, "PermissionError"},
	}
	for _, tc := range cases {
		if got := mcpReadClass(tc.errno); got != tc.want {
			t.Errorf("mcpReadClass(%s) = %q, want %q", tc.errno, got, tc.want)
		}
	}
	if got := mcpReadClass(syscall.EIO); got != "OSError" {
		t.Errorf("mcpReadClass(EIO) = %q, want OSError (fallback)", got)
	}
}

// TestManifestFatalPathContractPinned pins the manifest fatal-error path
// OUTSIDE the recipe-mcp tolerance (maintainer closure MC2): a malformed
// MANIFEST kills the run rc 1 with the ESTABLISHED `error: …` prefix/format —
// the pre-existing documented deviation for Python tracebacks — before any
// banner or write. This is a CONTRACT PIN of current behavior, not a RED:
// byte-exact reproduction of the manifest traceback format was judged to
// need a new product decision and is reported blocked, not invented.
func TestManifestFatalPathContractPinned(t *testing.T) {
	root := t.TempDir()
	run := newAgentRun(t, root)
	// Overwrite AFTER the constructor so the malformed manifest is what the
	// run actually reads.
	if err := os.WriteFile(filepath.Join(root, "ai-specs", "ai-specs.toml"), []byte("[agents\nenabled = ['claude']\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	run.out, run.errW = &out, &errOut
	if rc := run.runBody(); rc != 1 {
		t.Fatalf("rc = %d, want 1", rc)
	}
	if !strings.HasPrefix(errOut.String(), "error: ") {
		t.Errorf("stderr = %q, want the established `error: ` prefix", errOut.String())
	}
	if strings.Contains(out.String(), "ai-specs sync-agent") {
		t.Errorf("banner must not print: %q", out.String())
	}
	if strings.Contains(out.String(), "  syncing ") {
		t.Errorf("no step work may happen: %q", out.String())
	}
}

// ── T6 (S1): a real skills path is never removed ──────────────────────────

// skillsRefusalLine is the one-line refusal for an occupied skills path.
func skillsRefusalLine(path string) string {
	return "    ✗ refuse to overwrite non-symlink: " + path +
		" — move what is yours to ai-specs/skills/, then delete it so ai-specs can create the symlink\n"
}

func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// TestRunBodyRefusesRealSkillsPath: parity contract §4 — a real directory (or
// regular file) at `<agent>/skills` is a hard error. Nothing in it is touched,
// and the refusal happens in preflight so no OTHER agent of the run is
// written either. A symlink (correct, stale or dangling) keeps the relink.
func TestRunBodyRefusesRealSkillsPath(t *testing.T) {
	twoAgents := func(t *testing.T) *agentRun {
		run := newAgentRun(t, t.TempDir())
		run.enabledAgents = []string{"claude", "pi"}
		manifest := "[project]\nname = 't'\n\n[agents]\nenabled = ['claude', 'pi']\n"
		if err := os.WriteFile(run.tomlPath, []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		return run
	}

	t.Run("real directory", func(t *testing.T) {
		run := twoAgents(t)
		bad := filepath.Join(run.targetPath, ".claude", "skills")
		userSkill := filepath.Join(bad, "mine", "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(userSkill), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(userSkill, []byte("# mine\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		var out, errOut bytes.Buffer
		run.out, run.errW = &out, &errOut
		if rc := run.runBody(); rc != 1 {
			t.Fatalf("rc = %d, want 1; stdout=%q stderr=%q", rc, out.String(), errOut.String())
		}
		if got, err := os.ReadFile(userSkill); err != nil || string(got) != "# mine\n" {
			t.Errorf("user skill changed: %q (%v)", got, err)
		}
		if info, err := os.Lstat(bad); err != nil || info.Mode()&os.ModeSymlink != 0 {
			t.Errorf("skills path was replaced: info=%v err=%v", info, err)
		}
		if errOut.String() != skillsRefusalLine(bad) {
			t.Errorf("stderr = %q, want %q", errOut.String(), skillsRefusalLine(bad))
		}
		// Preflight: the other agent of the run stays untouched.
		if _, err := os.Lstat(filepath.Join(run.targetPath, ".pi", "skills")); !os.IsNotExist(err) {
			t.Errorf(".pi/skills was written despite the refusal (err=%v)", err)
		}
		if _, err := os.Lstat(filepath.Join(run.targetPath, "CLAUDE.md")); !os.IsNotExist(err) {
			t.Errorf("CLAUDE.md was written despite the refusal (err=%v)", err)
		}
		if _, err := os.Lstat(filepath.Join(run.targetPath, ".claude", "commands")); !os.IsNotExist(err) {
			t.Errorf(".claude/commands was written despite the refusal (err=%v)", err)
		}
	})

	t.Run("regular file", func(t *testing.T) {
		run := twoAgents(t)
		bad := filepath.Join(run.targetPath, ".pi", "skills")
		if err := os.MkdirAll(filepath.Dir(bad), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(bad, []byte("not a symlink\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		var out, errOut bytes.Buffer
		run.out, run.errW = &out, &errOut
		if rc := run.runBody(); rc != 1 {
			t.Fatalf("rc = %d, want 1; stdout=%q stderr=%q", rc, out.String(), errOut.String())
		}
		if got, err := os.ReadFile(bad); err != nil || string(got) != "not a symlink\n" {
			t.Errorf("file at skills path changed: %q (%v)", got, err)
		}
		if errOut.String() != skillsRefusalLine(bad) {
			t.Errorf("stderr = %q, want %q", errOut.String(), skillsRefusalLine(bad))
		}
	})

	t.Run("stale symlink is relinked", func(t *testing.T) {
		run := newAgentRun(t, t.TempDir())
		stale := filepath.Join(run.targetPath, "old-skills")
		if err := os.MkdirAll(stale, 0o755); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(run.targetPath, ".claude", "skills")
		mustSymlink(t, stale, link)

		var out, errOut bytes.Buffer
		if rc := run.syncOneAgent("claude", &out, &errOut); rc != 0 {
			t.Fatalf("rc = %d, want 0; stderr=%q", rc, errOut.String())
		}
		got, err := os.Readlink(link)
		if err != nil || got != projectcache.ResolvePath(run.skillsSource) {
			t.Errorf("skills link = %q (%v), want %q", got, err, projectcache.ResolvePath(run.skillsSource))
		}
	})

	t.Run("dangling symlink is relinked", func(t *testing.T) {
		run := newAgentRun(t, t.TempDir())
		link := filepath.Join(run.targetPath, ".claude", "skills")
		mustSymlink(t, filepath.Join(run.targetPath, "does-not-exist"), link)

		var out, errOut bytes.Buffer
		if rc := run.syncOneAgent("claude", &out, &errOut); rc != 0 {
			t.Fatalf("rc = %d, want 0; stderr=%q", rc, errOut.String())
		}
		got, err := os.Readlink(link)
		if err != nil || got != projectcache.ResolvePath(run.skillsSource) {
			t.Errorf("skills link = %q (%v), want %q", got, err, projectcache.ResolvePath(run.skillsSource))
		}
	})

	t.Run("correct symlink is a no-op", func(t *testing.T) {
		run := newAgentRun(t, t.TempDir())
		link := filepath.Join(run.targetPath, ".claude", "skills")
		want := projectcache.ResolvePath(run.skillsSource)
		mustSymlink(t, want, link)

		var out, errOut bytes.Buffer
		if rc := run.syncOneAgent("claude", &out, &errOut); rc != 0 {
			t.Fatalf("rc = %d, want 0; stderr=%q", rc, errOut.String())
		}
		if got, _ := os.Readlink(link); got != want {
			t.Errorf("skills link = %q, want %q", got, want)
		}
		if !strings.Contains(out.String(), "    · symlink ok      "+link+" → "+want+"\n") {
			t.Errorf("stdout missing the idempotent line:\n%s", out.String())
		}
	})
}

// symlinkedAncestorLine is the one-line refusal for an agent destination whose
// ancestor below the project root is a symlink (the shared guard's message).
func symlinkedAncestorLine(ancestor string) string {
	return "    ✗ ancestor path is a symlink: " + ancestor +
		" — replace it with a real directory so ai-specs can write inside the project\n"
}

// TestPreflightAgentPathsRefusesSymlinkedAgentParent: one check shared by
// `sync` and `sync-agent` refuses an agent destination reached through a
// symlinked ancestor, before anything is written through it or outside the
// project.
func TestPreflightAgentPathsRefusesSymlinkedAgentParent(t *testing.T) {
	project := t.TempDir()
	outside := t.TempDir()
	mustSymlink(t, outside, filepath.Join(project, ".claude"))

	var errOut bytes.Buffer
	if rc := preflightAgentPaths(project, project, "", []string{"claude", "pi"}, &errOut); rc != 1 {
		t.Fatalf("rc = %d, want 1; stderr=%q", rc, errOut.String())
	}
	if want := symlinkedAncestorLine(filepath.Join(project, ".claude")); errOut.String() != want {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Errorf("wrote outside the project: %v (%v)", entries, err)
	}
	if entries, err := os.ReadDir(project); err != nil || len(entries) != 1 {
		t.Errorf("project gained entries: %v (%v)", entries, err)
	}
}

// TestRunBodyRefusesSymlinkedAgentParent: a nested or direct run keeps its own
// refusal, so an entry point that bypasses the early preflight is still safe.
func TestRunBodyRefusesSymlinkedAgentParent(t *testing.T) {
	run := newAgentRun(t, t.TempDir())
	outside := t.TempDir()
	if err := os.RemoveAll(filepath.Join(run.targetPath, ".claude")); err != nil {
		t.Fatal(err)
	}
	mustSymlink(t, outside, filepath.Join(run.targetPath, ".claude"))

	var out, errOut bytes.Buffer
	run.out, run.errW = &out, &errOut
	if rc := run.runBody(); rc != 1 {
		t.Fatalf("rc = %d, want 1; stdout=%q stderr=%q", rc, out.String(), errOut.String())
	}
	if want := symlinkedAncestorLine(filepath.Join(run.targetPath, ".claude")); errOut.String() != want {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Errorf("wrote outside the project: %v (%v)", entries, err)
	}
}

// TestAgentAncestorRefusalAllowsInsideProjectLinks (T6b): a symlinked agent
// parent is allowed when it fully resolves inside the main project root; a link
// that resolves outside, a chained link ending outside, and a dangling link are
// still refused.
func TestAgentAncestorRefusalAllowsInsideProjectLinks(t *testing.T) {
	build := func(t *testing.T) (root, target string) {
		project := t.TempDir()
		return project, project
	}

	t.Run("inside root is allowed", func(t *testing.T) {
		root, target := build(t)
		inside := filepath.Join(root, "config", "claude")
		if err := os.MkdirAll(inside, 0o755); err != nil {
			t.Fatal(err)
		}
		mustSymlink(t, inside, filepath.Join(target, ".claude"))
		if ancestor, bad := symlinkedAncestorOutside(root, target, filepath.Join(target, ".claude", "commands")); bad {
			t.Errorf("inside link refused at %s", ancestor)
		}
	})

	t.Run("relative link inside is allowed", func(t *testing.T) {
		root, target := build(t)
		if err := os.MkdirAll(filepath.Join(root, "config", "claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		mustSymlink(t, "./config/claude", filepath.Join(target, ".claude"))
		if ancestor, bad := symlinkedAncestorOutside(root, target, filepath.Join(target, ".claude", "skills")); bad {
			t.Errorf("relative inside link refused at %s", ancestor)
		}
	})

	t.Run("outside root is refused", func(t *testing.T) {
		root, target := build(t)
		outside := t.TempDir()
		mustSymlink(t, outside, filepath.Join(target, ".claude"))
		ancestor, bad := symlinkedAncestorOutside(root, target, filepath.Join(target, ".claude", "commands"))
		if !bad {
			t.Fatal("outside link was allowed")
		}
		if ancestor != filepath.Join(target, ".claude") {
			t.Errorf("ancestor = %q, want %q", ancestor, filepath.Join(target, ".claude"))
		}
	})

	t.Run("chained link ending outside is refused", func(t *testing.T) {
		root, target := build(t)
		outside := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "config"), 0o755); err != nil {
			t.Fatal(err)
		}
		mustSymlink(t, outside, filepath.Join(root, "config", "claude"))
		mustSymlink(t, "./config/claude", filepath.Join(target, ".claude"))
		if _, bad := symlinkedAncestorOutside(root, target, filepath.Join(target, ".claude", "commands")); !bad {
			t.Fatal("chained outside link was allowed")
		}
	})

	t.Run("dangling link is refused", func(t *testing.T) {
		root, target := build(t)
		mustSymlink(t, "./nowhere", filepath.Join(target, ".claude"))
		if _, bad := symlinkedAncestorOutside(root, target, filepath.Join(target, ".claude", "commands")); !bad {
			t.Fatal("dangling link was allowed")
		}
	})

	t.Run("subrepo target inside root allows link inside root", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, "sub-a")
		if err := os.MkdirAll(filepath.Join(root, "config", "claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(target, 0o755); err != nil {
			t.Fatal(err)
		}
		mustSymlink(t, filepath.Join(root, "config", "claude"), filepath.Join(target, ".claude"))
		if ancestor, bad := symlinkedAncestorOutside(root, target, filepath.Join(target, ".claude", "commands")); bad {
			t.Errorf("link resolving inside the main root refused at %s", ancestor)
		}
	})
}

// ── write containment: the final write target must stay in the project ────

// TestAgentWriteGuardRefusesOutsideLeafSymlink: a symlink at the destination
// leaf (or any generated child) redirects the write, so the guard resolves the
// FINAL path and refuses one outside the project root (a24d5de2 audit).
func TestAgentWriteGuardRefusesOutsideLeafSymlink(t *testing.T) {
	// Each case gets its own project so the leaf established by one case never
	// leaks into the next.
	setup := func(t *testing.T) (project, outsideFile string) {
		t.Helper()
		project = t.TempDir()
		outsideFile = filepath.Join(t.TempDir(), "client.json")
		if err := os.WriteFile(outsideFile, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return project, outsideFile
	}

	t.Run("outside leaf refused", func(t *testing.T) {
		project, outsideFile := setup(t)
		leaf := filepath.Join(project, ".pi", "mcp.json")
		if err := os.MkdirAll(filepath.Dir(leaf), 0o755); err != nil {
			t.Fatal(err)
		}
		mustSymlink(t, outsideFile, leaf)
		if err := agentWriteGuard(project, leaf, true); err == nil {
			t.Fatal("outside leaf was allowed")
		}
	})

	t.Run("inside leaf allowed", func(t *testing.T) {
		project, _ := setup(t)
		inside := filepath.Join(project, "config", "mcp.json")
		if err := os.MkdirAll(filepath.Dir(inside), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(inside, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		leaf := filepath.Join(project, ".pi", "mcp.json")
		if err := os.MkdirAll(filepath.Dir(leaf), 0o755); err != nil {
			t.Fatal(err)
		}
		mustSymlink(t, inside, leaf)
		if err := agentWriteGuard(project, leaf, true); err != nil {
			t.Errorf("inside leaf refused: %v", err)
		}
	})

	t.Run("dangling leaf refused", func(t *testing.T) {
		project, _ := setup(t)
		leaf := filepath.Join(project, "dangling", "mcp.json")
		if err := os.MkdirAll(filepath.Dir(leaf), 0o755); err != nil {
			t.Fatal(err)
		}
		mustSymlink(t, "./nowhere.json", leaf)
		if err := agentWriteGuard(project, leaf, true); err == nil {
			t.Fatal("dangling leaf was allowed")
		}
	})

	t.Run("protected trees refused", func(t *testing.T) {
		project, _ := setup(t)
		for _, tree := range []string{"ai-specs", ".git"} {
			if err := os.MkdirAll(filepath.Join(project, tree), 0o755); err != nil {
				t.Fatal(err)
			}
			for _, leaf := range []string{"mcp.json", "skills"} {
				path := filepath.Join(project, tree, leaf)
				if err := agentWriteGuard(project, path, true); err == nil {
					t.Errorf("%s/%s was allowed", tree, leaf)
				}
			}
		}
	})

	t.Run("replacing a leaf link is allowed", func(t *testing.T) {
		project, outsideFile := setup(t)
		leaf := filepath.Join(project, ".claude", "skills")
		if err := os.MkdirAll(filepath.Dir(leaf), 0o755); err != nil {
			t.Fatal(err)
		}
		mustSymlink(t, outsideFile, leaf)
		if err := agentWriteGuard(project, leaf, false); err != nil {
			t.Errorf("leaf replacement refused: %v", err)
		}
	})
}

// TestRenderHooksRefusesWriteThroughOutsideShimLeaf: enabling a hook must not
// overwrite a generated shim that is a symlink to a file outside the project.
func TestRenderHooksRefusesWriteThroughOutsideShimLeaf(t *testing.T) {
	project := t.TempDir()
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "probe-check.ts")
	if err := os.WriteFile(outsideFile, []byte("user owned\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(project, ".pi", "extensions", "hookdemo-shell-gate.ts")
	if err := os.MkdirAll(filepath.Dir(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	mustSymlink(t, outsideFile, shim)

	hooksPath := filepath.Join(project, "resolved-hooks.json")
	if err := os.WriteFile(hooksPath, []byte(hooksBlob(
		hook("hookdemo", "shell-gate", "pre-tool-use", "Bash", hooksScriptPath, true, nil),
	)), 0o644); err != nil {
		t.Fatal(err)
	}

	var errOut bytes.Buffer
	if rc := renderHooks(hooksPath, "pi", project, project, &errOut, false); rc != 1 {
		t.Fatalf("rc = %d, want 1; stderr=%q", rc, errOut.String())
	}
	if got, err := os.ReadFile(outsideFile); err != nil || string(got) != "user owned\n" {
		t.Errorf("outside shim target changed: %q (%v)", got, err)
	}
	if !strings.Contains(errOut.String(), "outside the project root") {
		t.Errorf("stderr = %q, want the containment refusal", errOut.String())
	}
}

func TestInstructionFileRemedyNeverDeletesTheOnlyCopy(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []string{"CLAUDE.md", ".github/copilot-instructions.md"} {
		spineWrite(t, filepath.Join(dir, rel), "- Rule Z.\n", 0o644)
		agents := filepath.Join(dir, "AGENTS.md")
		if err := os.Symlink(rel, agents); err != nil {
			t.Fatal(err)
		}
		if got := InstructionFileRemedy(dir, rel); !strings.Contains(got, "rm AGENTS.md && mv "+rel+" AGENTS.md") || strings.Contains(got, "delete") {
			t.Errorf("%s is the only copy, but the remedy is %q", rel, got)
		}
		if err := os.Remove(agents); err != nil {
			t.Fatal(err)
		}
		if got := InstructionFileRemedy(dir, rel); !strings.HasPrefix(got, "move its lines to AGENTS.md") {
			t.Errorf("%s without a link: %q", rel, got)
		}
	}
}
