// Blackbox pins for the S6 migration of the three retired VCS recipes
// (git-pr-flow, gitlab-mr-flow, bitbucket-pr-flow) to vcs-flow. `sync` is the
// public entry that rewrites the manifest before any recipe is materialized;
// every assertion reads the observable outcome: exit code, the notice line,
// the resulting ai-specs.toml bytes and the untouched bytes on refusal.
package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const vfmManifestRel = "ai-specs/ai-specs.toml"

// vfmManifestHead is the unrelated content every migration fixture carries:
// comments, another recipe and a trailing comment on the old header.
const vfmManifestHead = "# project comment\n" +
	"[project]\nname = 'fixture'\n\n[agents]\nenabled = ['claude']\n\n" +
	"# recipe comment\n"

// vfmNotice is the one line sync prints for a completed migration.
func vfmNotice(oldID, provider string) string {
	return `  ✓ migrated [recipes.` + oldID + `] to [recipes.vcs-flow] (provider = "` + provider + `") in ` + vfmManifestRel
}

func vfmEnv(t *testing.T, manifest string) (*rcpProsePortEnv, []byte) {
	t.Helper()
	e := rcpProsePortNew(t)
	WriteFile(t, e.manifestPath(), manifest)
	return e, []byte(manifest)
}

func vfmBytes(t *testing.T, e *rcpProsePortEnv) []byte {
	t.Helper()
	data, err := os.ReadFile(e.manifestPath())
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	return data
}

func vfmSHA(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func vfmHasLine(out, want string) bool {
	for _, line := range strings.Split(out, "\n") {
		if line == want {
			return true
		}
	}
	return false
}

func TestVcsFlowMigrationRewritesEachOldRecipeToItsProvider(t *testing.T) {
	cases := []struct {
		oldID, provider, body, want string
	}{
		{
			oldID:    "git-pr-flow",
			provider: "github",
			body: "[recipes.git-pr-flow]  # trailing comment\nenabled = true\n" +
				"[recipes.git-pr-flow.config]\nbase_branch = 'development'\nexpected_owner = 'parada1104'\nauto_switch_account = true\n",
			want: "[recipes.vcs-flow]  # trailing comment\nenabled = true\n" +
				"[recipes.vcs-flow.config]\nprovider = \"github\"\nbase_branch = 'development'\nexpected_owner = 'parada1104'\nauto_switch_account = true\n",
		},
		{
			oldID:    "gitlab-mr-flow",
			provider: "gitlab",
			body: "[recipes.gitlab-mr-flow]\nenabled = true\n" +
				"[recipes.gitlab-mr-flow.config]\nbase_branch = 'main'\nexpected_owner = ''\nauto_switch_account = false\n",
			want: "[recipes.vcs-flow]\nenabled = true\n" +
				"[recipes.vcs-flow.config]\nprovider = \"gitlab\"\nbase_branch = 'main'\nexpected_owner = ''\nauto_switch_account = false\n",
		},
		{
			oldID:    "bitbucket-pr-flow",
			provider: "bitbucket",
			body:     "[recipes.bitbucket-pr-flow]\nenabled = true\n",
			want:     "[recipes.vcs-flow]\nenabled = true\n\n[recipes.vcs-flow.config]\nprovider = \"bitbucket\"\nbase_branch = \"development\"\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.oldID, func(t *testing.T) {
			e, _ := vfmEnv(t, vfmManifestHead+tc.body)
			r := e.sync()
			if r.Code != 0 {
				t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
			}
			if !vfmHasLine(r.Stdout, vfmNotice(tc.oldID, tc.provider)) {
				t.Errorf("stdout missing the migration notice %q:\n%s", vfmNotice(tc.oldID, tc.provider), r.Stdout)
			}
			want := vfmManifestHead + tc.want
			if got := string(vfmBytes(t, e)); got != want {
				t.Errorf("ai-specs.toml after migration:\n%s\nwant:\n%s", got, want)
			}
			if strings.Contains(string(vfmBytes(t, e)), tc.oldID) {
				t.Errorf("manifest still names %s", tc.oldID)
			}
		})
	}
}

