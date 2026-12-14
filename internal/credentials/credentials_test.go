package credentials

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestSetGetUnsetRoundTrip(t *testing.T) {
	secret := "test-placeholder-never-printed-" + t.Name()
	s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
	if err := s.Set("METAMCP_ADMIN_PASSWORD", secret); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := s.Set("OTHER", "x"); err != nil {
		t.Fatalf("set: %v", err)
	}
	values, err := s.Values()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if values["METAMCP_ADMIN_PASSWORD"] != secret || values["OTHER"] != "x" || len(values) != 2 {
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
	if got := Lookup("FOUND"); got != "  value  " {
		t.Fatalf("Lookup = %q, want the value intact (only blank is detected)", got)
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

// Follow-up 1: Set/Unset are serialized, so concurrent writers never lose a key.
func TestStoreConcurrentSetPreservesAllKeys(t *testing.T) {
	for _, preexisting := range []bool{false, true} {
		s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
		if preexisting {
			if err := s.Set("SEED", "v"); err != nil {
				t.Fatal(err)
			}
		}
		var wg sync.WaitGroup
		errs := make(chan error, 8)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				errs <- s.Set(fmt.Sprintf("K%d", i), fmt.Sprintf("v%d", i))
			}(i)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("preexisting=%v: Set: %v", preexisting, err)
			}
		}
		values, err := s.Values()
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 8; i++ {
			if got := values[fmt.Sprintf("K%d", i)]; got != fmt.Sprintf("v%d", i) {
				t.Fatalf("preexisting=%v: K%d = %q; values = %v", preexisting, i, got, values)
			}
		}
	}
}

// TestHelperProcessSet is the child of TestStoreMultiProcessSetPreservesAllKeys.
func TestHelperProcessSet(t *testing.T) {
	if os.Getenv("AI_SPECS_CREDENTIALS_HELPER") != "1" {
		t.Skip("helper process only")
	}
	s := Store{Dir: os.Getenv("AI_SPECS_CREDENTIALS_HELPER_DIR")}
	name := os.Getenv("AI_SPECS_CREDENTIALS_HELPER_NAME")
	if err := s.Set(name, "value-"+name); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func TestStoreMultiProcessSetPreservesAllKeys(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "credentials")
	const n = 8
	cmds := make([]*exec.Cmd, n)
	outs := make([]*bytes.Buffer, n)
	for i := range cmds {
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcessSet$", "-test.count=1")
		cmd.Env = append(os.Environ(), "AI_SPECS_CREDENTIALS_HELPER=1",
			"AI_SPECS_CREDENTIALS_HELPER_DIR="+dir, fmt.Sprintf("AI_SPECS_CREDENTIALS_HELPER_NAME=P%d", i))
		outs[i] = &bytes.Buffer{}
		cmd.Stdout, cmd.Stderr = outs[i], outs[i]
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		cmds[i] = cmd
	}
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("helper %d: %v\n%s", i, err, outs[i])
		}
	}
	values, err := (Store{Dir: dir}).Values()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("P%d", i)
		if values[name] != "value-"+name {
			t.Fatalf("%s lost across processes; values = %v", name, values)
		}
	}
}

