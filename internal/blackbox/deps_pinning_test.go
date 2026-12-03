// Ported from tests/test_deps_pinning.py: [[deps]] ref/rev pinning honored by the
// vendor clone (D16) and the dep content hashes recorded in the lock (D17),
// observed at the CLI boundary against a two-commit local git fixture.
package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	pinUpstreamV1 = "---\nname: upstream-demo\ndescription: >\n" +
		"  Upstream vendored skill. Trigger: Upstream trigger.\n---\n\n# Vendored Demo\n\nV1 body.\n"
	pinRunScript = "#!/bin/sh\necho v1\n"
)

var pinUpstreamV2 = strings.Replace(pinUpstreamV1, "V1 body.", "V2 body.", 1)

type pinFixture struct {
	project string
	repo    string
	shaV1   string
	home    string
	tmp     string
}

// newPinFixture builds the dep source (commit v1 tagged v1, then commit v2 on
// top, so HEAD differs from the tag) and an initialized project.
func newPinFixture(t *testing.T) *pinFixture {
	t.Helper()
	tmp := TempDir(t)
	f := &pinFixture{
		project: filepath.Join(tmp, "project"),
		repo:    filepath.Join(tmp, "dep-skill"),
		home:    isolatedHomeIn(t, tmp, true),
		tmp:     tmp,
	}
	WriteFile(t, filepath.Join(f.repo, "SKILL.md"), pinUpstreamV1)
	WriteFile(t, filepath.Join(f.repo, "scripts", "run.sh"), pinRunScript)
	contextPrecedenceGit(t, f.repo, "init", "-q")
	contextPrecedenceGit(t, f.repo, "add", "-A")
	contextPrecedenceGit(t, f.repo, "commit", "-q", "-m", "v1")
	contextPrecedenceGit(t, f.repo, "tag", "v1")
	out, err := exec.Command("git", "-C", f.repo, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("git rev-parse HEAD: %v", err)
	}
	f.shaV1 = strings.TrimSpace(string(out))
	WriteFile(t, filepath.Join(f.repo, "SKILL.md"), pinUpstreamV2)
	contextPrecedenceGit(t, f.repo, "add", "-A")
	contextPrecedenceGit(t, f.repo, "commit", "-q", "-m", "v2")

	if err := os.MkdirAll(f.project, 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}
	init := RunWith(t, f.project, Options{Home: f.home, TmpDir: tmp}, "init")
	if init.Code != 0 {
		t.Fatalf("init exit %d:\n%s", init.Code, init.Output())
	}
	f.writeManifest(t, "")
	return f
}

func (f *pinFixture) writeManifest(t *testing.T, pin string) {
	t.Helper()
	path := filepath.Join(f.project, "ai-specs", "ai-specs.toml")
	WriteFile(t, path, ReadFile(t, path)+"\n[[deps]]\n"+
		"id = \"vendored-demo\"\n"+
		"source = "+strconv.Quote(f.repo)+"\n"+
		pin+
		"scope = [\"root\"]\n")
}

func (f *pinFixture) sync(t *testing.T) Result {
	t.Helper()
	res := RunWith(t, f.project, Options{Home: f.home, TmpDir: f.tmp,
		Env: map[string]string{"AI_SPECS_GATE_OFFLINE": "1"}}, "sync")
	if res.Code != 0 {
		t.Fatalf("sync exit %d:\n%s", res.Code, res.Output())
	}
	return res
}

func (f *pinFixture) vendoredDir() string {
	return filepath.Join(f.project, "ai-specs", ".deps", "vendored-demo", "skills", "vendored-demo")
}

func (f *pinFixture) vendored(t *testing.T) string {
	t.Helper()
	return ReadFile(t, filepath.Join(f.vendoredDir(), "SKILL.md"))
}

func requirePinnedToV1(t *testing.T, content string) {
	t.Helper()
	if !strings.Contains(content, "V1 body.") {
		t.Errorf("vendored content is not V1:\n%s", content)
	}
	if strings.Contains(content, "V2 body.") {
		t.Errorf("vendored content leaked V2:\n%s", content)
	}
}

// TestDepsPinningRefTagPinsVendoredContent: tests/test_deps_pinning.py::test_ref_tag_pins_vendored_content.
func TestDepsPinningRefTagPinsVendoredContent(t *testing.T) {
	f := newPinFixture(t)
	f.writeManifest(t, "ref = \"v1\"\n")
	f.sync(t)
	requirePinnedToV1(t, f.vendored(t))
}

// TestDepsPinningRevAliasPinsVendoredContent: tests/test_deps_pinning.py::test_rev_alias_pins_vendored_content.
func TestDepsPinningRevAliasPinsVendoredContent(t *testing.T) {
	f := newPinFixture(t)
	f.writeManifest(t, "rev = \"v1\"\n")
	f.sync(t)
	requirePinnedToV1(t, f.vendored(t))
}

// TestDepsPinningRefShaPinsVendoredContent: tests/test_deps_pinning.py::test_ref_sha_pins_vendored_content.
func TestDepsPinningRefShaPinsVendoredContent(t *testing.T) {
	f := newPinFixture(t)
	f.writeManifest(t, "ref = "+strconv.Quote(f.shaV1)+"\n")
	f.sync(t)
	requirePinnedToV1(t, f.vendored(t))
}

// TestDepsPinningNoRefVendorsDefaultHead: tests/test_deps_pinning.py::test_no_ref_vendors_default_head.
func TestDepsPinningNoRefVendorsDefaultHead(t *testing.T) {
	f := newPinFixture(t)
	f.sync(t)
	if got := f.vendored(t); !strings.Contains(got, "V2 body.") || strings.Contains(got, "V1 body.") {
		t.Errorf("vendored content is not the default HEAD (V2):\n%s", got)
	}
}

// TestDepsPinningDepHashesRecordedInLock: tests/test_deps_pinning.py::test_dep_hashes_recorded_in_lock.
func TestDepsPinningDepHashesRecordedInLock(t *testing.T) {
	f := newPinFixture(t)
	f.writeManifest(t, "ref = \"v1\"\n")
	f.sync(t)

	digest := func(rel string) string {
		raw, err := os.ReadFile(filepath.Join(f.vendoredDir(), filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read vendored %s: %v", rel, err)
		}
		sum := sha256.Sum256([]byte(strings.ReplaceAll(string(raw), "\r\n", "\n")))
		return hex.EncodeToString(sum[:])
	}

	lock, err := toml.Parse([]byte(ReadFile(t, filepath.Join(f.project, "ai-specs", ".ai-specs.lock"))))
	if err != nil {
		t.Fatalf("parse lock: %v", err)
	}
	depsTable, ok := lock.Table("deps")
	if !ok {
		t.Fatal("lock has no [deps] table")
	}
	dep, ok := depsTable.Table("vendored-demo")
	if !ok {
		t.Fatal("lock has no deps.vendored-demo")
	}
	skills, _ := dep.Table("skills")
	hashes, ok := skills.Table("vendored-demo")
	if !ok {
		t.Fatal("lock has no deps.vendored-demo.skills.vendored-demo")
	}
	for _, rel := range []string{"SKILL.md", "scripts/run.sh"} {
		got, _ := hashes.String(rel)
		if want := digest(rel); got != want {
			t.Errorf("lock hash for %s = %q, want %q", rel, got, want)
		}
	}
}
