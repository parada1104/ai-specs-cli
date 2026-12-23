package blackbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Ports of tests/test_install_{binary_entry,dist_copy,legacy_lib_dirt,
// narrow_checkout,no_lib_chmod,no_python}.py. Everything runs `bash install.sh`
// against a fixture git repo; the release asset comes from a local HTTP server
// (or a file:// base), so there is no network and no Go toolchain involved.

type instPortEnv struct {
	base, source, assets, release string
	payload                       []byte
}

type instPortOpts struct {
	digest   string            // committed digest; defaults to sha256(payload)
	extra    map[string]string // extra tracked files in the fixture repo
	launcher []byte            // bin/ai-specs in the fixture repo
	fileBase bool              // serve the asset through file:// instead of HTTP
}

type instPortRun struct {
	home, bin, shell, path string
}

func instPortAsset(t *testing.T) string {
	t.Helper()
	osName := map[string]string{"darwin": "darwin", "linux": "linux"}[runtime.GOOS]
	arch := map[string]string{"arm64": "arm64", "amd64": "amd64"}[runtime.GOARCH]
	if osName == "" || arch == "" {
		t.Skipf("unsupported platform %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	return "ai-specs-" + osName + "-" + arch
}

func instPortSHA(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func instPortGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func instPortSetup(t *testing.T, payload []byte, o instPortOpts) *instPortEnv {
	t.Helper()
	asset := instPortAsset(t)
	e := &instPortEnv{base: TempDir(t), payload: payload}
	e.assets = filepath.Join(e.base, "assets")
	e.source = filepath.Join(e.base, "source")
	mustMkdir(t, e.assets)
	if err := os.WriteFile(filepath.Join(e.assets, asset), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	if o.fileBase {
		e.release = "file://" + e.assets
	} else {
		srv := httptest.NewServer(http.FileServer(http.Dir(e.assets)))
		t.Cleanup(srv.Close)
		e.release = srv.URL
	}
	digest := o.digest
	if digest == "" {
		digest = instPortSHA(payload)
	}
	launcher := o.launcher
	if launcher == nil {
		launcher = []byte("#!/bin/sh\nexit 0\n")
	}
	WriteFile(t, filepath.Join(e.source, "VERSION"), "1.0.0\n")
	WriteFile(t, filepath.Join(e.source, "bin", "ai-specs"), string(launcher))
	WriteFile(t, filepath.Join(e.source, "bin", "SHA256SUMS"), digest+"  "+asset+"\n")
	for name, content := range o.extra {
		WriteFile(t, filepath.Join(e.source, name), content)
	}
	instPortGit(t, e.source, "init", "-b", "main")
	instPortGit(t, e.source, "add", ".")
	instPortGit(t, e.source, "commit", "-m", "init")
	return e
}

func (e *instPortEnv) home() string { return filepath.Join(e.base, "home") }
func (e *instPortEnv) bin() string  { return filepath.Join(e.base, "bin") }

func (e *instPortEnv) install(t *testing.T, r instPortRun) Result {
	t.Helper()
	if r.home == "" {
		r.home = e.home()
	}
	if r.bin == "" {
		r.bin = e.bin()
	}
	if r.shell == "" {
		r.shell = "bash"
	}
	if r.path == "" {
		r.path = os.Getenv("PATH")
	}
	userHome := filepath.Join(e.base, "userhome")
	mustMkdir(t, userHome)
	instPortTelemetryOff(t, userHome)
	env := []string{
		"PATH=" + r.path, "HOME=" + userHome,
		"AI_SPECS_HOME=" + r.home, "INSTALL_BIN=" + r.bin,
		"AI_SPECS_REPO=" + e.source, "AI_SPECS_REF=main",
		"AI_SPECS_RELEASE_BASE=" + e.release,
		"AI_SPECS_TRUST_ROOT_FILE=" + filepath.Join(r.home, "bin", "SHA256SUMS"),
		"LC_ALL=C", "LANG=C",
	}
	return instPortExec(t, repoRoot, env, r.shell, filepath.Join(repoRoot, "install.sh"))
}

// instPortTelemetryOff writes Go's telemetry mode file as "off" under the fake
// HOME: install.sh may fall back to `go build`, and a telemetry writer racing
// t.TempDir's cleanup ("directory not empty") made the suite flaky under load.
func instPortTelemetryOff(t *testing.T, userHome string) {
	t.Helper()
	for _, dir := range []string{
		filepath.Join(userHome, ".config", "go", "telemetry"),
		filepath.Join(userHome, "Library", "Application Support", "go", "telemetry"),
	} {
		mustMkdir(t, dir)
		if err := os.WriteFile(filepath.Join(dir, "mode"), []byte("off\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func instPortExec(t *testing.T, dir string, env []string, name string, args ...string) Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("running %s: %v", name, err)
	}
	return Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
}

func instPortMustInstall(t *testing.T, e *instPortEnv, r instPortRun) Result {
	t.Helper()
	res := e.install(t, r)
	if res.Code != 0 {
		t.Fatalf("install exited %d:\n%s", res.Code, res.Output())
	}
	return res
}

func instPortInstallSh(t *testing.T) string {
	t.Helper()
	return ReadFile(t, filepath.Join(repoRoot, "install.sh"))
}

var instPortPayload = []byte("#!/bin/sh\necho 1.0.0\n")

// test_verified_release_asset_becomes_the_entry
func TestInstallPortVerifiedReleaseAssetBecomesTheEntry(t *testing.T) {
	e := instPortSetup(t, instPortPayload, instPortOpts{})
	res := instPortMustInstall(t, e, instPortRun{})

	entry := filepath.Join(e.bin(), "ai-specs")
	fi, err := os.Lstat(entry)
	if err != nil {
		t.Fatalf("the entry is missing: %v\n%s", err, res.Output())
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		t.Error("the entry must be the installed binary, not a symlink")
	}
	if got := ReadFile(t, entry); got != string(instPortPayload) {
		t.Errorf("the VERIFIED bytes must be what got installed, got %q", got)
	}
	if fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("the installed entry must be executable, mode %v", fi.Mode())
	}
}

// test_a_digest_mismatch_installs_nothing. The fixture has no cmd/ tree, so the
// local-build fallback cannot succeed either.
func TestInstallPortDigestMismatchInstallsNothing(t *testing.T) {
	payload := []byte("#!/bin/sh\necho tampered\n")
	e := instPortSetup(t, payload, instPortOpts{digest: instPortSHA([]byte("something else"))})
	res := e.install(t, instPortRun{})

	if res.Code == 0 {
		t.Fatalf("a digest mismatch must fail the install:\n%s", res.Output())
	}
	if !strings.Contains(res.Stderr, "did not match the committed digest") {
		t.Errorf("the failure must be the digest mismatch, stderr:\n%s", res.Stderr)
	}
	if _, err := os.Lstat(filepath.Join(e.bin(), "ai-specs")); err == nil {
		t.Error("unverified bytes must never be installed")
	}
}

// test_no_leftover_temp_files_in_the_install_bin
func TestInstallPortNoTempResidueInInstallBin(t *testing.T) {
	e := instPortSetup(t, instPortPayload, instPortOpts{})
	instPortMustInstall(t, e, instPortRun{})

	entries, err := os.ReadDir(e.bin())
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, ent := range entries {
		if ent.Name() != "ai-specs" {
			left = append(left, ent.Name())
		}
	}
	if len(left) != 0 {
		t.Errorf("the atomic install must not leave temp files behind: %v", left)
	}
}

// test_installer_copies_the_installed_binary_into_the_home_dist
func TestInstallPortCopiesBinaryIntoHomeDist(t *testing.T) {
	payload := []byte("#!/bin/sh\necho 'ai-specs test-version 1.0.0'\n")
	e := instPortSetup(t, payload, instPortOpts{})
	res := instPortMustInstall(t, e, instPortRun{})

	dist := filepath.Join(e.home(), "dist", "ai-specs")
	fi, err := os.Stat(dist)
	if err != nil || !fi.Mode().IsRegular() {
		t.Fatalf("dist/ai-specs must be a file (%v):\n%s", err, res.Output())
	}
	if fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("the dist copy must stay executable, mode %v", fi.Mode())
	}
	if ReadFile(t, dist) != ReadFile(t, filepath.Join(e.bin(), "ai-specs")) {
		t.Error("dist must be a byte-for-byte copy of the installed entry")
	}
	if ReadFile(t, dist) != string(payload) {
		t.Error("dist must carry the VERIFIED bytes, not a rebuild")
	}
	// The stamp binds the version to those exact bytes.
	stamp := strings.Fields(ReadFile(t, filepath.Join(e.home(), "dist", "VERSION")))
	if len(stamp) != 3 {
		t.Fatalf("the stamp must be '<ver> <sha> <key>': %v", stamp)
	}
	if stamp[0] != "1.0.0" || stamp[1] != instPortSHA(payload) {
		t.Errorf("stamp %v must carry 1.0.0 and %s", stamp, instPortSHA(payload))
	}

	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "AI_SPECS_GO_BIN=") {
			env = append(env, kv)
		}
	}
	run := instPortExec(t, e.base, env, dist, "version")
	if run.Code != 0 || strings.TrimSpace(run.Stdout) == "" {
		t.Errorf("the dist binary must run and print a version, exit %d:\n%s", run.Code, run.Output())
	}
}

// test_a_failed_dist_copy_fails_the_install_loudly
func TestInstallPortFailedDistCopyFailsLoudly(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions; the read-only case is unenforceable")
	}
	e := instPortSetup(t, instPortPayload, instPortOpts{})
	instPortMustInstall(t, e, instPortRun{})

	// The whole dist/ goes: its stamp is untracked content, and a dirty tree is
	// a different (earlier) failure than the one under test.
	home2 := filepath.Join(e.base, "home2")
	if out, err := exec.Command("cp", "-RP", e.home(), home2).CombinedOutput(); err != nil {
		t.Fatalf("copying the home: %v\n%s", err, out)
	}
	dist2 := filepath.Join(home2, "dist")
	if err := os.RemoveAll(dist2); err != nil {
		t.Fatal(err)
	}
	mustMkdir(t, dist2)
	if err := os.Chmod(dist2, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dist2, 0o755) })

	res := e.install(t, instPortRun{home: home2, bin: filepath.Join(e.base, "bin2")})

	if res.Code == 0 {
		t.Fatalf("a failed dist copy must fail the install:\n%s", res.Output())
	}
	if !strings.Contains(res.Output(), "dist/ai-specs") {
		t.Errorf("the failure must name the dist path:\n%s", res.Output())
	}
}

