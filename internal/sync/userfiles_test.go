package sync

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/lock"
	"ai-specs.dev/ai-specs/internal/projectcache"
)

func seedUserFileRecipe(t *testing.T, home, recipeTOML string, files map[string]string) string {
	t.Helper()
	recipeDir := filepath.Join(home, "catalog", "recipes", "uf-demo")
	if err := os.MkdirAll(recipeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	spineWrite(t, filepath.Join(recipeDir, "recipe.toml"), recipeTOML, 0o644)
	for rel, content := range files {
		spineWrite(t, filepath.Join(recipeDir, filepath.FromSlash(rel)), content, 0o644)
	}
	return recipeDir
}

const ufRecipeTOML = `
[recipe]
id = "uf-demo"
name = "UF Demo"
description = "user files demo"
version = "1.0.0"

[config.provider]
required = false
type = "string"
default = "alpha"
enum = ["alpha", "beta"]

[[provides.user_files]]
source = "templates/common.md"
target = "ai-specs/recipes/uf-demo/templates/common.md"
description = "Shared note"

[[provides.user_files]]
source = "templates/alpha.md"
target = "ai-specs/recipes/uf-demo/templates/alpha.md"
description = "Alpha note"
when_config = { provider = "alpha" }

[[provides.user_files]]
source = "templates/beta.md"
target = "ai-specs/recipes/uf-demo/templates/beta.md"
description = "Beta note"
when_config = { provider = "beta" }
`

func writeUFProjectManifest(t *testing.T, project, provider string, enabled bool) {
	t.Helper()
	en := "false"
	if enabled {
		en = "true"
	}
	body := "[project]\nname = \"uf-test\"\nsubrepos = []\n\n" +
		"[agents]\nenabled = [\"claude\"]\n\n" +
		"[recipes.uf-demo]\nenabled = " + en + "\n"
	if provider != "" {
		body += "[recipes.uf-demo.config]\nprovider = \"" + provider + "\"\n"
	}
	spineWrite(t, filepath.Join(project, "ai-specs", "ai-specs.toml"), body, 0o644)
}

func TestUserFilesMaterializeWhenConfigSwitchAndDisable(t *testing.T) {
	home := t.TempDir()
	project := t.TempDir()
	seedUserFileRecipe(t, home, ufRecipeTOML, map[string]string{
		"templates/common.md": "common v1\n",
		"templates/alpha.md":  "alpha v1\n",
		"templates/beta.md":   "beta v1\n",
	})
	writeUFProjectManifest(t, project, "alpha", true)

	// 1. Initial sync materializes common + alpha (mode 0644), NOT beta.
	var out, errW bytes.Buffer
	if rc := Run([]string{"sync", project}, home, strings.NewReader(""), &out, &errW); rc != 0 {
		t.Fatalf("sync rc=%d stderr=%s stdout=%s", rc, errW.String(), out.String())
	}
	commonPath := filepath.Join(project, "ai-specs/recipes/uf-demo/templates/common.md")
	alphaPath := filepath.Join(project, "ai-specs/recipes/uf-demo/templates/alpha.md")
	betaPath := filepath.Join(project, "ai-specs/recipes/uf-demo/templates/beta.md")
	if fi, err := os.Stat(alphaPath); err != nil || fi.Mode().Perm() != 0o644 {
		t.Fatalf("alpha stat err=%v mode=%o, want 0644", err, fi.Mode().Perm())
	}
	if _, err := os.Stat(betaPath); !os.IsNotExist(err) {
		t.Fatalf("beta should not exist for provider=alpha, err=%v", err)
	}
	lockPath := filepath.Join(project, "ai-specs", ".ai-specs.lock")
	lk, err := lock.LoadLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	if rec := lk.Managed["ai-specs/recipes/uf-demo/templates/alpha.md"]; rec["kind"] != UserFileKind || rec["recipe"] != "uf-demo" {
		t.Fatalf("alpha lock record = %#v", rec)
	}

	// 2. Edit alpha (user modification), update catalog common -> v2.
	spineWrite(t, alphaPath, "alpha CUSTOM\n", 0o644)
	spineWrite(t, filepath.Join(home, "catalog/recipes/uf-demo/templates/common.md"), "common v2\n", 0o644)
	out.Reset()
	errW.Reset()
	if rc := Run([]string{"sync", project}, home, strings.NewReader(""), &out, &errW); rc != 0 {
		t.Fatalf("resync rc=%d stderr=%s", rc, errW.String())
	}
	if got, _ := os.ReadFile(commonPath); string(got) != "common v2\n" {
		t.Fatalf("unmodified common not refreshed: %q", got)
	}
	if got, _ := os.ReadFile(alphaPath); string(got) != "alpha CUSTOM\n" {
		t.Fatalf("user-modified alpha clobbered: %q", got)
	}
	if strings.Contains(errW.String(), "alpha.md") {
		t.Fatalf("user-modified alpha should be preserved silently, got stderr=%s", errW.String())
	}

	// 3. Switch provider alpha -> beta: beta created, modified alpha preserved with notice.
	writeUFProjectManifest(t, project, "beta", true)
	out.Reset()
	errW.Reset()
	if rc := Run([]string{"sync", project}, home, strings.NewReader(""), &out, &errW); rc != 0 {
		t.Fatalf("switch sync rc=%d stderr=%s", rc, errW.String())
	}
	if got, _ := os.ReadFile(betaPath); string(got) != "beta v1\n" {
		t.Fatalf("beta not materialized on switch: %q", got)
	}
	if got, _ := os.ReadFile(alphaPath); string(got) != "alpha CUSTOM\n" {
		t.Fatalf("modified alpha deleted on provider switch: %q", got)
	}
	if !strings.Contains(out.String(), "preserved modified user-file ai-specs/recipes/uf-demo/templates/alpha.md") {
		t.Fatalf("expected non-fatal preserve notice for alpha, stdout=%s", out.String())
	}

	// 4. Disable recipe: unmodified common & beta removed cleanly + lock dropped; modified alpha kept.
	writeUFProjectManifest(t, project, "beta", false)
	out.Reset()
	errW.Reset()
	if rc := Run([]string{"sync", project}, home, strings.NewReader(""), &out, &errW); rc != 0 {
		t.Fatalf("disable sync rc=%d stderr=%s", rc, errW.String())
	}
	for _, gone := range []string{commonPath, betaPath} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Fatalf("unmodified inactive file %s still exists (err=%v)", gone, err)
		}
	}
	if got, _ := os.ReadFile(alphaPath); string(got) != "alpha CUSTOM\n" {
		t.Fatalf("modified alpha deleted on disable: %q", got)
	}
	lkAfter, _ := lock.LoadLock(lockPath)
	if _, ok := lkAfter.Managed["ai-specs/recipes/uf-demo/templates/common.md"]; ok {
		t.Fatalf("common lock record should be dropped")
	}
	if _, ok := lkAfter.Managed["ai-specs/recipes/uf-demo/templates/beta.md"]; ok {
		t.Fatalf("beta lock record should be dropped")
	}
}

