package ledger

import "testing"

// TestRecommendFromEvidence pins S7's fact-based recommendation: the choice the
// most available sides name wins, ties go remote, local, code, git in that order,
// and no evidence recommends `continue` instead of inventing a side.
func TestRecommendFromEvidence(t *testing.T) {
	cases := []struct {
		name   string
		side   Evidence
		choice string
		why    string
	}{
		{"no available side recommends continue", Evidence{}, "continue", "no evidence side is available"},
		{"one side names the value", Evidence{Git: "x"}, "git", "1 of 1 available sides name x"},
		{"the value two sides name wins, named by the highest side", Evidence{Local: "a", Remote: "a", Code: "b"}, "remote", "2 of 3 available sides name a"},
		{"the local snapshot outnumbers the remote", Evidence{Local: "a", Remote: "b", Code: "a", Git: "a"}, "local", "3 of 4 available sides name a"},
		{"a tie goes to the remote side", Evidence{Local: "a", Remote: "b"}, "remote", "1 of 2 available sides name b"},
		{"a tie of local and code goes to local", Evidence{Local: "a", Code: "b"}, "local", "1 of 2 available sides name a"},
		{"a tie of code and git goes to code", Evidence{Code: "a", Git: "b"}, "code", "1 of 2 available sides name a"},
		{"a four-way tie goes to the remote value", Evidence{Local: "a", Remote: "b", Code: "c", Git: "d"}, "remote", "1 of 4 available sides name b"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			choice, why := Recommend(tc.side)
			if choice != tc.choice || why != tc.why {
				t.Fatalf("Recommend(%+v) = (%q, %q), want (%q, %q)", tc.side, choice, why, tc.choice, tc.why)
			}
		})
	}
}
