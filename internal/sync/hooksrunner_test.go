package sync

// Contract tests for the native recipe hooks runner (GO-07 S13 PR4a).
//
// RunRecipeHooks mirrors the Python authority execute_hooks
// (lib/_internal/recipe-materialize.py:3069): it walks recipe.Hooks in
// declaration order, validates the merged config, writes the bootstrap-board
// marker, prints the deferred-action info lines, and warns on an unknown
// action. The runner is added, not wired; S14 owns the sync-pipeline wiring.
//
// The differential test at the bottom compares against the frozen oracle bundle
// testdata/hooksrunner_golden.json (captured once from the real Python module via
// testdata/hooksrunner_ref.py, PR2-B S9) and requires the marker file bytes, the
// raised error string and the captured info/warning lines scenario by scenario.
//
// The two regex-divergence tests compare against the frozen snapshot of the
// standard-library Python re.fullmatch verdicts in
// testdata/hooksrunner_re_golden.json (GO-20 U2e T5 PR4a S4), so they never run
// an interpreter and never read lib/.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/projectcache"
)

// --- frozen oracle ----------------------------------------------------------

// hooksRunnerGoldenCase is one frozen record of testdata/hooksrunner_golden.json:
// the properties the live differential compared — the raised error string, stdout,
// stderr and the bootstrap-board marker bytes (Marker nil when the oracle wrote
// no marker). The capture scanned every frozen string for host paths and found
// none, so the bundle carries no host-path token.
type hooksRunnerGoldenCase struct {
	Kind   string  `json:"kind"` // differential | repr
	Error  string  `json:"error"`
	Stdout string  `json:"stdout"`
	Stderr string  `json:"stderr"`
	Marker *string `json:"marker,omitempty"`
}

// hooksRunnerGoldenIdentity is one entry of the hard-coded identity inventory.
type hooksRunnerGoldenIdentity struct {
	Kind, Name string
	Marker     bool
}

// hooksRunnerGoldenInventory is the hard-coded identity inventory of the frozen
// bundle: the exact case names in capture order, their kind and whether the
// oracle wrote a bootstrap marker. It is an independent oracle of coverage, kept
// in the test and never derived from the bundle, so a missing, renamed,
// duplicated or reordered record fails before any case loop runs.
var hooksRunnerGoldenInventory = []hooksRunnerGoldenIdentity{
	{"differential", "all actions in declaration order", true},
	{"differential", "bootstrap marker with defaults", true},
	{"differential", "bootstrap marker with config values", true},
	{"differential", "required field missing", false},
	{"differential", "field not present is skipped", false},
	{"differential", "first missing field wins declaration order", false},
	{"differential", "board_id shortLink rejected", false},
	{"differential", "board_id 24-hex regex matches", false},
	{"differential", "board_id regex mismatch", false},
	{"differential", "slug regex matches", false},
	{"differential", "slug regex mismatch", false},
	{"repr", "nested map", false},
	{"repr", "nil inside a slice", false},
}

// hooksRunnerGoldenKindCounts is the per-kind count of the inventory above.
var hooksRunnerGoldenKindCounts = map[string]int{"differential": 11, "repr": 2}

// checkHooksRunnerGoldenInventory validates one loaded bundle against the
// hard-coded identity, per-kind and marker inventories. It is pure so the
// focused control can run it against a mutated in-memory copy.
func checkHooksRunnerGoldenInventory(names []string, cases []hooksRunnerGoldenCase) error {
	if len(names) != len(hooksRunnerGoldenInventory) {
		return fmt.Errorf("frozen oracle has %d names, want %d", len(names), len(hooksRunnerGoldenInventory))
	}
	if len(cases) != len(names) {
		return fmt.Errorf("frozen oracle has %d records for %d names", len(cases), len(names))
	}
	seen := make(map[string]bool, len(names))
	kinds := map[string]int{}
	for i, tc := range cases {
		want := hooksRunnerGoldenInventory[i]
		if names[i] != want.Name {
			return fmt.Errorf("frozen oracle record %d is %q, want %q (identity mismatch)", i, names[i], want.Name)
		}
		if seen[names[i]] {
			return fmt.Errorf("frozen oracle duplicates record %q", names[i])
		}
		seen[names[i]] = true
		if tc.Kind != want.Kind {
			return fmt.Errorf("frozen oracle record %q has kind %q, want %q", names[i], tc.Kind, want.Kind)
		}
		kinds[tc.Kind]++
		if (tc.Marker != nil) != want.Marker {
			return fmt.Errorf("frozen oracle record %q has marker=%v, want %v", names[i], tc.Marker != nil, want.Marker)
		}
	}
	for kind, want := range hooksRunnerGoldenKindCounts {
		if kinds[kind] != want {
			return fmt.Errorf("frozen oracle has %d %s records, want %d", kinds[kind], kind, want)
		}
	}
	return nil
}

