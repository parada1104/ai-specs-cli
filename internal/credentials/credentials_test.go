package credentials

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestSetGetUnsetRoundTrip(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
	if err := s.Set("METAMCP_ADMIN_PASSWORD", "s3cret-value"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := s.Set("OTHER", "x"); err != nil {
		t.Fatalf("set: %v", err)
	}
	values, err := s.Values()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if values["METAMCP_ADMIN_PASSWORD"] != "s3cret-value" || values["OTHER"] != "x" || len(values) != 2 {
		t.Fatalf("values = %v", values)
	}
	removed, err := s.Unset("OTHER")
	if err != nil || !removed {
		t.Fatalf("unset = %v, %v", removed, err)
	}
	removed, err = s.Unset("OTHER")
	if err != nil || removed {
		t.Fatalf("second unset = %v, %v; want false, nil", removed, err)
	}
	values, _ = s.Values()
	if _, ok := values["OTHER"]; ok || len(values) != 1 {
		t.Fatalf("after unset values = %v", values)
	}
}

func TestStoreIsEncryptedAndPrivate(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
	if err := s.Set("TOKEN", "plain-text-needle"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(s.Dir, storeFile))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("plain-text-needle")) || bytes.Contains(raw, []byte("TOKEN")) {
		t.Fatal("store.enc holds the plaintext name or value")
	}
	for path, want := range map[string]os.FileMode{
		s.Dir: 0o700, filepath.Join(s.Dir, storeFile): 0o600, filepath.Join(s.Dir, keyFile): 0o600,
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode = %o, want %o", path, got, want)
		}
	}
}

func TestInvalidInputLeavesStoreUnchanged(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
	if err := s.Set("KEEP", "v"); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(s.Dir, storeFile))
	for _, name := range []string{"", "1BAD", "has-dash", "with space", "a=b"} {
		if err := s.Set(name, "v"); err == nil {
			t.Errorf("Set(%q) accepted an invalid name", name)
		}
		if _, err := s.Unset(name); err == nil {
			t.Errorf("Unset(%q) accepted an invalid name", name)
		}
	}
	for _, blank := range []string{"", "   ", "\t\n"} {
		if err := s.Set("EMPTY", blank); err == nil {
			t.Errorf("Set accepted the blank value %q", blank)
		}
	}
	after, _ := os.ReadFile(filepath.Join(s.Dir, storeFile))
	if !bytes.Equal(before, after) {
		t.Fatal("rejected input rewrote the store")
	}
}

func TestMissingStoreReadsEmptyWithoutWriting(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "credentials")
	values, err := Store{Dir: dir}.Values()
	if err != nil || len(values) != 0 {
		t.Fatalf("load = %v, %v", values, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("Load created %s", dir)
	}
	st := Store{Dir: dir}.Status()
	if st.Exists || st.Count != 0 || st.Err != nil {
		t.Fatalf("status = %+v", st)
	}
}

func TestTamperedOrKeylessStoreFails(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
	if err := s.Set("A", "1"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Dir, storeFile)
	raw, _ := os.ReadFile(path)
	raw[len(raw)-1] ^= 0xff
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Values(); err == nil {
		t.Fatal("a tampered store decrypted")
	}
	if err := s.Set("B", "2"); err == nil {
		t.Fatal("Set overwrote a store it could not decrypt")
	}
	if st := s.Status(); st.Err == nil || !st.Exists {
		t.Fatalf("status = %+v, want damaged", st)
	}

	s2 := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
	if err := s2.Set("A", "1"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(s2.Dir, keyFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.Values(); err == nil {
		t.Fatal("a store without its key loaded")
	}
	if err := s2.Set("B", "2"); err == nil {
		t.Fatal("Set minted a new key over an existing store")
	}
}

func TestStatusCountsAndFlagsLoosePerms(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
	_ = s.Set("A", "1")
	_ = s.Set("B", "2")
	st := s.Status()
	if !st.Exists || st.Count != 2 || st.Err != nil || len(st.LoosePerms) != 0 {
		t.Fatalf("status = %+v", st)
	}
	if err := os.Chmod(filepath.Join(s.Dir, keyFile), 0o644); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); len(st.LoosePerms) != 1 {
		t.Fatalf("loose perms = %v, want the key file", st.LoosePerms)
	}
}

func TestDefaultDirAndLookup(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AI_SPECS_HOME", home)
	if got, want := DefaultDir(), filepath.Join(home, "credentials"); got != want {
		t.Fatalf("DefaultDir = %q, want %q", got, want)
	}
	if got := Lookup("MISSING"); got != "" {
		t.Fatalf("Lookup(missing) = %q", got)
	}
	if err := (Store{Dir: DefaultDir()}).Set("FOUND", "  value  "); err != nil {
		t.Fatal(err)
	}
	if got := Lookup("FOUND"); got != "value" {
		t.Fatalf("Lookup = %q, want trimmed value", got)
	}

	t.Setenv("AI_SPECS_HOME", "")
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	if got, want := DefaultDir(), filepath.Join(userHome, ".ai-specs", "credentials"); got != want {
		t.Fatalf("DefaultDir without AI_SPECS_HOME = %q, want %q", got, want)
	}
}

func TestSealUsesFreshNonceAndRejectsShortKey(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
	if err := s.Set("A", "same-value"); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(filepath.Join(s.Dir, storeFile))
	if err := s.Set("A", "same-value"); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(filepath.Join(s.Dir, storeFile))
	if bytes.Equal(first, second) {
		t.Fatal("re-sealing the same plaintext produced identical ciphertext (nonce reuse)")
	}
	if err := os.WriteFile(filepath.Join(s.Dir, keyFile), bytes.Repeat([]byte{1}, 16), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Values(); err == nil {
		t.Fatal("16-byte key decrypted store")
	}
	if err := s.Set("B", "2"); err == nil {
		t.Fatal("Set succeeded with 16-byte key")
	}
}

// R1-001: concurrent first writers must agree on one key, or the store ends up
// sealed with a key that is not the one on disk.
func TestConcurrentFirstWritersShareOneKey(t *testing.T) {
	for round := 0; round < 20; round++ {
		s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				_ = s.Set(fmt.Sprintf("N%d", i), "v")
			}(i)
		}
		wg.Wait()
		if _, err := s.Values(); err != nil {
			t.Fatalf("round %d: store unreadable after concurrent first writes: %v", round, err)
		}
	}
}
