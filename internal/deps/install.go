package deps

// The official-release installer for gh, glab, jq and engram on Linux without brew: a
// pinned version and SHA-256 per architecture, downloaded over HTTPS into the
// user's ~/.local/bin, never with sudo and never over a file ai-specs did not
// put there.

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"
)

type officialAsset struct {
	URL    string
	SHA256 string
	// Member is the binary's path inside the .tar.gz; empty means the asset is
	// the binary itself.
	Member string
}

type officialTool struct {
	Version string
	Assets  map[string]officialAsset // by GOARCH
}

// officialTools pins what is installed. To bump a version, take both digests
// from the release's checksum file and check them against the downloaded assets.
var officialTools = map[string]officialTool{
	"gh": {Version: "2.108.0", Assets: map[string]officialAsset{
		"amd64": {
			URL:    "https://github.com/cli/cli/releases/download/v2.108.0/gh_2.108.0_linux_amd64.tar.gz",
			SHA256: "09e70fd99387e52be0194131aafbac111d3404970ccc0a936f77654bba5f691e",
			Member: "gh_2.108.0_linux_amd64/bin/gh",
		},
		"arm64": {
			URL:    "https://github.com/cli/cli/releases/download/v2.108.0/gh_2.108.0_linux_arm64.tar.gz",
			SHA256: "46bb1b078dc84ce817b6a14dc1eeb3e1d7c7e6c16f61a84b73ed8a2f4466df02",
			Member: "gh_2.108.0_linux_arm64/bin/gh",
		},
	}},
	"glab": {Version: "1.141.0", Assets: map[string]officialAsset{
		"amd64": {
			URL:    "https://gitlab.com/gitlab-org/cli/-/releases/v1.141.0/downloads/glab_1.141.0_linux_amd64.tar.gz",
			SHA256: "0147da1669cc0833533cc31d444294a9cac14577637eb181a327383c7a063893",
			Member: "bin/glab",
		},
		"arm64": {
			URL:    "https://gitlab.com/gitlab-org/cli/-/releases/v1.141.0/downloads/glab_1.141.0_linux_arm64.tar.gz",
			SHA256: "0ecd71faac5a744fbf0abd35224d2bda3a008f6211effd7190020c1f461d0e5e",
			Member: "bin/glab",
		},
	}},
	"jq": {Version: "1.8.2", Assets: map[string]officialAsset{
		"amd64": {
			URL:    "https://github.com/jqlang/jq/releases/download/jq-1.8.2/jq-linux-amd64",
			SHA256: "b1c22172dd303f3be49e935aa56aa48a8b7a46e0bc838b4997d3bb451495870f",
		},
		"arm64": {
			URL:    "https://github.com/jqlang/jq/releases/download/jq-1.8.2/jq-linux-arm64",
			SHA256: "8b85c817833814ddca00a144c33705546355afccf0cf39b188f3cdb48b852309",
		},
	}},
	"engram": {Version: "3.9.0", Assets: map[string]officialAsset{
		"amd64": {
			URL:    "https://github.com/Gentleman-Programming/engram/releases/download/v3.9.0/engram_3.9.0_linux_amd64.tar.gz",
			SHA256: "aaea383d0c99e7c134718c79326c748891672d1387b6e42c1e429ed00aa3eb98",
			Member: "engram",
		},
		"arm64": {
			URL:    "https://github.com/Gentleman-Programming/engram/releases/download/v3.9.0/engram_3.9.0_linux_arm64.tar.gz",
			SHA256: "dd22b881e94f06285081b69ee9ea4d9f3a4655d23353b3879de614cbf1b2c68a",
			Member: "engram",
		},
	}},
}

// downloadHosts are the hosts the pinned releases are served from, redirects
// included.
var downloadHosts = []string{"github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "gitlab.com"}

const (
	downloadTimeout  = 5 * time.Minute
	maxDownloadBytes = 100 << 20
	maxBinaryBytes   = 200 << 20
)

// hostArch is scripted by tests like hostSystem.
var hostArch = runtime.GOARCH

// fetchAsset writes the body of an https URL to w; a variable so tests never
// touch the network.
var fetchAsset = downloadHTTPS

func allowedDownload(scheme, host string) error {
	if scheme != "https" || !slices.Contains(downloadHosts, host) {
		return fmt.Errorf("refusing to download from %s://%s", scheme, host)
	}
	return nil
}

func downloadHTTPS(url string, w io.Writer) error {
	client := &http.Client{
		Timeout: downloadTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return allowedDownload(req.URL.Scheme, req.URL.Host)
		},
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if err := allowedDownload(req.URL.Scheme, req.URL.Host); err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: %s", resp.Status)
	}
	return copyCapped(w, resp.Body, maxDownloadBytes)
}

func copyCapped(w io.Writer, r io.Reader, limit int64) error {
	n, err := io.Copy(w, io.LimitReader(r, limit+1))
	if err == nil && n > limit {
		err = fmt.Errorf("more than %d bytes", limit)
	}
	return err
}

// UserBinDir is where install.sh puts its entrypoint too.
func UserBinDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "bin"), nil
}

// OnPath reports whether dir is one of PATH's entries.
func OnPath(dir string) bool {
	return slices.ContainsFunc(filepath.SplitList(os.Getenv("PATH")), func(entry string) bool {
		return filepath.Clean(entry) == dir
	})
}

