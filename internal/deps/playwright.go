package deps

// Playwright browser check for playwright-ui-flow. It only reads the
// filesystem: no network and no npx, because either would download things.

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// The MCP version the playwright-ui-flow recipe pins, and the Chromium build
// that version launches (its playwright-core/browsers.json). Change them
// together; a test keeps recipe.toml in step.
const (
	PlaywrightMCPPackage          = "@playwright/mcp@" + playwrightMCPVersion
	playwrightMCPVersion          = "0.0.88"
	playwrightMCPChromiumRevision = "1259"
)

// BrowserNeed is one browser that Playwright will try to launch. Install is
// the command that downloads it, to be run in Dir; it is nil when there is
// nothing ai-specs can download. MissingLibs are Linux system libraries the
// downloaded browser cannot load; installing them needs sudo.
type BrowserNeed struct {
	Label       string
	OK          bool
	Detail      string
	Install     []string
	Dir         string
	MissingLibs []string
}

// Seams for tests.
var (
	playwrightGOOS = runtime.GOOS
	chromeAppPaths = map[string]string{
		"darwin": "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"linux":  "/opt/google/chrome/chrome",
	}
	runLdd = func(path string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "ldd", path).Output()
		if err != nil {
			return ""
		}
		return string(out)
	}
)

// Executable locations inside a browser build directory, per platform.
var (
	chromiumExecutables = []string{
		"chrome-linux64/chrome", "chrome-linux-arm64/chrome", "chrome-linux/chrome",
	}
	headlessShellExecutables = []string{
		"chrome-headless-shell-linux64/chrome-headless-shell",
		"chrome-headless-shell-linux-arm64/chrome-headless-shell",
		"chrome-linux/headless_shell",
	}
)

// PlaywrightBrowsers reports the browsers the project's Playwright tests and,
// when mcpArgs is not nil, the Playwright MCP will launch. testsDir is where the
// tests resolve Playwright from (see playwrightTestsDir).
func PlaywrightBrowsers(projectRoot, testsDir string, mcpArgs []string) []BrowserNeed {
	needs := []BrowserNeed{cliBrowserNeed(testsDir)}
	if mcpArgs != nil {
		needs = append(needs, mcpBrowserNeed(projectRoot, mcpArgs))
	}
	return needs
}

