package deps

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/schema"
)

func pwWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// pwProject is a repository with @playwright/test hoisted the npm way, and an
// empty browsers cache.
func pwProject(t *testing.T) (root, cache string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cache = t.TempDir()
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", cache)
	old := playwrightGOOS
	playwrightGOOS = "darwin"
	t.Cleanup(func() { playwrightGOOS = old })
	pwWrite(t, filepath.Join(root, ".git", "HEAD"), "")
	for _, pkg := range []string{"@playwright/test", "playwright"} {
		pwWrite(t, filepath.Join(root, "node_modules", pkg, "package.json"), "{}")
	}
	pwBrowsersJSON(t, filepath.Join(root, "node_modules", "playwright-core"))
	return root, cache
}

func pwBrowsersJSON(t *testing.T, core string) {
	t.Helper()
	pwWrite(t, filepath.Join(core, "browsers.json"),
		`{"browsers":[{"name":"chromium","revision":"1200"},{"name":"chromium-headless-shell","revision":"1200"}]}`)
}

func pwDownloaded(t *testing.T, cache, dir string) {
	t.Helper()
	pwWrite(t, filepath.Join(cache, dir, "INSTALLATION_COMPLETE"), "")
}

var pwPinnedArgs = []string{"-y", PlaywrightMCPPackage, "--browser", "chromium", "--headless"}

func TestPlaywrightBrowsersCLIExactBuild(t *testing.T) {
	root, cache := pwProject(t)
	pwDownloaded(t, cache, "chromium_headless_shell-1199") // an older build
	pwDownloaded(t, cache, "chromium-1200")                // not what headless launches

	got := PlaywrightBrowsers(root, root, nil)
	want := []string{"npx", "playwright", "install", "chromium"}
	if len(got) != 1 || got[0].OK || !reflect.DeepEqual(got[0].Install, want) || got[0].Dir != root {
		t.Fatalf("missing build: %+v", got)
	}

	// A directory without the marker is an unfinished download.
	pwWrite(t, filepath.Join(cache, "chromium_headless_shell-1200", "partial"), "")
	if got = PlaywrightBrowsers(root, root, nil); got[0].OK {
		t.Fatalf("unfinished download: %+v", got)
	}

	pwDownloaded(t, cache, "chromium_headless_shell-1200")
	if got = PlaywrightBrowsers(root, root, nil); !got[0].OK || got[0].Install != nil {
		t.Fatalf("downloaded: %+v", got)
	}
}

