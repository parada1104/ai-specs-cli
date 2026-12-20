package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckVCSPrTemplate(t *testing.T) {
	writeConfig := func(t *testing.T, root, cfg string) {
		t.Helper()
		manifest := "[project]\nname = \"vcs-tpl\"\n\n[recipes.vcs-flow]\nenabled = true\n" + cfg
		if err := os.MkdirAll(filepath.Join(root, "ai-specs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "ai-specs", "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("empty or unset emits nothing", func(t *testing.T) {
		for _, cfg := range []string{"", "[recipes.vcs-flow.config]\npr_template = \"\"\n", "[recipes.vcs-flow.config]\npr_template = \"   \"\n"} {
			root, home := t.TempDir(), t.TempDir()
			writeConfig(t, root, cfg)
			d := New(root, home)
			d.checkVCSPrTemplate()
			if len(d.Checks) != 0 {
				t.Fatalf("expected no checks for %q, got %+v", cfg, d.Checks)
			}
		}
	})

	t.Run("disabled vcs-flow emits nothing", func(t *testing.T) {
		root, home := t.TempDir(), t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "ai-specs"), 0o755); err != nil {
			t.Fatal(err)
		}
		manifest := "[project]\nname = \"vcs-tpl\"\n\n[recipes.vcs-flow]\nenabled = false\n[recipes.vcs-flow.config]\npr_template = \"missing.md\"\n"
		if err := os.WriteFile(filepath.Join(root, "ai-specs", "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		d := New(root, home)
		d.checkVCSPrTemplate()
		if len(d.Checks) != 0 {
			t.Fatalf("expected no checks when disabled, got %+v", d.Checks)
		}
	})

	t.Run("valid regular file inside root is OK", func(t *testing.T) {
		root, home := t.TempDir(), t.TempDir()
		tpl := filepath.Join(root, ".github", "PULL_REQUEST_TEMPLATE.md")
		if err := os.MkdirAll(filepath.Dir(tpl), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(tpl, []byte("# PR\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		writeConfig(t, root, "[recipes.vcs-flow.config]\npr_template = \".github/PULL_REQUEST_TEMPLATE.md\"\n")
		d := New(root, home)
		d.checkVCSPrTemplate()
		if len(d.Checks) != 1 || d.Checks[0].Severity != OK || d.Checks[0].Name != "pr-template" {
			t.Fatalf("expected OK pr-template, got %+v", d.Checks)
		}
	})

	t.Run("valid absolute file strictly inside root is OK", func(t *testing.T) {
		root, home := t.TempDir(), t.TempDir()
		tpl := filepath.Join(root, ".github", "PULL_REQUEST_TEMPLATE.md")
		if err := os.MkdirAll(filepath.Dir(tpl), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(tpl, []byte("# PR\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		writeConfig(t, root, "[recipes.vcs-flow.config]\npr_template = \""+filepath.ToSlash(tpl)+"\"\n")
		d := New(root, home)
		d.checkVCSPrTemplate()
		if len(d.Checks) != 1 || d.Checks[0].Severity != OK || d.Checks[0].Name != "pr-template" {
			t.Fatalf("expected OK pr-template for absolute in-root path, got %+v", d.Checks)
		}
	})

	t.Run("missing file is WARN", func(t *testing.T) {
		root, home := t.TempDir(), t.TempDir()
		writeConfig(t, root, "[recipes.vcs-flow.config]\npr_template = \".github/MISSING.md\"\n")
		d := New(root, home)
		d.checkVCSPrTemplate()
		if len(d.Checks) != 1 || d.Checks[0].Severity != WARN || !strings.Contains(d.Checks[0].Message, "does not exist") {
			t.Fatalf("expected missing WARN, got %+v", d.Checks)
		}
	})

	t.Run("directory is WARN", func(t *testing.T) {
		root, home := t.TempDir(), t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, ".github", "templates"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeConfig(t, root, "[recipes.vcs-flow.config]\npr_template = \".github/templates\"\n")
		d := New(root, home)
		d.checkVCSPrTemplate()
		if len(d.Checks) != 1 || d.Checks[0].Severity != WARN || !strings.Contains(d.Checks[0].Message, "not a regular file") {
			t.Fatalf("expected non-regular WARN, got %+v", d.Checks)
		}
	})

	t.Run("relative traversal outside root is WARN", func(t *testing.T) {
		parent := t.TempDir()
		root := filepath.Join(parent, "repo")
		home := t.TempDir()
		if err := os.WriteFile(filepath.Join(parent, "outside.md"), []byte("secret\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		writeConfig(t, root, "[recipes.vcs-flow.config]\npr_template = \"../outside.md\"\n")
		d := New(root, home)
		d.checkVCSPrTemplate()
		if len(d.Checks) != 1 || d.Checks[0].Severity != WARN || !strings.Contains(d.Checks[0].Message, "escapes project root") {
			t.Fatalf("expected escape WARN, got %+v", d.Checks)
		}
	})

	t.Run("absolute path outside root is WARN", func(t *testing.T) {
		outside := t.TempDir()
		ext := filepath.Join(outside, "pr.md")
		if err := os.WriteFile(ext, []byte("outside\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		root, home := t.TempDir(), t.TempDir()
		writeConfig(t, root, "[recipes.vcs-flow.config]\npr_template = \""+filepath.ToSlash(ext)+"\"\n")
		d := New(root, home)
		d.checkVCSPrTemplate()
		if len(d.Checks) != 1 || d.Checks[0].Severity != WARN || !strings.Contains(d.Checks[0].Message, "escapes project root") {
			t.Fatalf("expected absolute escape WARN, got %+v", d.Checks)
		}
	})

	t.Run("symlink escaping root is WARN", func(t *testing.T) {
		outside := t.TempDir()
		ext := filepath.Join(outside, "pr.md")
		if err := os.WriteFile(ext, []byte("outside\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		root, home := t.TempDir(), t.TempDir()
		if err := os.Symlink(ext, filepath.Join(root, "link.md")); err != nil {
			t.Fatal(err)
		}
		writeConfig(t, root, "[recipes.vcs-flow.config]\npr_template = \"link.md\"\n")
		d := New(root, home)
		d.checkVCSPrTemplate()
		if len(d.Checks) != 1 || d.Checks[0].Severity != WARN || !strings.Contains(d.Checks[0].Message, "outside project root") {
			t.Fatalf("expected symlink escape WARN, got %+v", d.Checks)
		}
	})

	t.Run("symlinked project root accepts absolute path inside root", func(t *testing.T) {
		base := t.TempDir()
		realRoot := filepath.Join(base, "real-repo")
		linkRoot := filepath.Join(base, "link-repo")
		tpl := filepath.Join(realRoot, "templates", "pr.md")
		if err := os.MkdirAll(filepath.Dir(tpl), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(tpl, []byte("# PR\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(realRoot, linkRoot); err != nil {
			t.Fatal(err)
		}
		writeConfig(t, realRoot, "[recipes.vcs-flow.config]\npr_template = \""+filepath.ToSlash(filepath.Join(linkRoot, "templates", "pr.md"))+"\"\n")
		d := New(linkRoot, t.TempDir())
		d.checkVCSPrTemplate()
		if len(d.Checks) != 1 || d.Checks[0].Severity != OK || d.Checks[0].Name != "pr-template" {
			t.Fatalf("expected OK pr-template for symlinked project root, got %+v", d.Checks)
		}
	})

	t.Run("relative sublink parent traversal is WARN", func(t *testing.T) {
		parent := t.TempDir()
		outsideDir := filepath.Join(parent, "outside-dir")
		root := filepath.Join(parent, "repo")
		if err := os.MkdirAll(outsideDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(parent, "outside.md"), []byte("secret\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outsideDir, filepath.Join(root, "sublink")); err != nil {
			t.Fatal(err)
		}
		writeConfig(t, root, "[recipes.vcs-flow.config]\npr_template = \"sublink/../outside.md\"\n")
		d := New(root, t.TempDir())
		d.checkVCSPrTemplate()
		if len(d.Checks) != 1 || d.Checks[0].Severity != WARN || !strings.Contains(d.Checks[0].Message, "escapes project root") {
			t.Fatalf("expected escape WARN for sublink/../outside.md, got %+v", d.Checks)
		}
	})

	t.Run("root dot path is WARN", func(t *testing.T) {
		root, home := t.TempDir(), t.TempDir()
		writeConfig(t, root, "[recipes.vcs-flow.config]\npr_template = \".\"\n")
		d := New(root, home)
		d.checkVCSPrTemplate()
		if len(d.Checks) != 1 || d.Checks[0].Severity != WARN || !strings.Contains(d.Checks[0].Message, "escapes project root") {
			t.Fatalf("expected root '.' escape WARN, got %+v", d.Checks)
		}
	})
}
