package testcmd

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

func parse(t *testing.T, src string) *toml.Table {
	t.Helper()
	table, err := toml.Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return table
}

func TestResolveRootStringAndPerSubrepoTable(t *testing.T) {
	got, err := Resolve(parse(t, `
[project]
subrepos = ["web", "api"]
test_command = "./tests/validate.sh"

[project.test_commands]
"api" = ["go test ./...", "golangci-lint run"]
"web" = "npm test"
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []Command{
		{Scope: ".", Cmd: "./tests/validate.sh"},
		{Scope: "web", Cmd: "npm test"},
		{Scope: "api", Cmd: "go test ./..."},
		{Scope: "api", Cmd: "golangci-lint run"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
}

func TestResolvePolyglotRootArray(t *testing.T) {
	got, err := Resolve(parse(t, "[project]\ntest_command = [\"go test ./...\", \"npm test\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Command{{Scope: ".", Cmd: "go test ./..."}, {Scope: ".", Cmd: "npm test"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

func TestResolveNothingDeclared(t *testing.T) {
	for _, src := range []string{"", "[project]\nname = \"x\"\n"} {
		m := parse(t, src)
		got, err := Resolve(m)
		if err != nil || len(got) != 0 || Declared(m) {
			t.Fatalf("%q: got %v err %v declared %v", src, got, err, Declared(m))
		}
	}
}

func TestResolveErrors(t *testing.T) {
	cases := map[string]string{
		"[project]\ntest_command = 3\n":                                               "[project].test_command must be a string or an array of strings",
		"[project]\ntest_command = \"  \"\n":                                          "[project].test_command must not be empty",
		"[project]\ntest_command = [\"ok\", 1]\n":                                     "[project].test_command must be a string or an array of strings",
		"[project]\ntest_commands = \"x\"\n":                                          "[project].test_commands must be a table",
		"[project]\nsubrepos = [\"web\"]\n[project.test_commands]\n\"api\" = \"x\"\n": "[project].test_commands.api is not a declared subrepo",
	}
	for src, want := range cases {
		m := parse(t, src)
		if _, err := Resolve(m); err == nil || err.Error() != want {
			t.Errorf("%q: err %v, want %q", src, err, want)
		}
		if !Declared(m) {
			t.Errorf("%q: Declared false", src)
		}
	}
}

func TestResolveAtReadsGoverningManifest(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ai-specs", "ai-specs.toml"), []byte("[project]\ntest_command = \"make test\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveAt(root)
	if err != nil || len(got) != 1 || got[0].Cmd != "make test" {
		t.Fatalf("got %v err %v", got, err)
	}
	if _, err := ResolveAt(t.TempDir()); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing manifest err %v", err)
	}
}