// loadHooksRunnerGolden validates and indexes testdata/hooksrunner_golden.json.
// The inventory is asserted before any case loop runs.
func loadHooksRunnerGolden(t *testing.T) map[string]hooksRunnerGoldenCase {
	t.Helper()
	var bundle struct {
		Names []string                `json:"names"`
		Cases []hooksRunnerGoldenCase `json:"cases"`
	}
	if err := json.Unmarshal(readGoldenBundle(t, "hooksrunner_golden.json"), &bundle); err != nil {
		t.Fatalf("parse frozen oracle: %v", err)
	}
	if err := checkHooksRunnerGoldenInventory(bundle.Names, bundle.Cases); err != nil {
		t.Fatalf("frozen hooks-runner oracle: %v", err)
	}
	golden := make(map[string]hooksRunnerGoldenCase, len(bundle.Cases))
	for i, rec := range bundle.Cases {
		golden[bundle.Names[i]] = rec
	}
	return golden
}

// frozenHooksRunnerRecord looks up one frozen record by its identity name.
func frozenHooksRunnerRecord(t *testing.T, golden map[string]hooksRunnerGoldenCase, name string) hooksRunnerGoldenCase {
	t.Helper()
	rec, ok := golden[name]
	if !ok {
		t.Fatalf("frozen record %q missing", name)
	}
	return rec
}

// TestHooksRunnerFrozenInventoryControl proves the inventory validation bites:
// the intact bundle validates, while renaming, removing or duplicating a record
// (all in memory, never on disk) fails loudly.
func TestHooksRunnerFrozenInventoryControl(t *testing.T) {
	var bundle struct {
		Names []string                `json:"names"`
		Cases []hooksRunnerGoldenCase `json:"cases"`
	}
	if err := json.Unmarshal(readGoldenBundle(t, "hooksrunner_golden.json"), &bundle); err != nil {
		t.Fatalf("parse frozen oracle: %v", err)
	}
	if err := checkHooksRunnerGoldenInventory(bundle.Names, bundle.Cases); err != nil {
		t.Fatalf("intact inventory must validate: %v", err)
	}

	renamed := append([]string{}, bundle.Names...)
	renamed[0] = "renamed record"
	if err := checkHooksRunnerGoldenInventory(renamed, bundle.Cases); err == nil {
		t.Fatal("a renamed record must fail the inventory validation")
	}

	missing := append(append([]hooksRunnerGoldenCase{}, bundle.Cases[:1]...), bundle.Cases[2:]...)
	if err := checkHooksRunnerGoldenInventory(bundle.Names, missing); err == nil {
		t.Fatal("a removed record must fail the inventory validation")
	}

	duplicated := append(append([]hooksRunnerGoldenCase{}, bundle.Cases...), bundle.Cases[0])
	doubledNames := append(append([]string{}, bundle.Names...), bundle.Names[0])
	if err := checkHooksRunnerGoldenInventory(doubledNames, duplicated); err == nil {
		t.Fatal("a duplicated record must fail the inventory validation")
	}

	mutated := append([]hooksRunnerGoldenCase{}, bundle.Cases...)
	mutated[0].Marker = nil
	if err := checkHooksRunnerGoldenInventory(bundle.Names, mutated); err == nil {
		t.Fatal("a mutated marker presence must fail the inventory validation")
	}
}

// hooksRunnerCatalog is the shared fixture catalog: one recipe per action and
// validation branch. Each recipe is a real recipe.toml read by both legs.
func hooksRunnerCatalog(t *testing.T) string {
	t.Helper()
	catalog := t.TempDir()
	header := syncRecipeHeader
	writeSyncCatalogRecipe(t, catalog, "hookorder", header("hookorder", "hookorder")+
		"[[hooks]]\nevent = \"sync\"\naction = \"link-tracker-item\"\n"+
		"[[hooks]]\nevent = \"sync\"\naction = \"bootstrap-board\"\n"+
		"[[hooks]]\nevent = \"sync\"\naction = \"sync-item-state\"\n"+
		"[[hooks]]\nevent = \"sync\"\naction = \"comment-verification\"\n"+
		"[[hooks]]\nevent = \"sync\"\naction = \"not-a-real-action\"\n"+
		"[[hooks]]\nevent = \"sync\"\naction = \"validate-config\"\n")
	writeSyncCatalogRecipe(t, catalog, "hookbootstrap", header("hookbootstrap", "hookbootstrap")+
		"[[hooks]]\nevent = \"sync\"\naction = \"bootstrap-board\"\n")
	writeSyncCatalogRecipe(t, catalog, "hookrequired", header("hookrequired", "hookrequired")+
		"[config.board_id]\nrequired = true\ntype = \"string\"\n"+
		"[[hooks]]\nevent = \"sync\"\naction = \"validate-config\"\n")
	writeSyncCatalogRecipe(t, catalog, "hookoptional", header("hookoptional", "hookoptional")+
		"[config.must]\nrequired = true\ntype = \"string\"\n"+
		"[config.skipped]\nrequired = false\ntype = \"string\"\nvalidation.regex = \"[0-9]+\"\n"+
		"[[hooks]]\nevent = \"sync\"\naction = \"validate-config\"\n")
	writeSyncCatalogRecipe(t, catalog, "hookfields", header("hookfields", "hookfields")+
		"[config.alpha]\nrequired = true\ntype = \"string\"\n"+
		"[config.zeta]\nrequired = true\ntype = \"string\"\n"+
		"[[hooks]]\nevent = \"sync\"\naction = \"validate-config\"\n")
	writeSyncCatalogRecipe(t, catalog, "hookboard", header("hookboard", "hookboard")+
		"[config.board_id]\nrequired = true\ntype = \"string\"\nvalidation.regex = \"[0-9a-f]{24}\"\n"+
		"[[hooks]]\nevent = \"sync\"\naction = \"validate-config\"\n")
	writeSyncCatalogRecipe(t, catalog, "hookslug", header("hookslug", "hookslug")+
		"[config.slug]\nrequired = true\ntype = \"string\"\nvalidation.regex = \"[a-z]+\"\n"+
		"[[hooks]]\nevent = \"sync\"\naction = \"validate-config\"\n")
	return catalog
}

