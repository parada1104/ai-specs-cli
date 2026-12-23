// Package oldgittest puts a git that behaves like one older than 2.31 on PATH.
package oldgittest

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Install shadows git for the test: rev-parse does not know --path-format there,
// so git prints the option as text, drops it and goes on with exit 0.
func Install(t testing.TB) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
n=$#
while [ "$n" -gt 0 ]; do
	arg=$1
	shift
	case "$arg" in
	--path-format=*) printf '%s\n' "$arg" ;;
	*) set -- "$@" "$arg" ;;
	esac
	n=$((n - 1))
done
exec '` + git + `' "$@"
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
