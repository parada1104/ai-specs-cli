package upgrade

// Managed CLI container artifact (odd/tasks/gateway-vault-mount.md T1, S1/S3):
// the verified linux-<arch> ai-specs of the running CLI version, cached under
// <home>/cache/bin/ai-specs/<version>/linux-<arch>/ai-specs and verified by
// sha256 against the installed trust root <home>/bin/SHA256SUMS.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

const cliArtifactVersion = "0.32.0"

var cliArtifactPayload = []byte("linux-cli-binary\n")

// cliHomeFixture lays down VERSION + bin/SHA256SUMS (header naming
// headerVersion, digest of trustPayload for ai-specs-linux-arm64) and, when
// cached is non-nil, the cached artifact bytes. Returns home and artifact path.
func cliHomeFixture(t *testing.T, version, headerVersion string, trustPayload, cached []byte) (string, string) {
	t.Helper()
	home := t.TempDir()
	asset := AssetName("linux", "arm64")
	sums := "# Expected SHA-256 digests of the published ai-specs release assets (v" + headerVersion + ").\n" +
		testSHA256(trustPayload) + "  " + asset + "\n"
	if err := os.MkdirAll(filepath.Join(home, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(home, "VERSION"), version+"\n", 0o644)
	mustWrite(t, filepath.Join(home, "bin", "SHA256SUMS"), sums, 0o644)
	path := filepath.Join(home, "cache", "bin", "ai-specs", version, "linux-arm64", "ai-specs")
	if cached != nil {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		mustWrite(t, path, string(cached), 0o755)
	}
	return home, path
}

func TestContainerCLIArtifactVerifiesCachedPath(t *testing.T) {
	home, path := cliHomeFixture(t, cliArtifactVersion, cliArtifactVersion, cliArtifactPayload, cliArtifactPayload)
	got, err := ContainerCLIArtifact(home, "arm64")
	if err != nil {
		t.Fatalf("ContainerCLIArtifact: %v", err)
	}
	if got != path {
		t.Fatalf("path = %q, want %q", got, path)
	}
}

func TestContainerCLIArtifactMissingNamesArtifactAndVersion(t *testing.T) {
	home, path := cliHomeFixture(t, cliArtifactVersion, cliArtifactVersion, cliArtifactPayload, nil)
	_, err := ContainerCLIArtifact(home, "arm64")
	if err == nil {
		t.Fatal("missing artifact verified, want refusal")
	}
	for _, want := range []string{"ai-specs-linux-arm64", cliArtifactVersion, path} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q lacks %q", err, want)
		}
	}
}

func TestContainerCLIUnverifiedCachedRefusedAndLeftUntouched(t *testing.T) {
	home, path := cliHomeFixture(t, cliArtifactVersion, cliArtifactVersion, cliArtifactPayload, []byte("tampered\n"))
	for _, call := range []func() error{
		func() error { _, err := ContainerCLIArtifact(home, "arm64"); return err },
		func() error { _, err := EnsureContainerCLI(home, "arm64", nil, "http://127.0.0.1:1"); return err },
	} {
		err := call()
		if err == nil {
			t.Fatal("unverified cached artifact accepted, want refusal")
		}
		for _, want := range []string{"ai-specs-linux-arm64", cliArtifactVersion, path} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("error %q lacks %q", err, want)
			}
		}
	}
	if got := mustRead(t, path); got != "tampered\n" {
		t.Fatalf("unverified artifact was overwritten: %q", got)
	}
}

func TestEnsureContainerCLIDownloadsVerifiedArtifact(t *testing.T) {
	home, path := cliHomeFixture(t, cliArtifactVersion, cliArtifactVersion, cliArtifactPayload, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ai-specs-linux-arm64" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(cliArtifactPayload)
	}))
	defer srv.Close()
	got, err := EnsureContainerCLI(home, "arm64", srv.Client(), srv.URL)
	if err != nil {
		t.Fatalf("EnsureContainerCLI: %v", err)
	}
	if got != path {
		t.Fatalf("path = %q, want %q", got, path)
	}
	if got := mustRead(t, path); got != string(cliArtifactPayload) {
		t.Fatalf("installed bytes = %q, want the payload", got)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %v, want 0755", fi.Mode().Perm())
	}
	assertNoDownloadLeftovers(t, filepath.Dir(path))
}

func TestEnsureContainerCLIDownloadTamperedRefused(t *testing.T) {
	home, path := cliHomeFixture(t, cliArtifactVersion, cliArtifactVersion, cliArtifactPayload, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("tampered\n"))
	}))
	defer srv.Close()
	_, err := EnsureContainerCLI(home, "arm64", srv.Client(), srv.URL)
	if err == nil {
		t.Fatal("tampered download installed, want refusal")
	}
	for _, want := range []string{"ai-specs-linux-arm64", cliArtifactVersion} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q lacks %q", err, want)
		}
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("tampered artifact left at %s (stat err = %v)", path, statErr)
	}
}