type receipt struct {
	Tools map[string]receiptEntry `json:"tools"`
}

type receiptEntry struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// receiptPath lives under the install's ignored cache/ tree.
func receiptPath(home string) string {
	return filepath.Join(home, "cache", "bin", "host-tools.json")
}

func readReceipt(home string) receipt {
	rec := receipt{}
	if raw, err := os.ReadFile(receiptPath(home)); err == nil {
		_ = json.Unmarshal(raw, &rec) // unreadable receipt: ai-specs owns nothing
	}
	if rec.Tools == nil {
		rec.Tools = map[string]receiptEntry{}
	}
	return rec
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// ownedOrAbsent reports whether dest may be written: nothing is there, or it is
// byte for byte what ai-specs installed.
func ownedOrAbsent(binary, dest, home string) (exists, ok bool) {
	if _, err := os.Lstat(dest); err != nil {
		return false, errors.Is(err, fs.ErrNotExist)
	}
	entry := readReceipt(home).Tools[binary]
	sum, err := fileSHA256(dest)
	return true, err == nil && entry.Path == dest && entry.SHA256 == sum
}

const offPathDetail = " is installed but its directory is not on PATH"

// installedOffPath is where ai-specs installed binary when PATH does not reach
// it, "" otherwise.
func installedOffPath(binary, home string) string {
	entry, ok := readReceipt(home).Tools[binary]
	if !ok || OnPath(filepath.Dir(entry.Path)) {
		return ""
	}
	if _, err := os.Stat(entry.Path); err != nil {
		return ""
	}
	return entry.Path
}

// PathAdvice is the line that puts dir on PATH.
func PathAdvice(dir string) string {
	return "add this line to your shell profile: export PATH=\"" + dir + ":$PATH\""
}

// officialPossible reports whether the pinned release can be installed here.
func officialPossible(binary, home string) bool {
	if _, ok := officialTools[binary].Assets[hostArch]; !ok || home == "" {
		return false
	}
	dir, err := UserBinDir()
	if err != nil {
		return false
	}
	_, ok := ownedOrAbsent(binary, filepath.Join(dir, binary), home)
	return ok
}

func officialPlan(req PlanRequest) Plan {
	dir, _ := UserBinDir()
	return Plan{
		Binary:      req.Binary,
		Command:     []string{},
		Display:     "official release " + officialTools[req.Binary].Version + ", SHA-256 checked, into " + dir,
		GuidanceURL: req.InstallURL,
		Kind:        KindOfficial,
	}
}

// InstallOfficial downloads, verifies and installs the pinned release of binary
// and returns where it put it.
func InstallOfficial(binary, home string) (string, error) {
	asset, ok := officialTools[binary].Assets[hostArch]
	if !ok || home == "" {
		return "", fmt.Errorf("no official release of %s for linux/%s", binary, hostArch)
	}
	dir, err := UserBinDir()
	if err != nil {
		return "", err
	}
	dest := filepath.Join(dir, binary)
	refused := fmt.Errorf("%s exists and ai-specs did not install it; remove it or upgrade it yourself", dest)
	exists, ok := ownedOrAbsent(binary, dest, home)
	if !ok {
		return "", refused
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	work, err := os.MkdirTemp(dir, ".ai-specs-"+binary+"-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)

	download := filepath.Join(work, "download")
	sum, err := fetchToFile(asset.URL, download)
	if err != nil {
		return "", err
	}
	if sum != asset.SHA256 {
		return "", fmt.Errorf("checksum mismatch for %s: expected %s, got %s", asset.URL, asset.SHA256, sum)
	}
	staged := download
	if asset.Member != "" {
		staged = filepath.Join(work, binary)
		if err := extractMember(download, asset.Member, staged); err != nil {
			return "", err
		}
	}
	if err := os.Chmod(staged, 0o755); err != nil {
		return "", err
	}
	installed, err := fileSHA256(staged)
	if err != nil {
		return "", err
	}
	if exists {
		err = os.Rename(staged, dest)
	} else if err = os.Link(staged, dest); errors.Is(err, fs.ErrExist) { // never clobber
		err = refused
	} else if err != nil { // no hard links on this filesystem
		err = os.Rename(staged, dest)
	}
	if err != nil {
		return "", err
	}
	return dest, writeReceipt(home, binary, receiptEntry{Path: dest, Version: officialTools[binary].Version, SHA256: installed})
}

func fetchToFile(url, path string) (string, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	err = fetchAsset(url, io.MultiWriter(f, sum))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return hex.EncodeToString(sum.Sum(nil)), err
}

// extractMember writes the one expected regular file of a .tar.gz to dest; no
// other entry ever reaches the disk.
func extractMember(archive, member, dest string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	for reader := tar.NewReader(gz); ; {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%s not found in the archive", member)
		}
		if err != nil {
			return err
		}
		if filepath.Clean(header.Name) != member {
			continue
		}
		if header.Typeflag != tar.TypeReg {
			return fmt.Errorf("%s is not a regular file in the archive", member)
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		err = copyCapped(out, reader, maxBinaryBytes)
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
		return err
	}
}

func writeReceipt(home, binary string, entry receiptEntry) error {
	rec := readReceipt(home)
	rec.Tools[binary] = entry
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	path := receiptPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
