package sync

// T3 (S4): the on-sync `check-playwright-env` hook action. It warns on stderr,
// in the runner's `  ! recipe '<name>': ...` style, and never fails sync.
// Missing Node and browsers are reported by sync's dependency line.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// runPlaywrightEnvCheck warns when playwright_config does not point at an
// existing file (relative to the project root).
func runPlaywrightEnvCheck(recipeName, projectRoot string, merged map[string]any, stderr io.Writer) {
	v := merged["playwright_config"]
	if !pyTruthy(v) {
		return
	}
	value := pyStr(v)
	path := value
	if !filepath.IsAbs(path) {
		path = filepath.Join(projectRoot, path)
	}
	if fi, err := os.Stat(path); err != nil || fi.IsDir() {
		fmt.Fprintf(stderr, "  ! recipe '%s': playwright_config '%s' is not an existing file under %s\n", recipeName, value, projectRoot)
	}
}
