package cli

// Real-flow scenarios for sibling change name reporting (artifact-scope-subrepo S8):
// `changes status` runs in one subrepo of a superproject and reports, without
// blocking, the same change name held by another subrepo.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// scopeSiblingsFlow is scopeSuperFlow with a second declared subrepo, apps/web, a
// checkout on feat/thing. It returns the two subrepo roots.
func scopeSiblingsFlow(t *testing.T) (api, web string) {
	t.Helper()
	super, api := scopeSuperFlow(t, "subrepo")
	flowWrite(t, super, "ai-specs/ai-specs.toml",
		"[project]\nname = \"workspace\"\nsubrepos = [\"apps/api\", \"apps/web\"]\nartifact_scope = \"subrepo\"\n\n"+
			"[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\nmode = \"odd\"\n")
	web = filepath.Join(super, "apps", "web")
	if err := os.MkdirAll(web, 0o755); err != nil {
		t.Fatal(err)
	}
	flowGit(t, web, "init", "-b", "main")
	flowGit(t, web, "config", "user.email", "flow@example.invalid")
	flowGit(t, web, "config", "user.name", "flow")
	flowWrite(t, web, "src/app.go", "package src\n")
	flowGit(t, web, "add", "-A")
	flowGit(t, web, "commit", "-m", "base")
	flowGit(t, web, "checkout", "-b", "feat/thing")
	return api, web
}

func TestArtifactScopeStatusFlow(t *testing.T) {
	bin, _ := smokeSetup(t)
	status := func(t *testing.T, repo string, args ...string) (string, string, int) {
		t.Helper()
		return flowRun(t, bin, repo, "", append([]string{"changes", "status", "--root", repo}, args...)...)
	}

	t.Run("the same change name in two subrepos is reported", func(t *testing.T) {
		api, web := scopeSiblingsFlow(t)
		flowWrite(t, api, "odd/tasks/thing.md", "# thing\n")
		baseOut, baseErr, baseCode := status(t, api)
		if strings.Contains(baseErr, "apps/web") {
			t.Fatalf("baseline stderr %q names a sibling before one exists", baseErr)
		}

		flowWrite(t, web, "odd/tasks/thing.md", "# thing\n")
		stdout, stderr, code := status(t, api)
		if !strings.Contains(stderr, "changes status: note: ") ||
			!strings.Contains(stderr, "thing") || !strings.Contains(stderr, "apps/web") {
			t.Fatalf("stderr = %q, want a note naming thing in apps/web", stderr)
		}
		if strings.Contains(stderr, "apps/api") {
			t.Errorf("stderr %q names the repository the command runs in", stderr)
		}
		if code != baseCode || stdout != baseOut {
			t.Fatalf("status = (%d, %q), want the unchanged (%d, %q)", code, stdout, baseCode, baseOut)
		}

		jsonOut, _, jsonCode := status(t, api, "--json")
		if jsonCode != baseCode {
			t.Fatalf("json exit = %d, want %d", jsonCode, baseCode)
		}
		var report struct {
			Siblings []struct {
				Repo  string   `json:"repo"`
				Holds []string `json:"holds"`
			} `json:"siblings"`
		}
		if err := json.Unmarshal([]byte(jsonOut), &report); err != nil {
			t.Fatalf("json %q: %v", jsonOut, err)
		}
		if len(report.Siblings) != 1 || report.Siblings[0].Repo != "apps/web" ||
			len(report.Siblings[0].Holds) != 1 || report.Siblings[0].Holds[0] != "odd/tasks/thing.md" {
			t.Fatalf("siblings = %+v, want apps/web holding odd/tasks/thing.md", report.Siblings)
		}
		if _, err := os.Stat(filepath.Join(web, "odd", "changes")); !os.IsNotExist(err) {
			t.Errorf("the report created an artifact in the sibling: %v", err)
		}
	})

	t.Run("no sibling note without a sibling artifact", func(t *testing.T) {
		api, _ := scopeSiblingsFlow(t)
		flowWrite(t, api, "odd/tasks/thing.md", "# thing\n")
		_, stderr, _ := status(t, api)
		if strings.Contains(stderr, "apps/web") || strings.Contains(stderr, "sibling") {
			t.Fatalf("stderr = %q, want no sibling note", stderr)
		}
		jsonOut, _, _ := status(t, api, "--json")
		if strings.Contains(jsonOut, "siblings") {
			t.Fatalf("json %q carries siblings with no sibling artifact", jsonOut)
		}
	})
}
