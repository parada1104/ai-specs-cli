package schema

// Guard for the frozen oracle at testdata/schema_golden.json.
//
// The bundle used to be captured by testdata/driver.py from the legacy
// lib/_internal/recipe_schema.py, which no longer exists. The Go parser is the
// only implementation left, so the bundle is regenerated from it:
//
//	AI_SPECS_UPDATE_SCHEMA_GOLDEN=1 go test ./internal/schema -run TestDifferentialAgainstPython
//
// encodeGolden is the single writer, and the test below asserts the committed
// file is byte-for-byte what encodeGolden produces, so a stale or hand-edited
// bundle fails instead of silently passing.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// goldenPath is the frozen oracle the differential test compares against.
func goldenPath(root string) string {
	return filepath.Join(root, "internal", "schema", "testdata", "schema_golden.json")
}

// encodeGolden renders a bundle exactly as the committed file must look: the
// canonical projection (the same bytes the differential comparison uses),
// re-indented like python json.dumps(indent=1, sort_keys=True).
func encodeGolden(t *testing.T, v any) []byte {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader([]byte(canonicalJSON(v))))
	dec.UseNumber()
	var canonical any
	if err := dec.Decode(&canonical); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", " ")
	enc.SetEscapeHTML(false) // python json.dumps leaves <, > and & literal
	if err := enc.Encode(canonical); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestGoldenEncodingIsCanonical(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(goldenPath(root))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var bundle any
	if err := dec.Decode(&bundle); err != nil {
		t.Fatal(err)
	}
	if want := encodeGolden(t, bundle); !bytes.Equal(want, raw) {
		t.Fatal("frozen oracle is not the canonical encoding; regenerate it with AI_SPECS_UPDATE_SCHEMA_GOLDEN=1")
	}
}
