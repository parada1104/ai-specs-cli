// Ported from tests/test_agents_render_brief_fragments.py lines 1-541: {config.KEY}
// substitution, fragment collection and the APPEND/REPLACE section merge, observed
// through `sync` and the rendered AGENTS.md. Cases that internal/sync already pins
// byte-for-byte (the frozen "config substitution edge cases", "deps and recipe brief
// fragments" and "replace modes" goldens, and the first-wins collector test) are not
// ported again.
package blackbox

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const fragPortHead = "[project]\nname = 'p'\n\n[agents]\nenabled = ['claude']\n\n"

// fragPortFrag is one [provides.brief] section with unkeyed fragment texts.
type fragPortFrag struct {
	section string
	texts   []string
}

// fragPortRecipe builds a minimal catalog recipe.toml, optionally with a [provides.brief] table.
func fragPortRecipe(id string, frags ...fragPortFrag) string {
	out := "[recipe]\nid = " + strconv.Quote(id) + "\nname = " + strconv.Quote(id) +
		"\ndescription = \"test recipe " + id + "\"\nversion = \"1.0.0\"\n"
	if len(frags) == 0 {
		return out
	}
	out += "\n[provides.brief]\n"
	for _, f := range frags {
		quoted := make([]string, len(f.texts))
		for i, text := range f.texts {
			quoted[i] = strconv.Quote(text)
		}
		out += f.section + " = [" + strings.Join(quoted, ", ") + "]\n"
	}
	return out
}

// fragPortEnv is one temp project plus one isolated install root.
type fragPortEnv struct {
	project, home string
}

func fragPortNew(t *testing.T) fragPortEnv {
	t.Helper()
	return fragPortEnv{
		project: TempProject(t, "frag", "claude"),
		home:    IsolatedHome(t, true),
	}
}

func (e fragPortEnv) seed(t *testing.T, id, toml string) {
	t.Helper()
	PopulateCatalog(t, e.home, id, toml)
}

// sync writes the manifest, runs sync and requires exit 0.
func (e fragPortEnv) sync(t *testing.T, manifest string) {
	t.Helper()
	WriteFile(t, filepath.Join(e.project, "ai-specs", "ai-specs.toml"), manifest)
	result := RunWith(t, e.project, Options{Home: e.home}, "sync")
	if result.Code != 0 {
		t.Fatalf("sync exit = %d, want 0:\n%s", result.Code, result.Output())
	}
}

// agents returns AGENTS.md, or "" when sync did not write it.
func (e fragPortEnv) agents(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(e.project, "AGENTS.md"))
	if err != nil {
		return ""
	}
	return string(data)
}

// fragPortSection returns the body of one "## <title>" section, or "".
func fragPortSection(agents, title string) string {
	marker := "## " + title + "\n"
	start := strings.Index(agents, marker)
	if start < 0 {
		return ""
	}
	tail := agents[start+len(marker):]
	if end := strings.Index(tail, "\n## "); end >= 0 {
		return tail[:end]
	}
	return tail
}

func fragPortWant(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("missing %q in:\n%s", want, got)
	}
}

func fragPortNot(t *testing.T, got, bad string) {
	t.Helper()
	if strings.Contains(got, bad) {
		t.Errorf("unexpected %q in:\n%s", bad, got)
	}
}

func fragPortBefore(t *testing.T, section, first, second string) {
	t.Helper()
	i, j := strings.Index(section, first), strings.Index(section, second)
	if i < 0 || j < 0 || i >= j {
		t.Errorf("want %q before %q (indexes %d, %d) in:\n%s", first, second, i, j, section)
	}
}

// --- {config.KEY} substitution ------------------------------------------------

func TestFragPortSubstituteConfig(t *testing.T) {
	cases := []struct {
		name    string
		text    string
		key     string
		value   string
		want    string
		notWant string
	}{
		{
			name: "known key resolves", text: "Do not push to `{config.integration_branch}` without a PR.",
			key: "integration_branch", value: "development",
			want: "Do not push to `development` without a PR.",
		},
		{
			name: "artifact store enum value resolves", text: "Default artifact store: `{config.artifact_store_default}`.",
			key: "artifact_store_default", value: "both",
			want: "Default artifact store: `both`.", notWant: "{config.artifact_store_default}",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := fragPortNew(t)
			env.seed(t, "sub-recipe", fragPortRecipe("sub-recipe", fragPortFrag{"workflow_rules", []string{tc.text}}))
			env.sync(t, "[project]\nname = 'sub'\n\n[agents]\nenabled = ['claude']\n\n"+
				"[recipes.sub-recipe]\nenabled = true\n[recipes.sub-recipe.config]\n"+
				tc.key+" = "+strconv.Quote(tc.value)+"\n")
			section := fragPortSection(env.agents(t), "Workflow Rules")
			fragPortWant(t, section, tc.want)
			if tc.notWant != "" {
				fragPortNot(t, section, tc.notWant)
			}
		})
	}
}

