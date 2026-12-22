package sync

// Pinned dep sources are immutable, so one download per CLI home serves every
// skill, project and later sync. A source that follows a branch is never cached.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"ai-specs.dev/ai-specs/internal/projectcache"
)

var vendorFullShaRE = regexp.MustCompile(`^[0-9a-f]{40}$`)

// vendorSourceTree returns the source tree for dep and a cleanup for it. A
// commit-pinned source comes from the shared cache; anything else, the offline
// test fixture included, is cloned into a temporary directory.
func vendorSourceTree(dep vendorDepSpec, cliHome string, stderr io.Writer) (string, func(), error) {
	home := projectcache.AISpecsHome(cliHome)
	if home != "" && vendorFullShaRE.MatchString(dep.ref) && resolveVendorCloneSource(dep.source) == dep.source {
		dir, err := pinnedVendorSource(home, dep, stderr)
		return dir, func() {}, err
	}
	tmp, err := os.MkdirTemp("", "ai-specs-vendor-")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { os.RemoveAll(tmp) }
	if err := cloneVendorSource(dep.source, tmp, dep.ref, stderr); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return tmp, cleanup, nil
}

// pinnedVendorSource downloads dep's source at its commit unless the cache has
// it. The tree is renamed into place only once complete, so an interrupted
// download never leaves an entry a later sync would trust.
func pinnedVendorSource(home string, dep vendorDepSpec, stderr io.Writer) (string, error) {
	sum := sha256.Sum256([]byte(dep.source))
	parent := filepath.Join(home, "cache", "vendor")
	dir := filepath.Join(parent, hex.EncodeToString(sum[:6])+"-"+dep.ref)
	if err := homeWriteGuard(home, dir, true); err != nil {
		return "", err
	}
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir, nil
	}
	if err := os.MkdirAll(parent, 0o777); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(parent, ".tmp-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	if err := cloneVendorSource(dep.source, tmp, dep.ref, stderr); err != nil {
		return "", fmt.Errorf("%s: cannot download %s at %s (the first sync needs network; later ones use the copy in %s): %w",
			dep.id, dep.source, dep.ref, parent, err)
	}
	if err := os.RemoveAll(filepath.Join(tmp, ".git")); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dir); err != nil {
		// Another project's sync may have published the same commit meanwhile.
		if info, statErr := os.Stat(dir); statErr != nil || !info.IsDir() {
			return "", err
		}
	}
	return dir, nil
}
