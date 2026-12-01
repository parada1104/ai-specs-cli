package cli

// Real-flow scenario for the artifact scope (artifact-scope-subrepo S5/S7): the built
// CLI runs against a superproject with one nested subrepo checkout, so the artifact
// root, the change pairing and the superproject exemption are observed the way an
// agent hook observes them.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// scopeSuperFlow builds a superproject declaring apps/api as a subrepo, with the
// artifact scope declared on the superproject manifest, plus that subrepo checkout on
// branch feat/thing. An empty declared value omits the key.
func scopeSuperFlow(t *testing.T, declared string) (string, string) {
	t.Helper()
	super := t.TempDir()
	flowGit(t, super, "init", "-b", "main")
	flowGit(t, super, "config", "user.email", "flow@example.invalid")
	flowGit(t, super, "config", "user.name", "flow")
	manifest := "[project]\nname = \"workspace\"\nsubrepos = [\"apps/api\"]\n"
	if declared != "" {
		manifest += "artifact_scope = \"" + declared + "\"\n"
	}
	manifest += "\n[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\nmode = \"odd\"\n"
	flowWrite(t, super, "ai-specs/ai-specs.toml", manifest)
	flowWrite(t, super, "README.md", "# workspace\n")
	flowGit(t, super, "add", "-A")
	flowGit(t, super, "commit", "-m", "base")

	api := filepath.Join(super, "apps", "api")
	if err := os.MkdirAll(api, 0o755); err != nil {
		t.Fatal(err)
	}
	flowGit(t, api, "init", "-b", "main")
	flowGit(t, api, "config", "user.email", "flow@example.invalid")
	flowGit(t, api, "config", "user.name", "flow")
	flowWrite(t, api, "src/app.go", "package src\n")
	flowGit(t, api, "add", "-A")
	flowGit(t, api, "commit", "-m", "base")
	flowGit(t, api, "checkout", "-b", "feat/thing")
	return super, api
}

func TestArtifactScopeGateFlow(t *testing.T) {
	bin, _ := smokeSetup(t)

	t.Run("a subrepo session owns its canonical tree", func(t *testing.T) {
		_, api := scopeSuperFlow(t, "subrepo")
		target := filepath.Join(api, "odd", "specs", "cap", "spec.md")
		stdout, stderr, code := flowRun(t, bin, api, flowEvent(api, target), "plan-build-gate")
		if code != 2 || stdout != "" || !strings.Contains(stderr, "R1:") {
			t.Fatalf("gate = (%d, %q, %q), want exit 2 naming R1", code, stdout, stderr)
		}
		for _, name := range []string{"odd/changes/thing/specs/", "ai-specs specs promote"} {
			if !strings.Contains(stderr, name) {
				t.Errorf("refusal %q does not name %q", stderr, name)
			}
		}
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Fatalf("refused target stat err = %v, want it absent", err)
		}
	})

	t.Run("a subrepo production write is silent", func(t *testing.T) {
		_, api := scopeSuperFlow(t, "subrepo")
		stdout, stderr, code := flowRun(t, bin, api, flowEvent(api, "src/app.go"), "plan-build-gate")
		if code != 0 || stdout != "" || stderr != "" {
			t.Fatalf("gate = (%d, %q, %q), want silence", code, stdout, stderr)
		}
	})

	t.Run("the superproject owes no artifact", func(t *testing.T) {
		super, _ := scopeSuperFlow(t, "subrepo")
		_, stderr, code := flowRun(t, bin, super, flowEvent(super, "src/tool.go"), "plan-build-gate", "--explain")
		if code != 0 || !strings.Contains(stderr, `artifact_scope = "subrepo"`) {
			t.Fatalf("explain = (%d, %q), want the superproject exemption", code, stderr)
		}
	})

	t.Run("the superproject still refuses its own canonical tree", func(t *testing.T) {
		super, _ := scopeSuperFlow(t, "subrepo")
		target := filepath.Join(super, "odd", "specs", "cap", "spec.md")
		_, stderr, code := flowRun(t, bin, super, flowEvent(super, target), "plan-build-gate")
		if code != 2 || !strings.Contains(stderr, "R1:") {
			t.Fatalf("gate = (%d, %q), want exit 2 naming R1", code, stderr)
		}
	})

	t.Run("the default scope grades the superproject as before", func(t *testing.T) {
		super, _ := scopeSuperFlow(t, "")
		stdout, stderr, code := flowRun(t, bin, super, flowEvent(super, "src/tool.go"), "plan-build-gate", "--explain")
		want := "plan-build-gate: tier none; refutations none\n"
		if code != 0 || stdout != "" || stderr != want {
			t.Fatalf("explain = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, "", want)
		}
	})
}
