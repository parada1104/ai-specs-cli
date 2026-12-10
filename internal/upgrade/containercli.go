package upgrade

// Verified linux CLI artifact for the dockerized gateway
// (odd/tasks/gateway-vault-mount.md T1, S1/S3; L3): a stdio server whose
// command is the bare `ai-specs` (the vault-canonical recipe's
// `ai-specs mcp vault-fs`) cannot run inside the MetaMCP image, so the
// container mounts the linux build of THIS CLI version over
// /usr/local/bin/ai-specs. The artifact is the release asset
// `ai-specs-linux-<arch>` of the version in <home>/VERSION, cached at
// <home>/cache/bin/ai-specs/<version>/linux-<arch>/ai-specs and verified by
// sha256 against the installed trust root <home>/bin/SHA256SUMS (whose header
// names its version; a header/VERSION mismatch refuses before any download).
//
// This file lives in upgrade (which imports neither sync nor gateway) so both
// sync (hold checks) and gateway (install + compose) can use it without an
// import cycle; the download itself reuses Acquire, like the jinna container
// artifact reuses the provider installer.

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// ContainerCLIPath is the cached linux artifact path for the running CLI
// version (<home>/VERSION) and container arch.
func ContainerCLIPath(home, goarch string) (string, error) {
	version := readVersion(home)
	if version == "" {
		return "", fmt.Errorf("managed CLI artifact: %s names no CLI version, so the linux artifact version is unknown; run ai-specs gateway up from an installed CLI home", filepath.Join(home, "VERSION"))
	}
	return containerCLIPath(home, version, goarch), nil
}

func containerCLIPath(home, version, goarch string) string {
	return filepath.Join(home, "cache", "bin", "ai-specs", version, "linux-"+goarch, "ai-specs")
}

// trustRootHeaderVersion reads the version the SHA256SUMS header names
// ("... release assets (v0.32.0)."), or "" when no header line carries one.
func trustRootHeaderVersion(text string) string {
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, "#") {
			continue
		}
		i := strings.Index(line, "(v")
		if i < 0 {
			continue
		}
		rest := line[i+2:]
		if j := strings.Index(rest, ")"); j > 0 {
			return rest[:j]
		}
	}
	return ""
}

// loadContainerCLI reads the running version and the installed trust root,
// refusing when the trust root header version differs from <home>/VERSION or
// the root carries no digest for the linux asset.
func loadContainerCLI(home, goarch string) (version, asset string, root TrustRoot, err error) {
	version = readVersion(home)
	asset = AssetName("linux", goarch)
	if version == "" {
		return "", asset, nil, fmt.Errorf("managed CLI artifact %s: %s names no CLI version, so the linux artifact version is unknown; run ai-specs gateway up from an installed CLI home", asset, filepath.Join(home, "VERSION"))
	}
	trustPath := filepath.Join(home, "bin", "SHA256SUMS")
	data, err := os.ReadFile(trustPath)
	if err != nil {
		return version, asset, nil, fmt.Errorf("managed CLI artifact %s (version %s): cannot read the trust root %s: %w", asset, version, trustPath, err)
	}
	header := trustRootHeaderVersion(string(data))
	if header == "" {
		return version, asset, nil, fmt.Errorf("managed CLI artifact %s (version %s): the trust root %s names no version in its header; refusing to trust it", asset, version, trustPath)
	}
	if header != version {
		return version, asset, nil, fmt.Errorf("managed CLI artifact %s (version %s): the trust root %s header version v%s differs from VERSION %s; refusing", asset, version, trustPath, header, version)
	}
	root = ParseTrustRoot(string(data))
	if _, ok := root[asset]; !ok {
		return version, asset, nil, fmt.Errorf("managed CLI artifact %s (version %s): no committed digest for %s in the trust root %s", asset, version, asset, trustPath)
	}
	return version, asset, root, nil
}

// ContainerCLIArtifact returns the cached linux CLI artifact path when it
// exists and its sha256 matches the installed trust root entry
// `ai-specs-linux-<arch>`. Every failure names the artifact and the version.
func ContainerCLIArtifact(home, goarch string) (string, error) {
	version, asset, root, err := loadContainerCLI(home, goarch)
	if err != nil {
		return "", err
	}
	path := containerCLIPath(home, version, goarch)
	if info, statErr := os.Stat(path); statErr != nil || info.IsDir() {
		return "", fmt.Errorf("managed CLI artifact %s (version %s) is missing at %s; run ai-specs gateway up to install the verified linux-%s artifact", asset, version, path, goarch)
	}
	sum, err := Sha256File(path)
	if err != nil {
		return "", fmt.Errorf("managed CLI artifact %s (version %s) at %s cannot be verified (%v); remove %s and rerun ai-specs gateway up", asset, version, path, err, filepath.Dir(path))
	}
	if want := root[asset]; !strings.EqualFold(sum, want) {
		return "", fmt.Errorf("managed CLI artifact %s (version %s) at %s has digest %s, want %s from %s; remove %s and rerun ai-specs gateway up", asset, version, path, sum, want, filepath.Join(home, "bin", "SHA256SUMS"), filepath.Dir(path))
	}
	return path, nil
}

// EnsureContainerCLI returns the verified cached linux CLI artifact,
// installing it from the official release when absent (downloaded via Acquire
// and verified against the trust root before it lands). An existing but
// unverified artifact refuses — it is never silently overwritten, the same
// pattern as the jinna linux sibling. baseURL "" means the release download
// URL of the running version.
func EnsureContainerCLI(home, goarch string, client *http.Client, baseURL string) (string, error) {
	version, asset, root, err := loadContainerCLI(home, goarch)
	if err != nil {
		return "", err
	}
	path := containerCLIPath(home, version, goarch)
	if _, statErr := os.Stat(path); statErr == nil {
		if _, verr := ContainerCLIArtifact(home, goarch); verr != nil {
			return "", verr
		}
		return path, nil
	}
	if baseURL == "" {
		baseURL = releaseBaseURL(Env{}, version)
	}
	if _, err := Acquire(AcquireOptions{
		TrustRoot: root,
		BaseURL:   baseURL,
		Asset:     asset,
		Target:    path,
		HTTP:      client,
		GOOS:      "linux",
	}); err != nil {
		// A failed install leaves nothing behind: Acquire already removed
		// its temp file, so drop the cache directories it created when
		// they are still empty (os.Remove no-ops on a non-empty dir).
		for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
			if err := os.Remove(dir); err != nil {
				break
			}
			if filepath.Base(dir) == "ai-specs" {
				break
			}
		}
		return "", fmt.Errorf("managed CLI artifact %s (version %s) could not be installed from %s: %w", asset, version, baseURL, err)
	}
	return path, nil
}
