package blackbox

// ledger-unbound S8 (L7): the declared integration branch owes the tracker ledger no
// item, so `doctor` does not warn there. Driven through the compiled binary, which
// doctor runs as the installed CLI.

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func tliDoctorRows(t *testing.T, integrationBranch string) []docGTCheck {
	t.Helper()
	home := IsolatedHome(t, false)
	root := docGTProject(t, home, docGTTrello("true")+
		"[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\nintegration_branch = '"+integrationBranch+"'\n")
	docGTGitInit(t, root)
	for _, args := range [][]string{
		{"checkout", "-q", "-b", "development"},
		{"-c", "user.email=t@example.invalid", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	docGTWitness(t, root, map[string]any{"v": 1, "capability": "tracker", "state": "bound",
		"recipe_id": "trello-mcp-workflow", "candidates": []string{}, "written_at": "2026-12-03T05:30:15Z"})
	dist := filepath.Join(home, "dist", "ai-specs")
	mustMkdir(t, filepath.Dir(dist))
	_ = os.Remove(dist)
	if err := os.Symlink(binary, dist); err != nil {
		t.Fatal(err)
	}

	result := RunWith(t, root, Options{Home: home, Env: map[string]string{"AI_SPECS_GATE_OFFLINE": "1"}}, "doctor")
	if result.Code != 0 {
		t.Fatalf("doctor exit = %d, want 0\n%s", result.Code, result.Output())
	}
	return docGTBodies(docGTChecks(result.Stdout, "tracker-ledger"), false)
}

func TestTrackerLedgerIntegrationBranchDoctorDoesNotAskForAnItem(t *testing.T) {
	rows := tliDoctorRows(t, "development")
	if len(rows) != 1 || rows[0].Sev != "OK" {
		t.Fatalf("doctor on the declared integration branch = %+v, want one OK tracker-ledger row", rows)
	}
}

// Preservation: the same repository on a branch that is not the declared one still
// gets the missing-item WARN.
func TestTrackerLedgerOtherBranchDoctorStillWarnsNeedsItem(t *testing.T) {
	rows := tliDoctorRows(t, "trunk")
	want := []docGTCheck{{"WARN", "no provider item linked; create or bind one to satisfy tracker tracking"}}
	if len(rows) != 1 || rows[0].Sev != want[0].Sev || len(rows[0].Body) < len(want[0].Body) || rows[0].Body[:len(want[0].Body)] != want[0].Body {
		t.Fatalf("doctor on another branch = %+v, want %+v", rows, want)
	}
}
