package runner

import (
	"strings"
	"testing"
)

// OpenCode's edit and write name their target filePath; reading only file_path
// let those writes through.
func TestParseEventReadsOpenCodeFilePath(t *testing.T) {
	cwd := t.TempDir()
	cases := []struct{ name, input, want string }{
		{"filePath only", `{"filePath":"/r/a.go"}`, "/r/a.go"},
		{"file_path wins", `{"file_path":"/r/a.go","filePath":"/r/b.go"}`, "/r/a.go"},
		{"notebook_path wins", `{"notebook_path":"/r/n.ipynb","filePath":"/r/b.go"}`, "/r/n.ipynb"},
		{"empty file_path falls through", `{"file_path":"","filePath":"/r/b.go"}`, "/r/b.go"},
		{"non-string file_path is skipped", `{"file_path":7,"filePath":"/r/b.go"}`, "/r/b.go"},
		{"relative", `{"filePath":"src/a.go"}`, "src/a.go"},
		{"spaces", `{"filePath":"/r/a dir/my file.go"}`, "/r/a dir/my file.go"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			event := ParseEvent(strings.NewReader(`{"tool_name":"edit","cwd":"`+cwd+`","tool_input":`+tc.input+`}`), "/unused")
			want := WriteCandidate{Path: tc.want, Base: cwd, Source: cwdSourceEvent}
			if event.Mode != "path" || len(event.Candidates) != 1 || event.Candidates[0] != want {
				t.Fatalf("event = %+v, want one candidate %+v", event, want)
			}
		})
	}
}