func TestVcsFlowMigrationIsIdempotent(t *testing.T) {
	e, _ := vfmEnv(t, vfmManifestHead+"[recipes.git-pr-flow]\nenabled = true\n[recipes.git-pr-flow.config]\nbase_branch = 'development'\n")
	e.mustSync()
	migrated := vfmBytes(t, e)

	r := e.sync()
	if r.Code != 0 {
		t.Fatalf("second sync exit %d:\n%s", r.Code, r.Output())
	}
	if strings.Contains(r.Stdout, "migrated [recipes.") {
		t.Errorf("second sync repeated the migration notice:\n%s", r.Stdout)
	}
	if got := vfmBytes(t, e); string(got) != string(migrated) {
		t.Errorf("second sync changed the manifest:\n%s", got)
	}
}

func TestVcsFlowMigrationFailsClosedWhenVcsFlowAlreadyDeclared(t *testing.T) {
	manifest := vfmManifestHead + "[recipes.git-pr-flow]\nenabled = true\n[recipes.vcs-flow]\nenabled = true\n[recipes.vcs-flow.config]\nprovider = \"github\"\n"
	e, before := vfmEnv(t, manifest)

	r := e.sync()
	if r.Code != 1 {
		t.Fatalf("sync exit %d, want 1:\n%s", r.Code, r.Output())
	}
	want := "ERROR: cannot migrate ai-specs/ai-specs.toml: declares both [recipes.git-pr-flow] and [recipes.vcs-flow]; " +
		"keep one and remove the other by hand. ai-specs.toml was not modified."
	if !vfmHasLine(r.Stderr, want) {
		t.Errorf("stderr missing %q:\n%s", want, r.Stderr)
	}
	if got := vfmBytes(t, e); string(got) != string(before) {
		t.Errorf("refused migration changed the manifest:\n%s", got)
	}
}

func TestVcsFlowMigrationFailsClosedWhenTwoOldIdsDeclared(t *testing.T) {
	manifest := vfmManifestHead + "[recipes.git-pr-flow]\nenabled = true\n[recipes.gitlab-mr-flow]\nenabled = true\n"
	e, before := vfmEnv(t, manifest)

	r := e.sync()
	if r.Code != 1 {
		t.Fatalf("sync exit %d, want 1:\n%s", r.Code, r.Output())
	}
	want := "ERROR: cannot migrate ai-specs/ai-specs.toml: declares both [recipes.git-pr-flow] and [recipes.gitlab-mr-flow]; " +
		"keep one provider recipe and remove the other by hand. ai-specs.toml was not modified."
	if !vfmHasLine(r.Stderr, want) {
		t.Errorf("stderr missing %q:\n%s", want, r.Stderr)
	}
	if got := vfmBytes(t, e); string(got) != string(before) {
		t.Errorf("refused migration changed the manifest:\n%s", got)
	}
}

// TestVcsFlowMigrationPrunesStaleOldRecipeAssets: a lock record of a retired
// recipe's file is leftover once the manifest no longer enables that recipe, so
// the existing prune removes it during the same sync that migrates the manifest.
func TestVcsFlowMigrationPrunesStaleOldRecipeAssets(t *testing.T) {
	e, _ := vfmEnv(t, vfmManifestHead+"[recipes.gitlab-mr-flow]\nenabled = true\n[recipes.gitlab-mr-flow.config]\nbase_branch = 'main'\n")
	stale := filepath.Join(e.root, ".claude", "commands", "mr-create.md")
	WriteFile(t, stale, "# old gitlab mr command\n")
	lockPath := filepath.Join(e.root, "ai-specs", ".ai-specs.lock")
	WriteFile(t, lockPath, "[managed.\".claude/commands/mr-create.md\"]\n"+
		"sha256 = \""+vfmSHA("# old gitlab mr command\n")+"\"\n"+
		"recipe = \"gitlab-mr-flow\"\nkind = \"recipe-command\"\n")

	r := e.sync()
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	if _, err := os.Lstat(stale); !os.IsNotExist(err) {
		t.Errorf("stale gitlab-mr-flow command survived the migration (err=%v)", err)
	}
	if strings.Contains(ReadFile(t, lockPath), "gitlab-mr-flow") {
		t.Errorf("lock still records the retired gitlab-mr-flow recipe:\n%s", ReadFile(t, lockPath))
	}
}

