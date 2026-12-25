package blackbox

// Ports tests/test_launcher_flip.py and tests/test_launcher_self_heal.py.
// Every case execs the real bin/ai-specs launcher through bash; nothing of its
// logic is re-implemented here. A local HTTP server stands in for the release
// download and PATH is a curated symlink farm with no Go toolchain (unless a
// case stubs `go`), so no case can reach the network or a real build.
//
// Not carried: Python's `_run(env_extra=<full env>)` branch (never used by a
// case) and the `_Server` helper (net/http/httptest replaces it).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

var lpVerbs = []string{"init", "sync", "sync-agent", "refresh-bundled", "add-dep", "skills",
	"doctor", "rules-audit", "recipe", "configure-recipes", "upgrade",
	"version", "hub", "help"}

const lpFake = "#!/bin/sh\nprintf 'NATIVE-DISPATCH'\nfor a in \"$@\"; do printf ' [%s]' \"$a\"; done\nprintf '\\n'\nexit 0\n"

const lpInstallURL = "https://raw.githubusercontent.com/parada1104/ai-specs-cli/main/install.sh"

// lpPayload is a stand-in native binary: it proves dispatch and stream separation.
const lpPayload = "#!/bin/sh\necho \"native $*\"\necho \"native-stderr\" >&2\nexit 3\n"

// lpTools is every external command the launcher may reach for.
var lpTools = []string{"awk", "bash", "cat", "chmod", "cp", "curl", "dirname", "grep", "head",
	"ls", "mkdir", "mktemp", "mv", "readlink", "rm", "sed", "sha256sum",
	"shasum", "sh", "stat", "tr", "uname"}

type lpResult struct {
	code           int
	stdout, stderr string
}

func lpExec(t *testing.T, env map[string]string, args ...string) lpResult {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bash, append([]string{filepath.Join(repoRoot, "bin", "ai-specs")}, args...)...)
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	code := 0
	if err := cmd.Run(); err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("running the launcher: %v", err)
		}
		code = ee.ExitCode()
	}
	return lpResult{code, so.String(), se.String()}
}

func lpLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

func lpWantLines(t *testing.T, what, got string, want []string) {
	t.Helper()
	if g := lpLines(got); !slices.Equal(g, want) {
		t.Errorf("%s lines:\n got %q\nwant %q", what, g, want)
	}
}

func lpEq(t *testing.T, what string, got, want any) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %#v, want %#v", what, got, want)
	}
}

func lpSum(b string) string {
	h := sha256.Sum256([]byte(b))
	return hex.EncodeToString(h[:])
}