func TestFragPortEmptyFragmentTextKeepsSyncGreen(t *testing.T) {
	env := fragPortNew(t)
	env.seed(t, "sub-recipe", fragPortRecipe("sub-recipe", fragPortFrag{"workflow_rules", []string{""}}))
	env.sync(t, "[project]\nname = 'sub'\n\n[agents]\nenabled = ['claude']\n\n[recipes.sub-recipe]\nenabled = true\n")
	fragPortWant(t, env.agents(t), "## Workflow Rules")
}

// --- fragment collection ------------------------------------------------------

func TestFragPortEnabledOrderDecidesFragmentOrder(t *testing.T) {
	for _, order := range [][2]string{{"wf", "tdd"}, {"tdd", "wf"}} {
		t.Run(order[0]+"-then-"+order[1], func(t *testing.T) {
			env := fragPortNew(t)
			for _, id := range []string{"wf", "tdd"} {
				env.seed(t, id, fragPortRecipe(id, fragPortFrag{"workflow_rules", []string{strings.ToUpper(id) + " rule."}}))
			}
			env.sync(t, fragPortHead+
				"[recipes."+order[0]+"]\nenabled = true\n\n[recipes."+order[1]+"]\nenabled = true\n")
			section := fragPortSection(env.agents(t), "Workflow Rules")
			fragPortBefore(t, section, strings.ToUpper(order[0])+" rule.", strings.ToUpper(order[1])+" rule.")
		})
	}
}

func TestFragPortRecipesWithoutFragmentsRenderNoWorkflowSection(t *testing.T) {
	const enabled = fragPortHead + "[recipes.recipe-a]\nenabled = true\n"
	cases := []struct {
		name     string
		recipe   string
		manifest string
	}{
		{"no provides.brief key", fragPortRecipe("recipe-a"), enabled},
		{"empty provides.brief table", fragPortRecipe("recipe-a") + "\n[provides.brief]\n", enabled},
		{"disabled recipe", fragPortRecipe("recipe-a", fragPortFrag{"workflow_rules", []string{"X"}}),
			fragPortHead + "[recipes.recipe-a]\nenabled = false\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := fragPortNew(t)
			env.seed(t, "recipe-a", tc.recipe)
			env.sync(t, tc.manifest)
			if got := fragPortSection(env.agents(t), "Workflow Rules"); got != "" {
				t.Errorf("Workflow Rules = %q, want empty", got)
			}
		})
	}
}

func TestFragPortDisabledRecipeFragmentsAreExcluded(t *testing.T) {
	env := fragPortNew(t)
	env.seed(t, "recipe-a", fragPortRecipe("recipe-a", fragPortFrag{"workflow_rules", []string{"A rule."}}))
	env.seed(t, "recipe-b", fragPortRecipe("recipe-b", fragPortFrag{"workflow_rules", []string{"B rule."}}))
	env.sync(t, fragPortHead+"[recipes.recipe-a]\nenabled = true\n\n[recipes.recipe-b]\nenabled = false\n")
	section := fragPortSection(env.agents(t), "Workflow Rules")
	fragPortWant(t, section, "A rule.")
	fragPortNot(t, section, "B rule.")
}

func TestFragPortUndeclaredSectionIsNotRendered(t *testing.T) {
	env := fragPortNew(t)
	env.seed(t, "recipe-a", fragPortRecipe("recipe-a", fragPortFrag{"workflow_rules", []string{"WF."}}))
	env.sync(t, fragPortHead+"[recipes.recipe-a]\nenabled = true\n")
	if got := fragPortSection(env.agents(t), "Context Sources"); got != "" {
		t.Errorf("Context Sources = %q, want empty", got)
	}
}

// --- section merge ------------------------------------------------------------

