package planbuild

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func promotedWrite(t *testing.T, root, rel string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# spec\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPromotedSpecsAbsentOrEmptyTreeIsNil(t *testing.T) {
	for _, mode := range []string{ModeOdd, ModeOpenspec} {
		root := t.TempDir()
		if got := PromotedSpecs(root, mode); got != nil {
			t.Errorf("%s: absent tree = %v, want nil", mode, got)
		}
		if err := os.MkdirAll(SpecsBase(root, mode), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := PromotedSpecs(root, mode); got != nil {
			t.Errorf("%s: empty tree = %v, want nil", mode, got)
		}
	}
}

func TestPromotedSpecsListsTheModeTreeSortedAndSkipsHistory(t *testing.T) {
	cases := []struct {
		mode, tree, other string
	}{
		{ModeOdd, "odd/specs", "openspec/specs"},
		{ModeOpenspec, "openspec/specs", "odd/specs"},
	}
	for _, tc := range cases {
		t.Run(tc.mode, func(t *testing.T) {
			root := t.TempDir()
			for _, rel := range []string{
				tc.tree + "/zeta/spec.md",
				tc.tree + "/alpha/spec.md",
				tc.tree + "/alpha/notes.txt",
				tc.tree + "/mid/sub/spec.md",
				tc.tree + "/tasks/t.md",
				tc.tree + "/evidence/e.md",
				tc.tree + "/changes/c/spec.md",
				tc.tree + "/alpha/archive/old.md",
				tc.other + "/foreign/spec.md",
				"odd/tasks/plan.md",
				"odd/evidence/run.md",
				"openspec/changes/archive/2026-01-01-x/specs/a/spec.md",
			} {
				promotedWrite(t, root, rel)
			}
			want := []string{
				tc.tree + "/alpha/spec.md",
				tc.tree + "/mid/sub/spec.md",
				tc.tree + "/zeta/spec.md",
			}
			got := PromotedSpecs(root, tc.mode)
			if !slices.Equal(got, want) {
				t.Fatalf("PromotedSpecs = %v, want %v", got, want)
			}
			if again := PromotedSpecs(root, tc.mode); !slices.Equal(again, got) {
				t.Fatalf("second read = %v, want the same %v", again, got)
			}
		})
	}
}
