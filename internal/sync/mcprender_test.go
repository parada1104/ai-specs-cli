package sync

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

// --- frozen oracle ----------------------------------------------------------

// mcpGoldenCase is one frozen record of testdata/mcprender_golden.json: the
// properties the live differential compared — rc, stdout, the written target
// bytes and stderr. For traceback records Python stderr is an uncaught traceback
// embedding host paths, so Stderr is nil and only the exception-type marker is
// frozen, exactly the containment check the live test made. The capture scanned
// every frozen string for host paths and found none, so the bundle carries no
// host-path token.
type mcpGoldenCase struct {
	Kind      string  `json:"kind"` // differential
	RC        int     `json:"rc"`
	Stdout    string  `json:"stdout"`
	Stderr    *string `json:"stderr,omitempty"`
	ExcMarker string  `json:"exc_marker,omitempty"`
	TargetB64 *string `json:"target_b64"`
}

// mcpGoldenInventory is the hard-coded identity inventory of the frozen bundle:
// the exact case names in capture order, all of the single "differential" kind.
// It is an independent oracle of coverage, kept in the test and never derived
// from the bundle, so a missing, renamed, duplicated or reordered record fails
// before any case loop runs.
var mcpGoldenInventory = []string{
	"claude .mcp.json mcpServers",
	"cursor .cursor/mcp.json mcpServers",
	"opencode opencode.json mcp",
	"codex .codex/config.toml mcp_servers",
	"gemini .gemini/settings.json mcpServers",
	"pi .pi/mcp.json mcpServers",
	"omp .omp/mcp.json mcpServers",
	"existing json preserves keys order duplicates and unicode",
	"existing json numeric extremes round-trip",
	"invalid json becomes empty object",
	"json array becomes empty object",
	"json scalar becomes empty object",
	"opencode schema not first is promoted",
	"opencode schema default inserted",
	"opencode schema null preserved",
	"recipe mcp merges and overrides",
	"recipe mcp big integer json agent",
	"recipe mcp big integer codex toml",
	"recipe mcp non-object json ignored",
	"recipe mcp missing file is ignored",
	"codex strips prior blocks and keeps user tables",
	"codex CRLF lines",
	"env ref quirks generic",
	"env ref quirks opencode local",
	"opencode remote url stays literal",
	"missing manifest rc 1",
	"manifest without mcp entries skips",
	"dry-run json",
	"dry-run toml",
	"target unreadable json",
	"target unreadable toml",
	"target invalid utf8 json",
	"target invalid utf8 toml",
	"target is a directory",
	"recipe mcp unreadable",
	"recipe mcp invalid utf8",
	"recipe mcp invalid json ignored",
	"manifest unreadable",
	"manifest invalid utf8",
	"json nan infinity literals",
	"json lone surrogate escape",
	"json raw control char rejected",
	"recipe json nan json agent",
	"recipe json nan codex toml",
	"recipe lone surrogate codex toml",
	"surrogate server name codex toml truncates existing target",
	"surrogate server name codex toml creates empty target",
	"surrogate env key codex toml truncates existing target",
	"surrogate server name json escaped is unaffected",
}

// mcpGoldenKindCounts is the per-kind count of the inventory above.
var mcpGoldenKindCounts = map[string]int{"differential": 49}

// mcpGoldenDroppedStderr is the dropped-stderr inventory: for each traceback
// record, the exception-type marker that was frozen instead of the Python
// stderr. The Python stderr of those records is an uncaught traceback that
// embeds host paths (verified at capture time), and the live test never compared
// it beyond the marker.
var mcpGoldenDroppedStderr = map[string]string{
	"target unreadable json":   "PermissionError",
	"target unreadable toml":   "PermissionError",
	"target invalid utf8 json": "UnicodeDecodeError",
	"target invalid utf8 toml": "UnicodeDecodeError",
	"target is a directory":    "IsADirectoryError",
	"recipe mcp unreadable":    "PermissionError",
	"recipe mcp invalid utf8":  "UnicodeDecodeError",
	"manifest unreadable":      "PermissionError",
	"manifest invalid utf8":    "UnicodeDecodeError",
	"surrogate server name codex toml truncates existing target": "UnicodeEncodeError",
	"surrogate server name codex toml creates empty target":      "UnicodeEncodeError",
	"surrogate env key codex toml truncates existing target":     "UnicodeEncodeError",
}

// checkMCPGoldenInventory validates one loaded bundle against the hard-coded
// identity, per-kind and dropped-stderr inventories. It is pure so the focused
// control can run it against a mutated in-memory copy.
func checkMCPGoldenInventory(names []string, cases []mcpGoldenCase) error {
	if len(names) != len(mcpGoldenInventory) {
		return fmt.Errorf("frozen oracle has %d names, want %d", len(names), len(mcpGoldenInventory))
	}
	if len(cases) != len(names) {
		return fmt.Errorf("frozen oracle has %d records for %d names", len(cases), len(names))
	}
	seen := make(map[string]bool, len(names))
	kinds := map[string]int{}
	dropped := 0
	for i, tc := range cases {
		if names[i] != mcpGoldenInventory[i] {
			return fmt.Errorf("frozen oracle record %d is %q, want %q (identity mismatch)", i, names[i], mcpGoldenInventory[i])
		}
		if seen[names[i]] {
			return fmt.Errorf("frozen oracle duplicates record %q", names[i])
		}
		seen[names[i]] = true
		if tc.Kind != "differential" {
			return fmt.Errorf("frozen oracle record %q has kind %q, want %q", names[i], tc.Kind, "differential")
		}
		kinds[tc.Kind]++
		if marker, isDropped := mcpGoldenDroppedStderr[names[i]]; isDropped {
			dropped++
			if tc.Stderr != nil {
				return fmt.Errorf("frozen oracle record %q must drop its traceback stderr", names[i])
			}
			if tc.ExcMarker != marker {
				return fmt.Errorf("frozen oracle record %q has exception marker %q, want %q", names[i], tc.ExcMarker, marker)
			}
		} else {
			if tc.Stderr == nil {
				return fmt.Errorf("frozen oracle record %q must freeze its stderr", names[i])
			}
			if tc.ExcMarker != "" {
				return fmt.Errorf("frozen oracle record %q carries an unexpected exception marker %q", names[i], tc.ExcMarker)
			}
		}
	}
	if dropped != len(mcpGoldenDroppedStderr) {
		return fmt.Errorf("frozen oracle drops %d stderr records, want %d", dropped, len(mcpGoldenDroppedStderr))
	}
	for kind, want := range mcpGoldenKindCounts {
		if kinds[kind] != want {
			return fmt.Errorf("frozen oracle has %d %s records, want %d", kinds[kind], kind, want)
		}
	}
	return nil
}

