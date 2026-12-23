package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"ai-specs.dev/ai-specs/internal/credentials"
	"ai-specs.dev/ai-specs/internal/sync"
)

// writeOwnerOnlyEnv writes ai-specs.env at 0600 so the perms check stays quiet.
func writeOwnerOnlyEnv(t *testing.T, root, body string) {
	t.Helper()
	path := filepath.Join(root, harnessEnvName)
	writeFile(t, path, body)
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
}

func canonicalEnvrc() string {
	return "# .envrc — direnv entry for this project\n\n" +
		sync.ManagedStart + "\n" + sync.ManagedBody + "\n" + sync.ManagedEnd + "\n"
}

func TestUnquoteEnvValue(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plain", "plain"},
		{"\"quoted\"", "quoted"},
		{"'single'", "single"},
		{"\"with \\\" esc\"", "with \" esc"},
		{"abc # comment", "abc"},
		{"abc#comment", "abc"},
		{"\"abc#def\"", "abc#def"},
		{"  spaced  ", "spaced"},
		{"\"back\\\\slash\"", "back\\slash"},
	}
	for _, tc := range cases {
		if got := unquoteEnvValue(tc.in); got != tc.want {
			t.Errorf("unquoteEnvValue(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseDotenv(t *testing.T) {
	text := "# comment\n" +
		"\n" +
		"  KEY1=value1  \n" +
		"KEY2=\"quoted value\"\n" +
		"KEY3=abc # trailing\n" +
		"# KEY4=skip\n" +
		"BAD LINE\n" +
		"KEY5='single'\n" +
		"KEY1=last\n"
	got := parseDotenv(text)
	want := map[string]string{
		"KEY1": "last",
		"KEY2": "quoted value",
		"KEY3": "abc",
		"KEY5": "single",
	}
	if len(got) != len(want) {
		t.Fatalf("parseDotenv = %+v, want %+v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("parseDotenv[%q] = %q, want %q", k, got[k], v)
		}
	}
	if _, ok := got["KEY4"]; ok {
		t.Errorf("parseDotenv kept a commented key: %+v", got)
	}
}

func TestParseExports(t *testing.T) {
	text := "export FOO=bar\n  export BAZ=\"qux\"\nnotexport=1\nexport EMPTY=\n"
	got := parseExports(text)
	want := map[string]string{"FOO": "bar", "BAZ": "qux", "EMPTY": ""}
	if len(got) != len(want) {
		t.Fatalf("parseExports = %+v, want %+v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("parseExports[%q] = %q, want %q", k, got[k], v)
		}
	}
}

func TestLoadHarnessEnv(t *testing.T) {
	root := t.TempDir()
	if got := loadHarnessEnv(root); len(got) != 0 {
		t.Fatalf("missing ai-specs.env: got %+v, want empty", got)
	}
	writeFile(t, filepath.Join(root, harnessEnvName), "TOKEN=abc\n")
	got := loadHarnessEnv(root)
	if got["TOKEN"] != "abc" || len(got) != 1 {
		t.Fatalf("loadHarnessEnv = %+v, want TOKEN=abc", got)
	}
}

// TestCollectEnvVarsPurposeAndAllowed pins the first-declaration purpose text
// and the env_allowed intersection rule.
func TestCollectEnvVarsPurposeAndAllowed(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeManifest(t, root, "[recipes.demo-a]\nenabled = true\n[recipes.demo-b]\nenabled = true\n")
	writeCatalogRecipe(t, home, "demo-a", catalogRecipe("demo-a",
		"\n[[provides.mcp]]\nid = \"preset-a\"\n"+
			"env = { SHARED = \"$SHARED\", ONLY_A = \"$ONLY_A\" }\n"+
			"env_allowed = { ONLY_A = [\"x\", \"y\"] }\n"))
	writeCatalogRecipe(t, home, "demo-b", catalogRecipe("demo-b",
		"\n[[provides.mcp]]\nid = \"preset-b\"\nenv = { SHARED = \"$SHARED\" }\n"))

	vars := collectEnvVars(root, home)
	if vars["SHARED"] != "required by preset-a (demo-a); also preset-b (demo-b)" {
		t.Errorf("SHARED purpose = %q", vars["SHARED"])
	}
	if vars["ONLY_A"] != "required by preset-a (demo-a)" {
		t.Errorf("ONLY_A purpose = %q", vars["ONLY_A"])
	}
	allowed := collectEnvAllowed(root, home)
	if len(allowed["ONLY_A"]) != 2 || allowed["ONLY_A"][0] != "x" || allowed["ONLY_A"][1] != "y" {
		t.Errorf("ONLY_A allowed = %+v, want [x y]", allowed["ONLY_A"])
	}
	if _, ok := allowed["SHARED"]; ok {
		t.Errorf("SHARED must have no allowed values, got %+v", allowed["SHARED"])
	}
}

func TestCollectEnvVarsNonReferencesSkipped(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeManifest(t, root, "[recipes.demo]\nenabled = true\n")
	writeCatalogRecipe(t, home, "demo", catalogRecipe("demo",
		"\n[[provides.mcp]]\nid = \"preset\"\n"+
			"env = { LITERAL = \"not-a-ref\", EMPTY = \"\", GOOD = \"$GOOD\" }\n"))
	vars := collectEnvVars(root, home)
	if len(vars) != 1 || vars["GOOD"] == "" {
		t.Fatalf("collectEnvVars = %+v, want only GOOD", vars)
	}
}

// No recipe or manifest variable means nothing to check.
func TestCheckHarnessEnvLayoutEmptyDeclarations(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, "[project]\nname = \"x\"\n")
	d := New(root, t.TempDir())
	d.checkHarnessEnvLayout()
	assertChecks(t, d, []Check{})
}

// envFixture is a project with one recipe whose preset declares env.
func envFixture(t *testing.T, preset string) (root, home string) {
	t.Helper()
	root, home = t.TempDir(), t.TempDir()
	writeManifest(t, root, "[recipes.demo]\nenabled = true\n")
	writeCatalogRecipe(t, home, "demo", catalogRecipe("demo",
		"\n[[provides.mcp]]\nid = \"demo-preset\"\n"+preset))
	return root, home
}

func TestCheckHarnessEnvLayoutMissingKeys(t *testing.T) {
	root, home := envFixture(t, "env = { DEMO_KEY = \"$DEMO_KEY\", DEMO_TOKEN = \"$DEMO_TOKEN\" }\n")
	d := New(root, home)
	d.checkHarnessEnvLayout()
	assertChecks(t, d, []Check{
		{WARN, "harness-env", "no value for: DEMO_KEY, DEMO_TOKEN",
			"set it in ai-specs.env or run: ai-specs credentials set DEMO_KEY"},
	})
}

// A value counts from any source `ai-specs mcp run` reads.
func TestCheckHarnessEnvLayoutValuesFromEverySource(t *testing.T) {
	root, home := envFixture(t, "env = { FROM_FILE = \"$FROM_FILE\", FROM_PROCESS = \"$FROM_PROCESS\", FROM_STORE = \"$FROM_STORE\" }\n")
	writeOwnerOnlyEnv(t, root, "FROM_FILE=aaa\n")
	t.Setenv("FROM_PROCESS", "bbb")
	t.Setenv("AI_SPECS_HOME", t.TempDir())
	if err := (credentials.Store{Dir: credentials.DefaultDir()}).Set("FROM_STORE", "ccc"); err != nil {
		t.Fatal(err)
	}
	d := New(root, home)
	d.checkHarnessEnvLayout()
	assertChecks(t, d, []Check{{OK, "harness-env", "3 required MCP env value(s) set", ""}})
}

func TestCheckHarnessEnvLayoutManifestEntries(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, "[mcp.api]\ntype = \"http\"\nurl = \"https://example.invalid/mcp\"\n"+
		"headers = { Authorization = \"Bearer ${API_TOKEN}\" }\n"+
		"[mcp.local]\ncommand = \"sh\"\nargs = [\"-c\", \"echo $shell_local\"]\nenv = { LOCAL_KEY = \"$LOCAL_KEY\" }\n"+
		"[mcp.off]\ncommand = \"x\"\nenabled = false\nenv = { OFF_KEY = \"$OFF_KEY\" }\n")
	d := New(root, t.TempDir())
	d.checkHarnessEnvLayout()
	assertChecks(t, d, []Check{
		{WARN, "harness-env", "no value for: API_TOKEN, LOCAL_KEY",
			"set it in ai-specs.env or run: ai-specs credentials set API_TOKEN"},
	})
}

