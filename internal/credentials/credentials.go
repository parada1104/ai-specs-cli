// Package credentials is the global encrypted secret store behind
// `ai-specs credentials`: one flat set of environment-variable names and their
// values per user, shared by every project (no per-project namespaces).
//
// Layout under Dir (0700): `key` holds 32 random bytes (0600) and `store.enc`
// holds a versioned AES-256-GCM sealing of the JSON name→value map (0600). The
// key lives beside the store, so the encryption protects against accidental
// disclosure (backups, grep, a shared file), not against a local attacker that
// can already read the user's files. Standard library only.
package credentials

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	keyFile     = "key"
	storeFile   = "store.enc"
	lockFile    = ".credentials.lock"
	keySize     = 32
	keyAttempts = 4 // bound on key publish retries when another writer keeps winning
)

// Seams for tests: linkFile publishes the key exclusively; writeKeyData fills
// the key file on the no-hard-link fallback.
var (
	linkFile     = os.Link
	writeKeyData = func(f *os.File, data []byte) error {
		if _, err := f.Write(data); err != nil {
			return err
		}
		return f.Sync()
	}
)

// magic versions the store format; it is also the GCM additional data.
var magic = []byte("AISCRED1")

var nameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ValidName reports whether name is a usable environment-variable name.
func ValidName(name string) bool { return nameRe.MatchString(name) }

// DefaultDir is `$AI_SPECS_HOME/credentials`, or `~/.ai-specs/credentials`
// when AI_SPECS_HOME is unset, so every caller (the CLI verb, sync, doctor)
// reads the same store regardless of where the binary was launched from.
func DefaultDir() string {
	if home := strings.TrimSpace(os.Getenv("AI_SPECS_HOME")); home != "" {
		return filepath.Join(home, "credentials")
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(userHome, ".ai-specs", "credentials")
}

// Lookup returns the value of name from the default store, or "" when the store
// is absent, unreadable or lacks the name, or the value is blank. The value is
// returned intact: significant spaces in a secret are part of it. It never writes.
func Lookup(name string) string {
	dir := DefaultDir()
	if dir == "" || name == "" {
		return ""
	}
	values, err := Store{Dir: dir}.Values()
	if err != nil {
		return ""
	}
	if strings.TrimSpace(values[name]) == "" {
		return ""
	}
	return values[name]
}

// Store is one credentials directory.
type Store struct{ Dir string }

// Status is the store's state for reporting; it never carries values.
type Status struct {
	Dir        string
	Exists     bool
	Count      int
	Names      []string
	LoosePerms []string
	Err        error
}

// checkDir refuses an empty store directory before any disk access: a bare
// relative path would otherwise read or write store.enc and key in the working
// directory.
func (s Store) checkDir() error {
	if strings.TrimSpace(s.Dir) == "" {
		return errors.New("credentials: no store directory (set AI_SPECS_HOME or HOME); refusing to use the working directory")
	}
	return nil
}

// Values decrypts the store. A missing store reads as empty and creates nothing.
func (s Store) Values() (map[string]string, error) {
	if err := s.checkDir(); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(s.Dir, storeFile))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	key, err := os.ReadFile(filepath.Join(s.Dir, keyFile))
	if err != nil {
		return nil, fmt.Errorf("credentials: the store exists but its key is unreadable: %w", err)
	}
	return open(key, raw)
}

// Set stores name=value. It refuses invalid names, empty values, and a store
// it cannot decrypt (it never mints a new key over existing data).
func (s Store) Set(name, value string) error {
	if err := s.checkDir(); err != nil {
		return err
	}
	if !ValidName(name) {
		return fmt.Errorf("credentials: invalid name %q (want [A-Za-z_][A-Za-z0-9_]*)", name)
	}
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("credentials: empty value for %s (use unset to remove it)", name)
	}
	unlock, err := acquireLock(s.Dir)
	if err != nil {
		return err
	}
	defer unlock()
	values, err := s.Values()
	if err != nil {
		return err
	}
	values[name] = value
	return s.save(values)
}

// SetIfMissing stores name=value only when name has no value yet. It returns the
// effective value (the existing winner when name was already set) and whether this
// call created it. The read and the write happen under one store lock, so
// concurrent first callers agree on a single value.
func (s Store) SetIfMissing(name, value string) (effective string, created bool, err error) {
	if err := s.checkDir(); err != nil {
		return "", false, err
	}
	if !ValidName(name) {
		return "", false, fmt.Errorf("credentials: invalid name %q (want [A-Za-z_][A-Za-z0-9_]*)", name)
	}
	if strings.TrimSpace(value) == "" {
		return "", false, fmt.Errorf("credentials: empty value for %s (use unset to remove it)", name)
	}
	unlock, err := acquireLock(s.Dir)
	if err != nil {
		return "", false, err
	}
	defer unlock()
	values, err := s.Values()
	if err != nil {
		return "", false, err
	}
	if existing, ok := values[name]; ok {
		return existing, false, nil
	}
	values[name] = value
	if err := s.save(values); err != nil {
		return "", false, err
	}
	return value, true, nil
}

// Unset removes name and reports whether it was present.
func (s Store) Unset(name string) (bool, error) {
	if err := s.checkDir(); err != nil {
		return false, err
	}
	if !ValidName(name) {
		return false, fmt.Errorf("credentials: invalid name %q (want [A-Za-z_][A-Za-z0-9_]*)", name)
	}
	// An absent name needs no write, so a no-op unset creates nothing.
	if values, err := s.Values(); err != nil {
		return false, err
	} else if _, ok := values[name]; !ok {
		return false, nil
	}
	unlock, err := acquireLock(s.Dir)
	if err != nil {
		return false, err
	}
	defer unlock()
	values, err := s.Values()
	if err != nil {
		return false, err
	}
	if _, ok := values[name]; !ok {
		return false, nil
	}
	delete(values, name)
	return true, s.save(values)
}