// hooksRunnerScenario is one recipe + merged-config pair.
type hooksRunnerScenario struct {
	name   string
	recipe string
	merged map[string]any
}

func hooksRunnerScenarios() []hooksRunnerScenario {
	return []hooksRunnerScenario{
		{"all actions in declaration order", "hookorder", map[string]any{}},
		{"bootstrap marker with defaults", "hookbootstrap", map[string]any{}},
		{"bootstrap marker with config values", "hookbootstrap", map[string]any{
			"board_id": "69ec0a2099ea20956e371d62", "default_list": "Backlog", "epic_list": "Epics",
		}},
		{"required field missing", "hookrequired", map[string]any{}},
		{"field not present is skipped", "hookoptional", map[string]any{"must": "present"}},
		{"first missing field wins declaration order", "hookfields", map[string]any{}},
		{"board_id shortLink rejected", "hookboard", map[string]any{"board_id": "AbCd1234"}},
		{"board_id 24-hex regex matches", "hookboard", map[string]any{"board_id": "69ec0a2099ea20956e371d62"}},
		{"board_id regex mismatch", "hookboard", map[string]any{"board_id": "ZZZZZZZZZZZZZZZZZZZZZZZZ"}},
		{"slug regex matches", "hookslug", map[string]any{"slug": "goodslug"}},
		{"slug regex mismatch", "hookslug", map[string]any{"slug": "Bad Slug"}},
	}
}

// runNativeRecipeHooks runs the native runner and returns the captured streams
// plus the error string (empty when the runner returned nil).
func runNativeRecipeHooks(t *testing.T, catalog, recipe string, merged map[string]any, projectRoot, cliHome string) (string, string, string) {
	t.Helper()
	var out, errW bytes.Buffer
	err := RunRecipeHooks(HooksRequest{
		RecipePath:   filepath.Join(catalog, recipe, "recipe.toml"),
		MergedConfig: merged,
		ProjectRoot:  projectRoot,
		CLIHome:      cliHome,
	}, &out, &errW)
	message := ""
	if err != nil {
		message = err.Error()
	}
	return out.String(), errW.String(), message
}

// readHooksMarker returns the bootstrap-ready bytes and whether they exist.
func readHooksMarker(t *testing.T, root, cliHome, recipeID string) ([]byte, bool) {
	t.Helper()
	path := filepath.Join(projectcache.RecipeSkillsRoot(root, cliHome), recipeID, "bootstrap-ready")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false
		}
		t.Fatalf("read marker %s: %v", path, err)
	}
	return data, true
}

// hooksRunnerRenamedActions is the parity deviation N25 (ROB-14 T1a): the frozen
// Python records name the tracker hook actions link-trello-card and
// sync-card-state; the tracker-flow recipe renames them to link-tracker-item and
// sync-item-state (provider-neutral). Only those two names are mapped; the rest of
// each frozen line is compared as recorded.
var hooksRunnerRenamedActions = strings.NewReplacer(
	"'link-trello-card'", "'link-tracker-item'",
	"'sync-card-state'", "'sync-item-state'",
)

