package runner

import "testing"

func TestSplitPOSIXRepresentativePythonParity(t *testing.T) {
	cases := []struct {
		input string
		want  []string
		ok    bool
	}{
		{"echo x", []string{"echo", "x"}, true},
		{"printf '%s' \"hello world\"", []string{"printf", "%s", "hello world"}, true},
		{"echo hello\\ world", []string{"echo", "hello world"}, true},
		{"echo x # comment", []string{"echo", "x", "#", "comment"}, true},
		{"echo \"unterminated", nil, false},
	}
	for _, tc := range cases {
		got, ok := splitPOSIX(tc.input)
		if ok != tc.ok || !equalStrings(got, tc.want) {
			t.Fatalf("input %q: got %#v,%v want %#v,%v", tc.input, got, ok, tc.want, tc.ok)
		}
	}
}

// The single-input shlex oracle check that lived here was deleted: its input is
// covered by TestSplitPOSIXRepresentativePythonParity above, which carries it.

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
