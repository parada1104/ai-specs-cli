package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Port of tests/test_cli_version.py: the version policy and semver comparison,
// observed through `recipe configure --inspect --json` (parsed [tool] policy,
// installed version, lock state) and a blocked `--set` apply (exit 4).

const verPortBaseManifest = "[project]\nname = 'fixture'\n\n" +
	"[recipes.worktree-flow]\nenabled = true\nversion = '1.4.0'\n"

type verPortState struct {
	Installed      string  `json:"installed"`
	Pin            *string `json:"pin"`
	PinKind        *string `json:"pin_kind"`
	PolicyOK       bool    `json:"policy_ok"`
	LockCLIVersion *string `json:"lock_cli_version"`
	LockState      string  `json:"lock_state"`
}

type verPortEnv struct {
	home     string
	root     string
	manifest string
}

// verPortSetup builds a project and an isolated install root whose VERSION is a
// real file ("" leaves it absent). The harness symlinks VERSION to the repo's,
// so the link is removed first: writing through it would edit the repository.
func verPortSetup(t *testing.T, installed, toolTOML string, lockTOML *string) verPortEnv {
	t.Helper()
	home := IsolatedHome(t, true)
	versionPath := filepath.Join(home, "VERSION")
	if err := os.Remove(versionPath); err != nil && !os.IsNotExist(err) {
		t.Fatalf("removing VERSION link: %v", err)
	}
	if installed != "" {
		WriteFile(t, versionPath, installed+"\n")
	}
	root := TempDir(t)
	manifest := filepath.Join(root, "ai-specs", "ai-specs.toml")
	WriteFile(t, manifest, verPortBaseManifest+toolTOML)
	if lockTOML != nil {
		WriteFile(t, filepath.Join(root, "ai-specs", ".ai-specs.lock"), *lockTOML)
	}
	return verPortEnv{home: home, root: root, manifest: manifest}
}

func (e verPortEnv) inspect(t *testing.T) verPortState {
	t.Helper()
	r := RunWith(t, e.root, Options{Home: e.home},
		"recipe", "configure", "worktree-flow", "--inspect", "--json")
	if r.Code != 0 {
		t.Fatalf("inspect exit = %d, want 0\nstdout:\n%s\nstderr:\n%s", r.Code, r.Stdout, r.Stderr)
	}
	var doc struct {
		Preflight struct {
			CLIVersion verPortState `json:"cli_version"`
		} `json:"preflight"`
	}
	if err := json.Unmarshal([]byte(r.Stdout), &doc); err != nil {
		t.Fatalf("inspect stdout is not JSON (%v):\n%s", err, r.Stdout)
	}
	return doc.Preflight.CLIVersion
}

// wantBlockedApply asserts the frozen exit-4 contract: status "blocked", every
// fragment in blocked_reason, and the manifest left byte-identical.
func (e verPortEnv) wantBlockedApply(t *testing.T, reasonFragments ...string) {
	t.Helper()
	before := ReadFile(t, e.manifest)
	r := RunWith(t, e.root, Options{Home: e.home},
		"recipe", "configure", "worktree-flow", "--set", "integration_branch=dev", "--json")
	if r.Code != 4 {
		t.Fatalf("apply exit = %d, want 4\nstdout:\n%s\nstderr:\n%s", r.Code, r.Stdout, r.Stderr)
	}
	var report struct {
		Status    string `json:"status"`
		Preflight struct {
			BlockedReason string `json:"blocked_reason"`
		} `json:"preflight"`
	}
	if err := json.Unmarshal([]byte(r.Stdout), &report); err != nil {
		t.Fatalf("apply stdout is not JSON (%v):\n%s", err, r.Stdout)
	}
	if report.Status != "blocked" {
		t.Errorf("status = %q, want %q", report.Status, "blocked")
	}
	for _, fragment := range reasonFragments {
		if !strings.Contains(report.Preflight.BlockedReason, fragment) {
			t.Errorf("blocked_reason = %q, want it to contain %q", report.Preflight.BlockedReason, fragment)
		}
	}
	if after := ReadFile(t, e.manifest); after != before {
		t.Errorf("a blocked apply changed the manifest:\n%s", after)
	}
}

