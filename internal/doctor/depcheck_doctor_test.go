package doctor

// Ported from tests/test_dep_check.py: the doctor-level `recipe-dep` contract.
// Every test runs the whole roster (Run + Report) against an on-disk install
// catalog and asserts the RENDERED rows and the exit code. PATH is the only
// lever over the binary probe, so it holds nothing but the test's stub
// executables (and sh): a binary without a stub is absent by construction.
//
// Severity contract: OK found and usable (min_version met or undeclared), WARN
// a required dep missing/unusable (below-minimum included), INFO an optional
// dep missing; exit 1 iff at least one ERROR row, and recipe-dep is never ERROR.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

type depRow struct{ sev, body string }

var depRowRe = regexp.MustCompile(`^\s*(OK|INFO|WARN|ERROR)\s+recipe-dep\s+(.*)$`)

type depFixture struct {
	t       *testing.T
	root    string
	home    string
	stubDir string
}

// newDepFixture isolates PATH to the stub directory plus `sh`, which the
// version probe needs (`sh -c <version_check>`), and a fresh CLI home.
func newDepFixture(t *testing.T) *depFixture {
	t.Helper()
	f := &depFixture{t: t, root: t.TempDir(), home: t.TempDir(), stubDir: t.TempDir()}
	shDir := t.TempDir()
	if err := os.Symlink("/bin/sh", filepath.Join(shDir, "sh")); err != nil {
		t.Fatalf("link sh: %v", err)
	}
	t.Setenv("PATH", f.stubDir+string(os.PathListSeparator)+shDir)
	return f
}

func (f *depFixture) stub(name, body string) {
	f.t.Helper()
	path := filepath.Join(f.stubDir, name)
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		f.t.Fatalf("write stub %s: %v", name, err)
	}
}

// project materializes catalog recipes (id -> dep toml) and a manifest enabling
// all of them, with the bundled cache pre-seeded so only the dep check under
// test can influence the exit code.
func (f *depFixture) project(recipes map[string]string) {
	f.t.Helper()
	manifest := "[project]\nname = \"demo\"\n\n[agents]\nenabled = []\n\n"
	for id, body := range recipes {
		writeCatalogRecipe(f.t, f.home, id, catalogRecipe(id, "\n"+body))
		manifest += "[recipes." + id + "]\nenabled = true\nversion = \"1.0\"\n\n"
	}
	writeManifest(f.t, f.root, manifest)
	writeFile(f.t, filepath.Join(f.root, "AGENTS.md"), "# agents\n")
	writeFile(f.t, filepath.Join(f.root, "ai-specs", "commands", "placeholder.md"), "# placeholder\n")
	d := New(f.root, f.home)
	for _, skill := range bundledSkillNames() {
		if err := os.MkdirAll(filepath.Join(d.bundledSkillsRoot(), "skills", skill), 0o755); err != nil {
			f.t.Fatalf("seed bundled skill: %v", err)
		}
	}
	for _, command := range bundledCommandNames() {
		writeFile(f.t, filepath.Join(d.bundledCommandsRoot(), command+".md"), "# bundled\n")
	}
}

// doctor runs the full roster and returns the exit code and the rendered rows.
func (f *depFixture) doctor() (int, []depRow) {
	f.t.Helper()
	d := New(f.root, f.home)
	code := d.Run()
	var out bytes.Buffer
	d.Report(&out)
	var rows []depRow
	for _, line := range strings.Split(out.String(), "\n") {
		if m := depRowRe.FindStringSubmatch(line); m != nil {
			rows = append(rows, depRow{m[1], m[2]})
		}
	}
	return code, rows
}

func cliDep(binary, purpose string, required bool, extra ...string) string {
	body := "[[deps.cli]]\nbinary = \"" + binary + "\"\npurpose = \"" + purpose + "\"\nrequired = "
	if required {
		body += "true\n"
	} else {
		body += "false\n"
	}
	for i := 0; i+1 < len(extra); i += 2 {
		body += extra[i] + " = \"" + extra[i+1] + "\"\n"
	}
	return body
}

func (f *depFixture) requireRow(rows []depRow, sev, body string) {
	f.t.Helper()
	for _, r := range rows {
		if r.sev == sev && r.body == body {
			return
		}
	}
	f.t.Errorf("missing row {%s %q} in %+v", sev, body, rows)
}

func (f *depFixture) requireRowContaining(rows []depRow, sev, part string) depRow {
	f.t.Helper()
	for _, r := range rows {
		if r.sev == sev && strings.Contains(r.body, part) {
			return r
		}
	}
	f.t.Fatalf("no %s row containing %q in %+v", sev, part, rows)
	return depRow{}
}

func (f *depFixture) forbidOKRow(rows []depRow, part string) {
	f.t.Helper()
	for _, r := range rows {
		if r.sev == "OK" && strings.Contains(r.body, part) {
			f.t.Errorf("unexpected OK row %+v", r)
		}
	}
}

func requireExit(t *testing.T, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("exit code = %d, want %d", got, want)
	}
}

const shOK = "#!/bin/sh\nexit 0\n"

