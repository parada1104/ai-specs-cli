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

const b1CommandsManifest = `[project]
name = 'b1-commands'
[brief]
render = false
[agents]
enabled = ['claude', 'cursor', 'opencode', 'omp']
`

func runB1Sync(t *testing.T, home, project string) (int, string, string) {
	t.Helper()
	var out, errW bytes.Buffer
	rc := Run([]string{"sync", project}, home, strings.NewReader(""), &out, &errW)
	return rc, out.String(), errW.String()
}

func TestB1CommandsSymlinksAndOpencodeCopy(t *testing.T) {
	home, _ := spineEnv(t)
	project := spinePlan(t, spineProject(t, b1CommandsManifest)).Root
	if rc, out, errW := runB1Sync(t, home, project); rc != 0 {
		t.Fatalf("sync rc=%d\nstdout:\n%s\nstderr:\n%s", rc, out, errW)
	}
	wantTarget := projectcache.ResolvePath(projectcache.MergedCommandsDir(project, home))
	lk, err := lock.LoadLock(filepath.Join(project, bundledLockRel))
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{".claude/commands", ".cursor/commands", ".omp/commands"} {
		full := filepath.Join(project, filepath.FromSlash(rel))
		info, lerr := os.Lstat(full)
		if lerr != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("%s must be a symlink (err=%v, info=%v)", rel, lerr, info)
		}
		got, rerr := os.Readlink(full)
		if rerr != nil || got != wantTarget {
			t.Fatalf("%s symlink = %q (err=%v), want %q", rel, got, rerr, wantTarget)
		}
		if lk.Links[rel] != lock.LinkMarker {
			t.Fatalf("lock missing [links] entry for %s: %v", rel, lk.Links)
		}
	}
	ocPath := filepath.Join(project, ".opencode", "commands")
	info, err := os.Lstat(ocPath)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf(".opencode/commands must be a real synced directory copy (err=%v, info=%v)", err, info)
	}
	if _, recorded := lk.Links[".opencode/commands"]; recorded {
		t.Fatalf(".opencode/commands must not be recorded in [links]")
	}
}

func TestB1MigratesLegacyRetiredCommandsWithoutLock(t *testing.T) {
	home, _ := spineEnv(t)
	project := spinePlan(t, spineProject(t, b1CommandsManifest)).Root
	for _, dir := range []string{".claude/commands", ".cursor/commands", ".omp/commands", ".opencode/commands"} {
		for _, retired := range []string{"tdd.md", "mr-create.md", "trello-workflow.md"} {
			spineWrite(t, filepath.Join(project, filepath.FromSlash(dir), retired), "# legacy "+retired+"\n", 0o644)
		}
	}
	if rc, out, errW := runB1Sync(t, home, project); rc != 0 {
		t.Fatalf("sync rc=%d\nstdout:\n%s\nstderr:\n%s", rc, out, errW)
	}
	wantTarget := projectcache.ResolvePath(projectcache.MergedCommandsDir(project, home))
	for _, rel := range []string{".claude/commands", ".cursor/commands", ".omp/commands"} {
		full := filepath.Join(project, filepath.FromSlash(rel))
		info, lerr := os.Lstat(full)
		if lerr != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("%s was not migrated to symlink (err=%v)", rel, lerr)
		}
		if got, _ := os.Readlink(full); got != wantTarget {
			t.Fatalf("%s symlink = %q, want %q", rel, got, wantTarget)
		}
	}
	for _, retired := range []string{"tdd.md", "mr-create.md", "trello-workflow.md"} {
		if _, err := os.Lstat(filepath.Join(project, ".opencode/commands", retired)); !os.IsNotExist(err) {
			t.Fatalf("retired command %s survived in .opencode/commands", retired)
		}
	}
}

