// Ported from tests/test_recipe_entrypoint_parity.py: every user-facing recipe entry point
// resolves the same catalog, manifest state and materialization for the Jinna recipe.
package blackbox

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	entrypointParityRecipeID  = "tracker-flow"
	entrypointParitySkillID   = "tracker-flow"
	entrypointParityFakeJinna = `#!/usr/bin/env bash
printf '%s\n' "$1" >> "$JINNA_FAKE_LOG"
if [ "${1:-}" = "version" ]; then
  echo "jinna version 0.1.0"
  exit 0
fi
echo "unexpected jinna invocation: $*" >&2
exit 3
`
)

var entrypointParityEnv = map[string]string{
	"OPENPROJECT_BASE_URL":            "https://openproject.example.com",
	"OPENPROJECT_OAUTH_CLIENT_ID":     "dummy-client-id",
	"OPENPROJECT_OAUTH_CLIENT_SECRET": "dummy-client-secret",
}

// recipe-list prints `[status]  id  version  name`.
var entrypointParityListRow = regexp.MustCompile(
	`^\[(\S+)\s*\]\s+(\S+)\s+(\S+)\s+(.+?)\s*$`)

// recipe init prints `- Key: value` bullets.
var entrypointParityInitField = regexp.MustCompile(`(?m)^- ([A-Za-z ]+):\s*(.*?)\s*$`)

type entrypointParityRow struct{ Status, ID, Version, Name string }

func entrypointParityParseList(out string) map[string]entrypointParityRow {
	rows := map[string]entrypointParityRow{}
	for _, line := range strings.Split(out, "\n") {
		if m := entrypointParityListRow.FindStringSubmatch(line); m != nil {
			rows[m[2]] = entrypointParityRow{Status: m[1], ID: m[2], Version: m[3], Name: m[4]}
		}
	}
	return rows
}

func entrypointParityParseBrief(out string) map[string]string {
	fields := map[string]string{}
	for _, m := range entrypointParityInitField.FindAllStringSubmatch(out, -1) {
		fields[strings.TrimSpace(m[1])] = m[2]
	}
	return fields
}

type entrypointParityInspect struct {
	Recipe    map[string]any `json:"recipe"`
	Grounding struct {
		Init struct {
			Present  bool     `json:"present"`
			NeedsMCP []string `json:"needs_mcp"`
		} `json:"init"`
		MCP struct {
			Required bool     `json:"required"`
			EnvVars  []string `json:"env_vars"`
		} `json:"mcp"`
	} `json:"grounding"`
}

type entrypointParityRun struct {
	consumer string
	home     string
	log      string
	outputs  map[string]Result
}

func (r *entrypointParityRun) inspect(t *testing.T, key string) entrypointParityInspect {
	t.Helper()
	var got entrypointParityInspect
	if err := json.Unmarshal([]byte(r.outputs[key].Stdout), &got); err != nil {
		t.Fatalf("%s: invalid inspect JSON: %v\n%s", key, err, r.outputs[key].Stdout)
	}
	return got
}

func (r *entrypointParityRun) row(t *testing.T, key string) entrypointParityRow {
	t.Helper()
	row, ok := entrypointParityParseList(r.outputs[key].Stdout)[entrypointParityRecipeID]
	if !ok {
		t.Fatalf("%s: no %s row in:\n%s", key, entrypointParityRecipeID, r.outputs[key].Stdout)
	}
	return row
}

func (r *entrypointParityRun) brief(key string) map[string]string {
	return entrypointParityParseBrief(r.outputs[key].Stdout)
}