// The .envrc block older versions wrote is a note, never a warning.
func TestCheckHarnessEnvLayoutOldEnvrcBlock(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, "[project]\nname = \"x\"\n")
	writeFile(t, filepath.Join(root, ".envrc"), canonicalEnvrc())
	d := New(root, t.TempDir())
	d.checkHarnessEnvLayout()
	assertChecks(t, d, []Check{
		{INFO, "envrc", ".envrc has an ai-specs block that ai-specs no longer needs",
			"it also loads the application's .env into the shell: keep it if you use that, otherwise delete the block"},
	})
}

func TestCheckHarnessEnvLayoutOAuthWithoutLogin(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_SPECS_HOME", t.TempDir())
	writeManifest(t, root, "[mcp.jinna]\ntype = \"http\"\nurl = \"https://example.invalid/mcp\"\noauth = { client_id = \"abc\" }\n")
	d := New(root, t.TempDir())
	d.checkHarnessEnvLayout()
	assertChecks(t, d, []Check{
		{WARN, "mcp-login", "jinna: not logged in", "run: ai-specs mcp login jinna"},
	})
}

func TestCheckHarnessEnvLayoutInvalidValue(t *testing.T) {
	root, home := envFixture(t, "env = { DEMO_MODE = \"$DEMO_MODE\" }\nenv_allowed = { DEMO_MODE = [\"on\", \"off\"] }\n")
	writeOwnerOnlyEnv(t, root, "DEMO_MODE=maybe\n")
	d := New(root, home)
	d.checkHarnessEnvLayout()
	assertChecks(t, d, []Check{
		{OK, "harness-env", "1 required MCP env value(s) set", ""},
		{WARN, "harness-env-value", "invalid value for DEMO_MODE (allowed: on, off)",
			"run ai-specs configure-recipes to pick a valid value"},
	})
}

