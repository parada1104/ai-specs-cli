// Ported from tests/test_runtime_brief_baseline.py, tests/test_runtime_brief_ownership.py
// and tests/test_agents_md_render_opt_out.py: the init-driven half of the AGENTS.md
// brief lifecycle (init writes it, sync preserves it, doctor reports it, render=false
// opts out). The sync-verb ownership matrix lives in internal/sync.
package blackbox

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	briefPortMarker      = "<!-- ai-specs:runtime-brief -->"
	briefPortPlaceholder = "# AGENTS.md - Runtime context"
)

// briefPortInit makes an empty project, runs a first init against a shared home
// and returns both. A sequence of commands needs one home (see Options.Home).
func briefPortInit(t *testing.T) (project, home string) {
	t.Helper()
	base := TempDir(t)
	home = isolatedHomeIn(t, base, true)
	project = filepath.Join(base, "project")
	mustMkdir(t, project)
	briefPortRun(t, project, home, "init")
	return project, home
}

// briefPortRun runs one verb and fails the test on a non-zero exit.
func briefPortRun(t *testing.T, project, home string, args ...string) Result {
	t.Helper()
	result := RunWith(t, project, Options{Home: home}, args...)
	if result.Code != 0 {
		t.Fatalf("%s exit = %d, want 0:\n%s", strings.Join(args, " "), result.Code, result.Output())
	}
	return result
}

// briefPortRenderFalse mirrors append_brief_render_false: an explicit table, so
// the template's own comments can never satisfy detection.
func briefPortRenderFalse(t *testing.T, project string) {
	t.Helper()
	path := filepath.Join(project, "ai-specs", "ai-specs.toml")
	WriteFile(t, path, strings.TrimRight(ReadFile(t, path), "\n")+"\n\n[brief]\nrender = false\n\n")
}

func TestBriefPortFreshInitProducesBehavioralBrief(t *testing.T) {
	project, _ := briefPortInit(t)
	content := ReadFile(t, filepath.Join(project, "AGENTS.md"))

	for _, want := range []string{
		"## Workflow Rules",
		"A session works on one explicit user request",
		"## Conflict Policy",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("AGENTS.md lacks %q:\n%s", want, content)
		}
	}
	start := strings.Index(content, "## Conflict Policy")
	if start < 0 {
		return
	}
	section := content[start:]
	if next := strings.Index(section[4:], "\n## "); next >= 0 {
		section = section[:next+4]
	}
	if bullets := strings.Count(section, "\n- "); bullets < 2 {
		t.Errorf("## Conflict Policy has %d bullets, want at least 2:\n%s", bullets, section)
	}
}

func TestBriefPortFreshInitLeaksNoDogfoodTokens(t *testing.T) {
	project, _ := briefPortInit(t)
	content := ReadFile(t, filepath.Join(project, "AGENTS.md"))
	for _, token := range []string{"69ec097f13e2d38ecd89a557", "nnodes/proyectos", "ai-specs-cli"} {
		if strings.Contains(content, token) {
			t.Errorf("baseline AGENTS.md leaks the project-specific token %q", token)
		}
	}
}

func TestBriefPortFreshInitHasNoUnrenderedPlaceholders(t *testing.T) {
	project, _ := briefPortInit(t)
	content := ReadFile(t, filepath.Join(project, "AGENTS.md"))
	if found := regexp.MustCompile(`\{config\.[A-Za-z_][A-Za-z0-9_]*\}`).FindAllString(content, -1); len(found) != 0 {
		t.Errorf("unrendered {config.KEY} placeholders: %v", found)
	}
	if strings.Contains(content, "{{") {
		t.Errorf("an unrendered {{ escape survived in AGENTS.md")
	}
}

func TestBriefPortInitThenSyncIsByteStable(t *testing.T) {
	project, home := briefPortInit(t)
	agents := filepath.Join(project, "AGENTS.md")
	afterInit := ReadFile(t, agents)

	briefPortRun(t, project, home, "sync")
	if afterSync := ReadFile(t, agents); afterSync != afterInit {
		t.Errorf("AGENTS.md changed between init and sync\n--- init ---\n%s\n--- sync ---\n%s", afterInit, afterSync)
	}
}

func TestBriefPortForceInitKeepsAMarkedBrief(t *testing.T) {
	project, home := briefPortInit(t)
	agents := filepath.Join(project, "AGENTS.md")
	marked := "# Manual Brief\n" + briefPortMarker + "\n\nCustom content.\n"
	WriteFile(t, agents, marked)

	briefPortRun(t, project, home, "init", "--force")
	if got := ReadFile(t, agents); got != marked {
		t.Errorf("--force init rewrote a marked brief:\n%s", got)
	}
}

