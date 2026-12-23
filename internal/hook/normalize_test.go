package hook

import (
	"os"
	"path/filepath"
	"testing"
)

// OpenCode's edit and write name their target filePath.
func TestNormalizeEventReadsOpenCodeFilePath(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "a dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	a, b := filepath.Join(root, "a.go"), filepath.Join(root, "b.go")
	cases := []struct {
		name, input, want string // want "" means no target
	}{
		{"filePath only", `{"filePath":"` + b + `"}`, b},
		{"file_path wins", `{"file_path":"` + a + `","filePath":"` + b + `"}`, a},
		{"notebook_path wins", `{"notebook_path":"` + a + `","filePath":"` + b + `"}`, a},
		{"empty file_path falls through", `{"file_path":"","filePath":"` + b + `"}`, b},
		{"truthy non-string file_path still blocks the rest", `{"file_path":7,"filePath":"` + b + `"}`, ""},
		{"relative", `{"filePath":"b.go"}`, b},
		{"spaces", `{"filePath":"a dir/my file.go"}`, filepath.Join(root, "a dir", "my file.go")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target, ok := NormalizeEvent([]byte(`{"tool_name":"edit","cwd":"`+root+`","tool_input":`+tc.input+`}`), "/unused")
			if ok != (tc.want != "") || target.Path != tc.want {
				t.Fatalf("target = (%q, %v), want %q", target.Path, ok, tc.want)
			}
		})
	}
}
