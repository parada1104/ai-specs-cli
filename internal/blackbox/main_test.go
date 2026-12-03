// Package blackbox drives the built ai-specs binary through its process
// boundary. No test in this package may import internal packages: everything
// asserted here is CLI-observable.
package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// binary is the CLI under test, built once for the whole package by TestMain.
var binary string

// repoRoot is the checkout the install-root symlinks point at.
var repoRoot string

func TestMain(m *testing.M) {
	wd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	// The package dir is <root>/internal/blackbox.
	repoRoot = filepath.Dir(filepath.Dir(wd))

	dir, err := os.MkdirTemp("", "ai-specs-blackbox-bin-")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "ai-specs")

	build := exec.Command("go", "build", "-o", binary, "./cmd/ai-specs")
	build.Dir = repoRoot
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		panic("building the CLI under test: " + err.Error() + "\n" + string(out))
	}

	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
