package gitpath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAbsolute(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "a", "b", "link")
	if err := os.Symlink(filepath.Join(root, "src"), link); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, ".git")
	for _, tc := range []struct{ dir, out, want string }{
		{root, want + "\n", want},
		{root, "--path-format=absolute\n.git\n", want},
		{filepath.Join(root, "src"), "--path-format=absolute\n../.git\n", want},
		{link, "--path-format=absolute\n../.git\n", want},
		{root, "--path-format=absolute", ""},
		{root, "", ""},
	} {
		if got := Absolute(tc.dir, tc.out); got != tc.want {
			t.Errorf("Absolute(%q, %q) = %q, want %q", tc.dir, tc.out, got, tc.want)
		}
	}
}

func TestStripEcho(t *testing.T) {
	for in, want := range map[string]string{
		"--path-format=absolute\n/r/.git\n":  "/r/.git\n",
		"--path-format=relative\n.git/hooks": ".git/hooks",
		"--path-format=absolute":             "",
		"/r/.git\n":                          "/r/.git\n",
		"":                                   "",
	} {
		if got := StripEcho(in); got != want {
			t.Errorf("StripEcho(%q) = %q, want %q", in, got, want)
		}
	}
}
