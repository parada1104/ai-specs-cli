package shared

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func enclosingProject(t *testing.T, dir string, git bool) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ai-specs", "ai-specs.toml"), []byte("[project]\nname='x'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if git {
		if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
			t.Fatalf("git init: %v\n%s", err, out)
		}
	}
	return dir
}

func TestEnclosingProject(t *testing.T) {
	base := RealPath(t.TempDir())
	outer := enclosingProject(t, filepath.Join(base, "outer"), true)
	enclosed := enclosingProject(t, filepath.Join(outer, "fx", "project"), false)
	own := enclosingProject(t, filepath.Join(outer, "fx", "own"), true)
	plain := filepath.Join(outer, "sub")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct{ root, want string }{
		"owner of its repository":       {outer, ""},
		"enclosed ai-specs project":     {enclosed, outer},
		"nested project with own repo":  {own, ""},
		"subdirectory without manifest": {plain, ""},
		"outside any repository":        {enclosingProject(t, filepath.Join(base, "free"), false), ""},
	} {
		if got := EnclosingProject(tc.root); got != tc.want {
			t.Errorf("%s: EnclosingProject(%s) = %q, want %q", name, tc.root, got, tc.want)
		}
	}
	if got, gitResolved := ResolveTemplateDest(enclosed, ".git/hooks/post-merge"); gitResolved ||
		got != filepath.Join(enclosed, ".git", "hooks", "post-merge") {
		t.Errorf("ResolveTemplateDest(enclosed) = (%q, %v), want the literal path under the project", got, gitResolved)
	}
	if got := WriteTrackerWitness(enclosed, WitnessPayload{}); got.Path != "" || got.Warning == "" {
		t.Errorf("WriteTrackerWitness(enclosed) = %+v, want a warning and no write", got)
	}
}
