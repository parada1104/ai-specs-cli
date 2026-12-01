package specs

// migrate-to-odd (specs-migrate-to-odd T1/T3/T5, S1-S6): the canonical domains
// move from openspec/specs to odd/specs as a pure rename.

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const migrateOddManifest = "[recipes.plan-build-flow]\nenabled = true\n\n" +
	"[recipes.plan-build-flow.config]\nmode = \"odd\"\n"

func migrateWrite(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func migrateExists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

// migrateRepo is an odd-mode project with the given domains under openspec/specs.
func migrateRepo(t *testing.T, manifest string, domains ...string) string {
	t.Helper()
	root := t.TempDir()
	migrateWrite(t, root, "ai-specs/ai-specs.toml", []byte(manifest))
	for _, d := range domains {
		migrateWrite(t, root, "openspec/specs/"+d+"/spec.md", []byte("# "+d+"\r\n\x00odd bytes\n"))
	}
	return root
}

func outcomes(r MigrationReport) map[string]string {
	got := map[string]string{}
	for _, d := range r.Domains {
		got[d.Domain] = d.Status
	}
	return got
}

func TestMigrateDomainsRenamesPreservingBytes(t *testing.T) {
	root := migrateRepo(t, migrateOddManifest, "alpha", "beta")
	want, _ := os.ReadFile(filepath.Join(root, "openspec/specs/alpha/spec.md"))
	migrateWrite(t, root, "openspec/specs/alpha/extra.txt", []byte("sidecar"))

	report, err := MigrateDomains(root, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(report); !reflect.DeepEqual(got, map[string]string{"alpha": StatusMoved, "beta": StatusMoved}) {
		t.Fatalf("outcomes = %v", got)
	}
	got, err := os.ReadFile(filepath.Join(root, "odd/specs/alpha/spec.md"))
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("spec.md bytes changed: %q, %v", got, err)
	}
	if !migrateExists(root, "odd/specs/alpha/extra.txt") || migrateExists(root, "openspec/specs/alpha") {
		t.Error("whole domain directory must move")
	}
}

func TestMigrateDomainsSkipsNonDomainsAndHonoursSelection(t *testing.T) {
	root := migrateRepo(t, migrateOddManifest, "alpha", "beta")
	migrateWrite(t, root, "openspec/specs/notes/readme.md", []byte("no spec.md"))

	report, err := MigrateDomains(root, []string{"beta"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(report); !reflect.DeepEqual(got, map[string]string{"beta": StatusMoved}) {
		t.Fatalf("outcomes = %v", got)
	}
	if !migrateExists(root, "openspec/specs/alpha/spec.md") || !migrateExists(root, "openspec/specs/notes/readme.md") {
		t.Error("unselected entries must stay")
	}
	report, err = MigrateDomains(root, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(report); !reflect.DeepEqual(got, map[string]string{"alpha": StatusMoved}) {
		t.Fatalf("notes without spec.md is not a domain: %v", got)
	}
}

func TestMigrateDomainsRejectsBadSelection(t *testing.T) {
	root := migrateRepo(t, migrateOddManifest, "alpha")
	for _, name := range []string{"", "..", "a/b", `a\b`, "missing", "../alpha"} {
		if _, err := MigrateDomains(root, []string{name}, false); err == nil {
			t.Errorf("domain %q accepted", name)
		}
	}
	if !migrateExists(root, "openspec/specs/alpha/spec.md") || migrateExists(root, "odd") {
		t.Error("a rejected selection must change nothing")
	}
}

func TestMigrateDomainsDryRunWritesNothing(t *testing.T) {
	root := migrateRepo(t, migrateOddManifest, "alpha")

	report, err := MigrateDomains(root, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(report); !reflect.DeepEqual(got, map[string]string{"alpha": StatusMoved}) {
		t.Fatalf("dry-run outcomes = %v", got)
	}
	if migrateExists(root, "odd") || !migrateExists(root, "openspec/specs/alpha/spec.md") {
		t.Error("dry-run touched the tree")
	}
	if len(report.References) != 0 {
		t.Errorf("dry-run must not scan references: %v", report.References)
	}
}

func TestMigrateDomainsIsIdempotent(t *testing.T) {
	root := migrateRepo(t, migrateOddManifest, "alpha")
	if _, err := MigrateDomains(root, nil, false); err != nil {
		t.Fatal(err)
	}

	report, err := MigrateDomains(root, []string{"alpha"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(report); !reflect.DeepEqual(got, map[string]string{"alpha": StatusAlreadyMigrated}) {
		t.Fatalf("second run outcomes = %v", got)
	}
	report, err = MigrateDomains(root, nil, false)
	if err != nil || len(report.Domains) != 0 {
		t.Fatalf("unselected second run = %v, %v; want nothing to do", report.Domains, err)
	}
}

func TestMigrateDomainsConflictMovesNothing(t *testing.T) {
	root := migrateRepo(t, migrateOddManifest, "alpha", "beta")
	migrateWrite(t, root, "odd/specs/beta/spec.md", []byte("canonical odd"))

	report, err := MigrateDomains(root, nil, false)
	if err == nil || !strings.Contains(err.Error(), "beta") {
		t.Fatalf("err = %v; want a conflict naming beta", err)
	}
	if got := outcomes(report); got["beta"] != StatusConflict || got["alpha"] != StatusMoved {
		t.Fatalf("outcomes = %v", got)
	}
	if migrateExists(root, "odd/specs/alpha") || !migrateExists(root, "openspec/specs/alpha/spec.md") {
		t.Error("a conflict must move nothing, not even the clean domains")
	}
	data, _ := os.ReadFile(filepath.Join(root, "odd/specs/beta/spec.md"))
	if string(data) != "canonical odd" {
		t.Error("existing canonical spec overwritten")
	}
	if _, err := MigrateDomains(root, nil, true); err == nil {
		t.Error("dry-run must also fail on a conflict")
	}
}

func TestMigrateDomainsRefusesOutsideOddMode(t *testing.T) {
	openspec := "[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\nmode = \"openspec\"\n"
	root := migrateRepo(t, openspec, "alpha")
	if _, err := MigrateDomains(root, nil, false); err == nil || !strings.Contains(err.Error(), `mode = "odd"`) {
		t.Fatalf("err = %v; want the mode = \"odd\" instruction", err)
	}
	if migrateExists(root, "odd") || !migrateExists(root, "openspec/specs/alpha/spec.md") {
		t.Error("refusal must change nothing")
	}

	bare := t.TempDir()
	migrateWrite(t, bare, "openspec/specs/alpha/spec.md", []byte("x"))
	if _, err := MigrateDomains(bare, nil, false); err == nil || !strings.Contains(err.Error(), "manifest") {
		t.Fatalf("err = %v; want a missing-manifest refusal", err)
	}
	if migrateExists(bare, "odd") {
		t.Error("refusal must change nothing")
	}
}

func TestMigrateDomainsReportsRemainingReferences(t *testing.T) {
	root := migrateRepo(t, migrateOddManifest, "alpha")
	migrateWrite(t, root, "docs/a.md", []byte("see openspec/specs/x and openspec/specs/y\n"))
	migrateWrite(t, root, "README.md", []byte("openspec/specs\n"))
	migrateWrite(t, root, "clean.md", []byte("nothing here\n"))
	migrateWrite(t, root, ".git/config", []byte("openspec/specs\n"))
	migrateWrite(t, root, "openspec/changes/archive/old/p.md", []byte("openspec/specs\n"))
	migrateWrite(t, root, "bin/blob", []byte("\x00openspec/specs"))
	migrateWrite(t, root, "nested/.git", []byte("gitdir: elsewhere\n"))
	migrateWrite(t, root, "nested/n.md", []byte("openspec/specs\n"))

	report, err := MigrateDomains(root, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"README.md: 1", "docs/a.md: 2"}
	if !reflect.DeepEqual(report.References, want) {
		t.Fatalf("References = %v, want %v", report.References, want)
	}
}
