package blackbox

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Ports tests/test_upgrade.py. The in-process internal/upgrade tests are
// mechanism; every case here drives the compiled binary installed into a
// scratch HOME, as the Python suite did.

type upgPortOpts struct {
	Version   string
	Changelog func(...string) string // nil: no CHANGELOG.md
	Dirt      bool                   // lib/dummy.sh, core.fileMode=true, dist/ ignored
	InstallSh bool                   // stub entry + install.sh + a verifiable release asset
}

type upgPortFx struct {
	t              *testing.T
	home, ai, bare string
	opts           upgPortOpts
}

func upgPortCopy(t *testing.T, src, dst string, mode os.FileMode) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("reading %s: %v", src, err)
	}
	mustMkdir(t, filepath.Dir(dst))
	if err := os.WriteFile(dst, data, mode); err != nil {
		t.Fatalf("writing %s: %v", dst, err)
	}
	if err := os.Chmod(dst, mode); err != nil {
		t.Fatalf("chmod %s: %v", dst, err)
	}
}

func upgPortEnv(t *testing.T, home, aiHome string) []string {
	t.Helper()
	env := []string{
		"PATH=" + filepath.Join(home, ".local", "bin") + ":" + os.Getenv("PATH"),
		"HOME=" + home,
		"TMPDIR=" + TempDir(t),
		"LC_ALL=C",
		"LANG=C",
	}
	if aiHome != "" {
		env = append(env, "AI_SPECS_HOME="+aiHome)
	}
	return env
}

func (f *upgPortFx) git(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + f.home, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@t.com", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@t.com",
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return string(out)
}

func upgPortNew(t *testing.T, o upgPortOpts) *upgPortFx {
	t.Helper()
	if o.Version == "" {
		o.Version = "1.0.0"
	}
	home := TempDir(t)
	f := &upgPortFx{t: t, home: home, ai: filepath.Join(home, ".ai-specs"), bare: filepath.Join(home, "origin.git"), opts: o}
	entry := filepath.Join(f.ai, "bin", "ai-specs")
	if o.InstallSh {
		WriteFile(t, entry, "#!/usr/bin/env bash\necho ai-specs\n")
		if err := os.Chmod(entry, 0o755); err != nil {
			t.Fatal(err)
		}
		upgPortCopy(t, filepath.Join(repoRoot, "install.sh"), filepath.Join(f.ai, "install.sh"), 0o644)
	} else {
		upgPortCopy(t, binary, entry, 0o755)
	}
	if o.Dirt || o.InstallSh {
		WriteFile(t, filepath.Join(f.ai, "lib", "dummy.sh"), "#!/usr/bin/env bash\necho dummy\n")
	}
	WriteFile(t, filepath.Join(f.ai, "VERSION"), o.Version+"\n")
	ignore := "bin/\n"
	switch {
	case o.InstallSh:
		ignore = "lib/_vendor\ndist/\n"
	case o.Dirt:
		ignore = "lib/_vendor\ndist/\nbin/\n"
	}
	WriteFile(t, filepath.Join(f.ai, ".gitignore"), ignore)
	if o.Changelog != nil {
		WriteFile(t, filepath.Join(f.ai, "CHANGELOG.md"), o.Changelog(o.Version))
	}
	if o.InstallSh {
		asset := fmt.Sprintf("ai-specs-%s-%s", runtime.GOOS, runtime.GOARCH)
		payload := "#!/bin/sh\necho ai-specs-stand-in\n"
		WriteFile(t, filepath.Join(home, "release-assets", asset), payload)
		WriteFile(t, filepath.Join(f.ai, "bin", "SHA256SUMS"), fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(payload)), asset))
	}
	localBin := filepath.Join(home, ".local", "bin")
	mustMkdir(t, localBin)
	if err := os.Symlink(entry, filepath.Join(localBin, "ai-specs")); err != nil {
		t.Fatal(err)
	}
	f.git(f.ai, "init", "-b", "main")
	f.git(f.ai, "config", "user.email", "t@t.com")
	f.git(f.ai, "config", "user.name", "T")
	if o.Dirt || o.InstallSh {
		f.git(f.ai, "config", "core.fileMode", "true")
	}
	f.git(f.ai, "add", ".")
	f.git(f.ai, "commit", "-m", "init")
	mustMkdir(t, f.bare)
	f.git(f.bare, "init", "--bare", "-b", "main")
	f.git(f.ai, "remote", "add", "origin", f.bare)
	f.git(f.ai, "push", "-u", "origin", "main")
	return f
}

