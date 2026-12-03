package blackbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Ports tests/test_upgrade_output.py and tests/test_upgrade_notices.py.
// UpgradeNoticeTests inherits and re-runs the 12 UpgradeOutputTests under a
// changelog with upgrade notes; the two top-level tests below mirror that
// (duplication, not 12 extra contracts). test_fixture_seeds_no_python_oracle is
// retired as a harness self-test.

var upgPortGitNoise = []string{
	"remote: Enumerating objects", "remote: Counting objects", "Receiving objects:",
	"Resolving deltas:", "Fast-forward", "files changed,", "create mode ",
}

func upgPortPlainChangelog(versions ...string) string {
	out := "# Changelog\n\n## [Unreleased]\n\n"
	for _, v := range versions {
		out += "## [" + v + "] — 2026-08-17\n\n### Added\n- thing for " + v + ".\n\n"
	}
	return out
}

func upgPortNoticeChangelog(versions ...string) string {
	notes := map[string]string{
		"0.22.0": "Run `ai-specs sync` in each project to acquire the verified Go\nworktree-gate binary.\n",
		"0.20.1": "Re-run `ai-specs sync` to drop stale command copies.\n",
	}
	out := "# Changelog\n\n## [Unreleased]\n\n"
	for _, v := range versions {
		out += "## [" + v + "] — 2026-08-17\n\n### Added\n- thing for " + v + ".\n\n"
		if n, ok := notes[v]; ok {
			out += "### Upgrade notes\n" + n + "\n"
		}
		out += "### Fixed\n- sentinel-" + v + "-must-not-bleed.\n\n"
	}
	return out
}

func upgPortInstallWith(t *testing.T, cl func(...string) string, version string) *upgPortFx {
	return upgPortNew(t, upgPortOpts{Version: version, Changelog: cl})
}

// publishRelease mirrors publish_new_version: a large payload makes a raw diffstat unmistakable.
func (f *upgPortFx) publishRelease(cl func(...string) string, version string) {
	f.t.Helper()
	f.publish(version, func(clone string) {
		WriteFile(f.t, filepath.Join(clone, "CHANGELOG.md"), cl(version, "0.21.0"))
		for i := range 30 {
			WriteFile(f.t, filepath.Join(clone, "payload", fmt.Sprintf("file%03d.txt", i)), "content\n")
		}
	})
}

// publishChain publishes a release whose changelog lists every version, newest first.
func (f *upgPortFx) publishChain(cl func(...string) string, versions ...string) {
	f.t.Helper()
	f.publish(versions[0], func(clone string) {
		WriteFile(f.t, filepath.Join(clone, "CHANGELOG.md"), cl(versions...))
	})
}

func upgPortIdx(t *testing.T, s, sub string) int {
	t.Helper()
	i := strings.Index(s, sub)
	if i < 0 {
		t.Fatalf("%q not found in:\n%s", sub, s)
	}
	return i
}

func upgPortSplit(t *testing.T, s, sep string, n int) string {
	t.Helper()
	parts := strings.Split(s, sep)
	if len(parts) <= n {
		t.Fatalf("%q not present in:\n%s", sep, s)
	}
	return parts[n]
}

