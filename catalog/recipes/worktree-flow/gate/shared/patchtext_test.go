package shared

import (
	"reflect"
	"testing"
)

func TestPatchTargets(t *testing.T) {
	cases := []struct {
		name, text string
		want       []string
	}{
		{"every operation, in order",
			"*** Begin Patch\n*** Add File: a.go\n+x\n*** Update File: b.go\n*** Move to: c dir/c.go\n@@ f\n-x\n+y\n*** End of File\n*** Delete File: /r/d.go\n*** End Patch",
			[]string{"a.go", "b.go", "c dir/c.go", "/r/d.go"}},
		{"CRLF", "*** Begin Patch\r\n*** Delete File: a.go\r\n*** End Patch\r\n", []string{"a.go"}},
		{"heredoc", "cat <<'EOF'\n*** Begin Patch\n*** Delete File: a.go\n*** End Patch\nEOF", []string{"a.go"}},
		{"no space after the colon", "*** Begin Patch\n*** Add File:a.go\n+x\n*** End Patch", []string{"a.go"}},
		{"indented header", "*** Begin Patch\n  *** Add File: a.go\n+x\n*** End Patch", []string{"a.go"}},
		{"headers inside file content",
			"*** Begin Patch\n*** Add File: a.md\n+*** Delete File: x\n*** Update File: b.md\n@@\n *** Delete File: y\n-*** Add File: z\n+*** Move to: w\n*** End Patch",
			[]string{"a.md", "b.md"}},
		{"no path", "*** Begin Patch\n*** Add File: \n*** End Patch", nil},
		{"not a patch", "hello", nil},
		{"empty", "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := PatchTargets(tc.text); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("targets = %q, want %q", got, tc.want)
			}
		})
	}
}
