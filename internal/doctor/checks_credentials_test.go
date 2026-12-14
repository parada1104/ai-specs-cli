package doctor

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/credentials"
)

// S3: the credentials row reports the global store's state and never a value.

const (
	testEmailSecret    = "admin-secret-email@example.test"
	testPasswordSecret = "test-placeholder-never-printed-doctor"
)

// credHome points AI_SPECS_HOME at a fresh directory and returns the store dir.
func credHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("AI_SPECS_HOME", home)
	return filepath.Join(home, "credentials")
}

func seedStore(t *testing.T, dir string) {
	t.Helper()
	st := credentials.Store{Dir: dir}
	if err := st.Set("METAMCP_ADMIN_EMAIL", testEmailSecret); err != nil {
		t.Fatal(err)
	}
	if err := st.Set("METAMCP_ADMIN_PASSWORD", testPasswordSecret); err != nil {
		t.Fatal(err)
	}
}

// assertNoSecret fails when any stored value shows up in the rendered report.
func assertNoSecret(t *testing.T, d *Doctor) {
	t.Helper()
	var buf bytes.Buffer
	d.Report(&buf)
	for _, secret := range []string{testEmailSecret, testPasswordSecret} {
		if strings.Contains(buf.String(), secret) {
			t.Fatalf("report leaks a stored value: %q", buf.String())
		}
	}
}

func TestCredentialsDoctorRows(t *testing.T) {
	t.Run("no store and no managed gateway emits no row", func(t *testing.T) {
		credHome(t)
		d := New(t.TempDir(), t.TempDir())
		d.checkCredentials()
		assertChecks(t, d, nil)
	})

	t.Run("healthy store reports the count and never values", func(t *testing.T) {
		dir := credHome(t)
		seedStore(t, dir)
		d := New(t.TempDir(), t.TempDir())
		d.checkCredentials()
		assertChecks(t, d, []Check{{OK, "credentials",
			"global store at " + dir + ": 2 secret(s), encrypted (values never shown)", ""}})
		assertNoSecret(t, d)
	})

	t.Run("loose permissions warn with the paths and the chmod fix", func(t *testing.T) {
		dir := credHome(t)
		seedStore(t, dir)
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(dir, "key"), 0o644); err != nil {
			t.Fatal(err)
		}
		d := New(t.TempDir(), t.TempDir())
		d.checkCredentials()
		assertChecks(t, d, []Check{{WARN, "credentials",
			"global store at " + dir + " has loose permissions: " + dir + ", " + filepath.Join(dir, "key"),
			"chmod 700 " + dir + "; chmod 600 " + dir + "/key " + dir + "/store.enc"}})
		assertNoSecret(t, d)
	})

	t.Run("undecryptable store is an ERROR with the Err message and guidance", func(t *testing.T) {
		dir := credHome(t)
		seedStore(t, dir)
		if err := os.WriteFile(filepath.Join(dir, "key"), bytes.Repeat([]byte{7}, 32), 0o600); err != nil {
			t.Fatal(err)
		}
		d := New(t.TempDir(), t.TempDir())
		d.checkCredentials()
		assertChecks(t, d, []Check{{ERROR, "credentials",
			"global store at " + dir + " cannot be read: credentials: store.enc cannot be decrypted (damaged or wrong key)",
			"restore " + dir + "/key and " + dir + "/store.enc from a backup, or move " + dir +
				" aside and add the secrets again with ai-specs credentials set"}})
		assertNoSecret(t, d)
	})

	t.Run("missing key is an ERROR naming the key path", func(t *testing.T) {
		dir := credHome(t)
		seedStore(t, dir)
		if err := os.Remove(filepath.Join(dir, "key")); err != nil {
			t.Fatal(err)
		}
		d := New(t.TempDir(), t.TempDir())
		d.checkCredentials()
		if len(d.Checks) != 1 || d.Checks[0].Severity != ERROR || d.Checks[0].Name != "credentials" ||
			!strings.HasPrefix(d.Checks[0].Message, "global store at "+dir+" cannot be read: credentials: the store exists but its key is unreadable: open "+filepath.Join(dir, "key")) {
			t.Fatalf("checks = %+v, want one ERROR credentials row naming the missing key", d.Checks)
		}
		assertNoSecret(t, d)
	})

	t.Run("managed gateway without a store gets an INFO with the admin set commands", func(t *testing.T) {
		dir := credHome(t)
		root := t.TempDir()
		writeManifest(t, root, managedManifestFor("http://127.0.0.1:1"))
		d := New(root, t.TempDir())
		d.checkCredentials()
		assertChecks(t, d, []Check{{INFO, "credentials",
			"no global store at " + dir + " yet",
			"add the managed mcp-gateway admin secrets with ai-specs credentials set METAMCP_ADMIN_EMAIL and ai-specs credentials set METAMCP_ADMIN_PASSWORD"}})
	})

	t.Run("the INFO uses the configured admin_*_env names", func(t *testing.T) {
		credHome(t)
		root := t.TempDir()
		writeManifest(t, root, managedManifestFor("http://127.0.0.1:1")+
			"admin_email_env = 'ADMIN_MAIL'\nadmin_password_env = 'ADMIN_PASS'\n")
		d := New(root, t.TempDir())
		d.checkCredentials()
		if len(d.Checks) != 1 || d.Checks[0].Severity != INFO ||
			!strings.Contains(d.Checks[0].Guidance, "ai-specs credentials set ADMIN_MAIL and ai-specs credentials set ADMIN_PASS") {
			t.Fatalf("checks = %+v, want INFO naming ADMIN_MAIL and ADMIN_PASS", d.Checks)
		}
	})

	t.Run("managed gateway with a store reports only the store row", func(t *testing.T) {
		dir := credHome(t)
		seedStore(t, dir)
		root := t.TempDir()
		writeManifest(t, root, managedManifestFor("http://127.0.0.1:1"))
		d := New(root, t.TempDir())
		d.checkCredentials()
		if len(d.Checks) != 1 || d.Checks[0].Severity != OK || d.Checks[0].Name != "credentials" {
			t.Fatalf("checks = %+v, want a single OK credentials row", d.Checks)
		}
		assertNoSecret(t, d)
	})
}

// The row is wired into Run(): present only when the store exists.
func TestCredentialsRowIsWiredIntoRun(t *testing.T) {
	countRows := func(d *Doctor) int {
		n := 0
		for _, c := range d.Checks {
			if c.Name == "credentials" {
				n++
			}
		}
		return n
	}
	t.Run("store present", func(t *testing.T) {
		seedStore(t, credHome(t))
		d := New(t.TempDir(), t.TempDir())
		d.Run()
		if n := countRows(d); n != 1 {
			t.Fatalf("credentials rows = %d, want 1; checks = %+v", n, d.Checks)
		}
	})
	t.Run("store absent", func(t *testing.T) {
		credHome(t)
		d := New(t.TempDir(), t.TempDir())
		d.Run()
		if n := countRows(d); n != 0 {
			t.Fatalf("credentials rows = %d, want 0; checks = %+v", n, d.Checks)
		}
	})
}