func TestUserFilesBackfillIdenticalUntracked(t *testing.T) {
	home := t.TempDir()
	project := t.TempDir()
	seedUserFileRecipe(t, home, ufRecipeTOML, map[string]string{
		"templates/common.md": "common v1\n",
		"templates/alpha.md":  "alpha v1\n",
		"templates/beta.md":   "beta v1\n",
	})
	writeUFProjectManifest(t, project, "alpha", true)
	commonPath := filepath.Join(project, "ai-specs/recipes/uf-demo/templates/common.md")
	alphaPath := filepath.Join(project, "ai-specs/recipes/uf-demo/templates/alpha.md")
	spineWrite(t, commonPath, "common v1\n", 0o644)
	spineWrite(t, alphaPath, "alpha LOCAL\n", 0o644)

	var out, errW bytes.Buffer
	if rc := Run([]string{"sync", project}, home, strings.NewReader(""), &out, &errW); rc != 0 {
		t.Fatalf("sync rc=%d stderr=%s", rc, errW.String())
	}
	lk, err := lock.LoadLock(filepath.Join(project, "ai-specs", ".ai-specs.lock"))
	if err != nil {
		t.Fatal(err)
	}
	if rec := lk.Managed["ai-specs/recipes/uf-demo/templates/common.md"]; rec["kind"] != UserFileKind {
		t.Fatalf("identical untracked common should be backfilled, got %#v", rec)
	}
	if _, ok := lk.Managed["ai-specs/recipes/uf-demo/templates/alpha.md"]; ok {
		t.Fatalf("divergent untracked alpha should not gain ownership")
	}
	if got, _ := os.ReadFile(alphaPath); string(got) != "alpha LOCAL\n" {
		t.Fatalf("divergent untracked alpha was overwritten: %q", got)
	}
}

