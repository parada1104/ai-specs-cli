package blackbox

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func b4TrackerEnv(t *testing.T, manifest string) *rcpProsePortEnv {
	t.Helper()
	e := trkEnv(t, manifest)
	if err := exec.Command("git", "-C", e.root, "init", "-q", "-b", "main").Run(); err != nil {
		t.Fatalf("git init: %v", err)
	}
	return e
}

func b4Manifest(agents string, body string) string {
	return "[project]\nname = 'b4-demo'\n\n[agents]\nenabled = " + agents + "\n\n" + body
}

func TestTrackerFlowB4TemplatesMaterializeAndSwitch(t *testing.T) {
	// Start on trello -> card-template.md materialized and not git-ignored
	e := b4TrackerEnv(t, b4Manifest("['claude']", `[recipes.tracker-flow]
enabled = true

[recipes.tracker-flow.config]
provider = "trello"
board_id = "7WKHD7dO"
`))
	e.mustSync()
	cardPath := filepath.Join(e.root, "ai-specs", "recipes", "tracker-flow", "card-template.md")
	if !strings.Contains(ReadFile(t, cardPath), "## Trello Notes") {
		t.Fatalf("expected Trello card template content")
	}
	chk := exec.Command("git", "-C", e.root, "check-ignore", "-q", "ai-specs/recipes/tracker-flow/card-template.md")
	if err := chk.Run(); err == nil {
		t.Fatalf("card-template.md must NOT be git-ignored")
	}

	// Switch trello -> linear: unmodified card-template.md pruned, linear issue-template.md created
	writeManifest := func(body string) {
		WriteFile(t, filepath.Join(e.root, "ai-specs", "ai-specs.toml"), body)
	}
	writeManifest(b4Manifest("['claude']", `[recipes.tracker-flow]
enabled = true

[recipes.tracker-flow.config]
provider = "linear"
team_key = "ROB"
`))
	e.mustSync()
	if _, err := os.Stat(cardPath); !os.IsNotExist(err) {
		t.Fatalf("unmodified card-template.md must be pruned on switch to linear")
	}
	issuePath := filepath.Join(e.root, "ai-specs", "recipes", "tracker-flow", "issue-template.md")
	if !strings.Contains(ReadFile(t, issuePath), "## Linear Notes") {
		t.Fatalf("expected Linear issue template content")
	}
	chk = exec.Command("git", "-C", e.root, "check-ignore", "-q", "ai-specs/recipes/tracker-flow/issue-template.md")
	if err := chk.Run(); err == nil {
		t.Fatalf("issue-template.md must NOT be git-ignored")
	}

	// Edit issue-template.md, then switch linear -> jira: user edit preserved!
	edited := "# My Custom Linear Issue\n"
	WriteFile(t, issuePath, edited)
	writeManifest(b4Manifest("['claude']", `[recipes.tracker-flow]
enabled = true

[recipes.tracker-flow.config]
provider = "jira"
project_key = "PROJ"
`))
	e.mustSync()
	if got := ReadFile(t, issuePath); got != edited {
		t.Fatalf("user-edited issue-template.md was clobbered on linear->jira switch:\n%s", got)
	}

	// Switch jira -> jinna: edited issue-template.md still preserved, work-package-template.md created!
	writeManifest(b4Manifest("['claude']", `[recipes.tracker-flow]
enabled = true

[recipes.tracker-flow.config]
provider = "jinna"
`))
	e.mustSync()
	if got := ReadFile(t, issuePath); got != edited {
		t.Fatalf("user-edited issue-template.md was clobbered on jira->jinna switch:\n%s", got)
	}
	wpPath := filepath.Join(e.root, "ai-specs", "recipes", "tracker-flow", "work-package-template.md")
	if !strings.Contains(ReadFile(t, wpPath), "## OpenProject Notes") {
		t.Fatalf("expected Jinna work-package template content")
	}
	chk = exec.Command("git", "-C", e.root, "check-ignore", "-q", "ai-specs/recipes/tracker-flow/work-package-template.md")
	if err := chk.Run(); err == nil {
		t.Fatalf("work-package-template.md must NOT be git-ignored")
	}

	// recipe files lists accurate states and --reset backs up edited .md preserving extension
	filesRes := RunWith(t, e.root, Options{Home: e.home, NoProjectPath: true}, "recipe", "files", "tracker-flow", "--root", e.root)
	if filesRes.Code != 0 {
		t.Fatalf("recipe files rc=%d stderr=%s", filesRes.Code, filesRes.Stderr)
	}
	if !strings.Contains(filesRes.Stdout, "work-package-template.md") {
		t.Errorf("recipe files missing work-package-template.md:\n%s", filesRes.Stdout)
	}

	// Reset work-package-template.md after editing it
	WriteFile(t, wpPath, "# My Custom WP\n")
	resetRes := RunWith(t, e.root, Options{Home: e.home, NoProjectPath: true}, "recipe", "files", "--reset", "tracker-flow", "--file", "work-package-template.md", "--root", e.root)
	if resetRes.Code != 0 {
		t.Fatalf("recipe files --reset rc=%d stderr=%s", resetRes.Code, resetRes.Stderr)
	}
	if !strings.Contains(ReadFile(t, wpPath), "## OpenProject Notes") {
		t.Fatalf("reset did not restore default work-package-template.md")
	}
	if !strings.Contains(resetRes.Stdout, ".md") {
		t.Errorf("reset output must print backup path preserving .md extension:\n%s", resetRes.Stdout)
	}
}

