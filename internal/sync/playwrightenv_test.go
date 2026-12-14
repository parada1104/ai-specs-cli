package sync

// T3 (S4): the on-sync `check-playwright-env` hook warns, never fails, about
// a missing node binary, missing Playwright browsers and a playwright_config
// that is not an existing file. Every test drives RunRecipeHooks through a real
// recipe.toml, with PATH, HOME, XDG_CACHE_HOME, PLAYWRIGHT_BROWSERS_PATH and
// LOCALAPPDATA pinned through t.Setenv.

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const (
	pwEnvRecipeName = "Playwright UI Flow"
	pwEnvNodeWarn   = "  ! recipe 'Playwright UI Flow': node not found on PATH; install Node.js (https://nodejs.org/en/download) to run Playwright\n"
)

func pwEnvBrowsersWarn(dir string) string {
	return "  ! recipe 'Playwright UI Flow': no Playwright browsers in " + dir + "; run: npx playwright install\n"
}

func pwEnvConfigWarn(value, root string) string {
	return "  ! recipe 'Playwright UI Flow': playwright_config '" + value + "' is not an existing file under " + root + "\n"
}

// pwEnvRecipe writes a recipe.toml whose only hook is check-playwright-env.
func pwEnvRecipe(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "recipe.toml")
	body := syncRecipeHeader("playwright-ui-flow", pwEnvRecipeName) +
		"[[hooks]]\nevent = \"on-sync\"\naction = \"check-playwright-env\"\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// pwEnvBin makes a temp dir holding an executable named node, for PATH.
