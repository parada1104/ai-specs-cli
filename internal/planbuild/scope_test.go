package planbuild

// Artifact scope (artifact-scope-subrepo S5): the default keeps today's roots and
// only `subrepo` inside a submodule separates the manifest from the artifacts.

import (
	"os"
	"path/filepath"
	"testing"
)

// scopeRepo writes a project manifest at root and returns root.
func scopeRepo(t *testing.T, root, body string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "ai-specs"), 0o755); err != nil {
		t.Fatalf("mkdir manifest: %v", err)
	}
	if err := os.WriteFile(ManifestPath(root), []byte(body), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	return root
}

// scopeSuper builds a superproject declaring apps/api and apps/web, and returns
// the superproject root plus the apps/api root.
func scopeSuper(t *testing.T, body string) (string, string) {
	t.Helper()
	super := scopeRepo(t, t.TempDir(), body)
	api := filepath.Join(super, "apps", "api")
	for _, dir := range []string{api, filepath.Join(super, "apps", "web")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir subrepo: %v", err)
		}
	}
	return super, api
}

const subrepoSuperManifest = "[project]\nname = \"workspace\"\nsubrepos = [\"apps/api\", \"apps/web\"]\nartifact_scope = \"subrepo\"\n"

func TestResolveScopeDefaultKeepsRoot(t *testing.T) {
	root := scopeRepo(t, t.TempDir(), "[project]\nname = \"demo\"\n")
	got := ResolveScope(root)
	if got.Artifact != ArtifactScopeRoot || got.Declared != "" || got.Invalid {
		t.Fatalf("scope = %#v, want the default root scope", got)
	}
	if !samePath(got.ManifestRoot, root) || !samePath(got.ArtifactRoot, root) {
		t.Fatalf("roots = %q/%q, want both %q", got.ManifestRoot, got.ArtifactRoot, root)
	}
	if got.Subrepo || got.Superproject {
		t.Fatalf("scope = %#v, want no subrepo and no superproject", got)
	}
}

func TestResolveScopeWithoutManifestStaysRoot(t *testing.T) {
	root := t.TempDir()
	got := ResolveScope(root)
	if got.Artifact != ArtifactScopeRoot || got.Subrepo {
		t.Fatalf("scope = %#v, want root", got)
	}
	if !samePath(got.ArtifactRoot, root) || !samePath(got.ManifestRoot, root) {
		t.Fatalf("roots = %q/%q, want both %q", got.ArtifactRoot, got.ManifestRoot, root)
	}
}

func TestResolveScopeSubrepoSessionSplitsTheRoots(t *testing.T) {
	super, api := scopeSuper(t, subrepoSuperManifest)
	got := ResolveScope(api)
	if got.Artifact != ArtifactScopeSubrepo || !got.Subrepo || got.Superproject {
		t.Fatalf("scope = %#v, want an active subrepo session", got)
	}
	if !samePath(got.ArtifactRoot, api) {
		t.Fatalf("artifact root = %q, want the session repository %q", got.ArtifactRoot, api)
	}
	if !samePath(got.ManifestRoot, super) {
		t.Fatalf("manifest root = %q, want the superproject %q", got.ManifestRoot, super)
	}
	if !samePath(ManifestPathFor(api), ManifestPath(super)) {
		t.Fatalf("manifest path = %q, want the central one", ManifestPathFor(api))
	}
}

func TestResolveScopeSuperprojectSessionOwesNoArtifact(t *testing.T) {
	super, _ := scopeSuper(t, subrepoSuperManifest)
	got := ResolveScope(super)
	if got.Artifact != ArtifactScopeSubrepo || !got.Superproject || got.Subrepo {
		t.Fatalf("scope = %#v, want the superproject session", got)
	}
	if !samePath(got.ArtifactRoot, super) || !samePath(got.ManifestRoot, super) {
		t.Fatalf("roots = %q/%q, want both %q", got.ArtifactRoot, got.ManifestRoot, super)
	}
}

func TestResolveScopeRootPolicyIgnoresTheSuperproject(t *testing.T) {
	const rootPolicy = "[project]\nname = \"workspace\"\nsubrepos = [\"apps/api\"]\n"
	super, api := scopeSuper(t, rootPolicy)
	got := ResolveScope(api)
	if got.Artifact != ArtifactScopeRoot || got.Subrepo || got.Superproject {
		t.Fatalf("scope = %#v, want the root policy to split nothing", got)
	}
	if !samePath(got.ManifestRoot, api) || !samePath(got.ArtifactRoot, api) {
		t.Fatalf("roots = %q/%q, want both the session repository %q", got.ManifestRoot, got.ArtifactRoot, api)
	}
	if samePath(super, api) {
		t.Fatal("fixture error: the subrepo must differ from the superproject")
	}
}

func TestResolveScopeInvalidValueIsReportedNotApplied(t *testing.T) {
	root := scopeRepo(t, t.TempDir(), "[project]\nname = \"demo\"\nartifact_scope = \"workspace\"\n")
	got := ResolveScope(root)
	if !got.Invalid || got.Artifact != ArtifactScopeRoot {
		t.Fatalf("scope = %#v, want an invalid declaration resolving to root", got)
	}
	if got.Declared != "workspace" {
		t.Fatalf("declared = %q, want the raw value preserved", got.Declared)
	}
}

func TestResolveScopeStandaloneWithSubrepoValueStaysLocal(t *testing.T) {
	root := scopeRepo(t, t.TempDir(), "[project]\nname = \"demo\"\nartifact_scope = \"subrepo\"\n")
	got := ResolveScope(root)
	if got.Artifact != ArtifactScopeSubrepo || got.Subrepo {
		t.Fatalf("scope = %#v, want subrepo declared without a subrepo session", got)
	}
	if !samePath(got.ArtifactRoot, root) || !samePath(got.ManifestRoot, root) {
		t.Fatalf("roots = %q/%q, want both %q", got.ArtifactRoot, got.ManifestRoot, root)
	}
}

func TestDeclaredSubrepos(t *testing.T) {
	super, _ := scopeSuper(t, subrepoSuperManifest)
	got := DeclaredSubrepos(super)
	want := []string{"apps/api", "apps/web"}
	if len(got) != len(want) {
		t.Fatalf("subrepos = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("subrepos = %v, want %v", got, want)
		}
	}
	if got := DeclaredSubrepos(t.TempDir()); len(got) != 0 {
		t.Fatalf("subrepos without a manifest = %v, want none", got)
	}
}
