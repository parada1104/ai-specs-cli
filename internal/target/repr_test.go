package target

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

// TestPyReprStringDifferential pins pyReprString against Python repr() frozen
// in testdata/repr_string_golden.json: every case must render byte-identically
// to the Python authority. Probe-pinned set: quote switching (contains ' but no
// "), backslash, control chars (< 0x20, 0x7f-0x9f), non-printable Unicode
// (NBSP, U+2028), and printable non-ASCII (raw, incl. non-BMP emoji).
func TestPyReprStringDifferential(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "repr_string_golden.json"))
	if err != nil {
		t.Fatalf("golden repr_string_golden.json: %v", err)
	}
	var golden struct {
		Python string `json:"python"`
		Cases  []struct {
			Input string `json:"input"`
			Repr  string `json:"repr"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("golden repr_string_golden.json unparsable: %v", err)
	}
	if golden.Python == "" || len(golden.Cases) != 20 {
		t.Fatalf("golden repr_string_golden.json: python=%q cases=%d, want a provenance and 20 cases", golden.Python, len(golden.Cases))
	}
	for _, c := range golden.Cases {
		if got := pyReprString(c.Input); got != c.Repr {
			t.Errorf("pyReprString(%q) = %s, want %s", c.Input, got, c.Repr)
		}
	}
}

// buildNested builds a nested list depth levels deep (innermost nil), the
// same shape the Python recursion probe uses.
func buildNested(depth int) []any {
	var v any
	for i := 0; i < depth; i++ {
		v = []any{v}
	}
	return v.([]any)
}

// TestPyReprNestedDepthDifferential pins nested-list repr at a depth where
// Python succeeds (probe: Python 3.14 succeeds to ~69709 and raises
// RecursionError at ~69710 on the default 8 MiB stack). Python's repr of a
// depth-N nest of single-element lists is N "[" + "None" + N "]".
func TestPyReprNestedDepthDifferential(t *testing.T) {
	const depth = 1000
	want := strings.Repeat("[", depth) + "None" + strings.Repeat("]", depth)
	got, err := pyRepr(buildNested(depth))
	if err != nil {
		t.Fatalf("pyRepr depth %d: unexpected error: %v", depth, err)
	}
	if got != want {
		t.Errorf("nested repr mismatch at depth %d: lengths %d vs %d", depth, len(got), len(want))
	}
}

// TestPyReprDepthCapAndTableEllipsisGoOnly pins the recursion guard: a value
// nested beyond pyReprMaxDepth yields a descriptive error (Python raises
// RecursionError there instead of crashing), and a *toml.Table re-entered on
// the active path renders Python's '{...}' ellipsis. Self-referential tables
// are not producible by toml.Parse (trees), so the ellipsis is pinned with a
// pre-seeded active set.
func TestPyReprDepthCapAndTableEllipsisGoOnly(t *testing.T) {
	if _, err := pyRepr(buildNested(pyReprMaxDepth + 1)); err == nil {
		t.Error("pyRepr beyond pyReprMaxDepth must error")
	} else if !strings.Contains(err.Error(), "recursion depth") {
		t.Errorf("depth-cap error = %v, want a recursion-depth message", err)
	}

	root, err := toml.Parse([]byte("[t]\na = 1\nb = \"two\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	tbl, _ := root.Table("t")
	if got, err := pyRepr(tbl); err != nil || got != "{'a': 1, 'b': 'two'}" {
		t.Errorf("pyRepr(table) = %q, %v; want document-order dict str", got, err)
	}
	if got, err := pyStr(tbl); err != nil || got != "{'a': 1, 'b': 'two'}" {
		t.Errorf("pyStr(table) = %q, %v; want dict str", got, err)
	}
	active := map[*toml.Table]bool{tbl: true}
	if got, err := pyReprDepth(tbl, 0, active); err != nil || got != "{...}" {
		t.Errorf("pyReprDepth(active table) = %q, %v; want '{...}'", got, err)
	}
}