// loadMCPGolden validates and indexes testdata/mcprender_golden.json. The
// inventories are asserted before any case loop runs.
func loadMCPGolden(t *testing.T) map[string]mcpGoldenCase {
	t.Helper()
	var bundle struct {
		Names []string        `json:"names"`
		Cases []mcpGoldenCase `json:"cases"`
	}
	if err := json.Unmarshal(readGoldenBundle(t, "mcprender_golden.json"), &bundle); err != nil {
		t.Fatalf("parse frozen oracle: %v", err)
	}
	if err := checkMCPGoldenInventory(bundle.Names, bundle.Cases); err != nil {
		t.Fatalf("frozen mcp-render oracle: %v", err)
	}
	golden := make(map[string]mcpGoldenCase, len(bundle.Cases))
	for i, rec := range bundle.Cases {
		golden[bundle.Names[i]] = rec
	}
	return golden
}

// frozenMCPRecord looks up one frozen record by its identity name.
func frozenMCPRecord(t *testing.T, golden map[string]mcpGoldenCase, name string) mcpGoldenCase {
	t.Helper()
	rec, ok := golden[name]
	if !ok {
		t.Fatalf("frozen record %q missing", name)
	}
	return rec
}

// TestMCPRenderFrozenInventoryControl proves the inventory validation bites: the
// intact bundle validates, while renaming, removing or duplicating a record (all
// in memory, never on disk) fails loudly.
func TestMCPRenderFrozenInventoryControl(t *testing.T) {
	var bundle struct {
		Names []string        `json:"names"`
		Cases []mcpGoldenCase `json:"cases"`
	}
	if err := json.Unmarshal(readGoldenBundle(t, "mcprender_golden.json"), &bundle); err != nil {
		t.Fatalf("parse frozen oracle: %v", err)
	}
	if err := checkMCPGoldenInventory(bundle.Names, bundle.Cases); err != nil {
		t.Fatalf("intact inventory must validate: %v", err)
	}

	renamed := append([]string{}, bundle.Names...)
	renamed[0] = "renamed record"
	if err := checkMCPGoldenInventory(renamed, bundle.Cases); err == nil {
		t.Fatal("a renamed record must fail the inventory validation")
	}

	missing := append(append([]mcpGoldenCase{}, bundle.Cases[:1]...), bundle.Cases[2:]...)
	if err := checkMCPGoldenInventory(bundle.Names, missing); err == nil {
		t.Fatal("a removed record must fail the inventory validation")
	}

	duplicated := append(append([]mcpGoldenCase{}, bundle.Cases...), bundle.Cases[0])
	doubledNames := append(append([]string{}, bundle.Names...), bundle.Names[0])
	if err := checkMCPGoldenInventory(doubledNames, duplicated); err == nil {
		t.Fatal("a duplicated record must fail the inventory validation")
	}
}

// mcpRefCase is one differential scenario for the mcp-render port.
//
// manifest nil models a missing manifest file. recipeRel non-empty models the
// Bash spine passing --recipe-mcp (recipe nil leaves the file absent, proving
// load_mcp's is_file guard). target nil leaves the target file absent.
type mcpRefCase struct {
	name      string
	manifest  *string
	recipeRel string
	recipe    *string
	targetRel string
	target    *string
	agent     string
	mcpKey    string
	dryRun    bool

	// targetDir creates the target as a directory (is_file() is false but
	// write_text() then raises IsADirectoryError).
	targetDir bool
	// unreadableRel chmods that sandbox path 0200 (read denied, write allowed)
	// before running (skipped as root, where the mode is not enforced).
	unreadableRel string
	// tracebackStderr marks the F1-F3 cases where Python fails with an
	// uncaught traceback: only rc / stdout / target bytes are byte-compared,
	// Python stderr must contain pythonExc and Go stderr must be one
	// "error: " line.
	tracebackStderr bool
	pythonExc       string
	// goErrNotContains guards a misattributed message (F3: a read error must
	// not be reported as "not found").
	goErrNotContains string
	// acceptedDivergence is the expected Go stderr for a case the port
	// deliberately no longer reproduces (rc 1, no stdout, target untouched).
	// The frozen record still captures Python's behavior.
	acceptedDivergence *string
	// s5Keeps lists user-authored fragments the accepted S5 divergence must
	// leave in the target instead of the frozen record's whole-key
	// replacement; the fragments are checked instead of target byte equality.
	s5Keeps []string
	// s5Target / s5NoTarget pin the target S5 requires when the frozen record
	// captures Python truncating (or creating) it on a failed render.
	s5Target   *string
	s5NoTarget bool
	// s5Stderr pins the Go stderr of a case whose S5 upgrade notice the frozen
	// record cannot contain.
	s5Stderr *string
	// refusedPrefix pins a case the Codex safety net now refuses (legacy wrote a
	// document that does not parse): rc 1, empty stdout, no target written, and a
	// single error line starting with the prefix.
	refusedPrefix *string
	// managedBlock marks a Codex case whose target ai-specs now writes inside its
	// managed marker block instead of rewriting plain tables: rc and stdout are
	// compared with the frozen record, and the target is checked against the
	// block contract instead of the frozen bytes.
	managedBlock bool
}

