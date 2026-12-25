// Blackbox pins for the tdd-flow retirement: sync moves an old
// [recipes.tdd-flow.config].test_command to [project].test_command (C2), then drops
// the recipe. `sync` is the public entry; every assertion reads the observable
// outcome: exit code, the notice or ERROR line, the manifest bytes and the files.
package blackbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const tdmRetiredNotice = "  ✓ recipe 'tdd-flow' is retired (use [project].test_command and ai-specs verify); removed it from ai-specs/ai-specs.toml"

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
	if !tdmHasLine(r.Stdout, tdmRetiredNotice) {
		t.Errorf("stdout missing %q:\n%s", tdmRetiredNotice, r.Stdout)
	}
	want := tdmHead("test_command = \"./tests/run.sh\"\n")
	if got := tdmBytes(t, e); got != want {
		t.Errorf("ai-specs.toml after migration:\n%s\nwant:\n%s", got, want)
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
	want := tdmHead("test_command = \"./tests/run.sh\"\n")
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
	if strings.Contains(r.Output(), "is retired") {
		t.Errorf("a refused migration must not retire the recipe:\n%s", r.Output())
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
	if got, want := tdmBytes(t, e), tdmHead(""); got != want {
		t.Errorf("ai-specs.toml after the retirement:\n%s\nwant:\n%s", got, want)
	}
}

// The retirement keeps the user's comments, also the header comment of the next
// section, and drops the binding that would make the next step refuse the manifest.
func TestTDDFlowRetirementKeepsCommentsAndDropsItsBinding(t *testing.T) {
	e, r := tdmSync(t, tdmHead("test_command = \"true\" # root suite\n")+
		"# our testing policy\n[recipes.tdd-flow]\nenabled = true\n# agreed with QA\n\n"+
		"# --- isolation ---\n[recipes.worktree-flow]\nenabled = true\n\n"+
		"[[bindings]]\ncapability = 'test-runner'\nrecipe = 'tdd-flow'\n\n"+
		"[[bindings]]\ncapability = 'worktree-isolation'\nrecipe = 'worktree-flow'\n")
	if r.Code != 0 {
		t.Fatalf("sync exit %d, want 0:\n%s", r.Code, r.Output())
	}
	want := tdmHead("test_command = \"true\" # root suite\n") +
		"# our testing policy\n# agreed with QA\n\n" +
		"# --- isolation ---\n[recipes.worktree-flow]\nenabled = true\n\n" +
		"[[bindings]]\ncapability = 'worktree-isolation'\nrecipe = 'worktree-flow'\n"
	if got := tdmBytes(t, e); got != want {
		t.Errorf("ai-specs.toml after the retirement:\n%s\nwant:\n%s", got, want)
	}
	again := e.sync()
	if again.Code != 0 || strings.Contains(again.Output(), "tdd-flow") {
		t.Errorf("second sync must pass without naming tdd-flow (exit %d):\n%s", again.Code, again.Output())
	}
}

// A retired recipe is no longer a catalog entry: add refuses it and list omits it.
func TestTDDFlowIsGoneFromTheCatalog(t *testing.T) {
	f := newRecipeFixture(t)
	manifestPath := filepath.Join(f.project, "ai-specs", "ai-specs.toml")
	before := ReadFile(t, manifestPath)
	add := RunWith(t, f.project, Options{Home: f.home}, "recipe", "add", "tdd-flow")
	if add.Code != 1 || !strings.HasPrefix(add.Stderr, "Recipe 'tdd-flow' not found in catalog/recipes/: ") {
		t.Errorf("recipe add tdd-flow = exit %d, stderr %q; want the catalog lookup error", add.Code, add.Stderr)
	}
	if got := ReadFile(t, manifestPath); got != before {
		t.Errorf("recipe add tdd-flow changed the manifest:\n%s", got)
	}
	list := RunWith(t, f.project, Options{Home: f.home}, "recipe", "list")
	if list.Code != 0 || strings.Contains(list.Stdout, "tdd-flow") {
		t.Errorf("recipe list = exit %d, must not offer tdd-flow:\n%s", list.Code, list.Stdout)
	}
}
