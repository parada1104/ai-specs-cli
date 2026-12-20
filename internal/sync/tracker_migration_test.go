package sync

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/lock"
)

// TestSyncRefusesCombinedVCSAndConflictingTrackerMigrationWithoutTouchingManifest:
// when a manifest declares [recipes.git-pr-flow] alongside both
// [recipes.trello-mcp-workflow] and [recipes.tracker-flow], sync fails and
// ai-specs.toml remains byte-for-byte intact.
func TestSyncRefusesCombinedVCSAndConflictingTrackerMigrationWithoutTouchingManifest(t *testing.T) {
	home, project := agentLeftoverFixture(t, "['claude']")
	manifestPath := materializeManifestPath(project)
	before, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	combined := string(before) +
		"\n[recipes.git-pr-flow]\nenabled = true\n" +
		"\n[recipes.trello-mcp-workflow]\nenabled = true\n" +
		"\n[recipes.tracker-flow]\nenabled = true\n"
	spineWrite(t, manifestPath, combined, 0o644)

	var out, stderr bytes.Buffer
	if rc := Run([]string{"sync", project}, home, strings.NewReader(""), &out, &stderr); rc != 1 {
		t.Fatalf("sync rc=%d, want 1 (stdout=%s stderr=%s)", rc, out.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "declares both [recipes.trello-mcp-workflow] and [recipes.tracker-flow]") {
		t.Fatalf("stderr = %q, want conflicting tracker IDs error", stderr.String())
	}
	got, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != combined {
		t.Fatalf("ai-specs.toml was modified despite migration refusal:\n%s\nwant:\n%s", got, combined)
	}
}

// TestSyncRollsBackOverridesOnLockWriteFailureAndRecoversOnRetry verifies that
// when writing .ai-specs.lock fails during overrides migration, sync rolls back
// the rename so a subsequent sync (after the lock becomes writable) recovers
// the moved path, hash, and original policy in .ai-specs.lock.
func TestSyncRollsBackOverridesOnLockWriteFailureAndRecoversOnRetry(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	home, project := agentLeftoverFixture(t, "['claude']")
	if stderr := runSyncCase(t, home, project); stderr != "" {
		t.Fatalf("seed sync stderr = %q", stderr)
	}

	const tplBody = "# custom bug template\n"
	const tplHash = "deadbeefcafebabe"
	const tplPolicy = "confirm"
	oldTpl := filepath.Join(project, "ai-specs", "recipes", "trello-mcp-workflow", "overrides", "templates", "card-bug.md")
	spineWrite(t, oldTpl, tplBody, 0o644)

	lockPath := filepath.Join(project, "ai-specs", ".ai-specs.lock")
	lk, err := lock.LoadLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	oldKey := "ai-specs/recipes/trello-mcp-workflow/overrides/templates/card-bug.md"
	lk.Managed[oldKey] = map[string]any{
		"sha256": tplHash,
		"recipe": "trello-mcp-workflow",
		"source": "templates/card-bug.md",
		"kind":   "template",
		"policy": tplPolicy,
	}
	if err := lock.WriteLock(lockPath, lk); err != nil {
		t.Fatal(err)
	}

	aiDir := filepath.Join(project, "ai-specs")
	if err := os.Chmod(aiDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(aiDir, 0o755) })

	var out, stderr bytes.Buffer
	if rc := Run([]string{"sync", project}, home, strings.NewReader(""), &out, &stderr); rc != 1 {
		t.Fatalf("first sync rc=%d, want 1 (stdout=%s stderr=%s)", rc, out.String(), stderr.String())
	}
	if _, err := os.Stat(oldTpl); err != nil {
		t.Fatalf("old overrides template missing after rollback: %v", err)
	}

	if err := os.Chmod(aiDir, 0o755); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	stderr.Reset()
	if rc := Run([]string{"sync", project}, home, strings.NewReader(""), &out, &stderr); rc != 0 {
		t.Fatalf("retry sync rc=%d, want 0 (stdout=%s stderr=%s)", rc, out.String(), stderr.String())
	}

	newTpl := filepath.Join(project, "ai-specs", "recipes", "tracker-flow", "templates", "card-bug.md")
	if got, err := os.ReadFile(newTpl); err != nil || string(got) != tplBody {
		t.Fatalf("moved template = %q, %v; want %q", got, err, tplBody)
	}
	lkAfter, err := lock.LoadLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	newKey := "ai-specs/recipes/tracker-flow/templates/card-bug.md"
	rec, ok := lkAfter.Managed[newKey]
	if !ok {
		t.Fatalf("lock lacks %q after retry: %v", newKey, lkAfter.Managed)
	}
	if _, stillOld := lkAfter.Managed[oldKey]; stillOld {
		t.Fatalf("lock still contains old key %q", oldKey)
	}
	if rec["sha256"] != tplHash || rec["policy"] != tplPolicy || rec["recipe"] != "tracker-flow" || rec["kind"] != UserFileKind {
		t.Fatalf("rekeyed record = %#v, want sha256=%q policy=%q recipe=%q kind=%q", rec, tplHash, tplPolicy, "tracker-flow", UserFileKind)
	}
}