const mcpManifestRel = "ai-specs/ai-specs.toml"

// mcpBaseManifest exercises the generic (local + HTTP with headers), list-command
// and env-ref paths in one manifest, used across the agent matrix.
const mcpBaseManifest = `[project]
name = 'mcp'

[mcp.alpha]
command = 'npx'
args = ['-y', '@scope/server']
env = { TOKEN = '$ALPHA_TOKEN', PLAIN = 'value', HOME = '${HOME}' }

[mcp.beta]
type = 'http'
url = 'https://example.test/mcp'
headers = { Authorization = '${env:BETA_TOKEN}', XBare = '$BARE' }
timeout = 30

[mcp.gamma]
command = ['node', 'server.js']
`

func mcpStr(s string) *string { return &s }

// runMCPGo runs the Go port against a fresh sandbox with the same layout the
// ref driver uses, returning stdout/stderr (temp root collapsed to <TEMP>),
// rc and the target bytes.
func runMCPGo(t *testing.T, tc mcpRefCase) (string, string, int, *string) {
	t.Helper()
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, filepath.FromSlash(mcpManifestRel))
	if tc.manifest != nil {
		if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
			t.Fatalf("mkdir manifest dir: %v", err)
		}
		if err := os.WriteFile(manifestPath, []byte(*tc.manifest), 0o644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
	}
	recipePath := ""
	if tc.recipeRel != "" {
		recipePath = filepath.Join(dir, filepath.FromSlash(tc.recipeRel))
		if tc.recipe != nil {
			if err := os.WriteFile(recipePath, []byte(*tc.recipe), 0o644); err != nil {
				t.Fatalf("write recipe: %v", err)
			}
		}
	}
	targetPath := filepath.Join(dir, filepath.FromSlash(tc.targetRel))
	if tc.targetDir {
		if err := os.MkdirAll(targetPath, 0o755); err != nil {
			t.Fatalf("mkdir target dir: %v", err)
		}
	} else if tc.target != nil {
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			t.Fatalf("mkdir target dir: %v", err)
		}
		if err := os.WriteFile(targetPath, []byte(*tc.target), 0o644); err != nil {
			t.Fatalf("write target: %v", err)
		}
	}
	unreadablePath := ""
	if tc.unreadableRel != "" {
		unreadablePath = filepath.Join(dir, filepath.FromSlash(tc.unreadableRel))
		if err := os.Chmod(unreadablePath, 0o200); err != nil {
			t.Fatalf("chmod unreadable: %v", err)
		}
	}
	var out, errBuf bytes.Buffer
	rc := RenderMCPFile(manifestPath, tc.agent, targetPath, tc.mcpKey, RenderMCPOptions{
		RecipeMCPPath: recipePath,
		DryRun:        tc.dryRun,
	}, &out, &errBuf)
	if unreadablePath != "" {
		if err := os.Chmod(unreadablePath, 0o644); err != nil {
			t.Fatalf("restore readable: %v", err)
		}
	}

	norm := func(s string) string { return strings.ReplaceAll(s, dir, "<TEMP>") }
	var targetB64 *string
	if data, err := os.ReadFile(targetPath); err == nil {
		if tc.name == "json nan infinity literals" && !json.Valid(data) {
			t.Errorf("regenerated target is not valid JSON: %q", data)
		}
		b := base64.StdEncoding.EncodeToString(data)
		targetB64 = &b
	}
	if tc.name == "json nan infinity literals" {
		if backup, err := os.ReadFile(targetPath + ".bak"); err != nil || string(backup) != *tc.target {
			t.Errorf("backup = %q (%v), want %q", backup, err, *tc.target)
		}
	}
	return norm(out.String()), norm(errBuf.String()), rc, targetB64
}

// s5TargetDiffers reports whether the case pins an accepted S5 divergence in the
// written target instead of Python's frozen bytes.
func (tc mcpRefCase) s5TargetDiffers() bool {
	return tc.s5Keeps != nil || tc.s5Target != nil || tc.s5NoTarget
}

// checkS5Target asserts the accepted S5 outcome: user-authored fragments the
// whole-key replacement used to destroy are still in the target, or (for a
// failed render) the target is exactly what it was, never truncated.
func checkS5Target(tc mcpRefCase, got *string) error {
	if tc.s5NoTarget {
		if got != nil {
			return fmt.Errorf("target must not be written, got %q", *got)
		}
		return nil
	}
	if tc.s5Target != nil {
		want := base64.StdEncoding.EncodeToString([]byte(*tc.s5Target))
		if got == nil || *got != want {
			return fmt.Errorf("target must stay byte-identical: got %s want %s", derefString(got), want)
		}
	}
	if len(tc.s5Keeps) > 0 {
		if got == nil {
			return fmt.Errorf("no target was written")
		}
		raw, err := base64.StdEncoding.DecodeString(*got)
		if err != nil {
			return err
		}
		for _, fragment := range tc.s5Keeps {
			if !strings.Contains(string(raw), fragment) {
				return fmt.Errorf("user-authored %q was not preserved:\n%s", fragment, raw)
			}
		}
	}
	return nil
}

