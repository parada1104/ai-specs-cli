package sync

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	wantValidKeys     = "valid keys: intro, purpose, render, runtime_flow, context_sources, conflict_policy, workflow_rules, useful_commands, mcp_descriptions, <section>_mode"
	wantValidSections = "valid sections: runtime_flow, context_sources, conflict_policy, workflow_rules, useful_commands, mcp_descriptions"
)

func briefTable(t *testing.T, src string) *toml.Table {
	t.Helper()
	root, err := toml.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	brief, _ := root.Table("brief")
	return brief
}

func TestValidateBriefKeys(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{"absent", "[project]\nname = 'x'\n", nil},
		{"empty", "[brief]\n", nil},
		{"every-contract-key", `[brief]
intro = "hi"
purpose = "p"
render = true
runtime_flow = ["a"]
runtime_flow_mode = "replace"
context_sources = ["a"]
context_sources_mode = "append"
conflict_policy = ["a"]
conflict_policy_mode = "append"
workflow_rules = ["a"]
workflow_rules_mode = "append"
useful_commands = ["a"]
useful_commands_mode = "replace"
[brief.mcp_descriptions]
trello = "d"
`, nil},
		{"unknown-scalar-key", "[brief]\nlanguage = \"es\"\n",
			[]string{"[brief].language: unknown key (ignored); " + wantValidKeys}},
		{"typo-list-key-is-a-would-be-section", "[brief]\nworkflow_rule = [\"a\"]\n",
			[]string{"[brief].workflow_rule: custom brief sections are not supported (ignored); " + wantValidSections}},
		{"custom-section-table", "[brief.glossary]\nfoo = \"bar\"\n",
			[]string{"[brief].glossary: custom brief sections are not supported (ignored); " + wantValidSections}},
		{"mode-for-unknown-section", "[brief]\nglossary_mode = \"append\"\n",
			[]string{"[brief].glossary_mode: unknown key (ignored); " + wantValidKeys}},
		{"list-section-wrong-type", "[brief]\nruntime_flow = \"one line\"\n",
			[]string{"[brief].runtime_flow must be a list; got str (ignored)"}},
		{"mcp-descriptions-wrong-type", "[brief]\nmcp_descriptions = [\"x\"]\n",
			[]string{"[brief].mcp_descriptions must be a table; got list (ignored)"}},
		{"intro-wrong-type", "[brief]\nintro = [\"a\"]\n",
			[]string{"[brief].intro must be a string; got list"}},
		// render and <section>_mode values keep their own dedicated diagnostics.
		{"render-and-mode-values-not-repeated", "[brief]\nrender = \"no\"\nruntime_flow_mode = \"merge\"\n", nil},
		{"several-in-document-order", "[brief]\nzeta = 1\nalpha = 2\n", []string{
			"[brief].zeta: unknown key (ignored); " + wantValidKeys,
			"[brief].alpha: unknown key (ignored); " + wantValidKeys,
		}},
	}
	for _, tc := range cases {
		got := ValidateBriefKeys(briefTable(t, tc.src))
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s:\n got  %q\n want %q", tc.name, got, tc.want)
		}
	}
}

// The contract and the recipe-side section lists describe the same sections.
func TestBriefContractListsMatchRecipeSections(t *testing.T) {
	var sections []string
	for _, k := range BriefContract {
		if k.Kind == BriefList || k.Kind == BriefTable {
			sections = append(sections, k.Name)
		}
	}
	if want := "runtime_flow context_sources conflict_policy workflow_rules useful_commands mcp_descriptions"; strings.Join(sections, " ") != want {
		t.Errorf("contract sections = %v, want %s", sections, want)
	}
}

// An unknown [brief] key warns on sync stderr but never fails the step, and the
// brief still renders (S4: existing projects keep syncing).
func TestRenderAgentsStepWarnsOnUnknownBriefKeys(t *testing.T) {
	dir := t.TempDir()
	tomlPath := filepath.Join(dir, "ai-specs", "ai-specs.toml")
	outPath := filepath.Join(dir, "AGENTS.md")
	if err := os.MkdirAll(filepath.Dir(tomlPath), 0o755); err != nil {
		t.Fatal(err)
	}
	src := "[project]\nname = 'warn'\n\n[brief]\nworkflow_rule = [\"typo\"]\nworkflow_rules = [\"Keep it.\"]\n"
	if err := os.WriteFile(tomlPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errW bytes.Buffer
	if rc := renderAgentsStep(tomlPath, outPath, "", false, &out, &errW); rc != 0 {
		t.Fatalf("rc = %d, want 0; stderr=%s", rc, errW.String())
	}
	want := "  ! " + tomlPath + ": [brief].workflow_rule: custom brief sections are not supported (ignored); " + wantValidSections + "\n"
	if errW.String() != want {
		t.Errorf("stderr = %q, want %q", errW.String(), want)
	}
	data, err := os.ReadFile(outPath)
	if err != nil || !strings.Contains(string(data), "Keep it.") || strings.Contains(string(data), "typo") {
		t.Errorf("AGENTS.md must render the known section only (err=%v)", err)
	}
}

// A clean manifest stays silent: no new stderr for existing valid projects.
func TestRenderAgentsStepSilentOnValidBrief(t *testing.T) {
	dir := t.TempDir()
	tomlPath := filepath.Join(dir, "ai-specs", "ai-specs.toml")
	if err := os.MkdirAll(filepath.Dir(tomlPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tomlPath, []byte("[project]\nname = 'ok'\n\n[brief]\nworkflow_rules = [\"Keep it.\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errW bytes.Buffer
	if rc := renderAgentsStep(tomlPath, filepath.Join(dir, "AGENTS.md"), "", false, &out, &errW); rc != 0 || errW.Len() != 0 {
		t.Errorf("rc = %d, stderr = %q; want 0 and empty", rc, errW.String())
	}
}
