package doctor

// openspec-residual (odd-sin-tiers S8): an odd repo that still carries an active
// OpenSpec tree is warned about; a retired tree and an openspec repo are not.

import (
	"strings"
	"testing"
)

const (
	residualOddManifest      = "[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\nmode = \"odd\"\n"
	residualOpenspecManifest = "[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\nmode = \"openspec\"\n"
)

func residualChecks(t *testing.T, root string) []Check {
	t.Helper()
	d := New(root, t.TempDir())
	d.checkOpenspecResidual()
	return d.Checks
}

func wantResidualWarn(t *testing.T, checks []Check, mention ...string) {
	t.Helper()
	if len(checks) != 1 || checks[0].Severity != WARN || checks[0].Name != "openspec-residual" {
		t.Fatalf("checks = %+v, want one WARN openspec-residual", checks)
	}
	for _, want := range mention {
		if !strings.Contains(checks[0].Message, want) {
			t.Errorf("message %q does not name %q", checks[0].Message, want)
		}
	}
	for _, want := range []string{"odd/tasks/<change>.md", "odd/changes/<change>/specs/"} {
		if !strings.Contains(checks[0].Guidance, want) {
			t.Errorf("guidance %q does not name %q", checks[0].Guidance, want)
		}
	}
}

func TestOpenspecResidualWarnsOnAnActiveConfigInOdd(t *testing.T) {
	for _, name := range []string{"config.yaml", "config.yml"} {
		root := t.TempDir()
		writeManifest(t, root, residualOddManifest)
		writeFile(t, root+"/openspec/"+name, "schema: spec-driven\n")
		wantResidualWarn(t, residualChecks(t, root), "openspec/"+name)
	}
}

func TestOpenspecResidualWarnsOnAnActiveChangeFolderInOdd(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, residualOddManifest)
	writeFile(t, root+"/openspec/changes/stale-change/tasks.md", "# tasks\n")
	writeFile(t, root+"/openspec/changes/other-stale/proposal.md", "# proposal\n")
	wantResidualWarn(t, residualChecks(t, root), "openspec/changes/stale-change", "openspec/changes/other-stale")
}

func TestOpenspecResidualIsCleanForARetiredTree(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, residualOddManifest)
	writeFile(t, root+"/openspec/README.md", "retired\n")
	writeFile(t, root+"/openspec/changes/archive/2026-01-02-old/tasks.md", "# tasks\n")
	writeFile(t, root+"/openspec/specs/cap/spec.md", "# cap\n")
	if checks := residualChecks(t, root); len(checks) != 0 {
		t.Fatalf("checks = %+v, want none for a retired tree", checks)
	}
	// No openspec/ at all is retired too.
	bare := t.TempDir()
	writeManifest(t, bare, residualOddManifest)
	if checks := residualChecks(t, bare); len(checks) != 0 {
		t.Fatalf("checks = %+v, want none without an openspec/ tree", checks)
	}
}

func TestOpenspecResidualNeverGradesAnOpenspecProject(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, residualOpenspecManifest)
	writeFile(t, root+"/openspec/config.yaml", "schema: spec-driven\n")
	writeFile(t, root+"/openspec/changes/live/tasks.md", "# tasks\n")
	if checks := residualChecks(t, root); len(checks) != 0 {
		t.Fatalf("checks = %+v, want none in openspec mode", checks)
	}
}

// The check is registered in Run and its WARN never fails the command.
func TestOpenspecResidualIsRegisteredAndNeverAnError(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, residualOddManifest)
	writeFile(t, root+"/openspec/config.yaml", "schema: spec-driven\n")
	d := New(root, t.TempDir())
	d.Run()
	found := false
	for _, check := range d.Checks {
		if check.Name == "openspec-residual" {
			found = true
			if check.Severity != WARN {
				t.Fatalf("severity = %v, want WARN", check.Severity)
			}
		}
	}
	if !found {
		t.Fatalf("Run emitted no openspec-residual check: %+v", d.Checks)
	}
}
