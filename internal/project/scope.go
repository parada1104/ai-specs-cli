package project

// Artifact scope: which manifest governs a session that runs inside a submodule. Only
// `subrepo` hands it to the central superproject, so the default `root` scope reads the
// manifest of the repository the command was given.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/worktree-gate/gitpath"
)

const (
	// ArtifactScopeRoot reads the manifest of the repository the command was given.
	// It is the default.
	ArtifactScopeRoot = "root"
	// ArtifactScopeSubrepo reads the central superproject's manifest from a session that
	// runs inside one of its subrepos.
	ArtifactScopeSubrepo = "subrepo"
	// ArtifactScopeKey is the manifest key under [project].
	ArtifactScopeKey = "artifact_scope"
	// ProjectSection is the manifest section carrying the artifact scope.
	ProjectSection = "project"
	// ancestorsWalk bounds the search for the central manifest.
	ancestorsWalk = 8
)

// Scope answers, for one repository root, which repository holds the authoritative
// manifest.
type Scope struct {
	// Declared is the raw [project].artifact_scope value, "" when absent.
	Declared string
	// Artifact is the resolved scope: root or subrepo.
	Artifact string
	// Invalid reports a declared value that is neither root nor subrepo; it
	// resolves to root and the caller reports it instead of applying it.
	Invalid bool
	// RepoRoot is the repository root the caller asked about.
	RepoRoot string
	// ManifestRoot is the repository whose ai-specs/ai-specs.toml governs product
	// scope and tracker configuration.
	ManifestRoot string
	// Subrepo reports that the session runs inside a subrepo of ManifestRoot.
	Subrepo bool
}

// SubrepoScope reports whether the subrepo policy is in force.
func (s Scope) SubrepoScope() bool {
	return s.Artifact == ArtifactScopeSubrepo
}

// ResolveScope resolves the artifact scope of one repository root. The policy is
// read from the root's own manifest, or from the central one when the root is a
// submodule that carries none. An absent policy, an unreadable manifest or an
// unknown value falls back to root.
func ResolveScope(root string) Scope {
	repoRoot := root
	if absolute, err := filepath.Abs(root); err == nil {
		repoRoot = absolute
	}
	scope := Scope{
		Artifact:     ArtifactScopeRoot,
		RepoRoot:     repoRoot,
		ManifestRoot: repoRoot,
	}

	declared, ok, manifestRoot := declaredArtifactScope(repoRoot)
	scope.Declared = declared
	if !ok {
		return scope
	}
	switch declared {
	case ArtifactScopeRoot:
		return scope
	case ArtifactScopeSubrepo:
		scope.Artifact = ArtifactScopeSubrepo
	default:
		scope.Invalid = true
		return scope
	}

	// Active policy: only a session inside a subrepo reads another manifest.
	if isSubrepoOf(repoRoot, manifestRoot) {
		scope.Subrepo = true
		scope.ManifestRoot = manifestRoot
	}
	return scope
}

// ManifestRoot is the repository whose manifest governs the given root: the
// central superproject for a session inside a submodule under the subrepo
// policy, and the root itself otherwise.
func ManifestRoot(root string) string {
	return ResolveScope(root).ManifestRoot
}

// ManifestPathFor is the manifest path that governs root.
func ManifestPathFor(root string) string {
	return ManifestPath(ManifestRoot(root))
}

// DeclaredSubrepos lists the [project].subrepos entries of the manifest at root,
// normalized the way the rest of the CLI normalizes them.
func DeclaredSubrepos(root string) []string {
	manifest, err := config.LoadManifest(ManifestPath(root))
	if err != nil {
		return nil
	}
	project, ok := manifest.Table(ProjectSection)
	if !ok {
		return nil
	}
	items, ok := project.Array("subrepos")
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if value, isString := item.(string); isString {
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				out = append(out, trimmed)
			}
		}
	}
	return out
}

// declaredArtifactScope reads the policy and the manifest root that carries it.
func declaredArtifactScope(repoRoot string) (string, bool, string) {
	if declared, ok := readArtifactScope(repoRoot); ok {
		return declared, true, repoRoot
	}
	// A submodule carries no manifest of its own, so the policy is central.
	central, found := centralManifestRoot(repoRoot)
	if !found {
		return "", false, repoRoot
	}
	declared, ok := readArtifactScope(central)
	if !ok {
		return "", false, repoRoot
	}
	return declared, true, central
}

