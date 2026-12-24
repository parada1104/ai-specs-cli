package blackbox

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	adoptHeadings = "## Never deploy on Fridays\n\n## Never edit db/prod\n"

	adoptRule  = "Prices are stored in cents, never with decimals."
	adoptBrief = "# project\n\n- " + adoptRule + "\n"
)

func adoptProject(t *testing.T) (project, home, agents string) {
	t.Helper()
	base := TempDir(t)
	home = isolatedHomeIn(t, base, true)
	project = filepath.Join(base, "project")
	agents = filepath.Join(project, "AGENTS.md")
	WriteFile(t, agents, adoptBrief)
	briefPortRun(t, project, home, "init")
	return project, home, agents
}

// `sync --adopt-brief` used to keep the file and the sync after it replaced it with the
// generated brief, deleting every hand-written line.
func TestAdoptBriefNeverLosesAHandWrittenLine(t *testing.T) {
	project, home, agents := adoptProject(t)

	again := briefPortRun(t, project, home, "init", "--adopt-brief")
	if out := again.Output(); !strings.Contains(out, "keep   AGENTS.md") || strings.Contains(out, "render AGENTS.md") || !strings.Contains(out, adoptRule) {
		t.Errorf("init must show the refusal and say that it kept the file:\n%s", out)
	}
	refused := RunWith(t, project, Options{Home: home}, "sync", "--adopt-brief")
	if refused.Code == 0 || !strings.Contains(refused.Output(), adoptRule) {
		t.Fatalf("the adoption must stop and show the line it would lose (exit %d):\n%s", refused.Code, refused.Output())
	}
	for i := 1; i <= 2; i++ {
		result := briefPortRun(t, project, home, "sync")
		if got := ReadFile(t, agents); got != adoptBrief {
			t.Fatalf("sync %d changed a hand-written AGENTS.md:\n%s", i, got)
		}
		if !strings.Contains(result.Output(), "only the user runs it") {
			t.Errorf("sync %d must say how to decide:\n%s", i, result.Output())
		}
	}

	// With the line in ai-specs.toml, the file goes back to growing from there.
	manifest := filepath.Join(project, "ai-specs", "ai-specs.toml")
	toml := ReadFile(t, manifest)
	WriteFile(t, manifest, toml+"\n[brief]\nworkflow_rules = [\""+adoptRule+"\"]\n")
	briefPortRun(t, project, home, "sync", "--adopt-brief")
	WriteFile(t, manifest, toml+"\n[brief]\nworkflow_rules = [\""+adoptRule+"\", \"Added later.\"]\n")
	briefPortRun(t, project, home, "sync")
	for _, want := range []string{adoptRule, "Added later.", "## Project"} {
		if got := ReadFile(t, agents); !strings.Contains(got, want) {
			t.Errorf("the managed brief lacks %q:\n%s", want, got)
		}
	}
}

// Up to 1.0.1 the lock could already say that a hand-written file is ours.
func TestSyncKeepsAHandWrittenBriefAdoptedByAnOlderVersion(t *testing.T) {
	for _, brief := range []string{adoptBrief, adoptHeadings} {
		project, home, agents := adoptProject(t)
		WriteFile(t, agents, brief)
		lock := filepath.Join(project, "ai-specs", ".ai-specs.lock")
		entry := fmt.Sprintf("\n[managed.\"AGENTS.md\"]\nsha256 = \"%x\"\nkind = \"runtime-brief\"\npolicy = \"never-force\"\n", sha256.Sum256([]byte(brief)))
		WriteFile(t, lock, ReadFile(t, lock)+entry)

		if result := RunWith(t, project, Options{Home: home}, "brief", "check"); result.Code != 1 || !strings.Contains(result.Output(), "hand-written") {
			t.Errorf("brief check: exit %d, want 1 and hand-written:\n%s", result.Code, result.Output())
		}
		briefPortRun(t, project, home, "sync")
		if got := ReadFile(t, agents); got != brief {
			t.Errorf("sync replaced the hand-written file:\n%s", got)
		}
	}
}

// Rules written as headings are instructions too.
func TestAdoptBriefIsRefusedForRulesWrittenAsHeadings(t *testing.T) {
	project, home, agents := adoptProject(t)
	WriteFile(t, agents, adoptHeadings)
	result := RunWith(t, project, Options{Home: home}, "sync", "--adopt-brief")
	if result.Code == 0 || !strings.Contains(result.Output(), "Never deploy on Fridays") || !strings.Contains(result.Output(), "Never edit db/prod") {
		t.Fatalf("exit %d, want a refusal with both headings:\n%s", result.Code, result.Output())
	}
	if got := ReadFile(t, agents); got != adoptHeadings {
		t.Errorf("the refused adoption changed the file:\n%s", got)
	}
}

// One subrepo that would lose a line stops the adoption of all of them.
func TestAdoptBriefChecksEverySubrepoBeforeWriting(t *testing.T) {
	base := TempDir(t)
	home := isolatedHomeIn(t, base, true)
	project := filepath.Join(base, "project")
	WriteFile(t, filepath.Join(project, "ai-specs", "ai-specs.toml"), "[project]\nname = \"store\"\nsubrepos = [\"api\"]\n\n[agents]\nenabled = [\"claude\"]\n")
	WriteFile(t, filepath.Join(project, "AGENTS.md"), "# store\n")
	WriteFile(t, filepath.Join(project, "api", "AGENTS.md"), adoptBrief)

	result := RunWith(t, project, Options{Home: home}, "sync", "--adopt-brief")
	if result.Code == 0 || !strings.Contains(result.Output(), filepath.Join("api", "AGENTS.md")) || !strings.Contains(result.Output(), adoptRule) {
		t.Fatalf("exit %d, want a refusal that names the subrepo and its line:\n%s", result.Code, result.Output())
	}
	if _, err := os.Stat(filepath.Join(project, "ai-specs", ".ai-specs.lock")); err == nil {
		t.Error("the refused adoption wrote the lock")
	}
	if got := ReadFile(t, filepath.Join(project, "api", "AGENTS.md")); got != adoptBrief {
		t.Errorf("the subrepo file changed:\n%s", got)
	}
}

func TestBriefCheckListsTheLinesOnlyAGENTSHas(t *testing.T) {
	project, home, _ := adoptProject(t)
	before := ReadFile(t, filepath.Join(project, "ai-specs", ".ai-specs.lock"))

	result := RunWith(t, project, Options{Home: home}, "brief", "check")
	if result.Code != 1 || !strings.Contains(result.Output(), "- "+adoptRule) || !strings.Contains(result.Output(), "untracked") {
		t.Errorf("exit %d, want 1 with the line and the state:\n%s", result.Code, result.Output())
	}
	if after := ReadFile(t, filepath.Join(project, "ai-specs", ".ai-specs.lock")); after != before {
		t.Error("brief check wrote to the lock")
	}
}
