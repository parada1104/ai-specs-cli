package tracker

import "testing"

// OpenCode's edit and write name their target filePath.
func TestClassifyEventReadsOpenCodeFilePath(t *testing.T) {
	cases := []struct {
		name, input, want string // want "" means no output
	}{
		{"filePath only", `{"filePath":"/r/b.go"}`, "/r/b.go"},
		{"file_path wins", `{"file_path":"/r/a.go","filePath":"/r/b.go"}`, "/r/a.go"},
		{"notebook_path wins", `{"notebook_path":"/r/n.ipynb","filePath":"/r/b.go"}`, "/r/n.ipynb"},
		{"empty file_path falls through", `{"file_path":"","filePath":"/r/b.go"}`, "/r/b.go"},
		{"truthy non-string file_path still blocks the rest", `{"file_path":7,"filePath":"/r/b.go"}`, ""},
		// The path stays as written; the verb resolves it against cwd.
		{"relative", `{"filePath":"src/a.go"}`, "src/a.go"},
		{"spaces", `{"filePath":"/r/a dir/my file.go"}`, "/r/a dir/my file.go"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, ok := ClassifyEvent([]byte(`{"tool_name":"edit","cwd":"/r","tool_input":` + tc.input + `}`))
			want := ""
			if tc.want != "" {
				want = "path\tedit\t/r\n" + tc.want + "\n"
			}
			if !ok || string(out) != want {
				t.Fatalf("classify = (%q, %v), want %q", out, ok, want)
			}
		})
	}
}