func TestLockFileStaysOutOfStatus(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
	if err := s.Set("A", "1"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(s.Dir, lockFile))
	if err != nil {
		t.Fatalf("lock file: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("lock file mode = %o, want 600", got)
	}
	if err := os.Chmod(filepath.Join(s.Dir, lockFile), 0o644); err != nil {
		t.Fatal(err)
	}
	st := s.Status()
	if st.Err != nil || st.Count != 1 || len(st.LoosePerms) != 0 || len(st.Names) != 1 || st.Names[0] != "A" {
		t.Fatalf("status = %+v; the lock file must not count", st)
	}
	// A no-op unset on an absent store creates nothing.
	absent := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
	if removed, err := absent.Unset("A"); err != nil || removed {
		t.Fatalf("unset on absent store = %v, %v", removed, err)
	}
	if _, err := os.Stat(absent.Dir); !os.IsNotExist(err) {
		t.Fatal("a no-op unset created the store directory")
	}
}

// Follow-up 2 (R4-001): without hard links, the key is created exclusively in place.
func TestEnsureKeyFallsBackWhenLinkUnsupported(t *testing.T) {
	restore := func(link func(string, string) error, write func(*os.File, []byte) error) func() {
		oldLink, oldWrite := linkFile, writeKeyData
		linkFile, writeKeyData = link, write
		return func() { linkFile, writeKeyData = oldLink, oldWrite }
	}
	unsupported := func(string, string) error { return &os.LinkError{Op: "link", Err: errors.ErrUnsupported} }

	t.Run("creates the key 0600", func(t *testing.T) {
		defer restore(unsupported, writeKeyData)()
		s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
		if err := s.Set("A", "1"); err != nil {
			t.Fatalf("Set without hard links: %v", err)
		}
		info, err := os.Stat(filepath.Join(s.Dir, keyFile))
		if err != nil || info.Mode().Perm() != 0o600 || info.Size() != keySize {
			t.Fatalf("key = %v, %v", info, err)
		}
		if v, err := s.Values(); err != nil || v["A"] != "1" {
			t.Fatalf("values = %v, %v", v, err)
		}
		assertNoTemp(t, s.Dir)
	})

	t.Run("adopts a key that appeared meanwhile", func(t *testing.T) {
		winner := bytes.Repeat([]byte{7}, keySize)
		raced := func(_ string, path string) error {
			if err := os.WriteFile(path, winner, 0o600); err != nil {
				return err
			}
			return &os.LinkError{Op: "link", Err: errors.ErrUnsupported}
		}
		defer restore(raced, writeKeyData)()
		s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
		if err := s.Set("A", "1"); err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(filepath.Join(s.Dir, keyFile))
		if !bytes.Equal(got, winner) {
			t.Fatal("the fallback replaced the key another writer created")
		}
		if v, err := s.Values(); err != nil || v["A"] != "1" {
			t.Fatalf("store not sealed with the adopted key: %v, %v", v, err)
		}
	})

	t.Run("removes a partial key when the write fails", func(t *testing.T) {
		failing := func(*os.File, []byte) error { return errors.New("disk full") }
		defer restore(unsupported, failing)()
		s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
		if err := s.Set("A", "1"); err == nil {
			t.Fatal("Set succeeded although the key write failed")
		}
		if _, err := os.Stat(filepath.Join(s.Dir, keyFile)); !os.IsNotExist(err) {
			t.Fatalf("partial key left behind: %v", err)
		}
		if _, err := os.Stat(filepath.Join(s.Dir, storeFile)); !os.IsNotExist(err) {
			t.Fatal("store written without a key")
		}
		assertNoTemp(t, s.Dir)
	})
}

func assertNoTemp(t *testing.T, dir string) {
	t.Helper()
	matches, _ := filepath.Glob(filepath.Join(dir, ".tmp-*"))
	if len(matches) != 0 {
		t.Fatalf("temp files left behind: %v", matches)
	}
}

// chdirForTest moves the working directory for one test; it is registered after
// t.TempDir, so it is restored before that directory is removed.
func chdirForTest(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

// dirContents maps each file in dir to its bytes, to prove nothing changed.
func dirContents(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() {
			out[entry.Name()] = "<dir>"
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[entry.Name()] = string(raw)
	}
	return out
}

// Item 2: SetIfMissing stores a missing name, keeps an existing one and returns
// the effective value either way; invalid input is refused.
func TestSetIfMissingKeepsTheFirstValue(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
	eff, created, err := s.SetIfMissing("PW", "first")
	if err != nil || !created || eff != "first" {
		t.Fatalf("first SetIfMissing = %q, %v, %v; want first, true, nil", eff, created, err)
	}
	eff, created, err = s.SetIfMissing("PW", "second")
	if err != nil || created || eff != "first" {
		t.Fatalf("second SetIfMissing = %q, %v, %v; want the winner first, false, nil", eff, created, err)
	}
	if values, _ := s.Values(); values["PW"] != "first" {
		t.Fatalf("stored value = %q, want the first value kept", values["PW"])
	}
	if _, _, err := s.SetIfMissing("1BAD", "v"); err == nil {
		t.Error("SetIfMissing accepted an invalid name")
	}
	if _, _, err := s.SetIfMissing("BLANK", "  "); err == nil {
		t.Error("SetIfMissing accepted a blank value")
	}
}

// Item 2: concurrent first callers agree on one winner; exactly one creates it.
func TestSetIfMissingConcurrentCallersAgree(t *testing.T) {
	for round := 0; round < 10; round++ {
		s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
		const callers = 8
		effective := make([]string, callers)
		created := make([]bool, callers)
		errs := make([]error, callers)
		var wg sync.WaitGroup
		for i := 0; i < callers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				effective[i], created[i], errs[i] = s.SetIfMissing("PW", fmt.Sprintf("candidate-%d", i))
			}(i)
		}
		wg.Wait()
		creates := 0
		for i := 0; i < callers; i++ {
			if errs[i] != nil {
				t.Fatalf("round %d: caller %d: %v", round, i, errs[i])
			}
			if created[i] {
				creates++
			}
			if effective[i] != effective[0] {
				t.Fatalf("round %d: callers disagree: %q vs %q", round, effective[i], effective[0])
			}
		}
		if creates != 1 {
			t.Fatalf("round %d: %d callers created the value, want exactly 1", round, creates)
		}
		if values, _ := s.Values(); values["PW"] != effective[0] {
			t.Fatalf("round %d: stored %q, effective %q", round, values["PW"], effective[0])
		}
	}
}

