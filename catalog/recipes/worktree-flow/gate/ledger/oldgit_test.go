package ledger

import (
	"path/filepath"
	"testing"
)

// Git older than 2.31 prints the option it does not know and exits 0.
func TestCommonDirWithAnOldGit(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, emitted := range []string{".git", filepath.Join(root, ".git")} {
		facts := func(string, ...string) string { return "--path-format=absolute\n" + emitted }
		if got, want := commonDir(root, facts), filepath.Join(root, ".git"); got != want {
			t.Errorf("commonDir with %q = %q, want %q", emitted, got, want)
		}
	}
}
