package upgrade

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The upgrading process is the old binary, so the new one renews the skill.
func TestUpgradeRunsTheNewBinaryToRefreshTheSkill(t *testing.T) {
	for _, tc := range []struct {
		name   string
		setup  bool
		script string
		want   string
	}{
		{name: "after setup", setup: true, script: "#!/bin/sh\necho \"$*\" > \"$AI_SPECS_HOME/called\"\n", want: "setup --refresh\n"},
		{name: "a failed refresh is only a warning", setup: true, script: "#!/bin/sh\nexit 1\n"},
		{name: "never set up", script: "#!/bin/sh\necho \"$*\" > \"$AI_SPECS_HOME/called\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeBinaryInstall(t, "1.0.0")
			if tc.setup {
				writeFile(t, filepath.Join(f.aiSpecs, "setup.json"), "{}", 0o644)
			}
			srv := serveVerifiedAsset(t, f, []byte(tc.script))
			env := f.env()
			env.ReleaseBase = srv.URL
			var out, errb bytes.Buffer
			if code := Run(nil, env, &out, &errb); code != ExitOK {
				t.Fatalf("on %s: code=%d stderr=%s", runtime.GOOS, code, errb.String())
			}
			got, _ := os.ReadFile(filepath.Join(f.aiSpecs, "called"))
			if string(got) != tc.want {
				t.Errorf("new binary called with %q, want %q", got, tc.want)
			}
			if failed := bytes.Contains(errb.Bytes(), []byte("Warning: could not refresh")); failed != (tc.name == "a failed refresh is only a warning") {
				t.Errorf("stderr = %q", errb.String())
			}
		})
	}
}