func TestB1RefusesLegacyCommandsDirWithUnrecognizedUserFile(t *testing.T) {
	home, _ := spineEnv(t)
	project := spinePlan(t, spineProject(t, b1CommandsManifest)).Root
	customPath := filepath.Join(project, ".claude/commands/custom-user.md")
	retiredPath := filepath.Join(project, ".claude/commands/tdd.md")
	spineWrite(t, customPath, "# my custom command\n", 0o644)
	spineWrite(t, retiredPath, "# legacy tdd\n", 0o644)

	rc, _, errW := runB1Sync(t, home, project)
	if rc == 0 {
		t.Fatalf("expected refusal when unrecognized user file is present")
	}
	if !strings.Contains(errW, "custom-user.md") || !strings.Contains(errW, "ai-specs/commands/") {
		t.Fatalf("stderr missing actionable guidance naming custom-user.md:\n%s", errW)
	}
	// Both the unrecognized file and sibling must be untouched.
	if got, err := os.ReadFile(customPath); err != nil || string(got) != "# my custom command\n" {
		t.Fatalf("custom-user.md changed: %q (err=%v)", got, err)
	}
	if got, err := os.ReadFile(retiredPath); err != nil || string(got) != "# legacy tdd\n" {
		t.Fatalf("sibling tdd.md was removed during refused run: %q (err=%v)", got, err)
	}
	info, err := os.Lstat(filepath.Join(project, ".claude/commands"))
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf(".claude/commands must remain a real directory after refusal")
	}
}

func TestB1DisablingAgentRemovesCommandSymlinkAndOpencodeCopy(t *testing.T) {
	home, _ := spineEnv(t)
	project := spinePlan(t, spineProject(t, b1CommandsManifest)).Root
	if rc, _, errW := runB1Sync(t, home, project); rc != 0 {
		t.Fatalf("seed sync rc=%d: %s", rc, errW)
	}
	// Disable claude (symlink) and opencode (copy); keep cursor and omp.
	spineWrite(t, materializeManifestPath(project), "[project]\nname = 'b1-commands'\n[brief]\nrender = false\n[agents]\nenabled = ['cursor', 'omp']\n", 0o644)
	if rc, out, errW := runB1Sync(t, home, project); rc != 0 {
		t.Fatalf("retire sync rc=%d\nstdout:\n%s\nstderr:\n%s", rc, out, errW)
	}
	if _, err := os.Lstat(filepath.Join(project, ".claude/commands")); !os.IsNotExist(err) {
		t.Fatalf(".claude/commands symlink was not removed")
	}
	if _, err := os.Lstat(filepath.Join(project, ".opencode/commands")); !os.IsNotExist(err) {
		t.Fatalf("empty .opencode/commands directory was not removed")
	}
	for _, kept := range []string{".cursor/commands", ".omp/commands"} {
		info, err := os.Lstat(filepath.Join(project, filepath.FromSlash(kept)))
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("%s symlink must remain intact (err=%v)", kept, err)
		}
	}
}