func lpWrite(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func lpRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func lpExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// lpNames lists a directory's entry names (sorted by os.ReadDir).
func lpNames(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	return names
}

// lpVersioned is a stand-in CLI whose `version` verb mirrors the real one: it
// prints the VERSION file of AI_SPECS_HOME.
func lpVersioned(banner string) string {
	return "#!/bin/sh\n" +
		"if [ \"$#\" -eq 1 ] && [ \"$1\" = version ]; then\n" +
		"    cat \"${AI_SPECS_HOME}/VERSION\" 2>/dev/null || echo unknown\n" +
		"    exit 0\n" +
		"fi\n" +
		"echo \"" + banner + " $*\"\n" +
		"echo \"native-stderr\" >&2\n" +
		"exit 3\n"
}

func lpToolPath(t *testing.T, farm string) string {
	t.Helper()
	if err := os.MkdirAll(farm, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range lpTools {
		real, err := exec.LookPath(name)
		if err != nil || lpExists(filepath.Join(farm, name)) {
			continue
		}
		if err := os.Symlink(real, filepath.Join(farm, name)); err != nil {
			t.Fatal(err)
		}
	}
	return farm
}

// lpLoggingToolPath makes the hashers and curl append their arguments to log.
func lpLoggingToolPath(t *testing.T, farm, log string) string {
	t.Helper()
	path := lpToolPath(t, farm)
	for _, name := range []string{"shasum", "sha256sum", "curl"} {
		real, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		wrapper := filepath.Join(farm, name)
		if err := os.Remove(wrapper); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		lpWrite(t, wrapper, fmt.Sprintf("#!/bin/sh\nprintf \"%s %%s\\n\" \"$*\" >> \"%s\"\nexec \"%s\" \"$@\"\n", name, log, real), 0o755)
	}
	return path
}

// lpGoShim is a `go` that ignores its work and drops a known file at `-o`.
func lpGoShim(t *testing.T, farm, fakeOutput string) {
	t.Helper()
	lpWrite(t, filepath.Join(farm, "go"), "#!/bin/sh\nout=\"\"\nprev=\"\"\n"+
		"for a in \"$@\"; do\n    if [ \"$prev\" = \"-o\" ]; then out=\"$a\"; fi\n    prev=\"$a\"\ndone\n"+
		"[ -n \"$out\" ] || { echo \"go shim: no -o\" >&2; exit 9; }\n"+
		fmt.Sprintf("cp \"%s\" \"$out\" || exit 9\n", fakeOutput), 0o755)
}

// -- test_launcher_flip.py ---------------------------------------------------

func lpFlipRun(t *testing.T, fake, home string, args ...string) lpResult {
	t.Helper()
	return lpExec(t, map[string]string{
		"PATH": os.Getenv("PATH"), "HOME": home, "AI_SPECS_GO_BIN": fake,
		"LC_ALL": "C", "LANG": "C",
	}, args...)
}

func lpFlipFixture(t *testing.T) (fake, home string) {
	tmp := TempDir(t)
	fake = filepath.Join(tmp, "ai-specs-fake")
	lpWrite(t, fake, lpFake, 0o755)
	home = filepath.Join(tmp, "home")
	mustMkdir(t, home)
	return fake, home
}

// test_every_verb_reaches_the_native_binary_with_its_arguments
func TestLauncherPortEveryVerbReachesTheNativeBinaryWithItsArguments(t *testing.T) {
	fake, home := lpFlipFixture(t)
	for _, verb := range lpVerbs {
		t.Run(verb, func(t *testing.T) {
			r := lpFlipRun(t, fake, home, verb, "a1", "b2")
			lpEq(t, "exit code ("+r.stderr+")", r.code, 0)
			lpEq(t, "stdout", r.stdout, fmt.Sprintf("NATIVE-DISPATCH [%s] [a1] [b2]\n", verb))
		})
	}
}

// test_bare_invocation_passes_no_verb_to_the_binary
func TestLauncherPortBareInvocationPassesNoVerbToTheBinary(t *testing.T) {
	fake, home := lpFlipFixture(t)
	r := lpFlipRun(t, fake, home)
	lpEq(t, "exit code ("+r.stderr+")", r.code, 0)
	lpEq(t, "stdout", r.stdout, "NATIVE-DISPATCH\n")
}

// test_missing_binary_fails_loudly_and_never_runs_legacy_bash
func TestLauncherPortMissingBinaryFailsLoudlyAndNeverRunsLegacyBash(t *testing.T) {
	tmp := TempDir(t)
	home := filepath.Join(tmp, "home")
	empty := filepath.Join(tmp, "no-dist")
	mustMkdir(t, home)
	mustMkdir(t, empty)
	r := lpExec(t, map[string]string{
		"PATH": os.Getenv("PATH"), "HOME": home, "AI_SPECS_HOME": empty,
		"LC_ALL": "C", "LANG": "C",
	}, "doctor")
	lpEq(t, "exit code", r.code, 1)
	if !strings.Contains(r.stderr, "native binary not found") {
		t.Errorf("stderr lacks %q: %q", "native binary not found", r.stderr)
	}
	if !strings.Contains(r.stderr, "scripts/build-cli.sh") {
		t.Errorf("stderr lacks the build-cli.sh hint: %q", r.stderr)
	}
	lpEq(t, "stdout", r.stdout, "")
}

// -- test_launcher_self_heal.py ----------------------------------------------

type lpFix struct {
	t        *testing.T
	base     string
	home     string
	asset    string
	assets   string
	dist     string
	toolPath string
	srv      *httptest.Server
	mu       sync.Mutex
	reqs     []string
}

func lpNew(t *testing.T) *lpFix {
	t.Helper()
	osName := map[string]string{"darwin": "darwin", "linux": "linux"}[runtime.GOOS]
	arch := map[string]string{"arm64": "arm64", "amd64": "amd64"}[runtime.GOARCH]
	if osName == "" || arch == "" {
		t.Skipf("unsupported platform %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	f := &lpFix{t: t, base: TempDir(t), asset: "ai-specs-" + osName + "-" + arch}
	f.home = filepath.Join(f.base, "home")
	mustMkdir(t, filepath.Join(f.home, "bin"))
	lpWrite(t, filepath.Join(f.home, "VERSION"), "0.25.0\n", 0o644)
	mustMkdir(t, filepath.Join(f.base, "userhome"))
	f.assets = filepath.Join(f.base, "assets")
	mustMkdir(t, f.assets)
	files := http.FileServer(http.Dir(f.assets))
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.reqs = append(f.reqs, r.URL.Path)
		f.mu.Unlock()
		files.ServeHTTP(w, r)
	}))
	t.Cleanup(f.srv.Close)
	f.dist = filepath.Join(f.home, "dist", "ai-specs")
	f.toolPath = lpToolPath(t, filepath.Join(f.base, "path"))
	return f
}

func (f *lpFix) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.reqs)
}

