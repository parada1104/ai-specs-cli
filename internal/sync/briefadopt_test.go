package sync

import (
	"slices"
	"testing"
)

func TestBriefUnplacedLines(t *testing.T) {
	generated := "# store Runtime Brief\n\n> Read the ADRs before you change a payment,\n> and ask when one is missing.\n\n## Project\n\n- **Purpose**: Store API.\n- Prices are in cents.\n- Never deploy on Fridays without asking.\n"
	tests := []struct {
		name string
		disk string
		want []string
	}{
		{"the generated file itself", generated, nil},
		{"other bullets, numbers and headings", "# store\n\n## Rules\n\n---\n\n1. Prices are in cents.\n* Store API.\n", nil},
		{"a rewrapped paragraph", "Read the ADRs before you change a payment, and ask when\none is missing.\n", []string{"one is missing."}},
		{"a rule that is not there", "- Prices are in cents.\n- Validate with zod.\n", []string{"- Validate with zod."}},
		{"part of a word or of a short line is not a match", "Price\nin cents\n", []string{"Price", "in cents"}},
		{"a rule that says the opposite", "- deploy on Fridays without asking first\n", []string{"- deploy on Fridays without asking first"}},
		{"comments of a code block", "```bash\n# never against production\npnpm db:reset\n---\n```\n# Heading\n", []string{"# never against production", "pnpm db:reset", "---"}},
		{"a fence inside another one", "~~~~md\n~~~\n# one\n~~~\n# two\n~~~~\n# Heading\n", []string{"~~~", "# one", "~~~", "# two"}},
		{"a code block in a list", "- ```sh\n  # with the VPN on\n  ```\n", []string{"# with the VPN on"}},
		{"indented code", "    # with the VPN on\n\t# and staging\n", []string{"# with the VPN on", "# and staging"}},
		{"three backticks inside a line are not a block", "```make seed``` never against production\n# Heading\n", []string{"```make seed``` never against production"}},
		{"a comment of several lines", "<!--\n# keep the VPN on\n-->\n# Heading\n", []string{"<!--", "# keep the VPN on", "-->"}},
		{"a code block right after a byte order mark", "\ufeff```sh\n# with the VPN on\n```\n", []string{"# with the VPN on"}},
		{"a comment is content", "<!-- keep the VPN on -->\n", []string{"<!-- keep the VPN on -->"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := briefUnplacedLines([]byte(tc.disk), []byte(generated)); !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
