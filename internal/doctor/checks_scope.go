package doctor

// Artifact scope check (artifact-scope-subrepo S5/S9): the declared policy is
// validated, the superproject's scaffolding duty is reported, and the artifacts a
// migration still has to move are named instead of moved.

import (
	"fmt"
	"os"
	"path/filepath"

	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/ai-specs/internal/target"
)

// checkArtifactScope reports the artifact scope of the project. The default scope
// says nothing: it is the pre-existing behavior and needs no check.
func (d *Doctor) checkArtifactScope() {
	if !isFile(d.manifestPath()) {
		return
	}
	scope := planbuild.ResolveScope(d.Root)
	if scope.Invalid {
		d.add(ERROR, "artifact-scope", fmt.Sprintf(
			"[project].%s = %q is not an accepted scope; the accepted values are %q and %q, and %q is the one applied",
			planbuild.ArtifactScopeKey, scope.Declared,
			planbuild.ArtifactScopeRoot, planbuild.ArtifactScopeSubrepo, planbuild.ArtifactScopeRoot),
			"Set the key to one of the accepted values, or remove it to keep the root scope.")
		return
	}
	if !scope.SubrepoScope() {
		return
	}
	d.add(INFO, "artifact-scope", fmt.Sprintf(
		"subrepo (via [project].%s); the ODD artifacts live in the repository where the session runs",
		planbuild.ArtifactScopeKey))

	data := d.manifestData()
	if data == nil {
		return
	}
	if topo := target.ProjectRepoTopology(d.Root, data); topo.Resolved != "monorepo-submodules" {
		d.add(WARN, "artifact-scope-topology", fmt.Sprintf(
			"[project].%s = %q but the repository topology resolves to %s, so no subrepo exists to own the artifacts; the policy keeps applying to this repository",
			planbuild.ArtifactScopeKey, planbuild.ArtifactScopeSubrepo, topo.Resolved),
			"Declare [project].repo_topology = \"monorepo-submodules\" with subrepos, or remove the artifact scope.")
	}

	var missing []string
	for _, rel := range planbuild.DeclaredSubrepos(d.Root) {
		info, err := os.Stat(filepath.Join(d.Root, filepath.FromSlash(rel), "odd"))
		if err != nil || !info.IsDir() {
			missing = append(missing, rel)
		}
	}
	if len(missing) > 0 {
		d.add(WARN, "artifact-scope-scaffold", fmt.Sprintf(
			"%d declared subrepo(s) carry no odd/ tree: %v", len(missing), missing),
			"Run 'ai-specs sync' to scaffold each subrepo target.")
	}

	if held := heldChangeArtifacts(d.Root); len(held) > 0 {
		d.add(WARN, "artifact-scope-migration", fmt.Sprintf(
			"%d change artifact(s) still live in the superproject: %v", len(held), held),
			"Move each change to the repository it touches and follow docs/artifact-scope.md.")
	}
}

// heldChangeArtifacts lists the ODD change artifacts a superproject still holds: the
// plans under odd/tasks and the change folders under odd/changes, archive excluded.
func heldChangeArtifacts(root string) []string {
	var held []string
	tasks, err := os.ReadDir(filepath.Join(root, "odd", "tasks"))
	if err == nil {
		for _, entry := range tasks {
			if !entry.IsDir() && filepath.Ext(entry.Name()) == ".md" {
				held = append(held, filepath.ToSlash(filepath.Join("odd", "tasks", entry.Name())))
			}
		}
	}
	changes, err := os.ReadDir(filepath.Join(root, "odd", "changes"))
	if err == nil {
		for _, entry := range changes {
			if entry.IsDir() && entry.Name() != "archive" {
				held = append(held, filepath.ToSlash(filepath.Join("odd", "changes", entry.Name())))
			}
		}
	}
	return held
}