func (f *lpFix) noRequests() {
	f.t.Helper()
	if r := f.requests(); len(r) != 0 {
		f.t.Errorf("unexpected requests: %q", r)
	}
}

func (f *lpFix) serve() { lpWrite(f.t, filepath.Join(f.assets, f.asset), lpPayload, 0o644) }

func (f *lpFix) trust(digest string, home, asset string) {
	if home == "" {
		home = f.home
	}
	if asset == "" {
		asset = f.asset
	}
	lpWrite(f.t, filepath.Join(home, "bin", "SHA256SUMS"), digest+"  "+asset+"\n", 0o644)
}

func (f *lpFix) setVersion(v string) {
	lpWrite(f.t, filepath.Join(f.home, "VERSION"), v+"\n", 0o644)
}

func (f *lpFix) run(path string, extra map[string]string, args ...string) lpResult {
	f.t.Helper()
	if path == "" {
		path = f.toolPath
	}
	env := map[string]string{
		"PATH": path, "HOME": filepath.Join(f.base, "userhome"),
		"AI_SPECS_HOME": f.home, "AI_SPECS_RELEASE_BASE": f.srv.URL,
		"LC_ALL": "C", "LANG": "C",
	}
	for k, v := range extra {
		env[k] = v
	}
	return lpExec(f.t, env, args...)
}

func (f *lpFix) fetchLine(home string) string {
	if home == "" {
		home = f.home
	}
	return fmt.Sprintf("ai-specs: no native binary at %s/dist/ai-specs; fetching %s from %s", home, f.asset, f.srv.URL)
}

func (f *lpFix) failureLines() []string {
	return []string{
		fmt.Sprintf("ai-specs: native binary not found at %s/dist/ai-specs", f.home),
		"  No verified release asset for this platform and no usable Go toolchain.",
		"  Re-run the installer: curl -fsSL " + lpInstallURL + " | bash",
		"  Or build it with scripts/build-cli.sh, point AI_SPECS_RELEASE_BASE" +
			" at a mirror, or set AI_SPECS_GO_BIN.",
	}
}