// Item 3: a key entry that exists but cannot be read (a dangling symlink) is
// refused with an explicit error; the symlink keeps its target and is not removed.
func TestDanglingKeySymlinkIsRefusedAndUntouched(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "credentials")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "absent-key")
	link := filepath.Join(dir, keyFile)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	err := (Store{Dir: dir}).Set("A", "1")
	if err == nil || !strings.Contains(err.Error(), link) {
		t.Fatalf("Set over a dangling key symlink = %v, want an error naming %s", err, link)
	}
	if got, err := os.Readlink(link); err != nil || got != target {
		t.Fatalf("symlink target = %q, %v; want %q untouched", got, err, target)
	}
	if _, err := os.Lstat(filepath.Join(dir, storeFile)); !os.IsNotExist(err) {
		t.Fatal("store written without a key")
	}
	assertNoTemp(t, dir)
}

// Item 3: key publication retries are bounded. A link that keeps reporting
// fs.ErrExist ends in an error after four attempts, never unbounded recursion.
func TestEnsureKeyRetriesAreBounded(t *testing.T) {
	calls := 0
	oldLink := linkFile
	linkFile = func(string, string) error {
		calls++
		return &os.LinkError{Op: "link", Err: fs.ErrExist}
	}
	t.Cleanup(func() { linkFile = oldLink })
	s := Store{Dir: filepath.Join(t.TempDir(), "credentials")}
	if err := s.Set("A", "1"); err == nil {
		t.Fatal("Set succeeded although every key publish lost the race")
	}
	if calls != 4 {
		t.Fatalf("key publish attempts = %d, want 4", calls)
	}
	assertNoTemp(t, s.Dir)
}

// Item 4: without a home directory the store refuses every operation before any
// disk access, so a store.enc and key in the working directory are neither read
// nor changed.
func TestBlankDirRefusedBeforeAnyDiskAccess(t *testing.T) {
	cwd := t.TempDir()
	chdirForTest(t, cwd)
	if err := (Store{Dir: cwd}).Set("FOUND", "cwd-value"); err != nil {
		t.Fatal(err)
	}
	before := dirContents(t, cwd)
	for _, blank := range []string{"", "   "} {
		s := Store{Dir: blank}
		if values, err := s.Values(); err == nil {
			t.Errorf("Values(%q) = %v, want a refusal", blank, values)
		}
		if err := s.Set("NEW", "v"); err == nil {
			t.Errorf("Set(%q) succeeded without a store directory", blank)
		}
		if _, _, err := s.SetIfMissing("NEW", "v"); err == nil {
			t.Errorf("SetIfMissing(%q) succeeded without a store directory", blank)
		}
		if removed, err := s.Unset("FOUND"); err == nil || removed {
			t.Errorf("Unset(%q) = %v, %v; want a refusal", blank, removed, err)
		}
		if st := s.Status(); st.Err == nil || st.Count != 0 || st.Exists {
			t.Errorf("Status(%q) = %+v, want an error and no store", blank, st)
		}
	}
	if after := dirContents(t, cwd); !reflect.DeepEqual(before, after) {
		t.Fatalf("working directory changed: before %v after %v", before, after)
	}
}

// Item 4: with no home directory, Lookup returns "" without reading the working
// directory, for a set name and for an empty name.
func TestLookupWithoutHomeReadsNothing(t *testing.T) {
	cwd := t.TempDir()
	chdirForTest(t, cwd)
	if err := (Store{Dir: cwd}).Set("FOUND", "cwd-value"); err != nil {
		t.Fatal(err)
	}
	before := dirContents(t, cwd)
	t.Setenv("AI_SPECS_HOME", "")
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	if dir := DefaultDir(); dir != "" {
		t.Fatalf("DefaultDir = %q, want none", dir)
	}
	if got := Lookup("FOUND"); got != "" {
		t.Fatalf("Lookup read the working directory: %q", got)
	}
	if got := Lookup(""); got != "" {
		t.Fatalf("Lookup(\"\") = %q, want empty", got)
	}
	if after := dirContents(t, cwd); !reflect.DeepEqual(before, after) {
		t.Fatal("working directory changed")
	}
}
