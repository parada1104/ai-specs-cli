package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

const relTrustCanonicalGo = "go1.24.13"

func relTrustPath(parts ...string) string {
	return filepath.Join(append([]string{repoRoot}, parts...)...)
}

func relTrustIsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// relTrustEntries reads bin/SHA256SUMS: asset -> digest, comments skipped.
func relTrustEntries(t *testing.T) map[string]string {
	t.Helper()
	entries := map[string]string{}
	for _, raw := range strings.Split(ReadFile(t, relTrustPath("bin", "SHA256SUMS")), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if f := strings.Fields(line); len(f) == 2 && len(f[0]) == 64 {
			entries[f[1]] = f[0]
		}
	}
	return entries
}

// CliReleaseTrustRootTests.test_trust_root_covers_every_release_platform
func TestRelTrustRootCoversEveryReleasePlatform(t *testing.T) {
	if !relTrustIsFile(relTrustPath("bin", "SHA256SUMS")) {
		t.Fatal("bin/SHA256SUMS must exist: it is the trust root the installer reads")
	}
	entries := relTrustEntries(t)
	if len(entries) != 4 {
		t.Fatalf("entries = %v, want 4", entries)
	}
	digest := regexp.MustCompile(`^[0-9a-f]{64}$`)
	for _, p := range []string{"darwin-arm64", "darwin-amd64", "linux-amd64", "linux-arm64"} {
		asset := "ai-specs-" + p
		got, ok := entries[asset]
		if !ok {
			t.Errorf("%s must carry a digest", asset)
		} else if !digest.MatchString(got) {
			t.Errorf("%s digest %q is not 64 lowercase hex", asset, got)
		}
	}
}

// test_trust_root_documents_the_canonical_toolchain
func TestRelTrustRootDocumentsCanonicalToolchain(t *testing.T) {
	header := ReadFile(t, relTrustPath("bin", "SHA256SUMS"))
	if !strings.Contains(header, relTrustCanonicalGo) {
		t.Errorf("the header must name the toolchain %s", relTrustCanonicalGo)
	}
	if !strings.Contains(header, "build-cli.sh") {
		t.Error("the header must say how to reproduce a digest (build-cli.sh)")
	}
}

// test_build_and_verify_scripts_exist_and_are_documented
func TestRelTrustBuildAndVerifyScriptsExist(t *testing.T) {
	if !relTrustIsFile(relTrustPath("scripts", "build-cli.sh")) {
		t.Error("scripts/build-cli.sh must exist")
	}
	verify := relTrustPath("scripts", "verify-cli-sums.sh")
	if !relTrustIsFile(verify) {
		t.Fatal("scripts/verify-cli-sums.sh must exist")
	}
	if !strings.Contains(ReadFile(t, verify), "ai-specs-") {
		t.Error("the CLI verifier must canonicalize the CLI asset prefix")
	}
}

// test_release_workflow_builds_and_verifies_both_binaries
func TestRelTrustReleaseWorkflowBuildsAndVerifiesCLIAssetsOnly(t *testing.T) {
	workflow := relTrustPath(".github", "workflows", "release-binaries.yml")
	if !relTrustIsFile(workflow) {
		t.Fatal("release-binaries.yml must exist")
	}
	if _, err := os.Stat(relTrustPath(".github", "workflows", "release-worktree-gate.yml")); err == nil {
		t.Error("the old workflow name released only the gate; the file is release-binaries.yml now")
	}
	text := ReadFile(t, workflow)
	for _, want := range []string{
		"build-cli:",
		"ai-specs-${{ matrix.goos }}-${{ matrix.goarch }}",
		"sha256sum ai-specs-* > CLI-SHA256SUMS",
		"verify-cli-sums.sh dist/CLI-SHA256SUMS bin/SHA256SUMS",
		"dist/ai-specs-*",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("workflow lacks %q", want)
		}
	}
	// The gate is part of the CLI and has no separate release trust root.
	for _, bad := range []string{
		"verify-gate-sums.sh",
		"catalog/recipes/worktree-flow/bin/SHA256SUMS",
		"dist/worktree-gate-*",
		"worktree-gate-<os>-<arch>",
		"Parity corpus against Go gate",
	} {
		if strings.Contains(text, bad) {
			t.Errorf("workflow still mentions %q", bad)
		}
	}
}

// relTrustSkipReason returns why the reproducibility check does not apply to
// this tree, or "" when it must run. describe is `git describe --exact-match`
// output (empty when HEAD is untagged); goVersion is `go version` output.
func relTrustSkipReason(released, describe, goVersion string) string {
	if describe != "v"+released {
		return "the digests describe release v" + released + " and this tree is not that " +
			"commit; the release workflow compares the built bytes on the tag"
	}
	if !strings.Contains(goVersion, relTrustCanonicalGo) {
		return "local toolchain is " + strings.TrimSpace(goVersion) + ", not " + relTrustCanonicalGo +
			"; the digests are toolchain-specific"
	}
	return ""
}