// TestVcsFlowMigrationRewritesBindingsNamingTheOldID: an explicit vcs-pr-flow
// binding names the retired id, so the rewrite keeps it resolving to vcs-flow.
func TestVcsFlowMigrationRewritesBindingsNamingTheOldID(t *testing.T) {
	body := "[recipes.gitlab-mr-flow]\nenabled = true\n[recipes.gitlab-mr-flow.config]\nbase_branch = 'main'\n" +
		"[[bindings]]\ncapability = 'vcs-pr-flow'\nrecipe = 'gitlab-mr-flow'\n"
	e, _ := vfmEnv(t, vfmManifestHead+body)

	r := e.sync()
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	want := vfmManifestHead + "[recipes.vcs-flow]\nenabled = true\n[recipes.vcs-flow.config]\nprovider = \"gitlab\"\nbase_branch = 'main'\n" +
		"[[bindings]]\ncapability = 'vcs-pr-flow'\nrecipe = 'vcs-flow'\n"
	if got := string(vfmBytes(t, e)); got != want {
		t.Errorf("ai-specs.toml after migration:\n%s\nwant:\n%s", got, want)
	}
}

// TestVcsFlowMigrationFailsClosedWhenRetiredSectionSetsProvider: a provider key
// already in the retired section conflicts with the id's provider, so the
// migration refuses and the manifest keeps its bytes.
func TestVcsFlowMigrationFailsClosedWhenRetiredSectionSetsProvider(t *testing.T) {
	manifest := vfmManifestHead + "[recipes.gitlab-mr-flow]\nenabled = true\n[recipes.gitlab-mr-flow.config]\nprovider = 'github'\n"
	e, before := vfmEnv(t, manifest)

	r := e.sync()
	if r.Code != 1 {
		t.Fatalf("sync exit %d, want 1:\n%s", r.Code, r.Output())
	}
	want := "ERROR: cannot migrate ai-specs/ai-specs.toml: [recipes.gitlab-mr-flow.config] already sets provider; " +
		"the provider comes from the recipe id, so remove that key by hand. ai-specs.toml was not modified."
	if !vfmHasLine(r.Stderr, want) {
		t.Errorf("stderr missing %q:\n%s", want, r.Stderr)
	}
	if got := vfmBytes(t, e); string(got) != string(before) {
		t.Errorf("refused migration changed the manifest:\n%s", got)
	}
}