// TestRecipeHooksDifferentialFrozen pins RunRecipeHooks against the frozen
// records captured once from the real Python execute_hooks (PR2-B S9): the
// marker bytes, the raised error string and the printed info/warning lines must
// agree scenario by scenario.
//
// Intentional deviations:
//   - N25 (ROB-14 T1a): link-trello-card/sync-card-state renamed to link-tracker-item/sync-item-state.
//   - item:406 (Atlassian official Trello MCP): bare legacy 24-hex objectId is now rejected
//     with a migration error, and 8-char shortLinks are accepted by the board_id guard (so
//     hookboard's regex rejects AbCd1234 with the regex mismatch message instead of shortLink).
func TestRecipeHooksDifferentialFrozen(t *testing.T) {
	golden := loadHooksRunnerGolden(t)
	catalog := hooksRunnerCatalog(t)
	cliHome := t.TempDir()

	for _, tc := range hooksRunnerScenarios() {
		t.Run(tc.name, func(t *testing.T) {
			ref := frozenHooksRunnerRecord(t, golden, tc.name)
			ref.Stdout = hooksRunnerRenamedActions.Replace(ref.Stdout)
			ref.Stderr = hooksRunnerRenamedActions.Replace(ref.Stderr)
			switch tc.name {
			case "board_id shortLink rejected":
				ref.Error = "recipe 'hookboard': hook 'validate-config' failed: field 'board_id' value 'AbCd1234' does not match required pattern '[0-9a-f]{24}'"
			case "board_id 24-hex regex matches":
				ref.Error = "recipe 'hookboard': hook 'validate-config' failed: field 'board_id' value '69ec0a2099ea20956e371d62' is a bare legacy 24-hex objectId; Atlassian's official Trello MCP (https://mcp.trello.com/v1) requires an 8-char shortLink (e.g., '7WKHD7dO'), a board URL (https://trello.com/b/<shortLink>/...), or a board ARI (ari:cloud:trello::board/workspace/<workspaceId>/<boardId>)"
			}
			goRoot := t.TempDir()

			goOut, goErr, goMessage := runNativeRecipeHooks(t, catalog, tc.recipe, tc.merged, goRoot, cliHome)

			if goMessage != ref.Error {
				t.Fatalf("error: go=%q frozen=%q", goMessage, ref.Error)
			}
			if goOut != ref.Stdout {
				t.Fatalf("stdout:\n--- go ---\n%q\n--- frozen ---\n%q", goOut, ref.Stdout)
			}
			if goErr != ref.Stderr {
				t.Fatalf("stderr:\n--- go ---\n%q\n--- frozen ---\n%q", goErr, ref.Stderr)
			}

			goMarker, goOK := readHooksMarker(t, goRoot, cliHome, tc.recipe)
			if goOK != (ref.Marker != nil) {
				t.Fatalf("marker presence: go=%v frozen=%v", goOK, ref.Marker != nil)
			}
			if goOK && string(goMarker) != *ref.Marker {
				t.Fatalf("marker bytes:\n--- go ---\n%q\n--- frozen ---\n%q", goMarker, *ref.Marker)
			}
		})
	}
}

// TestRecipeHooksDeferredAndUnknownLines pins the exact info/warning bytes and
// their stream, independent of the Python oracle.
func TestRecipeHooksDeferredAndUnknownLines(t *testing.T) {
	catalog := hooksRunnerCatalog(t)
	cliHome := t.TempDir()
	goOut, goErr, goMessage := runNativeRecipeHooks(t, catalog, "hookorder", map[string]any{}, t.TempDir(), cliHome)

	wantOut := "  \u2139 recipe 'hookorder': hook 'link-tracker-item' deferred to agent runtime\n" +
		"  \u2139 recipe 'hookorder': hook 'sync-item-state' deferred to agent runtime\n" +
		"  \u2139 recipe 'hookorder': hook 'comment-verification' deferred to agent runtime\n"
	wantErr := "  ! recipe 'hookorder': unknown hook action 'not-a-real-action' (skipped)\n"
	if goOut != wantOut {
		t.Fatalf("stdout = %q, want %q", goOut, wantOut)
	}
	if goErr != wantErr {
		t.Fatalf("stderr = %q, want %q", goErr, wantErr)
	}
	if goMessage != "" {
		t.Fatalf("error = %q, want none", goMessage)
	}
}

// TestRecipeHooksMarkerBytes pins the marker bytes and the exact defaults.
func TestRecipeHooksMarkerBytes(t *testing.T) {
	catalog := hooksRunnerCatalog(t)
	cliHome := t.TempDir()
	cases := []struct {
		name   string
		merged map[string]any
		want   string
	}{
		{"defaults", map[string]any{},
			"board_id=\ndefault_list=In Progress\nepic_list=Epic\n"},
		{"config values win", map[string]any{
			"board_id": "69ec0a2099ea20956e371d62", "default_list": "Backlog", "epic_list": "Epics",
		}, "board_id=69ec0a2099ea20956e371d62\ndefault_list=Backlog\nepic_list=Epics\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if _, _, message := runNativeRecipeHooks(t, catalog, "hookbootstrap", tc.merged, root, cliHome); message != "" {
				t.Fatalf("unexpected error: %s", message)
			}
			got, ok := readHooksMarker(t, root, cliHome, "hookbootstrap")
			if !ok || string(got) != tc.want {
				t.Fatalf("marker = %q (exists=%v), want %q", got, ok, tc.want)
			}
		})
	}
}

