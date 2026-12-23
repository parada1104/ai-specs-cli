package gateway

import (
	"context"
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
	// The fake docker runners stand for a ready Docker; preflight_test.go
	// restores the real check.
	upPreflight = func(context.Context, Info, Options) error { return nil }
	hasUsers = func(context.Context, string, Options) (bool, error) { return false, nil }
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