func upgPortOutputCases() map[string]func(*testing.T, func(...string) string) {
	return map[string]func(*testing.T, func(...string) string){
		"successful upgrade hides git output": func(t *testing.T, cl func(...string) string) {
			f := upgPortInstallWith(t, cl, "0.21.0")
			f.publishRelease(cl, "0.22.0")
			r := f.upgrade()
			upgPortCode(t, r, 0)
			upgPortWantNot(t, "output", r.Output(), append(upgPortGitNoise, "payload/file000.txt")...)
		},
		"successful upgrade still reports the version change": func(t *testing.T, cl func(...string) string) {
			f := upgPortInstallWith(t, cl, "0.21.0")
			f.publishRelease(cl, "0.22.0")
			upgPortWant(t, "stdout", f.upgrade().Stdout, "0.21.0", "0.22.0")
		},
		"compact mode prints one line per step": func(t *testing.T, cl func(...string) string) {
			f := upgPortInstallWith(t, cl, "0.21.0")
			f.publishRelease(cl, "0.22.0")
			upgPortWant(t, "stdout", strings.ToLower(f.upgrade().Stdout), "fetching")
		},
		"verbose restores git output": func(t *testing.T, cl func(...string) string) {
			f := upgPortInstallWith(t, cl, "0.21.0")
			f.publishRelease(cl, "0.22.0")
			r := f.upgrade("--verbose")
			upgPortCode(t, r, 0)
			for _, m := range upgPortGitNoise {
				if strings.Contains(r.Output(), m) {
					return
				}
			}
			t.Errorf("expected raw git detail under --verbose, got:\n%s", r.Output())
		},
		"short verbose flag is accepted": func(t *testing.T, cl func(...string) string) {
			f := upgPortInstallWith(t, cl, "0.21.0")
			f.publishRelease(cl, "0.22.0")
			upgPortCode(t, f.upgrade("-v"), 0)
		},
		"unknown flag is still rejected": func(t *testing.T, cl func(...string) string) {
			upgPortFails(t, upgPortInstallWith(t, cl, "0.21.0").upgrade("--nonsense"))
		},
		"fetch failure dumps output and keeps exit code": func(t *testing.T, cl func(...string) string) {
			f := upgPortInstallWith(t, cl, "0.21.0")
			if err := os.RemoveAll(f.bare); err != nil { // origin disappears after preflight
				t.Fatal(err)
			}
			r := f.upgrade()
			upgPortCode(t, r, 4)
			upgPortWant(t, "output", r.Output(), "Failed to fetch")
			low := strings.ToLower(r.Output())
			if !strings.Contains(low, "not a git repository") && !strings.Contains(low, "does not appear to be a git repository") &&
				!strings.Contains(low, "could not read from remote") {
				t.Errorf("git's own error was swallowed:\n%s", r.Output())
			}
		},
		"dirty tree still blocks with exit 3": func(t *testing.T, cl func(...string) string) {
			f := upgPortInstallWith(t, cl, "0.21.0")
			WriteFile(t, filepath.Join(f.ai, "VERSION"), "9.9.9\n")
			r := f.upgrade()
			upgPortCode(t, r, 3)
			upgPortWant(t, "output", strings.ToLower(r.Output()), "dirty")
		},
		"already up to date is quiet": func(t *testing.T, cl func(...string) string) {
			r := upgPortInstallWith(t, cl, "0.21.0").upgrade()
			upgPortCode(t, r, 0)
			upgPortWant(t, "output", strings.ToLower(r.Output()), "up to date")
			upgPortWantNot(t, "output", r.Output(), upgPortGitNoise...)
		},
		"dry-run output is unchanged": func(t *testing.T, cl func(...string) string) {
			f := upgPortInstallWith(t, cl, "0.21.0")
			f.publishRelease(cl, "0.22.0")
			f.git(f.ai, "fetch", "origin", "main")
			r := f.upgrade("--dry-run")
			upgPortCode(t, r, 0)
			upgPortWant(t, "stdout", r.Stdout, "Dry-run: no changes will be made.", "Current version: 0.21.0", "Target version:  0.22.0")
		},
		"help documents verbose": func(t *testing.T, cl func(...string) string) {
			r := upgPortInstallWith(t, cl, "0.21.0").upgrade("--help")
			upgPortCode(t, r, 0)
			upgPortWant(t, "stdout", r.Stdout, "--verbose")
		},
	}
}

func TestUpgradePortOutput(t *testing.T) {
	for name, fn := range upgPortOutputCases() {
		t.Run(name, func(t *testing.T) { fn(t, upgPortPlainChangelog) })
	}
}

// TestUpgradePortOutputUnderNoticeChangelog is UpgradeNoticeTests' inherited re-run.
func TestUpgradePortOutputUnderNoticeChangelog(t *testing.T) {
	for name, fn := range upgPortOutputCases() {
		t.Run(name, func(t *testing.T) { fn(t, upgPortNoticeChangelog) })
	}
}

var upgPortAllVersions = []string{"0.22.0", "0.21.0", "0.20.1", "0.20.0"}

func TestUpgradePortSummaryListsTheCrossedVersion(t *testing.T) {
	f := upgPortInstallWith(t, upgPortNoticeChangelog, "0.21.0")
	f.publishChain(upgPortNoticeChangelog, "0.22.0", "0.21.0")
	r := f.upgrade()
	upgPortCode(t, r, 0)
	upgPortWant(t, "stdout", r.Stdout, "0.22.0")
}

func TestUpgradePortSummaryCoversEveryCrossedVersion(t *testing.T) {
	f := upgPortInstallWith(t, upgPortNoticeChangelog, "0.20.0")
	f.publishChain(upgPortNoticeChangelog, upgPortAllVersions...)
	upgPortWant(t, "stdout", f.upgrade().Stdout, "0.22.0", "0.21.0", "0.20.1")
}

