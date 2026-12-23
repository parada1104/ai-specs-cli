package blackbox

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// docs/acceptance.md says which scenarios are automatic and which code each zone
// covers. Both rot in silence: an id that only one side knows, or a path that moved.
func TestAcceptanceListMatchesTheScripts(t *testing.T) {
	doc := ReadFile(t, filepath.Join(repoRoot, "docs", "acceptance.md"))

	listed := map[string]string{} // id -> how it runs
	for _, m := range regexp.MustCompile("(?m)^\\| ([A-Z]{2}-\\d+) \\|.*\\| (manual|`(?:new-user|gateway|scenario)`[^|]*) \\|$").FindAllStringSubmatch(doc, -1) {
		listed[m[1]] = m[2]
	}
	scripted := map[string]string{}
	for script, how := range map[string]string{"new-user.sh": "`new-user`", "gateway.sh": "`gateway`"} {
		text := ReadFile(t, filepath.Join(repoRoot, "tests", "acceptance", script))
		for _, m := range regexp.MustCompile(`(?m)^scenario ([A-Z]{2}-\d+) `).FindAllStringSubmatch(text, -1) {
			scripted[m[1]] = how
		}
	}
	if len(scripted) == 0 {
		t.Fatal("no scenario found in tests/acceptance")
	}
	for id, how := range scripted {
		if listed[id] != how {
			t.Errorf("%s runs as %s but docs/acceptance.md says %q", id, how, listed[id])
		}
	}
	for id, how := range listed {
		if name, ok := strings.CutPrefix(how, "`scenario` "); ok {
			if _, err := os.Stat(filepath.Join(repoRoot, "tests", "scenarios", strings.Trim(name, "`")+".sh")); err != nil {
				t.Errorf("%s: %v", id, err)
			}
		} else if how != "manual" && scripted[id] == "" {
			t.Errorf("docs/acceptance.md lists %s as %s and no script runs it", id, how)
		}
	}

	_, zones, _ := strings.Cut(doc, "## Where to look")
	zones, _, _ = strings.Cut(zones, "\n## ")
	for _, m := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(zones, -1) {
		if _, err := os.Stat(filepath.Join(repoRoot, m[1])); err != nil {
			t.Errorf("Where to look: %v", err)
		}
	}
	recipes, err := os.ReadDir(filepath.Join(repoRoot, "catalog", "recipes"))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recipes {
		if r.IsDir() && !strings.Contains(zones, "`catalog/recipes/"+r.Name()+"`") {
			t.Errorf("Where to look has no row for the recipe %s", r.Name())
		}
	}
}

// A pull request from a fork runs these workflows: no secrets, nothing to write with.
func TestPullRequestWorkflowsAreReadOnly(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot, ".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var checked []string
	for _, path := range files {
		text := ReadFile(t, path)
		if !strings.Contains(text, "pull_request") {
			continue
		}
		checked = append(checked, filepath.Base(path))
		if !strings.Contains(text, "\npermissions:\n  contents: read\n") {
			t.Errorf("%s: the token must be read-only", path)
		}
		for _, bad := range []string{"pull_request_target", "secrets.", ": write", "macos"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s contains %q", path, bad)
			}
		}
	}
	if !slices.Contains(checked, "pull-request.yml") {
		t.Errorf("pull-request.yml does not run on pull requests: %v", checked)
	}
}
