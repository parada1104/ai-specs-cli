package doctor

// ROB-14 (T1b, C1): the doctor reads the manifest recipe config, so a
// [[provides.mcp]] preset gated by when_config is counted, and its env is
// required, only for the bound tracker provider.

import "testing"

const trackerFlowProviderCatalog = "\n[config.provider]\nrequired = false\ntype = \"string\"\ndefault = \"trello\"\n" +
	"enum = [\"trello\", \"linear\", \"jinna\"]\n" +
	"\n[[provides.mcp]]\nid = \"trello\"\ncommand = \"npx\"\nenv = { TRELLO_API_KEY = \"$TRELLO_API_KEY\" }\n" +
	"when_config = { provider = \"trello\" }\n" +
	"\n[[provides.mcp]]\nid = \"linear\"\ncommand = \"npx\"\nwhen_config = { provider = \"linear\" }\n"

// TestCollectEnvVarsFollowsTheBoundTrackerProvider: a linear project is not asked
// for the TRELLO_* key; the default (trello) still is.
func TestCollectEnvVarsFollowsTheBoundTrackerProvider(t *testing.T) {
	cases := map[string]struct {
		manifest   string
		wantTrello bool
	}{
		"linear":         {"[recipes.tracker-flow]\nenabled = true\n[recipes.tracker-flow.config]\nprovider = \"linear\"\nteam_key = \"ROB\"\n", false},
		"trello default": {"[recipes.tracker-flow]\nenabled = true\n", true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root, home := t.TempDir(), t.TempDir()
			writeManifest(t, root, tc.manifest)
			writeCatalogRecipe(t, home, "tracker-flow", catalogRecipe("tracker-flow", trackerFlowProviderCatalog))
			_, hasTrello := collectEnvVars(root, home)["TRELLO_API_KEY"]
			if hasTrello != tc.wantTrello {
				t.Fatalf("TRELLO_API_KEY collected = %v, want %v", hasTrello, tc.wantTrello)
			}
		})
	}
}

// TestRecipeMcpCountFollowsTheBoundTrackerProvider: the expected server count
// counts only the preset the bound provider renders (jinna ships none).
func TestRecipeMcpCountFollowsTheBoundTrackerProvider(t *testing.T) {
	cases := map[string]struct {
		manifest string
		want     int
	}{
		"trello default": {"[recipes.tracker-flow]\nenabled = true\n", 1},
		"linear":         {"[recipes.tracker-flow]\nenabled = true\n[recipes.tracker-flow.config]\nprovider = \"linear\"\nteam_key = \"ROB\"\n", 1},
		"jinna":          {"[recipes.tracker-flow]\nenabled = true\n[recipes.tracker-flow.config]\nprovider = \"jinna\"\n", 0},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root, home := t.TempDir(), t.TempDir()
			writeManifest(t, root, tc.manifest)
			writeCatalogRecipe(t, home, "tracker-flow", catalogRecipe("tracker-flow", trackerFlowProviderCatalog))
			d := New(root, home)
			if got := d.recipeMcpCount(parseTOML(t, tc.manifest)); got != tc.want {
				t.Fatalf("recipeMcpCount = %d, want %d", got, tc.want)
			}
		})
	}
}
