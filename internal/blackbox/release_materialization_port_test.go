package blackbox

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const relMatManifest = `[project]
name = "clean-materialization"
subrepos = []

[agents]
enabled = ["claude", "cursor", "opencode", "pi", "omp"]

[recipes.worktree-flow]
enabled = true
[recipes.worktree-flow.config]
integration_branch = "development"

[recipes.git-pr-flow]
enabled = true
[recipes.git-pr-flow.config]
base_branch = "development"

[recipes.session-context]
enabled = true

[recipes.tdd-flow]
enabled = true
[recipes.tdd-flow.config]
test_command = "./tests/validate.sh"

[recipes.plan-build-flow]
enabled = true
`

// Doctor prints "<severity:5s>  <name>  <message>" with a two-space prefix; the
// summary's "N ERROR" must not match.
var relMatDoctorError = regexp.MustCompile(`(?m)^\s*ERROR  `)

// The doctor PLATFORM table per enabled agent, as fixture data. No [mcp.*] in
// the manifest, so no MCP adapter files are required.
var relMatOutputPaths = []string{
	"CLAUDE.md", ".claude/skills", ".claude/commands",
	".cursor/skills", ".cursor/commands",
	".opencode/skills", ".opencode/commands",
	".pi/skills",
	".omp/AGENTS.md", ".omp/skills", ".omp/commands",
}

var relMatBundledSkills = []string{
	"context-precedence", "harness-lifecycle", "harness-migrate", "harness-recipes", "harness-skills-deps", "session-bootstrap", "skill-creator", "skill-sync",
}

// ReleaseMaterializationTests.test_isolated_init_sync_doctor_materializes_clean_consumer.
// Fixture boundary: hermetic (no network, no git tag); AI_SPECS_HOME is a
// symlink farm over this checkout with no lib/ and dist/ai-specs the binary.
func TestRelMatIsolatedInitSyncDoctorMaterializesCleanConsumer(t *testing.T) {
	base := TempDir(t)
	workspace := filepath.Join(base, "workspace")
	mustMkdir(t, workspace)
	home := isolatedHomeIn(t, base, true)
	if err := os.Remove(filepath.Join(home, "lib")); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	mustMkdir(t, filepath.Join(home, "dist"))
	if err := os.Symlink(binary, filepath.Join(home, "dist", "ai-specs")); err != nil {
		t.Fatal(err)
	}
	opts := Options{
		Home:   home,
		TmpDir: base,
		Env: map[string]string{
			"AI_SPECS_GATE_OFFLINE": "1",
			"AI_SPECS_VENDOR_FIXTURE_ROOT": filepath.Join(repoRoot, "tests", "fixtures",
				"kepano-obsidian-skills"),
		},
	}

	version := strings.TrimSpace(ReadFile(t, filepath.Join(repoRoot, "VERSION")))
	dogfood := filepath.Join(repoRoot, "ai-specs", ".ai-specs.lock")
	lockBefore, err := os.ReadFile(dogfood)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}

	if r := RunWith(t, workspace, opts, "init"); r.Code != 0 {
		t.Fatalf("init exit = %d\n%s", r.Code, r.Stderr)
	}
	WriteFile(t, filepath.Join(workspace, "ai-specs", "ai-specs.toml"), relMatManifest)

	if r := RunWith(t, workspace, opts, "sync"); r.Code != 0 {
		t.Fatalf("sync exit = %d\n%s%s", r.Code, r.Stderr, r.Stdout)
	}

	lockPath := filepath.Join(workspace, "ai-specs", ".ai-specs.lock")
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatal("temporary lock missing after sync")
	}
	meta := regexp.MustCompile(`(?s)\[meta\]\n(.*?)(?:\n\[|\z)`).FindStringSubmatch(ReadFile(t, lockPath))
	if meta == nil {
		t.Fatal("lock has no [meta] section")
	}
	cv := regexp.MustCompile(`(?m)^cli_version = "([^"]*)"`).FindStringSubmatch(meta[1])
	if cv == nil || cv[1] != version {
		t.Errorf("lock cli_version = %v, want %q", cv, version)
	}

	r := RunWith(t, workspace, opts, "doctor")
	combined := r.Stdout + r.Stderr
	if r.Code != 0 {
		t.Fatalf("doctor exit = %d\n%s", r.Code, combined)
	}
	var errLines []string
	for _, ln := range strings.Split(combined, "\n") {
		if relMatDoctorError.MatchString(ln) {
			errLines = append(errLines, ln)
		}
	}
	if len(errLines) != 0 {
		t.Errorf("doctor reported ERROR severity:\n%s\n\n%s", strings.Join(errLines, "\n"), combined)
	}

	if _, err := os.Stat(filepath.Join(workspace, "AGENTS.md")); err != nil {
		t.Error("AGENTS.md missing")
	}
	for _, rel := range relMatOutputPaths {
		if _, err := os.Stat(filepath.Join(workspace, rel)); err != nil {
			t.Errorf("missing generated output: %s", rel)
		}
	}
	for _, id := range relMatBundledSkills {
		leftover := filepath.Join(workspace, "ai-specs", "skills", id)
		if _, err := os.Stat(leftover); err == nil {
			t.Errorf("CLI-bundled skill copied into project skills/: %s", leftover)
		}
	}

	gate := filepath.Join(workspace, "ai-specs", "recipes", "worktree-flow", "hooks", "worktree-gate.sh")
	if _, err := os.Stat(gate); err == nil {
		t.Error("the worktree gate is CLI-served, not materialized")
	}
	if _, err := os.Stat(filepath.Join(workspace, ".claude", "settings.json")); err != nil {
		t.Error("the CLI-served hook must still be wired into the harness")
	}

	lockAfter, err := os.ReadFile(dogfood)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if !bytes.Equal(lockAfter, lockBefore) {
		t.Error("clean-materialization gate must not rewrite the candidate dogfood lock")
	}
}