// checkManagedBlockText asserts the managed-block contract for a Codex target
// (or its dry-run rendering) whose frozen record froze the legacy plain-table
// rewrite: both markers appear exactly once, the frozen target bytes survive as
// an untouched prefix, and the result parses.
func checkManagedBlockText(t *testing.T, text string, tc mcpRefCase) {
	t.Helper()
	if text == "" {
		t.Errorf("no target was written")
		return
	}
	if strings.Count(text, mcpTOMLBlockBegin) != 1 || strings.Count(text, mcpTOMLBlockEnd) != 1 {
		t.Errorf("managed block markers missing or duplicated:\n%s", text)
		return
	}
	outside := text[:strings.Index(text, mcpTOMLBlockBegin)]
	switch {
	case tc.target != nil && !strings.HasPrefix(outside, *tc.target):
		t.Errorf("outside bytes not preserved\n--- got ---\n%q\n--- want prefix ---\n%q", outside, *tc.target)
	case tc.target == nil && outside != "":
		t.Errorf("a fresh target must hold only the block, got %q", outside)
	}
	if _, err := toml.Parse([]byte(text)); err != nil {
		t.Errorf("written document does not parse: %v\n%s", err, text)
	}
}

// TestMCPRenderDifferential requires byte equality of the written file bytes,
// stdout, stderr and exit code across the Go port and the frozen records captured
// from the REAL mcp-render.py (PR2-B S11).
func TestMCPRenderDifferential(t *testing.T) {
	// The frozen bytes pin the translation of entries left to the agent.
	disableMCPLaunch(t)
	golden := loadMCPGolden(t)

	for _, tc := range mcpRenderCases() {
		t.Run(tc.name, func(t *testing.T) {
			if tc.unreadableRel != "" && os.Geteuid() == 0 {
				t.Skip("chmod 000 does not deny reads as root")
			}
			ref := frozenMCPRecord(t, golden, tc.name)
			if tc.tracebackStderr != (ref.Stderr == nil) {
				t.Fatalf("frozen record stderr/dropped mismatch (traceback=%v)", tc.tracebackStderr)
			}
			goOut, goErr, goRC, goTarget := runMCPGo(t, tc)
			if tc.managedBlock {
				if goRC != ref.RC || (!tc.dryRun && goOut != ref.Stdout) {
					t.Errorf("managed block case: rc=%d stdout=%q (want rc=%d stdout=%q)",
						goRC, goOut, ref.RC, ref.Stdout)
				}
				if tc.dryRun {
					// The dry-run banner line precedes the rendered content.
					_, content, _ := strings.Cut(goOut, "\n")
					checkManagedBlockText(t, content, tc)
				} else if goTarget == nil {
					checkManagedBlockText(t, "", tc)
				} else if raw, derr := base64.StdEncoding.DecodeString(*goTarget); derr != nil {
					t.Errorf("decode target: %v", derr)
				} else {
					checkManagedBlockText(t, string(raw), tc)
				}
				return
			}
			if tc.refusedPrefix != nil {
				if goRC != 1 || goOut != "" || goTarget != nil || !strings.HasPrefix(goErr, *tc.refusedPrefix) {
					t.Errorf("refused case: rc=%d stdout=%q stderr=%q target=%v", goRC, goOut, goErr, goTarget)
				}
				return
			}
			// Accepted divergence (S4, Robert 2026-11-18): a recipe MCP input
			// carrying a bare NaN/Infinity is refused instead of written into the
			// target, so ai-specs never poisons its own JSON/TOML output.
			if tc.acceptedDivergence != nil {
				if goRC != 1 || goOut != "" || goErr != *tc.acceptedDivergence || goTarget != nil {
					t.Errorf("accepted divergence: rc=%d stdout=%q stderr=%q target=%v",
						goRC, goOut, goErr, goTarget)
				}
				return
			}
			// Accepted divergence (Robert, 2026-11-18): infinities are written as
			// the valid JSON numbers 1e999/-1e999 instead of Python's bare
			// Infinity, so the next sync does not treat its own output as invalid.
			if goTarget != nil && tc.name == "existing json numeric extremes round-trip" {
				raw, _ := base64.StdEncoding.DecodeString(*goTarget)
				legacy := strings.ReplaceAll(strings.ReplaceAll(string(raw), "-1e999", "-Infinity"), "1e999", "Infinity")
				b := base64.StdEncoding.EncodeToString([]byte(legacy))
				goTarget = &b
			}

			switch tc.name {
			case "invalid json becomes empty object", "json raw control char rejected", "target invalid utf8 json", "json nan infinity literals":
				// S4 adds recovery without changing the regenerated bytes.
				ref = frozenMCPRecord(t, golden, "claude .mcp.json mcpServers")
				ref.Stderr = mcpStr("warning: invalid JSON in <TEMP>/.mcp.json; backed up to <TEMP>/.mcp.json.bak\n")
				tc.tracebackStderr = false
			}

			if goOut != ref.Stdout {
				t.Errorf("stdout differs\n--- go ---\n%q\n--- frozen ---\n%q", goOut, ref.Stdout)
			}
			if goRC != ref.RC {
				t.Errorf("rc: go=%d frozen=%d", goRC, ref.RC)
			}
			if !govPtrEqual(goTarget, ref.TargetB64) && !tc.s5TargetDiffers() {
				t.Errorf("target bytes differ\n  go:     %s\n  frozen: %s",
					derefString(goTarget), derefString(ref.TargetB64))
			}
			if tc.s5TargetDiffers() {
				if err := checkS5Target(tc, goTarget); err != nil {
					t.Errorf("accepted S5 divergence: %v", err)
				}
			}
			if tc.tracebackStderr {
				// Only the exception-type marker is frozen here; Python's stderr
				// is an unreproducible traceback embedding host paths.
				if ref.ExcMarker != tc.pythonExc {
					t.Errorf("frozen exception marker %q, want %q", ref.ExcMarker, tc.pythonExc)
				}
				lines := strings.Split(strings.TrimSuffix(goErr, "\n"), "\n")
				if len(lines) != 1 || !strings.HasPrefix(lines[0], "error: ") {
					t.Errorf("go stderr is not exactly one `error: ` line: %q", goErr)
				}
				if tc.goErrNotContains != "" && strings.Contains(goErr, tc.goErrNotContains) {
					t.Errorf("go stderr must not contain %q: %q", tc.goErrNotContains, goErr)
				}
				return
			}
			wantErr := *ref.Stderr
			if tc.s5Stderr != nil {
				wantErr = *tc.s5Stderr
			}
			if goErr != wantErr {
				t.Errorf("stderr differs\n--- go ---\n%q\n--- want ---\n%q", goErr, wantErr)
			}
		})
	}
}

