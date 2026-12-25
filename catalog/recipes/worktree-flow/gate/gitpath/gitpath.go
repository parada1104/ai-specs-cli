// Package gitpath reads the paths git rev-parse prints.
package gitpath

import (
	"path/filepath"
	"strings"
)

// StripEcho drops the "--path-format=<value>" line git older than 2.31 prints: it
// does not know the option, so it echoes it and exits 0, and a fallback on error
// never runs. What is left is git's default form, which may be relative to the
// directory of the call.
func StripEcho(out string) string {
	if strings.HasPrefix(out, "--path-format=") {
		_, out, _ = strings.Cut(out, "\n")
	}
	return out
}

// Absolute returns the absolute path in the output of a rev-parse asked for one in
// dir, "" when there is none. Git reports a relative path from the physical
// directory, so a symlinked dir is resolved before joining.
func Absolute(dir, out string) string {
	path := strings.TrimSpace(StripEcho(out))
	if path == "" {
		return ""
	}
	if !filepath.IsAbs(path) {
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			dir = resolved
		}
		path = filepath.Join(dir, path)
	}
	return filepath.Clean(path)
}
