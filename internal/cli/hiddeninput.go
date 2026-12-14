package cli

import (
	"os"

	"ai-specs.dev/ai-specs/internal/tui"
)

// newHiddenTerminal takes a terminal into raw mode for a hidden prompt. It is a
// variable so a test can make hiding fail and pin the fail-closed path.
var newHiddenTerminal = func(in *os.File) (*tui.Terminal, error) {
	return tui.NewTerminal(in)
}