func TestB1CleansRetiredRecipeArtifactsPreservingOverrides(t *testing.T) {
	home, _ := spineEnv(t)
	project := spinePlan(t, spineProject(t, b1CommandsManifest)).Root

	// Seed pre-lock legacy retired artifacts (no lock records).
	wtGate := filepath.Join(project, "ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh")
	trGate := filepath.Join(project, "ai-specs/recipes/trello-mcp-workflow/hooks/tracker-card-gate.sh")
	wtClean := filepath.Join(project, "ai-specs/recipes/worktree-flow/overrides/bin/worktree-cleanup.sh")
	vaultMCP := filepath.Join(project, "ai-specs/recipes/vault-canonical-store/bin/vault-fs-mcp.sh")
	sessionREADME := filepath.Join(project, "ai-specs/recipes/session-context/README.md")
	gitPRREADME := filepath.Join(project, "ai-specs/recipes/git-pr-flow/README.md")
	emptyRetired := filepath.Join(project, "ai-specs/recipes/gitlab-mr-flow")
	emptyBB := filepath.Join(project, "ai-specs/recipes/bitbucket-pr-flow")
	overrideTpl := filepath.Join(project, "ai-specs/recipes/tracker-flow/overrides/templates/card-feature.md")
	const customTpl = "# my custom card template\n"

	// Catalog-identical README under active recipe -> removed; custom README -> preserved.
	catBody, err := os.ReadFile(filepath.Join(home, "catalog/recipes/worktree-flow/README.md"))
	if err != nil {
		t.Fatal(err)
	}
	activeCatalogREADME := filepath.Join(project, "ai-specs/recipes/worktree-flow/README.md")
	activeCustomREADME := filepath.Join(project, "ai-specs/recipes/vcs-flow/README.md")

	spineWrite(t, wtGate, "#!/bin/sh\necho old gate\n", 0o755)
	spineWrite(t, trGate, "#!/bin/sh\necho old tracker gate\n", 0o755)
	spineWrite(t, wtClean, "#!/bin/sh\necho old cleanup\n", 0o755)
	spineWrite(t, vaultMCP, "#!/bin/sh\necho old vault\n", 0o755)
	spineWrite(t, sessionREADME, "# old session context\n", 0o644)
	spineWrite(t, gitPRREADME, "# old git pr flow\n", 0o644)
	spineWrite(t, activeCatalogREADME, string(catBody), 0o644)
	spineWrite(t, activeCustomREADME, "# user custom notes\n", 0o644)
	spineWrite(t, overrideTpl, customTpl, 0o644)
	if err := os.MkdirAll(emptyRetired, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(emptyBB, 0o755); err != nil {
		t.Fatal(err)
	}

	if rc, out, errW := runB1Sync(t, home, project); rc != 0 {
		t.Fatalf("sync rc=%d\nstdout:\n%s\nstderr:\n%s", rc, out, errW)
	}

	for _, gone := range []string{
		wtGate, trGate, wtClean, vaultMCP, sessionREADME, gitPRREADME, activeCatalogREADME,
		filepath.Join(project, "ai-specs/recipes/worktree-flow"),
		filepath.Join(project, "ai-specs/recipes/trello-mcp-workflow"),
		filepath.Join(project, "ai-specs/recipes/vault-canonical-store"),
		filepath.Join(project, "ai-specs/recipes/session-context"),
		filepath.Join(project, "ai-specs/recipes/git-pr-flow"),
		emptyRetired,
		emptyBB,
	} {
		if _, err := os.Lstat(gone); !os.IsNotExist(err) {
			t.Errorf("retired artifact/dir survived: %s (err=%v)", gone, err)
		}
	}
	migratedTpl := filepath.Join(project, "ai-specs/recipes/tracker-flow/templates/card-feature.md")
	if got, err := os.ReadFile(migratedTpl); err != nil || string(got) != customTpl {
		t.Fatalf("templates/card-feature.md was not migrated verbatim: %q (err=%v)", got, err)
	}
	if _, err := os.Lstat(filepath.Join(project, "ai-specs/recipes/tracker-flow/overrides")); !os.IsNotExist(err) {
		t.Fatalf("empty overrides/ directory survived migration (err=%v)", err)
	}
	if got, err := os.ReadFile(activeCustomREADME); err != nil || string(got) != "# user custom notes\n" {
		t.Fatalf("user-authored active README was deleted: %q (err=%v)", got, err)
	}
	// Verify retired launchers were backed up to cache before removal.
	assertLauncherBackup(t, project, home, "ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh", "#!/bin/sh\necho old gate\n", true)
	assertLauncherBackup(t, project, home, "ai-specs/recipes/trello-mcp-workflow/hooks/tracker-card-gate.sh", "#!/bin/sh\necho old tracker gate\n", true)
}

func TestB1RemovesRecipesDirWhenCompletelyEmpty(t *testing.T) {
	home, _ := spineEnv(t)
	project := spinePlan(t, spineProject(t, b1CommandsManifest)).Root
	spineWrite(t, filepath.Join(project, "ai-specs/recipes/session-context/README.md"), "# old\n", 0o644)
	if rc, _, errW := runB1Sync(t, home, project); rc != 0 {
		t.Fatalf("sync rc=%d: %s", rc, errW)
	}
	if _, err := os.Lstat(filepath.Join(project, "ai-specs/recipes")); !os.IsNotExist(err) {
		t.Fatalf("empty ai-specs/recipes/ was not removed (err=%v)", err)
	}
}

func TestB1R1OpencodePreservesUnrecognizedRegularFile(t *testing.T) {
	home, _ := spineEnv(t)
	project := spinePlan(t, spineProject(t, "[project]\nname = 'b1-oc'\n[brief]\nrender = false\n[agents]\nenabled = ['opencode']\n")).Root
	userExtra := filepath.Join(project, ".opencode/commands/user-extra.md")
	spineWrite(t, userExtra, "# my opencode command\n", 0o644)
	rc, _, errW := runB1Sync(t, home, project)
	if rc != 0 {
		t.Fatalf("sync rc=%d, stderr=%s", rc, errW)
	}
	if got, err := os.ReadFile(userExtra); err != nil || string(got) != "# my opencode command\n" {
		t.Fatalf("user-extra.md changed or removed: %q (err=%v)", got, err)
	}
	want := "! preserved non-managed file .opencode/commands/user-extra.md (move it to ai-specs/commands/ to manage it)"
	if !strings.Contains(errW, want) {
		t.Fatalf("stderr missing %q:\n%s", want, errW)
	}
}

func TestB1R1BacksUpDivergentUnrecordedLegacyCommand(t *testing.T) {
	home, _ := spineEnv(t)
	project := spinePlan(t, spineProject(t, "[project]\nname = 'b1-backup'\n[brief]\nrender = false\n[agents]\nenabled = ['claude']\n[recipes.worktree-flow]\nenabled = true\n")).Root
	const editedBody = "# locally edited worktree-new command\n"
	edited := filepath.Join(project, ".claude/commands/worktree-new.md")
	spineWrite(t, edited, editedBody, 0o644)

	// Untouched canonical bundled command must be removed cleanly without backup.
	canonPath := filepath.Join(home, "bundled-commands", "rules-audit.md")
	canonBody, err := os.ReadFile(canonPath)
	if err != nil {
		t.Fatal(err)
	}
	unmodified := filepath.Join(project, ".claude/commands/rules-audit.md")
	spineWrite(t, unmodified, string(canonBody), 0o644)

	rc, out, errW := runB1Sync(t, home, project)
	if rc != 0 {
		t.Fatalf("sync rc=%d\nstdout:\n%s\nstderr:\n%s", rc, out, errW)
	}
	if info, lerr := os.Lstat(filepath.Join(project, ".claude/commands")); lerr != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf(".claude/commands must be migrated to a symlink (err=%v)", lerr)
	}
	if !strings.Contains(errW, "removed user-modified legacy command .claude/commands/worktree-new.md") ||
		!strings.Contains(errW, "your copy is saved at ") {
		t.Fatalf("stderr missing backup notice for worktree-new.md:\n%s", errW)
	}
	if strings.Contains(errW, "rules-audit.md") {
		t.Fatalf("canonical rules-audit.md must not emit backup notice:\n%s", errW)
	}
	assertBackupWithExt(t, project, home, ".claude/commands/worktree-new.md", editedBody, ".md", true)
	assertBackupWithExt(t, project, home, ".claude/commands/rules-audit.md", string(canonBody), ".md", false)
}

