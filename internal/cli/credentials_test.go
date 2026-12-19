package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func runCreds(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	rc := Run(append([]string{"credentials"}, args...), t.TempDir(), strings.NewReader(stdin), &out, &errb)
	return rc, out.String(), errb.String()
}

func TestCredentialsVerbRoutes(t *testing.T) {
	if got := Route([]string{"credentials", "list"}).kind; got != routeCredentials {
		t.Fatalf("kind = %v, want routeCredentials", got)
	}
}

func TestCredentialsSetGetListUnset(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AI_SPECS_HOME", home)

	secret := "test-placeholder-never-printed-" + t.Name()
	rc, out, errOut := runCreds(t, secret+"\n", "set", "METAMCP_ADMIN_PASSWORD")
	if rc != 0 || errOut != "" || out != "credentials: set METAMCP_ADMIN_PASSWORD\n" {
		t.Fatalf("set rc=%d out=%q err=%q", rc, out, errOut)
	}
	if strings.Contains(out, secret) {
		t.Fatal("set echoed the value")
	}
	if _, err := os.Stat(filepath.Join(home, "credentials", "store.enc")); err != nil {
		t.Fatalf("store not written under AI_SPECS_HOME: %v", err)
	}
	rc, out, _ = runCreds(t, "", "get", "METAMCP_ADMIN_PASSWORD")
	if rc != 0 || out != secret+"\n" {
		t.Fatalf("get rc=%d out=%q", rc, out)
	}
	runCreds(t, "a@b.test", "set", "METAMCP_ADMIN_EMAIL")
	rc, out, _ = runCreds(t, "", "list")
	if rc != 0 || out != "METAMCP_ADMIN_EMAIL\nMETAMCP_ADMIN_PASSWORD\n" {
		t.Fatalf("list rc=%d out=%q", rc, out)
	}
	rc, out, _ = runCreds(t, "", "unset", "METAMCP_ADMIN_EMAIL")
	if rc != 0 || out != "credentials: unset METAMCP_ADMIN_EMAIL\n" {
		t.Fatalf("unset rc=%d out=%q", rc, out)
	}
	rc, _, errOut = runCreds(t, "", "get", "METAMCP_ADMIN_EMAIL")
	if rc != 1 || errOut != "ai-specs credentials: METAMCP_ADMIN_EMAIL is not set\n" {
		t.Fatalf("get missing rc=%d err=%q", rc, errOut)
	}
	rc, _, errOut = runCreds(t, "", "unset", "METAMCP_ADMIN_EMAIL")
	if rc != 1 || errOut != "ai-specs credentials: METAMCP_ADMIN_EMAIL is not set\n" {
		t.Fatalf("unset missing rc=%d err=%q", rc, errOut)
	}
}

func TestCredentialsRejectsBadInputWithoutWriting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AI_SPECS_HOME", home)
	cases := []struct {
		name  string
		stdin string
		args  []string
		rc    int
		err   string
	}{
		{"bad name", "v", []string{"set", "bad-name"}, 2, `ai-specs credentials: invalid name "bad-name" (want [A-Za-z_][A-Za-z0-9_]*)` + "\n"},
		{"empty value", "\n", []string{"set", "TOKEN"}, 2, "ai-specs credentials: empty value for TOKEN (nothing stored)\n"},
		{"value on argv", "", []string{"set", "TOKEN", "leak"}, 2, "Usage: ai-specs credentials set <NAME>   (the value is read from a hidden prompt or stdin, never from arguments)\n"},
		{"missing name", "", []string{"get"}, 2, "Usage: ai-specs credentials get <NAME>\n"},
		{"unknown", "", []string{"dump"}, 2, "ai-specs credentials: unknown subcommand 'dump'\n"},
		{"list extra flag", "", []string{"list", "--unknown-flag"}, 2, "Usage: ai-specs credentials list\n"},
		{"list extra arg", "", []string{"list", "FOO"}, 2, "Usage: ai-specs credentials list\n"},
		{"blank value", "   \n", []string{"set", "TOKEN"}, 2, "ai-specs credentials: empty value for TOKEN (nothing stored)\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rc, out, errOut := runCreds(t, tc.stdin, tc.args...)
			if rc != tc.rc || out != "" || !strings.HasPrefix(errOut, tc.err) {
				t.Fatalf("rc=%d out=%q err=%q; want rc=%d err prefix %q", rc, out, errOut, tc.rc, tc.err)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(home, "credentials")); !os.IsNotExist(err) {
		t.Fatal("rejected input created the credentials directory")
	}
}

// credsDirSnapshot maps each file in dir to its contents.
func credsDirSnapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	snap := make(map[string]string, len(entries))
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		snap[e.Name()] = string(data)
	}
	return snap
}

// Item 4 (ROB-3 R2): with no home directory the store has no place to live. Every
// subcommand must refuse before touching disk, and none may read or write a
// store.enc or key in the working directory.
func TestCredentialsRefusesWithoutHomeDirectory(t *testing.T) {
	seed := t.TempDir()
	t.Setenv("AI_SPECS_HOME", seed)
	secret := "test-placeholder-never-printed-" + t.Name()
	if rc, _, errOut := runCreds(t, secret+"\n", "set", "TOKEN"); rc != 0 {
		t.Fatalf("seeding the store: rc=%d err=%q", rc, errOut)
	}
	cwd := t.TempDir()
	for _, name := range []string{"store.enc", "key"} {
		data, err := os.ReadFile(filepath.Join(seed, "credentials", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cwd, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := credsDirSnapshot(t, cwd)
	t.Chdir(cwd)
	t.Setenv("AI_SPECS_HOME", "")
	t.Setenv("HOME", "")

	for _, args := range [][]string{{"set", "TOKEN"}, {"get", "TOKEN"}, {"unset", "TOKEN"}, {"list"}} {
		var out, errb bytes.Buffer
		rc := Run(append([]string{"credentials"}, args...), cwd, strings.NewReader(secret+"\n"), &out, &errb)
		if rc != 1 || !strings.Contains(errb.String(), "AI_SPECS_HOME") || !strings.Contains(errb.String(), "HOME") {
			t.Fatalf("%v: rc=%d err=%q, want rc 1 naming AI_SPECS_HOME and HOME", args, rc, errb.String())
		}
		if strings.Contains(out.String(), secret) {
			t.Fatalf("%v printed the stored value", args)
		}
	}
	if after := credsDirSnapshot(t, cwd); !reflect.DeepEqual(before, after) {
		t.Fatalf("working directory changed: %d files before, %d after, or contents differ", len(before), len(after))
	}
}

func TestCredentialsHelp(t *testing.T) {
	rc, out, _ := runCreds(t, "", "--help")
	if rc != 0 || !strings.Contains(out, "Usage: ai-specs credentials <subcommand>") {
		t.Fatalf("help rc=%d out=%q", rc, out)
	}
	rc, _, errOut := runCreds(t, "")
	if rc != 2 || !strings.Contains(errOut, "Usage: ai-specs credentials <subcommand>") {
		t.Fatalf("bare rc=%d err=%q", rc, errOut)
	}
}