func (f *lpFix) installedLine() string {
	return fmt.Sprintf("ai-specs: installed %s at %s", f.asset, f.dist)
}

func (f *lpFix) outdatedLine() string {
	return fmt.Sprintf("ai-specs: outdated launcher copy at %s; fetching %s from %s", f.dist, f.asset, f.srv.URL)
}

func (f *lpFix) stampFields(home string) []string {
	if home == "" {
		home = f.home
	}
	return strings.Fields(lpRead(f.t, filepath.Join(home, "dist", "VERSION")))
}

func (f *lpFix) stampVersion() string { return f.stampFields("")[0] }

// distCopy writes an executable dist copy that reports `stamp` as its version
// and a legacy (digest-less) stamp.
func (f *lpFix) distCopy(stamp, banner string) string {
	payload := lpVersioned(banner)
	lpWrite(f.t, f.dist, payload, 0o755)
	lpWrite(f.t, filepath.Join(f.home, "dist", "VERSION"), stamp+"\n", 0o644)
	return payload
}

func lpMode(t *testing.T, path string) os.FileMode {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return st.Mode().Perm()
}

// test_a_verified_asset_is_installed_and_the_verb_runs
func TestLauncherPortVerifiedAssetIsInstalledAndTheVerbRuns(t *testing.T) {
	f := lpNew(t)
	f.serve()
	f.trust(lpSum(lpPayload), "", "")

	r := f.run("", nil, "version")

	lpEq(t, "exit code ("+r.stderr+")", r.code, 3)
	lpEq(t, "stdout", r.stdout, "native version\n")
	lpWantLines(t, "stderr", r.stderr, []string{f.fetchLine(""), f.installedLine(), "native-stderr"})
	lpEq(t, "installed bytes (the verified bytes are what gets installed)", lpRead(t, f.dist), lpPayload)
	lpEq(t, "mode", lpMode(t, f.dist), os.FileMode(0o755))
	if got := lpNames(t, filepath.Dir(f.dist)); !slices.Equal(got, []string{"VERSION", "ai-specs"}) {
		t.Errorf("dist entries = %q, want no temp file to survive a success", got)
	}
	lpEq(t, "request count", len(f.requests()), 1)
}

// The header of the real bin/SHA256SUMS names assets in comments, in the column
// the digest lookup reads.
func TestLauncherPortIgnoresAssetNamesInDigestComments(t *testing.T) {
	f := lpNew(t)
	f.serve()
	lpWrite(t, filepath.Join(f.home, "bin", "SHA256SUMS"),
		"#     "+f.asset+" ai-specs-other\n"+lpSum(lpPayload)+"  "+f.asset+"\n", 0o644)

	r := f.run("", nil, "version")

	lpEq(t, "stdout ("+r.stderr+")", r.stdout, "native version\n")
}

// test_a_digest_mismatch_installs_nothing
func TestLauncherPortDigestMismatchInstallsNothing(t *testing.T) {
	f := lpNew(t)
	f.serve()
	f.trust(lpSum("some other build"), "", "")

	r := f.run("", nil, "version")

	lpEq(t, "exit code", r.code, 1)
	lpEq(t, "stdout", r.stdout, "")
	lpWantLines(t, "stderr", r.stderr, append([]string{
		f.fetchLine(""),
		fmt.Sprintf("ai-specs: warning: %s did not match the committed digest; discarding the download", f.asset),
	}, f.failureLines()...))
	if lpExists(f.dist) {
		t.Error("unverified bytes must never be installed")
	}
	if got := lpNames(t, filepath.Dir(f.dist)); len(got) != 0 {
		t.Errorf("the discarded download must not be left behind: %q", got)
	}
}