// TestRecipeHooksErrorStrings pins every validation error string literally.
func TestRecipeHooksErrorStrings(t *testing.T) {
	catalog := hooksRunnerCatalog(t)
	cliHome := t.TempDir()
	cases := []struct {
		name   string
		recipe string
		merged map[string]any
		want   string
	}{
		{"required missing", "hookrequired", map[string]any{},
			"recipe 'hookrequired': hook 'validate-config' failed: missing required config field 'board_id'"},
		{"legacy 24-hex rejected", "hookboard", map[string]any{"board_id": "69ec0a2099ea20956e371d62"},
			"recipe 'hookboard': hook 'validate-config' failed: field 'board_id' value '69ec0a2099ea20956e371d62' is a bare legacy 24-hex objectId; Atlassian's official Trello MCP (https://mcp.trello.com/v1) requires an 8-char shortLink (e.g., '7WKHD7dO'), a board URL (https://trello.com/b/<shortLink>/...), or a board ARI (ari:cloud:trello::board/workspace/<workspaceId>/<boardId>)"},
		{"regex mismatch", "hookslug", map[string]any{"slug": "Bad Slug"},
			"recipe 'hookslug': hook 'validate-config' failed: field 'slug' value 'Bad Slug' does not match required pattern '[a-z]+'"},
		{"declaration order", "hookfields", map[string]any{},
			"recipe 'hookfields': hook 'validate-config' failed: missing required config field 'alpha'"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, message := runNativeRecipeHooks(t, catalog, tc.recipe, tc.merged, t.TempDir(), cliHome)
			if message != tc.want {
				t.Fatalf("error = %q, want %q", message, tc.want)
			}
		})
	}
}

// hooksREGoldenFile is the frozen snapshot of the standard-library Python
// re.fullmatch verdicts for the (pattern, input) corpus below. Python's re is
// the authority the native runner mirrors through hooksFullMatch, so the
// RE2/Python gap is pinned against frozen verdicts and never a live interpreter.
const hooksREGoldenFile = "hooksrunner_re_golden.json"

// The three observable Python re.fullmatch outcomes.
const (
	hooksREMatch   = "Y"   // compiled and matched
	hooksRENoMatch = "N"   // compiled and did not match
	hooksREError   = "ERR" // re.error
)

// hooksRECase is one (pattern, input) pair of the divergence corpus. The corpus
// is the hard-coded, independent inventory of case names: the frozen bundle is
// validated against it before any native assertion runs.
//
// Its two suffixes read as "<pattern, input> -> frozen Python verdict".
type hooksRECase struct {
	Name    string
	Pattern string
	Input   string
}

// hooksREGoldenCase is one frozen record of testdata/hooksrunner_re_golden.json.
type hooksREGoldenCase struct {
	Name    string `json:"name"`
	Pattern string `json:"pattern"`
	Input   string `json:"input"`
	Verdict string `json:"verdict"`
}

// hooksREGolden is the shape of the frozen bundle.
type hooksREGolden struct {
	Oracle map[string]string   `json:"oracle"`
	Cases  []hooksREGoldenCase `json:"cases"`
}

// (1) Python compiles these; RE2 does not, so the native runner returns a
// compile error instead of Python's match result.
var hooksRECompileCases = []hooksRECase{
	{"compile/backreference", `(a)\1`, "ab"},
	{"compile/named backreference", `(?P<x>a)(?P=x)`, "ab"},
	{"compile/lookahead", `a(?=b)`, "ab"},
	{"compile/negative lookahead", `a(?!b)`, "ab"},
	{"compile/lookbehind", `(?<=a)b`, "ab"},
	{"compile/negative lookbehind", `(?<!a)b`, "ab"},
}

// (2) Both compile, but Python matches a Unicode character RE2's ASCII-only
// class misses.
var hooksREClassCases = []hooksRECase{
	{"class/digit class", `\d`, "\u0663"}, // ARABIC-INDIC DIGIT THREE
	{"class/word class", `\w`, "\u00e9"},  // LATIN SMALL LETTER E WITH ACUTE
	{"class/space class", `\s`, "\u00a0"}, // NO-BREAK SPACE
}

// (3) The fail-open mirror of (2): Python's \W \S \D and \B are Unicode-aware,
// but RE2's are ASCII-only, so for a non-ASCII value RE2 MATCHES where Python
// does NOT. (4) adds RE2-only syntax Python cannot accept or reads differently:
// `\p{L}` makes Python raise re.error (bad escape \p), and `[[:alpha:]]` is a
// POSIX class in RE2 but a literal character set in Python. In every case Python
// does not match while the native runner does, so the native path is the
// permissive, fail-open one: it validates a pattern/value pair the Python
// authority rejects.
var hooksREFailOpenCases = []hooksRECase{
	{"failopen/non-word class", `\W`, "\u00e9"},  // LATIN SMALL LETTER E WITH ACUTE is a \w char in Python
	{"failopen/non-space class", `\S`, "\u00a0"}, // NO-BREAK SPACE is a \s char in Python
	{"failopen/non-digit class", `\D`, "\u0663"}, // ARABIC-INDIC DIGIT THREE is a \d char in Python
	{"failopen/non-boundary", `\B.`, "\u00e9"},   // \B before a non-ASCII letter differs: Python has no boundary there
	{"failopen/unicode property", `\p{L}`, "a"},  // Python raises re.error (bad escape \p)
	{"failopen/posix class", `[[:alpha:]]`, "a"}, // POSIX class in RE2, literal character set in Python
}