func (f *upgPortFx) upgrade(args ...string) Result {
	f.t.Helper()
	return driftPortRun(f.t, filepath.Join(f.ai, "bin", "ai-specs"), f.home,
		upgPortEnv(f.t, f.home, f.ai), append([]string{"upgrade"}, args...)...)
}

// publish pushes a release commit to origin (simulated upstream).
func (f *upgPortFx) publish(version string, mutate func(clone string)) {
	f.t.Helper()
	clone := filepath.Join(f.home, "publisher")
	if err := os.RemoveAll(clone); err != nil {
		f.t.Fatal(err)
	}
	f.git(f.home, "clone", f.bare, clone)
	WriteFile(f.t, filepath.Join(clone, "VERSION"), version+"\n")
	if mutate != nil {
		mutate(clone)
	}
	f.git(clone, "add", "-A")
	f.git(clone, "commit", "-m", "release "+version)
	f.git(clone, "push", "origin", "main")
}

func (f *upgPortFx) porcelain() string {
	f.t.Helper()
	return strings.TrimSpace(f.git(f.ai, "status", "--porcelain"))
}

func upgPortWant(t *testing.T, label, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("%s lacks %q:\n%s", label, w, got)
		}
	}
}

func upgPortWantNot(t *testing.T, label, got string, bads ...string) {
	t.Helper()
	for _, b := range bads {
		if strings.Contains(got, b) {
			t.Errorf("%s contains %q:\n%s", label, b, got)
		}
	}
}

func upgPortCode(t *testing.T, r Result, want int) {
	t.Helper()
	if r.Code != want {
		t.Fatalf("exit = %d, want %d\nstdout:\n%s\nstderr:\n%s", r.Code, want, r.Stdout, r.Stderr)
	}
}

func upgPortFails(t *testing.T, r Result) {
	t.Helper()
	if r.Code == 0 {
		t.Fatalf("exit = 0, want non-zero\nstdout:\n%s\nstderr:\n%s", r.Stdout, r.Stderr)
	}
}

func upgPortVersionFile(t *testing.T, f *upgPortFx) string {
	return strings.TrimSpace(ReadFile(t, filepath.Join(f.ai, "VERSION")))
}

func TestUpgradePortHelpListsUpgrade(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{})
	r := driftPortRun(t, binary, f.home, upgPortEnv(t, f.home, f.ai), "help")
	upgPortCode(t, r, 0)
	upgPortWant(t, "help stdout", r.Stdout, "upgrade")
	upgPortWant(t, "help stdout", strings.ToLower(r.Stdout), "installation")
}

func TestUpgradePortHelpPrintsFlags(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{})
	f.upgrade() // a plain upgrade on a fresh install is a no-op; its result is not asserted
	r := f.upgrade("--help")
	upgPortCode(t, r, 0)
	upgPortWant(t, "upgrade --help", r.Stdout, "Usage: ai-specs upgrade", "--dry-run", "--force", "--verbose")
}

func TestUpgradePortValidGlobalInstallProceeds(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{})
	r := f.upgrade("--dry-run")
	upgPortCode(t, r, 0)
	upgPortWant(t, "stdout", strings.ToLower(r.Stdout), "up to date")
}

func TestUpgradePortMissingHomeIsDerivedFromExecutable(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{})
	exe := filepath.Join(f.ai, "bin", "ai-specs")
	with := driftPortRun(t, exe, f.home, upgPortEnv(t, f.home, f.ai), "upgrade", "--dry-run")
	without := driftPortRun(t, exe, f.home, upgPortEnv(t, f.home, ""), "upgrade", "--dry-run")
	upgPortCode(t, with, 0)
	if without != with {
		t.Errorf("unset AI_SPECS_HOME differs from set:\nset:   %+v\nunset: %+v", with, without)
	}
}

func TestUpgradePortMissingGitDir(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{})
	if err := os.RemoveAll(filepath.Join(f.ai, ".git")); err != nil {
		t.Fatal(err)
	}
	r := f.upgrade()
	upgPortFails(t, r)
	upgPortWant(t, "stderr", r.Stderr, "install.sh")
}

