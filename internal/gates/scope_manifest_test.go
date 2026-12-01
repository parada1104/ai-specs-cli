package gates

// Artifact scope (artifact-scope-subrepo S5): under the subrepo policy the manifest
// readers must still find the central one, so mode, posture and integration branch
// survive a session that runs inside a submodule.

import (
	"os"
	"path/filepath"
	"testing"

	"ai-specs.dev/ai-specs/internal/planbuild"
)

const scopeSuperManifest = `[project]
name = "workspace"
subrepos = ["apps/api"]
artifact_scope = "subrepo"

[recipes.plan-build-flow.config]
mode = "odd"
require = ["merge"]

[recipes.worktree-flow.config]
integration_branch = "development"
`

// scopeSuperRepo builds a superproject declaring apps/api and returns both roots.
func scopeSuperRepo(t *testing.T) (string, string) {
	t.Helper()
	super := t.TempDir()
	if err := os.MkdirAll(filepath.Join(super, "ai-specs"), 0o755); err != nil {
		t.Fatalf("mkdir manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(super, "ai-specs", "ai-specs.toml"), []byte(scopeSuperManifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	api := filepath.Join(super, "apps", "api")
	if err := os.MkdirAll(api, 0o755); err != nil {
		t.Fatalf("mkdir subrepo: %v", err)
	}
	return super, api
}

func TestManifestReadersFollowTheCentralManifest(t *testing.T) {
	super, api := scopeSuperRepo(t)
	if got := planbuild.ResolveRepo(api); got != planbuild.ModeOdd {
		t.Fatalf("mode from the subrepo root = %q, want the central %q", got, planbuild.ModeOdd)
	}
	if got := IntegrationBranch(api); got != "development" {
		t.Fatalf("integration branch from the subrepo root = %q, want development", got)
	}
	posture := LoadPosture(api)
	if len(posture.Require) != 1 || posture.Require[0] != "merge" {
		t.Fatalf("posture from the subrepo root = %#v, want the central require", posture)
	}
	if same := planbuild.ManifestPathFor(api); same != filepath.Join(super, "ai-specs", "ai-specs.toml") {
		t.Fatalf("manifest path = %q, want the central one", same)
	}
}

func TestManifestReadersStayLocalWithoutThePolicy(t *testing.T) {
	super, api := scopeSuperRepo(t)
	local := planbuild.ManifestPath(super)
	body, err := os.ReadFile(local)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	without := "[project]\nname = \"workspace\"\nsubrepos = [\"apps/api\"]\n\n[recipes.worktree-flow.config]\nintegration_branch = \"development\"\n"
	if err := os.WriteFile(local, []byte(without), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if len(body) == 0 {
		t.Fatal("fixture error: the manifest must not be empty")
	}
	if got := IntegrationBranch(api); got != "" {
		t.Fatalf("integration branch from the subrepo root = %q, want none under the root policy", got)
	}
}