func TestBriefPortInitKeepsAPreExistingBriefAndNamesTheRemedy(t *testing.T) {
	base := TempDir(t)
	home := isolatedHomeIn(t, base, true)
	project := filepath.Join(base, "project")
	original := "# written before ai-specs\n"
	WriteFile(t, filepath.Join(project, "AGENTS.md"), original)

	result := briefPortRun(t, project, home, "init")
	if got := ReadFile(t, filepath.Join(project, "AGENTS.md")); got != original {
		t.Errorf("init rewrote a pre-existing brief: %q", got)
	}
	if !strings.Contains(result.Output(), "--adopt-brief") {
		t.Errorf("init must name the --adopt-brief remedy:\n%s", result.Output())
	}
}

func TestBriefPortSyncAdoptBriefRecordsAnUntrackedBrief(t *testing.T) {
	base := TempDir(t)
	home := isolatedHomeIn(t, base, true)
	project := filepath.Join(base, "project")
	original := "# written before ai-specs\n"
	WriteFile(t, filepath.Join(project, "AGENTS.md"), original)
	briefPortRun(t, project, home, "init")

	lock := filepath.Join(project, "ai-specs", ".ai-specs.lock")
	const entry = `[managed."AGENTS.md"]`
	if strings.Contains(ReadFile(t, lock), entry) {
		t.Fatalf("an untracked brief must have no baseline after init:\n%s", ReadFile(t, lock))
	}

	briefPortRun(t, project, home, "sync", "--adopt-brief")
	if got := ReadFile(t, filepath.Join(project, "AGENTS.md")); got != original {
		t.Errorf("adoption must keep the user's bytes: %q", got)
	}
	if !strings.Contains(ReadFile(t, lock), entry) {
		t.Errorf("adoption must record the baseline:\n%s", ReadFile(t, lock))
	}
}

func TestBriefPortDoctorReportsAnUntrackedBriefWithBothRemedies(t *testing.T) {
	project := TempProject(t, "demo")
	WriteFile(t, filepath.Join(project, "AGENTS.md"), "# hand-written instructions\n")
	home := isolatedHomeIn(t, filepath.Dir(project), true)

	result := RunWith(t, project, Options{Home: home}, "doctor")
	var provenance []string
	for _, line := range strings.Split(result.Output(), "\n") {
		if strings.Contains(line, "brief-provenance") {
			provenance = append(provenance, line)
		}
	}
	if len(provenance) != 1 {
		t.Fatalf("want exactly one brief-provenance check, got %q", provenance)
	}
	for _, want := range []string{"untracked", "--adopt-brief", "runtime-brief"} {
		if !strings.Contains(result.Output(), want) {
			t.Errorf("doctor output lacks %q:\n%s", want, result.Output())
		}
	}
}

func TestBriefPortInitWritesThePlaceholderWhenRenderIsFalse(t *testing.T) {
	project, home := briefPortInit(t)
	agents := filepath.Join(project, "AGENTS.md")
	if err := os.Remove(agents); err != nil {
		t.Fatal(err)
	}
	briefPortRenderFalse(t, project)

	result := briefPortRun(t, project, home, "init")
	if got := strings.TrimSpace(ReadFile(t, agents)); got != briefPortPlaceholder {
		t.Errorf("AGENTS.md = %q, want the placeholder %q", got, briefPortPlaceholder)
	}
	if !strings.Contains(strings.ToLower(result.Stderr), "placeholder") {
		t.Errorf("init stderr must mention the placeholder:\n%s", result.Stderr)
	}
}

func TestBriefPortInitKeepsAManualBriefWhenRenderIsFalse(t *testing.T) {
	project, home := briefPortInit(t)
	agents := filepath.Join(project, "AGENTS.md")
	manual := "# My curated brief\n\nDo not touch.\n"
	WriteFile(t, agents, manual)
	briefPortRenderFalse(t, project)

	briefPortRun(t, project, home, "init")
	if got := ReadFile(t, agents); got != manual {
		t.Errorf("init rewrote a manual brief under render = false: %q", got)
	}
}

func TestBriefPortTwoSyncsWithRenderFalseAreByteStable(t *testing.T) {
	project, home := briefPortInit(t)
	agents := filepath.Join(project, "AGENTS.md")
	manual := "# Stable manual brief\n"
	WriteFile(t, agents, manual)
	briefPortRenderFalse(t, project)

	for i := 0; i < 2; i++ {
		result := briefPortRun(t, project, home, "sync")
		if !strings.Contains(result.Stdout, "skipped AGENTS.md (brief.render = false)") {
			t.Errorf("sync %d did not report the skip:\n%s", i+1, result.Output())
		}
		if got := ReadFile(t, agents); got != manual {
			t.Fatalf("AGENTS.md changed on sync %d: %q", i+1, got)
		}
	}
}
