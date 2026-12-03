package sync

// Ported from tests/test_skill_sync_consumer.py: bundled-skills/skill-sync/assets/sync.sh
// validates each SKILL.md through the native `ai-specs skills validate` and
// extracts its fields with `skills field`. A stub binary records its argv, so
// these tests fail if the script goes back to python3.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const skillSyncDemoSkill = `---
name: demo
description: Demo skill.
license: Apache-2.0
metadata:
  author: tests
  version: "1.0"
  scope: [root]
  auto_invoke:
    - "Run demo"
---
Body.
`

const skillSyncStub = `#!/bin/sh
printf '%s\n' "$*" >> "$STUB_LOG"
if [ "$STUB_FAIL" = "1" ]; then
  echo '{"error": {"field": "name", "message": "is required", "path": null}}' >&2
  exit 1
fi
if [ "$1 $2" = "skills field" ]; then
  cat > /dev/null
  case "$3" in
    name) echo demo ;;
    scope) echo root ;;
    auto_invoke) echo 'Run demo' ;;
  esac
  exit 0
fi
echo '{"enabled": true, "name": "demo", "scope": ["root"], "auto_invoke": ["Run demo"], "warnings": []}'
`

func skillSyncScriptPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(gitignoreRepoRoot(t), "bundled-skills", "skill-sync", "assets", "sync.sh")
}

// runSkillSync copies sync.sh four levels below a scratch project root, as in
// the installed cache layout, and runs it against the argv-logging stub.
func runSkillSync(t *testing.T, fail bool) (stdout, stderr string, code int, log string) {
	t.Helper()
	tmp := t.TempDir()
	proj := filepath.Join(tmp, "proj")
	script := filepath.Join(proj, ".bundled", "skills", "skill-sync", "assets", "sync.sh")
	raw, err := os.ReadFile(skillSyncScriptPath(t))
	if err != nil {
		t.Fatalf("read sync.sh: %v", err)
	}
	writeRefreshFile(t, script, string(raw), 0o755)
	writeRefreshFile(t, filepath.Join(proj, "ai-specs", "ai-specs.toml"), "[project]\nname = \"demo\"\n", 0o644)
	writeRefreshFile(t, filepath.Join(proj, "ai-specs", "skills", "demo", "SKILL.md"), skillSyncDemoSkill, 0o644)
	stub := filepath.Join(tmp, "ai-specs-stub")
	writeRefreshFile(t, stub, skillSyncStub, 0o755)
	logPath := filepath.Join(tmp, "argv.log")

	env := []string{}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "AI_SPECS_HOME=") {
			env = append(env, kv)
		}
	}
	failFlag := "0"
	if fail {
		failFlag = "1"
	}
	cmd := exec.Command("bash", script)
	cmd.Dir = proj
	cmd.Env = append(env, "AI_SPECS_GO_BIN="+stub, "STUB_LOG="+logPath, "STUB_FAIL="+failFlag)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	runErr := cmd.Run()
	if cmd.ProcessState == nil {
		t.Fatalf("run sync.sh: %v", runErr)
	}
	logged, _ := os.ReadFile(logPath)
	return out.String(), errOut.String(), cmd.ProcessState.ExitCode(), string(logged)
}

// tests/test_skill_sync_consumer.py::test_validates_each_skill_through_the_native_verb
func TestSkillSyncValidatesEachSkillThroughTheNativeVerb(t *testing.T) {
	stdout, stderr, code, log := runSkillSync(t, false)
	if code != 0 {
		t.Fatalf("sync.sh exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "All skills have sync metadata") {
		t.Errorf("stdout lacks the all-clear line:\n%s", stdout)
	}
	lines := strings.Split(strings.TrimSpace(log), "\n")
	if !regexp.MustCompile(`^skills validate .*ai-specs/skills/demo/SKILL\.md$`).MatchString(lines[0]) {
		t.Errorf("first argv = %q, want a `skills validate` of the demo SKILL.md", lines[0])
	}
	for _, want := range []string{"skills field name", "skills field scope", "skills field auto_invoke"} {
		found := false
		for _, line := range lines {
			found = found || line == want
		}
		if !found {
			t.Errorf("missing %q in argv log %q", want, lines)
		}
	}
	script, err := os.ReadFile(skillSyncScriptPath(t))
	if err != nil {
		t.Fatalf("read sync.sh: %v", err)
	}
	if strings.Contains(string(script), "python3") {
		t.Error("sync.sh still mentions python3")
	}
}

// tests/test_skill_sync_consumer.py::test_invalid_skill_is_reported_as_invalid
func TestSkillSyncReportsInvalidSkill(t *testing.T) {
	stdout, stderr, _, _ := runSkillSync(t, true)
	if !strings.Contains(stdout, "invalid") {
		t.Errorf("stdout lacks the invalid marker:\n%s", stdout)
	}
	if !strings.Contains(stderr, "is required") {
		t.Errorf("stderr lacks the validation message:\n%s", stderr)
	}
}
