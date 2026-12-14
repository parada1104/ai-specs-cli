package doctor

import (
	"testing"
)

// Unknown [brief] keys surface as one WARN per key; the exit code is unchanged.
func TestCheckBriefKeysWarnsOnUnknownKeys(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, "[project]\nname = 'x'\n\n[brief]\nlanguage = \"es\"\n\n[brief.glossary]\nfoo = \"bar\"\n")
	d := New(root, t.TempDir())
	d.checkBriefKeys()
	want := []Check{
		{WARN, "brief-keys", "[brief].language: unknown key (ignored); valid keys: intro, purpose, render, runtime_flow, context_sources, conflict_policy, workflow_rules, useful_commands, mcp_descriptions, <section>_mode", briefKeysGuidance},
		{WARN, "brief-keys", "[brief].glossary: custom brief sections are not supported (ignored); valid sections: runtime_flow, context_sources, conflict_policy, workflow_rules, useful_commands, mcp_descriptions", briefKeysGuidance},
	}
	if len(d.Checks) != len(want) {
		t.Fatalf("checks = %+v, want %+v", d.Checks, want)
	}
	for i := range want {
		if d.Checks[i] != want[i] {
			t.Errorf("check %d = %+v, want %+v", i, d.Checks[i], want[i])
		}
	}
	if got := d.exitCode(); got != 0 {
		t.Errorf("exitCode = %d, want 0 (WARN never fails doctor)", got)
	}
}

// A valid [brief] adds no check line, so existing doctor output is unchanged.
func TestCheckBriefKeysSilentOnValidBrief(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, "[project]\nname = 'x'\n\n[brief]\nintro = \"hi\"\nworkflow_rules = [\"a\"]\n")
	d := New(root, t.TempDir())
	d.checkBriefKeys()
	if len(d.Checks) != 0 {
		t.Errorf("checks = %+v, want none", d.Checks)
	}
}