// instPortCacheKey is '<size>:<mtime>:<ctime>:<inode>', read without
// platform-specific imports (darwin names the fields Mtimespec, linux Mtim).
func instPortCacheKey(t *testing.T, path string) string {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	v := reflect.ValueOf(fi.Sys()).Elem()
	sec := func(names ...string) int64 {
		for _, n := range names {
			if f := v.FieldByName(n); f.IsValid() {
				return f.FieldByName("Sec").Int()
			}
		}
		t.Fatalf("no %v field in %T", names, fi.Sys())
		return 0
	}
	return fmt.Sprintf("%d:%d:%d:%d", fi.Size(), sec("Mtimespec", "Mtim"), sec("Ctimespec", "Ctim"), v.FieldByName("Ino").Uint())
}

// instPortCallingPath builds a PATH where every hasher and curl appends its
// arguments to log before running the real tool.
func instPortCallingPath(t *testing.T, farm, log string) string {
	t.Helper()
	mustMkdir(t, farm)
	for _, name := range []string{"awk", "bash", "cat", "curl", "dirname", "grep", "head", "ls",
		"mkdir", "mktemp", "mv", "readlink", "rm", "sed", "sha256sum", "shasum", "sh", "stat", "tr", "uname"} {
		real, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		if err := os.Symlink(real, filepath.Join(farm, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"shasum", "sha256sum", "curl"} {
		real, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		wrapper := filepath.Join(farm, name)
		if err := os.Remove(wrapper); err != nil {
			t.Fatal(err)
		}
		script := "#!/bin/sh\n" +
			fmt.Sprintf("printf \"%s %%s\\n\" \"$*\" >> %q\n", name, log) +
			fmt.Sprintf("exec %q \"$@\"\n", real)
		if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return farm
}

// test_the_system_bash_stamps_a_cache_key_that_needs_no_hash: install.sh must run
// under macOS's Bash 3.2 (/bin/bash), where a `case` inside "$(...)" is mis-parsed
// and the install still exits 0 with shell source in the stamp.
func TestInstallPortSystemBashStampsCacheKeyNeedingNoHash(t *testing.T) {
	if _, err := os.Stat("/bin/bash"); err != nil {
		t.Skip("no /bin/bash on this platform")
	}
	payload := []byte("#!/bin/sh\necho 'ai-specs 1.0.0'\n")
	launcher := ReadFile(t, filepath.Join(repoRoot, "bin", "ai-specs"))
	e := instPortSetup(t, payload, instPortOpts{launcher: []byte(launcher)})

	res := instPortMustInstall(t, e, instPortRun{shell: "/bin/bash"})
	if res.Stderr != "" {
		t.Errorf("the system bash must install without a single stderr line:\n%s", res.Stderr)
	}
	if !strings.Contains(res.Stdout, "Installed ai-specs 1.0.0") {
		t.Errorf("missing the success banner:\n%s", res.Stdout)
	}

	dist := filepath.Join(e.home(), "dist", "ai-specs")
	want := fmt.Sprintf("1.0.0 %s %s\n", instPortSHA(payload), instPortCacheKey(t, dist))
	if got := ReadFile(t, filepath.Join(e.home(), "dist", "VERSION")); got != want {
		t.Errorf("the stamp must be '<version> <sha256> <size>:<mtime>:<ctime>:<inode>'\n got: %q\nwant: %q", got, want)
	}

	log := filepath.Join(e.base, "calls.log")
	path := instPortCallingPath(t, filepath.Join(e.base, "path"), log)
	run := instPortExec(t, e.base, []string{
		"PATH=" + path, "HOME=" + filepath.Join(e.base, "userhome"),
		"AI_SPECS_HOME=" + e.home(), "AI_SPECS_RELEASE_BASE=" + e.release,
		"LC_ALL=C", "LANG=C",
	}, "/bin/bash", filepath.Join(e.home(), "bin", "ai-specs"), "version")

	if run.Code != 0 {
		t.Fatalf("launcher exited %d:\n%s", run.Code, run.Output())
	}
	if run.Stdout != "ai-specs 1.0.0\n" {
		t.Errorf("stdout = %q", run.Stdout)
	}
	if run.Stderr != "" {
		t.Errorf("stderr = %q", run.Stderr)
	}
	if calls, err := os.ReadFile(log); err == nil {
		t.Errorf("a bound stamp must need no hash and no download: %s", calls)
	}
}

func instPortLibDirtEnv(t *testing.T) *instPortEnv {
	t.Helper()
	// Like the real repo: install.sh copies the binary into dist/, which is ignored.
	e := instPortSetup(t, instPortPayload, instPortOpts{extra: map[string]string{
		"README.md": "readme\n", ".gitignore": "dist/\n"}})
	instPortMustInstall(t, e, instPortRun{})
	return e
}

// test_untracked_legacy_lib_does_not_abort_a_rerun
func TestInstallPortUntrackedLegacyLibDoesNotAbortRerun(t *testing.T) {
	e := instPortLibDirtEnv(t)
	// What the removed runtime leaves behind: pip-vendored packages plus bytecode.
	WriteFile(t, filepath.Join(e.home(), "lib", "_vendor", "rich", "__init__.py"), "# vendored\n")
	if err := os.MkdirAll(filepath.Join(e.home(), "lib", "_internal", "__pycache__"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.home(), "lib", "_internal", "__pycache__", "util.cpython-312.pyc"), []byte("\x00pyc"), 0o644); err != nil {
		t.Fatal(err)
	}

	again := e.install(t, instPortRun{})

	if again.Code != 0 {
		t.Fatalf("a rerun must install, exit %d:\n%s", again.Code, again.Output())
	}
	if strings.Contains(again.Output(), "uncommitted changes") {
		t.Errorf("the legacy lib/ leftover is not dirt:\n%s", again.Output())
	}
}

// test_a_real_tracked_change_still_aborts
func TestInstallPortTrackedChangeStillAborts(t *testing.T) {
	e := instPortLibDirtEnv(t)
	readme := filepath.Join(e.home(), "README.md")
	WriteFile(t, readme, "edited by the user\n")

	again := e.install(t, instPortRun{})

	if again.Code == 0 {
		t.Error("a tracked edit must abort the rerun")
	}
	if !strings.Contains(again.Output(), "uncommitted changes") {
		t.Errorf("missing the 'uncommitted changes' message:\n%s", again.Output())
	}
	if got := ReadFile(t, readme); got != "edited by the user\n" {
		t.Errorf("the user's edit must survive, got %q", got)
	}
}

// test_checkout_ignores_the_legacy_lib_directory. Group c: a live contract read
// (a clean `git status` keeps `ai-specs upgrade` working).
func TestInstallPortCheckoutIgnoresLegacyLibDirectory(t *testing.T) {
	for _, line := range strings.Split(ReadFile(t, filepath.Join(repoRoot, ".gitignore")), "\n") {
		if strings.TrimSpace(line) == "/lib/" {
			return
		}
	}
	t.Error(".gitignore must ignore /lib/")
}

// test_installer_narrows_its_checkout_without_the_lib_helper. The fixture ships
// no lib/_internal/narrow-checkout.sh; the asset is served through file://.
func TestInstallPortNarrowsItsCheckout(t *testing.T) {
	runtimeDirs := []string{"bin", "cmd", "internal", "catalog", "bundled-skills", "bundled-commands",
		"templates", "scripts", "docs"}
	excludedDirs := []string{"openspec", "tests", ".github", "tmp", "lib"}
	extra := map[string]string{}
	for _, name := range append(append([]string{}, runtimeDirs...), excludedDirs...) {
		extra[name+"/file.txt"] = "content of " + name + "\n"
	}
	payload := []byte("#!/bin/sh\necho 'ai-specs test-version 1.0.0'\n")
	e := instPortSetup(t, payload, instPortOpts{extra: extra, fileBase: true})

	res := instPortMustInstall(t, e, instPortRun{})

	if !strings.Contains(res.Stdout, "narrowed checkout (non-runtime trees excluded)") {
		t.Errorf("missing the narrowing line:\n%s", res.Output())
	}
	for _, name := range excludedDirs {
		if _, err := os.Stat(filepath.Join(e.home(), name)); err == nil {
			t.Errorf("%s/ must be left out of the narrowed install", name)
		}
	}
	for _, name := range runtimeDirs {
		if fi, err := os.Stat(filepath.Join(e.home(), name)); err != nil || !fi.IsDir() {
			t.Errorf("%s/ is a runtime directory and must survive", name)
		}
	}
}

// test_install_sh_no_longer_symlinks_the_entrypoint, the `go build` half. Group
// c: the local-build fallback is a live contract. The `ln -sf` negative is
// retired (group b); the entry-is-not-a-symlink behaviour is asserted by
// TestInstallPortVerifiedReleaseAssetBecomesTheEntry.
func TestInstallPortKeepsTheGoBuildFallback(t *testing.T) {
	if !strings.Contains(instPortInstallSh(t), "go build") {
		t.Error("install.sh keeps the local-build fallback for platforms without a release asset")
	}
}

// test_installer_never_references_python3 (group a)
func TestInstallPortNeverReferencesPython3(t *testing.T) {
	if strings.Contains(instPortInstallSh(t), "python3") {
		t.Error("install.sh must not mention python3: no install step may depend on an interpreter")
	}
}

// test_installer_does_not_provision_vendored_python_packages (group a)
func TestInstallPortDoesNotProvisionVendoredPythonPackages(t *testing.T) {
	text := instPortInstallSh(t)
	for _, needle := range []string{"pip install", "_vendor", "questionary"} {
		if strings.Contains(text, needle) {
			t.Errorf("install.sh must not contain %q", needle)
		}
	}
}

// test_installer_drops_the_tui_deps_escape_hatch (group a)
func TestInstallPortDropsTheTUIDepsEscapeHatch(t *testing.T) {
	if strings.Contains(instPortInstallSh(t), "AI_SPECS_SKIP_TUI_DEPS") {
		t.Error("the escape hatch existed only to keep the pip step out of the tests")
	}
}

// test_installer_step_numbering_stays_consistent (group c)
func TestInstallPortStepNumberingStaysConsistent(t *testing.T) {
	text := instPortInstallSh(t)
	for _, want := range []string{"[1/2]", "[2/2]"} {
		if !strings.Contains(text, want) {
			t.Errorf("install.sh lost %s", want)
		}
	}
	for _, stale := range []string{"[1/3]", "[2/3]", "[3/3]"} {
		if strings.Contains(text, stale) {
			t.Errorf("%s counts a step that no longer exists", stale)
		}
	}
}

// test_installer_still_requires_git (group c). Beyond the text read, run the
// installer with no git on PATH.
func TestInstallPortStillRequiresGit(t *testing.T) {
	if !strings.Contains(instPortInstallSh(t), "error: git is required") {
		t.Error("the git requirement is a surviving behaviour")
	}
	empty := TempDir(t)
	res := instPortExec(t, repoRoot, []string{"PATH=" + empty, "HOME=" + empty, "AI_SPECS_HOME=" + filepath.Join(empty, "home"),
		"INSTALL_BIN=" + filepath.Join(empty, "bin"), "LC_ALL=C"}, "bash", filepath.Join(repoRoot, "install.sh"))
	if res.Code != 1 || !strings.Contains(res.Stderr, "error: git is required") {
		t.Errorf("without git: exit %d, stderr %q", res.Code, res.Stderr)
	}
}

// test_install_succeeds_without_calling_python3: a python3 shim FIRST on PATH
// records every call and fails loudly.
func TestInstallPortSucceedsWithoutCallingPython3(t *testing.T) {
	e := instPortSetup(t, instPortPayload, instPortOpts{})
	shimDir := filepath.Join(e.base, "shim")
	marker := filepath.Join(e.base, "python3-calls")
	mustMkdir(t, shimDir)
	shim := "#!/bin/sh\n" +
		fmt.Sprintf("printf \"%%s\\n\" \"$*\" >> %q\n", marker) +
		"echo \"python3 must not be invoked by the installer\" >&2\nexit 97\n"
	if err := os.WriteFile(filepath.Join(shimDir, "python3"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}

	res := e.install(t, instPortRun{path: shimDir + string(os.PathListSeparator) + os.Getenv("PATH")})

	if calls, err := os.ReadFile(marker); err == nil {
		t.Errorf("the installer invoked python3: %q\nstdout:\n%s", calls, res.Stdout)
	}
	if res.Code != 0 {
		t.Fatalf("install exited %d:\n%s", res.Code, res.Output())
	}
	entry := filepath.Join(e.bin(), "ai-specs")
	if _, err := os.Stat(entry); err != nil {
		t.Fatalf("the entry is missing: %v", err)
	}
	if ReadFile(t, entry) != string(instPortPayload) {
		t.Error("the entry must carry the verified bytes")
	}
	if strings.Contains(res.Output(), "python3") {
		t.Errorf("output mentions python3:\n%s", res.Output())
	}
	if strings.Contains(res.Stdout, "TUI deps") {
		t.Errorf("stdout mentions TUI deps:\n%s", res.Stdout)
	}
}

// instPortGitShim puts a git first on PATH that runs body before handing the
// call to the real git ($real). install.sh calls git as "git -C <home> ...".
func instPortGitShim(t *testing.T, e *instPortEnv, body string) string {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.base, "gitshim")
	mustMkdir(t, dir)
	shim := "#!/bin/sh\n" + fmt.Sprintf("real=%q\n", real) + body + "\nexec \"$real\" \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir + string(os.PathListSeparator) + os.Getenv("PATH")
}

// Before git 2.35, "sparse-checkout set --cone a b" takes --cone as one more
// pattern in non-cone mode and exits 0.
const instPortOldGit = `if [ "$3 $4 $5" = "sparse-checkout set --cone" ]; then
	dir=$2
	shift 4
	printf '%s\n' "$@" | "$real" -C "$dir" sparse-checkout set --no-cone --stdin
	exit
fi`

func instPortNarrowSetup(t *testing.T) *instPortEnv {
	t.Helper()
	return instPortSetup(t, instPortPayload, instPortOpts{fileBase: true, extra: map[string]string{
		".gitignore":     "/dist/\n",
		"docs/file.txt":  "docs\n",
		"tests/file.txt": "tests\n",
	}})
}

func instPortAssertFiles(t *testing.T, e *instPortEnv, res Result, present, absent []string) {
	t.Helper()
	for _, name := range present {
		if _, err := os.Stat(filepath.Join(e.home(), name)); err != nil {
			t.Errorf("%s must be checked out: %v\n%s", name, err, res.Output())
		}
	}
	for _, name := range absent {
		if _, err := os.Stat(filepath.Join(e.home(), name)); err == nil {
			t.Errorf("%s must be left out\n%s", name, res.Output())
		}
	}
}

// The header of the real bin/SHA256SUMS names assets in comments, in the column
// the digest lookup reads.
func TestInstallPortIgnoresAssetNamesInDigestComments(t *testing.T) {
	asset := instPortAsset(t)
	e := instPortSetup(t, instPortPayload, instPortOpts{fileBase: true})
	sums := filepath.Join(e.source, "bin", "SHA256SUMS")
	WriteFile(t, sums, "#     "+asset+" ai-specs-other\n"+ReadFile(t, sums))
	instPortGit(t, e.source, "commit", "-qam", "header")

	// Without Go there is no local build to hide a discarded download.
	res := instPortMustInstall(t, e, instPortRun{})

	if !strings.Contains(res.Stdout, "verified release asset: "+asset) {
		t.Errorf("the download was not verified:\n%s", res.Output())
	}
}

func TestInstallPortNarrowsOnOldGit(t *testing.T) {
	e := instPortNarrowSetup(t)
	path := instPortGitShim(t, e, instPortOldGit)

	res := instPortMustInstall(t, e, instPortRun{path: path})
	instPortAssertFiles(t, e, res, []string{"VERSION", "docs"}, []string{"tests"})

	res = instPortMustInstall(t, e, instPortRun{path: path})
	if !strings.Contains(res.Stdout, "checkout already narrowed") {
		t.Errorf("a second run must find the checkout narrowed:\n%s", res.Output())
	}
}

func TestInstallPortRepairsACheckoutNarrowedByOldGit(t *testing.T) {
	e := instPortNarrowSetup(t)
	path := instPortGitShim(t, e, instPortOldGit)
	instPortMustInstall(t, e, instPortRun{path: path})
	// The state the previous installer left behind on git < 2.35.
	instPortGit(t, e.home(), "sparse-checkout", "set", "--no-cone", "bin", "docs")
	instPortGit(t, e.home(), "config", "core.sparseCheckoutCone", "false")
	patterns := filepath.Join(e.home(), ".git", "info", "sparse-checkout")
	WriteFile(t, patterns, "--cone\nbin\ndocs\n")
	instPortGit(t, e.home(), "read-tree", "-mu", "HEAD")
	instPortAssertFiles(t, e, Result{}, nil, []string{"VERSION"})

	res := instPortMustInstall(t, e, instPortRun{path: path})

	instPortAssertFiles(t, e, res, []string{"VERSION", "docs"}, []string{"tests"})
	if strings.Contains(ReadFile(t, patterns), "--cone") {
		t.Errorf("the broken patterns survived:\n%s", ReadFile(t, patterns))
	}
}

func TestInstallPortRestoresTheFullCheckoutWhenNarrowingGoesWrong(t *testing.T) {
	cases := map[string]string{
		"set fails": `if [ "$3 $4" = "sparse-checkout set" ]; then exit 1; fi`,
		"set drops the root files": `if [ "$3 $4" = "sparse-checkout set" ]; then
	"$real" "$@" || exit
	printf '%s\n' bin docs | "$real" -C "$2" sparse-checkout set --no-cone --stdin
	exit
fi`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			e := instPortNarrowSetup(t)
			res := instPortMustInstall(t, e, instPortRun{path: instPortGitShim(t, e, body)})

			instPortAssertFiles(t, e, res, []string{"VERSION", "docs", "tests"}, nil)
			if !strings.Contains(res.Stderr, "restored the full checkout") {
				t.Errorf("missing the warning:\n%s", res.Output())
			}
		})
	}
}

func TestInstallPortNamesAnUnreadableVersion(t *testing.T) {
	e := instPortNarrowSetup(t)
	instPortGit(t, e.source, "rm", "-q", "VERSION")
	instPortGit(t, e.source, "commit", "-qm", "drop VERSION")

	res := e.install(t, instPortRun{})

	if res.Code == 0 || !strings.Contains(res.Stderr, "cannot read "+filepath.Join(e.home(), "VERSION")) {
		t.Errorf("exit %d, the error must name VERSION:\n%s", res.Code, res.Output())
	}
	if strings.Contains(res.Output(), "Install Go") {
		t.Errorf("Go is not the cause:\n%s", res.Output())
	}
}