func TestUpgradePortSummaryIsOrderedNewestFirst(t *testing.T) {
	f := upgPortInstallWith(t, upgPortNoticeChangelog, "0.20.0")
	f.publishChain(upgPortNoticeChangelog, upgPortAllVersions...)
	// Restrict to the summary block so the notice block cannot skew order.
	block := upgPortSplit(t, f.upgrade().Stdout, "Action required", 0)
	if !(upgPortIdx(t, block, "0.22.0") < upgPortIdx(t, block, "0.21.0") &&
		upgPortIdx(t, block, "0.21.0") < upgPortIdx(t, block, "0.20.1")) {
		t.Errorf("summary not newest-first:\n%s", block)
	}
}

func TestUpgradePortNoSummaryWhenAlreadyUpToDate(t *testing.T) {
	r := upgPortInstallWith(t, upgPortNoticeChangelog, "0.21.0").upgrade()
	upgPortCode(t, r, 0)
	upgPortWantNot(t, "stdout", r.Stdout, "What changed", "Action required")
}

func TestUpgradePortNoticeIsPrintedForACrossedVersion(t *testing.T) {
	f := upgPortInstallWith(t, upgPortNoticeChangelog, "0.21.0")
	f.publishChain(upgPortNoticeChangelog, "0.22.0", "0.21.0")
	upgPortWant(t, "stdout", f.upgrade().Stdout, "Action required", "ai-specs sync", "worktree-gate binary")
}

func TestUpgradePortNoticeDoesNotBleedIntoTheNextSubsection(t *testing.T) {
	f := upgPortInstallWith(t, upgPortNoticeChangelog, "0.21.0")
	f.publishChain(upgPortNoticeChangelog, "0.22.0", "0.21.0")
	// The sentinel is a `### Fixed` bullet, so it belongs in the summary, never the notice.
	block := upgPortSplit(t, f.upgrade().Stdout, "Action required", 1)
	upgPortWantNot(t, "notice block", block, "sentinel-0.22.0-must-not-bleed")
}

func TestUpgradePortNoticesReplayOldestFirst(t *testing.T) {
	f := upgPortInstallWith(t, upgPortNoticeChangelog, "0.20.0")
	f.publishChain(upgPortNoticeChangelog, upgPortAllVersions...)
	block := upgPortSplit(t, f.upgrade().Stdout, "Action required", 1)
	if upgPortIdx(t, block, "stale command copies") >= upgPortIdx(t, block, "worktree-gate binary") {
		t.Errorf("notices out of release order:\n%s", block)
	}
}

func TestUpgradePortNoNoticeSectionWhenNoneDeclared(t *testing.T) {
	f := upgPortInstallWith(t, upgPortNoticeChangelog, "0.20.1")
	f.publishChain(upgPortNoticeChangelog, "0.21.0", "0.20.1")
	out := f.upgrade().Stdout
	upgPortWant(t, "stdout", out, "0.21.0")
	upgPortWantNot(t, "stdout", out, "Action required")
}

func TestUpgradePortNoticeSurvivesCompactMode(t *testing.T) {
	f := upgPortInstallWith(t, upgPortNoticeChangelog, "0.21.0")
	f.publishChain(upgPortNoticeChangelog, "0.22.0", "0.21.0")
	upgPortWant(t, "stdout", f.upgrade().Stdout, "Action required")
}

func TestUpgradePortNoticeCommandIsDisplayedNotExecuted(t *testing.T) {
	f := upgPortInstallWith(t, upgPortNoticeChangelog, "0.21.0")
	f.publishChain(upgPortNoticeChangelog, "0.22.0", "0.21.0")
	out := f.upgrade().Stdout
	upgPortWant(t, "stdout", out, "ai-specs sync")
	upgPortWantNot(t, "stdout", out, "syncing ", "sync complete")
}

func TestUpgradePortUnreadableChangelogStillUpgrades(t *testing.T) {
	f := upgPortInstallWith(t, upgPortNoticeChangelog, "0.21.0")
	f.publish("0.22.0", func(clone string) {
		if err := os.Remove(filepath.Join(clone, "CHANGELOG.md")); err != nil {
			t.Fatal(err)
		}
	})
	r := f.upgrade()
	upgPortCode(t, r, 0)
	upgPortWant(t, "stdout", r.Stdout, "0.22.0")
	upgPortWantNot(t, "output", r.Output(), "Traceback")
}

func TestUpgradePortMalformedChangelogDegradesToPlainLine(t *testing.T) {
	f := upgPortInstallWith(t, upgPortNoticeChangelog, "0.21.0")
	f.publish("0.22.0", func(clone string) {
		WriteFile(t, filepath.Join(clone, "CHANGELOG.md"), "garbage with no headings\n")
	})
	r := f.upgrade()
	upgPortCode(t, r, 0)
	upgPortWant(t, "stdout", r.Stdout, "Upgraded")
	upgPortWantNot(t, "stdout", r.Stdout, "What changed")
	upgPortWantNot(t, "output", r.Output(), "Traceback")
}