// TestMCPRenderDryRunSurrogateFails pins the --dry-run leg of the F5 check that
// the differential cannot cover: the Python reference prints through
// contextlib.redirect_stdout(io.StringIO()), which does not encode and so does
// not raise, and a lone surrogate cannot survive the ref driver's JSON
// round-trip back into Go. On a real UTF-8 stdout Python's print() raises
// UnicodeEncodeError (rc 1); the port fails before printing anything.
func TestMCPRenderDryRunSurrogateFails(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "ai-specs.toml")
	if err := os.WriteFile(manifestPath, []byte(mcpBaseManifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	recipePath := filepath.Join(dir, "recipe-mcp.json")
	if err := os.WriteFile(recipePath, []byte(`{"\ud800": {"command": "d"}}`), 0o644); err != nil {
		t.Fatalf("write recipe: %v", err)
	}
	targetPath := filepath.Join(dir, ".codex", "config.toml")

	var out, errBuf bytes.Buffer
	rc := RenderMCPFile(manifestPath, "codex", targetPath, "mcp_servers", RenderMCPOptions{
		RecipeMCPPath: recipePath,
		DryRun:        true,
	}, &out, &errBuf)
	if rc != 1 {
		t.Errorf("rc: got %d want 1", rc)
	}
	if out.Len() != 0 {
		t.Errorf("stdout: got %q want empty", out.String())
	}
	lines := strings.Split(strings.TrimSuffix(errBuf.String(), "\n"), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "error: ") {
		t.Errorf("stderr is not exactly one `error: ` line: %q", errBuf.String())
	}
	if _, err := os.Stat(targetPath); !os.IsNotExist(err) {
		t.Errorf("dry-run must not create the target: stat err=%v", err)
	}
}

// mcpDeepJSON returns a JSON document nested `depth` arrays deep, generated
// programmatically (100k levels is ~200 KB, too heavy to ship as a Python
// differential fixture).
func mcpDeepJSON(depth int) string {
	return strings.Repeat("[", depth) + "0" + strings.Repeat("]", depth)
}

// mcpRunRender writes the base manifest into dir and runs RenderMCPFile with
// recipe ("" = flag absent), returning stdout, rc and stderr.
func mcpRunRender(t *testing.T, dir, agent, target, mcpKey, recipe string) (string, int, string) {
	t.Helper()
	manifestPath := filepath.Join(dir, "ai-specs.toml")
	if err := os.WriteFile(manifestPath, []byte(mcpBaseManifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	var out, errBuf bytes.Buffer
	rc := RenderMCPFile(manifestPath, agent, target, mcpKey, RenderMCPOptions{RecipeMCPPath: recipe}, &out, &errBuf)
	return out.String(), rc, errBuf.String()
}

// TestMCPRenderJSONDepthLimit pins recovery for target depth overflow while
// preserving the refusal for an over-limit --recipe-mcp input.
func TestMCPRenderJSONDepthLimit(t *testing.T) {
	dir := t.TempDir()
	over := mcpDeepJSON(mcpJSONMaxDepth + 1)

	atLimit := filepath.Join(dir, "at-limit.json")
	if err := os.WriteFile(atLimit, []byte(mcpDeepJSON(mcpJSONMaxDepth)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, rc, stderr := mcpRunRender(t, dir, "claude", atLimit, "mcpServers", ""); rc != 0 || stderr != "" {
		t.Fatalf("at limit: rc=%d want 0 (stderr: %s)", rc, stderr)
	}

	target := filepath.Join(dir, "over-limit.json")
	if err := os.WriteFile(target, []byte(over), 0o644); err != nil {
		t.Fatal(err)
	}
	wantOut := fmt.Sprintf("  ✓ claude → %s (3 server(s))\n", target)
	wantErr := fmt.Sprintf("warning: invalid JSON in %s; backed up to %s.bak\n", target, target)
	if out, rc, stderr := mcpRunRender(t, dir, "claude", target, "mcpServers", ""); rc != 0 || out != wantOut || stderr != wantErr {
		t.Errorf("target over limit: rc=%d stdout=%q stderr=%q", rc, out, stderr)
	}
	if got, err := os.ReadFile(target + ".bak"); err != nil || string(got) != over {
		t.Errorf("backup: got %d bytes (%v), want %d", len(got), err, len(over))
	}
	if got, err := os.ReadFile(target); err != nil || !json.Valid(got) || !bytes.Contains(got, []byte(`"mcpServers"`)) {
		t.Errorf("regenerated target: got %d bytes (%v)", len(got), err)
	}

	recipe := filepath.Join(dir, "deep-recipe.json")
	if err := os.WriteFile(recipe, []byte(over), 0o644); err != nil {
		t.Fatal(err)
	}
	fresh := filepath.Join(dir, "fresh.json")
	if out, rc, stderr := mcpRunRender(t, dir, "claude", fresh, "mcpServers", recipe); rc != 1 || out != "" || !strings.HasPrefix(stderr, "error: ") {
		t.Fatalf("recipe over limit: rc=%d stdout=%q stderr=%q", rc, out, stderr)
	}
	if _, err := os.Stat(fresh); !os.IsNotExist(err) {
		t.Errorf("recipe failure must write nothing: stat err=%v", err)
	}
}

// TestMCPRenderSurrogateFailureLeavesTargetIntact pins the accepted S5
// divergence from F5: Python's write_text() opens (and truncates) the target
// before it fails to encode, so a failed render used to destroy the user's
// file. The port refuses before touching it, so the bytes stay as they were.
func TestMCPRenderSurrogateFailureLeavesTargetIntact(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a read-only file is not enforced as root")
	}
	dir := t.TempDir()
	recipe := filepath.Join(dir, "recipe-mcp.json")
	if err := os.WriteFile(recipe, []byte(`{"\ud800": {"command": "d"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "config.toml")
	original := "[user]\nx = 1\n"
	if err := os.WriteFile(target, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o444); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(target, 0o644)

	out, rc, stderr := mcpRunRender(t, dir, "codex", target, "mcp_servers", recipe)
	// The name is rendered as a quoted key, and a lone surrogate is not a TOML
	// scalar, so the render is refused before the target is opened.
	if rc != 1 || out != "" || !strings.Contains(stderr, "refusing to rewrite Codex MCP config") {
		t.Fatalf("rc=%d stdout=%q stderr=%q", rc, out, stderr)
	}
	if got, _ := os.ReadFile(target); string(got) != original {
		t.Errorf("target changed: got %q want %q", got, original)
	}
}

func mcpRenderCases() []mcpRefCase {
	return []mcpRefCase{
		// --- every MCP agent in the platform.sh matrix, real path/key ---
		{name: "claude .mcp.json mcpServers", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers"},
		{name: "cursor .cursor/mcp.json mcpServers", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".cursor/mcp.json", agent: "cursor", mcpKey: "mcpServers"},
		{name: "opencode opencode.json mcp", manifest: mcpStr(mcpBaseManifest),
			targetRel: "opencode.json", agent: "opencode", mcpKey: "mcp"},
		{name: "codex .codex/config.toml mcp_servers", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".codex/config.toml", agent: "codex", mcpKey: "mcp_servers", managedBlock: true},
		{name: "gemini .gemini/settings.json mcpServers", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".gemini/settings.json", agent: "gemini", mcpKey: "mcpServers"},
		{name: "pi .pi/mcp.json mcpServers", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".pi/mcp.json", agent: "pi", mcpKey: "mcpServers"},
		{name: "omp .omp/mcp.json mcpServers", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".omp/mcp.json", agent: "omp", mcpKey: "mcpServers"},

		// --- existing JSON: foreign keys preserved in order, duplicate keys,
		// non-ASCII + astral, floats, ints vs floats ---
		{
			name:      "existing json preserves keys order duplicates and unicode",
			manifest:  mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			target:   mcpStr(`{"emoji": "🚀", "café": "naïve", "dup": 1, "z": 2, "dup": 3, "pi": 3.14, "n": 7, "whole": 2.0, "exp": 1e3, "neg": -0, "mcpServers": {"keep": {"command": "x"}}}`),
			s5Keeps:  []string{`"keep"`},
			s5Stderr: mcpStr("    ! <TEMP>/.mcp.json: MCP servers not recorded as ai-specs-managed: keep (remove them if ai-specs generated them)\n"),
		},
		{
			name:      "existing json numeric extremes round-trip",
			manifest:  mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			target: mcpStr(`{"big": 123456789012345678901234567890, "ovf": 1e400, "novf": -1e400, "negzero": -0, "tiny": 1e-400, "mcpServers": {}}`),
		},
		{name: "invalid json becomes empty object", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			target: mcpStr(`{not valid json`)},
		{name: "json array becomes empty object", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			target: mcpStr(`[1, 2, 3]`)},
		{name: "json scalar becomes empty object", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			target: mcpStr(`"just a string"`)},

		// --- opencode $schema handling ---
		{name: "opencode schema not first is promoted", manifest: mcpStr(mcpBaseManifest),
			targetRel: "opencode.json", agent: "opencode", mcpKey: "mcp",
			target: mcpStr(`{"theme": "dark", "$schema": "https://custom/schema.json", "other": 1}`)},
		{name: "opencode schema default inserted", manifest: mcpStr(mcpBaseManifest),
			targetRel: "opencode.json", agent: "opencode", mcpKey: "mcp",
			target: mcpStr(`{"theme": "dark"}`)},
		{name: "opencode schema null preserved", manifest: mcpStr(mcpBaseManifest),
			targetRel: "opencode.json", agent: "opencode", mcpKey: "mcp",
			target: mcpStr(`{"$schema": null}`)},

		// --- recipe-mcp merge (recipe overrides, new keys append) + absent file ---
		{
			name:      "recipe mcp merges and overrides",
			manifest:  mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			recipeRel: "recipe-mcp.json",
			recipe:    mcpStr(`{"alpha": {"command": "override", "args": ["z"]}, "delta": {"command": "d", "env": {"K": "$D_VAR"}}}`),
		},
		{
			name:      "recipe mcp big integer json agent",
			manifest:  mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			recipeRel: "recipe-mcp.json",
			recipe:    mcpStr(`{"big": {"command": "d", "timeout": 123456789012345678901234567890}}`),
		},
		{
			name:      "recipe mcp big integer codex toml",
			manifest:  mcpStr(mcpBaseManifest),
			targetRel: ".codex/config.toml", agent: "codex", mcpKey: "mcp_servers",
			recipeRel:    "recipe-mcp.json",
			recipe:       mcpStr(`{"big": {"command": "d", "timeout": 123456789012345678901234567890}}`),
			managedBlock: true,
		},
		{
			name:      "recipe mcp non-object json ignored",
			manifest:  mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			recipeRel: "recipe-mcp.json",
			recipe:    mcpStr(`["not", "a", "dict"]`),
		},
		{
			name:      "recipe mcp missing file is ignored",
			manifest:  mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			recipeRel: "recipe-mcp.json", // flag given, file never created
		},

		// --- TOML merge: prior blocks, trailing user tables, blank lines, CRLF ---
		{
			name:      "codex strips prior blocks and keeps user tables",
			manifest:  mcpStr(mcpBaseManifest),
			targetRel: ".codex/config.toml", agent: "codex", mcpKey: "mcp_servers",
			target:  mcpStr("# user comment\n\n[user_table]\nx = 1\n\n[mcp_servers.old]\ncommand = \"old\"\n\n[mcp_servers.old.env]\nA = \"1\"\n\n[after]\ny = 2\n\n\n"),
			s5Keeps: []string{"[mcp_servers.old]", "[mcp_servers.old.env]"}, s5Stderr: mcpStr("    ! <TEMP>/.codex/config.toml: MCP servers not recorded as ai-specs-managed: old (remove them if ai-specs generated them)\n"),
		},
		{
			name:      "codex CRLF lines",
			manifest:  mcpStr(mcpBaseManifest),
			targetRel: ".codex/config.toml", agent: "codex", mcpKey: "mcp_servers",
			target:   mcpStr("[user_table]\r\nx = 1\r\n\r\n[mcp_servers.old]\r\ncommand = \"old\"\r\n"),
			s5Keeps:  []string{"[mcp_servers.old]"},
			s5Stderr: mcpStr("    ! <TEMP>/.codex/config.toml: MCP servers not recorded as ai-specs-managed: old (remove them if ai-specs generated them)\n"),
		},

		// --- env-ref regex quirks (Python `$` before trailing newline; optional
		// independent braces; lowercase/bare forms) ---
		{
			name:      "env ref quirks generic",
			manifest:  mcpStr("[mcp.q]\ncommand = 'x'\nenv = { A = '$ALPHA', B = '${BETA}', C = '${GAMMA', D = 'DELTA}', E = '$lower', F = '$1BAD', G = '$', H = \"$OK\\n\" }\n"),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			// Accepted divergence: the frozen record treats ${GAMMA and a trailing
			// newline as references; a malformed reference now stays literal.
			s5Keeps: []string{`"C": "${GAMMA"`, `"H": "$OK\n"`},
		},
		{
			name:      "env ref quirks opencode local",
			manifest:  mcpStr("[mcp.q]\ncommand = 'x'\nargs = ['$A', '${B}', '$lower', 'plain']\nenv = { A = '$ALPHA', B = '${BETA}', H = \"$OK\\n\" }\n"),
			targetRel: "opencode.json", agent: "opencode", mcpKey: "mcp",
			s5Keeps: []string{`"H": "$OK\n"`},
		},
		{
			name:      "opencode remote url stays literal",
			manifest:  mcpStr("[mcp.r]\ntype = 'http'\nurl = 'https://x/$TOKEN/${env:OTHER}'\nheaders = { H = '${env:X}' }\n"),
			targetRel: "opencode.json", agent: "opencode", mcpKey: "mcp",
		},

		// --- empty / missing manifest ---
		{name: "missing manifest rc 1", manifest: nil,
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers"},
		{name: "manifest without mcp entries skips", manifest: mcpStr("[project]\nname = 'x'\n"),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers"},

		// --- dry-run for both formats ---
		{name: "dry-run json", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers", dryRun: true},
		{name: "dry-run toml", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".codex/config.toml", agent: "codex", mcpKey: "mcp_servers", dryRun: true,
			managedBlock: true},

		// --- F1: existing target cannot be read (Python read_text raises) ---
		{name: "target unreadable json", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			target: mcpStr(`{"keep": 1}`), unreadableRel: ".mcp.json",
			tracebackStderr: true, pythonExc: "PermissionError"},
		{name: "target unreadable toml", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".codex/config.toml", agent: "codex", mcpKey: "mcp_servers",
			target: mcpStr("[user]\nx = 1\n"), unreadableRel: ".codex/config.toml",
			tracebackStderr: true, pythonExc: "PermissionError"},
		{name: "target invalid utf8 json", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			target:          mcpStr("\xff\xfe{}"),
			tracebackStderr: true, pythonExc: "UnicodeDecodeError"},
		{name: "target invalid utf8 toml", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".codex/config.toml", agent: "codex", mcpKey: "mcp_servers",
			target:          mcpStr("\xff\xfe[user]\n"),
			tracebackStderr: true, pythonExc: "UnicodeDecodeError"},
		{name: "target is a directory", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			targetDir: true, tracebackStderr: true, pythonExc: "IsADirectoryError"},

		// --- F2: recipe-mcp file cannot be read ---
		{name: "recipe mcp unreadable", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			recipeRel: "recipe-mcp.json", recipe: mcpStr(`{"delta": {"command": "d"}}`),
			unreadableRel:   "recipe-mcp.json",
			tracebackStderr: true, pythonExc: "PermissionError"},
		{name: "recipe mcp invalid utf8", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			recipeRel: "recipe-mcp.json", recipe: mcpStr("\xff\xfe{}"),
			tracebackStderr: true, pythonExc: "UnicodeDecodeError"},
		{name: "recipe mcp invalid json ignored", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			recipeRel: "recipe-mcp.json", recipe: mcpStr(`{"delta": `)},

		// --- F3: manifest exists but cannot be read ---
		{name: "manifest unreadable", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			unreadableRel:   mcpManifestRel,
			tracebackStderr: true, pythonExc: "PermissionError",
			goErrNotContains: "not found"},
		{name: "manifest invalid utf8", manifest: mcpStr("\xff\xfe[mcp.a]\n"),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			tracebackStderr: true, pythonExc: "UnicodeDecodeError"},

		// --- F4: json.loads literals NaN/Infinity/-Infinity + lone surrogates ---
		{name: "json nan infinity literals", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			target: mcpStr(`{"n": NaN, "p": Infinity, "m": -Infinity, "mcpServers": {}}`)},
		{name: "json lone surrogate escape", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			target: mcpStr(`{"s": "\ud800", "pair": "\ud83d\ude00", "mcpServers": {}}`)},
		{name: "json raw control char rejected", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			target: mcpStr("{\"a\": \"x\x01y\", \"mcpServers\": {}}")},
		{name: "recipe json nan json agent", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			recipeRel: "recipe-mcp.json",
			recipe:    mcpStr(`{"delta": {"command": "d", "env": {"K": NaN, "I": Infinity, "J": -Infinity}}}`),
			// Python writes the bare constants into the target.
			acceptedDivergence: mcpStr("error: <TEMP>/recipe-mcp.json: invalid JSON: non-finite constant NaN/Infinity\n")},
		{name: "recipe json nan codex toml", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".codex/config.toml", agent: "codex", mcpKey: "mcp_servers",
			recipeRel: "recipe-mcp.json",
			recipe:    mcpStr(`{"delta": {"command": "d", "env": {"K": NaN, "I": Infinity, "J": -Infinity}}}`),
			// Python writes nan/inf/-inf into the TOML env table.
			acceptedDivergence: mcpStr("error: <TEMP>/recipe-mcp.json: invalid JSON: non-finite constant NaN/Infinity\n")},
		{name: "recipe lone surrogate codex toml", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".codex/config.toml", agent: "codex", mcpKey: "mcp_servers",
			recipeRel: "recipe-mcp.json",
			recipe:    mcpStr(`{"delta": {"command": "d", "env": {"K": "\ud800"}}}`),
			// Legacy wrote `env = { K = "\ud800" }`, which no TOML parser accepts:
			// the safety net refuses instead of writing an unreadable config.
			refusedPrefix: mcpStr("error: <TEMP>/.codex/config.toml: refusing to rewrite Codex MCP config: merged document does not parse: toml:")},

		// --- F5: a lone surrogate that reaches the rendered content raw. JSON
		// and TOML *values* escape it via json.dumps, but a raw TOML table name
		// ([mcp_servers.<name>]) or inline-table key does not, so Python's
		// write_text re-encode raises UnicodeEncodeError (rc 1; write_text opens
		// the target before encoding, so the file is left created/truncated
		// empty). JSON targets are unaffected (ensure_ascii).
		{name: "surrogate server name codex toml truncates existing target", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".codex/config.toml", agent: "codex", mcpKey: "mcp_servers",
			target:          mcpStr("[user]\nx = 1\n"),
			recipeRel:       "recipe-mcp.json",
			recipe:          mcpStr(`{"\ud800": {"command": "d"}}`),
			tracebackStderr: true, pythonExc: "UnicodeEncodeError",
			s5Target: mcpStr("[user]\nx = 1\n")},
		{name: "surrogate server name codex toml creates empty target", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".codex/config.toml", agent: "codex", mcpKey: "mcp_servers",
			recipeRel:       "recipe-mcp.json",
			recipe:          mcpStr(`{"\ud800": {"command": "d"}}`),
			tracebackStderr: true, pythonExc: "UnicodeEncodeError",
			s5NoTarget: true},
		{name: "surrogate env key codex toml truncates existing target", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".codex/config.toml", agent: "codex", mcpKey: "mcp_servers",
			target:          mcpStr("[user]\nx = 1\n"),
			recipeRel:       "recipe-mcp.json",
			recipe:          mcpStr(`{"delta": {"command": "d", "env": {"\ud800": "v"}}}`),
			tracebackStderr: true, pythonExc: "UnicodeEncodeError",
			s5Target: mcpStr("[user]\nx = 1\n")},
		{name: "surrogate server name json escaped is unaffected", manifest: mcpStr(mcpBaseManifest),
			targetRel: ".mcp.json", agent: "claude", mcpKey: "mcpServers",
			recipeRel: "recipe-mcp.json",
			recipe:    mcpStr(`{"\ud800": {"command": "d"}}`)},
	}
}
