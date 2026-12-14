// Blackbox pins for the C2 migration of [recipes.tdd-flow.config].test_command to
// [project].test_command. `sync` is the public entry; every assertion reads the
// observable outcome: exit code, the notice or ERROR line and the manifest bytes.
package blackbox

import (
	"os"
	"strings"
	"testing"
)

// tdmHead is the project table without test_command; [agents] follows it.
func tdmHead(projectExtra string) string {
	return "[project]\nname = 'fixture'\n" + projectExtra + "\n[agents]\nenabled = ['claude']\n\n"
}

func tdmSync(t *testing.T, manifest string) (*rcpProsePortEnv, Result) {
	t.Helper()
	e := rcpProsePortNew(t)
	WriteFile(t, e.manifestPath(), manifest)
	return e, e.sync()
}

func tdmBytes(t *testing.T, e *rcpProsePortEnv) string {
	t.Helper()
	data, err := os.ReadFile(e.manifestPath())
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	return string(data)
}

func tdmHasLine(out, want string) bool {
	for _, line := range strings.Split(out, "\n") {
		if line == want {
			return true
		}
	}
	return false
}

func TestTDDFlowMigrationMovesTestCommandToProject(t *testing.T) {
	e, r := tdmSync(t, tdmHead("")+"[recipes.tdd-flow]\nenabled = true\n\n[recipes.tdd-flow.config]\ntest_command = './tests/run.sh'\n")
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	const notice = "  ✓ migrated [recipes.tdd-flow.config].test_command to [project].test_command"
	if !tdmHasLine(r.Stdout, notice) {
		t.Errorf("stdout missing %q:\n%s", notice, r.Stdout)
	}
	want := "[project]\nname = 'fixture'\ntest_command = \"./tests/run.sh\"\n\n[agents]\nenabled = ['claude']\n\n" +
		"[recipes.tdd-flow]\nenabled = true\n\n"
	if got := tdmBytes(t, e); got != want {
		t.Errorf("ai-specs.toml after migration:\n%s\nwant:\n%s", got, want)
	}
	if strings.Contains(tdmBytes(t, e), "[recipes.tdd-flow.config]") {
		t.Errorf("manifest still declares [recipes.tdd-flow.config]")
	}
}

func TestTDDFlowMigrationDropsAnEqualRecipeValue(t *testing.T) {
	e, r := tdmSync(t, tdmHead("test_command = \"./tests/run.sh\"\n")+
		"[recipes.tdd-flow]\nenabled = true\n\n[recipes.tdd-flow.config]\ntest_command = './tests/run.sh'\n")
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	if strings.Contains(r.Stdout, "ERROR") || strings.Contains(r.Stderr, "ERROR") {
		t.Errorf("equal values must not report an error:\n%s", r.Output())
	}
	want := tdmHead("test_command = \"./tests/run.sh\"\n") + "[recipes.tdd-flow]\nenabled = true\n\n"
	if got := tdmBytes(t, e); got != want {
		t.Errorf("ai-specs.toml after drop:\n%s\nwant:\n%s", got, want)
	}
}

func TestTDDFlowMigrationRefusesADifferentProjectValue(t *testing.T) {
	manifest := tdmHead("test_command = \"make test\"\n") +
		"[recipes.tdd-flow]\nenabled = true\n\n[recipes.tdd-flow.config]\ntest_command = './tests/run.sh'\n"
	e, r := tdmSync(t, manifest)
	if r.Code != 1 {
		t.Fatalf("sync exit %d, want 1:\n%s", r.Code, r.Output())
	}
	const want = "ERROR: cannot migrate [recipes.tdd-flow.config].test_command: [project].test_command already set to a different value"
	if !tdmHasLine(r.Stderr, want) {
		t.Errorf("stderr missing %q:\n%s", want, r.Stderr)
	}
	if got := tdmBytes(t, e); got != manifest {
		t.Errorf("refused migration changed the manifest:\n%s", got)
	}
}

func TestTDDFlowMigrationIsANoOpWhenAbsent(t *testing.T) {
	manifest := tdmHead("") + "[recipes.tdd-flow]\nenabled = true\n"
	e, r := tdmSync(t, manifest)
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	if strings.Contains(r.Stdout, "migrated [recipes.tdd-flow.config]") {
		t.Errorf("no recipe test_command, yet a migration notice was printed:\n%s", r.Stdout)
	}
	if got := tdmBytes(t, e); got != manifest {
		t.Errorf("no-op changed the manifest:\n%s", got)
	}
}
