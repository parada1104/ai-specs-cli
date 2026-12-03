package blackbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Ports tests/test_upgrade_mode_dirt.py (the fixture self-check
// test_fixture_runs_the_native_binary is retired as a harness self-test; its
// "Usage: ai-specs upgrade" assertion lives in TestUpgradePortHelpPrintsFlags).

func upgPortChmodX(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, info.Mode().Perm()|0o111); err != nil {
		t.Fatal(err)
	}
}

func upgPortDirtyMode(t *testing.T) *upgPortFx {
	t.Helper()
	f := upgPortNew(t, upgPortOpts{Dirt: true})
	upgPortChmodX(t, filepath.Join(f.ai, "lib", "dummy.sh"))
	if f.porcelain() == "" {
		t.Fatal("pre-condition: tree must be dirty after chmod (fileMode=true)")
	}
	return f
}

func TestUpgradePortModeOnlyDirtIsRemediatedNotAborted(t *testing.T) {
	f := upgPortDirtyMode(t)
	upgPortCode(t, f.upgrade(), 0)
}

func TestUpgradePortModeOnlyDirtTreeIsCleanAfterRemediation(t *testing.T) {
	f := upgPortDirtyMode(t)
	f.upgrade()
	if got := f.porcelain(); got != "" {
		t.Errorf("working tree must be clean after mode-only remediation, got:\n%s", got)
	}
}

func TestUpgradePortModeOnlyDirtPrintsInformationalMessage(t *testing.T) {
	f := upgPortDirtyMode(t)
	r := f.upgrade()
	low := strings.ToLower(r.Output())
	if !strings.Contains(low, "mode") && !strings.Contains(low, "restoring") && !strings.Contains(low, "file mode") {
		t.Errorf("no informational message about mode restoration:\nstdout:\n%s\nstderr:\n%s", r.Stdout, r.Stderr)
	}
}

func TestUpgradePortContentChangeStillBlocks(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{Dirt: true})
	WriteFile(t, filepath.Join(f.ai, "lib", "dummy.sh"), "# modified content\n")
	r := f.upgrade()
	upgPortFails(t, r)
	upgPortWant(t, "output", strings.ToLower(r.Output()), "dirty")
}

func TestUpgradePortModePlusContentChangeStillBlocks(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{Dirt: true})
	target := filepath.Join(f.ai, "lib", "dummy.sh")
	WriteFile(t, target, "# different content\n")
	upgPortChmodX(t, target)
	upgPortFails(t, f.upgrade())
}

func TestUpgradePortModeDirtPlusUntrackedFileAborts(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{Dirt: true})
	upgPortChmodX(t, filepath.Join(f.ai, "lib", "dummy.sh"))
	untracked := filepath.Join(f.ai, "lib", "untracked_file.sh")
	WriteFile(t, untracked, "# untracked\n")
	r := f.upgrade()
	upgPortFails(t, r)
	if _, err := os.Stat(untracked); err != nil {
		t.Errorf("untracked file must survive the abort: %v", err)
	}
}

func upgPortInstallShRun(t *testing.T, f *upgPortFx) Result {
	t.Helper()
	env := upgPortEnv(t, f.home, f.ai)
	env = append(env,
		"AI_SPECS_REPO="+f.bare,
		"AI_SPECS_REF=main",
		"INSTALL_BIN="+filepath.Join(f.home, ".local", "bin"),
		"AI_SPECS_RELEASE_BASE=file://"+filepath.Join(f.home, "release-assets"))
	return driftPortRun(t, "bash", f.home, env, filepath.Join(f.ai, "install.sh"))
}

func TestUpgradePortInstallShRemediatesModeOnlyDirt(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{InstallSh: true})
	upgPortChmodX(t, filepath.Join(f.ai, "lib", "dummy.sh"))
	if f.porcelain() == "" {
		t.Fatal("pre-condition: tree must be dirty")
	}
	upgPortCode(t, upgPortInstallShRun(t, f), 0)
}

func TestUpgradePortInstallShTreeIsCleanAfterModeOnlyRemediation(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{InstallSh: true})
	upgPortChmodX(t, filepath.Join(f.ai, "lib", "dummy.sh"))
	upgPortCode(t, upgPortInstallShRun(t, f), 0)
	if got := f.porcelain(); got != "" {
		t.Errorf("working tree must be clean after install.sh remediation, got:\n%s", got)
	}
}

func TestUpgradePortInstallShContentDirtStillBlocks(t *testing.T) {
	f := upgPortNew(t, upgPortOpts{InstallSh: true})
	WriteFile(t, filepath.Join(f.ai, "lib", "dummy.sh"), "# content changed\n")
	upgPortFails(t, upgPortInstallShRun(t, f))
}
