package sync

import (
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/deps"
	"ai-specs.dev/ai-specs/internal/schema"
)

func TestHostNeedsLine(t *testing.T) {
	if line := hostNeedsLine([]deps.Need{{Binary: "git", State: deps.StateOK}}, t.TempDir()); line != "" {
		t.Errorf("line = %q, want none", line)
	}
	line := hostNeedsLine([]deps.Need{
		{Binary: "git", State: deps.StateTooOld, Result: deps.Result{Version: "2.1"}, Recipes: []string{"a", "b"},
			Dep: &schema.CliDep{Binary: "git", MinVersion: "2.31"}},
		{Binary: "Chromium", State: deps.StateMissing, Recipes: []string{"playwright-ui-flow"},
			Browser: &deps.BrowserNeed{Install: []string{"npx"}}},
	}, t.TempDir())
	want := "  ! host needs: git too old: 2.1 < 2.31 (a, b); Chromium missing (playwright-ui-flow). Run: ai-specs deps install"
	if line != want || strings.Contains(line, "\n") {
		t.Errorf("line = %q, want %q", line, want)
	}
	line = hostNeedsLine([]deps.Need{{Binary: "npx", State: deps.StateMissing, Recipes: []string{"a"},
		Dep: &schema.CliDep{Binary: "npx"}}}, t.TempDir())
	if !strings.HasSuffix(line, "Run: ai-specs deps") {
		t.Errorf("line = %q, want the listing command", line)
	}
}
