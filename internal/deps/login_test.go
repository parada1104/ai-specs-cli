package deps

import (
	"os"
	"path/filepath"
	"testing"

	"ai-specs.dev/ai-specs/internal/schema"
)

func stubTool(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestCheckLogin(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
	for _, tc := range []struct {
		name, binary, body string
		want               LoginState
	}{
		{"gh token", "gh", "echo secret", LoggedIn},
		{"gh none", "gh", "exit 1", LoggedOut},
		{"glab token", "glab", `case "$*" in *"get host") echo gitlab.com;; *token*) echo secret;; esac`, LoggedIn},
		{"glab none", "glab", `case "$*" in *"get host") echo gitlab.com;; esac`, LoggedOut},
		{"glab keyring", "glab", `case "$*" in *"get host") echo gitlab.com;; *use_keyring*) echo true;; esac`, LoginUnknown},
		{"glab broken", "glab", "exit 1", LoginUnknown},
		{"jq has no login", "jq", "exit 1", LoginNone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stubTool(t, dir, tc.binary, tc.body)
			if got := CheckLogin(tc.binary, t.TempDir()); got != tc.want {
				t.Errorf("CheckLogin = %v, want %v", got, tc.want)
			}
		})
	}
}

// glab talks to the host of origin, so a login elsewhere does not count.
func TestCheckLoginGlabFollowsOrigin(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
	stubTool(t, dir, "glab", `case "$*" in *"get host") echo gitlab.com;; *"token --host gitlab.com") echo secret;; esac`)
	stubTool(t, dir, "git", `cat "$PWD/origin" 2>/dev/null || exit 2`)
	stubTool(t, dir, "ssh", `case "$*" in "-G work-gl") echo "user git"; echo "hostname gitlab.com";; "-G port-gl") echo "hostname altssh.gitlab.com";; *) echo "hostname $2";; esac`)
	for origin, want := range map[string]LoginState{
		"":                                     LoggedIn, // no origin: glab's default host
		"git@gitlab.com:acme/app.git":          LoggedIn,
		"https://git.example.com/acme/app":     LoggedOut,
		"ssh://git@git.example.com:22/a/b.git": LoggedOut,
		"git@work-gl:acme/app.git":             LoggedIn, // an SSH alias of gitlab.com
		"git@port-gl:acme/app.git":             LoggedIn, // SSH over 443
		"git@other-gl:acme/app.git":            LoggedOut,
	} {
		root := t.TempDir()
		if origin != "" {
			if err := os.WriteFile(filepath.Join(root, "origin"), []byte(origin+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if got := CheckLogin("glab", root); got != want {
			t.Errorf("origin %q: CheckLogin = %v, want %v", origin, got, want)
		}
	}
}

// The catalog's own recipe declares Docker, only where ai-specs runs the container.
func TestGatewayRecipeDeclaresDocker(t *testing.T) {
	recipe, err := schema.LoadRecipeToml("../../catalog/recipes/mcp-gateway/recipe.toml")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		values map[string]any
		want   bool
	}{
		{nil, true},
		{map[string]any{"runtime": "container"}, true},
		{map[string]any{"runtime": "local"}, false},
		{map[string]any{"runtime": "remote"}, false},
	} {
		got := false
		for _, dep := range recipe.CliDepsFor(tc.values) {
			got = got || (dep.Binary == "docker" && dep.Required)
		}
		if got != tc.want {
			t.Errorf("%v: docker declared = %v, want %v", tc.values, got, tc.want)
		}
	}
}

func TestProjectNeedsDedupesByToolAndKeepsTheStrictest(t *testing.T) {
	dir, root, home := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
	stubTool(t, dir, "sometool", "echo 1.5.0")
	writeManifest(t, root, "[recipes.a]\nenabled = true\n[recipes.b]\nenabled = true\n")
	for id, minimum := range map[string]string{"a": "1.0.0", "b": "2.0.0"} {
		writeCatalogRecipe(t, home, id, catalogRecipe(id, "\n[[deps.cli]]\nbinary = \"sometool\"\npurpose = \"p\"\nrequired = true\n"+
			"version_check = \"sometool --version\"\nmin_version = \""+minimum+"\"\n"))
	}
	needs := ProjectNeeds(root, home, nil)
	if len(needs) != 1 || needs[0].State != StateTooOld || len(needs[0].Recipes) != 2 || needs[0].Dep.MinVersion != "2.0.0" {
		t.Errorf("needs = %+v", needs)
	}
}

func TestWhenConfigList(t *testing.T) {
	dir := t.TempDir()
	writeCatalogRecipe(t, dir, "gw", catalogRecipe("gw", `
[config.mode]
required = false
type = "string"
default = "endpoint"

[config.runtime]
required = false
type = "string"

[[deps.cli]]
binary = "docker"
purpose = "p"
required = true
when_config = { mode = "managed", runtime = ["", "container"] }
`))
	recipe, err := ReadCatalogRecipe(dir, "gw")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		values map[string]any
		want   int
	}{
		{nil, 0},
		{map[string]any{"mode": "managed"}, 1},
		{map[string]any{"mode": "managed", "runtime": ""}, 1},
		{map[string]any{"mode": "managed", "runtime": "container"}, 1},
		{map[string]any{"mode": "managed", "runtime": "local"}, 0},
	} {
		if got := len(recipe.CliDepsFor(tc.values)); got != tc.want {
			t.Errorf("CliDepsFor(%v) = %d deps, want %d", tc.values, got, tc.want)
		}
	}
}
