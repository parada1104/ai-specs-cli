package config

// RemoveRetiredRecipeSegments cuts a recipe nobody asked to remove, so unlike
// RemoveRecipeSegments it keeps the user's comments and drops the bindings that
// name the recipe. Every case is compared byte for byte.

import (
	"strings"
	"testing"
)

func TestRemoveRetiredRecipeSegments(t *testing.T) {
	const head = "[project]\nname = \"x\"\n\n"
	const other = "[recipes.other]\nenabled = true\n"
	for _, tc := range []struct{ name, body, want string }{
		{"no comments leaves no residue",
			head + "[recipes.tdd-flow]\nenabled = true\n\n" + other,
			head + other},
		{"the next section keeps its header comment",
			head + "[recipes.tdd-flow]\nenabled = true\n\n# --- other ---\n\n" + other,
			head + "# --- other ---\n\n" + other},
		{"notes in every sub-table stay, blank runs collapse",
			head + "[recipes.tdd-flow] # on\n# note one\n\n\nenabled = true\n# note two\n\n[recipes.tdd-flow.config]\n  # note three\nx = 1\n\n" + other,
			head + "# note one\n\n# note two\n\n  # note three\n\n" + other},
		{"the placeholder recipe add wrote is not a user comment",
			head + "[recipes.tdd-flow]\nenabled = true\n\n[recipes.tdd-flow.config]\n# test_command = \"\"  # optional\n\n" + other,
			head + other},
		{"a hash line inside a value is content",
			head + "[recipes.tdd-flow]\nnote = '''\n# not a comment\n'''\nlist = [\n  # nor this\n  \"a\",\n]\n\n" + other,
			head + other},
		{"only the bindings naming it leave",
			head + "[[bindings]]\ncapability = \"test-runner\"\nrecipe = \"tdd-flow\"\n\n[[bindings]]\ncapability = \"c\"\nrecipe = \"other\"\n\n" + other,
			head + "[[bindings]]\ncapability = \"c\"\nrecipe = \"other\"\n\n" + other},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeManifest(t, tc.body)
			if _, _, err := RemoveRetiredRecipeSegments(path, "tdd-flow"); err != nil {
				t.Fatalf("remove: %v", err)
			}
			if got := readManifest(t, path); got != tc.want {
				t.Fatalf("manifest:\n%q\nwant:\n%q", got, tc.want)
			}
		})
	}
}

// An inline binding has no segment to cut: the write is refused, not half done.
func TestRemoveRetiredRecipeSegmentsRefusesAnInlineBinding(t *testing.T) {
	body := "bindings = [{ capability = \"test-runner\", recipe = \"tdd-flow\" }]\n\n[recipes.tdd-flow]\nenabled = true\n"
	path := writeManifest(t, body)
	if _, _, err := RemoveRetiredRecipeSegments(path, "tdd-flow"); err == nil ||
		!strings.Contains(err.Error(), "would change content outside it") {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if got := readManifest(t, path); got != body {
		t.Fatalf("refused removal still wrote:\n%s", got)
	}
}

// The user's own `recipe remove` keeps its contract: bindings are not touched.
func TestRemoveRecipeSegmentsKeepsBindings(t *testing.T) {
	binding := "[[bindings]]\ncapability = \"c\"\nrecipe = \"tdd-flow\"\n"
	path := writeManifest(t, "[recipes.tdd-flow]\nenabled = true\n\n"+binding)
	if _, _, err := RemoveRecipeSegments(path, "tdd-flow"); err != nil {
		t.Fatal(err)
	}
	if got := readManifest(t, path); got != binding {
		t.Fatalf("manifest = %q, want %q", got, binding)
	}
}