// (5) The fail-closed side: constructs the real Python engine accepts but RE2
// cannot compile, so the native runner returns a compile error and fails sync
// where Python validates the value.
var hooksREPythonOnlyCases = []hooksRECase{
	{"unicode escape", `\u0041`, "A"},
	{"end-of-text escape", `a\Z`, "a"},
	{"possessive quantifier", `a*+`, "aaa"},
	{"atomic group", `(?>a)`, "a"},
	{"comment group", `(?#x)a`, "a"},
	{"conditional", `(a)?(?(1)b|c)`, "c"},
}

// hooksREDollarCases is the one asymmetry: Python matches $ just before a
// trailing newline, while the native \A(?:...)\z wrapper does not, because Go's
// $ (without (?m)) anchors only at the very end of the text.
var hooksREDollarCases = []hooksRECase{
	{"dollar before trailing newline", "a$\n", "a\n"},
}

// hooksRECases is the corpus in capture order: the hard-coded inventory the
// frozen bundle must carry, case by case and in this order.
func hooksRECases() []hooksRECase {
	var all []hooksRECase
	for _, group := range [][]hooksRECase{
		hooksRECompileCases, hooksREClassCases, hooksREFailOpenCases,
		hooksREPythonOnlyCases, hooksREDollarCases,
	} {
		all = append(all, group...)
	}
	return all
}

// hooksREVerdictCounts pins the shape of the frozen verdicts: a flattened bundle
// (every case "Y", or "ERR") fails before any native assertion runs.
var hooksREVerdictCounts = map[string]int{hooksREMatch: 10, hooksRENoMatch: 11, hooksREError: 1}

// loadHooksREGolden reads testdata/hooksrunner_re_golden.json and validates its
// oracle metadata, case identity, order, frozen inputs and verdict shape before
// any comparison runs. A missing bundle fails; it never skips.
func loadHooksREGolden(t *testing.T) map[string]hooksREGoldenCase {
	t.Helper()
	raw := readGoldenBundle(t, hooksREGoldenFile)
	// A capture that leaked a host path cannot validate here.
	for _, leak := range []string{"/Users/", "/private/", "/var/folders"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("frozen oracle %s leaks the host path segment %q", hooksREGoldenFile, leak)
		}
	}
	var bundle hooksREGolden
	if err := json.Unmarshal(raw, &bundle); err != nil {
		t.Fatalf("parse frozen oracle %s: %v", hooksREGoldenFile, err)
	}
	for _, key := range []string{"python", "module", "driver", "note"} {
		if bundle.Oracle[key] == "" {
			t.Fatalf("frozen oracle %s carries no %s metadata", hooksREGoldenFile, key)
		}
	}
	corpus := hooksRECases()
	names := make([]string, len(bundle.Cases))
	for i, rec := range bundle.Cases {
		names[i] = rec.Name
	}
	wantNames := make([]string, len(corpus))
	for i, tc := range corpus {
		wantNames[i] = tc.Name
	}
	validateGoldenIdentity(t, "hooksrunner re", names, wantNames)

	verdicts := map[string]int{}
	golden := make(map[string]hooksREGoldenCase, len(bundle.Cases))
	for i, rec := range bundle.Cases {
		// The frozen inputs must equal the in-test corpus, so fixture drift
		// fails as an input divergence instead of an opaque verdict mismatch.
		if rec.Pattern != corpus[i].Pattern || rec.Input != corpus[i].Input {
			t.Fatalf("frozen case %q input diverges: frozen (%q, %q), corpus (%q, %q)",
				rec.Name, rec.Pattern, rec.Input, corpus[i].Pattern, corpus[i].Input)
		}
		switch rec.Verdict {
		case hooksREMatch, hooksRENoMatch, hooksREError:
		default:
			t.Fatalf("frozen case %q has verdict %q, want Y, N or ERR", rec.Name, rec.Verdict)
		}
		verdicts[rec.Verdict]++
		golden[rec.Name] = rec
	}
	for _, verdict := range []string{hooksREMatch, hooksRENoMatch, hooksREError} {
		if verdicts[verdict] != hooksREVerdictCounts[verdict] {
			t.Fatalf("frozen oracle has %d %s verdicts, want %d", verdicts[verdict], verdict, hooksREVerdictCounts[verdict])
		}
	}
	return golden
}

// frozenHooksRECase looks up one frozen verdict by case name.
func frozenHooksRECase(t *testing.T, golden map[string]hooksREGoldenCase, name string) hooksREGoldenCase {
	t.Helper()
	rec, ok := golden[name]
	if !ok {
		t.Fatalf("frozen record %q missing", name)
	}
	return rec
}

