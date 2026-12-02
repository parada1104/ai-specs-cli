package schema

import (
	"errors"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

const validationHeader = "[recipe]\nid = \"x\"\nname = \"N\"\ndescription = \"D\"\nversion = \"1.0\"\n\n"

// validateRecipeSrc parses a recipe.toml source and validates it with no recipe dir.
func validateRecipeSrc(t *testing.T, body string) (*Recipe, error) {
	t.Helper()
	tbl, err := toml.Parse([]byte(validationHeader + body))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return ValidateRecipeToml(tbl, "")
}

func TestValidateRecipeRejectsInvalidInput(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"regex not a string", "[config.f]\nrequired = true\nvalidation.regex = 5\n",
			".config.f.validation.regex: expected string, got int"},
		{"regex does not compile in RE2", "[config.f]\nrequired = true\nvalidation.regex = \"(?=a)\"\n",
			".config.f.validation.regex: invalid regular expression: error parsing regexp: invalid or unsupported Perl syntax: `(?=`"},
		{"regex unbalanced", "[config.f]\nrequired = true\nvalidation.regex = \"[\"\n",
			".config.f.validation.regex: invalid regular expression: error parsing regexp: missing closing ]: `[`"},
		{"capability missing id", "[[capabilities]]\nfoo = \"bar\"\n",
			".capabilities[0]: missing or invalid required field 'id'"},
		{"capability empty id", "[[capabilities]]\nid = \"  \"\n",
			".capabilities[0]: missing or invalid required field 'id'"},
		{"capability duplicate id", "[[capabilities]]\nid = \"a-b\"\n\n[[capabilities]]\nid = \"a-b\"\n",
			".capabilities[1]: duplicate capability id 'a-b'"},
		{"capability not kebab-case", "[[capabilities]]\nid = \"Tracker_One\"\n",
			".capabilities[0]: capability id 'Tracker_One' must be kebab-case"},
		{"capability trailing hyphen", "[[capabilities]]\nid = \"tracker-\"\n",
			".capabilities[0]: capability id 'tracker-' must be kebab-case"},
		{"brief text not a string", "[[provides.brief.runtime_flow]]\nkey = \"k\"\ntext = 5\n",
			"[provides.brief].runtime_flow[0]: field 'text' must be a string, got int"},
		{"brief key not a string", "[[provides.brief.runtime_flow]]\nkey = 5\ntext = \"t\"\n",
			"[provides.brief].runtime_flow[0]: field 'key' must be a string, got int"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recipe, err := validateRecipeSrc(t, tc.body)
			if err == nil {
				t.Fatalf("expected error %q, got recipe %+v", tc.want, recipe)
			}
			var verr *ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("error %T is not a *ValidationError", err)
			}
			if err.Error() != tc.want {
				t.Fatalf("error = %q, want %q", err.Error(), tc.want)
			}
		})
	}
}

// Previously accepted input keeps loading: trimmed ids, valid regex, null key.
func TestValidateRecipeKeepsValidInput(t *testing.T) {
	recipe, err := validateRecipeSrc(t, "[config.f]\nrequired = true\nvalidation.regex = \"^[0-9a-f]{24}$\"\n\n"+
		"[[capabilities]]\nid = \"  tracker  \"\n\n[[capabilities]]\nid = \"canonical-memory2\"\n\n"+
		"[[provides.brief.runtime_flow]]\nkey = \"k\"\ntext = \"t\"\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := recipe.ConfigSchema.Fields["f"].Validation["regex"]; got != "^[0-9a-f]{24}$" {
		t.Fatalf("regex = %v", got)
	}
	if len(recipe.Capabilities) != 2 || recipe.Capabilities[0].ID != "tracker" || recipe.Capabilities[1].ID != "canonical-memory2" {
		t.Fatalf("capabilities = %+v", recipe.Capabilities)
	}
}