// tests/test_dep_check.py::test_found_binary_ok
func TestDoctorRecipeDepFoundBinaryOK(t *testing.T) {
	f := newDepFixture(t)
	f.project(map[string]string{"demo-recipe": cliDep("gh", "PRs", true, "install_url", "https://cli.github.com/")})
	f.stub("gh", shOK)
	code, rows := f.doctor()
	requireExit(t, code, 0)
	f.requireRow(rows, "OK", "gh available for demo-recipe")
}

// tests/test_dep_check.py::test_missing_binary_not_ok
func TestDoctorRecipeDepMissingBinaryWarnsAndExitsZero(t *testing.T) {
	f := newDepFixture(t)
	f.project(map[string]string{"demo-recipe": cliDep("gh", "PRs", true, "install_url", "https://cli.github.com/")})
	code, rows := f.doctor()
	warn := f.requireRowContaining(rows, "WARN", "gh missing/unusable for demo-recipe")
	if !strings.Contains(warn.body, "https://cli.github.com/") {
		t.Errorf("WARN row lacks the install url: %q", warn.body)
	}
	requireExit(t, code, 0)
}

// tests/test_dep_check.py::test_version_meets_min
func TestDoctorRecipeDepVersionMeetsMin(t *testing.T) {
	f := newDepFixture(t)
	f.project(map[string]string{"demo-recipe": cliDep("verok", "versioned", true,
		"version_check", "verok --version", "min_version", "2.0.0")})
	f.stub("verok", "#!/bin/sh\necho \"verok 2.40.0\"\n")
	code, rows := f.doctor()
	requireExit(t, code, 0)
	f.requireRow(rows, "OK", "verok available for demo-recipe")
}

// tests/test_dep_check.py::test_version_below_min
func TestDoctorRecipeDepVersionBelowMinWarns(t *testing.T) {
	f := newDepFixture(t)
	f.project(map[string]string{"demo-recipe": cliDep("verlow", "versioned", true,
		"version_check", "verlow --version", "min_version", "2.0.0")})
	f.stub("verlow", "#!/bin/sh\necho \"verlow 1.9.0\"\n")
	_, rows := f.doctor()
	f.requireRowContaining(rows, "WARN", "verlow missing/unusable for demo-recipe")
	f.forbidOKRow(rows, "verlow")
}

// tests/test_dep_check.py::test_unparseable_version_does_not_block
func TestDoctorRecipeDepUnparseableVersionDoesNotBlock(t *testing.T) {
	f := newDepFixture(t)
	f.project(map[string]string{"demo-recipe": cliDep("verweird", "versioned", true,
		"version_check", "verweird --version", "min_version", "2.0.0")})
	f.stub("verweird", "#!/bin/sh\necho weird\n")
	code, rows := f.doctor()
	requireExit(t, code, 0)
	f.requireRow(rows, "OK", "verweird available for demo-recipe")
}

// tests/test_dep_check.py::test_optional_missing_not_failure
func TestDoctorRecipeDepOptionalMissingIsInfoAndExitsZero(t *testing.T) {
	f := newDepFixture(t)
	f.project(map[string]string{"demo-recipe": cliDep("optool", "nice to have", false)})
	code, rows := f.doctor()
	f.requireRowContaining(rows, "INFO", "optional optool not found for demo-recipe")
	requireExit(t, code, 0)
}

// tests/test_dep_check.py::test_version_check_subprocess_error_degrades
func TestDoctorRecipeDepFailingVersionProbeDegrades(t *testing.T) {
	f := newDepFixture(t)
	f.project(map[string]string{"demo-recipe": cliDep("verfail", "versioned", true,
		"version_check", "verfail --version", "min_version", "2.0.0")})
	f.stub("verfail", "#!/bin/sh\nexit 1\n")
	code, rows := f.doctor()
	requireExit(t, code, 0)
	f.requireRow(rows, "OK", "verfail available for demo-recipe")
}

// tests/test_dep_check.py::test_check_project_deps_aggregates
func TestDoctorRecipeDepAggregatesAcrossRecipes(t *testing.T) {
	f := newDepFixture(t)
	f.project(map[string]string{
		"alpha": cliDep("tool-a", "A", true),
		"beta":  cliDep("tool-b", "B", true),
	})
	f.stub("tool-a", shOK)
	f.stub("tool-b", shOK)
	code, rows := f.doctor()
	requireExit(t, code, 0)
	f.requireRow(rows, "OK", "tool-a available for alpha")
	f.requireRow(rows, "OK", "tool-b available for beta")
}

func providerDep() string {
	return cliDep("jinna", "provider", true,
		"install_url", "https://github.com/parada1104/jinna-provider/releases", "min_version", "0.1.0") +
		"installer = \"github-release\"\nrepository = \"parada1104/jinna-provider\"\nrelease_policy = \"latest-stable\"\n"
}

