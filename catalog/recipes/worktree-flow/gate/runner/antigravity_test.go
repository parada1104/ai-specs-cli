package runner

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseEventAntigravityPayloads(t *testing.T) {
	dir := t.TempDir()

	t.Run("write_file with workspacePaths fallback", func(t *testing.T) {
		payload := `{"workspacePaths":["` + dir + `"],"hookEventName":"PreToolUse","toolCall":{"id":"t1","name":"write_file","args":{"Path":"foo.go"}}}`
		ev := ParseEvent(strings.NewReader(payload), "/elsewhere")
		if ev.Mode != "path" || ev.Tool != "write_file" || ev.Cwd != dir || !ev.CwdTrusted {
			t.Fatalf("unexpected event: %+v", ev)
		}
		if len(ev.Candidates) != 1 || ev.Candidates[0].Path != "foo.go" || ev.Candidates[0].Base != dir {
			t.Fatalf("unexpected candidates: %+v", ev.Candidates)
		}
	})

	t.Run("run_command with cwd", func(t *testing.T) {
		payload := `{"cwd":"` + dir + `","hookEventName":"PreToolUse","toolCall":{"id":"t2","name":"run_command","args":{"CommandLine":"echo hi > out.txt"}}}`
		ev := ParseEvent(strings.NewReader(payload), "/elsewhere")
		if ev.Mode != "shell" || ev.Tool != "run_command" || ev.Cwd != dir || !ev.CwdTrusted {
			t.Fatalf("unexpected event: %+v", ev)
		}
		if len(ev.Candidates) == 0 {
			t.Fatalf("expected shell write candidate, got none")
		}
	})
}

func TestRunAntigravityFormatStrictProtoJSON(t *testing.T) {
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-b", "development")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "init")

	checkProto := func(t *testing.T, stdout string, wantDecision string) map[string]any {
		t.Helper()
		var doc map[string]any
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatalf("invalid JSON %q: %v", stdout, err)
		}
		for k := range doc {
			if k != "decision" && k != "reason" {
				t.Errorf("unexpected protojson key %q in %s", k, stdout)
			}
		}
		if doc["decision"] != wantDecision {
			t.Errorf("decision = %v, want %q in %s", doc["decision"], wantDecision, stdout)
		}
		return doc
	}

	t.Run("deny on protected branch always exits 0", func(t *testing.T) {
		payload := `{"cwd":"` + repo + `","hookEventName":"PreToolUse","toolCall":{"id":"1","name":"write_file","args":{"Path":"` + filepath.Join(repo, "foo.go") + `"}}}`
		var out, errBuf bytes.Buffer
		rc := Run([]string{"--gate-mode", "always", "--format", "antigravity"}, strings.NewReader(payload), &out, &errBuf, "test")
		if rc != 0 {
			t.Fatalf("rc = %d, want 0", rc)
		}
		doc := checkProto(t, out.String(), "deny")
		if doc["reason"] == "" || doc["reason"] == nil {
			t.Errorf("expected non-empty reason in %s", out.String())
		}
	})

	t.Run("ask mode emits ask and exits 0", func(t *testing.T) {
		payload := `{"cwd":"` + repo + `","hookEventName":"PreToolUse","toolCall":{"id":"2","name":"run_command","args":{"CommandLine":"echo hi > foo.txt"}}}`
		var out, errBuf bytes.Buffer
		rc := Run([]string{"--gate-mode", "ask", "--format", "antigravity"}, strings.NewReader(payload), &out, &errBuf, "test")
		if rc != 0 {
			t.Fatalf("rc = %d, want 0", rc)
		}
		checkProto(t, out.String(), "ask")
	})

	t.Run("safe command allows and exits 0", func(t *testing.T) {
		payload := `{"cwd":"` + repo + `","hookEventName":"PreToolUse","toolCall":{"id":"3","name":"run_command","args":{"CommandLine":"git status"}}}`
		var out, errBuf bytes.Buffer
		rc := Run([]string{"--gate-mode", "always", "--format", "antigravity"}, strings.NewReader(payload), &out, &errBuf, "test")
		if rc != 0 {
			t.Fatalf("rc = %d, want 0", rc)
		}
		checkProto(t, out.String(), "allow")
	})

	t.Run("unknown format rejected", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		rc := Run([]string{"--format", "bogus"}, strings.NewReader("{}"), &out, &errBuf, "test")
		if rc == 0 || !strings.Contains(errBuf.String(), "unknown --format") {
			t.Fatalf("rc=%d stderr=%q, want error", rc, errBuf.String())
		}
	})
}