func TestTrackerFlowB4JinnaMigrationAndDoctorWarning(t *testing.T) {
	e := b4TrackerEnv(t, b4Manifest("['opencode']", `[recipes.jinna-mcp-recipe]
enabled = true

[recipes.jinna-mcp-recipe.config]
mode = "remote"
project = "my-op"
`))
	// Seed a stale README under ai-specs/recipes/jinna-mcp-recipe/
	staleDir := filepath.Join(e.root, "ai-specs", "recipes", "jinna-mcp-recipe")
	WriteFile(t, filepath.Join(staleDir, "README.md"), "# Old Jinna\n")

	// Before sync: doctor warns on unmigrated [recipes.jinna-mcp-recipe]
	docBefore := RunWith(t, e.root, Options{Home: e.home}, "doctor")
	if !strings.Contains(docBefore.Stdout, "jinna-mcp-recipe") || !strings.Contains(docBefore.Stdout, "ai-specs sync") {
		t.Fatalf("doctor before sync must warn about unmigrated jinna-mcp-recipe:\nstdout=%s\nstderr=%s", docBefore.Stdout, docBefore.Stderr)
	}

	// Sync migrates manifest, drops mode, cleans stale dir
	syncRes := RunWith(t, e.root, Options{Home: e.home}, "sync")
	if syncRes.Code != 0 {
		t.Fatalf("sync rc=%d stderr=%s stdout=%s", syncRes.Code, syncRes.Stderr, syncRes.Stdout)
	}
	if !strings.Contains(syncRes.Stdout, "migrated [recipes.jinna-mcp-recipe] to [recipes.tracker-flow]") {
		t.Errorf("missing migration notice in sync stdout:\n%s", syncRes.Stdout)
	}
	manifestAfter := ReadFile(t, filepath.Join(e.root, "ai-specs", "ai-specs.toml"))
	if strings.Contains(manifestAfter, "jinna-mcp-recipe") || !strings.Contains(manifestAfter, `provider = "jinna"`) || !strings.Contains(manifestAfter, `project = "my-op"`) {
		t.Fatalf("unexpected manifest after migration:\n%s", manifestAfter)
	}
	if strings.Contains(manifestAfter, `mode = "remote"`) {
		t.Fatalf("retired mode key must be dropped:\n%s", manifestAfter)
	}
	if _, err := os.Stat(staleDir); !os.IsNotExist(err) {
		t.Fatalf("stale ai-specs/recipes/jinna-mcp-recipe/ dir must be removed on sync")
	}

	// After sync: doctor no longer warns on jinna-mcp-recipe
	docAfter := RunWith(t, e.root, Options{Home: e.home}, "doctor")
	if strings.Contains(docAfter.Stdout, "is retired and folded into") {
		t.Fatalf("doctor after sync must not warn about jinna-mcp-recipe:\n%s", docAfter.Stdout)
	}
}

