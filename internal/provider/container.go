package provider

// Verified container artifacts (odd/tasks/gateway-container-modes.md T2, L6):
// a host managed binary (the provider jinna cache) needs its linux sibling
// verified by the install.json receipt before a dockerized gateway may run
// it. Cross-target installs never execute the foreign binary: the version
// identity is the release tag and the trust anchors stay the SHA256SUMS
// archive digest and the recorded binary digest.

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ai-specs.dev/ai-specs/internal/schema"
)

// Mount is one read-only compose mount: the verified linux artifact (Source)
// mounted over the host binary path the gateway registration carries (Target).
type Mount struct {
	Source string
	Target string
}

// ContainerArtifact resolves the verified linux-<goarch> sibling of a managed
// host binary. hostCommand must be <CacheRoot>/<tag>/<os-arch>/<binary>; a
// PATH-resolved jinna or any other path is rejected naming the command. The
// linux sibling must exist with an install.json receipt holding status
// verified, this package's repository, target linux-<goarch>, release_tag
// equal to the host tag, and binary_sha256 equal to the file's digest. Every
// failure carries its own message.
func ContainerArtifact(hostCommand string, aiSpecsHome *string, goarch string) (string, error) {
	root := CacheRoot(aiSpecsHome)
	rel, err := filepath.Rel(root, hostCommand)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", &InstallError{Message: fmt.Sprintf(
			"container artifact: %q is not a managed provider binary under %s (expected <cache>/<tag>/<os-arch>/jinna)",
			hostCommand, root)}
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) != 3 {
		return "", &InstallError{Message: fmt.Sprintf(
			"container artifact: %q does not have the managed <tag>/<os-arch>/<binary> shape under %s",
			hostCommand, root)}
	}
	tag, hostTarget, file := parts[0], parts[1], parts[2]
	dash := strings.LastIndex(hostTarget, "-")
	if dash <= 0 || dash == len(hostTarget)-1 {
		return "", &InstallError{Message: fmt.Sprintf(
			"container artifact: %q has a malformed host target %q (expected <os>-<arch>)",
			hostCommand, hostTarget)}
	}
	if want := ExpectedBinaryName(hostTarget[:dash]); file != want {
		return "", &InstallError{Message: fmt.Sprintf(
			"container artifact: %q is not the managed %s for target %s", hostCommand, want, hostTarget)}
	}

	linux := ManagedBinaryPath(root, tag, "linux", goarch)
	if info, statErr := os.Stat(linux); statErr != nil || info.IsDir() {
		return "", &InstallError{Message: fmt.Sprintf(
			"container artifact missing: %s for host binary %s; run ai-specs gateway up to install the linux-%s artifact",
			linux, hostCommand, goarch)}
	}
	linuxDir := filepath.Dir(linux)
	receipt := readReceipt(linux)
	if len(receipt) == 0 {
		return "", &InstallError{Message: fmt.Sprintf(
			"container artifact %s has no install.json receipt; remove %s and rerun ai-specs gateway up",
			linux, linuxDir)}
	}
	fail := func(format string, args ...any) (string, error) {
		return "", &InstallError{Message: fmt.Sprintf(
			"container artifact %s receipt %s; remove %s and rerun ai-specs gateway up",
			linux, fmt.Sprintf(format, args...), linuxDir)}
	}
	if status, _ := receipt["status"].(string); status != "verified" {
		return fail("status %q is not \"verified\"", status)
	}
	if repository, _ := receipt["repository"].(string); repository != Repository {
		return fail("repository %q is not %q", repository, Repository)
	}
	if target, _ := receipt["target"].(string); target != "linux-"+goarch {
		return fail("target %q is not \"linux-%s\"", target, goarch)
	}
	if releaseTag, _ := receipt["release_tag"].(string); releaseTag != tag {
		return fail("release_tag %q does not match the host tag %q", releaseTag, tag)
	}
	digest, ok := receipt["binary_sha256"].(string)
	if !ok || digest == "" {
		return fail("has no binary_sha256")
	}
	sum, err := sha256File(linux)
	if err != nil {
		return fail("binary_sha256 cannot be checked (%v)", err)
	}
	if sum != digest {
		return fail("binary_sha256 %s does not match the artifact digest %s", digest, sum)
	}
	return linux, nil
}

// ContainerMounts lists every <tag>/<host os-arch>/jinna with a verified
// linux-<goarch> sibling (the same checks as ContainerArtifact), sorted.
func ContainerMounts(aiSpecsHome *string, goarch string) []Mount {
	goos, hostArch := DetectPlatform(nil, nil)
	if goos == "" || goarch == "" {
		return nil
	}
	root := CacheRoot(aiSpecsHome)
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var mounts []Mount
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		host := ManagedBinaryPath(root, entry.Name(), goos, hostArch)
		if info, statErr := os.Stat(host); statErr != nil || info.IsDir() {
			continue
		}
		linux, err := ContainerArtifact(host, aiSpecsHome, goarch)
		if err != nil {
			continue
		}
		mounts = append(mounts, Mount{Source: linux, Target: host})
	}
	sort.Slice(mounts, func(i, j int) bool {
		if mounts[i].Source != mounts[j].Source {
			return mounts[i].Source < mounts[j].Source
		}
		return mounts[i].Target < mounts[j].Target
	})
	return mounts
}

// InstallContainerArtifact installs the verified linux-<goarch> provider
// artifact of release tag (the host's own tag, never "latest", so the linux
// sibling always matches the host binary it is mounted over) into the managed
// cache. The fetched binary is never executed: the version runner reads the
// release tag out of the extracted archive root.
func InstallContainerArtifact(aiSpecsHome *string, goarch, tag string) (Resolution, error) {
	return installContainerArtifact(aiSpecsHome, goarch, tag, fetchBytes)
}

func installContainerArtifact(aiSpecsHome *string, goarch, tag string, fetch Fetcher) (Resolution, error) {
	dep := &schema.CliDep{
		Binary:        "jinna",
		Required:      true,
		InstallURL:    "https://github.com/parada1104/jinna-provider/releases",
		Installer:     "github-release",
		Repository:    Repository,
		ReleasePolicy: "latest-stable",
		MinVersion:    "0.1.0",
	}
	plan, err := BuildReleasePlanFor(dep, aiSpecsHome, "linux", goarch)
	if err != nil {
		return Resolution{}, err
	}
	pinned := func(rawurl string) ([]byte, error) {
		if rawurl == GithubAPIBase+"/releases/latest" {
			rawurl = GithubAPIBase + "/releases/tags/" + url.PathEscape(tag)
		}
		return fetch(rawurl)
	}
	resolution, err := InstallRelease(plan, pinned, containerVersionRunner)
	if err != nil {
		return Resolution{}, &InstallError{Message: fmt.Sprintf(
			"jinna %s linux-%s artifact could not be installed for the gateway container (%v); install a host jinna whose release ships linux-%s, or use runtime \"local\"",
			tag, goarch, err, goarch)}
	}
	return resolution, nil
}

// containerVersionRunner is the cross-target VersionRunner: the version
// identity is the release tag embedded in the extracted root directory name
// (jinna_<tag>_linux_<arch>), so a foreign binary is never executed.
func containerVersionRunner(path string) (string, error) {
	dir := filepath.Base(filepath.Dir(path))
	parts := strings.Split(dir, "_")
	if len(parts) < 2 || len(VersionTuple(parts[1])) == 0 {
		return "", &InstallError{Message: "provider version check returned no usable version"}
	}
	return joinVersion(VersionTuple(parts[1])), nil
}
