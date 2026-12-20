package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/lock"
)

func TestRecipeFilesListAndReset(t *testing.T) {
	home := t.TempDir()
	project := t.TempDir()
	recipeDir := filepath.Join(home, "catalog", "recipes", "rf-demo")
	if err := os.MkdirAll(filepath.Join(recipeDir, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	recipeTOML := `
[recipe]
id = "rf-demo"
name = "RF Demo"
description = "demo"
version = "1.0.0"

[config.provider]
required = false
type = "string"
default = "one"
enum = ["one", "two"]

[[provides.user_files]]
source = "templates/a.md"
target = "ai-specs/recipes/rf-demo/templates/a.md"
description = "Alpha file"
when_config = { provider = "one" }

[[provides.user_files]]
source = "templates/b.md"
target = "ai-specs/recipes/rf-demo/templates/b.md"
description = "Beta file"
when_config = { provider = "one" }

[[provides.user_files]]
source = "templates/c.md"
target = "ai-specs/recipes/rf-demo/templates/c.md"
description = "Inactive file"
when_config = { provider = "two" }

[[provides.user_files]]
source = "templates/d.md"
target = "ai-specs/recipes/rf-demo/templates/d.md"
description = "Untracked file"
when_config = { provider = "one" }
`
	if err := os.WriteFile(filepath.Join(recipeDir, "recipe.toml"), []byte(recipeTOML), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"a.md": "default A\n",
		"b.md": "default B\n",
		"c.md": "default C\n",
		"d.md": "default D\n",
	} {
		if err := os.WriteFile(filepath.Join(recipeDir, "templates", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.MkdirAll(filepath.Join(project, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "[project]\nname = \"rf\"\nsubrepos = []\n[agents]\nenabled = [\"claude\"]\n[recipes.rf-demo]\nenabled = true\n[recipes.rf-demo.config]\nprovider = \"one\"\n"
	if err := os.WriteFile(filepath.Join(project, "ai-specs", "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	// Seed: a=current, b=modified, c=missing (inactive), d=untracked divergent.
	tplDir := filepath.Join(project, "ai-specs/recipes/rf-demo/templates")
	if err := os.MkdirAll(tplDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(tplDir, "a.md"), []byte("default A\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tplDir, "b.md"), []byte("custom B\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tplDir, "d.md"), []byte("custom D\n"), 0o644)
	lockPath := filepath.Join(project, "ai-specs", ".ai-specs.lock")
	lk := lock.NewLock()
	lk.Managed["ai-specs/recipes/rf-demo/templates/a.md"] = map[string]any{
		"sha256": lock.Sha256Bytes([]byte("default A\n")),
		"recipe": "rf-demo", "source": "templates/a.md", "kind": "user-file",
	}
	lk.Managed["ai-specs/recipes/rf-demo/templates/b.md"] = map[string]any{
		"sha256": lock.Sha256Bytes([]byte("default B\n")),
		"recipe": "rf-demo", "source": "templates/b.md", "kind": "user-file",
	}
	if err := lock.WriteLock(lockPath, lk); err != nil {
		t.Fatal(err)
	}

	// 1. List shows active/inactive and all four states.
	var out, errW bytes.Buffer
	if rc := runRecipeFiles([]string{"rf-demo", "--root", project}, home, "", &out, &errW); rc != 0 {
		t.Fatalf("list rc=%d stderr=%s", rc, errW.String())
	}
	got := out.String()
	for _, want := range []string{
		"[active  ]  [current  ]  rf-demo         ai-specs/recipes/rf-demo/templates/a.md",
		"[active  ]  [modified ]  rf-demo         ai-specs/recipes/rf-demo/templates/b.md",
		"[inactive]  [missing  ]  rf-demo         ai-specs/recipes/rf-demo/templates/c.md",
		"[active  ]  [untracked]  rf-demo         ai-specs/recipes/rf-demo/templates/d.md",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("list output missing %q:\n%s", want, got)
		}
	}

	// 2. Reset --file b.md backs up custom B and restores default B.
	out.Reset()
	errW.Reset()
	if rc := runRecipeFiles([]string{"--reset", "rf-demo", "--file", "b.md", "--root", project}, home, "", &out, &errW); rc != 0 {
		t.Fatalf("reset b.md rc=%d stderr=%s", rc, errW.String())
	}
	if !strings.Contains(out.String(), "backup saved at ") {
		t.Fatalf("expected backup path in stdout:\n%s", out.String())
	}
	backupLine := ""
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.Contains(line, "backup saved at ") {
			backupLine = strings.TrimSpace(strings.SplitN(line, "backup saved at ", 2)[1])
		}
	}
	if bData, err := os.ReadFile(backupLine); err != nil || string(bData) != "custom B\n" {
		t.Fatalf("backup %q = %q (err=%v), want custom B", backupLine, bData, err)
	}
	if bNow, _ := os.ReadFile(filepath.Join(tplDir, "b.md")); string(bNow) != "default B\n" {
		t.Fatalf("b.md after reset = %q, want default B", bNow)
	}
	// Untracked d.md untouched by single-file reset.
	if dNow, _ := os.ReadFile(filepath.Join(tplDir, "d.md")); string(dNow) != "custom D\n" {
		t.Fatalf("d.md changed by single-file reset: %q", dNow)
	}

	// 3. Reset all backs up untracked divergent d.md and restores default D.
	out.Reset()
	errW.Reset()
	if rc := runRecipeFiles([]string{"--reset", "rf-demo", "--root", project}, home, "", &out, &errW); rc != 0 {
		t.Fatalf("reset all rc=%d stderr=%s", rc, errW.String())
	}
	if !strings.Contains(out.String(), "backup saved at ") {
		t.Fatalf("expected backup for untracked divergent d.md:\n%s", out.String())
	}
	if dNow, _ := os.ReadFile(filepath.Join(tplDir, "d.md")); string(dNow) != "default D\n" {
		t.Fatalf("d.md after reset all = %q, want default D", dNow)
	}
	lkAfter, _ := lock.LoadLock(lockPath)
	if rec := lkAfter.Managed["ai-specs/recipes/rf-demo/templates/d.md"]; rec["kind"] != "user-file" || rec["sha256"] != lock.Sha256Bytes([]byte("default D\n")) {
		t.Fatalf("d.md lock record after reset = %#v", rec)
	}
}
