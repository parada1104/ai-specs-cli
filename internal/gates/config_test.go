package gates

// plan-build-openspec-odd-align D1: `openspec/config.yaml` is an optional project
// artefact that OpenSpec and agents may read. The CLI neither requires nor grades
// it, so its content never changes a verdict.

import (
	"testing"

	"ai-specs.dev/ai-specs/internal/planbuild"
)

// writeProjectConfig writes a config at the openspec config path.
func writeProjectConfig(t *testing.T, root, body string) {
	t.Helper()
	writeFile(t, planbuild.ConfigPath(root), body)
}

// A Light change carries no verification duty at all.
func TestLightChangePassesWithoutAProjectConfig(t *testing.T) {
	root := newRepo(t)
	archiveWith(t, root, "light-no-config", "Depth: light\n", archiveOpts{})

	if result := CheckPremerge(root, "light-no-config", tierOpt(TierLight)); !result.OK {
		t.Fatalf("light = %+v, want OK without a project config", result)
	}
}

// A Standard change passes with a passing receipt, with or without a config file.
func TestStandardChangeWithAProjectConfigStillPasses(t *testing.T) {
	root := newRepo(t)
	writeProjectConfig(t, root, "schema: spec-driven\n\nstrict_tdd: true\n\n"+
		"testing:\n  runner: go test ./internal/...\n")
	archiveWith(t, root, "std-config", "Depth: standard\n\n"+verificationPlan(1, ""), archiveOpts{spec: true})
	certifyRoot(t, root)

	if result := CheckPremerge(root, "std-config", tierOpt(TierStandard)); !result.OK {
		t.Fatalf("standard = %+v, want OK with a config present", result)
	}
}

// A config that would have blocked is dead weight: the file is a project
// artefact the CLI neither requires nor grades.
func TestProjectConfigIsAnOptionalUngradedFile(t *testing.T) {
	root := newRepo(t)
	writeProjectConfig(t, root, "schema:\n\nstrict_tdd: maybe\n\ntesting:\n  runner: ./tests/run.sh\n")
	archiveWith(t, root, "std-ignored-config", "Depth: standard\n\n"+verificationPlan(1, ""), archiveOpts{spec: true})
	certifyRoot(t, root)

	if result := CheckPremerge(root, "std-ignored-config", tierOpt(TierStandard)); !result.OK {
		t.Fatalf("standard = %+v, want the config ignored", result)
	}
}
