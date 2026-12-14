package config

// ROB-17 (Checo R1 on PR #794): RemoveRecipeSegments must keep indented
// neighbour tables, match quoted and indented recipe ids, and never write a
// manifest whose parsed content differs from the original minus the recipe.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeManifest(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ai-specs.toml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readManifest(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestRemoveRecipeSegmentsKeepsIndentedNeighboursAndMatchesQuotedIDs(t *testing.T) {
	const neighbours = "  [recipes.other]\n  enabled = true\n\n" +
		"  [tools]\n  x = 1\n\n" +
		"\t[[deps]]\n\tid = \"d\"\n"
	cases := []struct {
		name     string
		manifest string
		sections int
	}{
		{
			name: "bare id, indented neighbours",
			manifest: "[project]\nname = \"x\"\n\n" +
				"[recipes.session-context]\nenabled = true\n\n" + neighbours,
			sections: 1,
		},
		{
			name: "double-quoted id with indented config",
			manifest: "[project]\nname = \"x\"\n\n" +
				"[recipes.\"session-context\"]\nenabled = true\n\n" +
				"  [recipes.\"session-context\".config]\n  note = \"stale\"\n\n" + neighbours,
			sections: 2,
		},
		{
			name: "single-quoted, indented, spaced and commented",
			manifest: "[project]\nname = \"x\"\n\n" +
				"  [ recipes . 'session-context' ]  # retired\n  enabled = false\n\n" +
				"\t[\"recipes\".'session-context'.config]\n\tnote = \"stale\"\n\n" + neighbours,
			sections: 2,
		},
	}
	want := "[project]\nname = \"x\"\n\n" + neighbours
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeManifest(t, tc.manifest)
			n, msg, err := RemoveRecipeSegments(path, "session-context")
			if err != nil {
				t.Fatalf("remove: %v", err)
			}
			if n != tc.sections || !strings.Contains(msg, "removed") {
				t.Fatalf("removed %d section(s) (%q), want %d", n, msg, tc.sections)
			}
			if got := readManifest(t, path); got != want {
				t.Fatalf("manifest:\n%s\nwant:\n%s", got, want)
			}
			// Idempotent: a second removal finds nothing and leaves the bytes alone.
			if _, _, err := RemoveRecipeSegments(path, "session-context"); err == nil ||
				!strings.Contains(err.Error(), "recipe 'session-context' not found") {
				t.Fatalf("second remove err = %v, want not found", err)
			}
			if got := readManifest(t, path); got != want {
				t.Fatalf("second remove changed the manifest:\n%s", got)
			}
		})
	}
}

// A column-0 header-looking line inside a multi-line string still splits the
// recipe (the heredocs' column-0 rule): the cut text parses, but to more than
// the original minus the recipe, so nothing is written.
func TestRemoveRecipeSegmentsRefusesAWriteThatChangesOtherContent(t *testing.T) {
	manifest := "[recipes.session-context]\nnote = '''\n[tools]\nx = 1 #'''\n\n[recipes.other]\nenabled = true\n"
	path := writeManifest(t, manifest)
	_, _, err := RemoveRecipeSegments(path, "session-context")
	if err == nil || !strings.Contains(err.Error(), "would change content outside it") {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if got := readManifest(t, path); got != manifest {
		t.Fatalf("refused removal still wrote:\n%s", got)
	}
}

// An inline-table recipe has no [recipes.<id>] header to cut: it is reported
// as not found and the file stays as it was.
func TestRemoveRecipeSegmentsLeavesAnInlineRecipeAlone(t *testing.T) {
	manifest := "[recipes]\nsession-context = { enabled = true }\n"
	path := writeManifest(t, manifest)
	if _, _, err := RemoveRecipeSegments(path, "session-context"); err == nil ||
		!strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v, want not found", err)
	}
	if got := readManifest(t, path); got != manifest {
		t.Fatalf("manifest changed:\n%s", got)
	}
}

// An indented line that only looks like a header — inside a multi-line string
// or a multi-line array — never starts a segment, for every segment writer
// (independent verify of ROB-17, Risk item 3).
func TestRemoveDepSegmentKeepsMultiLineStringAndArrayIntact(t *testing.T) {
	for name, manifest := range map[string]string{
		"multi-line string": "[[deps]]\nid = \"first\"\nnote = '''\n  [tools]\nx = 1 #'''\n\n[[deps]]\nid = \"second\"\n",
		"nested array":      "[[deps]]\nid = \"first\"\nmatrix = [\n  [\"a\"]\n]\n\n[[deps]]\nid = \"second\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := writeManifest(t, manifest)
			if _, err := RemoveDepSegment(path, "first"); err != nil {
				t.Fatalf("RemoveDepSegment: %v", err)
			}
			if got, want := readManifest(t, path), "[[deps]]\nid = \"second\"\n"; got != want {
				t.Fatalf("manifest:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestMigrateVCSRecipeIgnoresIndentedHeaderInsideMultiLineString(t *testing.T) {
	path := writeManifest(t, "[recipes.git-pr-flow]\nenabled = true\nnote = \"\"\"\n  [recipes.git-pr-flow]\n\"\"\"\n")
	if oldID, provider, err := MigrateVCSRecipe(path); err != nil || oldID != "git-pr-flow" || provider != "github" {
		t.Fatalf("MigrateVCSRecipe = (%q, %q, %v), want git-pr-flow/github", oldID, provider, err)
	}
}

func TestRemoveRecipeSegmentsHandlesMultiLineNestedArray(t *testing.T) {
	path := writeManifest(t, "[recipes.other]\nenabled = true\ntags = [\n  [\"a\"]\n]\n\n  [tools]\n  x = 1\n")
	if _, _, err := RemoveRecipeSegments(path, "other"); err != nil {
		t.Fatalf("RemoveRecipeSegments: %v", err)
	}
	if got, want := readManifest(t, path), "  [tools]\n  x = 1\n"; got != want {
		t.Fatalf("manifest:\n%s\nwant:\n%s", got, want)
	}
}

// TOML 1.0 multi-line quote corners: an escaped quote does not close a """
// string, and a string may close with up to two extra quotes (re-verify).
func TestRemoveDepSegmentHonoursMultiLineQuoteEscapesAndClosings(t *testing.T) {
	const neighbour = "  [tools]\n  x = 1\n"
	for name, value := range map[string]string{
		"escaped quote run":  "note = \"\"\"\n\\\"\"\"\n  [tools]\nx = 1 #\"\"\"\n",
		"four-quote closing": "a = [\"\"\"hello \"\"\"\"]\n",
		"five-quote literal": "a = ['''hello ''''']\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := writeManifest(t, "[[deps]]\nid = \"first\"\n"+value+"\n"+neighbour)
			if _, err := RemoveDepSegment(path, "first"); err != nil {
				t.Fatalf("RemoveDepSegment: %v", err)
			}
			if got := readManifest(t, path); got != neighbour {
				t.Fatalf("manifest:\n%s\nwant:\n%s", got, neighbour)
			}
		})
	}
}
