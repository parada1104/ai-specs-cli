package doctor

// Artifact scope check: the declared policy is validated against the topology.

import (
	"fmt"

	"ai-specs.dev/ai-specs/internal/project"
	"ai-specs.dev/ai-specs/internal/target"
)

// checkArtifactScope reports the artifact scope of the project. The default scope
// says nothing: it is the pre-existing behavior and needs no check.
func (d *Doctor) checkArtifactScope() {
	if !isFile(d.manifestPath()) {
		return
	}
	scope := project.ResolveScope(d.Root)
	if scope.Invalid {
		d.add(ERROR, "artifact-scope", fmt.Sprintf(
			"[project].%s = %q is not an accepted scope; the accepted values are %q and %q, and %q is the one applied",
			project.ArtifactScopeKey, scope.Declared,
			project.ArtifactScopeRoot, project.ArtifactScopeSubrepo, project.ArtifactScopeRoot),
			"Set the key to one of the accepted values, or remove it to keep the root scope.")
		return
	}
	if !scope.SubrepoScope() {
		return
	}
	d.add(INFO, "artifact-scope", fmt.Sprintf(
		"subrepo (via [project].%s); a session inside a subrepo reads this repository's manifest",
		project.ArtifactScopeKey))

	data := d.manifestData()
	if data == nil {
		return
	}
	if topo := target.ProjectRepoTopology(d.Root, data); topo.Resolved != "monorepo-submodules" {
		d.add(WARN, "artifact-scope-topology", fmt.Sprintf(
			"[project].%s = %q but the repository topology resolves to %s, so no subrepo exists for the policy to apply to",
			project.ArtifactScopeKey, project.ArtifactScopeSubrepo, topo.Resolved),
			"Declare [project].repo_topology = \"monorepo-submodules\" with subrepos, or remove the artifact scope.")
	}
}