func verPortWantStr(t *testing.T, field string, got *string, want string) {
	t.Helper()
	if got == nil || *got != want {
		t.Errorf("%s = %v, want %q", field, got, want)
	}
}

type verPortVerdict struct {
	name      string
	installed string
	tool      string
	wantOK    bool
	reasons   []string // fragments of blocked_reason when !wantOK
}

func verPortRunVerdict(t *testing.T, c verPortVerdict) verPortEnv {
	t.Helper()
	e := verPortSetup(t, c.installed, c.tool, nil)
	state := e.inspect(t)
	if state.PolicyOK != c.wantOK {
		t.Errorf("policy_ok = %v, want %v", state.PolicyOK, c.wantOK)
	}
	if !c.wantOK {
		e.wantBlockedApply(t, c.reasons...)
	}
	return e
}

// CliVersionCompareTests (4): patch_ordering, equal_versions,
// prerelease_lower_than_release, build_metadata_ignored.
// Pure-function twin: internal/cliversion TestCompareVersions.
func TestVerPortCompare(t *testing.T) {
	t.Run("patch ordering: 0.12.3 satisfies min 0.12.2", func(t *testing.T) {
		verPortRunVerdict(t, verPortVerdict{installed: "0.12.3", tool: "\n[tool]\nmin_version = '0.12.2'\n", wantOK: true})
	})
	t.Run("patch ordering: 0.12.2 is below min 0.12.3", func(t *testing.T) {
		verPortRunVerdict(t, verPortVerdict{installed: "0.12.2", tool: "\n[tool]\nmin_version = '0.12.3'\n",
			reasons: []string{"below minimum"}})
	})
	t.Run("equal versions", func(t *testing.T) {
		e := verPortRunVerdict(t, verPortVerdict{installed: "0.12.2", tool: "\n[tool]\nversion = '0.12.2'\n", wantOK: true})
		state := e.inspect(t)
		verPortWantStr(t, "pin", state.Pin, "0.12.2")
		verPortWantStr(t, "pin_kind", state.PinKind, "exact")
	})
	t.Run("a release is not equal to its prerelease", func(t *testing.T) {
		verPortRunVerdict(t, verPortVerdict{installed: "0.12.2", tool: "\n[tool]\nversion = '0.12.2-rc1'\n",
			reasons: []string{"does not match pinned"}})
	})
	t.Run("build metadata is ignored", func(t *testing.T) {
		verPortRunVerdict(t, verPortVerdict{installed: "0.12.2", tool: "\n[tool]\nversion = '0.12.2+build'\n", wantOK: true})
	})
}

// CliVersionPolicyParseTests (4): exact_pin, min_inferred_policy,
// conflicting_fields_rejected, no_tool_section.
// Pure-function twin: internal/cliversion TestParseToolPolicy.
func TestVerPortPolicyParse(t *testing.T) {
	t.Run("exact pin", func(t *testing.T) {
		state := verPortSetup(t, "0.12.2", "\n[tool]\nversion = '0.12.2'\n", nil).inspect(t)
		verPortWantStr(t, "pin_kind", state.PinKind, "exact")
		verPortWantStr(t, "pin", state.Pin, "0.12.2")
	})
	t.Run("min inferred from min_version", func(t *testing.T) {
		state := verPortSetup(t, "0.12.2", "\n[tool]\nmin_version = '0.11.0'\n", nil).inspect(t)
		verPortWantStr(t, "pin_kind", state.PinKind, "min")
		verPortWantStr(t, "pin", state.Pin, "0.11.0")
	})
	t.Run("conflicting fields rejected", func(t *testing.T) {
		verPortRunVerdict(t, verPortVerdict{installed: "0.12.2",
			tool:    "\n[tool]\nversion = '0.12.2'\nmin_version = '0.11.0'\n",
			reasons: []string{"both"}})
	})
	t.Run("no tool section", func(t *testing.T) {
		state := verPortSetup(t, "0.12.2", "", nil).inspect(t)
		if state.Pin != nil || state.PinKind != nil {
			t.Errorf("pin = %v, pin_kind = %v, want both null", state.Pin, state.PinKind)
		}
		if !state.PolicyOK {
			t.Error("policy_ok = false, want true without a [tool] section")
		}
	})
}

