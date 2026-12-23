package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckHostTools(t *testing.T) {
	bin := t.TempDir()
	for name, body := range map[string]string{"gh": "exit 1", "docker": "exit 1"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	d := &Doctor{Root: t.TempDir()}
	d.checkHostTools([]depResult{{Binary: "gh", Found: true, OK: true}, {Binary: "docker", Found: true}})
	var report strings.Builder
	for _, c := range d.Checks {
		report.WriteString(c.Render() + "\n")
	}
	for _, want := range []string{"not logged in  (run gh auth login)", "Docker daemon does not answer"} {
		if !strings.Contains(report.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, report.String())
		}
	}
}