func TestUpgradePortBrokenSymlink(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{})
	link := filepath.Join(f.home, ".local", "bin", "ai-specs")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/nonexistent", link); err != nil {
		t.Fatal(err)
	}
	r := f.upgrade()
	upgPortFails(t, r)
	upgPortWant(t, "stderr", r.Stderr, "install.sh")
}

func TestUpgradePortDevChannelBlocked(t *testing.T) {
	home := TempDir(t)
	dev := filepath.Join(home, "dev", "ai-specs")
	exe := filepath.Join(dev, "bin", "ai-specs")
	upgPortCopy(t, binary, exe, 0o755)
	WriteFile(t, filepath.Join(dev, "VERSION"), "dev\n")
	localBin := filepath.Join(home, ".local", "bin")
	mustMkdir(t, localBin)
	if err := os.Symlink(exe, filepath.Join(localBin, "ai-specs")); err != nil {
		t.Fatal(err)
	}
	r := driftPortRun(t, exe, home, upgPortEnv(t, home, dev), "upgrade")
	upgPortFails(t, r)
	low := strings.ToLower(r.Stderr)
	upgPortWant(t, "stderr", low, "manual", "git pull")
}

func TestUpgradePortDirtyWorkingTreeBlocks(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{})
	WriteFile(t, filepath.Join(f.ai, "foo.txt"), "dirty")
	r := f.upgrade()
	upgPortFails(t, r)
	upgPortWant(t, "stderr", strings.ToLower(r.Stderr), "dirty")
	upgPortWant(t, "stderr", r.Stderr, "--force")
}

func TestUpgradePortDirtyWorkingTreeForce(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{})
	WriteFile(t, filepath.Join(f.ai, "foo.txt"), "dirty")
	f.git(f.ai, "add", "foo.txt")
	r := f.upgrade("--force")
	upgPortCode(t, r, 0)
	upgPortWant(t, "output", strings.ToLower(r.Output()), "warning")
}

func TestUpgradePortSuccessfulFastForward(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{})
	f.publish("2.0.0", nil)
	r := f.upgrade()
	upgPortCode(t, r, 0)
	upgPortWant(t, "stdout", r.Stdout, "1.0.0", "2.0.0")
	if got := upgPortVersionFile(t, f); got != "2.0.0" {
		t.Errorf("VERSION = %q, want 2.0.0", got)
	}
}

func TestUpgradePortNonFastForwardBlocked(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{})
	WriteFile(t, filepath.Join(f.ai, "local.txt"), "local change")
	f.git(f.ai, "add", "local.txt")
	f.git(f.ai, "commit", "-m", "local")
	r := f.upgrade()
	upgPortFails(t, r)
	upgPortWant(t, "output", strings.ToLower(r.Output()), "diverged")
}

func TestUpgradePortDryRunPreviews(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{})
	f.publish("2.0.0", nil)
	f.git(f.ai, "fetch", "origin", "main")
	r := f.upgrade("--dry-run")
	upgPortCode(t, r, 0)
	upgPortWant(t, "stdout", r.Stdout, "1.0.0", "2.0.0")
	upgPortWant(t, "stdout", strings.ToLower(r.Stdout), "no changes")
	if got := upgPortVersionFile(t, f); got != "1.0.0" {
		t.Errorf("dry-run changed VERSION to %q", got)
	}
}

func TestUpgradePortVersionDiffAfterUpgrade(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{})
	f.publish("2.0.0", nil)
	r := f.upgrade()
	upgPortCode(t, r, 0)
	upgPortWant(t, "stdout", r.Stdout, "1.0.0", "2.0.0")
}

func TestUpgradePortSymlinkIntegrityAfterUpgrade(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{})
	f.publish("2.0.0", nil)
	r := f.upgrade()
	upgPortCode(t, r, 0)
	upgPortWant(t, "stdout", strings.ToLower(r.Stdout), "symlink")
}

func TestUpgradePortAlreadyUpToDate(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{})
	r := f.upgrade()
	upgPortCode(t, r, 0)
	upgPortWant(t, "stdout", strings.ToLower(r.Stdout), "up to date")
}