// playwrightTestsDir is the folder of the recipe's playwright_config, from which
// Node resolves the tests' Playwright, or the project root when it is not set or
// does not exist (sync warns about that one).
func playwrightTestsDir(projectRoot string, config any) string {
	path, _ := config.(string)
	if path == "" {
		return projectRoot
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(projectRoot, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return projectRoot
	}
	if info.IsDir() {
		return path
	}
	return filepath.Dir(path)
}

// cliBrowserNeed checks the build the project's own Playwright launches in a
// headless test run.
func cliBrowserNeed(testsDir string) BrowserNeed {
	need := BrowserNeed{Label: "Playwright CLI Chromium", Dir: testsDir}
	core, bin := projectPlaywrightCore(testsDir)
	if core == "" {
		if usesPlugNPlay(testsDir) {
			need.OK, need.Detail = true, "cannot be checked: the project uses Yarn Plug'n'Play"
			return need
		}
		need.Detail = "Playwright is not installed in this project; install the project dependencies first (to add it: npm install -D @playwright/test)"
		return need
	}
	name, revision := headlessBuild(filepath.Join(core, "browsers.json"))
	if revision == "" {
		need.OK, need.Detail = true, "cannot be checked: no Chromium revision in "+filepath.Join(core, "browsers.json")
		return need
	}
	cache := browsersCacheDir(testsDir)
	if os.Getenv("PLAYWRIGHT_BROWSERS_PATH") == "0" {
		cache = filepath.Join(core, ".local-browsers")
	}
	return checkBuild(need, cache, name, revision, []string{"npx", bin, "install", "chromium"})
}

// mcpBrowserNeed checks what the effective [mcp.playwright] args launch.
func mcpBrowserNeed(projectRoot string, args []string) BrowserNeed {
	need := BrowserNeed{Label: "Playwright MCP browser", Dir: projectRoot}
	unknown := func(why string) BrowserNeed {
		need.OK, need.Detail = true, "cannot be checked: "+why
		return need
	}
	for _, flag := range []string{"--cdp-endpoint", "--endpoint", "--extension", "--config"} {
		if _, set := argValue(args, flag); set {
			return unknown("[mcp.playwright] args set " + flag)
		}
	}
	if path, set := argValue(args, "--executable-path"); set {
		if !filepath.IsAbs(path) {
			path = filepath.Join(projectRoot, path)
		}
		need.OK = isFile(path)
		need.Detail = path
		if !need.OK {
			need.Detail = "--executable-path does not exist: " + path + "; fix [mcp.playwright].args"
		}
		return need
	}
	browser, set := argValue(args, "--browser")
	// Without --browser the MCP opens the system Google Chrome.
	if !set || browser == "chrome" {
		need.Label = "Playwright MCP Google Chrome"
		path, known := chromeAppPaths[playwrightGOOS]
		if !known {
			return unknown("system Google Chrome on " + playwrightGOOS)
		}
		need.OK = isFile(path)
		need.Detail = path
		if !need.OK {
			need.Detail = "system Google Chrome not found; add \"--browser\", \"chromium\" to [mcp.playwright].args"
		}
		return need
	}
	if browser != "chromium" {
		return unknown("[mcp.playwright] args choose --browser " + browser)
	}
	need.Label = "Playwright MCP Chromium"
	if !slices.Contains(args, PlaywrightMCPPackage) {
		return unknown("[mcp.playwright] args do not run " + PlaywrightMCPPackage)
	}
	if os.Getenv("PLAYWRIGHT_BROWSERS_PATH") == "0" {
		return unknown("PLAYWRIGHT_BROWSERS_PATH=0 keeps the MCP's browser in the npm cache")
	}
	// The MCP launches the full Chromium build, also with --headless.
	return checkBuild(need, browsersCacheDir(projectRoot), "chromium", playwrightMCPChromiumRevision,
		[]string{"npx", "-y", PlaywrightMCPPackage, "install-browser", "chromium", "--no-shell"})
}

// argValue finds "--flag value" or "--flag=value".
func argValue(args []string, flag string) (string, bool) {
	for i, arg := range args {
		if value, ok := strings.CutPrefix(arg, flag+"="); ok {
			return value, true
		}
		if arg == flag {
			if i+1 < len(args) {
				return args[i+1], true
			}
			return "", true
		}
	}
	return "", false
}

// checkBuild looks for one browser revision in cache: its directory and the
// marker Playwright writes when the download is complete.
func checkBuild(need BrowserNeed, cache, name, revision string, install []string) BrowserNeed {
	dir := filepath.Join(cache, strings.ReplaceAll(name, "-", "_")+"-"+revision)
	need.Label += " (" + name + " " + revision + ")"
	if !isFile(filepath.Join(dir, "INSTALLATION_COMPLETE")) {
		need.Detail = "not downloaded: " + dir
		need.Install = install
		return need
	}
	need.OK, need.Detail = true, dir
	if playwrightGOOS != "linux" {
		return need
	}
	candidates := chromiumExecutables
	if name == "chromium-headless-shell" {
		candidates = headlessShellExecutables
	}
	for _, rel := range candidates {
		exe := filepath.Join(dir, filepath.FromSlash(rel))
		if isFile(exe) {
			need.MissingLibs = missingLibs(runLdd(exe))
			break
		}
	}
	if len(need.MissingLibs) > 0 {
		need.OK = false
		need.Detail = "system libraries are missing; run: npx playwright install-deps chromium (needs sudo)"
	}
	return need
}

// missingLibs reads the "libfoo.so => not found" lines of ldd output.
func missingLibs(ldd string) []string {
	var libs []string
	for _, line := range strings.Split(ldd, "\n") {
		if lib, ok := strings.CutSuffix(strings.TrimSpace(line), "=> not found"); ok {
			if lib = strings.TrimSpace(lib); !slices.Contains(libs, lib) {
				libs = append(libs, lib)
			}
		}
	}
	return libs
}

// usesPlugNPlay looks for Yarn's resolver from dir up to the repository root.
func usesPlugNPlay(dir string) bool {
	for ; ; dir = filepath.Dir(dir) {
		if isFile(filepath.Join(dir, ".pnp.cjs")) {
			return true
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil || filepath.Dir(dir) == dir {
			return false
		}
	}
}

// projectPlaywrightCore finds the playwright-core the project's tests run, and
// the npx binary name that drives it. Packages are resolved as Node does (so
// pnpm links work), from testsDir up to the repository root.
func projectPlaywrightCore(testsDir string) (core, bin string) {
	for dir := testsDir; ; dir = filepath.Dir(dir) {
		modules := filepath.Join(dir, "node_modules")
		for _, pkg := range []string{"@playwright/test", "playwright", "playwright-core"} {
			at, err := filepath.EvalSymlinks(filepath.Join(modules, filepath.FromSlash(pkg)))
			if err != nil {
				continue
			}
			bin = "playwright"
			if pkg == "playwright-core" {
				bin = "playwright-core"
			}
			if pkg == "@playwright/test" {
				at = resolveNodePackage(at, "playwright")
			}
			if pkg != "playwright-core" {
				at = resolveNodePackage(at, "playwright-core")
			}
			if at != "" {
				return at, bin
			}
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil || filepath.Dir(dir) == dir {
			return "", ""
		}
	}
}

// resolveNodePackage resolves require(name) from the package at from.
func resolveNodePackage(from, name string) string {
	if from == "" {
		return ""
	}
	for dir := from; ; dir = filepath.Dir(dir) {
		modules := filepath.Join(dir, "node_modules")
		if filepath.Base(dir) == "node_modules" {
			modules = dir
		}
		if at, err := filepath.EvalSymlinks(filepath.Join(modules, name)); err == nil {
			return at
		}
		if filepath.Dir(dir) == dir {
			return ""
		}
	}
}

// headlessBuild picks what a headless Chromium run launches: the headless
// shell, or the full build in Playwright versions that have no shell.
func headlessBuild(browsersJSON string) (name, revision string) {
	raw, err := os.ReadFile(browsersJSON)
	if err != nil {
		return "", ""
	}
	var doc struct {
		Browsers []struct{ Name, Revision string }
	}
	if json.Unmarshal(raw, &doc) != nil {
		return "", ""
	}
	for _, want := range []string{"chromium-headless-shell", "chromium"} {
		for _, b := range doc.Browsers {
			if b.Name == want {
				return b.Name, b.Revision
			}
		}
	}
	return "", ""
}

// browsersCacheDir is where Playwright keeps downloaded browsers.
func browsersCacheDir(projectRoot string) string {
	if v := os.Getenv("PLAYWRIGHT_BROWSERS_PATH"); v != "" {
		if !filepath.IsAbs(v) {
			return filepath.Join(projectRoot, v)
		}
		return v
	}
	home, _ := os.UserHomeDir()
	switch playwrightGOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Caches", "ms-playwright")
	case "windows":
		if base := os.Getenv("LOCALAPPDATA"); base != "" {
			return filepath.Join(base, "ms-playwright")
		}
		return filepath.Join(home, "AppData", "Local", "ms-playwright")
	}
	if base := os.Getenv("XDG_CACHE_HOME"); base != "" {
		return filepath.Join(base, "ms-playwright")
	}
	return filepath.Join(home, ".cache", "ms-playwright")
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
