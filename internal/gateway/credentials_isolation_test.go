package gateway

import (
	"os"
	"testing"
)

// TestMain points AI_SPECS_HOME at an empty directory unless the caller already
// set one, so the operator's real global credentials store never leaks into
// these tests through the env-resolution fallback.
func TestMain(m *testing.M) {
	if os.Getenv("AI_SPECS_HOME") == "" {
		dir, err := os.MkdirTemp("", "ai-specs-home-")
		if err != nil {
			panic(err)
		}
		os.Setenv("AI_SPECS_HOME", dir)
		code := m.Run()
		os.RemoveAll(dir)
		os.Exit(code)
	}
	os.Exit(m.Run())
}