// CliVersionCheckPolicyTests (4): exact_match, exact_mismatch, min_satisfied,
// min_violation. Pure-function twin: internal/cliversion TestCheckPolicy. The
// min-policy "blocked" status had no Go pin: the exact pin is only in the
// recipe_configure golden ("tool pin blocks").
func TestVerPortCheckPolicy(t *testing.T) {
	t.Run("exact match", func(t *testing.T) {
		e := verPortRunVerdict(t, verPortVerdict{installed: "0.12.2",
			tool: "\n[tool]\nversion = '0.12.2'\npolicy = 'exact'\n", wantOK: true})
		verPortWantStr(t, "pin", e.inspect(t).Pin, "0.12.2")
	})
	t.Run("exact mismatch", func(t *testing.T) {
		e := verPortRunVerdict(t, verPortVerdict{installed: "0.11.0",
			tool:    "\n[tool]\nversion = '0.12.2'\npolicy = 'exact'\n",
			reasons: []string{"0.11.0", "0.12.2", "does not match pinned"}})
		if got := e.inspect(t).Installed; got != "0.11.0" {
			t.Errorf("installed = %q, want %q", got, "0.11.0")
		}
	})
	t.Run("min satisfied", func(t *testing.T) {
		verPortRunVerdict(t, verPortVerdict{installed: "0.12.2", tool: "\n[tool]\nmin_version = '0.11.0'\n", wantOK: true})
	})
	t.Run("min violation exits 4 with status blocked", func(t *testing.T) {
		verPortRunVerdict(t, verPortVerdict{installed: "0.10.0", tool: "\n[tool]\nmin_version = '0.11.0'\n",
			reasons: []string{"below minimum"}})
	})
}

// CliVersionInstalledTests (2): read_installed_version, missing_version_file.
// Pure-function twin: internal/cliversion TestReadInstalledVersionAndLockMeta.
func TestVerPortInstalledVersion(t *testing.T) {
	t.Run("reads the VERSION file", func(t *testing.T) {
		if got := verPortSetup(t, "0.12.2", "", nil).inspect(t).Installed; got != "0.12.2" {
			t.Errorf("installed = %q, want %q", got, "0.12.2")
		}
	})
	t.Run("missing VERSION file reports unknown", func(t *testing.T) {
		if got := verPortSetup(t, "", "", nil).inspect(t).Installed; got != "unknown" {
			t.Errorf("installed = %q, want %q", got, "unknown")
		}
	})
}

// CliVersionLockMetaTests (2) plus the stale half the goldens never showed
// (they carry lock_state "unknown" only). TRIAGE kept from the Python file:
// inspect exposes the lock's cli_version and a current/stale state, not
// synced_at; that key is pinned by internal/cliversion
// TestReadInstalledVersionAndLockMeta.
func TestVerPortLockMeta(t *testing.T) {
	lock := func(s string) *string { return &s }
	t.Run("lock absent is unknown", func(t *testing.T) {
		state := verPortSetup(t, "0.12.2", "", nil).inspect(t)
		if state.LockCLIVersion != nil {
			t.Errorf("lock_cli_version = %v, want null", *state.LockCLIVersion)
		}
		if state.LockState != "unknown" {
			t.Errorf("lock_state = %q, want %q", state.LockState, "unknown")
		}
	})
	t.Run("lock at the installed version is current", func(t *testing.T) {
		state := verPortSetup(t, "0.12.2", "",
			lock("[meta]\ncli_version = \"0.12.2\"\nsynced_at = \"2026-06-23T12:00:00Z\"\n")).inspect(t)
		verPortWantStr(t, "lock_cli_version", state.LockCLIVersion, "0.12.2")
		if state.LockState != "current" {
			t.Errorf("lock_state = %q, want %q", state.LockState, "current")
		}
	})
	t.Run("lock at another version is stale", func(t *testing.T) {
		state := verPortSetup(t, "0.12.2", "",
			lock("[meta]\ncli_version = \"0.11.0\"\nsynced_at = \"2026-06-23T12:00:00Z\"\n")).inspect(t)
		verPortWantStr(t, "lock_cli_version", state.LockCLIVersion, "0.11.0")
		if state.LockState != "stale" {
			t.Errorf("lock_state = %q, want %q", state.LockState, "stale")
		}
	})
}
