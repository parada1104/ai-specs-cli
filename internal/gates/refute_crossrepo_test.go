package gates

import (
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/planbuild"
)

const crossRepoSpec = "# cap\n\n### Requirement: one\n"

// subrepoProject is a superproject with one submodule at `server`, the manifest
// declaring scope as its artifact_scope, and a canonical spec committed at
// superSpec (in the superproject) or subSpec (in the submodule) before the base.
func subrepoProject(t *testing.T, scope, superSpec, subSpec string) (root, base string) {
	t.Helper()
	sub := t.TempDir()
	gitRun(t, sub, "init", "-q")
	gitRun(t, sub, "config", "user.email", "test@example.invalid")
	gitRun(t, sub, "config", "user.name", "test")
	writeFile(t, filepath.Join(sub, "README.md"), "# server\n")
	if subSpec != "" {
		writeFile(t, filepath.Join(sub, filepath.FromSlash(subSpec)), crossRepoSpec)
	}
	gitRun(t, sub, "add", "-A")
	gitRun(t, sub, "commit", "-q", "-m", "baseline")

	root, _ = refuteRepo(t)
	manifest := "[recipes.plan-build-flow.config]\nmode = \"odd\"\n"
	if scope != "" {
		manifest = "[project]\nartifact_scope = \"" + scope + "\"\n\n" + manifest
	}
	writeFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), manifest)
	if superSpec != "" {
		writeFile(t, filepath.Join(root, filepath.FromSlash(superSpec)), crossRepoSpec)
	}
	gitRun(t, root, "-c", "protocol.file.allow=always", "submodule", "add", "-q", "file://"+sub, "server")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "the project")
	for _, dir := range []string{root, filepath.Join(root, "server")} {
		gitRun(t, dir, "config", "user.email", "test@example.invalid")
		gitRun(t, dir, "config", "user.name", "test")
	}
	base = strings.TrimSpace(gitOutput(t, root, "rev-parse", "HEAD"))
	return root, base
}

// commitSubmodule commits the submodule's working tree, then records its new
// pointer together with the superproject's own staged changes.
func commitSubmodule(t *testing.T, root string) {
	t.Helper()
	server := filepath.Join(root, "server")
	gitRun(t, server, "add", "-A")
	gitRun(t, server, "commit", "-q", "-m", "docs: the submodule side")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "docs: move the pointer")
}

// moveToSubmodule moves openspec/specs/cap/spec.md from the superproject into
// the submodule's odd/specs with content (unchanged when content is empty).
func moveToSubmodule(t *testing.T, scope, content string) (root, base string) {
	t.Helper()
	root, base = subrepoProject(t, scope, "openspec/specs/cap/spec.md", "")
	if content == "" {
		content = crossRepoSpec
	}
	writeFile(t, filepath.Join(root, "server", "odd", "specs", "cap", "spec.md"), content)
	gitRun(t, root, "rm", "-q", "openspec/specs/cap/spec.md")
	commitSubmodule(t, root)
	return root, base
}

// Under artifact_scope = "subrepo" a canonical spec moved byte for byte from the
// superproject into a submodule whose pointer the same diff moves changes no
// rule: the submodule adds the blob the superproject deletes.
func TestRefuteRaPassesAPureMoveIntoASubrepo(t *testing.T) {
	root, base := moveToSubmodule(t, planbuild.ArtifactScopeSubrepo, "")
	if blockers := refutations(root, planbuild.ModeOdd, "thing", &base); len(blockers) != 0 {
		t.Fatalf("Refutations = %q, want none for a pure move into the subrepo", blockers)
	}
}

// The other direction pairs the same way: the submodule deletes the blob the
// superproject adds.
func TestRefuteRaPassesAPureMoveOutOfASubrepo(t *testing.T) {
	root, base := subrepoProject(t, planbuild.ArtifactScopeSubrepo, "", "odd/specs/cap/spec.md")
	gitRun(t, filepath.Join(root, "server"), "rm", "-q", "odd/specs/cap/spec.md")
	writeFile(t, filepath.Join(root, "odd", "specs", "cap", "spec.md"), crossRepoSpec)
	commitSubmodule(t, root)
	if blockers := refutations(root, planbuild.ModeOdd, "thing", &base); len(blockers) != 0 {
		t.Fatalf("Refutations = %q, want none for a pure move out of the subrepo", blockers)
	}
}