func TestPlaywrightBrowsersCLILayouts(t *testing.T) {
	t.Run("hoisted to the repository root", func(t *testing.T) {
		root, cache := pwProject(t)
		pwDownloaded(t, cache, "chromium_headless_shell-1200")
		app := filepath.Join(root, "apps", "web")
		if err := os.MkdirAll(app, 0o755); err != nil {
			t.Fatal(err)
		}
		if got := PlaywrightBrowsers(app, app, nil); !got[0].OK {
			t.Fatalf("%+v", got)
		}
	})
	t.Run("pnpm links", func(t *testing.T) {
		root, cache := pwProject(t)
		pwDownloaded(t, cache, "chromium_headless_shell-1200")
		if err := os.RemoveAll(filepath.Join(root, "node_modules")); err != nil {
			t.Fatal(err)
		}
		store := filepath.Join(root, "node_modules", ".pnpm")
		test := filepath.Join(store, "@playwright+test@1", "node_modules")
		pw := filepath.Join(store, "playwright@1", "node_modules")
		core := filepath.Join(store, "playwright-core@1", "node_modules", "playwright-core")
		pwWrite(t, filepath.Join(test, "@playwright", "test", "package.json"), "{}")
		pwWrite(t, filepath.Join(pw, "playwright", "package.json"), "{}")
		pwBrowsersJSON(t, core)
		for link, target := range map[string]string{
			filepath.Join(root, "node_modules", "@playwright", "test"): filepath.Join(test, "@playwright", "test"),
			filepath.Join(test, "playwright"):                          filepath.Join(pw, "playwright"),
			filepath.Join(pw, "playwright-core"):                       core,
		} {
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
		}
		if got := PlaywrightBrowsers(root, root, nil); !got[0].OK {
			t.Fatalf("%+v", got)
		}
	})
	t.Run("not installed yet", func(t *testing.T) {
		root, _ := pwProject(t)
		if err := os.RemoveAll(filepath.Join(root, "node_modules")); err != nil {
			t.Fatal(err)
		}
		got := PlaywrightBrowsers(root, root, nil)[0]
		if got.OK || got.Install != nil || !strings.Contains(got.Detail, "install the project dependencies first") {
			t.Fatalf("%+v", got)
		}
	})
	t.Run("Yarn Plug'n'Play", func(t *testing.T) {
		root, _ := pwProject(t)
		if err := os.RemoveAll(filepath.Join(root, "node_modules")); err != nil {
			t.Fatal(err)
		}
		pwWrite(t, filepath.Join(root, ".pnp.cjs"), "")
		if got := PlaywrightBrowsers(root, root, nil)[0]; !got.OK || !strings.Contains(got.Detail, "cannot be checked") {
			t.Fatalf("%+v", got)
		}
	})
	t.Run("PLAYWRIGHT_BROWSERS_PATH=0", func(t *testing.T) {
		root, _ := pwProject(t)
		t.Setenv("PLAYWRIGHT_BROWSERS_PATH", "0")
		pwDownloaded(t, filepath.Join(root, "node_modules", "playwright-core", ".local-browsers"), "chromium_headless_shell-1200")
		if got := PlaywrightBrowsers(root, root, nil)[0]; !got.OK {
			t.Fatalf("%+v", got)
		}
	})
}

func TestPlaywrightBrowsersMCPPinnedBuild(t *testing.T) {
	root, cache := pwProject(t)
	got := PlaywrightBrowsers(root, root, pwPinnedArgs)
	want := []string{"npx", "-y", PlaywrightMCPPackage, "install-browser", "chromium", "--no-shell"}
	if len(got) != 2 || got[1].OK || !reflect.DeepEqual(got[1].Install, want) {
		t.Fatalf("%+v", got)
	}
	pwDownloaded(t, cache, "chromium-"+playwrightMCPChromiumRevision)
	if got = PlaywrightBrowsers(root, root, pwPinnedArgs); !got[1].OK {
		t.Fatalf("%+v", got)
	}
}