func relTrustReleasedVersion(t *testing.T) string {
	t.Helper()
	m := regexp.MustCompile(`\(v([0-9][^)]*)\)`).FindStringSubmatch(ReadFile(t, relTrustPath("bin", "SHA256SUMS")))
	if m == nil {
		t.Fatal("the trust root header must name the released version")
	}
	return m[1]
}

// The tag-only skip is itself asserted, so the check stays a release-time
// check and never a silently vacuous one.
func TestRelTrustReproducibilitySkipIsTagOnly(t *testing.T) {
	released := relTrustReleasedVersion(t)
	untagged := relTrustSkipReason(released, "", "go version "+relTrustCanonicalGo+" x")
	if !strings.Contains(untagged, "release v"+released) {
		t.Errorf("an untagged tree must skip naming v%s, got %q", released, untagged)
	}
	if other := relTrustSkipReason(released, "v0.0.1", "go version "+relTrustCanonicalGo); other == "" {
		t.Error("a different tag must skip")
	}
	if wrongGo := relTrustSkipReason(released, "v"+released, "go version go1.0 x"); !strings.Contains(wrongGo, "toolchain") {
		t.Errorf("the release tag on another toolchain must skip on the toolchain, got %q", wrongGo)
	}
	if run := relTrustSkipReason(released, "v"+released, "go version "+relTrustCanonicalGo+" x"); run != "" {
		t.Errorf("the release tag on the canonical toolchain must run, got skip %q", run)
	}
}

// test_host_platform_digest_is_reproducible_locally. Needs git and a Go
// toolchain; it only runs on the release tag (skipped otherwise, explicitly).
func TestRelTrustHostPlatformDigestIsReproducibleLocally(t *testing.T) {
	released := relTrustReleasedVersion(t)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git: cannot tell whether this tree is the digests' release commit")
	}
	describe, _ := exec.Command("git", "-C", repoRoot, "describe", "--tags", "--exact-match", "HEAD").Output()
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no Go toolchain: cannot reproduce the digest")
	}
	goVersion, _ := exec.Command(goBin, "version").Output()
	if reason := relTrustSkipReason(released, strings.TrimSpace(string(describe)), string(goVersion)); reason != "" {
		t.Skip(reason)
	}

	goos, goarch := runtime.GOOS, runtime.GOARCH
	if (goos != "darwin" && goos != "linux") || (goarch != "arm64" && goarch != "amd64") {
		t.Skipf("unsupported host platform %s/%s", goos, goarch)
	}
	asset := "ai-specs-" + goos + "-" + goarch
	want, ok := relTrustEntries(t)[asset]
	if !ok {
		t.Fatalf("%s must be in the trust root", asset)
	}
	out := filepath.Join(TempDir(t), asset)
	cmd := exec.Command(goBin, "build", "-trimpath", "-buildvcs=false", "-o", out, "./cmd/ai-specs")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+goarch)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, b)
	}
	built, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(built)
	if got := hex.EncodeToString(sum[:]); got != want {
		t.Errorf("a canonical local build of %s must reproduce the committed digest; got %s, want %s; "+
			"regenerate bin/SHA256SUMS with scripts/build-cli.sh (%s) and commit it",
			asset, got, want, relTrustCanonicalGo)
	}
}

// UpgradeScenarioStaticTests.test_script_is_plain_bash_and_has_no_target_version_literal.
// The live scenario itself needs a v0.24.0 tag and a toolchain and stays out of the suite.
func TestRelTrustUpgradeScenarioScriptIsPlainBashWithoutVersionLiteral(t *testing.T) {
	script := relTrustPath("tests", "scenarios", "upgrade_from_0_24.sh")
	if !relTrustIsFile(script) {
		t.Fatalf("missing scenario script: %s", script)
	}
	if out, err := exec.Command("bash", "-n", script).CombinedOutput(); err != nil {
		t.Fatalf("bash -n: %v\n%s", err, out)
	}
	source := ReadFile(t, script)
	m := regexp.MustCompile(`FROM_TAG:-v?(\d+\.\d+\.\d+)`).FindStringSubmatch(source)
	if m == nil {
		t.Fatal("scenario must declare its FROM_TAG default")
	}
	for _, lit := range regexp.MustCompile(`\b\d+\.\d+\.\d+\b`).FindAllString(source, -1) {
		if lit != m[1] {
			t.Errorf("scenario hard-codes version %q; it must read versions from the tree", lit)
		}
	}
}