func TestB1R1SuppressesStaleWarningOnlyForMigratedAgents(t *testing.T) {
	home, _ := spineEnv(t)
	// claude is enabled (migrated in this sync), cursor is disabled (not migrated).
	project := spinePlan(t, spineProject(t, "[project]\nname = 'b1-warn'\n[brief]\nrender = false\n[agents]\nenabled = ['claude']\n")).Root
	spineWrite(t, filepath.Join(project, ".claude/commands/tdd.md"), "# legacy tdd\n", 0o644)
	spineWrite(t, filepath.Join(project, ".cursor/commands/tdd.md"), "# legacy tdd\n", 0o644)

	rc, out, errW := runB1Sync(t, home, project)
	if rc != 0 {
		t.Fatalf("sync rc=%d\nstdout:\n%s\nstderr:\n%s", rc, out, errW)
	}
	if strings.Contains(errW, "warning: .claude/commands/tdd.md looks like a stale ai-specs command") {
		t.Fatalf("contradictory stale warning emitted for migrated .claude/commands:\n%s", errW)
	}
	if !strings.Contains(errW, "warning: .cursor/commands/tdd.md looks like a stale ai-specs command") {
		t.Fatalf("expected stale warning for disabled .cursor/commands:\n%s", errW)
	}
}

func TestB5OpencodeLiveCommandOverwriteBacksUpDivergentCopy(t *testing.T) {
	home, _ := spineEnv(t)
	project := spinePlan(t, spineProject(t, "[project]\nname = 'b5-opencode-backup'\n[brief]\nrender = false\n[agents]\nenabled = ['opencode']\n[recipes.worktree-flow]\nenabled = true\n")).Root
	const editedBody = "# locally edited live opencode worktree-new command\n"
	edited := filepath.Join(project, ".opencode/commands/worktree-new.md")
	spineWrite(t, edited, editedBody, 0o644)

	rc, out, errW := runB1Sync(t, home, project)
	if rc != 0 {
		t.Fatalf("sync rc=%d\nstdout:\n%s\nstderr:\n%s", rc, out, errW)
	}
	if !strings.Contains(errW, "backed up user-modified legacy command .opencode/commands/worktree-new.md before sync") ||
		!strings.Contains(errW, "your copy is saved at ") {
		t.Fatalf("stderr missing backup notice for live .opencode/commands/worktree-new.md:\n%s", errW)
	}
	assertBackupWithExt(t, project, home, ".opencode/commands/worktree-new.md", editedBody, ".md", true)
	afterBytes, err := os.ReadFile(edited)
	if err != nil {
		t.Fatal(err)
	}
	if string(afterBytes) == editedBody {
		t.Fatalf("expected live command copy to be synced after backup")
	}
}