func TestMigrateLegacyOverridesTemplates(t *testing.T) {
	root := t.TempDir()
	lockPath := filepath.Join(root, "ai-specs", ".ai-specs.lock")

	// unmodified (tracked), edited (tracked), and conflicting (both exist with different bytes)
	unmodOld := filepath.Join(root, "ai-specs/recipes/demo/overrides/templates/a.md")
	editOld := filepath.Join(root, "ai-specs/recipes/demo/overrides/templates/b.md")
	conflictOld := filepath.Join(root, "ai-specs/recipes/demo/overrides/templates/c.md")
	conflictNew := filepath.Join(root, "ai-specs/recipes/demo/templates/c.md")

	spineWrite(t, unmodOld, "a-body\n", 0o644)
	spineWrite(t, editOld, "b-custom\n", 0o644)
	spineWrite(t, conflictOld, "c-old\n", 0o644)
	spineWrite(t, conflictNew, "c-new\n", 0o644)

	lk := lock.NewLock()
	lk.Managed["ai-specs/recipes/demo/overrides/templates/a.md"] = map[string]any{
		"sha256": lock.Sha256Bytes([]byte("a-body\n")),
		"recipe": "demo",
		"source": "templates/a.md",
		"kind":   "template",
		"policy": "auto",
	}
	lk.Managed["ai-specs/recipes/demo/overrides/templates/b.md"] = map[string]any{
		"sha256": lock.Sha256Bytes([]byte("b-original\n")),
		"recipe": "demo",
		"source": "templates/b.md",
		"kind":   "template",
		"policy": "auto",
	}
	if err := lock.WriteLock(lockPath, lk); err != nil {
		t.Fatal(err)
	}

	var out, errW bytes.Buffer
	if err := MigrateLegacyRecipeOverridesTemplates(root, lockPath, &out, &errW); err != nil {
		t.Fatalf("MigrateLegacyRecipeOverridesTemplates: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "ai-specs/recipes/demo/templates/a.md")); string(got) != "a-body\n" {
		t.Fatalf("a.md = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "ai-specs/recipes/demo/templates/b.md")); string(got) != "b-custom\n" {
		t.Fatalf("b.md = %q", got)
	}
	// Conflict must NOT overwrite destination or delete legacy file.
	if got, _ := os.ReadFile(conflictNew); string(got) != "c-new\n" {
		t.Fatalf("conflictNew overwritten: %q", got)
	}
	if got, _ := os.ReadFile(conflictOld); string(got) != "c-old\n" {
		t.Fatalf("conflictOld deleted: %q", got)
	}
	if !strings.Contains(errW.String(), "already exists with different content") {
		t.Fatalf("expected conflict warning, stderr=%s", errW.String())
	}
	lkAfter, _ := lock.LoadLock(lockPath)
	if lkAfter.Managed["ai-specs/recipes/demo/templates/a.md"]["kind"] != UserFileKind {
		t.Fatalf("a.md lock kind not updated: %#v", lkAfter.Managed["ai-specs/recipes/demo/templates/a.md"])
	}
	if lkAfter.Managed["ai-specs/recipes/demo/templates/b.md"]["kind"] != UserFileKind {
		t.Fatalf("b.md lock kind not updated: %#v", lkAfter.Managed["ai-specs/recipes/demo/templates/b.md"])
	}
	if _, ok := lkAfter.Managed["ai-specs/recipes/demo/overrides/templates/a.md"]; ok {
		t.Fatalf("old a.md lock key still present")
	}

	// Once conflict is resolved, empty overrides/templates/ and overrides/ are pruned.
	_ = os.Remove(conflictOld)
	out.Reset()
	errW.Reset()
	if err := MigrateLegacyRecipeOverridesTemplates(root, lockPath, &out, &errW); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, "ai-specs/recipes/demo/overrides")); !os.IsNotExist(err) {
		t.Fatalf("empty overrides/ was not pruned: %v", err)
	}
}