// TestRecipeHooksRegexEngineDivergence records the RE2/Python gap the brief
// calls out. Go regexp is RE2, so the native runner diverges from Python in two
// named ways: Python-valid constructs RE2 cannot compile at all, and the \d \w
// \s classes that are Unicode-aware in Python but ASCII-only in RE2. The
// divergence is pinned against the frozen Python verdicts, never claimed as
// parity.
func TestRecipeHooksRegexEngineDivergence(t *testing.T) {
	golden := loadHooksREGolden(t)

	for _, tc := range hooksRECompileCases {
		t.Run(tc.Name, func(t *testing.T) {
			ref := frozenHooksRECase(t, golden, tc.Name)
			if ref.Verdict == hooksREError {
				t.Fatalf("frozen verdict says python re rejected %q, so the recorded divergence no longer holds", tc.Pattern)
			}
			if _, err := hooksFullMatch(tc.Pattern, tc.Input); err == nil {
				t.Fatalf("Go regexp compiled %q; the recorded divergence changed", tc.Pattern)
			}
		})
	}

	for _, tc := range hooksREClassCases {
		t.Run(tc.Name, func(t *testing.T) {
			ref := frozenHooksRECase(t, golden, tc.Name)
			if ref.Verdict != hooksREMatch {
				t.Fatalf("frozen verdict says python no longer matches %q against %q (verdict %s)", tc.Pattern, tc.Input, ref.Verdict)
			}
			matched, err := hooksFullMatch(tc.Pattern, tc.Input)
			if err != nil {
				t.Fatalf("Go regexp failed to compile %q: %v", tc.Pattern, err)
			}
			if matched {
				t.Fatalf("Go regexp now matches %q against %q; the recorded divergence changed", tc.Pattern, tc.Input)
			}
		})
	}

	for _, tc := range hooksREFailOpenCases {
		t.Run(tc.Name, func(t *testing.T) {
			ref := frozenHooksRECase(t, golden, tc.Name)
			if ref.Verdict == hooksREMatch {
				t.Fatalf("frozen verdict says python now matches %q against %q; the recorded fail-open divergence changed", tc.Pattern, tc.Input)
			}
			matched, err := hooksFullMatch(tc.Pattern, tc.Input)
			if err != nil {
				t.Fatalf("Go regexp failed to compile %q: %v", tc.Pattern, err)
			}
			if !matched {
				t.Fatalf("Go regexp no longer matches %q against %q; the recorded fail-open divergence changed", tc.Pattern, tc.Input)
			}
		})
	}
}

// TestRecipeHooksRegexPythonOnlyConstructs records the fail-closed side of the
// RE2/Python gap: constructs the real Python engine accepts but RE2 cannot
// compile, so the native runner returns a compile error and fails sync where
// Python validates the value. The $ anchor asymmetry is covered separately.
// Every case is pinned against the frozen snapshot of the real Python engine.
func TestRecipeHooksRegexPythonOnlyConstructs(t *testing.T) {
	golden := loadHooksREGolden(t)

	for _, tc := range hooksREPythonOnlyCases {
		t.Run(tc.Name, func(t *testing.T) {
			ref := frozenHooksRECase(t, golden, tc.Name)
			if ref.Verdict != hooksREMatch {
				t.Fatalf("frozen verdict says python no longer matches %q against %q (verdict %s)", tc.Pattern, tc.Input, ref.Verdict)
			}
			if _, err := hooksFullMatch(tc.Pattern, tc.Input); err == nil {
				t.Fatalf("Go regexp compiled %q; the recorded fail-closed divergence changed", tc.Pattern)
			}
		})
	}

	for _, tc := range hooksREDollarCases {
		t.Run(tc.Name, func(t *testing.T) {
			ref := frozenHooksRECase(t, golden, tc.Name)
			if ref.Verdict != hooksREMatch {
				t.Fatalf("frozen verdict says python no longer matches %q against %q (verdict %s)", tc.Pattern, tc.Input, ref.Verdict)
			}
			matched, err := hooksFullMatch(tc.Pattern, tc.Input)
			if err != nil {
				t.Fatalf("Go regexp failed to compile %q: %v", tc.Pattern, err)
			}
			if matched {
				t.Fatalf("native fullmatch now matches %q against %q; the recorded divergence changed", tc.Pattern, tc.Input)
			}
		})
	}
}

// hooksRunnerReprCatalog is the fixture for the nested-value repr divergence:
// one recipe whose validate-config regex rejects the stringified value, so
// str(value) surfaces in the raised error message.
func hooksRunnerReprCatalog(t *testing.T) string {
	t.Helper()
	catalog := t.TempDir()
	writeSyncCatalogRecipe(t, catalog, "hookrepr", syncRecipeHeader("hookrepr", "hookrepr")+
		"[config.nested]\nrequired = true\ntype = \"string\"\nvalidation.regex = \"[0-9]+\"\n"+
		"[[hooks]]\nevent = \"sync\"\naction = \"validate-config\"\n")
	return catalog
}

