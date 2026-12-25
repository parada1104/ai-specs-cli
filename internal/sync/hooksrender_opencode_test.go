package sync

import "testing"

// OpenCode's patch tools write files, so they belong to every matcher that names
// a file-write tool and to no other.
func TestOpencodeMatcherCoversThePatchTools(t *testing.T) {
	cases := []struct {
		matcher any
		want    string
	}{
		{"Edit|Write|MultiEdit|NotebookEdit", `"Edit|Write|MultiEdit|NotebookEdit|apply_patch|patch"`},
		{"write", `"write|apply_patch|patch"`},
		{"Bash|Shell|Execute|Terminal", `"Bash|Shell|Execute|Terminal"`},
		{"", `""`},
		{nil, `""`},
	}
	for _, tc := range cases {
		h := newMCPObj()
		if tc.matcher != nil {
			h.set("matcher", tc.matcher)
		}
		if got := hooksOpencodeMatcherLiteral(h); got != tc.want {
			t.Errorf("matcher %v = %s, want %s", tc.matcher, got, tc.want)
		}
	}
}
