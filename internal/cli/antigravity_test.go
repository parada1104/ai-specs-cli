package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func assertAntigravityProto(t *testing.T, stdout, wantDecision string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("invalid protojson %q: %v", stdout, err)
	}
	for k := range doc {
		if k != "decision" && k != "reason" {
			t.Errorf("unexpected protojson key %q in %s", k, stdout)
		}
	}
	if got := doc["decision"]; got != wantDecision {
		t.Errorf("decision = %v, want %q (stdout=%s)", got, wantDecision, stdout)
	}
	return doc
}

func TestAntigravityGateCLIFormats(t *testing.T) {
	repo := t.TempDir()
	home := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-b", "feat/demo")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(repo, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "ai-specs", "ai-specs.toml"), []byte("[project]\nname='demo'\n[recipes.plan-build-flow]\nenabled=true\n[recipes.plan-build-flow.config]\nmode='odd'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "odd", "specs", "core"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "odd", "specs", "core", "spec.md"), []byte("# core\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-m", "init")

	// Simulate Antigravity invoking hooks with cwd = .agents/plugins/ai-specs.
	pluginDir := filepath.Join(repo, ".agents", "plugins", "ai-specs")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(pluginDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	t.Run("plan-build-gate denies direct odd/specs edit with exit 0", func(t *testing.T) {
		payload := `{"cwd":"` + repo + `","hookEventName":"PreToolUse","toolCall":{"id":"1","name":"write_file","args":{"Path":"` + filepath.Join(repo, "odd", "specs", "core", "spec.md") + `"}}}`
		var out, errBuf bytes.Buffer
		rc := Run([]string{"plan-build-gate", "--format", "antigravity"}, home, strings.NewReader(payload), &out, &errBuf)
		if rc != 0 {
			t.Fatalf("rc=%d want 0 stderr=%s", rc, errBuf.String())
		}
		doc := assertAntigravityProto(t, out.String(), "deny")
		if doc["reason"] == nil || doc["reason"] == "" {
			t.Errorf("expected deny reason, got %s", out.String())
		}
	})

	t.Run("plan-build-gate allows odd/tasks edit with exit 0", func(t *testing.T) {
		payload := `{"cwd":"` + repo + `","hookEventName":"PreToolUse","toolCall":{"id":"2","name":"edit_file","args":{"Path":"` + filepath.Join(repo, "odd", "tasks", "demo.md") + `"}}}`
		var out, errBuf bytes.Buffer
		rc := Run([]string{"plan-build-gate", "--format", "antigravity"}, home, strings.NewReader(payload), &out, &errBuf)
		if rc != 0 {
			t.Fatalf("rc=%d want 0 stderr=%s", rc, errBuf.String())
		}
		assertAntigravityProto(t, out.String(), "allow")
	})

	t.Run("tracker-card-gate returns valid protojson allow with exit 0", func(t *testing.T) {
		payload := `{"cwd":"` + repo + `","hookEventName":"PreToolUse","toolCall":{"id":"3","name":"run_command","args":{"CommandLine":"git status"}}}`
		var out, errBuf bytes.Buffer
		rc := Run([]string{"tracker-card-gate", "--format", "antigravity"}, home, strings.NewReader(payload), &out, &errBuf)
		if rc != 0 {
			t.Fatalf("rc=%d want 0 stderr=%s", rc, errBuf.String())
		}
		assertAntigravityProto(t, out.String(), "allow")
	})

	t.Run("unknown format rejected across all 3 gates", func(t *testing.T) {
		for _, verb := range []string{"worktree-gate", "plan-build-gate", "tracker-card-gate"} {
			var out, errBuf bytes.Buffer
			rc := Run([]string{verb, "--format", "bogus"}, home, strings.NewReader("{}"), &out, &errBuf)
			if rc != 2 || !strings.Contains(errBuf.String(), "unknown --format") {
				t.Errorf("%s --format bogus: rc=%d stderr=%q", verb, rc, errBuf.String())
			}
		}
	})
}
