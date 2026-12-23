package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// depsFixture is a project enabling one recipe that needs mytool (not
// installable) under a PATH holding only the stubs.
func depsFixture(t *testing.T) (root, home, bin string) {
	t.Helper()
	root, home, bin = t.TempDir(), t.TempDir(), t.TempDir()
	write := func(path, body string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "ai-specs", "ai-specs.toml"), "[recipes.demo]\nenabled = true\n")
	write(filepath.Join(home, "catalog", "recipes", "demo", "recipe.toml"),
		"[recipe]\nid = \"demo\"\nname = \"Demo\"\ndescription = \"d\"\nversion = \"1.0.0\"\n\n"+
			"[[deps.cli]]\nbinary = \"mytool\"\npurpose = \"p\"\nrequired = true\ninstall_url = \"https://example.com/mytool\"\n")
	t.Setenv("PATH", bin)
	return root, home, bin
}

func TestDepsListsAndExitsByState(t *testing.T) {
	root, home, bin := depsFixture(t)
	var out, errOut bytes.Buffer
	if code := runDeps([]string{"--root", root}, home, strings.NewReader(""), &out, &errOut); code != 1 {
		t.Fatalf("exit = %d, out %q, err %q", code, out.String(), errOut.String())
	}
	for _, want := range []string{"mytool", "missing", "demo", "you: https://example.com/mytool"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("listing %q lacks %q", out.String(), want)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "mytool"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := runDeps([]string{"--root", root}, home, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("exit = %d, out %q", code, out.String())
	}
}

func TestDepsInstallNeedsATerminalOrYes(t *testing.T) {
	root, home, _ := depsFixture(t)
	var out, errOut bytes.Buffer
	code := runDeps([]string{"install", "--root", root}, home, strings.NewReader(""), &out, &errOut)
	if code != 1 || !strings.Contains(errOut.String(), "nothing installed. Run: ai-specs deps install --yes") {
		t.Fatalf("exit = %d, err %q", code, errOut.String())
	}
	errOut.Reset()
	code = runDeps([]string{"install", "--yes", "--root", root}, home, strings.NewReader(""), &out, &errOut)
	if code != 1 || !strings.Contains(errOut.String(), "mytool: https://example.com/mytool") {
		t.Fatalf("exit = %d, err %q", code, errOut.String())
	}
}