func TestPlaywrightBrowsersMCPOverrides(t *testing.T) {
	root, _ := pwProject(t)
	chrome := filepath.Join(t.TempDir(), "chrome")
	old := chromeAppPaths["darwin"]
	chromeAppPaths["darwin"] = chrome
	t.Cleanup(func() { chromeAppPaths["darwin"] = old })

	for name, tc := range map[string]struct {
		args   []string
		ok     bool
		detail string
	}{
		"another version":        {[]string{"-y", "@playwright/mcp@latest", "--browser", "chromium"}, true, "cannot be checked"},
		"another browser":        {[]string{"-y", PlaywrightMCPPackage, "--browser=firefox"}, true, "cannot be checked"},
		"config file":            {[]string{"-y", PlaywrightMCPPackage, "--config", "mcp.json"}, true, "cannot be checked"},
		"no --browser":           {[]string{"-y", PlaywrightMCPPackage}, false, "system Google Chrome not found"},
		"chrome channel":         {[]string{"-y", "@playwright/mcp@latest", "--browser", "chrome"}, false, "system Google Chrome not found"},
		"missing executable":     {[]string{"-y", PlaywrightMCPPackage, "--executable-path", "no/browser"}, false, "does not exist"},
		"executable that exists": {[]string{"--executable-path", "node_modules/playwright/package.json"}, true, "package.json"},
	} {
		got := PlaywrightBrowsers(root, root, tc.args)[1]
		if got.OK != tc.ok || got.Install != nil || !strings.Contains(got.Detail, tc.detail) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	pwWrite(t, chrome, "")
	if got := PlaywrightBrowsers(root, root, []string{"-y", PlaywrightMCPPackage})[1]; !got.OK {
		t.Errorf("system Chrome present: %+v", got)
	}
}

func TestPlaywrightBrowsersLinuxMissingLibraries(t *testing.T) {
	root, cache := pwProject(t)
	playwrightGOOS = "linux"
	old := runLdd
	t.Cleanup(func() { runLdd = old })
	pwDownloaded(t, cache, "chromium_headless_shell-1200")
	pwWrite(t, filepath.Join(cache, "chromium_headless_shell-1200", "chrome-headless-shell-linux64", "chrome-headless-shell"), "")

	runLdd = func(string) string {
		return "\tlinux-vdso.so.1 (0x1)\n\tlibnss3.so => not found\n\tlibc.so.6 => /lib/libc.so.6 (0x2)\n"
	}
	got := PlaywrightBrowsers(root, root, nil)[0]
	if got.OK || got.Install != nil || !slices.Equal(got.MissingLibs, []string{"libnss3.so"}) || !strings.Contains(got.Detail, "install-deps chromium") {
		t.Fatalf("%+v", got)
	}

	runLdd = func(string) string { return "" } // no ldd
	if got = PlaywrightBrowsers(root, root, nil)[0]; !got.OK {
		t.Fatalf("%+v", got)
	}
}

func TestPlaywrightRecipeMatchesTheCheck(t *testing.T) {
	recipe, err := schema.LoadRecipeToml(filepath.Join("..", "..", "catalog", "recipes", "playwright-ui-flow", "recipe.toml"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "catalog", "recipes", "playwright-ui-flow", "recipe.toml"))
	if err != nil {
		t.Fatal(err)
	}
	want := `args = ["-y", "` + PlaywrightMCPPackage + `", "--browser", "chromium", "--headless"]`
	if !strings.Contains(string(raw), "\n"+want+"\n") {
		t.Errorf("recipe.toml does not have %s", want)
	}
	binaries := map[string]string{}
	for _, dep := range recipe.CliDepsFor(nil) {
		binaries[dep.Binary] = dep.MinVersion
	}
	if binaries["node"] != "20" {
		t.Errorf("node min_version = %q, want 20", binaries["node"])
	}
	if _, ok := binaries["npx"]; !ok {
		t.Error("npx is not declared")
	}
}

// A monorepo may keep Playwright beside its config, not at the root.
func TestProjectNeedsResolvesPlaywrightFromItsConfig(t *testing.T) {
	root, cache := pwProject(t)
	home := t.TempDir()
	app := filepath.Join(root, "apps", "web")
	pwWrite(t, filepath.Join(app, "playwright.config.ts"), "")
	if err := os.Rename(filepath.Join(root, "node_modules"), filepath.Join(app, "node_modules")); err != nil {
		t.Fatal(err)
	}
	writeCatalogRecipe(t, home, "playwright-ui-flow", catalogRecipe("playwright-ui-flow", "\n[config.playwright_config]\nrequired = false\ntype = \"string\"\n"))
	for _, config := range []string{"apps/web/playwright.config.ts", "apps/web"} {
		writeManifest(t, root, "[recipes.playwright-ui-flow]\nenabled = true\n[recipes.playwright-ui-flow.config]\nplaywright_config = \""+config+"\"\n")
		needs := ProjectNeeds(root, home, nil)
		if len(needs) != 1 || needs[0].State != StateMissing || needs[0].Browser.Dir != app || needs[0].Browser.Install == nil {
			t.Fatalf("%s: %+v %+v", config, needs, needs[0].Browser)
		}
	}
	pwDownloaded(t, cache, "chromium_headless_shell-1200")
	if needs := ProjectNeeds(root, home, nil); needs[0].State != StateOK {
		t.Fatalf("downloaded: %+v", needs[0].Browser)
	}
}