// A real deletion still blocks even though the submodule pointer moves: nothing
// in either repository carries the deleted blob.
func TestRefuteRaBlocksASuperprojectDeletionBesideASubmoduleChange(t *testing.T) {
	root, base := subrepoProject(t, planbuild.ArtifactScopeSubrepo, "openspec/specs/cap/spec.md", "")
	writeFile(t, filepath.Join(root, "server", "notes.md"), "unrelated\n")
	gitRun(t, root, "rm", "-q", "openspec/specs/cap/spec.md")
	commitSubmodule(t, root)
	assertRaNames(t, refutations(root, planbuild.ModeOdd, "thing", &base), "openspec/specs/cap/spec.md")
}

// A move that changes a byte on the way is a content change and still owes a delta.
func TestRefuteRaBlocksAMoveIntoASubrepoThatChangesTheContent(t *testing.T) {
	root, base := moveToSubmodule(t, planbuild.ArtifactScopeSubrepo, "# cap\n\n### Requirement: two\n")
	assertRaNames(t, refutations(root, planbuild.ModeOdd, "thing", &base), "openspec/specs/cap/spec.md")
}

// Only the subrepo policy keeps canonical specs per repository; under the default
// scope the superproject is the artifact root, so moving a spec out of it is a loss.
func TestRefuteRaBlocksAMoveIntoASubmoduleWithoutTheSubrepoScope(t *testing.T) {
	for _, scope := range []string{"", planbuild.ArtifactScopeRoot} {
		t.Run("scope="+scope, func(t *testing.T) {
			root, base := moveToSubmodule(t, scope, "")
			assertRaNames(t, refutations(root, planbuild.ModeOdd, "thing", &base), "openspec/specs/cap/spec.md")
		})
	}
}

// With the submodule not checked out its side of the move cannot be read, so the
// deletion is graded as before instead of trusting the pointer.
func TestRefuteRaBlocksAMoveIntoASubmoduleThatIsNotCheckedOut(t *testing.T) {
	root, base := moveToSubmodule(t, planbuild.ArtifactScopeSubrepo, "")
	gitRun(t, root, "submodule", "deinit", "-q", "-f", "server")
	assertRaNames(t, refutations(root, planbuild.ModeOdd, "thing", &base), "openspec/specs/cap/spec.md")
}

// The submodule's own move between its canonical trees nets to no addition, so it
// cannot answer for a spec the superproject deletes.
func TestRefuteRaBlocksADeletionBesideASubmoduleInternalMove(t *testing.T) {
	root, base := subrepoProject(t, planbuild.ArtifactScopeSubrepo, "odd/specs/cap/spec.md", "openspec/specs/other/spec.md")
	server := filepath.Join(root, "server")
	gitRun(t, server, "rm", "-q", "openspec/specs/other/spec.md")
	writeFile(t, filepath.Join(server, "odd", "specs", "other", "spec.md"), crossRepoSpec)
	gitRun(t, root, "rm", "-q", "odd/specs/cap/spec.md")
	commitSubmodule(t, root)
	assertRaNames(t, refutations(root, planbuild.ModeOdd, "thing", &base), "odd/specs/cap/spec.md")
}

// One submodule addition answers for one superproject deletion only.
func TestRefuteRaPairsOneSubmoduleAdditionWithOneDeletion(t *testing.T) {
	root, _ := subrepoProject(t, planbuild.ArtifactScopeSubrepo, "openspec/specs/cap/spec.md", "")
	commitContent(t, root, "openspec/specs/copy/spec.md", crossRepoSpec, "docs: a second copy")
	base := strings.TrimSpace(gitOutput(t, root, "rev-parse", "HEAD"))
	writeFile(t, filepath.Join(root, "server", "odd", "specs", "cap", "spec.md"), crossRepoSpec)
	gitRun(t, root, "rm", "-q", "openspec/specs/cap/spec.md", "openspec/specs/copy/spec.md")
	commitSubmodule(t, root)
	if blockers := refutations(root, planbuild.ModeOdd, "thing", &base); !strings.HasPrefix(joinedBlockers(blockers), "R-a:") {
		t.Fatalf("Refutations = %q, want R-a for two deletions and one submodule addition", blockers)
	}
}

func assertRaNames(t *testing.T, blockers []string, spec string) {
	t.Helper()
	joined := joinedBlockers(blockers)
	if !strings.HasPrefix(joined, "R-a:") || !strings.Contains(joined, "`"+spec+"`") ||
		!strings.Contains(joined, "carries no delta") {
		t.Fatalf("Refutations = %q, want R-a naming %q", blockers, spec)
	}
}