// test_no_committed_digest_means_no_download_and_a_go_build
func TestLauncherPortNoCommittedDigestMeansNoDownloadAndAGoBuild(t *testing.T) {
	f := lpNew(t)
	// The trust root names another platform: no digest for this one.
	f.trust(lpSum("another platform"), "", "ai-specs-plan9-vax")
	farm := filepath.Join(f.base, "path-with-go")
	mustMkdir(t, farm)
	fakeBuild := filepath.Join(f.base, "fake-build")
	lpWrite(t, fakeBuild, lpPayload, 0o644)
	lpGoShim(t, farm, fakeBuild)

	r := f.run(farm+string(os.PathListSeparator)+f.toolPath, nil, "version")

	lpEq(t, "exit code ("+r.stderr+")", r.code, 3)
	lpEq(t, "stdout", r.stdout, "native version\n")
	lpWantLines(t, "stderr", r.stderr, []string{
		"ai-specs: no verified asset for this platform; building locally with go",
		"ai-specs: built and installed " + f.dist,
		"native-stderr",
	})
	lpEq(t, "built bytes", lpRead(t, f.dist), lpPayload)
	lpEq(t, "mode", lpMode(t, f.dist), os.FileMode(0o755))
	f.noRequests()
}

// test_a_pinned_missing_binary_keeps_the_legacy_failure
func TestLauncherPortPinnedMissingBinaryKeepsTheLegacyFailure(t *testing.T) {
	f := lpNew(t)
	f.serve()
	f.trust(lpSum(lpPayload), "", "")
	pinned := filepath.Join(f.base, "pinned", "ai-specs")

	r := f.run("", map[string]string{"AI_SPECS_GO_BIN": pinned}, "version")

	lpEq(t, "exit code", r.code, 1)
	lpEq(t, "stdout", r.stdout, "")
	lpWantLines(t, "stderr (an explicitly pinned binary is never replaced)", r.stderr, []string{
		"ai-specs: native binary not found at " + pinned,
		"Build it with scripts/build-cli.sh, or set AI_SPECS_GO_BIN.",
	})
	f.noRequests()
	if lpExists(filepath.Join(f.home, "dist")) {
		t.Error("a pinned missing binary must not create dist/")
	}
}

// test_an_existing_dist_binary_is_exec_directly
func TestLauncherPortExistingDistBinaryIsExecDirectly(t *testing.T) {
	f := lpNew(t)
	lpWrite(t, f.dist, lpPayload, 0o755)
	f.serve()
	f.trust(lpSum(lpPayload), "", "")

	r := f.run("", nil, "version")

	lpEq(t, "exit code ("+r.stderr+")", r.code, 3)
	lpEq(t, "stdout", r.stdout, "native version\n")
	lpEq(t, "stderr (an existing binary means no acquisition at all)", r.stderr, "native-stderr\n")
	f.noRequests()
	lpEq(t, "stamp version (a copy proven current by its committed digest is stamped)", f.stampVersion(), "0.25.0")
	lpEq(t, "stamp fields ('<version> <sha256> <size>:<mtime>:<ctime>:<inode>')", len(f.stampFields("")), 3)
}

// test_an_outdated_dist_copy_is_replaced_before_the_verb_runs
func TestLauncherPortOutdatedDistCopyIsReplacedBeforeTheVerbRuns(t *testing.T) {
	f := lpNew(t)
	f.setVersion("0.26.0")
	f.distCopy("0.25.0", "stale")
	f.serve()
	f.trust(lpSum(lpPayload), "", "")

	r := f.run("", nil, "version")

	lpEq(t, "exit code ("+r.stderr+")", r.code, 3)
	lpEq(t, "stdout", r.stdout, "native version\n")
	lpWantLines(t, "stderr", r.stderr, []string{f.outdatedLine(), f.installedLine(), "native-stderr"})
	lpEq(t, "dist bytes (the stale copy must be replaced, not executed)", lpRead(t, f.dist), lpPayload)
	lpEq(t, "stamp version (stamped with the version it was verified for)", f.stampVersion(), "0.26.0")
	lpEq(t, "request count", len(f.requests()), 1)
}

