package gateway

import (
	"os"
	"testing"
)

// TestMain always points AI_SPECS_HOME at an empty directory, even when the
// developer's shell exports one, so the operator's real global credentials
// store never leaks into these tests through the env-resolution fallback.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ai-specs-home-")
	if err != nil {
		panic(err)
	}
	os.Setenv("AI_SPECS_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
