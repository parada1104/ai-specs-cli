package sync

// T3 (S4): the on-sync `check-playwright-env` hook action. It warns on stderr,
// in the runner's `  ! recipe '<name>': ...` style, and never fails sync.

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// runPlaywrightEnvCheck runs the three environment checks in order: node on
// PATH, Playwright browsers installed, and playwright_config pointing at an
// existing file (relative to the project root).
func runPlaywrightEnvCheck(recipeName, projectRoot string, merged map[string]any, stderr io.Writer) {
	warn := func(msg string) { fmt.Fprintf(stderr, "  ! recipe '%s': %s\n", recipeName, msg) }

	if _, err := exec.LookPath("node"); err != nil {
		warn("node not found on PATH; install Node.js (https://nodejs.org/en/download) to run Playwright")
	}

	if dir, skip := playwrightBrowsersDir(runtime.GOOS); !skip && !playwrightDirHasEntries(dir) {
		warn("no Playwright browsers in " + dir + "; run: npx playwright install")
	}

	if v := merged["playwright_config"]; pyTruthy(v) {
		value := pyStr(v)
		path := value
		if !filepath.IsAbs(path) {
			path = filepath.Join(projectRoot, path)
		}
		if fi, err := os.Stat(path); err != nil || fi.IsDir() {
			warn("playwright_config '" + value + "' is not an existing file under " + projectRoot)
		}
	}
}

// playwrightBrowsersDir resolves where Playwright keeps its browsers for goos:
// PLAYWRIGHT_BROWSERS_PATH when set (skipped when it is "0", browsers then live
// in node_modules); otherwise the platform cache. skip is true when no
// directory can be determined, so no warning is raised.
func playwrightBrowsersDir(goos string) (dir string, skip bool) {
	if v := os.Getenv("PLAYWRIGHT_BROWSERS_PATH"); v != "" {
		if v == "0" {
			return "", true
		}
		return v, false
	}
	switch goos {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", true
		}
		return filepath.Join(home, "Library", "Caches", "ms-playwright"), false
	case "windows":
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			return "", true
		}
		return filepath.Join(base, "ms-playwright"), false
	}
	if base := os.Getenv("XDG_CACHE_HOME"); base != "" {
		return filepath.Join(base, "ms-playwright"), false
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", true
	}
	return filepath.Join(home, ".cache", "ms-playwright"), false
}

// playwrightDirHasEntries reports whether dir exists and holds at least one
// entry; a missing or unreadable dir counts as empty.
func playwrightDirHasEntries(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}