func TestEnsureContainerCLIDownloadHTTPErrorRefused(t *testing.T) {
	home, path := cliHomeFixture(t, cliArtifactVersion, cliArtifactVersion, cliArtifactPayload, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()
	_, err := EnsureContainerCLI(home, "arm64", srv.Client(), srv.URL)
	if err == nil {
		t.Fatal("HTTP 404 download accepted, want refusal")
	}
	for _, want := range []string{"ai-specs-linux-arm64", cliArtifactVersion} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q lacks %q", err, want)
		}
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("artifact left after failed download (stat err = %v)", statErr)
	}
}

func TestContainerCLIHeaderVersionMismatchRefusedWithoutDownload(t *testing.T) {
	home, _ := cliHomeFixture(t, cliArtifactVersion, "0.31.0", cliArtifactPayload, cliArtifactPayload)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write(cliArtifactPayload)
	}))
	defer srv.Close()
	if _, err := ContainerCLIArtifact(home, "arm64"); err == nil ||
		!strings.Contains(err.Error(), "0.31.0") || !strings.Contains(err.Error(), cliArtifactVersion) {
		t.Fatalf("ContainerCLIArtifact error = %v, want a header/version mismatch naming both", err)
	}
	if _, err := EnsureContainerCLI(home, "arm64", srv.Client(), srv.URL); err == nil ||
		!strings.Contains(err.Error(), "0.31.0") || !strings.Contains(err.Error(), cliArtifactVersion) {
		t.Fatalf("EnsureContainerCLI error = %v, want a header/version mismatch naming both", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("download attempted despite the trust root mismatch")
	}
}

func TestEnsureContainerCLIExistingVerifiedSkipsDownload(t *testing.T) {
	home, path := cliHomeFixture(t, cliArtifactVersion, cliArtifactVersion, cliArtifactPayload, cliArtifactPayload)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("other\n"))
	}))
	defer srv.Close()
	got, err := EnsureContainerCLI(home, "arm64", srv.Client(), srv.URL)
	if err != nil {
		t.Fatalf("EnsureContainerCLI: %v", err)
	}
	if got != path || hits.Load() != 0 {
		t.Fatalf("path=%q hits=%d, want the cached path and no download", got, hits.Load())
	}
}

// A dev version has no release asset: the 404 refuses naming the artifact
// and version, installs nothing, and leaves no empty cache directories.
func TestEnsureContainerCLIDevVersion404LeavesNoFileOrDirs(t *testing.T) {
	home, path := cliHomeFixture(t, "0.0.0-dev", "0.0.0-dev", cliArtifactPayload, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()
	_, err := EnsureContainerCLI(home, "arm64", srv.Client(), srv.URL)
	if err == nil {
		t.Fatal("dev-version 404 download accepted, want refusal")
	}
	for _, want := range []string{"ai-specs-linux-arm64", "0.0.0-dev"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q lacks %q", err, want)
		}
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("artifact file left behind (stat err = %v)", statErr)
	}
	if _, statErr := os.Stat(filepath.Dir(path)); !os.IsNotExist(statErr) {
		t.Fatalf("empty linux-arm64 dir left behind at %s (stat err = %v)", filepath.Dir(path), statErr)
	}
	if _, statErr := os.Stat(filepath.Dir(filepath.Dir(path))); !os.IsNotExist(statErr) {
		t.Fatalf("empty version dir left behind at %s (stat err = %v)", filepath.Dir(filepath.Dir(path)), statErr)
	}
}

// A verified cached artifact keeps its executable mode when returned.
func TestContainerCLIArtifactCachedMode0755(t *testing.T) {
	home, path := cliHomeFixture(t, cliArtifactVersion, cliArtifactVersion, cliArtifactPayload, cliArtifactPayload)
	got, err := ContainerCLIArtifact(home, "arm64")
	if err != nil {
		t.Fatalf("ContainerCLIArtifact: %v", err)
	}
	if got != path {
		t.Fatalf("path = %q, want %q", got, path)
	}
	fi, err := os.Stat(got)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o755 {
		t.Fatalf("cached artifact mode = %v, want 0755", fi.Mode().Perm())
	}
}

// A mismatched cached artifact is never returned and never downloaded over,
// even when the server would serve bytes matching the trust root.
func TestEnsureContainerCLICachedMismatchNeverReturnedNoDownload(t *testing.T) {
	home, path := cliHomeFixture(t, cliArtifactVersion, cliArtifactVersion, cliArtifactPayload, []byte("tampered\n"))
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write(cliArtifactPayload)
	}))
	defer srv.Close()
	got, err := EnsureContainerCLI(home, "arm64", srv.Client(), srv.URL)
	if err == nil || got != "" {
		t.Fatalf("got=%q err=%v, want refusal with no path", got, err)
	}
	if hits.Load() != 0 {
		t.Fatalf("download attempted over an existing unverified artifact")
	}
	if gotBytes := mustRead(t, path); gotBytes != "tampered\n" {
		t.Fatalf("cached artifact overwritten: %q", gotBytes)
	}
}
