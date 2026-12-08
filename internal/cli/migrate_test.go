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

func migrateFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"ai-specs/ai-specs.toml":              "[project]\nname = \"fx\"\n\n[recipes.plan-build-flow]\nenabled = true\n[recipes.plan-build-flow.config]\nmode = \"openspec\"\n",
		"openspec/changes/c1/tasks.md":        "# c1\n\n## Tasks\n\n- [ ] t\n",
		"openspec/changes/c1/proposal.md":     "# Proposal\n\nWhy.\n",
		"openspec/changes/c1/specs/d/spec.md": "## ADDED Requirements\n\n### Requirement: R\n\nSHALL r.\n",
	}
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "fx"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return root
}

func runMigrateCLI(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"migrate"}, args...), "", strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestMigrateVerbContract(t *testing.T) {
	root := migrateFixture(t)

	code, out, _ := runMigrateCLI("--to", "odd", "--root", root, "--json")
	if code != 0 {
		t.Fatalf("dry run exit %d", code)
	}
	var report struct {
		Status    string `json:"status"`
		Pending   int    `json:"pending"`
		Questions []struct {
			ID          string `json:"id"`
			Recommended string `json:"recommended"`
			Options     []struct {
				ID string `json:"id"`
			} `json:"options"`
		} `json:"questions"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if report.Status != "needs-answers" || report.Pending != 1 || report.Questions[0].ID != "proposal:c1/proposal.md" || report.Questions[0].Recommended != "embed" {
		t.Fatalf("report: %+v", report)
	}

	if code, _, errOut := runMigrateCLI("--to", "odd", "--root", root, "--apply"); code != 3 || !strings.Contains(errOut, "nothing was applied") {
		t.Fatalf("pending apply: exit %d %s", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(root, "odd")); err == nil {
		t.Fatal("pending apply wrote odd/")
	}
	if code, _, errOut := runMigrateCLI("--to", "odd", "--root", root, "--answer", "proposal:c1/proposal.md=shred"); code != 2 || !strings.Contains(errOut, "option must be one of embed, file") {
		t.Fatalf("bad option: exit %d %s", code, errOut)
	}
	for _, bad := range [][]string{{"--to", "x"}, {"--to", "odd", "--apply", "--dry-run"}, {"--to", "odd", "--answer", "noequals"}, {"--bogus"}} {
		if code, _, _ := runMigrateCLI(bad...); code != 2 {
			t.Errorf("%v: exit %d, want 2", bad, code)
		}
	}

	answers := filepath.Join(t.TempDir(), "answers.json")
	if err := os.WriteFile(answers, []byte(`{"proposal:c1/proposal.md":"embed"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runMigrateCLI("--to", "odd", "--root", root, "--apply", "--answers", answers)
	if code != 0 || !strings.Contains(out, "applied; previous layout backed up at ") {
		t.Fatalf("apply: exit %d\n%s\n%s", code, out, errOut)
	}
	exec.Command("git", "-C", root, "add", "-A").Run()
	exec.Command("git", "-C", root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "m").Run()
	if code, out, _ := runMigrateCLI("--to", "odd", "--root", root, "--apply"); code != 0 || !strings.Contains(out, "nothing to do") {
		t.Fatalf("rerun: exit %d\n%s", code, out)
	}
	if code, _, errOut := runMigrateCLI("--to", "sdd", "--root", filepath.Join(root, "odd")); code != 1 || !strings.Contains(errOut, "ERROR: ") {
		t.Fatalf("subdirectory root: exit %d %s", code, errOut)
	}
}

func TestMigrateHelpIsListed(t *testing.T) {
	code, out, _ := runMigrateCLI("--help")
	if code != 0 || !strings.Contains(out, "Usage: ai-specs migrate --to odd|sdd") || !strings.Contains(out, "3 --apply with unanswered questions") {
		t.Fatalf("help: %d\n%s", code, out)
	}
	help, _ := os.ReadFile("help.txt")
	if !strings.Contains(string(help), "migrate --to odd|sdd") {
		t.Fatal("root help does not list migrate")
	}
}
