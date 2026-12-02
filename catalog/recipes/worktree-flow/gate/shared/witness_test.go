package shared

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestWitnessWrittenAtIsUTCSecondPrecision pins the instant format the Python
// writer produced with strftime("%Y-%m-%dT%H:%M:%SZ") — UTC at second precision —
// where the surviving contract now lives: the shared witness producer.
//
// Coverage note (GO-20 U2e T5 PR4a S5): the retired
// tests/test_binding_bridge.py pinned this format through the bridge flag, and
// the only other Go assertion lived in the gate's package-main wrapper test,
// which dies with --resolve-bindings in PR4b. The expectations are the Python
// bridge's cases verbatim.
func TestWitnessWrittenAtIsUTCSecondPrecision(t *testing.T) {
	cases := []struct {
		name string
		now  time.Time
		want string
	}{
		{name: "utc", now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), want: "2026-01-02T03:04:05Z"},
		{name: "offset is converted to utc", now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("minus3", -3*3600)), want: "2026-01-02T06:04:05Z"},
		{name: "sub-second precision is truncated", now: time.Date(2026, 1, 2, 3, 4, 5, 999999999, time.UTC), want: "2026-01-02T03:04:05Z"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := WitnessWrittenAt(tc.now); got != tc.want {
				t.Fatalf("WitnessWrittenAt(%v) = %q, want %q", tc.now, got, tc.want)
			}
		})
	}
}

const (
	witnessManifestHead = "[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\n"
	witnessTrackingYAML = "schema: spec-driven\ntracking:\n  tracker: trello\n"
	witnessTrackingToml = "\n[tracking]\ntracker = \"trello\"\n"
)

func witnessWrite(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// S11: the tracking declaration is read where the mode keeps it — the manifest's
// [tracking] table in odd, openspec/config.yaml in openspec — so the witness keeps
// reporting a declared tracker once openspec/config.yaml leaves an odd repo.
func TestTrackingDeclaredFollowsTheMode(t *testing.T) {
	cases := []struct {
		name     string
		manifest string // "" writes no manifest
		yaml     bool
		want     bool
	}{
		{"odd reads the manifest table", witnessManifestHead + "mode = \"odd\"\n" + witnessTrackingToml, false, true},
		{"odd ignores openspec/config.yaml", witnessManifestHead + "mode = \"odd\"\n", true, false},
		{"openspec reads openspec/config.yaml", witnessManifestHead + "mode = \"openspec\"\n", true, true},
		{"openspec ignores the manifest table", witnessManifestHead + "mode = \"openspec\"\n" + witnessTrackingToml, false, false},
		{"no manifest falls back to openspec", "", true, true},
		{"no declaration anywhere", witnessManifestHead + "mode = \"odd\"\n", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.manifest != "" {
				witnessWrite(t, root, "ai-specs/ai-specs.toml", tc.manifest)
			}
			if tc.yaml {
				witnessWrite(t, root, "openspec/config.yaml", witnessTrackingYAML)
			}
			if got := TrackingDeclared(root); got != tc.want {
				t.Fatalf("TrackingDeclared = %v, want %v", got, tc.want)
			}
		})
	}
}

// An auto mode follows the Gentle AI state directory of the git common dir, exactly
// as the CLI's mode resolver does.
func TestTrackingDeclaredAutoModeFollowsTheGentleAIState(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git unavailable: %v %s", err, out)
	}
	witnessWrite(t, root, "ai-specs/ai-specs.toml", witnessManifestHead+"mode = \"auto\"\n"+witnessTrackingToml)
	witnessWrite(t, root, "openspec/config.yaml", witnessTrackingYAML)
	if !TrackingDeclared(root) {
		t.Fatal("auto without Gentle AI state is openspec: want the openspec/config.yaml declaration")
	}
	if err := os.MkdirAll(filepath.Join(root, ".git", "gentle-ai"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "openspec", "config.yaml")); err != nil {
		t.Fatal(err)
	}
	if !TrackingDeclared(root) {
		t.Fatal("auto with Gentle AI state is odd: want the manifest declaration")
	}
}