// entrypointParityLifecycle drives one isolated consumer through every recipe CLI path.
func entrypointParityLifecycle(t *testing.T) *entrypointParityRun {
	t.Helper()
	tmp := TempDir(t)
	consumer := filepath.Join(tmp, "consumer")
	if err := os.Mkdir(consumer, 0o755); err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(repoRoot, consumer); err == nil && !strings.HasPrefix(rel, "..") {
		t.Fatalf("consumer must live outside the repository: %s", consumer)
	}

	run := &entrypointParityRun{
		consumer: consumer,
		home:     isolatedHomeIn(t, tmp, true),
		log:      filepath.Join(tmp, "jinna-invocations.log"),
		outputs:  map[string]Result{},
	}
	binDir := filepath.Join(tmp, "bin")
	WriteFile(t, filepath.Join(binDir, "jinna"), entrypointParityFakeJinna)
	if err := os.Chmod(filepath.Join(binDir, "jinna"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(binary, filepath.Join(binDir, "ai-specs")); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(run.home, "dist"))
	mustMkdir(t, filepath.Join(run.home, "dist"))
	if err := os.Symlink(binary, filepath.Join(run.home, "dist", "ai-specs")); err != nil {
		t.Fatal(err)
	}

	env := map[string]string{
		"JINNA_FAKE_LOG": run.log,
		"PATH":           binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
	for key, value := range entrypointParityEnv {
		env[key] = value
	}
	options := Options{Home: run.home, TmpDir: filepath.Join(tmp, "tmp"), Env: env}

	steps := []struct {
		key  string
		args []string
	}{
		{"init", []string{"init", "--no-tui"}},
		{"list_before", []string{"recipe", "list"}},
		{"init_before", []string{"recipe", "init", entrypointParityRecipeID}},
		{"inspect_before", []string{"recipe", "configure", entrypointParityRecipeID, "--inspect", "--json"}},
		{"add", []string{"recipe", "add", entrypointParityRecipeID}},
		{"configure_jinna", []string{"recipe", "configure", entrypointParityRecipeID, "--set", "provider=jinna"}},
		{"list_after", []string{"recipe", "list"}},
		{"init_after", []string{"recipe", "init", entrypointParityRecipeID}},
		{"inspect_after", []string{"recipe", "configure", entrypointParityRecipeID, "--inspect", "--json"}},
		{"sync", []string{"sync"}},
		{"doctor", []string{"doctor"}},
		{"inspect_after_sync", []string{"recipe", "configure", entrypointParityRecipeID, "--inspect", "--json"}},
	}
	for _, step := range steps {
		res := RunWith(t, consumer, options, step.args...)
		if res.Code != 0 {
			t.Fatalf("ai-specs %s exited %d\n--- stdout ---\n%s\n--- stderr ---\n%s",
				strings.Join(step.args, " "), res.Code, res.Stdout, res.Stderr)
		}
		run.outputs[step.key] = res
	}
	return run
}

func TestEntrypointParityLifecycle(t *testing.T) {
	dogfoodPath := filepath.Join(repoRoot, "ai-specs", "ai-specs.toml")
	dogfoodBefore, err := os.ReadFile(dogfoodPath)
	if err != nil {
		t.Fatal(err)
	}
	run := entrypointParityLifecycle(t)

	t.Run("CatalogMetadataConvergesAcrossListInitAndConfigure", func(t *testing.T) {
		row := run.row(t, "list_before")
		brief := run.brief("init_before")
		inspect := run.inspect(t, "inspect_before")

		if row.ID != entrypointParityRecipeID {
			t.Errorf("list id = %q", row.ID)
		}
		if brief["ID"] != entrypointParityRecipeID {
			t.Errorf("init brief ID = %q", brief["ID"])
		}
		if inspect.Recipe["id"] != entrypointParityRecipeID {
			t.Errorf("inspect recipe id = %v", inspect.Recipe["id"])
		}
		// list and init resolve the same catalog name/version.
		if row.Version != brief["Version"] {
			t.Errorf("list version %q != init version %q", row.Version, brief["Version"])
		}
		if row.Name != brief["Name"] {
			t.Errorf("list name %q != init name %q", row.Name, brief["Name"])
		}
		// configure resolves the same recipe schema/init contract from the catalog.
		if !inspect.Grounding.Init.Present {
			t.Error("grounding.init.present = false")
		}
		if !slices.Equal(inspect.Grounding.Init.NeedsMCP, []string{}) && len(inspect.Grounding.Init.NeedsMCP) != 0 {
			t.Errorf("grounding.init.needs_mcp = %v, want empty (conditional per provider)", inspect.Grounding.Init.NeedsMCP)
		}
		if !inspect.Grounding.MCP.Required {
			t.Error("grounding.mcp.required = false")
		}
	})

	t.Run("ManifestStateConvergesAcrossEntrypoints", func(t *testing.T) {
		beforeRow, afterRow := run.row(t, "list_before"), run.row(t, "list_after")
		beforeInspect, afterInspect := run.inspect(t, "inspect_before"), run.inspect(t, "inspect_after")

		if beforeRow.Status != "available" {
			t.Errorf("list before status = %q", beforeRow.Status)
		}
		if got := run.brief("init_before")["Install state"]; got != "available (not installed)" {
			t.Errorf("init before install state = %q", got)
		}
		if beforeInspect.Recipe["present_in_manifest"] != false {
			t.Errorf("inspect before present_in_manifest = %v", beforeInspect.Recipe["present_in_manifest"])
		}
		if beforeInspect.Recipe["enabled"] != false {
			t.Errorf("inspect before enabled = %v", beforeInspect.Recipe["enabled"])
		}

		if afterRow.Status != "installed" {
			t.Errorf("list after status = %q", afterRow.Status)
		}
		if got := run.brief("init_after")["Install state"]; got != "installed" {
			t.Errorf("init after install state = %q", got)
		}
		if afterInspect.Recipe["present_in_manifest"] != true {
			t.Errorf("inspect after present_in_manifest = %v", afterInspect.Recipe["present_in_manifest"])
		}
		if afterInspect.Recipe["enabled"] != true {
			t.Errorf("inspect after enabled = %v", afterInspect.Recipe["enabled"])
		}

		manifest := ReadFile(t, filepath.Join(run.consumer, "ai-specs", "ai-specs.toml"))
		section := regexp.MustCompile(`(?m)^\[recipes\.` + regexp.QuoteMeta(entrypointParityRecipeID) +
			`\]\n((?:[^\[\n][^\n]*\n|\n)*)`)
		m := section.FindStringSubmatch(manifest)
		if m == nil {
			t.Fatalf("manifest has no [recipes.%s] table:\n%s", entrypointParityRecipeID, manifest)
		}
		if !regexp.MustCompile(`(?m)^enabled\s*=\s*true\s*$`).MatchString(m[1]) {
			t.Errorf("manifest recipe table is not enabled:\n%s", m[0])
		}
	})

	t.Run("AddSyncAndConfigureAgreeOnMaterializedPrimitives", func(t *testing.T) {
		addOut := run.outputs["add"].Stdout
		for _, want := range []string{
			"skills: tracker-flow",
			"mcp: trello, linear, jinna, jira",
			"doc: README.md",
			"ai-specs/recipes/" + entrypointParityRecipeID + "/README.md",
		} {
			if !strings.Contains(addOut, want) {
				t.Errorf("add stdout missing %q:\n%s", want, addOut)
			}
		}

		// sync materialized the primitives `recipe add` announced. The doc is
		// CLI-served now, so the announced target stays absent by design.
		readme := filepath.Join(run.consumer, "ai-specs", "recipes", entrypointParityRecipeID, "README.md")
		if _, err := os.Lstat(readme); !os.IsNotExist(err) {
			t.Errorf("the recipe doc is CLI-served, not materialized: %s (err=%v)", readme, err)
		}
		skill := filepath.Join(CacheProjectDir(t, run.consumer, run.home),
			"resolved-skills", entrypointParitySkillID, "SKILL.md")
		if info, err := os.Stat(skill); err != nil || !info.Mode().IsRegular() {
			t.Errorf("resolved skill is not a file: %s (err=%v)", skill, err)
		}

		// configure grounding agrees with the declared environment the user must set.
		// The entry holds no value; its declarations reach ai-specs.env.example.
		inspect := run.inspect(t, "inspect_after_sync")
		var mcp struct {
			MCPServers map[string]struct {
				Env map[string]string `json:"env"`
			} `json:"mcpServers"`
		}
		jinnaOPWantLauncher(t, filepath.Join(run.consumer, ".mcp.json"))
		if err := json.Unmarshal([]byte(ReadFile(t, filepath.Join(run.consumer, ".cursor", "mcp.json"))), &mcp); err != nil {
			t.Fatalf("invalid .cursor/mcp.json: %v", err)
		}
		jinna, ok := mcp.MCPServers["jinna"]
		if !ok {
			t.Fatal(".cursor/mcp.json has no jinna server")
		}
		// Cursor does not forward its environment, so the launcher names the variables.
		for name, value := range jinna.Env {
			if value != "${env:"+name+"}" {
				t.Errorf("%s must be a reference, got %q", name, value)
			}
		}
		var want []string
		for key := range entrypointParityEnv {
			want = append(want, key)
		}
		slices.Sort(want)
		if !slices.Equal(inspect.Grounding.MCP.EnvVars, want) {
			t.Errorf("grounding env_vars %v != declared %v", inspect.Grounding.MCP.EnvVars, want)
		}

		// inspect is read-only: manifest state is identical before and after sync.
		if after := run.inspect(t, "inspect_after").Recipe; !reflect.DeepEqual(inspect.Recipe, after) {
			t.Errorf("recipe state changed across sync:\nafter sync=%v\nbefore sync=%v", inspect.Recipe, after)
		}
	})

	t.Run("DoctorAgreesTheSharedLifecycleIsHealthy", func(t *testing.T) {
		doctor := run.outputs["doctor"]
		if doctor.Code != 0 {
			t.Errorf("doctor exit %d", doctor.Code)
		}
		for _, want := range []string{"Summary:", "0 ERROR"} {
			if !strings.Contains(doctor.Stdout, want) {
				t.Errorf("doctor stdout missing %q:\n%s", want, doctor.Stdout)
			}
		}
	})

	t.Run("EntrypointsKeepTheProviderPassive", func(t *testing.T) {
		var logged string
		if data, err := os.ReadFile(run.log); err == nil {
			logged = string(data)
		}
		// The native recipe installs and runs no jinna CLI at all.
		if invocations := strings.Fields(logged); len(invocations) != 0 {
			t.Errorf("the native recipe must never run the jinna CLI, got %v", invocations)
		}
	})

	t.Run("IsolatedConsumerNeverMutatesTheDogfoodManifest", func(t *testing.T) {
		after, err := os.ReadFile(dogfoodPath)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(after, dogfoodBefore) {
			t.Error("the repository dogfood manifest changed")
		}
	})
}

// entrypointParitySurface runs a project-less invocation against an isolated install root.
func entrypointParitySurface(t *testing.T, home string, args ...string) Result {
	t.Helper()
	return RunWith(t, repoRoot, Options{Home: home, NoProjectPath: true}, args...)
}

func entrypointParityWantContains(t *testing.T, label, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s missing %q:\n%s", label, want, text)
		}
	}
}