// TestRecipeHooksNestedValueReprDivergence records a PRE-EXISTING gap in the
// reused internal/config.PyStr port, not something this delivery introduced.
// PyStr mirrors Python str() for tomllib scalars and *toml.Table values, but a
// nested value that arrives here as a Go map[string]any falls through to fmt's
// %v (printing map[a:1] where Python prints {'a': 1}), and a nil nested inside
// a []any prints as an empty string (where Python prints None). These strings
// surface in this runner's validation error messages and marker bytes, so the
// Python side is pinned against the frozen oracle record and the native side
// against the recorded divergence. A nested-value repr fix belongs to the
// repr-port owner (internal/config), not to the hooks runner.
func TestRecipeHooksNestedValueReprDivergence(t *testing.T) {
	golden := loadHooksRunnerGolden(t)
	catalog := hooksRunnerReprCatalog(t)
	cliHome := t.TempDir()

	cases := []struct {
		name    string
		merged  map[string]any
		pyValue string
		goValue string
	}{
		{"nested map", map[string]any{"nested": map[string]any{"a": 1}}, "{'a': 1}", "map[a:1]"},
		{"nil inside a slice", map[string]any{"nested": []any{"x", nil}}, "['x', None]", "['x', ]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ref := frozenHooksRunnerRecord(t, golden, tc.name)
			_, _, goMessage := runNativeRecipeHooks(t, catalog, "hookrepr", tc.merged, t.TempDir(), cliHome)

			pyWant := "recipe 'hookrepr': hook 'validate-config' failed: field 'nested' value '" +
				tc.pyValue + "' does not match required pattern '[0-9]+'"
			goWant := "recipe 'hookrepr': hook 'validate-config' failed: field 'nested' value '" +
				tc.goValue + "' does not match required pattern '[0-9]+'"
			if ref.Error != pyWant {
				t.Fatalf("frozen error = %q, want %q", ref.Error, pyWant)
			}
			if goMessage != goWant {
				t.Fatalf("native error = %q, want %q", goMessage, goWant)
			}
			if goMessage == ref.Error {
				t.Fatalf("native and frozen now agree (%q); the recorded repr divergence changed", goMessage)
			}
		})
	}
}

// TestRecipeHooksBootstrapBoardProviderRule pins the provider guard of the
// bootstrap-board hook: the board marker is written when provider is trello or
// unset (trello is the recipe default), and never for linear or jinna.
func TestRecipeHooksBootstrapBoardProviderRule(t *testing.T) {
	catalog := hooksRunnerCatalog(t)
	cases := []struct {
		name   string
		merged map[string]any
		marker bool
	}{
		{"provider unset means trello", map[string]any{}, true},
		{"provider trello", map[string]any{"provider": "trello"}, true},
		{"provider linear writes no board marker", map[string]any{"provider": "linear"}, false},
		{"provider jinna writes no board marker", map[string]any{"provider": "jinna"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			cliHome := t.TempDir()
			if _, _, message := runNativeRecipeHooks(t, catalog, "hookbootstrap", tc.merged, root, cliHome); message != "" {
				t.Fatalf("unexpected error: %s", message)
			}
			_, ok := readHooksMarker(t, root, cliHome, "hookbootstrap")
			if ok != tc.marker {
				t.Fatalf("marker exists = %v, want %v", ok, tc.marker)
			}
		})
	}
}

// TestRecipeHooksTrelloBoardIDFormats validates the shipped tracker-flow board_id
// rule against the formats accepted and rejected by https://mcp.trello.com/v1.
func TestRecipeHooksTrelloBoardIDFormats(t *testing.T) {
	recipePath := filepath.Join("..", "..", "catalog", "recipes", "tracker-flow", "recipe.toml")
	cases := []struct {
		name    string
		merged  map[string]any
		wantErr string
	}{
		{"8-char shortLink", map[string]any{"provider": "trello", "board_id": "7WKHD7dO"}, ""},
		{"default provider shortLink", map[string]any{"board_id": "7WKHD7dO"}, ""},
		{"board URL bare", map[string]any{"provider": "trello", "board_id": "https://trello.com/b/7WKHD7dO"}, ""},
		{"board URL with slug", map[string]any{"provider": "trello", "board_id": "https://trello.com/b/7WKHD7dO/ai-specs-cli"}, ""},
		{"board ARI", map[string]any{"provider": "trello", "board_id": "ari:cloud:trello::board/workspace/69ec097f13e2d38ecd89a556/69ec097f13e2d38ecd89a557"}, ""},
		{"bare legacy 24-hex rejected", map[string]any{"provider": "trello", "board_id": "69ec097f13e2d38ecd89a557"}, "bare legacy 24-hex objectId"},
		{"invalid string rejected", map[string]any{"provider": "trello", "board_id": "not-a-board"}, "does not match required pattern"},
		{"linear ignores legacy trello board_id", map[string]any{"provider": "linear", "team_key": "ROB", "board_id": "69ec097f13e2d38ecd89a557"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errW bytes.Buffer
			err := RunRecipeHooks(HooksRequest{
				RecipePath:   recipePath,
				MergedConfig: tc.merged,
				ProjectRoot:  t.TempDir(),
				CLIHome:      t.TempDir(),
			}, &out, &errW)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}