// test_a_dist_copy_reporting_the_checkout_version_runs_without_a_request
func TestLauncherPortDistCopyReportingTheCheckoutVersionRunsWithoutARequest(t *testing.T) {
	f := lpNew(t)
	f.distCopy("0.25.0", "native")
	f.serve()
	f.trust(lpSum(lpVersioned("native")), "", "")

	r := f.run("", nil, "version")

	lpEq(t, "exit code ("+r.stderr+")", r.code, 0)
	lpEq(t, "stdout", r.stdout, "0.25.0\n")
	lpEq(t, "stderr", r.stderr, "")
	f.noRequests()
}

// test_a_newer_version_file_alone_never_triggers_a_download
func TestLauncherPortNewerVersionFileAloneNeverTriggersADownload(t *testing.T) {
	f := lpNew(t)
	f.distCopy("0.25.0", "native")
	old, newer := time.Unix(0, 0), time.Unix(1<<31-1, 0)
	if err := os.Chtimes(f.dist, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(f.home, "VERSION"), newer, newer); err != nil {
		t.Fatal(err)
	}
	f.serve()
	f.trust(lpSum(lpVersioned("native")), "", "")

	r := f.run("", nil, "version")

	lpEq(t, "exit code ("+r.stderr+")", r.code, 0)
	lpEq(t, "stdout", r.stdout, "0.25.0\n")
	f.noRequests()
}

// test_an_outdated_copy_that_cannot_be_replaced_warns_once_and_still_runs
func TestLauncherPortOutdatedCopyThatCannotBeReplacedWarnsOnceAndStillRuns(t *testing.T) {
	f := lpNew(t)
	f.setVersion("0.26.0")
	f.distCopy("0.25.0", "stale")

	r := f.run("", nil, "version")

	lpEq(t, "exit code ("+r.stderr+")", r.code, 0)
	lpEq(t, "stdout (the existing copy still serves the verb)", r.stdout, "0.26.0\n")
	lpEq(t, "dist bytes (the failed refresh must not touch the copy)", lpRead(t, f.dist), lpVersioned("stale"))
	lpWantLines(t, "stderr (exactly one warning line naming the version and the fix)", r.stderr, []string{
		"ai-specs: warning: could not verify the installed binary for" +
			fmt.Sprintf(" version 0.26.0 (no committed digest for %s);", f.asset) +
			" re-run install.sh or run 'ai-specs upgrade' to reinstall it",
	})
	lpEq(t, "stamp version (a failed refresh leaves the copy untouched)", f.stampVersion(), "0.25.0")
}

// test_rejected_dist_refresh_emits_one_warning
func TestLauncherPortRejectedDistRefreshEmitsOneWarning(t *testing.T) {
	f := lpNew(t)
	stale := f.distCopy("0.24.0", "stale")
	f.serve()
	f.trust(lpSum("other artifact"), "", "")

	r := f.run("", nil, "probe")

	lpEq(t, "exit code ("+r.stderr+")", r.code, 3)
	lpEq(t, "dist bytes", lpRead(t, f.dist), stale)
	lpWantLines(t, "stderr (the failed refresh may not leak fetch progress or curl output)", r.stderr, []string{
		"ai-specs: warning: could not verify the installed binary for" +
			fmt.Sprintf(" version 0.25.0 (%s did not match the committed", f.asset) +
			" digest); re-run install.sh or run 'ai-specs upgrade' to" +
			" reinstall it",
		"native-stderr",
	})
	if got := f.requests(); !slices.Equal(got, []string{"/" + f.asset}) {
		t.Errorf("requests = %q, want the verified asset attempted exactly once", got)
	}
}

