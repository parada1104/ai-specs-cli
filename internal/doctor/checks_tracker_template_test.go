package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDoctorTrackerItemTemplate(t *testing.T) {
	t.Run("silent when unset or empty or disabled", func(t *testing.T) {
		for name, manifest := range map[string]string{
			"unset":    "[recipes.tracker-flow]\nenabled = true\n",
			"empty":    "[recipes.tracker-flow]\nenabled = true\n[recipes.tracker-flow.config]\nitem_template = \"\"\n",
			"disabled": "[recipes.tracker-flow]\nenabled = false\n[recipes.tracker-flow.config]\nitem_template = \"missing.md\"\n",
		} {
			t.Run(name, func(t *testing.T) {
				root := t.TempDir()
				writeManifest(t, root, manifest)
				d := New(root, t.TempDir())
				d.checkTrackerItemTemplate()
				if len(d.Checks) != 0 {
					t.Fatalf("expected no checks, got %+v", d.Checks)
				}
			})
		}
	})

	t.Run("ok for valid regular file relative and absolute", func(t *testing.T) {
		root := t.TempDir()
		tpl := filepath.Join(root, "docs", "item.md")
		writeFile(t, tpl, "# Item\n")
		for name, val := range map[string]string{
			"relative": "docs/item.md",
			"absolute": tpl,
		} {
			t.Run(name, func(t *testing.T) {
				writeManifest(t, root, "[recipes.tracker-flow]\nenabled = true\n[recipes.tracker-flow.config]\nitem_template = \""+val+"\"\n")
				d := New(root, t.TempDir())
				d.checkTrackerItemTemplate()
				if len(d.Checks) != 1 || d.Checks[0].Severity != OK || d.Checks[0].Name != "item-template" {
					t.Fatalf("checks = %+v, want single OK item-template", d.Checks)
				}
			})
		}
	})

	t.Run("warns on missing, directory, parent segment, absolute escape, and symlink escape", func(t *testing.T) {
		root := t.TempDir()
		outside := t.TempDir()
		outsideFile := filepath.Join(outside, "outside.md")
		writeFile(t, outsideFile, "# Outside\n")
		if err := os.MkdirAll(filepath.Join(root, "dir"), 0o755); err != nil {
			t.Fatal(err)
		}
		linkDir := filepath.Join(root, "sublink")
		if err := os.Symlink(outside, linkDir); err != nil {
			t.Fatal(err)
		}
		cases := map[string]string{
			"missing":          "missing.md",
			"directory":        "dir",
			"parent segment":   "sublink/../outside.md",
			"relative escape":  "../outside.md",
			"absolute escape":  outsideFile,
			"symlink escaping": "sublink/outside.md",
		}
		for name, val := range cases {
			t.Run(name, func(t *testing.T) {
				writeManifest(t, root, "[recipes.tracker-flow]\nenabled = true\n[recipes.tracker-flow.config]\nitem_template = \""+val+"\"\n")
				d := New(root, t.TempDir())
				d.checkTrackerItemTemplate()
				if len(d.Checks) != 1 || d.Checks[0].Severity != WARN || d.Checks[0].Name != "item-template" {
					t.Fatalf("checks = %+v, want single WARN item-template", d.Checks)
				}
			})
		}
	})
}

func TestDoctorWarnsOnUnmigratedJinnaRecipe(t *testing.T) {
	t.Run("warns when present", func(t *testing.T) {
		root := t.TempDir()
		writeManifest(t, root, "[recipes.jinna-mcp-recipe]\nenabled = true\n")
		d := New(root, t.TempDir())
		d.checkUnmigratedJinnaRecipe()
		if len(d.Checks) != 1 || d.Checks[0].Severity != WARN || d.Checks[0].Name != "jinna-mcp-recipe" {
			t.Fatalf("checks = %+v, want single WARN jinna-mcp-recipe", d.Checks)
		}
		if !strings.Contains(d.Checks[0].Guidance, "ai-specs sync") {
			t.Errorf("guidance = %q, want mention of ai-specs sync", d.Checks[0].Guidance)
		}
	})

	t.Run("silent when absent", func(t *testing.T) {
		root := t.TempDir()
		writeManifest(t, root, "[recipes.tracker-flow]\nenabled = true\n[recipes.tracker-flow.config]\nprovider = \"jinna\"\n")
		d := New(root, t.TempDir())
		d.checkUnmigratedJinnaRecipe()
		if len(d.Checks) != 0 {
			t.Fatalf("expected no checks, got %+v", d.Checks)
		}
	})
}