func TestTrackerFlowB4BitbucketAndJiraSyncAndDoctorAllRuntimes(t *testing.T) {
	e := b4TrackerEnv(t, b4Manifest("['claude', 'cursor', 'opencode', 'codex', 'pi', 'omp', 'antigravity']", `[recipes.vcs-flow]
enabled = true

[recipes.vcs-flow.config]
provider = "bitbucket"

[recipes.tracker-flow]
enabled = true

[recipes.tracker-flow.config]
provider = "jira"
project_key = "PROJ"
`))
	syncRes := RunWith(t, e.root, Options{Home: e.home}, "sync")
	if syncRes.Code != 0 {
		t.Fatalf("sync rc=%d stderr=%s stdout=%s", syncRes.Code, syncRes.Stderr, syncRes.Stdout)
	}
	if strings.Contains(syncRes.Stderr, "conflicts with project manifest") {
		t.Fatalf("unexpected MCP conflict warning:\n%s", syncRes.Stderr)
	}

	const wantURL = "https://mcp.atlassian.com/v2/mcp"
	for _, tc := range []struct {
		rel string
		key string
	}{
		{".mcp.json", "mcpServers"},
		{".cursor/mcp.json", "mcpServers"},
		{"opencode.json", "mcp"},
		{".pi/mcp.json", "mcpServers"},
		{".omp/mcp.json", "mcpServers"},
		{".agents/plugins/ai-specs/mcp_config.json", "mcpServers"},
	} {
		raw := ReadFile(t, filepath.Join(e.root, tc.rel))
		var doc map[string]any
		if err := json.Unmarshal([]byte(raw), &doc); err != nil {
			t.Fatalf("%s invalid JSON: %v\n%s", tc.rel, err, raw)
		}
		servers, _ := doc[tc.key].(map[string]any)
		for _, id := range []string{"bitbucket", "jira"} {
			entry, _ := servers[id].(map[string]any)
			if entry == nil || entry["url"] != wantURL {
				t.Errorf("%s %s = %v, want url %q", tc.rel, id, entry, wantURL)
			}
		}
	}
	codex := ReadFile(t, filepath.Join(e.root, ".codex", "config.toml"))
	for _, want := range []string{"[mcp_servers.bitbucket]", "[mcp_servers.jira]", `url = "` + wantURL + `"`} {
		if !strings.Contains(codex, want) {
			t.Errorf(".codex/config.toml missing %q:\n%s", want, codex)
		}
	}

	// Zero static API tokens in ai-specs.env.example
	envEx := ReadFile(t, filepath.Join(e.root, "ai-specs.env.example"))
	for _, bad := range []string{"JIRA_API_TOKEN", "ATLASSIAN_API_TOKEN", "BITBUCKET_TOKEN"} {
		if strings.Contains(envEx, bad) {
			t.Errorf("ai-specs.env.example must not list %s:\n%s", bad, envEx)
		}
	}

	_ = os.Remove(filepath.Join(e.home, "dist"))
	mustMkdir(t, filepath.Join(e.home, "dist"))
	if err := os.Symlink(binary, filepath.Join(e.home, "dist", "ai-specs")); err != nil {
		t.Fatal(err)
	}
	docRes := RunWith(t, e.root, Options{Home: e.home}, "doctor")
	if docRes.Code != 0 {
		t.Fatalf("doctor rc=%d stdout=%s stderr=%s", docRes.Code, docRes.Stdout, docRes.Stderr)
	}
}

