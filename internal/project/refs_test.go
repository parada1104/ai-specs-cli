package project

import "testing"

func TestIntegrationBranchReadsTheWorktreeRecipe(t *testing.T) {
	root := t.TempDir()
	if got := IntegrationBranch(root); got != "" {
		t.Fatalf("IntegrationBranch without a manifest = %q", got)
	}
	writeFile(t, root, ManifestRelPath, "[recipes.worktree-flow.config]\nintegration_branch = \" develop \"\n")
	if got := IntegrationBranch(root); got != "develop" {
		t.Fatalf("IntegrationBranch = %q, want develop", got)
	}
	writeFile(t, root, ManifestRelPath, "[recipes.worktree-flow.config]\nintegration_branch = 3\n")
	if got := IntegrationBranch(root); got != "" {
		t.Fatalf("IntegrationBranch of a non-string = %q", got)
	}
}

func TestBaseRefPrefersTheDeclaredBranchAndTheRemote(t *testing.T) {
	root := branchRepo(t, nil)
	if got := BaseRef(root); got != "main" {
		t.Fatalf("BaseRef = %q, want the main fallback", got)
	}
	gitRun(t, root, "branch", "development")
	if got := BaseRef(root); got != "development" {
		t.Fatalf("BaseRef = %q, want the default base", got)
	}
	writeFile(t, root, ManifestRelPath, "[recipes.vcs-flow.config]\nbase_branch = \"trunk\"\n")
	gitRun(t, root, "branch", "trunk")
	if got := BaseRef(root); got != "trunk" {
		t.Fatalf("BaseRef = %q, want the declared base", got)
	}
	gitRun(t, root, "update-ref", "refs/remotes/origin/trunk", "HEAD")
	if got := BaseRef(root); got != "origin/trunk" {
		t.Fatalf("BaseRef = %q, want the remote-tracking ref first", got)
	}
	if got := BaseRef(t.TempDir()); got != "" {
		t.Fatalf("BaseRef outside a repository = %q", got)
	}
}

func TestTrackingDeclaredReadsTheManifestOnly(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "openspec/config.yaml", "tracking:\n  provider: trello\n")
	if TrackingDeclared(root) {
		t.Fatal("openspec/config.yaml declared a tracker")
	}
	writeFile(t, root, ManifestRelPath, "[tracking]\nprovider = \"trello\"\n")
	if !TrackingDeclared(root) {
		t.Fatal("[tracking] did not declare a tracker")
	}
}