// test_a_downgrade_fetches_the_verified_older_asset_once
func TestLauncherPortDowngradeFetchesTheVerifiedOlderAssetOnce(t *testing.T) {
	f := lpNew(t)
	f.setVersion("0.24.0")
	f.distCopy("0.25.0", "newer")
	f.serve()
	f.trust(lpSum(lpPayload), "", "")

	r := f.run("", nil, "version")

	lpEq(t, "exit code ("+r.stderr+")", r.code, 3)
	lpEq(t, "stdout", r.stdout, "native version\n")
	lpWantLines(t, "stderr", r.stderr, []string{f.outdatedLine(), f.installedLine(), "native-stderr"})
	lpEq(t, "dist bytes", lpRead(t, f.dist), lpPayload)
	lpEq(t, "stamp version", f.stampVersion(), "0.24.0")
	lpEq(t, "request count (the verified older asset is fetched once)", len(f.requests()), 1)
}

// test_a_stamp_bound_to_another_binary_is_not_proof
func TestLauncherPortStampBoundToAnotherBinaryIsNotProof(t *testing.T) {
	f := lpNew(t)
	f.setVersion("0.26.0")
	current := lpVersioned("native")
	f.distCopy("0.26.0", "native") // legacy, unbound stamp
	lpWrite(t, filepath.Join(f.assets, f.asset), current, 0o644)
	f.trust(lpSum(current), "", "")

	first := f.run("", nil, "version")

	lpEq(t, "first exit code ("+first.stderr+")", first.code, 0)
	lpEq(t, "first stdout", first.stdout, "0.26.0\n")
	f.noRequests()
	if stamp := f.stampFields(""); len(stamp) != 3 {
		t.Errorf("the admitted copy must be bound to its bytes: %q", stamp)
	}

	// Same version string, different (older) bytes, stamp untouched.
	lpWrite(t, f.dist, lpVersioned("older"), 0o755)
	lpWrite(t, filepath.Join(f.assets, f.asset), lpPayload, 0o644)
	f.trust(lpSum(lpPayload), "", "")

	r := f.run("", nil, "probe")

	lpEq(t, "exit code ("+r.stderr+")", r.code, 3)
	lpWantLines(t, "stderr (a stamp that no longer binds the binary proves nothing)", r.stderr,
		[]string{f.outdatedLine(), f.installedLine(), "native-stderr"})
	lpEq(t, "dist bytes", lpRead(t, f.dist), lpPayload)
}

