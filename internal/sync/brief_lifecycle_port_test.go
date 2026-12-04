// Ported from tests/test_runtime_brief_ownership.py and
// tests/test_agents_md_render_opt_out.py: the sync-verb half of the AGENTS.md
// ownership lifecycle that the frozen governance goldens do not pin.
package sync

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/lock"
)

const briefPortLeftUnchanged = "AGENTS.md left unchanged"

// briefPortStage is the ownership suite's minimal project: a manifest and the
// two source dirs, no AGENTS.md yet.
func briefPortStage(t *testing.T, manifest string) (home, project string) {
	t.Helper()
	home, _ = spineEnv(t)
	project = t.TempDir()
	for _, sub := range []string{"skills", "commands"} {
		if err := os.MkdirAll(filepath.Join(project, "ai-specs", sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	spineWrite(t, filepath.Join(project, "ai-specs", "ai-specs.toml"), manifest, 0o644)
	return home, project
}

const briefPortManifest = "[project]\nname = 'demo'\n"

// briefPortSync runs the sync verb and returns its exit code and both streams.
func briefPortSync(t *testing.T, home, project string, extra ...string) (int, string, string) {
	t.Helper()
	var out, errW bytes.Buffer
	args := append([]string{"sync"}, extra...)
	rc := Run(append(args, project), home, strings.NewReader(""), &out, &errW)
	return rc, out.String(), errW.String()
}

func briefPortSyncOK(t *testing.T, home, project string, extra ...string) string {
	t.Helper()
	rc, out, errW := briefPortSync(t, home, project, extra...)
	if rc != 0 {
		t.Fatalf("sync rc = %d\nstdout:\n%s\nstderr:\n%s", rc, out, errW)
	}
	return out + errW
}

func briefPortLockPath(project string) string {
	return filepath.Join(project, "ai-specs", ".ai-specs.lock")
}

func briefPortLoad(t *testing.T, project string) *lock.Lock {
	t.Helper()
	lk, err := lock.LoadLock(briefPortLockPath(project))
	if err != nil {
		t.Fatalf("load lock: %v", err)
	}
	return lk
}

// briefPortStore rewrites the lock through the production writer.
func briefPortStore(t *testing.T, project string, lk *lock.Lock) {
	t.Helper()
	if err := lock.WriteLock(briefPortLockPath(project), lk); err != nil {
		t.Fatalf("write lock: %v", err)
	}
}

func briefPortDropBaseline(t *testing.T, project string) {
	t.Helper()
	lk := briefPortLoad(t, project)
	delete(lk.Managed, "AGENTS.md")
	briefPortStore(t, project, lk)
}

// briefPortBaseline returns the recorded sha256 of the AGENTS.md entry, "" when absent.
func briefPortBaseline(t *testing.T, project string) string {
	t.Helper()
	sha, _ := briefPortLoad(t, project).Managed["AGENTS.md"]["sha256"].(string)
	return sha
}

func briefPortRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestBriefPortExactMatchWithoutBaselineAdoptsSilently(t *testing.T) {
	home, project := briefPortStage(t, briefPortManifest)
	output := filepath.Join(project, "AGENTS.md")
	briefPortSyncOK(t, home, project)
	expected := briefPortRead(t, output)
	// The bytes on disk are exactly what sync would write: no baseline is needed.
	briefPortDropBaseline(t, project)

	combined := briefPortSyncOK(t, home, project)
	if got := briefPortRead(t, output); !bytes.Equal(got, expected) {
		t.Errorf("AGENTS.md changed:\n%s", got)
	}
	if strings.Contains(combined, briefPortLeftUnchanged) {
		t.Errorf("an exact match without baseline must adopt silently:\n%s", combined)
	}
	if got, want := briefPortBaseline(t, project), lock.Sha256Bytes(expected); got != want {
		t.Errorf("baseline = %q, want %q", got, want)
	}
}

func TestBriefPortManagedCurrentIsASilentNoop(t *testing.T) {
	home, project := briefPortStage(t, briefPortManifest)
	output := filepath.Join(project, "AGENTS.md")
	briefPortSyncOK(t, home, project)
	beforeLock := briefPortRead(t, briefPortLockPath(project))
	beforeBrief := briefPortRead(t, output)

	combined := briefPortSyncOK(t, home, project)
	if got := briefPortRead(t, output); !bytes.Equal(got, beforeBrief) {
		t.Errorf("AGENTS.md changed:\n%s", got)
	}
	if strings.Contains(combined, briefPortLeftUnchanged) {
		t.Errorf("a current managed brief must be a silent noop:\n%s", combined)
	}
	if got := briefPortRead(t, briefPortLockPath(project)); !bytes.Equal(got, beforeLock) {
		t.Errorf("a noop sync must not touch the lock:\n--- before ---\n%s\n--- after ---\n%s", beforeLock, got)
	}
}

func TestBriefPortSyncAgentFanoutUsesTheSamePreservationDecision(t *testing.T) {
	home, _ := spineEnv(t)
	project := spineProject(t, "[project]\nname = 'demo'\nsubrepos = ['packages/a']\n\n[agents]\nenabled = ['claude']\n", "packages/a")
	child := filepath.Join(project, "packages", "a", "AGENTS.md")
	spineWrite(t, child, "# child instructions\n", 0o644)

	var out, errW bytes.Buffer
	if rc := RunAgent([]string{"sync-agent", project, "--all"}, home, strings.NewReader(""), &out, &errW); rc != 0 {
		t.Fatalf("sync-agent rc = %d\nstderr:\n%s", rc, errW.String())
	}
	if got := string(briefPortRead(t, child)); got != "# child instructions\n" {
		t.Errorf("child AGENTS.md = %q, want it preserved", got)
	}
	combined := out.String() + errW.String()
	for _, want := range []string{"--adopt-brief", "ai-specs:runtime-brief"} {
		if !strings.Contains(combined, want) {
			t.Errorf("fan-out output lacks %q:\n%s", want, combined)
		}
	}
}

func TestBriefPortCorruptBaselineEntryPreservesADivergentBrief(t *testing.T) {
	home, project := briefPortStage(t, briefPortManifest)
	output := filepath.Join(project, "AGENTS.md")
	briefPortSyncOK(t, home, project)
	edited := append(briefPortRead(t, output), []byte("\n# divergent\n")...)
	if err := os.WriteFile(output, edited, 0o644); err != nil {
		t.Fatal(err)
	}
	// Valid TOML, garbage integrity data: sha256 is not a string.
	spineWrite(t, briefPortLockPath(project),
		"[managed.\"AGENTS.md\"]\nsha256 = 123\nkind = \"runtime-brief\"\npolicy = \"never-force\"\n", 0o644)

	combined := briefPortSyncOK(t, home, project)
	if got := briefPortRead(t, output); !bytes.Equal(got, edited) {
		t.Errorf("a divergent brief was overwritten:\n%s", got)
	}
	if !strings.Contains(strings.ToLower(combined), "preserv") {
		t.Errorf("the preservation notice is missing:\n%s", combined)
	}
}

func TestBriefPortUnreadableTargetIsPreservedAndNeverCrashes(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a mode-000 file")
	}
	home, project := briefPortStage(t, briefPortManifest)
	output := filepath.Join(project, "AGENTS.md")
	original := []byte("# keep this\n")
	if err := os.WriteFile(output, original, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(output, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(output, 0o644) })

	rc, out, errW := briefPortSync(t, home, project)
	// Restore access before asserting on the bytes.
	if err := os.Chmod(output, 0o644); err != nil {
		t.Fatal(err)
	}
	if rc != 0 {
		t.Fatalf("sync rc = %d\nstdout:\n%s\nstderr:\n%s", rc, out, errW)
	}
	if got := briefPortRead(t, output); !bytes.Equal(got, original) {
		t.Errorf("AGENTS.md = %q, want it preserved", got)
	}
	if !strings.Contains(errW, "undetermined") {
		t.Errorf("stderr must name the undetermined state:\n%s", errW)
	}
	if combined := out + errW; strings.Contains(combined, "Traceback") || strings.Contains(combined, "panic") {
		t.Errorf("sync crashed on an unreadable target:\n%s", combined)
	}
}

// A crash between the AGENTS.md write and the baseline write leaves disk ahead
// of the lock. Bytes identical to what sync would write are provably ours, so
// the baseline is re-recorded instead of the brief staying user_modified forever.
func TestBriefPortInterruptedWriteSelfHeals(t *testing.T) {
	home, project := briefPortStage(t, briefPortManifest)
	output := filepath.Join(project, "AGENTS.md")
	briefPortSyncOK(t, home, project)
	lk := briefPortLoad(t, project)
	lock.SetBriefBaseline(lk, "AGENTS.md", strings.Repeat("0", 64))
	briefPortStore(t, project, lk)

	combined := briefPortSyncOK(t, home, project)
	if strings.Contains(combined, briefPortLeftUnchanged) {
		t.Errorf("an unmodified brief stayed stuck after an interrupted write:\n%s", combined)
	}
	if got, want := briefPortBaseline(t, project), lock.Sha256Bytes(briefPortRead(t, output)); got != want {
		t.Errorf("baseline = %q, want the re-recorded %q", got, want)
	}
}

// The classifier normalizes CRLF before hashing, so the adopt gate must agree:
// a CRLF checkout of our own output is adopted, not called divergent.
func TestBriefPortAdoptGateAgreesWithTheClassifierOnLineEndings(t *testing.T) {
	home, project := briefPortStage(t, briefPortManifest)
	output := filepath.Join(project, "AGENTS.md")
	briefPortSyncOK(t, home, project)
	rendered := briefPortRead(t, output)
	briefPortDropBaseline(t, project)
	crlf := bytes.ReplaceAll(rendered, []byte("\n"), []byte("\r\n"))
	if err := os.WriteFile(output, crlf, 0o644); err != nil {
		t.Fatal(err)
	}

	combined := briefPortSyncOK(t, home, project)
	if strings.Contains(combined, briefPortLeftUnchanged) {
		t.Errorf("a CRLF checkout of our own output was not adopted:\n%s", combined)
	}
	if _, ok := briefPortLoad(t, project).Managed["AGENTS.md"]; !ok {
		t.Error("the CRLF brief was not recorded in the lock")
	}
}

const briefPortSubrepoRenderFalse = "[project]\nname = 'demo'\nsubrepos = ['packages/a', 'packages/b']\n\n" +
	"[agents]\nenabled = ['claude']\n\n[brief]\nrender = false\n"

func TestBriefPortSubrepoSkipsTheRenderWhenTheRootRenderIsFalse(t *testing.T) {
	home, _ := spineEnv(t)
	project := spineProject(t, briefPortSubrepoRenderFalse, "packages/a", "packages/b")
	manual := "# Subrepo manual brief\n"
	for _, sub := range []string{"a", "b"} {
		spineWrite(t, filepath.Join(project, "packages", sub, "AGENTS.md"), manual, 0o644)
	}

	briefPortSyncOK(t, home, project)
	for _, sub := range []string{"a", "b"} {
		if got := string(briefPortRead(t, filepath.Join(project, "packages", sub, "AGENTS.md"))); got != manual {
			t.Errorf("packages/%s/AGENTS.md = %q, want it untouched", sub, got)
		}
	}
	if fi, err := os.Stat(filepath.Join(project, "packages", "a", "ai-specs", "skills")); err != nil || !fi.IsDir() {
		t.Errorf("the subrepo must still receive its skills mirror: %v", err)
	}
}

func TestBriefPortSubrepoWithoutABriefErrorsWhenRenderIsFalse(t *testing.T) {
	home, _ := spineEnv(t)
	project := spineProject(t, briefPortSubrepoRenderFalse, "packages/a", "packages/b")
	spineWrite(t, filepath.Join(project, "packages", "b", "AGENTS.md"), "# b\n", 0o644)

	rc, out, errW := briefPortSync(t, home, project)
	if rc == 0 {
		t.Fatalf("sync rc = 0, want non-zero\nstdout:\n%s", out)
	}
	if !strings.Contains(out+errW, "brief.render = false") {
		t.Errorf("the failure must name brief.render = false:\n%s%s", out, errW)
	}
	if _, err := os.Stat(filepath.Join(project, "packages", "a", "AGENTS.md")); err == nil {
		t.Error("AGENTS.md was created in the subrepo despite render = false")
	}
}