func pwEnvBin(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "node"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// pwEnvDefaults pins a healthy environment: node on PATH, a non-empty browsers
// dir, an empty HOME and XDG cache, so each test changes exactly one input.
func pwEnvDefaults(t *testing.T) (browsersDir string) {
	t.Helper()
	t.Setenv("PATH", pwEnvBin(t))
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("LOCALAPPDATA", t.TempDir())
	browsersDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(browsersDir, "chromium-1"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", browsersDir)
	return browsersDir
}

// runPwEnv runs the hook and returns its stdout and stderr; RunRecipeHooks must
// never fail for these checks.
func runPwEnv(t *testing.T, merged map[string]any, root string) (string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	err := RunRecipeHooks(HooksRequest{
		RecipePath:   pwEnvRecipe(t),
		MergedConfig: merged,
		ProjectRoot:  root,
		CLIHome:      t.TempDir(),
	}, &out, &errOut)
	if err != nil {
		t.Fatalf("RunRecipeHooks returned %v; the playwright env check must never fail sync", err)
	}
	return out.String(), errOut.String()
}

func TestPlaywrightEnvNodeMissingWarns(t *testing.T) {
	pwEnvDefaults(t)
	t.Setenv("PATH", t.TempDir()) // no node anywhere
	out, errOut := runPwEnv(t, map[string]any{}, t.TempDir())
	if out != "" {
		t.Fatalf("stdout = %q, want empty", out)
	}
	if errOut != pwEnvNodeWarn {
		t.Fatalf("stderr = %q, want %q", errOut, pwEnvNodeWarn)
	}
}

func TestPlaywrightEnvNodePresentNoWarning(t *testing.T) {
	pwEnvDefaults(t) // PATH holds a fake node
	_, errOut := runPwEnv(t, map[string]any{}, t.TempDir())
	if errOut != "" {
		t.Fatalf("stderr = %q, want no warning when node is on PATH", errOut)
	}
}

func TestPlaywrightEnvBrowsersMissingWarns(t *testing.T) {
	pwEnvDefaults(t)
	missing := filepath.Join(t.TempDir(), "no-such-browsers")
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", missing)
	_, errOut := runPwEnv(t, map[string]any{}, t.TempDir())
	if errOut != pwEnvBrowsersWarn(missing) {
		t.Fatalf("stderr = %q, want %q", errOut, pwEnvBrowsersWarn(missing))
	}
}

func TestPlaywrightEnvBrowsersEmptyWarns(t *testing.T) {
	pwEnvDefaults(t)
	empty := t.TempDir()
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", empty)
	_, errOut := runPwEnv(t, map[string]any{}, t.TempDir())
	if errOut != pwEnvBrowsersWarn(empty) {
		t.Fatalf("stderr = %q, want %q", errOut, pwEnvBrowsersWarn(empty))
	}
}

func TestPlaywrightEnvBrowsersPresentNoWarning(t *testing.T) {
	pwEnvDefaults(t) // non-empty PLAYWRIGHT_BROWSERS_PATH
	_, errOut := runPwEnv(t, map[string]any{}, t.TempDir())
	if errOut != "" {
		t.Fatalf("stderr = %q, want no warning for a populated browsers dir", errOut)
	}
}

func TestPlaywrightEnvBrowsersDisabledByZero(t *testing.T) {
	pwEnvDefaults(t)
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", "0") // browsers live in node_modules
	_, errOut := runPwEnv(t, map[string]any{}, t.TempDir())
	if errOut != "" {
		t.Fatalf("stderr = %q, want no browser warning when PLAYWRIGHT_BROWSERS_PATH=0", errOut)
	}
}

func TestPlaywrightEnvConfigMissingWarns(t *testing.T) {
	pwEnvDefaults(t)
	root := t.TempDir()
	_, errOut := runPwEnv(t, map[string]any{"playwright_config": "e2e/pw.config.ts"}, root)
	if errOut != pwEnvConfigWarn("e2e/pw.config.ts", root) {
		t.Fatalf("stderr = %q, want %q", errOut, pwEnvConfigWarn("e2e/pw.config.ts", root))
	}
}

func TestPlaywrightEnvConfigExistsNoWarning(t *testing.T) {
	pwEnvDefaults(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "e2e"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "e2e", "pw.config.ts"), []byte("export default {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, errOut := runPwEnv(t, map[string]any{"playwright_config": "e2e/pw.config.ts"}, root)
	if errOut != "" {
		t.Fatalf("stderr = %q, want no warning for an existing playwright_config", errOut)
	}
}

// Missing node, missing browsers and a missing config are reported in that
// order, one line each, and the hook still returns nil.
func TestPlaywrightEnvAllChecksInOrder(t *testing.T) {
	pwEnvDefaults(t)
	t.Setenv("PATH", t.TempDir())
	missing := filepath.Join(t.TempDir(), "no-such-browsers")
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", missing)
	root := t.TempDir()
	_, errOut := runPwEnv(t, map[string]any{"playwright_config": "pw.config.ts"}, root)
	want := pwEnvNodeWarn + pwEnvBrowsersWarn(missing) + pwEnvConfigWarn("pw.config.ts", root)
	if errOut != want {
		t.Fatalf("stderr = %q, want %q", errOut, want)
	}
}

// playwrightBrowsersDir picks the browsers dir per platform; the hook tests only
// reach the host's branch, so darwin and windows are checked here directly.
func TestPlaywrightBrowsersDirPerPlatform(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	local := filepath.Join(t.TempDir(), "local")
	xdg := filepath.Join(t.TempDir(), "xdg")
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("XDG_CACHE_HOME", xdg)
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", "")

	cases := []struct {
		name, goos, want string
		skip             bool
	}{
		{name: "darwin cache", goos: "darwin", want: filepath.Join(home, "Library", "Caches", "ms-playwright")},
		{name: "windows LOCALAPPDATA", goos: "windows", want: filepath.Join(local, "ms-playwright")},
		{name: "linux XDG_CACHE_HOME", goos: "linux", want: filepath.Join(xdg, "ms-playwright")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, skip := playwrightBrowsersDir(tc.goos)
			if skip || got != tc.want {
				t.Fatalf("playwrightBrowsersDir(%q) = %q, skip=%v; want %q", tc.goos, got, skip, tc.want)
			}
		})
	}

	t.Run("linux falls back to HOME/.cache", func(t *testing.T) {
		t.Setenv("XDG_CACHE_HOME", "")
		got, skip := playwrightBrowsersDir("linux")
		want := filepath.Join(home, ".cache", "ms-playwright")
		if skip || got != want {
			t.Fatalf("got %q skip=%v, want %q", got, skip, want)
		}
	})
	t.Run("windows without LOCALAPPDATA is skipped", func(t *testing.T) {
		t.Setenv("LOCALAPPDATA", "")
		if _, skip := playwrightBrowsersDir("windows"); !skip {
			t.Fatal("windows without LOCALAPPDATA must skip the browser check")
		}
	})
	t.Run("PLAYWRIGHT_BROWSERS_PATH wins on every platform", func(t *testing.T) {
		t.Setenv("PLAYWRIGHT_BROWSERS_PATH", "/opt/pw")
		for _, goos := range []string{"darwin", "windows", "linux"} {
			if got, skip := playwrightBrowsersDir(goos); skip || got != "/opt/pw" {
				t.Fatalf("%s: got %q skip=%v, want /opt/pw", goos, got, skip)
			}
		}
	})
	t.Run("PLAYWRIGHT_BROWSERS_PATH=0 is skipped on every platform", func(t *testing.T) {
		t.Setenv("PLAYWRIGHT_BROWSERS_PATH", "0")
		for _, goos := range []string{"darwin", "windows", "linux"} {
			if _, skip := playwrightBrowsersDir(goos); !skip {
				t.Fatalf("%s: PLAYWRIGHT_BROWSERS_PATH=0 must skip", goos)
			}
		}
	})
}