func TestEntrypointParityTopLevelHelpAdvertisesRecipeConfigure(t *testing.T) {
	res := entrypointParitySurface(t, IsolatedHome(t, true), "--help")
	if res.Code != 0 {
		t.Fatalf("exit %d: %s", res.Code, res.Stderr)
	}
	entrypointParityWantContains(t, "stdout", res.Stdout, "recipe configure")
}

func TestEntrypointParityRecipeDispatcherHelpAdvertisesConfigure(t *testing.T) {
	res := entrypointParitySurface(t, IsolatedHome(t, true), "recipe", "--help")
	if res.Code != 0 {
		t.Fatalf("exit %d: %s", res.Code, res.Stderr)
	}
	entrypointParityWantContains(t, "stdout", res.Stdout, "configure")
}

func TestEntrypointParityConfigureRecipesHelpAndDispatchAreNonInteractive(t *testing.T) {
	home := IsolatedHome(t, true)
	help := entrypointParitySurface(t, home, "configure-recipes", "--help")
	if help.Code != 0 {
		t.Fatalf("help exit %d: %s", help.Code, help.Stderr)
	}
	entrypointParityWantContains(t, "stdout", help.Stdout, "Usage: ai-specs configure-recipes")

	bad := entrypointParitySurface(t, home, "configure-recipes", "--not-a-flag")
	if bad.Code != 2 {
		t.Fatalf("bad flag exit %d, want 2:\n%s", bad.Code, bad.Output())
	}
	entrypointParityWantContains(t, "stderr", bad.Stderr, "unknown flag")
}