// readArtifactScope reports the raw scope value of the manifest at root.
func readArtifactScope(root string) (string, bool) {
	manifest, err := config.LoadManifest(ManifestPath(root))
	if err != nil {
		return "", false
	}
	project, ok := manifest.Table(ProjectSection)
	if !ok {
		return "", false
	}
	value, ok := project.String(ArtifactScopeKey)
	if !ok {
		return "", false
	}
	return strings.TrimSpace(value), true
}

// centralManifestRoot is the manifest root of a submodule session: the nearest
// ancestor holding a manifest when repoRoot is one of its subrepos. A linked
// worktree of a submodule may sit anywhere, even inside another project carrying
// its own manifest, so a foreign ancestor never hides the superproject derived
// from the Git common directory. Without such an owner, the nearest ancestor
// keeps its previous role.
func centralManifestRoot(repoRoot string) (string, bool) {
	dir, found := ancestorManifestRoot(repoRoot)
	if found && isSubrepoOf(repoRoot, dir) {
		return dir, true
	}
	if super := submoduleSuperproject(repoRoot); super != "" {
		if info, err := os.Stat(ManifestPath(super)); err == nil && !info.IsDir() {
			return super, true
		}
	}
	return dir, found
}

// ProjectRoot is the root whose manifest governs start, which may be any directory
// of a project: the nearest manifest inside start's own repository, then the
// superproject's for a submodule, then the nearest ancestor's.
func ProjectRoot(start string) (string, bool) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", false
	}
	toplevel := gitToplevel(dir)
	for {
		if info, err := os.Stat(ManifestPath(dir)); err == nil && !info.IsDir() {
			return dir, true
		}
		if parent := filepath.Dir(dir); parent != dir && (toplevel == "" || !samePath(dir, toplevel)) {
			dir = parent
			continue
		}
		break
	}
	if toplevel == "" {
		return "", false
	}
	return centralManifestRoot(toplevel)
}

// ancestorManifestRoot is the nearest ancestor of repoRoot holding a manifest.
func ancestorManifestRoot(repoRoot string) (string, bool) {
	dir := filepath.Dir(repoRoot)
	for i := 0; i < ancestorsWalk; i++ {
		parent := filepath.Dir(dir)
		if dir == "" || dir == parent {
			return "", false
		}
		if info, err := os.Stat(ManifestPath(dir)); err == nil && !info.IsDir() {
			return dir, true
		}
		dir = parent
	}
	return "", false
}

// isSubrepoOf reports whether root is a subrepo of super: declared in
// [project].subrepos, registered as a Git submodule, or both.
func isSubrepoOf(root, super string) bool {
	toplevel := gitToplevel(root)
	if toplevel == "" {
		toplevel = root
	}
	if samePath(toplevel, super) || samePath(root, super) {
		return false
	}
	for _, rel := range DeclaredSubrepos(super) {
		declared := filepath.Join(super, filepath.FromSlash(rel))
		if samePath(declared, toplevel) || samePath(declared, root) {
			return true
		}
	}
	return samePath(gitSuperproject(root), super) || samePath(submoduleSuperproject(root), super)
}

// submoduleSuperproject is the superproject working tree that owns the Git
// directory of a submodule, "" otherwise. A submodule keeps its repository in
// <super>/.git/modules/<name>, and every linked worktree of that submodule
// shares it as its common directory, which --show-superproject-working-tree
// does not report for a linked worktree.
func submoduleSuperproject(dir string) string {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return ""
	}
	common := gitpath.Absolute(dir, string(out))
	marker := string(filepath.Separator) + filepath.Join(".git", "modules") + string(filepath.Separator)
	if index := strings.Index(common, marker); index > 0 {
		return common[:index]
	}
	return ""
}

// gitToplevel is the repository root of dir, "" outside a repository.
func gitToplevel(dir string) string {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// gitSuperproject is the superproject of a submodule checkout, "" otherwise.
func gitSuperproject(dir string) string {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-superproject-working-tree").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// samePath compares two paths after a best-effort symlink resolution, so a
// temporary directory reached through /var and /private/var still matches.
func samePath(left, right string) bool {
	if left == "" || right == "" {
		return false
	}
	return resolvePath(left) == resolvePath(right)
}

func resolvePath(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		absolute = path
	}
	if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(absolute)
}
