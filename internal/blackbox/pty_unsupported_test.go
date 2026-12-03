//go:build !darwin && !linux

package blackbox

import (
	"errors"
	"os"
)

// openPTY reports that this platform has no pseudo-terminal support, so the
// PTY tests skip instead of failing.
func openPTY() (*os.File, *os.File, error) {
	return nil, nil, errors.New("pseudo-terminals are not supported on this platform")
}

func setWindowSize(*os.File, uint16, uint16) error { return nil }
