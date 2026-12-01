package doctor

// Artifact scope check (artifact-scope-subrepo S5/S9).

import (
	"os"
	"path/filepath"
	"testing"
)

const scopeManifest = "[project]\nname = \"workspace\"\nrepo_topology = \"monorepo-submodules\"\nsubrepos = [\"apps/api\"]\n"

func TestCheckArtifactScopeQuietForTheDefault(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, scopeManifest)
	d := New(root, t.TempDir())
	d.checkArtifactScope()
	assertChecks(t, d, []Check{})
}

func TestCheckArtifactScopeRejectsAnUnknownValue(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, scopeManifest+"artifact_scope = \"workspace\"\n")
	d := New(root, t.TempDir())
	d.checkArtifactScope()
	assertChecks(t, d, []Check{
		{ERROR, "artifact-scope",
			`[project].artifact_scope = "workspace" is not an accepted scope; the accepted values are "root" and "subrepo", and "root" is the one applied`,
			"Set the key to one of the accepted values, or remove it to keep the root scope."},
	})
}

func TestCheckArtifactScopeReportsTheScaffoldAndTheMigration(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, scopeManifest+"artifact_scope = \"subrepo\"\n")
	writeScopeFile(t, root, "odd/tasks/legacy.md", "# plan\n")
	writeScopeFile(t, root, "odd/changes/legacy/specs/x/spec.md", "# spec\n")
	writeScopeFile(t, root, "odd/changes/archive/2026-01-01-old/specs/x/spec.md", "# spec\n")
	d := New(root, t.TempDir())
	d.checkArtifactScope()
	assertChecks(t, d, []Check{
		{INFO, "artifact-scope",
			"subrepo (via [project].artifact_scope); the ODD artifacts live in the repository where the session runs", ""},
		{WARN, "artifact-scope-scaffold",
			"1 declared subrepo(s) carry no odd/ tree: [apps/api]",
			"Run 'ai-specs sync' to scaffold each subrepo target."},
		{WARN, "artifact-scope-migration",
			"2 change artifact(s) still live in the superproject: [odd/tasks/legacy.md odd/changes/legacy]",
			"Move each change to the repository it touches and follow docs/artifact-scope.md."},
	})
}

func TestCheckArtifactScopeIsQuietOnceMigrated(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, scopeManifest+"artifact_scope = \"subrepo\"\n")
	for _, dir := range []string{"specs", "tasks", "changes"} {
		if err := os.MkdirAll(filepath.Join(root, "apps", "api", "odd", dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := New(root, t.TempDir())
	d.checkArtifactScope()
	assertChecks(t, d, []Check{
		{INFO, "artifact-scope",
			"subrepo (via [project].artifact_scope); the ODD artifacts live in the repository where the session runs", ""},
	})
}

func TestCheckArtifactScopeNamesAMissingSubmoduleTopology(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, "[project]\nname = \"workspace\"\nartifact_scope = \"subrepo\"\n")
	d := New(root, t.TempDir())
	d.checkArtifactScope()
	assertChecks(t, d, []Check{
		{INFO, "artifact-scope",
			"subrepo (via [project].artifact_scope); the ODD artifacts live in the repository where the session runs", ""},
		{WARN, "artifact-scope-topology",
			`[project].artifact_scope = "subrepo" but the repository topology resolves to standalone, so no subrepo exists to own the artifacts; the policy keeps applying to this repository`,
			"Declare [project].repo_topology = \"monorepo-submodules\" with subrepos, or remove the artifact scope."},
	})
}

// writeScopeFile writes one file of the fixture project.
func writeScopeFile(t *testing.T, root, path, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