// stageManagedRelease writes a verified managed provider release into the home cache.
func (f *depFixture) stageManagedRelease() {
	f.t.Helper()
	target := runtime.GOOS + "-" + runtime.GOARCH
	script := "#!/bin/sh\necho \"jinna 0.1.0\"\n"
	dir := filepath.Join(f.home, "cache", "bin", "jinna", "0.1.0", target)
	writeFile(f.t, filepath.Join(dir, "install.json"), "")
	if err := os.WriteFile(filepath.Join(dir, "jinna"), []byte(script), 0o755); err != nil {
		f.t.Fatalf("write managed binary: %v", err)
	}
	sum := sha256.Sum256([]byte(script))
	receipt, err := json.Marshal(map[string]string{
		"status":        "verified",
		"repository":    "parada1104/jinna-provider",
		"target":        target,
		"release_tag":   "0.1.0",
		"binary_sha256": hex.EncodeToString(sum[:]),
	})
	if err != nil {
		f.t.Fatalf("marshal receipt: %v", err)
	}
	writeFile(f.t, filepath.Join(dir, "install.json"), string(receipt))
}

// snapshotTree maps every path under root to its mode and content hash.
func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		entry := info.Mode().String()
		if info.Mode().IsRegular() {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(raw)
			entry += " " + hex.EncodeToString(sum[:])
		}
		snap[rel] = entry
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return snap
}

func requireCacheUnchanged(t *testing.T, before, after map[string]string) {
	t.Helper()
	if !reflect.DeepEqual(before, after) {
		t.Errorf("passive check mutated the cache:\nbefore %v\nafter  %v", before, after)
	}
}

// tests/test_dep_check.py::test_github_release_dep_reports_resolution_without_downloading
func TestDoctorRecipeDepGithubReleaseResolvesManagedWithoutMutatingCache(t *testing.T) {
	f := newDepFixture(t)
	f.project(map[string]string{"demo-recipe": providerDep()})
	f.stageManagedRelease()
	before := snapshotTree(t, filepath.Join(f.home, "cache"))
	code, rows := f.doctor()
	requireExit(t, code, 0)
	f.requireRow(rows, "OK", "jinna available for demo-recipe")
	requireCacheUnchanged(t, before, snapshotTree(t, filepath.Join(f.home, "cache")))
}

// tests/test_dep_check.py::test_github_release_dep_unresolved_is_not_ok
func TestDoctorRecipeDepGithubReleaseUnresolvedWarnsWithoutMutatingCache(t *testing.T) {
	f := newDepFixture(t)
	f.project(map[string]string{"demo-recipe": providerDep()})
	before := snapshotTree(t, filepath.Join(f.home, "cache"))
	code, rows := f.doctor()
	f.requireRowContaining(rows, "WARN", "jinna missing/unusable for demo-recipe")
	f.forbidOKRow(rows, "jinna")
	requireExit(t, code, 0)
	requireCacheUnchanged(t, before, snapshotTree(t, filepath.Join(f.home, "cache")))
}

// tests/test_dep_check.py::test_version_ge: zero-padding ((2,0) >= (2,0,0)),
// major-only compares ((10,) >= (9,)) and the failing direction ((2,0) < (2,1)).
func TestDoctorRecipeDepVersionComparison(t *testing.T) {
	f := newDepFixture(t)
	f.project(map[string]string{"demo-recipe": cliDep("pad-a", "pad", true, "version_check", "pad-a --version", "min_version", "2.0.0") +
		cliDep("big-b", "big", true, "version_check", "big-b --version", "min_version", "9") +
		cliDep("low-c", "low", true, "version_check", "low-c --version", "min_version", "2.1")})
	f.stub("pad-a", "#!/bin/sh\necho \"pad-a 2.0\"\n")
	f.stub("big-b", "#!/bin/sh\necho \"big-b 10\"\n")
	f.stub("low-c", "#!/bin/sh\necho \"low-c 2.0\"\n")
	_, rows := f.doctor()
	f.requireRow(rows, "OK", "pad-a available for demo-recipe")
	f.requireRow(rows, "OK", "big-b available for demo-recipe")
	f.requireRowContaining(rows, "WARN", "low-c missing/unusable for demo-recipe")
}

// tests/test_dep_check.py::test_parse_version: 2.40.0 < 2.40.1 proves the probe
// output parsed to exactly (2, 40, 0); text without digits does not block.
func TestDoctorRecipeDepVersionParsing(t *testing.T) {
	f := newDepFixture(t)
	f.project(map[string]string{"demo-recipe": cliDep("mix-a", "parse", true, "version_check", "mix-a --version", "min_version", "2.40.1") +
		cliDep("mix-b", "parse", true, "version_check", "mix-b --version", "min_version", "2.40.0") +
		cliDep("nop-c", "parse", true, "version_check", "nop-c --version", "min_version", "2.0.0")})
	f.stub("mix-a", "#!/bin/sh\necho \"mix-a 2.40.0\"\n")
	f.stub("mix-b", "#!/bin/sh\necho \"mix-b 2.40.0\"\n")
	f.stub("nop-c", "#!/bin/sh\necho nope\n")
	_, rows := f.doctor()
	f.requireRowContaining(rows, "WARN", "mix-a missing/unusable for demo-recipe")
	f.requireRow(rows, "OK", "mix-b available for demo-recipe")
	f.requireRow(rows, "OK", "nop-c available for demo-recipe")
}