// TestVcsFlowMigrationMigratesVCSAndTrackerInOneSync: a manifest that declares a legacy
// VCS section and a legacy trello section is migrated by one sync. Each section takes its
// new id and the provider its old id named, every other key is inherited verbatim, both
// notices print, the result matches a hand-written manifest with the new ids, and a second
// sync changes nothing.
func TestVcsFlowMigrationMigratesVCSAndTrackerInOneSync(t *testing.T) {
	const vcsSection = "[recipes.gitlab-mr-flow]\nenabled = true\n" +
		"[recipes.gitlab-mr-flow.config]\nbase_branch = 'main'\nexpected_owner = 'parada1104'\nauto_switch_account = false\n"
	const trkSection = "[recipes.trello-mcp-workflow]\nenabled = true\n" +
		"[recipes.trello-mcp-workflow.config]\nboard_id = '69ec097f13e2d38ecd89a557'\ngate_mode = 'warn'\ndefault_list = 'Doing'\n" +
		"[recipes.trello-mcp-workflow.config.reconcile]\nscope_field = 'board_id'\nmax_age_seconds = 900\n"
	e, _ := vfmEnv(t, vfmManifestHead+vcsSection+trkSection)

	r := e.sync()
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	for _, notice := range []string{vfmNotice("gitlab-mr-flow", "gitlab"), trkNotice()} {
		if !vfmHasLine(r.Stdout, notice) {
			t.Errorf("stdout missing the migration notice %q:\n%s", notice, r.Stdout)
		}
	}
	got := string(vfmBytes(t, e))
	handWritten := vfmManifestHead +
		"[recipes.vcs-flow]\nenabled = true\n[recipes.vcs-flow.config]\nprovider = \"gitlab\"\nbase_branch = 'main'\nexpected_owner = 'parada1104'\nauto_switch_account = false\n" +
		"[recipes.tracker-flow]\nenabled = true\n[recipes.tracker-flow.config]\nprovider = \"trello\"\nboard_id = '69ec097f13e2d38ecd89a557'\ngate_mode = 'warn'\ndefault_list = 'Doing'\n" +
		"[recipes.tracker-flow.config.reconcile]\nscope_field = 'board_id'\nmax_age_seconds = 900\n"
	if want := trkSyncedAs(t, handWritten); got != want {
		t.Errorf("combined migration syncs to different bytes than the hand-written vcs-flow + tracker-flow:\n%s\nwant:\n%s", got, want)
	}
	for _, kept := range []string{"[recipes.vcs-flow.config]\nprovider = \"gitlab\"\nbase_branch = 'main'\n", "[recipes.tracker-flow.config]\nprovider = \"trello\"\nboard_id = '69ec097f13e2d38ecd89a557'\ngate_mode = 'warn'\n"} {
		if !strings.Contains(got, kept) {
			t.Errorf("combined migration lost or misplaced %q:\n%s", kept, got)
		}
	}
	for _, retired := range []string{"gitlab-mr-flow", "trello-mcp-workflow"} {
		if strings.Contains(got, retired) {
			t.Errorf("manifest still names %s:\n%s", retired, got)
		}
	}

	r = e.sync()
	if r.Code != 0 {
		t.Fatalf("second sync exit %d:\n%s", r.Code, r.Output())
	}
	if strings.Contains(r.Stdout, "migrated [recipes.") {
		t.Errorf("second sync repeated a migration notice:\n%s", r.Stdout)
	}
	if again := string(vfmBytes(t, e)); again != got {
		t.Errorf("second sync changed the manifest:\n%s", again)
	}
}

// A manifest that names no retired VCS recipe must keep sync's own diagnostic:
// the migration step never relabels an unrelated parse failure as its own.
func TestVcsFlowMigrationLeavesUnrelatedManifestErrorsToSync(t *testing.T) {
	e, before := vfmEnv(t, vfmManifestHead+"[recipes.trello-mcp-workflow\nenabled = true\n")

	r := e.sync()
	if r.Code == 0 {
		t.Fatalf("sync of a malformed manifest exited 0:\n%s", r.Output())
	}
	if strings.Contains(r.Stderr, "cannot migrate") {
		t.Errorf("a manifest with no retired VCS recipe got a migration error:\n%s", r.Stderr)
	}
	if got := vfmBytes(t, e); string(got) != string(before) {
		t.Errorf("sync changed the malformed manifest:\n%s", got)
	}
}

func TestVcsFlowMigrationKeepsADisabledRetiredSectionDisabled(t *testing.T) {
	e, _ := vfmEnv(t, vfmManifestHead+"[recipes.git-pr-flow]\nenabled = false\n[recipes.git-pr-flow.config]\nbase_branch = 'development'\n")
	r := e.sync()
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	want := vfmManifestHead + "[recipes.vcs-flow]\nenabled = false\n[recipes.vcs-flow.config]\nprovider = \"github\"\nbase_branch = 'development'\n"
	if got := string(vfmBytes(t, e)); got != want {
		t.Errorf("ai-specs.toml after migration:\n%s\nwant:\n%s", got, want)
	}
}
