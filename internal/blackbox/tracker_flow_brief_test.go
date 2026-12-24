// Blackbox pins for the tracker-flow brief (ROB-14 T2b, L8). Each test drives a real
// `sync` in a temp project and reads the rendered AGENTS.md: the mcp_descriptions a
// tracker provider contributes must follow the preset that names them, and the
// provider-neutral workflow rule must name the tracker item, never the provider.
package blackbox

import (
	"path/filepath"
	"strings"
	"testing"
)

// trkProviderManifest is a tracker-flow project bound to provider. The per-provider
// key each provider requires (board_id for trello, team_key for linear) is supplied
// so sync's required_when check accepts the manifest.
func trkProviderManifest(provider string) string {
	extra := ""
	switch provider {
	case "trello":
		extra = "board_id = '7WKHD7dO'\n"
	case "linear":
		extra = "team_key = 'ROB'\n"
	case "jira":
		extra = "project_key = 'PROJ'\n"
	}
	return trkManifestHead + "[recipes.tracker-flow]\nenabled = true\n" +
		"[recipes.tracker-flow.config]\nprovider = '" + provider + "'\n" + extra
}

// TestTrackerFlowBriefMcpDescriptionFollowsProvider: a tracker-flow mcp_description is
// listed only when the [[provides.mcp]] preset with the same id is in force for the
// bound provider.
func TestTrackerFlowBriefMcpDescriptionFollowsProvider(t *testing.T) {
	cases := []struct {
		provider   string
		wantTrello bool
		wantLinear bool
		wantJinna  bool
		wantJira   bool
	}{
		{"trello", true, false, false, false},
		{"linear", false, true, false, false},
		{"jinna", false, false, true, false},
		{"jira", false, false, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			e := trkEnv(t, trkProviderManifest(tc.provider))
			e.mustSync()
			agents := ReadFile(t, filepath.Join(e.root, "AGENTS.md"))
			if got := strings.Contains(agents, "**trello** *(global)*"); got != tc.wantTrello {
				t.Errorf("AGENTS.md lists **trello** = %v, want %v:\n%s", got, tc.wantTrello, agents)
			}
			if got := strings.Contains(agents, "**linear** *(global)*"); got != tc.wantLinear {
				t.Errorf("AGENTS.md lists **linear** = %v, want %v:\n%s", got, tc.wantLinear, agents)
			}
			if got := strings.Contains(agents, "**jinna** *(global)*"); got != tc.wantJinna {
				t.Errorf("AGENTS.md lists **jinna** = %v, want %v:\n%s", got, tc.wantJinna, agents)
			}
			if got := strings.Contains(agents, "**jira** *(global)*"); got != tc.wantJira {
				t.Errorf("AGENTS.md lists **jira** = %v, want %v:\n%s", got, tc.wantJira, agents)
			}
		})
	}
}

// TestTrackerFlowBriefWorkflowRuleNamesTheTrackerItem: the SDD phase-transition rule
// reads "move the tracker item" for every provider. The {config.provider} noun must not
// render the provider name (or the raw placeholder) into a sentence about an item.
func TestTrackerFlowBriefWorkflowRuleNamesTheTrackerItem(t *testing.T) {
	const want = "When the work changes phase, move the tracker item and update its phase label"
	for _, provider := range []string{"trello", "linear", "jinna", "jira"} {
		t.Run(provider, func(t *testing.T) {
			e := trkEnv(t, trkProviderManifest(provider))
			e.mustSync()
			agents := ReadFile(t, filepath.Join(e.root, "AGENTS.md"))
			if !strings.Contains(agents, want) {
				t.Errorf("AGENTS.md missing %q:\n%s", want, agents)
			}
			for _, bad := range []string{"move the " + provider + " item", "{config.provider}"} {
				if strings.Contains(agents, bad) {
					t.Errorf("AGENTS.md contains %q:\n%s", bad, agents)
				}
			}
		})
	}
}