func TestRetireVaultMCPScriptBacksUpOnHashError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores chmod 000")
	}
	home := t.TempDir()
	project := t.TempDir()
	spineWrite(t, filepath.Join(project, "ai-specs", "ai-specs.toml"),
		"[project]\nname = \"v\"\nsubrepos = []\n[agents]\nenabled = [\"claude\"]\n", 0o644)
	scriptPath := filepath.Join(project, filepath.FromSlash(vaultMCPScriptPath))
	spineWrite(t, scriptPath, "#!/bin/sh\necho custom\n", 0o755)
	lockPath := filepath.Join(project, "ai-specs", ".ai-specs.lock")
	lk := lock.NewLock()
	lk.Managed[vaultMCPScriptPath] = map[string]any{
		"sha256": "deadbeef",
		"recipe": vaultMCPRecipeID,
		"source": "templates/vault-fs-mcp.sh",
		"kind":   "template",
		"policy": "auto",
	}
	if err := lock.WriteLock(lockPath, lk); err != nil {
		t.Fatal(err)
	}
	// Make file unreadable so Sha256OfFile returns an error AND backup fails safely
	// (keeping the file instead of silently deleting it).
	if err := os.Chmod(scriptPath, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(scriptPath, 0o644) })
	var out bytes.Buffer
	if err := retireVaultMCPScript(project, home, lockPath, &out); err != nil {
		t.Fatalf("retireVaultMCPScript: %v", err)
	}
	if _, err := os.Lstat(scriptPath); err != nil {
		t.Fatalf("script should be kept when Sha256OfFile errors and backup cannot read it: %v", err)
	}
	if !strings.Contains(out.String(), "cannot back it up before removal") {
		t.Fatalf("expected backup failure notice, got %q", out.String())
	}
	_ = projectcache.EnsureCache
}

func TestRefreshRootGitignoreEmbeddedIgnoresAntigravityPlugin(t *testing.T) {
	project := t.TempDir()
	// Seed an outdated managed block without .agents/plugins/ai-specs/.
	stale := "node_modules/\n" +
		gitignoreRootMarkerBegin + "\n" +
		".claude/\n.gemini/\n" +
		gitignoreRootMarkerEnd + "\n" +
		"custom-tail/\n"
	giPath := filepath.Join(project, ".gitignore")
	spineWrite(t, giPath, stale, 0o644)

	var out, errW bytes.Buffer
	if rc := RefreshRootGitignoreEmbedded(project, &out, &errW); rc != 0 {
		t.Fatalf("RefreshRootGitignoreEmbedded rc=%d stderr=%s", rc, errW.String())
	}
	gotBytes, err := os.ReadFile(giPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotBytes)
	if !strings.Contains(got, ".agents/plugins/ai-specs/\n") {
		t.Fatalf("refreshed .gitignore missing .agents/plugins/ai-specs/:\n%s", got)
	}
	if !strings.Contains(got, "node_modules/\n") || !strings.Contains(got, "custom-tail/\n") {
		t.Fatalf("refreshed .gitignore lost user lines:\n%s", got)
	}
}

func TestBackupUserFilePreservesOriginalExtension(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	for _, rel := range []string{
		"ai-specs/recipes/demo/templates/card.md",
		"ai-specs/recipes/demo/templates/config.yml",
		"ai-specs/recipes/demo/templates/meta.json",
	} {
		src := filepath.Join(root, filepath.FromSlash(rel))
		spineWrite(t, src, "content-"+rel+"\n", 0o644)
		backup, err := BackupUserFile(root, home, rel, src)
		if err != nil {
			t.Fatalf("BackupUserFile(%s): %v", rel, err)
		}
		wantExt := filepath.Ext(rel)
		if filepath.Ext(backup) != wantExt {
			t.Fatalf("backup %q has ext %q, want %q", backup, filepath.Ext(backup), wantExt)
		}
		if got, err := os.ReadFile(backup); err != nil || string(got) != "content-"+rel+"\n" {
			t.Fatalf("backup %q content = %q (err=%v)", backup, got, err)
		}
	}
}

func TestMigrateIdenticalKeepsLegacyFileOnLockWriteFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	root := t.TempDir()
	lockPath := filepath.Join(root, "ai-specs", ".ai-specs.lock")
	oldPath := filepath.Join(root, "ai-specs/recipes/demo/overrides/templates/same.md")
	newPath := filepath.Join(root, "ai-specs/recipes/demo/templates/same.md")
	spineWrite(t, oldPath, "identical\n", 0o644)
	spineWrite(t, newPath, "identical\n", 0o644)

	lk := lock.NewLock()
	lk.Managed["ai-specs/recipes/demo/overrides/templates/same.md"] = map[string]any{
		"sha256": lock.Sha256Bytes([]byte("identical\n")),
		"recipe": "demo",
		"source": "templates/same.md",
		"kind":   "template",
		"policy": "auto",
	}
	if err := lock.WriteLock(lockPath, lk); err != nil {
		t.Fatal(err)
	}
	aiDir := filepath.Join(root, "ai-specs")
	if err := os.Chmod(aiDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(aiDir, 0o755) })

	var out, errW bytes.Buffer
	if err := MigrateLegacyRecipeOverridesTemplates(root, lockPath, &out, &errW); err == nil {
		t.Fatalf("expected lock write error, got nil")
	}
	if _, err := os.Lstat(oldPath); err != nil {
		t.Fatalf("legacy file was removed despite lock write failure: %v", err)
	}
}

