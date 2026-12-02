package gates

// The tier is openspec vocabulary (odd-sin-tiers S2/S6): the artifacts an openspec
// change carries decide none/light/standard, and `none` survives only when there is
// neither a plan nor a delta. ODD derives no tier at all.

import (
	"path/filepath"
	"testing"

	"ai-specs.dev/ai-specs/internal/planbuild"
)

// oddTierRepo builds an odd planning root carrying the requested artifacts.
func oddTierRepo(t *testing.T, plan, delta bool) string {
	t.Helper()
	root := t.TempDir()
	for _, rel := range []string{"odd/tasks", "odd/changes", "odd/specs"} {
		mkdirAll(t, filepath.Join(root, filepath.FromSlash(rel)))
	}
	if plan {
		writeFile(t, filepath.Join(root, "odd", "tasks", "thing.md"), "# plan\n")
	}
	if delta {
		writeFile(t, filepath.Join(root, "odd", "changes", "thing", "specs", "capability", "spec.md"), oddDelta)
	}
	return root
}

// openspecTierRepo builds an active openspec change folder carrying the
// requested artifacts.
func openspecTierRepo(t *testing.T, plan, delta bool) string {
	t.Helper()
	root := t.TempDir()
	folder := filepath.Join(root, "openspec", "changes", "thing")
	mkdirAll(t, folder)
	if plan {
		writeFile(t, filepath.Join(folder, "tasks.md"), "# plan\n")
	}
	if delta {
		writeFile(t, filepath.Join(folder, "specs", "capability", "spec.md"), oddDelta)
	}
	return root
}

func TestTierDerivationTable(t *testing.T) {
	cases := []struct {
		name  string
		mode  string
		plan  bool
		delta bool
		want  string
	}{
		// S2: odd derives no tier whatever artifacts the change carries.
		{"odd/no-artifacts", planbuild.ModeOdd, false, false, ""},
		{"odd/plan-only", planbuild.ModeOdd, true, false, ""},
		{"odd/delta-only", planbuild.ModeOdd, false, true, ""},
		{"odd/plan-and-delta", planbuild.ModeOdd, true, true, ""},
		{"openspec/no-artifacts", planbuild.ModeOpenspec, false, false, TierNone},
		{"openspec/plan-only", planbuild.ModeOpenspec, true, false, TierLight},
		{"openspec/delta-only", planbuild.ModeOpenspec, false, true, TierLight},
		{"openspec/plan-and-delta", planbuild.ModeOpenspec, true, true, TierStandard},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			if tc.mode == planbuild.ModeOdd {
				got = CheckPremergeOdd(oddTierRepo(t, tc.plan, tc.delta), "thing").Tier
			} else {
				got = CheckPrearchive(openspecTierRepo(t, tc.plan, tc.delta), "thing", nil).Tier
			}
			if got != tc.want {
				t.Fatalf("Tier = %q, want %q", got, tc.want)
			}
		})
	}
}
