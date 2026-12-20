package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeJinnaManifest(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ai-specs.toml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMigrateJinnaMCPRecipeNoOpWhenAbsent(t *testing.T) {
	body := "[project]\nname = \"demo\"\n\n[recipes.tracker-flow]\nenabled = true\n"
	path := writeJinnaManifest(t, body)
	migrated, setProvider, err := MigrateJinnaMCPRecipe(path)
	if err != nil || migrated || setProvider {
		t.Fatalf("got (%v, %v, %v), want (false, false, nil)", migrated, setProvider, err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != body {
		t.Fatalf("manifest changed:\n%s", got)
	}
}

func TestMigrateJinnaMCPRecipeRenamesAloneAndDropsMode(t *testing.T) {
	body := `[project]
name = "demo"

[recipes.jinna-mcp-recipe]
enabled = true

[recipes.jinna-mcp-recipe.config]
mode = "remote"
project = "openproj"

[[bindings]]
capability = "tracker"
recipe = "jinna-mcp-recipe"
`
	path := writeJinnaManifest(t, body)
	migrated, setProvider, err := MigrateJinnaMCPRecipe(path)
	if err != nil || !migrated || !setProvider {
		t.Fatalf("got (%v, %v, %v), want (true, true, nil)", migrated, setProvider, err)
	}
	gotB, _ := os.ReadFile(path)
	got := string(gotB)
	for _, want := range []string{
		`[recipes.tracker-flow]`,
		`provider = "jinna"`,
		`project = "openproj"`,
		`recipe = "tracker-flow"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("migrated manifest missing %q:\n%s", want, got)
		}
	}
	for _, bad := range []string{"jinna-mcp-recipe", `mode = "remote"`} {
		if strings.Contains(got, bad) {
			t.Errorf("migrated manifest must not contain %q:\n%s", bad, got)
		}
	}
}

func TestMigrateJinnaMCPRecipeFoldsWithoutClobberingTrackerFlow(t *testing.T) {
	body := `[project]
name = "demo"

[recipes.tracker-flow]
enabled = true

[recipes.tracker-flow.config]
provider = "linear"
team_key = "ROB"
project = "keep-me"

[recipes.jinna-mcp-recipe]
enabled = true

[recipes.jinna-mcp-recipe.config]
mode = "local"
project = "do-not-clobber"
default_status = "In progress"
`
	path := writeJinnaManifest(t, body)
	migrated, setProvider, err := MigrateJinnaMCPRecipe(path)
	if err != nil || !migrated || setProvider {
		t.Fatalf("got (%v, %v, %v), want (true, false, nil)", migrated, setProvider, err)
	}
	gotB, _ := os.ReadFile(path)
	got := string(gotB)
	for _, want := range []string{
		`provider = "linear"`,
		`team_key = "ROB"`,
		`project = "keep-me"`,
		`default_status = "In progress"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("migrated manifest missing %q:\n%s", want, got)
		}
	}
	for _, bad := range []string{"jinna-mcp-recipe", "do-not-clobber", `mode = "local"`} {
		if strings.Contains(got, bad) {
			t.Errorf("migrated manifest must not contain %q:\n%s", bad, got)
		}
	}
}

func TestMigrateJinnaMCPRecipeSetsProviderWhenTrackerFlowUnconfigured(t *testing.T) {
	body := `[project]
name = "demo"

[recipes.tracker-flow]
enabled = true

[recipes.jinna-mcp-recipe]
enabled = true
`
	path := writeJinnaManifest(t, body)
	migrated, setProvider, err := MigrateJinnaMCPRecipe(path)
	if err != nil || !migrated || !setProvider {
		t.Fatalf("got (%v, %v, %v), want (true, true, nil)", migrated, setProvider, err)
	}
	gotB, _ := os.ReadFile(path)
	got := string(gotB)
	if !strings.Contains(got, `provider = "jinna"`) || strings.Contains(got, "jinna-mcp-recipe") {
		t.Fatalf("unexpected migrated manifest:\n%s", got)
	}
}

func TestMigrateJinnaMCPRecipePreservesImplicitTrelloBoardID(t *testing.T) {
	body := `[project]
name = "demo"

[recipes.tracker-flow]
enabled = true

[recipes.tracker-flow.config]
board_id = "7WKHD7dO"

[recipes.jinna-mcp-recipe]
enabled = true
`
	path := writeJinnaManifest(t, body)
	migrated, setProvider, err := MigrateJinnaMCPRecipe(path)
	if err != nil || !migrated || setProvider {
		t.Fatalf("got (%v, %v, %v), want (true, false, nil)", migrated, setProvider, err)
	}
	gotB, _ := os.ReadFile(path)
	got := string(gotB)
	if strings.Contains(got, `provider = "jinna"`) || strings.Contains(got, "jinna-mcp-recipe") || !strings.Contains(got, `board_id = "7WKHD7dO"`) {
		t.Fatalf("implicit trello board_id must not be overwritten:\n%s", got)
	}
}

func TestMigrateJinnaMCPRecipeRefusesDisabledTarget(t *testing.T) {
	body := `[project]
name = "demo"

[recipes.tracker-flow]
enabled = false

[recipes.jinna-mcp-recipe]
enabled = true
`
	path := writeJinnaManifest(t, body)
	migrated, _, err := MigrateJinnaMCPRecipe(path)
	if err == nil || migrated {
		t.Fatalf("expected refusal, got migrated=%v err=%v", migrated, err)
	}
	gotB, _ := os.ReadFile(path)
	if string(gotB) != body {
		t.Fatalf("refused migration must leave manifest untouched:\n%s", gotB)
	}
}

func TestMigrateJinnaMCPRecipeRefusesNonTable(t *testing.T) {
	body := "[recipes]\njinna-mcp-recipe = true\n"
	path := writeJinnaManifest(t, body)
	migrated, _, err := MigrateJinnaMCPRecipe(path)
	if err == nil || migrated {
		t.Fatalf("expected refusal, got migrated=%v err=%v", migrated, err)
	}
	gotB, _ := os.ReadFile(path)
	if string(gotB) != body {
		t.Fatalf("refused migration must leave manifest untouched:\n%s", gotB)
	}
}

func TestMigrateJinnaMCPRecipeInsertsConfigContiguouslyBeforeFollowingSections(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{
			name: "rename path followed by worktree-flow and bindings",
			body: `[project]
name = "demo"

[recipes.jinna-mcp-recipe]
enabled = true

[recipes.worktree-flow]
enabled = true

[[bindings]]
capability = "tracker"
recipe = "jinna-mcp-recipe"
`,
		},
		{
			name: "fold path without config followed by worktree-flow and bindings",
			body: `[project]
name = "demo"

[recipes.tracker-flow]
enabled = true

[recipes.worktree-flow]
enabled = true

[recipes.jinna-mcp-recipe]
enabled = true

[[bindings]]
capability = "tracker"
recipe = "jinna-mcp-recipe"
`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeJinnaManifest(t, tc.body)
			migrated, setProvider, err := MigrateJinnaMCPRecipe(path)
			if err != nil || !migrated || !setProvider {
				t.Fatalf("got (%v, %v, %v), want (true, true, nil)", migrated, setProvider, err)
			}
			gotB, _ := os.ReadFile(path)
			got := string(gotB)
			tfIdx := strings.Index(got, "[recipes.tracker-flow]")
			cfgIdx := strings.Index(got, "[recipes.tracker-flow.config]")
			wfIdx := strings.Index(got, "[recipes.worktree-flow]")
			bindIdx := strings.Index(got, "[[bindings]]")
			if tfIdx < 0 || cfgIdx < 0 || wfIdx < 0 || bindIdx < 0 {
				t.Fatalf("missing expected section headers:\n%s", got)
			}
			if !(tfIdx < cfgIdx && cfgIdx < wfIdx && wfIdx < bindIdx) {
				t.Fatalf("[recipes.tracker-flow.config] must sit contiguously right after [recipes.tracker-flow] before [recipes.worktree-flow]:\n%s", got)
			}
			if _, _, err := UpdateRecipeConfig(path, TrackerRecipeID, []ConfigValue{{Key: "project", Value: "my-op"}}); err != nil {
				t.Fatalf("UpdateRecipeConfig after migration failed: %v\n%s", err, got)
			}
			afterB, _ := os.ReadFile(path)
			after := string(afterB)
			if !strings.Contains(after, `provider = "jinna"`) || !strings.Contains(after, `project = "my-op"`) {
				t.Fatalf("updated manifest missing expected keys:\n%s", after)
			}
			if strings.Count(after, "[recipes.tracker-flow.config]") != 1 {
				t.Fatalf("expected exactly one [recipes.tracker-flow.config] header:\n%s", after)
			}
		})
	}
}