// fragPortMerge seeds recipe "wf" with frags, syncs with brief spliced before the
// recipe table, and returns AGENTS.md. A nil frags builds a recipe without fragments.
func fragPortMerge(t *testing.T, env fragPortEnv, frags []fragPortFrag, brief string) string {
	t.Helper()
	env.seed(t, "wf", fragPortRecipe("wf", frags...))
	env.sync(t, fragPortHead+brief+"\n[recipes.wf]\nenabled = true\n")
	return env.agents(t)
}

func TestFragPortAppendDefaultRecipeBeforeManifest(t *testing.T) {
	agents := fragPortMerge(t, fragPortNew(t),
		[]fragPortFrag{{"workflow_rules", []string{"Recipe rule."}}},
		"[brief]\nworkflow_rules = ['Manifest rule.']\n")
	fragPortBefore(t, fragPortSection(agents, "Workflow Rules"), "Recipe rule.", "Manifest rule.")
}

func TestFragPortAppendOtherSections(t *testing.T) {
	for _, tc := range []struct{ key, title, recipe, manifest string }{
		{"context_sources", "Context Sources", "Recipe ctx.", "Manifest ctx."},
		{"conflict_policy", "Conflict Policy", "Recipe policy.", "Manifest policy."},
		{"useful_commands", "Useful Commands", "Recipe cmd.", "Manifest cmd."},
	} {
		t.Run(tc.key, func(t *testing.T) {
			agents := fragPortMerge(t, fragPortNew(t),
				[]fragPortFrag{{tc.key, []string{tc.recipe}}},
				"[brief]\n"+tc.key+" = ['"+tc.manifest+"']\n")
			section := fragPortSection(agents, tc.title)
			fragPortWant(t, section, tc.recipe)
			fragPortWant(t, section, tc.manifest)
		})
	}
}

func TestFragPortManifestProseIsNeverSubstituted(t *testing.T) {
	agents := fragPortMerge(t, fragPortNew(t),
		[]fragPortFrag{{"workflow_rules", []string{"Recipe filler."}}},
		"[brief]\nworkflow_rules = ['Check {config.test_command}']\n")
	fragPortWant(t, agents, "Check {config.test_command}")
}

func TestFragPortEmptyManifestBriefIsPopulatedByRecipeFragments(t *testing.T) {
	agents := fragPortMerge(t, fragPortNew(t),
		[]fragPortFrag{{"workflow_rules", []string{"Create a worktree.", "Do not merge directly."}}}, "")
	fragPortWant(t, agents, "Create a worktree.")
	fragPortWant(t, agents, "Do not merge directly.")
}

func TestFragPortRecipeWithoutFragmentsKeepsManifestRule(t *testing.T) {
	agents := fragPortMerge(t, fragPortNew(t), nil, "[brief]\nworkflow_rules = ['Static rule.']\n")
	fragPortWant(t, agents, "Static rule.")
}

func TestFragPortCollectionIsIdempotent(t *testing.T) {
	env := fragPortNew(t)
	fragPortMerge(t, env, []fragPortFrag{{"workflow_rules", []string{"Recipe rule."}}},
		"[brief]\nworkflow_rules = ['Manifest rule.']\n")
	first := ReadFile(t, filepath.Join(env.project, "AGENTS.md"))
	if result := RunWith(t, env.project, Options{Home: env.home}, "sync"); result.Code != 0 {
		t.Fatalf("second sync exit = %d, want 0:\n%s", result.Code, result.Output())
	}
	if second := ReadFile(t, filepath.Join(env.project, "AGENTS.md")); first != second {
		t.Errorf("AGENTS.md changed on the second sync:\n--- first\n%s\n--- second\n%s", first, second)
	}
}

func TestFragPortExactTextDedupRecipeVsManifest(t *testing.T) {
	agents := fragPortMerge(t, fragPortNew(t),
		[]fragPortFrag{{"workflow_rules", []string{"Create a worktree."}}},
		"[brief]\nworkflow_rules = ['Create a worktree.']\n")
	if n := strings.Count(fragPortSection(agents, "Workflow Rules"), "Create a worktree."); n != 1 {
		t.Errorf("duplicate text rendered %d times, want 1:\n%s", n, agents)
	}
}

func TestFragPortNoSectionHeaderWithoutBullets(t *testing.T) {
	env := fragPortNew(t)
	env.sync(t, "[project]\nname = 'p'\n\n[agents]\nenabled = ['claude']\n")
	fragPortNot(t, env.agents(t), "## Workflow Rules")
}
