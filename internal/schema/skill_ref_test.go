package schema

import (
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

func TestSkillRefMustBeAFullCommit(t *testing.T) {
	sha := strings.Repeat("a1", 20)
	for _, tc := range []struct {
		skill string
		ok    bool
	}{
		{`{ id = "x", source = "dep", url = "https://example.com/r.git" }`, true},
		{`{ id = "x", source = "dep", url = "https://example.com/r.git", ref = "` + sha + `" }`, true},
		{`{ id = "x", source = "dep", url = "https://example.com/r.git", ref = "main" }`, false},
		{`{ id = "x", source = "dep", url = "https://example.com/r.git", ref = "a1a1a1a" }`, false},
		{`{ id = "x", source = "bundled", ref = "` + sha + `" }`, false},
	} {
		tbl, err := toml.Parse([]byte("skills = [" + tc.skill + "]\n"))
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := tbl.Get("skills")
		skills, err := parseSkills(raw, "[provides].skills")
		if (err == nil) != tc.ok {
			t.Errorf("%s: err = %v, want ok=%v", tc.skill, err, tc.ok)
		}
		if err == nil && strings.Contains(tc.skill, sha) && skills[0].Ref != sha {
			t.Errorf("Ref = %q", skills[0].Ref)
		}
	}
}

func TestConfigFieldPrompt(t *testing.T) {
	for body, want := range map[string]string{
		"":                 "",
		"prompt = true":    "",
		"prompt = false":   "skipped",
		"prompt = 'never'": "error",
	} {
		tbl, err := toml.Parse([]byte("[f]\nrequired = false\ntype = 'string'\n" + body + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		fields, err := parseConfig(tbl, "[config]")
		got := ""
		switch {
		case err != nil:
			got = "error"
		case fields.Fields["f"].NoPrompt:
			got = "skipped"
		}
		if got != want {
			t.Errorf("%q: %q (%v), want %q", body, got, err, want)
		}
	}
}
