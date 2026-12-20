package doctor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckCommandsSymlinkValidation(t *testing.T) {
	home := t.TempDir()
	root := t.TempDir()
	writeManifest(t, root, "[agents]\nenabled = [\"claude\", \"cursor\", \"opencode\", \"omp\"]\n")
	d := New(root, home)

	// Missing symlink -> ERROR
	d.checkCommandsSymlink(".claude/commands", filepath.Join(root, ".claude", "commands"))
	if d.Checks[0].Severity != ERROR || d.Checks[0].Message != "missing; run ai-specs sync" {
		t.Fatalf("missing = %+v", d.Checks[0])
	}

	// Real directory -> ERROR (not a symlink)
	d.Checks = nil
	realDir := filepath.Join(root, ".claude", "commands")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	d.checkCommandsSymlink(".claude/commands", realDir)
	if d.Checks[0].Severity != ERROR || d.Checks[0].Message != "not a symlink" {
		t.Fatalf("real dir = %+v", d.Checks[0])
	}
	if err := os.RemoveAll(realDir); err != nil {
		t.Fatal(err)
	}

	// Symlink pointing elsewhere -> ERROR
	d.Checks = nil
	other := t.TempDir()
	if err := os.Symlink(other, realDir); err != nil {
		t.Fatal(err)
	}
	d.checkCommandsSymlink(".claude/commands", realDir)
	if d.Checks[0].Severity != ERROR || d.Checks[0].Message != "symlink points elsewhere" {
		t.Fatalf("wrong target = %+v", d.Checks[0])
	}
	if err := os.Remove(realDir); err != nil {
		t.Fatal(err)
	}

	// Valid symlink to cache merged-commands -> OK
	d.Checks = nil
	merged := d.mergedCommandsDir()
	if err := os.MkdirAll(merged, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(merged, realDir); err != nil {
		t.Fatal(err)
	}
	d.checkCommandsSymlink(".claude/commands", realDir)
	if d.Checks[0].Severity != OK {
		t.Fatalf("valid symlink = %+v", d.Checks[0])
	}

	// OpenCode uses commandsCopy -> validates directory contents
	d.Checks = nil
	ocDir := filepath.Join(root, ".opencode", "commands")
	writeFile(t, filepath.Join(ocDir, "custom.md"), "# custom\n")
	writeFile(t, filepath.Join(root, "ai-specs", "commands", "custom.md"), "# custom\n")
	d.checkAgentOutputs("opencode", platform["opencode"], 0)
	var foundOK bool
	for _, c := range d.Checks {
		if c.Name == ".opencode/commands" && c.Severity == OK {
			foundOK = true
		}
	}
	if !foundOK {
		t.Fatalf("expected OK for .opencode/commands copy, got %+v", d.Checks)
	}
}
