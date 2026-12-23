package deps

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/schema"
)

func targz(t *testing.T, name string, kind byte, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	header := &tar.Header{Name: name, Typeflag: kind, Mode: 0o755, Size: int64(len(body))}
	if kind != tar.TypeReg {
		header.Size, header.Linkname = 0, "/etc/passwd"
	}
	if err := tw.WriteHeader(header); err != nil {
		t.Fatal(err)
	}
	if kind == tar.TypeReg {
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// fakeRelease pins gh to served (with the digest of pinned) and fetches nothing
// from the network. It returns the ai-specs home and the target path.
func fakeRelease(t *testing.T, served, pinned []byte) (string, string) {
	t.Helper()
	withArch(t, "amd64")
	sum := sha256.Sum256(pinned)
	oldTools, oldFetch := officialTools, fetchAsset
	officialTools = map[string]officialTool{"gh": {Version: "9.9.9", Assets: map[string]officialAsset{
		"amd64": {URL: "https://github.com/x", SHA256: hex.EncodeToString(sum[:]), Member: "pkg/bin/gh"},
	}}}
	fetchAsset = func(_ string, w io.Writer) error { _, err := w.Write(served); return err }
	t.Cleanup(func() { officialTools, fetchAsset = oldTools, oldFetch })
	dir, err := UserBinDir()
	if err != nil {
		t.Fatal(err)
	}
	return t.TempDir(), filepath.Join(dir, "gh")
}

func TestInstallOfficialInstallsAndUpgradesItsOwnFile(t *testing.T) {
	archive := targz(t, "pkg/bin/gh", tar.TypeReg, "one")
	home, dest := fakeRelease(t, archive, archive)
	for range 2 { // the second run replaces what the first one installed
		path, err := InstallOfficial("gh", home)
		if err != nil || path != dest {
			t.Fatalf("InstallOfficial = %q, %v", path, err)
		}
	}
	info, err := os.Stat(dest)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("stat = %v, %v", info, err)
	}
	left, _ := os.ReadDir(filepath.Dir(dest))
	if len(left) != 1 {
		t.Errorf("leftovers in the bin dir: %v", left)
	}
}

func TestCheckOneOfOwnInstallOffPathIsNotCalledMissing(t *testing.T) {
	archive := targz(t, "pkg/bin/gh", tar.TypeReg, "one")
	home, dest := fakeRelease(t, archive, archive)
	if _, err := InstallOfficial("gh", home); err != nil {
		t.Fatal(err)
	}
	withPath(t)
	res := CheckOne(&schema.CliDep{Binary: "gh"}, "r", home)
	if res.OK || res.ResolvedPath != dest || StateOf(res) != StateNotOnPath {
		t.Errorf("result = %+v", res)
	}
}

func TestInstallOfficialRefuses(t *testing.T) {
	good := targz(t, "pkg/bin/gh", tar.TypeReg, "one")
	link := targz(t, "pkg/bin/gh", tar.TypeSymlink, "")
	other := targz(t, "elsewhere/gh", tar.TypeReg, "one")
	for name, tc := range map[string]struct {
		served, pinned []byte
		want           string
	}{
		"checksum":  {[]byte("tampered"), good, "checksum mismatch"},
		"symlink":   {link, link, "not a regular file"},
		"no member": {other, other, "not found in the archive"},
	} {
		t.Run(name, func(t *testing.T) {
			home, dest := fakeRelease(t, tc.served, tc.pinned)
			if _, err := InstallOfficial("gh", home); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if _, err := os.Lstat(dest); !os.IsNotExist(err) {
				t.Errorf("an executable was written: %v", err)
			}
		})
	}
}

func TestInstallOfficialNeverOverwritesAForeignFile(t *testing.T) {
	archive := targz(t, "pkg/bin/gh", tar.TypeReg, "one")
	home, dest := fakeRelease(t, archive, archive)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte("mine"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallOfficial("gh", home); err == nil || !strings.Contains(err.Error(), "did not install it") {
		t.Fatalf("error = %v", err)
	}
	if body, _ := os.ReadFile(dest); string(body) != "mine" {
		t.Errorf("file was changed: %q", body)
	}
	// With the release unusable, the plan falls back to apt.
	withSystem(t, "linux")
	withPath(t, "apt-get")
	if plan, err := ResolvePlan(PlanRequest{Binary: "gh"}, home); err != nil || plan.Kind != KindApt {
		t.Errorf("plan = %+v, %v, want apt", plan, err)
	}
}

// An own older copy that PATH finds first would hide the one apt installs.
func TestResolvePlanNamesAnOwnCopyThatWouldHideApt(t *testing.T) {
	archive := targz(t, "pkg/bin/gh", tar.TypeReg, "one")
	home, dest := fakeRelease(t, archive, archive)
	stubTool(t, func() string { _ = os.MkdirAll(filepath.Dir(dest), 0o755); return filepath.Dir(dest) }(), "gh", "exit 0")
	withSystem(t, "linux")
	previous := lookPath
	lookPath = func(name string) (string, error) {
		switch name {
		case "gh":
			return dest, nil
		case "apt-get":
			return "/usr/bin/apt-get", nil
		}
		return "", os.ErrNotExist
	}
	t.Cleanup(func() { lookPath = previous })
	plan, err := ResolvePlan(PlanRequest{Binary: "gh"}, home)
	if err != nil || plan.Installable() || !strings.Contains(plan.Display, dest) {
		t.Errorf("plan = %+v, %v; want guidance naming %s", plan, err, dest)
	}
}

func TestResolvePlanPrefersTheOfficialReleaseOverApt(t *testing.T) {
	withArch(t, "arm64")
	withSystem(t, "linux")
	withPath(t, "apt-get")
	plan, err := ResolvePlan(PlanRequest{Binary: "glab"}, t.TempDir())
	if err != nil || plan.Kind != KindOfficial || !plan.Installable() {
		t.Errorf("plan = %+v, %v", plan, err)
	}
}

func TestDownloadRefusesOtherHosts(t *testing.T) {
	for _, url := range []string{"http://github.com/x", "https://example.com/x"} {
		if err := downloadHTTPS(url, io.Discard); err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("downloadHTTPS(%s) = %v", url, err)
		}
	}
}