func TestListUserFilesToleratesMissingCatalogRecipeAndMissingRequiredConfig(t *testing.T) {
	home := t.TempDir()
	project := t.TempDir()
	seedUserFileRecipe(t, home, `
[recipe]
id = "uf-demo"
name = "UF Demo"
description = "demo"
version = "1.0.0"

[config.provider]
required = false
type = "string"
default = "alpha"
enum = ["alpha", "beta"]

[config.required_token]
required = false
required_when = { provider = "alpha" }
type = "string"

[[provides.user_files]]
source = "templates/a.md"
target = "ai-specs/recipes/uf-demo/templates/a.md"
when_config = { provider = "alpha" }
`, map[string]string{"templates/a.md": "hello\n"})

	// Enable uf-demo WITHOUT required_token AND enable a recipe missing from catalog.
	manifest := "[project]\nname = \"tolerate\"\nsubrepos = []\n\n" +
		"[agents]\nenabled = [\"claude\"]\n\n" +
		"[recipes.missing-recipe]\nenabled = true\n\n" +
		"[recipes.uf-demo]\nenabled = true\n" +
		"[recipes.uf-demo.config]\nprovider = \"alpha\"\n"
	spineWrite(t, filepath.Join(project, "ai-specs", "ai-specs.toml"), manifest, 0o644)

	files, err := ListUserFiles(project, home, "")
	if err != nil {
		t.Fatalf("ListUserFiles returned error: %v", err)
	}
	if len(files) != 1 || files[0].RecipeID != "uf-demo" || !files[0].Active || files[0].State != UserFileMissing {
		t.Fatalf("unexpected files: %+v", files)
	}
}

func TestListUserFilesUntrackedSharedTargetOnlyMarksActiveEntry(t *testing.T) {
	home := t.TempDir()
	project := t.TempDir()
	seedUserFileRecipe(t, home, `
[recipe]
id = "uf-demo"
name = "UF Demo"
description = "demo"
version = "1.0.0"

[config.provider]
required = false
type = "string"
default = "github"
enum = ["github", "bitbucket"]

[[provides.user_files]]
source = "templates/github-pr.md"
target = "ai-specs/recipes/uf-demo/pr-template.md"
when_config = { provider = "github" }

[[provides.user_files]]
source = "templates/bitbucket-pr.md"
target = "ai-specs/recipes/uf-demo/pr-template.md"
when_config = { provider = "bitbucket" }
`, map[string]string{
		"templates/github-pr.md":    "# GitHub PR\n",
		"templates/bitbucket-pr.md": "# Bitbucket PR\n",
	})

	manifest := "[project]\nname = \"shared\"\nsubrepos = []\n\n" +
		"[agents]\nenabled = [\"claude\"]\n\n" +
		"[recipes.uf-demo]\nenabled = true\n" +
		"[recipes.uf-demo.config]\nprovider = \"github\"\n"
	spineWrite(t, filepath.Join(project, "ai-specs", "ai-specs.toml"), manifest, 0o644)
	// Place an untracked pr-template.md on disk with no lock record.
	spineWrite(t, filepath.Join(project, "ai-specs", "recipes", "uf-demo", "pr-template.md"), "# User custom\n", 0o644)

	files, err := ListUserFiles(project, home, "uf-demo")
	if err != nil {
		t.Fatalf("ListUserFiles returned error: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("got %d entries, want 2: %+v", len(files), files)
	}
	bySource := map[string]UserFileInfo{}
	for _, f := range files {
		bySource[f.Source] = f
	}
	gh := bySource["templates/github-pr.md"]
	bb := bySource["templates/bitbucket-pr.md"]
	if !gh.Active || gh.State != UserFileUntracked {
		t.Fatalf("github entry = %+v, want active=true state=%q", gh, UserFileUntracked)
	}
	if bb.Active || bb.State != UserFileMissing {
		t.Fatalf("bitbucket entry = %+v, want active=false state=%q", bb, UserFileMissing)
	}
}