func TestTrackerFlowB4ChangesTrackerJiraLedger(t *testing.T) {
	e := b4TrackerEnv(t, b4Manifest("['claude']", `[recipes.tracker-flow]
enabled = true

[recipes.tracker-flow.config]
provider = "jira"
project_key = "PROJ"
`))
	e.mustSync()
	if err := exec.Command("git", "-C", e.root, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "--allow-empty", "-q", "-m", "init").Run(); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("git", "-C", e.root, "checkout", "-q", "-b", "feat/jira-test").Run(); err != nil {
		t.Fatal(err)
	}
	linkRes := RunWith(t, e.root, Options{Home: e.home, NoProjectPath: true}, "changes", "tracker", "--root", e.root, "--link", "PROJ-123", "--url", "https://example.atlassian.net/browse/PROJ-123", "--json")
	if linkRes.Code != 0 {
		t.Fatalf("changes tracker --link rc=%d stderr=%s stdout=%s", linkRes.Code, linkRes.Stderr, linkRes.Stdout)
	}
	var payload map[string]any
	if err := json.NewDecoder(bytes.NewBufferString(linkRes.Stdout)).Decode(&payload); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, linkRes.Stdout)
	}
	if payload["item"] != "PROJ-123" {
		t.Errorf("item = %v, want PROJ-123", payload["item"])
	}
	if payload["url"] != "https://example.atlassian.net/browse/PROJ-123" {
		t.Errorf("url = %v", payload["url"])
	}
}

func TestTrackerFlowB4JinnaMigrationContiguousConfigBeforeOtherSections(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{
			name: "rename path",
			body: b4Manifest("['opencode']", `[recipes.jinna-mcp-recipe]
enabled = true

[recipes.worktree-flow]
enabled = true

[[bindings]]
capability = "tracker"
recipe = "jinna-mcp-recipe"
`),
		},
		{
			name: "fold path without config",
			body: b4Manifest("['opencode']", `[recipes.tracker-flow]
enabled = true

[recipes.worktree-flow]
enabled = true

[recipes.jinna-mcp-recipe]
enabled = true

[[bindings]]
capability = "tracker"
recipe = "jinna-mcp-recipe"
`),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := b4TrackerEnv(t, tc.body)
			sync1 := RunWith(t, e.root, Options{Home: e.home}, "sync")
			if sync1.Code != 0 {
				t.Fatalf("first sync rc=%d stdout=%s stderr=%s", sync1.Code, sync1.Stdout, sync1.Stderr)
			}
			manifest := ReadFile(t, filepath.Join(e.root, "ai-specs", "ai-specs.toml"))
			tfIdx := strings.Index(manifest, "[recipes.tracker-flow]")
			cfgIdx := strings.Index(manifest, "[recipes.tracker-flow.config]")
			wfIdx := strings.Index(manifest, "[recipes.worktree-flow]")
			if !(tfIdx >= 0 && cfgIdx > tfIdx && wfIdx > cfgIdx) {
				t.Fatalf("[recipes.tracker-flow.config] not contiguous before [recipes.worktree-flow]:\n%s", manifest)
			}

			// Subsequent sync must succeed cleanly (no "table \"config\" redefined").
			sync2 := RunWith(t, e.root, Options{Home: e.home}, "sync")
			if sync2.Code != 0 {
				t.Fatalf("second sync rc=%d stdout=%s stderr=%s", sync2.Code, sync2.Stdout, sync2.Stderr)
			}

			// recipe configure must find and update the contiguous config block.
			cfgRes := RunWith(t, e.root, Options{Home: e.home}, "recipe", "configure", "tracker-flow", "--set", "project=my-op")
			if cfgRes.Code != 0 {
				t.Fatalf("recipe configure rc=%d stdout=%s stderr=%s", cfgRes.Code, cfgRes.Stdout, cfgRes.Stderr)
			}
			after := ReadFile(t, filepath.Join(e.root, "ai-specs", "ai-specs.toml"))
			if strings.Count(after, "[recipes.tracker-flow.config]") != 1 || !strings.Contains(after, `project = "my-op"`) {
				t.Fatalf("unexpected manifest after configure:\n%s", after)
			}
		})
	}
}
