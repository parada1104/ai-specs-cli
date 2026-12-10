package provider

// Container artifacts (odd/tasks/gateway-container-modes.md S1,S3,S7, L6): a
// host managed binary (e.g. jinna) needs a verified linux sibling with an
// install.json receipt before a dockerized gateway may run it via a mount.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func ctrWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

// ctrReceipt writes the linux sibling's install.json: verified by default,
// with overrides applied (a nil value deletes the key).
func ctrReceipt(t *testing.T, linuxPath, tag, goarch, content string, overrides map[string]any) {
	t.Helper()
	receipt := map[string]any{
		"status":         "verified",
		"repository":     Repository,
		"release_tag":    tag,
		"target":         "linux-" + goarch,
		"binary_sha256":  digestOf([]byte(content)),
		"archive":        "jinna_" + tag + "_linux_" + goarch + ".tar.gz",
		"archive_sha256": strings.Repeat("0", 64),
	}
	for key, value := range overrides {
		if value == nil {
			delete(receipt, key)
		} else {
			receipt[key] = value
		}
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	ctrWrite(t, filepath.Join(filepath.Dir(linuxPath), "install.json"), string(raw))
}

// ctrSetup lays down host (darwin-arm64) and linux-arm64 siblings for tag.
// linuxMode: "none" (no linux), "bare" (linux without receipt), "verified".
func ctrSetup(t *testing.T, home, tag, linuxMode string) (host, linux string) {
	t.Helper()
	root := CacheRoot(&home)
	host = ManagedBinaryPath(root, tag, "darwin", "arm64")
	linux = ManagedBinaryPath(root, tag, "linux", "arm64")
	ctrWrite(t, host, "host-binary\n")
	if linuxMode == "none" {
		return host, linux
	}
	ctrWrite(t, linux, "linux-binary\n")
	if linuxMode == "verified" {
		ctrReceipt(t, linux, tag, "arm64", "linux-binary\n", nil)
	}
	return host, linux
}

func TestContainerArtifactVerified(t *testing.T) {
	home := t.TempDir()
	host, linux := ctrSetup(t, home, "v0.1.0", "verified")
	got, err := ContainerArtifact(host, &home, "arm64")
	if err != nil {
		t.Fatalf("ContainerArtifact: %v", err)
	}
	if got != linux {
		t.Fatalf("artifact = %q, want %q", got, linux)
	}
}

// A PATH-resolved or foreign jinna is not a managed cache path: the error
// names the command it was given.
func TestContainerArtifactRejectsNonManagedPaths(t *testing.T) {
	home := t.TempDir()
	for _, cmd := range []string{"jinna", "/usr/local/bin/jinna", "relative/jinna"} {
		_, err := ContainerArtifact(cmd, &home, "arm64")
		if err == nil || !strings.Contains(err.Error(), cmd) {
			t.Fatalf("%q: error = %v, want it naming the command", cmd, err)
		}
	}
	root := CacheRoot(&home)
	malformed := []string{
		filepath.Join(root, "v0.1.0", "jinna"),
		filepath.Join(root, "v0.1.0", "darwin-arm64", "notjinna"),
		filepath.Join(root, "v0.1.0", "darwin-arm64", "extra", "jinna"),
	}
	for _, cmd := range malformed {
		_, err := ContainerArtifact(cmd, &home, "arm64")
		if err == nil || !strings.Contains(err.Error(), cmd) {
			t.Fatalf("%q: error = %v, want it naming the command", cmd, err)
		}
	}
}

func TestContainerArtifactMissingLinux(t *testing.T) {
	home := t.TempDir()
	host, linux := ctrSetup(t, home, "v0.1.0", "none")
	_, err := ContainerArtifact(host, &home, "arm64")
	if err == nil {
		t.Fatal("missing linux artifact returned no error")
	}
	for _, sub := range []string{linux, "ai-specs gateway up"} {
		if !strings.Contains(err.Error(), sub) {
			t.Fatalf("error = %q, want %q", err.Error(), sub)
		}
	}
}

func TestContainerArtifactMissingReceipt(t *testing.T) {
	home := t.TempDir()
	host, linux := ctrSetup(t, home, "v0.1.0", "bare")
	_ = linux
	_, err := ContainerArtifact(host, &home, "arm64")
	if err == nil {
		t.Fatal("linux artifact without receipt returned no error")
	}
	for _, sub := range []string{"receipt", "remove", "ai-specs gateway up"} {
		if !strings.Contains(err.Error(), sub) {
			t.Fatalf("error = %q, want %q", err.Error(), sub)
		}
	}
}

func TestContainerArtifactReceiptFailures(t *testing.T) {
	cases := []struct {
		name      string
		overrides map[string]any
		want      []string
	}{
		{"status", map[string]any{"status": "pending"}, []string{"status", "pending"}},
		{"repository", map[string]any{"repository": "someone/else"}, []string{"repository"}},
		{"target", map[string]any{"target": "linux-amd64"}, []string{"target", "linux-amd64"}},
		{"release tag", map[string]any{"release_tag": "v9.9.9"}, []string{"release_tag", "v9.9.9"}},
		{"digest mismatch", map[string]any{"binary_sha256": strings.Repeat("0", 64)}, []string{"binary_sha256"}},
		{"digest missing", map[string]any{"binary_sha256": nil}, []string{"binary_sha256"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			host, linux := ctrSetup(t, home, "v0.1.0", "bare")
			ctrReceipt(t, linux, "v0.1.0", "arm64", "linux-binary\n", tc.overrides)
			_, err := ContainerArtifact(host, &home, "arm64")
			if err == nil {
				t.Fatal("bad receipt returned no error")
			}
			for _, sub := range tc.want {
				if !strings.Contains(err.Error(), sub) {
					t.Fatalf("error = %q, want %q", err.Error(), sub)
				}
			}
			if !strings.Contains(err.Error(), "ai-specs gateway up") {
				t.Fatalf("error = %q, want the remedy", err.Error())
			}
		})
	}
}

func TestContainerMountsVerifiedOnlySorted(t *testing.T) {
	goos, goarch := DetectPlatform(nil, nil)
	if goos == "" {
		t.Skipf("unsupported host platform %q/%q", goos, goarch)
	}
	home := t.TempDir()
	root := CacheRoot(&home)
	mk := func(tag, linuxMode string) (string, string) {
		host := ManagedBinaryPath(root, tag, goos, goarch)
		linux := ManagedBinaryPath(root, tag, "linux", "arm64")
		ctrWrite(t, host, "host-binary\n")
		if linuxMode != "none" {
			ctrWrite(t, linux, "linux-binary\n")
		}
		if linuxMode == "verified" {
			ctrReceipt(t, linux, tag, "arm64", "linux-binary\n", nil)
		}
		return host, linux
	}
	hostB, linuxB := mk("v0.2.0", "verified")
	hostA, linuxA := mk("v0.1.0", "verified")
	mk("v0.3.0", "bare") // unverified: excluded
	mk("v0.4.0", "none") // no linux sibling: excluded

	mounts := ContainerMounts(&home, "arm64")
	want := []Mount{
		{Source: linuxA, Target: hostA},
		{Source: linuxB, Target: hostB},
	}
	if len(mounts) != len(want) {
		t.Fatalf("mounts = %+v, want %+v", mounts, want)
	}
	for i := range want {
		if mounts[i] != want[i] {
			t.Fatalf("mounts[%d] = %+v, want %+v (all: %+v)", i, mounts[i], want[i], mounts)
		}
	}
	if got := ContainerMounts(&home, "arm64"); len(got) != 2 {
		t.Fatalf("regenerated mounts = %+v, want the same 2", got)
	}
	empty := t.TempDir()
	if got := ContainerMounts(&empty, "arm64"); len(got) != 0 {
		t.Fatalf("empty home mounts = %+v, want none", got)
	}
}

// Cross-target install: a linux plan built on any host installs through the
// verified path and records a verified linux receipt without executing the
// (foreign) binary — the version identity is the release tag.
func TestInstallContainerReleaseCrossTargetNoExecute(t *testing.T) {
	home := t.TempDir()
	plan, err := BuildReleasePlanFor(providerDep(), &home, "linux", "arm64")
	if err != nil {
		t.Fatalf("BuildReleasePlanFor: %v", err)
	}
	fixture := newInstallFixture(t, "linux", "arm64")
	archiveName := stageArchiveName("linux", "arm64")
	root := trimArchiveSuffix(archiveName)
	marker := filepath.Join(t.TempDir(), "executed")
	script := []byte("#!/bin/sh\ntouch " + marker + "\necho v1.2.3\n")
	members := stageRequiredMembers(root, "jinna")
	for i := range members {
		if members[i].name == root+"/jinna" {
			members[i].data = script
		}
	}
	archive := buildTarGz(t, members)
	fixture.payloads[fixture.archiveURL] = archive
	sumsURL := "https://github.com/" + Repository + "/releases/download/" + stageTag + "/SHA256SUMS"
	fixture.payloads[sumsURL] = []byte(digestOf(archive) + "  " + archiveName + "\n")

	resolution, err := InstallRelease(plan, fixture.fetch(t), containerVersionRunner)
	if err != nil {
		t.Fatalf("InstallRelease cross-target: %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("foreign binary was executed (marker stat err = %v)", err)
	}
	targetDir := filepath.Join(plan.CacheRoot, stageTag, "linux-arm64")
	wantPath := filepath.Join(targetDir, "jinna")
	if resolution.Path == nil || *resolution.Path != wantPath {
		t.Fatalf("resolution path = %v, want %q", resolution.Path, wantPath)
	}
	raw, err := os.ReadFile(filepath.Join(targetDir, "install.json"))
	if err != nil {
		t.Fatal(err)
	}
	var receipt map[string]any
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"status":         "verified",
		"repository":     Repository,
		"release_tag":    stageTag,
		"target":         "linux-arm64",
		"binary_sha256":  digestOf(script),
		"archive_sha256": digestOf(archive),
	}
	for key, value := range want {
		if receipt[key] != value {
			t.Fatalf("receipt[%q] = %v, want %v", key, receipt[key], value)
		}
	}
}

// The container install asks GitHub for the host's own tag, never for
// /releases/latest, so the linux sibling always matches the host binary.
func TestInstallContainerArtifactPinsTheHostTag(t *testing.T) {
	home := t.TempDir()
	fixture := newInstallFixture(t, "linux", "arm64")
	archiveName := stageArchiveName("linux", "arm64")
	archive := buildTarGz(t, stageRequiredMembers(trimArchiveSuffix(archiveName), "jinna"))
	fixture.payloads[fixture.archiveURL] = archive
	sumsURL := "https://github.com/" + Repository + "/releases/download/" + stageTag + "/SHA256SUMS"
	fixture.payloads[sumsURL] = []byte(digestOf(archive) + "  " + archiveName + "\n")
	latest := GithubAPIBase + "/releases/latest"
	fixture.payloads[GithubAPIBase+"/releases/tags/"+stageTag] = fixture.payloads[latest]
	base := fixture.fetch(t)
	fetch := func(rawurl string) ([]byte, error) {
		if rawurl == latest {
			t.Fatalf("container install fetched %s instead of the host tag", latest)
		}
		return base(rawurl)
	}
	if _, err := installContainerArtifact(&home, "arm64", stageTag, fetch); err != nil {
		t.Fatalf("installContainerArtifact: %v", err)
	}
	if _, err := ContainerArtifact(ManagedBinaryPath(CacheRoot(&home), stageTag, "darwin", "arm64"), &home, "arm64"); err != nil {
		t.Fatalf("installed sibling is not a verified container artifact: %v", err)
	}
}

// A failed container install names the tag, the target and the next step
// instead of passing a bare download error through.
func TestInstallContainerArtifactFailureNamesTagAndTarget(t *testing.T) {
	home := t.TempDir()
	fetch := func(string) ([]byte, error) {
		return nil, &InstallError{Message: "provider download failed: HTTP Error 404: Not Found"}
	}
	_, err := installContainerArtifact(&home, "arm64", "v0.0.9", fetch)
	want := "jinna v0.0.9 linux-arm64 artifact could not be installed for the gateway container (provider download failed: HTTP Error 404: Not Found); install a host jinna whose release ships linux-arm64, or use runtime \"local\""
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
}
