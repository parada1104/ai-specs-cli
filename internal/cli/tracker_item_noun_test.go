package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// ROB-14 (C2): the gate's item noun follows the bound tracker-flow provider
// (trello card, linear issue, jinna work package). Other recipe ids keep the
// id-keyed mapping.

func trackerNounRoot(t *testing.T, manifest string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "ai-specs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if manifest != "" {
		if err := os.WriteFile(filepath.Join(dir, "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestTrackerItemNounFollowsTheTrackerFlowProvider(t *testing.T) {
	cases := []struct {
		name     string
		manifest string
		want     string
	}{
		{"trello provider names a card", "[recipes.tracker-flow.config]\nprovider = \"trello\"\n", "card"},
		{"linear provider names an issue", "[recipes.tracker-flow.config]\nprovider = \"linear\"\n", "issue"},
		{"jinna provider names a work-package", "[recipes.tracker-flow.config]\nprovider = \"jinna\"\n", "work-package"},
		{"unset provider takes the trello default", "[recipes.tracker-flow]\nenabled = true\n", "card"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := trackerNounRoot(t, tc.manifest)
			if got := trackerItemNoun(root, "tracker-flow"); got != tc.want {
				t.Errorf("trackerItemNoun = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTrackerItemNounKeepsTheIDKeyedMappingForOtherRecipes(t *testing.T) {
	root := trackerNounRoot(t, "")
	if got := trackerItemNoun(root, "jira-tracker"); got != "issue" {
		t.Errorf("jira-tracker noun = %q, want issue", got)
	}
	if got := trackerItemNoun(root, ""); got != "item" {
		t.Errorf("unbound noun = %q, want item", got)
	}
}