// Status inspects the store without writing.
func (s Store) Status() Status {
	st := Status{Dir: s.Dir}
	if err := s.checkDir(); err != nil {
		st.Err = err
		return st
	}
	if _, err := os.Stat(filepath.Join(s.Dir, storeFile)); err == nil {
		st.Exists = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		st.Exists, st.Err = true, err
		return st
	}
	if !st.Exists {
		return st
	}
	for path, want := range map[string]os.FileMode{
		s.Dir: 0o700, filepath.Join(s.Dir, keyFile): 0o600, filepath.Join(s.Dir, storeFile): 0o600,
	} {
		if info, err := os.Stat(path); err == nil && info.Mode().Perm()&^want != 0 {
			st.LoosePerms = append(st.LoosePerms, path)
		}
	}
	sort.Strings(st.LoosePerms)
	values, err := s.Values()
	if err != nil {
		st.Err = err
		return st
	}
	for name := range values {
		st.Names = append(st.Names, name)
	}
	sort.Strings(st.Names)
	st.Count = len(st.Names)
	return st
}

// save seals values into store.enc; callers hold the store lock.
func (s Store) save(values map[string]string) error {
	if err := ensureDir(s.Dir); err != nil {
		return err
	}
	key, err := s.ensureKey()
	if err != nil {
		return err
	}
	plain, err := json.Marshal(values)
	if err != nil {
		return err
	}
	sealed, err := seal(key, plain)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.Dir, storeFile), sealed)
}

// ensureKey returns the store key, publishing a new one when none exists. The
// publish retries are bounded: a writer that keeps losing gives up with an error.
func (s Store) ensureKey() ([]byte, error) {
	for attempt := 0; attempt < keyAttempts; attempt++ {
		key, retry, err := s.tryKey()
		if err != nil {
			return nil, err
		}
		if !retry {
			return key, nil
		}
	}
	return nil, fmt.Errorf("credentials: could not publish a key in %s after %d attempts", s.Dir, keyAttempts)
}

// tryKey is one attempt of ensureKey. retry reports that another writer published
// the key first, so the caller reads it again.
func (s Store) tryKey() (key []byte, retry bool, err error) {
	path := filepath.Join(s.Dir, keyFile)
	key, err = os.ReadFile(path)
	if err == nil {
		if len(key) != keySize {
			return nil, false, fmt.Errorf("credentials: %s is not a %d-byte key", path, keySize)
		}
		return key, false, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, false, err
	}
	// An entry that exists but cannot be read (a dangling symlink) is refused, not
	// replaced or removed: publishing over it would fail on every retry.
	if _, err := os.Lstat(path); err == nil {
		return nil, false, fmt.Errorf("credentials: %s exists but cannot be read (dangling symlink?); refusing to replace it", path)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, false, err
	}
	if _, err := os.Stat(filepath.Join(s.Dir, storeFile)); err == nil {
		return nil, false, fmt.Errorf("credentials: %s is missing but the store exists; refusing to replace the key", path)
	}
	key = make([]byte, keySize)
	if _, err := rand.Read(key); err != nil {
		return nil, false, err
	}
	// Publish the key exclusively: a concurrent first writer that loses the race
	// adopts the winner's key instead of sealing the store with its own. A
	// filesystem without hard links (FAT/exFAT, some FUSE/SMB) falls back to an
	// O_EXCL create in place (R4-001).
	err = writeExclusive(path, key)
	if err != nil && !errors.Is(err, fs.ErrExist) {
		err = createExclusive(path, key)
	}
	if errors.Is(err, fs.ErrExist) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	return key, false, nil
}

// createExclusive creates path with O_EXCL (0600) and removes it again when the
// write or sync fails, so no partial key is ever left behind.
func createExclusive(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	err = writeKeyData(f, data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
		return err
	}
	return nil
}

func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700)
}

func seal(key, plain []byte) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append(append([]byte{}, magic...), nonce...)
	return aead.Seal(out, nonce, plain, magic), nil
}

func open(key, raw []byte) (map[string]string, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(raw, magic) || len(raw) < len(magic)+aead.NonceSize() {
		return nil, errors.New("credentials: store.enc has an unknown format")
	}
	body := raw[len(magic):]
	plain, err := aead.Open(nil, body[:aead.NonceSize()], body[aead.NonceSize():], magic)
	if err != nil {
		return nil, errors.New("credentials: store.enc cannot be decrypted (damaged or wrong key)")
	}
	values := map[string]string{}
	if err := json.Unmarshal(plain, &values); err != nil {
		return nil, errors.New("credentials: decrypted store is not valid JSON") // never wrap: the parser error may quote a value
	}
	return values, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	if len(key) != keySize {
		return nil, fmt.Errorf("credentials: key must be %d bytes", keySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// writeExclusive writes data to a temp file and hard-links it to path, which
// fails with fs.ErrExist when path already exists: atomic and exclusive.
func writeExclusive(path string, data []byte) error {
	tmp, err := writeTemp(filepath.Dir(path), data)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	return linkFile(tmp, path)
}

func writeAtomic(path string, data []byte) error {
	tmp, err := writeTemp(filepath.Dir(path), data)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	return os.Rename(tmp, path)
}

func writeTemp(dir string, data []byte) (string, error) {
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	err = tmp.Chmod(0o600)
	if err == nil {
		_, err = tmp.Write(data)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}

// Lock serializes work across goroutines and processes on dir, creating it when
// absent. It is the store's own write lock: never hold it while writing a Store
// with the same directory.
func Lock(dir string) (func(), error) { return acquireLock(dir) }
