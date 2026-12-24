package config

import (
	"os"
	"testing"
)

func TestMigrateProductExclude(t *testing.T) {
	const recipe = "[recipes.plan-build-flow.config]\nmode = \"odd\"\n"
	cases := []struct {
		name, manifest, status, want string
	}{
		{"moves the list under [project]",
			"[project]\nname = \"a\"\n\n" + recipe + "product_exclude = [\"docs/**\", 'a\"b']\n", "migrated",
			"[project]\nname = \"a\"\nproduct_exclude = [\"docs/**\", \"a\\\"b\"]\n\n" + recipe + "product_exclude = [\"docs/**\", 'a\"b']\n"},
		{"the project's own value wins",
			"[project]\nproduct_exclude = [\"x/**\"]\n\n" + recipe + "product_exclude = [\"docs/**\"]\n", "", ""},
		{"a value that is not a list is not moved",
			"[project]\nname = \"a\"\n\n" + recipe + "product_exclude = \"docs/**\"\n", "invalid", ""},
		{"a list with a number is not moved",
			"[project]\nname = \"a\"\n\n" + recipe + "product_exclude = [\"docs/**\", 3]\n", "invalid", ""},
		{"nothing declared", "[project]\nname = \"a\"\n\n" + recipe, "", ""},
		{"no recipe", "[project]\nname = \"a\"\n", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeManifest(t, tc.manifest)
			status, err := MigrateProductExclude(path)
			if err != nil || status != tc.status {
				t.Fatalf("MigrateProductExclude = (%q, %v), want %q", status, err, tc.status)
			}
			want := tc.want
			if want == "" {
				want = tc.manifest
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want {
				t.Fatalf("manifest =\n%s\nwant\n%s", got, want)
			}
		})
	}
}
