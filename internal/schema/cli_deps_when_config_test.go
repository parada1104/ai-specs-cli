package schema

import (
	"reflect"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

// [[deps.cli]] `when_config` gates a dependency on the effective config: the
// dep is in force only when every listed key equals the listed value.

const whenConfigProviderBody = `
[config.provider]
required = false
type = "string"
default = "github"
enum = ["github", "gitlab", "bitbucket"]
validation.regex = '^(github|gitlab|bitbucket)$'

[[deps.cli]]
binary = "gh"
purpose = "GitHub"
when_config = { provider = "github" }

[[deps.cli]]
binary = "glab"
purpose = "GitLab"
when_config = { provider = "gitlab" }

[[deps.cli]]
binary = "jq"
purpose = "JSON"
`

func TestCliDepWhenConfigParsesIntoTheDep(t *testing.T) {
	recipe, err := validateRecipeSrc(t, whenConfigProviderBody)
	if err != nil {
		t.Fatalf("recipe with when_config must validate: %v", err)
	}
	if got := recipe.CliDeps[0].WhenConfig; !reflect.DeepEqual(got, map[string]string{"provider": "github"}) {
		t.Errorf("gh WhenConfig = %v, want provider=github", got)
	}
	if got := recipe.CliDeps[2].WhenConfig; len(got) != 0 {
		t.Errorf("unconditional jq WhenConfig = %v, want empty", got)
	}
}

func TestCliDepWhenConfigRejectsNonStringValue(t *testing.T) {
	_, err := validateRecipeSrc(t, "[config.provider]\nrequired = false\ndefault = \"github\"\n\n"+
		"[[deps.cli]]\nbinary = \"gh\"\npurpose = \"p\"\nwhen_config = { provider = 5 }\n")
	want := "[deps.cli][0].when_config.provider: expected string, got int"
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestCliDepWhenConfigRejectsUndeclaredKey(t *testing.T) {
	_, err := validateRecipeSrc(t, "[[deps.cli]]\nbinary = \"gh\"\npurpose = \"p\"\n"+
		"when_config = { provider = \"github\" }\n")
	want := "[deps.cli][0].when_config: key 'provider' is not a declared [config] field"
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

// Without a config value the field default decides which deps are in force.
func TestCliDepsForFiltersByEffectiveConfigAndDefaults(t *testing.T) {
	recipe, err := validateRecipeSrc(t, whenConfigProviderBody)
	if err != nil {
		t.Fatal(err)
	}
	binaries := func(deps []*CliDep) []string {
		out := []string{}
		for _, d := range deps {
			out = append(out, d.Binary)
		}
		return out
	}
	cases := []struct {
		name   string
		values map[string]any
		want   []string
	}{
		{"default provider github", nil, []string{"gh", "jq"}},
		{"explicit gitlab", map[string]any{"provider": "gitlab"}, []string{"glab", "jq"}},
		{"explicit bitbucket keeps only unconditional", map[string]any{"provider": "bitbucket"}, []string{"jq"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := binaries(recipe.CliDepsFor(tc.values)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("CliDepsFor = %v, want %v", got, tc.want)
			}
		})
	}
}

// The golden projection must not change for recipes without when_config.
func TestCliDepWhenConfigAbsentFromProjectionWhenUnused(t *testing.T) {
	tbl, err := toml.Parse([]byte(validationHeader + "[[deps.cli]]\nbinary = \"gh\"\npurpose = \"p\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := ValidateRecipeToml(tbl, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := projRecipe(recipe)["cli_deps"].([]any)[0].(map[string]any)["when_config"]; ok {
		t.Error("projection must omit when_config for unconditional deps")
	}
}
