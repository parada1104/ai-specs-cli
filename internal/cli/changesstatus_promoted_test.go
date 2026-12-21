package cli

// plan-build-flow-read-promoted-specs: `changes status` names the canonical specs of the
// mode so an explore reads them before scanning code. The list is a report, never a
// grade: it never blocks and never changes the exit.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// promotedStatusRepo is a workstream checkout on feat/thing whose base commit carries
// files. odd keeps the Gentle AI state directory; openspec drops it so auto resolves
// to openspec.
func promotedStatusRepo(t *testing.T, odd bool, files []string) string {
	t.Helper()
	root := changesOddRepo(t)
	if !odd {
		if err := os.RemoveAll(filepath.Join(root, ".git", "gentle-ai")); err != nil {
			t.Fatal(err)
		}
	}
	for _, pair := range [][2]string{{"user.email", "promoted@example.invalid"}, {"user.name", "promoted"}} {
		workstreamGit(t, root, "config", pair[0], pair[1])
	}
	changesWrite(t, filepath.Join(root, "README.md"), "# base\n")
	for _, rel := range files {
		changesWrite(t, filepath.Join(root, filepath.FromSlash(rel)), "# spec\n")
	}
	workstreamGit(t, root, "add", "-A")
	workstreamGit(t, root, "commit", "-q", "-m", "base")
	workstreamGit(t, root, "checkout", "-q", "-b", "feat/thing")
	return root
}

func TestChangesStatusReportsPromotedSpecsWithoutGrading(t *testing.T) {
	cases := []struct {
		name string
		odd  bool
		tree string
	}{
		{"odd", true, "odd/specs"},
		{"openspec", false, "openspec/specs"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := []string{
				tc.tree + "/zeta/spec.md",
				tc.tree + "/alpha/spec.md",
				tc.tree + "/alpha/archive/old.md",
				tc.tree + "/tasks/t.md",
				tc.tree + "/evidence/e.md",
				tc.tree + "/changes/c/spec.md",
				"odd/tasks/history.md",
				"odd/evidence/run.md",
			}
			want := []string{tc.tree + "/alpha/spec.md", tc.tree + "/zeta/spec.md"}

			empty := promotedStatusRepo(t, tc.odd, nil)
			populated := promotedStatusRepo(t, tc.odd, files)

			baseCode, baseText, _ := runChangesCLI(t, "changes", "status", "--root", empty)
			code, text, _ := runChangesCLI(t, "changes", "status", "--root", populated)
			if code != baseCode {
				t.Fatalf("exit = %d, want the empty tree's %d: promoted specs never grade", code, baseCode)
			}
			if strings.Contains(baseText, "specs:") {
				t.Errorf("empty tree report %q carries a specs line", baseText)
			}
			wantLine := "specs:    2 promoted (read before scanning code): " + strings.Join(want, ", ") + "\n"
			if !strings.Contains(text, wantLine) {
				t.Errorf("report %q lacks %q", text, wantLine)
			}
			if strings.Contains(text, "blocked:") {
				t.Errorf("report %q blocks a workstream with promoted specs", text)
			}

			baseJSONCode, baseJSON, _ := runChangesCLI(t, "changes", "status", "--root", empty, "--json")
			jsonCode, jsonOut, _ := runChangesCLI(t, "changes", "status", "--root", populated, "--json")
			if jsonCode != baseJSONCode {
				t.Fatalf("json exit = %d, want %d", jsonCode, baseJSONCode)
			}
			if strings.Contains(baseJSON, "promoted_specs") {
				t.Errorf("empty tree json %q carries promoted_specs", baseJSON)
			}
			var report struct {
				PromotedSpecs []string `json:"promoted_specs"`
			}
			if err := json.Unmarshal([]byte(jsonOut), &report); err != nil {
				t.Fatalf("json %q: %v", jsonOut, err)
			}
			if !slices.Equal(report.PromotedSpecs, want) {
				t.Fatalf("promoted_specs = %v, want %v", report.PromotedSpecs, want)
			}
		})
	}
}

func TestStatusPromotedSpecsLineIsBounded(t *testing.T) {
	if got := statusPromotedSpecsLine(nil); got != "" {
		t.Errorf("no specs = %q, want no line", got)
	}
	paths := []string{"odd/specs/a/spec.md", "odd/specs/b/spec.md", "odd/specs/c/spec.md",
		"odd/specs/d/spec.md", "odd/specs/e/spec.md", "odd/specs/f/spec.md", "odd/specs/g/spec.md"}
	got := statusPromotedSpecsLine(paths)
	if !strings.HasPrefix(got, "7 promoted (read before scanning code): odd/specs/a/spec.md") ||
		!strings.HasSuffix(got, ", +2 more") {
		t.Errorf("line = %q, want the count, five paths and the remainder", got)
	}
}
