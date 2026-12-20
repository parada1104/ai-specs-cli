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