func TestB1R1BacksUpVaultMCPScriptAndRetiredGateLaunchers(t *testing.T) {
	home, _ := spineEnv(t)
	project := spinePlan(t, spineProject(t, "[project]\nname = 'b1-vault-gates'\n[brief]\nrender = false\n[agents]\nenabled = ['claude']\n")).Root
	const vaultBody = "#!/usr/bin/env bash\necho custom vault\n"
	const trackerBody = "#!/bin/sh\necho custom tracker gate\n"
	const planBody = "#!/bin/sh\necho custom plan-build gate\n"

	vaultPath := filepath.Join(project, vaultMCPScriptPath)
	trackerPath := filepath.Join(project, "ai-specs/recipes/tracker-flow/hooks/tracker-card-gate.sh")
	planPath := filepath.Join(project, "ai-specs/recipes/plan-build-flow/hooks/plan-build-gate.sh")
	spineWrite(t, vaultPath, vaultBody, 0o755)
	spineWrite(t, trackerPath, trackerBody, 0o755)
	spineWrite(t, planPath, planBody, 0o755)

	rc, out, errW := runB1Sync(t, home, project)
	if rc != 0 {
		t.Fatalf("sync rc=%d\nstdout:\n%s\nstderr:\n%s", rc, out, errW)
	}
	for _, p := range []string{vaultPath, trackerPath, planPath} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("retired script survived: %s (err=%v)", p, err)
		}
	}
	if !strings.Contains(errW, "your copy is saved at ") {
		t.Fatalf("stderr missing backup path notice:\n%s", errW)
	}
	assertLauncherBackup(t, project, home, vaultMCPScriptPath, vaultBody, true)
	assertLauncherBackup(t, project, home, "ai-specs/recipes/tracker-flow/hooks/tracker-card-gate.sh", trackerBody, true)
	assertLauncherBackup(t, project, home, "ai-specs/recipes/plan-build-flow/hooks/plan-build-gate.sh", planBody, true)
}
