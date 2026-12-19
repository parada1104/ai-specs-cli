package doctor

import (
	"testing"
)

const vcsFlowBitbucketCatalog = `
[config.provider]
required = false
type = "string"
default = "github"
enum = ["github", "gitlab", "bitbucket"]

[[deps.cli]]
binary = "gh"
purpose = "Create and manage GitHub pull requests"
required = true
when_config = { provider = "github" }

[[deps.cli]]
binary = "glab"
purpose = "Create and manage GitLab merge requests"
required = true
when_config = { provider = "gitlab" }

[[deps.cli]]
binary = "jq"
purpose = "Parse GitLab API JSON responses"
required = true
when_config = { provider = "gitlab" }

[[provides.mcp]]
id = "bitbucket"
type = "http"
url = "https://mcp.atlassian.com/v2/mcp"
timeout = 30000
when_config = { provider = "bitbucket" }
`

// Bitbucket uses Atlassian Remote MCP v2 (HTTP + OAuth 2.1 DCR), so doctor
// must never require a bb binary, and must count the bitbucket MCP preset only
// when provider = "bitbucket".
func TestDoctorVCSFlowBitbucketRequiresNoBBCLI(t *testing.T) {
	f := newDepFixture(t)
	writeCatalogRecipe(t, f.home, "vcs-flow", catalogRecipe("vcs-flow", vcsFlowBitbucketCatalog))
	manifest := "[project]\nname = \"bb-demo\"\n\n[agents]\nenabled = [\"claude\", \"codex\", \"pi\"]\n\n" +
		"[recipes.vcs-flow]\nenabled = true\n[recipes.vcs-flow.config]\nprovider = \"bitbucket\"\n"
	writeManifest(t, f.root, manifest)

	d := New(f.root, f.home)
	d.checkRecipeCLIDeps()
	for _, c := range d.Checks {
		if c.Name == "recipe-dep" {
			t.Errorf("bitbucket provider must have no CLI dep checks, got %+v", c)
		}
	}

	d2 := New(f.root, f.home)
	d2.checkEnabledAgents()
	for _, c := range d2.Checks {
		if c.Name == "mcp" {
			t.Errorf("bitbucket provider must count its HTTP MCP preset, got %+v", c)
		}
	}
	for _, agent := range []string{"claude", "codex", "pi"} {
		found := false
		for _, c := range d2.Checks {
			if c.Name == "mcp-"+agent {
				found = true
			}
		}
		if !found {
			t.Errorf("pure HTTP DCR bitbucket MCP must be required for %s (checks=%+v)", agent, d2.Checks)
		}
	}
}

func TestDoctorVCSFlowMcpCountFollowsProvider(t *testing.T) {
	cases := map[string]struct {
		manifest string
		want     int
	}{
		"github default": {"[recipes.vcs-flow]\nenabled = true\n", 0},
		"gitlab":         {"[recipes.vcs-flow]\nenabled = true\n[recipes.vcs-flow.config]\nprovider = \"gitlab\"\n", 0},
		"bitbucket":      {"[recipes.vcs-flow]\nenabled = true\n[recipes.vcs-flow.config]\nprovider = \"bitbucket\"\n", 1},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root, home := t.TempDir(), t.TempDir()
			writeManifest(t, root, tc.manifest)
			writeCatalogRecipe(t, home, "vcs-flow", catalogRecipe("vcs-flow", vcsFlowBitbucketCatalog))
			d := New(root, home)
			if got := d.recipeMcpCount(parseTOML(t, tc.manifest)); got != tc.want {
				t.Fatalf("recipeMcpCount = %d, want %d", got, tc.want)
			}
		})
	}
}
