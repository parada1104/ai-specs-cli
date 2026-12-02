package sync

import "testing"

func TestMCPEnvVarRefName(t *testing.T) {
	cases := []struct {
		in   string
		name string
		ok   bool
	}{
		{"$API_KEY", "API_KEY", true},
		{"${API_KEY}", "API_KEY", true},
		{"$_X1", "_X1", true},
		{"${API_KEY", "", false},
		{"$API_KEY}", "", false},
		{"$API_KEY\n", "", false},
		{"${API_KEY}\n", "", false},
		{"${}", "", false},
		{"$", "", false},
		{"$lower", "", false},
		{"$1BAD", "", false},
		{"$VAR-suffix", "", false},
		{"pre$VAR", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		name, ok := mcpEnvVarRefName(tc.in)
		if name != tc.name || ok != tc.ok {
			t.Errorf("mcpEnvVarRefName(%q) = (%q, %v), want (%q, %v)", tc.in, name, ok, tc.name, tc.ok)
		}
	}
}

// The command-arg rule stays looser than the env-value rule: an initial letter
// or underscore (either case), matched anywhere, braces balanced for ${NAME}.
func TestMCPEnvRefsForOpencode(t *testing.T) {
	cases := map[string]string{
		"$mixedCase":       "{env:mixedCase}",
		"${Mixed_1}":       "{env:Mixed_1}",
		"--root=${ROOT}/x": "--root={env:ROOT}/x",
		"a/$HOME/b":        "a/{env:HOME}/b",
		"$1BAD":            "$1BAD",
		"$":                "$",
		"plain":            "plain",
	}
	for in, want := range cases {
		if got := mcpEnvRefsForOpencode(in); got != want {
			t.Errorf("mcpEnvRefsForOpencode(%q) = %q, want %q", in, got, want)
		}
	}
}
