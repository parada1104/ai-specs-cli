package doctor

// Artifact scope check.

import "testing"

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

func TestCheckArtifactScopeNamesTheSubrepoPolicy(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, scopeManifest+"artifact_scope = \"subrepo\"\n")
	d := New(root, t.TempDir())
	d.checkArtifactScope()
	assertChecks(t, d, []Check{
		{INFO, "artifact-scope",
			"subrepo (via [project].artifact_scope); a session inside a subrepo reads this repository's manifest", ""},
	})
}

func TestCheckArtifactScopeNamesAMissingSubmoduleTopology(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, "[project]\nname = \"workspace\"\nartifact_scope = \"subrepo\"\n")
	d := New(root, t.TempDir())
	d.checkArtifactScope()
	assertChecks(t, d, []Check{
		{INFO, "artifact-scope",
			"subrepo (via [project].artifact_scope); a session inside a subrepo reads this repository's manifest", ""},
		{WARN, "artifact-scope-topology",
			`[project].artifact_scope = "subrepo" but the repository topology resolves to standalone, so no subrepo exists for the policy to apply to`,
			"Declare [project].repo_topology = \"monorepo-submodules\" with subrepos, or remove the artifact scope."},
	})
}