// test_a_same_size_copy_with_a_restored_mtime_is_not_trusted
func TestLauncherPortSameSizeCopyWithARestoredMtimeIsNotTrusted(t *testing.T) {
	f := lpNew(t)
	f.setVersion("0.26.0")
	current := lpVersioned("stale")
	f.distCopy("0.26.0", "stale") // legacy, unbound stamp
	lpWrite(t, filepath.Join(f.assets, f.asset), current, 0o644)
	f.trust(lpSum(current), "", "")

	bound := f.run("", nil, "version")

	lpEq(t, "bound exit code ("+bound.stderr+")", bound.code, 0)
	lpEq(t, "bound stdout", bound.stdout, "0.26.0\n")
	f.noRequests()
	st, err := os.Stat(f.dist)
	if err != nil {
		t.Fatal(err)
	}
	mtime := st.ModTime()

	// The cache key carries the ctime in whole seconds: cross a second boundary
	// so the swap cannot share the stamp's ctime.
	now := time.Now()
	time.Sleep(now.Truncate(time.Second).Add(time.Second + 10*time.Millisecond).Sub(now))
	replacement := lpVersioned("older")
	lpEq(t, "replacement size (the swap must keep the file size identical)", len(replacement), len(current))
	if err := os.WriteFile(f.dist, []byte(replacement), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(f.dist, mtime, mtime); err != nil {
		t.Fatal(err)
	}

	log := filepath.Join(f.base, "calls.log")
	path := lpLoggingToolPath(t, filepath.Join(f.base, "path-logged"), log)
	r := f.run(path, nil, "probe")

	lpEq(t, "dist bytes (the swapped copy must be re-verified and replaced)", lpRead(t, f.dist), current)
	lpEq(t, "stdout", r.stdout, "stale probe\n")
	if got := f.requests(); !slices.Equal(got, []string{"/" + f.asset}) {
		t.Errorf("requests = %q, want the bound copy re-acquired once", got)
	}
	n := 0
	for _, line := range lpLines(lpRead(t, log)) {
		if strings.Contains(line, f.dist) {
			n++
		}
	}
	lpEq(t, "hashes of the existing copy ("+lpRead(t, log)+")", n, 1)
}

// test_a_pinned_binary_is_never_version_checked_or_replaced
func TestLauncherPortPinnedBinaryIsNeverVersionCheckedOrReplaced(t *testing.T) {
	f := lpNew(t)
	f.setVersion("0.26.0")
	pinned := filepath.Join(f.base, "pinned", "ai-specs")
	lpWrite(t, pinned, "#!/bin/sh\necho 0.1.0\n", 0o755)
	f.serve()
	f.trust(lpSum(lpPayload), "", "")

	r := f.run("", map[string]string{"AI_SPECS_GO_BIN": pinned}, "version")

	lpEq(t, "exit code ("+r.stderr+")", r.code, 0)
	lpEq(t, "stdout", r.stdout, "0.1.0\n")
	lpEq(t, "stderr", r.stderr, "")
	f.noRequests()
	if lpExists(filepath.Join(f.home, "dist")) {
		t.Error("a pinned binary is never replaced: dist/ must not exist")
	}
}

// test_a_symlinked_home_receives_dist_under_its_real_directory
func TestLauncherPortSymlinkedHomeReceivesDistUnderItsRealDirectory(t *testing.T) {
	f := lpNew(t)
	real := filepath.Join(f.base, "real-home")
	mustMkdir(t, filepath.Join(real, "bin"))
	lpWrite(t, filepath.Join(real, "VERSION"), "0.25.0\n", 0o644)
	f.serve()
	f.trust(lpSum(lpPayload), real, "")
	link := filepath.Join(f.base, "linked-home")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}

	r := f.run("", map[string]string{"AI_SPECS_HOME": link}, "version")

	lpEq(t, "exit code ("+r.stderr+")", r.code, 3)
	lpEq(t, "stdout", r.stdout, "native version\n")
	lpWantLines(t, "stderr", r.stderr, []string{
		f.fetchLine(real),
		fmt.Sprintf("ai-specs: installed %s at %s/dist/ai-specs", f.asset, real),
		"native-stderr",
	})
	lpEq(t, "stamp version (the stamp lands under the canonical home)", f.stampFields(real)[0], "0.25.0")
	lpEq(t, "dist bytes (the canonical home directory receives dist/)",
		lpRead(t, filepath.Join(real, "dist", "ai-specs")), lpPayload)
}

// test_a_home_that_is_not_a_checkout_creates_nothing_and_downloads_nothing
func TestLauncherPortHomeThatIsNotACheckoutCreatesNothingAndDownloadsNothing(t *testing.T) {
	f := lpNew(t)
	bogus := filepath.Join(f.base, "not-a-checkout")
	mustMkdir(t, bogus)
	f.serve()
	f.trust(lpSum(lpPayload), "", "")

	r := f.run("", map[string]string{"AI_SPECS_HOME": bogus}, "version")

	lpEq(t, "exit code", r.code, 1)
	lpEq(t, "stdout", r.stdout, "")
	want := fmt.Sprintf("ai-specs: %s is not an ai-specs checkout (no VERSION file); check AI_SPECS_HOME", bogus)
	if !slices.Contains(lpLines(r.stderr), want) {
		t.Errorf("stderr lacks %q:\n%s", want, r.stderr)
	}
	if lpExists(filepath.Join(bogus, "dist")) {
		t.Error("no dist/ may be created")
	}
	f.noRequests()
}