func TestEntrypointParityHubHelpAndDispatchAreNonInteractive(t *testing.T) {
	home := IsolatedHome(t, true)
	help := entrypointParitySurface(t, home, "hub", "--help")
	if help.Code != 0 {
		t.Fatalf("help exit %d: %s", help.Code, help.Stderr)
	}
	entrypointParityWantContains(t, "stdout", help.Stdout, "Usage: ai-specs hub")

	bad := entrypointParitySurface(t, home, "hub", "--not-a-flag")
	if bad.Code != 2 {
		t.Fatalf("bad flag exit %d, want 2:\n%s", bad.Code, bad.Output())
	}
	entrypointParityWantContains(t, "stderr", bad.Stderr, "unknown flag")
}

// Both configure surfaces stay distinct and reachable, and an unknown subcommand fails loudly.
func TestEntrypointParityRecipeDispatcherParityAndConfigureSurfaceSplit(t *testing.T) {
	home := IsolatedHome(t, true)
	dispatcher := entrypointParitySurface(t, home, "recipe", "--help")
	if dispatcher.Code != 0 {
		t.Fatalf("dispatcher exit %d: %s", dispatcher.Code, dispatcher.Stderr)
	}
	for _, subcommand := range []string{"list", "add", "init", "remove", "configure"} {
		entrypointParityWantContains(t, "dispatcher stdout", dispatcher.Stdout, subcommand)
	}
	// The per-recipe dispatcher must not advertise the whole-project action under its own list.
	if strings.Contains(dispatcher.Stdout, "configure-recipes") {
		t.Errorf("dispatcher stdout must not contain %q:\n%s", "configure-recipes", dispatcher.Stdout)
	}

	perRecipe := entrypointParitySurface(t, home, "recipe", "configure", "--help")
	if perRecipe.Code != 0 {
		t.Fatalf("per-recipe exit %d: %s", perRecipe.Code, perRecipe.Stderr)
	}
	entrypointParityWantContains(t, "per-recipe stdout", perRecipe.Stdout, "recipe_id")

	wholeProject := entrypointParitySurface(t, home, "configure-recipes", "--help")
	if wholeProject.Code != 0 {
		t.Fatalf("whole-project exit %d: %s", wholeProject.Code, wholeProject.Stderr)
	}
	entrypointParityWantContains(t, "whole-project stdout", wholeProject.Stdout, "Usage: ai-specs configure-recipes")

	unknown := entrypointParitySurface(t, home, "recipe", "definitely-not-a-subcommand")
	if unknown.Code != 1 {
		t.Fatalf("unknown subcommand exit %d, want 1:\n%s", unknown.Code, unknown.Output())
	}
	entrypointParityWantContains(t, "unknown stderr", unknown.Stderr, "unknown subcommand")
}