// S5: a group/other-readable ai-specs.env is warned about with the exact fix,
// and the check never changes the file's mode.
func TestCheckHarnessEnvPermsWarnsWithoutFixing(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, "[project]\nname = \"x\"\n")
	path := filepath.Join(root, harnessEnvName)
	writeFile(t, path, "DEMO_KEY=aaa\n")
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	d := New(root, t.TempDir())
	d.checkHarnessEnvLayout()
	assertChecks(t, d, []Check{
		{WARN, "harness-env-perms", "ai-specs.env is accessible to group/other (mode 644)", "chmod 600 " + harnessEnvPath(d.Root)},
	})
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("mode after check: %o", fi.Mode().Perm())
	if got := fi.Mode().Perm(); got != 0o644 {
		t.Errorf("mode after check = %o, want 644 (doctor must not fix)", got)
	}
}

// An owner-only or absent ai-specs.env raises no permissions warning.
func TestCheckHarnessEnvPermsQuietWhenSafe(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, "[project]\nname = \"x\"\n")
	d := New(root, t.TempDir())
	d.checkHarnessEnvLayout()
	assertChecks(t, d, []Check{})
	path := filepath.Join(root, harnessEnvName)
	writeFile(t, path, "DEMO_KEY=aaa\n")
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	d.checkHarnessEnvLayout()
	assertChecks(t, d, []Check{})
}

// requiredEnvVars follows env_optional: an optional-only variable is not
// required, one a second preset leaves required stays required.
func TestRequiredEnvVarsHonoursEnvOptional(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	writeManifest(t, root, "[recipes.demo-a]\nenabled = true\n[recipes.demo-b]\nenabled = true\n")
	writeCatalogRecipe(t, home, "demo-a", catalogRecipe("demo-a",
		"\n[[provides.mcp]]\nid = \"preset-a\"\n"+
			"env = { OPT_ONLY = \"$OPT_ONLY\", SHARED = \"$SHARED\", REQ = \"$REQ\" }\n"+
			"env_optional = [\"OPT_ONLY\", \"SHARED\"]\n"))
	writeCatalogRecipe(t, home, "demo-b", catalogRecipe("demo-b",
		"\n[[provides.mcp]]\nid = \"preset-b\"\nenv = { SHARED = \"$SHARED\" }\n"))

	required := requiredEnvVars(root, home)
	if required["OPT_ONLY"] || !required["SHARED"] || !required["REQ"] || len(required) != 2 {
		t.Errorf("requiredEnvVars = %+v, want SHARED and REQ only", required)
	}
	if got := collectEnvVars(root, home)["OPT_ONLY"]; got != "optional for preset-a (demo-a)" {
		t.Errorf("OPT_ONLY purpose = %q", got)
	}
}
