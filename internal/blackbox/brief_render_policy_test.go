// Ported from tests/test_brief_render_policy.py: the doctor-visible half of
// the brief render policy (brief-fragments-unused detection).
package blackbox

import (
	"path/filepath"
	"strings"
	"testing"
)

// briefRenderPolicyProject writes a project with the given manifest and returns its root.
func briefRenderPolicyProject(t *testing.T, toml string) string {
	t.Helper()
	project := filepath.Join(TempDir(t), "project")
	WriteFile(t, filepath.Join(project, "ai-specs", "skills", ".keep"), "")
	WriteFile(t, filepath.Join(project, "ai-specs", "commands", ".keep"), "")
	WriteFile(t, filepath.Join(project, "ai-specs", "ai-specs.toml"), toml)
	// A pre-existing AGENTS.md keeps the unrelated agents-md check quiet.
	WriteFile(t, filepath.Join(project, "AGENTS.md"), "# manual brief\n")
	return project
}

// An enabled recipe declaring brief fragments under render=false is dead;
// doctor surfaces it as the brief-fragments-unused WARN.
func TestDoctorWarnsOnDeadRecipeFragments(t *testing.T) {
	project := briefRenderPolicyProject(t,
		"[project]\nname = 'dead-fragments'\n\n"+
			"[brief]\nrender = false\n\n"+
			"[recipes.session-context]\nenabled = true\nversion = '2.0.0'\n")
	home := isolatedHomeIn(t, filepath.Dir(project), true)

	result := RunWith(t, project, Options{Home: home}, "doctor")
	if !strings.Contains(result.Output(), "brief-fragments-unused") {
		t.Errorf("doctor must WARN on enabled recipes whose brief fragments can never render:\n%s", result.Output())
	}
}

// An enabled recipe WITHOUT brief fragments is not dead. A fresh custom recipe
// keeps catalog recipe fragments out of the assertion.
func TestDoctorIgnoresRecipeWithoutBriefFragments(t *testing.T) {
	project := briefRenderPolicyProject(t,
		"[project]\nname = 'live-fragments'\n\n"+
			"[brief]\nrender = false\n\n"+
			"[recipes.policy-plain-recipe]\nenabled = true\n")
	home := isolatedHomeIn(t, filepath.Dir(project), true)
	PopulateCatalog(t, home, "policy-plain-recipe", "")

	result := RunWith(t, project, Options{Home: home}, "doctor")
	combined := result.Output()
	if !strings.Contains(combined, "brief-provenance") {
		t.Errorf("doctor must run:\n%s", combined)
	}
	if strings.Contains(combined, "brief-fragments-unused") {
		t.Errorf("a recipe without brief fragments must not be reported dead:\n%s", combined)
	}
}
