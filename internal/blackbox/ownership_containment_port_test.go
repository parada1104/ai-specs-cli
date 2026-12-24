// Ported from tests/test_sync_skills_ownership.py and
// tests/test_sync_write_containment.py: sync never writes or deletes outside
// the project (or the CLI home), observed at the process boundary.
package blackbox

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type ownPortSnapshot map[string]string

// ownPortSnap maps relative paths to kind plus link target or content hash;
// symlinked directories are recorded, never followed.
func ownPortSnap(t *testing.T, root string) ownPortSnapshot {
	t.Helper()
	snap := ownPortSnapshot{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			snap[rel] = "symlink:" + target
		case d.IsDir():
			snap[rel] = "dir"
		default:
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			snap[rel] = "file:" + hex.EncodeToString(sum[:])
		}
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return snap
}

func ownPortSame(t *testing.T, what string, before []ownPortSnapshot, roots ...string) {
	t.Helper()
	for i, root := range roots {
		if after := ownPortSnap(t, root); !reflect.DeepEqual(before[i], after) {
			t.Errorf("%s: %s changed\nbefore: %v\nafter:  %v", what, root, before[i], after)
		}
	}
}

func ownPortSnaps(t *testing.T, roots ...string) []ownPortSnapshot {
	t.Helper()
	out := make([]ownPortSnapshot, len(roots))
	for i, root := range roots {
		out[i] = ownPortSnap(t, root)
	}
	return out
}

func ownPortCode(t *testing.T, r Result, want int) {
	t.Helper()
	if r.Code != want {
		t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", r.Code, want, r.Stdout, r.Stderr)
	}
}

func ownPortContains(t *testing.T, what, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("%s missing %q:\n%s", what, want, got)
	}
}

func ownPortMissing(t *testing.T, path, msg string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s: %s exists (err=%v)", msg, path, err)
	}
}

func ownPortFile(t *testing.T, path string, want []byte, msg string) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		t.Errorf("%s: %s is not a regular file (err=%v)", msg, path, err)
		return
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s: %s = %q (%v), want %q", msg, path, got, err, want)
	}
}

func ownPortIsSymlink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

func ownPortSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func ownPortMkdir(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func ownPortRemoveAll(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}

func ownPortWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	ownPortMkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func ownPortCopyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, 0o644)
	})
	if err != nil {
		t.Fatalf("copying %s: %v", src, err)
	}
}

// ownPortFx is one isolated install root plus a project with the claude agent
// enabled and a user-owned skill under the real .claude/skills directory.
type ownPortFx struct {
	t         *testing.T
	base      string
	home      string
	tmp       string
	project   string
	skills    string
	userSkill string
}

const ownPortManifestClaude = "[project]\nname = 't'\n\n[agents]\nenabled = ['claude']\n"

func ownPortNew(t *testing.T) *ownPortFx {
	t.Helper()
	f := &ownPortFx{t: t, base: TempDir(t), home: IsolatedHome(t, true), tmp: TempDir(t)}
	f.project = filepath.Join(f.base, "project")
	ownPortMkdir(t, filepath.Join(f.project, "ai-specs", "skills"))
	ownPortMkdir(t, filepath.Join(f.project, "ai-specs", "commands"))
	f.manifest(ownPortManifestClaude)
	f.skills = filepath.Join(f.project, ".claude", "skills")
	f.userSkill = filepath.Join(f.skills, "mine", "SKILL.md")
	ownPortWrite(t, f.userSkill, []byte("# mine\n"))
	return f
}

func (f *ownPortFx) manifest(body string) {
	f.t.Helper()
	ownPortWrite(f.t, filepath.Join(f.project, "ai-specs", "ai-specs.toml"), []byte(body))
}

func (f *ownPortFx) run(args ...string) Result {
	f.t.Helper()
	return RunWith(f.t, f.project, Options{
		Home: f.home, TmpDir: f.tmp,
		Env: map[string]string{"AI_SPECS_GATE_OFFLINE": "1"},
	}, args...)
}

func (f *ownPortFx) sync() Result { return f.run("sync") }

func (f *ownPortFx) outside(name string) string {
	return ownPortMkdir(f.t, filepath.Join(f.base, name))
}

func (f *ownPortFx) cache() string { return CacheProjectDir(f.t, f.project, f.home) }

// dropClaude removes the real .claude fixture so the run reaches later steps.
func (f *ownPortFx) dropClaude() { ownPortRemoveAll(f.t, filepath.Join(f.project, ".claude")) }

// linkAgentParent replaces the real .claude dir with a symlink to target.
func (f *ownPortFx) linkAgentParent(target string) {
	f.dropClaude()
	ownPortSymlink(f.t, target, filepath.Join(f.project, ".claude"))
}

func (f *ownPortFx) seedProbeRecipe(commandID string) {
	f.t.Helper()
	toml := "[recipe]\nid = \"probe\"\nname = \"probe\"\n" +
		"description = \"test recipe\"\nversion = \"1.0.0\"\n"
	if commandID != "" {
		toml += "[[provides.commands]]\nid = \"" + commandID + "\"\n" +
			"source = \"commands/" + commandID + ".md\"\ndescription = \"probe command\"\n"
	}
	recipe := PopulateCatalog(f.t, f.home, "probe", toml)
	if commandID != "" {
		ownPortWrite(f.t, filepath.Join(recipe, "commands", commandID+".md"), []byte("recipe command\n"))
	}
}

const ownPortAncestorRefusal = "    ✗ ancestor path is a symlink: "

func TestOwnPortRealSkillsDirIsRefusedAndLeftUntouched(t *testing.T) {
	f := ownPortNew(t)
	r := f.sync()
	ownPortCode(t, r, 1)
	ownPortContains(t, "stderr", r.Stderr, "    ✗ refuse to overwrite non-symlink: "+f.skills)
	ownPortContains(t, "stderr", r.Stderr, "move what is yours to ai-specs/skills/, then delete it so ai-specs can create the symlink")
	ownPortFile(t, f.userSkill, []byte("# mine\n"), "user skill")
	if ownPortIsSymlink(f.skills) {
		t.Error("skills dir was replaced by a symlink")
	}
	ownPortMissing(t, filepath.Join(f.project, ".claude", "commands"), "refusal precedes other writes")
	ownPortMissing(t, filepath.Join(f.project, "CLAUDE.md"), "refusal precedes other writes")
}

func TestOwnPortFullSyncSkillsRefusalLeavesProjectUnchanged(t *testing.T) {
	f := ownPortNew(t)
	before := ownPortSnaps(t, f.project)
	ownPortCode(t, f.sync(), 1)
	ownPortSame(t, "skills refusal", before, f.project)
}

func TestOwnPortStandaloneSyncAgentRefusesSymlinkedAgentParent(t *testing.T) {
	f := ownPortNew(t)
	outside := f.outside("outside")
	f.linkAgentParent(outside)
	ownPortWrite(t, filepath.Join(f.project, "AGENTS.md"), []byte("# brief\n"))
	outsideBefore := ownPortSnaps(t, outside)
	want := ownPortAncestorRefusal + filepath.Join(f.project, ".claude")

	r := f.run("sync-agent", "--claude")
	ownPortCode(t, r, 1)
	ownPortContains(t, "sync-agent stderr", r.Stderr, want)
	ownPortSame(t, "sync-agent", outsideBefore, outside)

	projectBefore := ownPortSnaps(t, f.project)
	r = f.sync()
	ownPortCode(t, r, 1)
	ownPortContains(t, "sync stderr", r.Stderr, want)
	ownPortSame(t, "full sync wrote before refusing", projectBefore, f.project)
	ownPortSame(t, "full sync", outsideBefore, outside)
}

func TestOwnPortSymlinkedAgentParentInsideRootSyncsNormally(t *testing.T) {
	f := ownPortNew(t)
	inside := ownPortMkdir(t, filepath.Join(f.project, "config", "claude"))
	f.linkAgentParent("./config/claude")

	ownPortCode(t, f.sync(), 0)
	if !ownPortIsSymlink(filepath.Join(inside, "skills")) {
		t.Error("skills link not created inside the project")
	}
	if info, err := os.Stat(filepath.Join(inside, "commands")); err != nil || !info.IsDir() {
		t.Errorf("commands dir not created inside the project (err=%v)", err)
	}
	if !ownPortIsSymlink(filepath.Join(f.project, "CLAUDE.md")) {
		t.Error("CLAUDE.md is not a symlink")
	}

	ownPortCode(t, f.run("sync-agent", "--claude"), 0)
	if !ownPortIsSymlink(filepath.Join(inside, "skills")) {
		t.Error("skills link missing after sync-agent")
	}
}

func TestOwnPortChainedSymlinkedAgentParentEndingOutsideIsRefused(t *testing.T) {
	f := ownPortNew(t)
	outside := f.outside("outside")
	ownPortSymlink(t, outside, filepath.Join(f.project, "config", "claude"))
	f.linkAgentParent("./config/claude")
	before := ownPortSnaps(t, outside)

	r := f.sync()
	ownPortCode(t, r, 1)
	ownPortContains(t, "stderr", r.Stderr, ownPortAncestorRefusal)
	ownPortSame(t, "chained link", before, outside)
}

func TestOwnPortDanglingSymlinkedAgentParentIsRefused(t *testing.T) {
	f := ownPortNew(t)
	f.linkAgentParent("./nowhere")

	r := f.sync()
	ownPortCode(t, r, 1)
	ownPortContains(t, "stderr", r.Stderr, ownPortAncestorRefusal)
	ownPortMissing(t, filepath.Join(f.project, "nowhere"), "dangling target")
	ownPortMissing(t, filepath.Join(f.project, "CLAUDE.md"), "refusal")
}

const ownPortRetiredHook = `{"hooks": {"PreToolUse": [{"_ai_specs_managed": "ai-specs:hooks:hookdemo:gone"}]}}`

func TestOwnPortInsideRootLinkSyncsAndPrunesRetiredHook(t *testing.T) {
	f := ownPortNew(t)
	inside := ownPortMkdir(t, filepath.Join(f.project, "config", "claude"))
	settings := filepath.Join(inside, "settings.json")
	ownPortWrite(t, settings, []byte(ownPortRetiredHook))
	f.linkAgentParent("./config/claude")

	ownPortCode(t, f.sync(), 0)
	if got := ReadFile(t, settings); strings.Contains(got, "ai-specs:hooks:hookdemo:gone") {
		t.Errorf("retired hook survived inside the link: %s", got)
	}
	if !ownPortIsSymlink(filepath.Join(inside, "skills")) {
		t.Error("skills link not created inside the linked dir")
	}
}

func TestOwnPortOutsideRootLinkWithRecordedHookRefusesBeforeWrites(t *testing.T) {
	f := ownPortNew(t)
	outside := f.outside("outside")
	ownPortWrite(t, filepath.Join(outside, "settings.json"), []byte(ownPortRetiredHook))
	f.linkAgentParent(outside)
	before := ownPortSnaps(t, outside)

	r := f.sync()
	ownPortCode(t, r, 1)
	ownPortContains(t, "stderr", r.Stderr, ownPortAncestorRefusal)
	ownPortContains(t, "settings", ReadFile(t, filepath.Join(outside, "settings.json")), "ai-specs:hooks:hookdemo:gone")
	ownPortSame(t, "outside hook prune", before, outside)
}

const ownPortPiMCPManifest = "[project]\nname = 't'\n[agents]\nenabled = ['pi']\n[mcp.demo]\ncommand = 'echo'\n"

func TestOwnPortInsideAgentParentDoesNotWriteThroughOutsideMCPLeaf(t *testing.T) {
	f := ownPortNew(t)
	inside := ownPortMkdir(t, filepath.Join(f.project, "config", "pi"))
	ownPortSymlink(t, "./config/pi", filepath.Join(f.project, ".pi"))
	outside := filepath.Join(f.base, "outside-client.json")
	original := []byte("{\"manual\": true}\n")
	ownPortWrite(t, outside, original)
	ownPortSymlink(t, outside, filepath.Join(inside, "mcp.json"))
	f.manifest(ownPortPiMCPManifest)
	before := ownPortSnaps(t, f.project)

	r := f.sync()

	ownPortFile(t, outside, original, "outside client config")
	ownPortCode(t, r, 1)
	ownPortSame(t, "outside mcp leaf", before, f.project)
}

func TestOwnPortRealAgentDirDoesNotWriteThroughOutsideMCPLeaf(t *testing.T) {
	f := ownPortNew(t)
	inside := ownPortMkdir(t, filepath.Join(f.project, ".pi"))
	outside := filepath.Join(f.base, "outside-client.json")
	original := []byte("{\"manual\": true}\n")
	ownPortWrite(t, outside, original)
	ownPortSymlink(t, outside, filepath.Join(inside, "mcp.json"))
	f.manifest(ownPortPiMCPManifest)
	before := ownPortSnaps(t, f.project)

	r := f.sync()

	ownPortFile(t, outside, original, "outside client config")
	ownPortCode(t, r, 1)
	ownPortSame(t, "outside mcp leaf", before, f.project)
}

func TestOwnPortInsideAgentParentDoesNotWriteThroughOutsideCommandsDir(t *testing.T) {
	f := ownPortNew(t)
	inside := ownPortMkdir(t, filepath.Join(f.project, "config", "opencode"))
	outside := f.outside("outside-commands")
	ownPortWrite(t, filepath.Join(outside, "manual.md"), []byte("user owned\n"))
	ownPortSymlink(t, outside, filepath.Join(inside, "commands"))
	f.manifest("[project]\nname = 't'\n[agents]\nenabled = ['opencode']\n")
	ownPortSymlink(t, "./config/opencode", filepath.Join(f.project, ".opencode"))
	projectBefore := ownPortSnaps(t, f.project)
	outsideBefore := ownPortSnaps(t, outside)

	ownPortCode(t, f.sync(), 1)
	ownPortSame(t, "outside commands dir", projectBefore, f.project)
	ownPortSame(t, "wrote commands outside the project", outsideBefore, outside)
}

func TestOwnPortRelativeInstructionLinkUsesTheResolvedLinkDirectory(t *testing.T) {
	f := ownPortNew(t)
	real := ownPortMkdir(t, filepath.Join(f.project, "config", "omp"))
	f.manifest("[project]\nname = 't'\n[agents]\nenabled = ['omp']\n")
	ownPortSymlink(t, "./config/omp", filepath.Join(f.project, ".omp"))

	ownPortCode(t, f.sync(), 0)
	link := filepath.Join(real, "AGENTS.md")
	if !ownPortIsSymlink(link) {
		t.Fatal("instruction link not created in the linked dir")
	}
	if _, err := os.Stat(link); err != nil {
		target, _ := os.Readlink(link)
		t.Errorf("instruction link dangles: %s (%v)", target, err)
	}
}

func TestOwnPortAgentParentInsideProtectedTreeIsRefused(t *testing.T) {
	f := ownPortNew(t)
	f.linkAgentParent("./ai-specs/claude")

	r := f.sync()
	ownPortCode(t, r, 1)
	ownPortContains(t, "stderr", r.Stderr, "    ✗ ")
	ownPortMissing(t, filepath.Join(f.project, "ai-specs", "claude"), "protected tree")
}

func TestOwnPortSymlinkedAISpecsMirrorDoesNotWriteOutside(t *testing.T) {
	f := ownPortNew(t)
	f.dropClaude()
	outside := f.outside("outside-aispecs")
	ownPortWrite(t, filepath.Join(outside, "skills", "mine", "SKILL.md"), []byte("# user owned\n"))
	ownPortSymlink(t, outside, filepath.Join(f.project, "sub-a", "ai-specs"))
	f.manifest("[project]\nname = 't'\nsubrepos = ['sub-a']\n[agents]\nenabled = ['claude']\n")
	before := ownPortSnaps(t, outside)

	ownPortCode(t, f.sync(), 1)
	ownPortSame(t, "mirror wrote or deleted outside", before, outside)
}

func TestOwnPortSymlinkedScaffoldingFilesDoNotWriteOutside(t *testing.T) {
	for _, rel := range []string{".gitignore", "ai-specs/.gitignore", "ai-specs.env.example"} {
		t.Run(rel, func(t *testing.T) {
			f := ownPortNew(t)
			f.dropClaude()
			outside := filepath.Join(f.base, "outside-"+strings.ReplaceAll(rel, "/", "-"))
			ownPortWrite(t, outside, []byte("user owned\n"))
			ownPortSymlink(t, outside, filepath.Join(f.project, rel))
			before := ownPortSnaps(t, f.project)

			ownPortCode(t, f.sync(), 1)
			ownPortFile(t, outside, []byte("user owned\n"), rel+" written outside")
			ownPortSame(t, rel+" refusal was not write-free", before, f.project)
		})
	}
}

func TestOwnPortSymlinkedCachePathsDoNotWriteOrDeleteOutside(t *testing.T) {
	f := ownPortNew(t)
	cache := f.cache()
	for _, c := range []struct{ rel, kind string }{
		{".bundled", "dir"}, {"sync.lock", "dangling"}, {"meta.toml", "dangling"},
	} {
		t.Run(c.rel, func(t *testing.T) {
			outside := filepath.Join(f.base, "outside-"+strings.ReplaceAll(c.rel, ".", "-"))
			var before []ownPortSnapshot
			if c.kind == "dir" {
				ownPortMkdir(t, outside)
				ownPortWrite(t, filepath.Join(outside, "user.md"), []byte("user owned\n"))
				before = ownPortSnaps(t, outside)
			} else {
				ownPortRemoveAll(t, cache)
			}
			ownPortMkdir(t, cache)
			ownPortSymlink(t, outside, filepath.Join(cache, c.rel))

			r := f.sync()
			ownPortRemoveAll(t, cache)

			ownPortCode(t, r, 1)
			if c.kind == "dir" {
				ownPortSame(t, c.rel+" written or deleted outside", before, outside)
			} else {
				ownPortMissing(t, outside, c.rel+" created an outside file")
			}
		})
	}
}

func TestOwnPortDanglingAgentsMDSymlinkDoesNotCreateOutsideTarget(t *testing.T) {
	f := ownPortNew(t)
	f.dropClaude()
	outside := filepath.Join(f.base, "outside-brief.md")
	ownPortSymlink(t, outside, filepath.Join(f.project, "AGENTS.md"))

	ownPortCode(t, f.sync(), 1)
	ownPortMissing(t, outside, "brief render created the outside target before refusing")
}

func TestOwnPortOutsideGeneratedShimRefusalIsNotSuccess(t *testing.T) {
	f := ownPortNew(t)
	recipe := PopulateCatalog(t, f.home, "probe",
		"[recipe]\nid = \"probe\"\nname = \"probe\"\n"+
			"description = \"test recipe probe\"\nversion = \"1.0.0\"\n\n"+
			"[[provides.hooks]]\nid = \"check\"\nevent = \"pre-tool-use\"\n"+
			"script = \"hooks/gate.sh\"\nmatcher = \"Bash\"\nblocking = true\n"+
			"description = \"test hook check\"\n")
	ownPortWrite(t, filepath.Join(recipe, "hooks", "gate.sh"), []byte("#!/bin/sh\nexit 0\n"))
	f.manifest("[project]\nname = 't'\n[agents]\nenabled = ['pi']\n[recipes.probe]\nenabled = true\n")
	outside := filepath.Join(f.base, "user.ts")
	original := []byte("// user content\n")
	ownPortWrite(t, outside, original)
	inner := filepath.Join(f.project, "config", "pi")
	ownPortMkdir(t, filepath.Join(inner, "extensions"))
	ownPortSymlink(t, "./config/pi", filepath.Join(f.project, ".pi"))
	ownPortSymlink(t, outside, filepath.Join(inner, "extensions", "probe-check.ts"))

	r := f.sync()

	ownPortFile(t, outside, original, "outside shim target")
	ownPortContains(t, "stderr", r.Stderr, "it resolves outside the project root")
	ownPortCode(t, r, 1)
}

func TestOwnPortOrphanCleanupDoesNotFollowOutsideDepsRoot(t *testing.T) {
	f := ownPortNew(t)
	ownPortRemoveAll(t, f.skills)
	outside := f.outside("outside-deps")
	secret := filepath.Join(outside, "retired", "secret")
	original := []byte("user data\r\n")
	ownPortWrite(t, secret, original)
	ownPortSymlink(t, outside, filepath.Join(f.project, "ai-specs", ".deps"))

	r := f.sync()

	ownPortFile(t, secret, original, "orphan cleanup deleted an outside file")
	ownPortCode(t, r, 1)
}

func ownPortOrphanCacheCase(t *testing.T, child string) {
	f := ownPortNew(t)
	f.dropClaude()
	outside := f.outside("outside-" + strings.Trim(child, "."))
	secret := filepath.Join(outside, "retired", "secret")
	original := []byte("user data\r\n")
	ownPortWrite(t, secret, original)
	cache := ownPortMkdir(t, f.cache())
	ownPortSymlink(t, outside, filepath.Join(cache, child))

	r := f.sync()
	ownPortRemoveAll(t, cache)

	ownPortFile(t, secret, original, "orphan cleanup deleted an outside file via "+child)
	ownPortCode(t, r, 1)
}

func TestOwnPortOrphanCleanupDoesNotFollowOutsideCacheDepsRoot(t *testing.T) {
	ownPortOrphanCacheCase(t, ".deps")
}

func TestOwnPortOrphanCleanupDoesNotFollowOutsideCacheRecipeRoot(t *testing.T) {
	ownPortOrphanCacheCase(t, ".recipe")
}

func TestOwnPortLeftoverCleanupDoesNotFollowOutsideSkillsRoot(t *testing.T) {
	f := ownPortNew(t)
	f.dropClaude()
	outside := f.outside("outside-skills")
	ownPortCopyTree(t, filepath.Join(repoRoot, "bundled-skills", "skill-creator"),
		filepath.Join(outside, "skill-creator"))
	user := filepath.Join(outside, "skill-creator", "SKILL.md")
	original, err := os.ReadFile(user)
	if err != nil {
		t.Fatal(err)
	}
	skills := filepath.Join(f.project, "ai-specs", "skills")
	ownPortRemoveAll(t, skills)
	ownPortSymlink(t, outside, skills)

	f.sync()

	ownPortFile(t, user, original, "leftover cleanup deleted an outside file")
}

func TestOwnPortBundledCommandCleanupDoesNotFollowOutsideCommandsDir(t *testing.T) {
	f := ownPortNew(t)
	ownPortRemoveAll(t, f.skills)
	outside := f.outside("outside-commands")
	original, err := os.ReadFile(filepath.Join(repoRoot, "bundled-commands", "rules-audit.md"))
	if err != nil {
		t.Fatal(err)
	}
	command := filepath.Join(outside, "rules-audit.md")
	ownPortWrite(t, command, original)
	commands := filepath.Join(f.project, "ai-specs", "commands")
	ownPortRemoveAll(t, commands)
	ownPortSymlink(t, outside, commands)

	f.sync()

	ownPortFile(t, command, original, "cleanup deleted an outside command")
}

func TestOwnPortRecipeCommandCleanupDoesNotFollowOutsideCommandsDir(t *testing.T) {
	f := ownPortNew(t)
	ownPortRemoveAll(t, f.skills)
	outside := f.outside("outside-recipe-commands")
	same := filepath.Join(outside, "same.md")
	ownPortWrite(t, same, []byte("recipe command\n"))
	commands := filepath.Join(f.project, "ai-specs", "commands")
	ownPortRemoveAll(t, commands)
	ownPortSymlink(t, outside, commands)
	f.seedProbeRecipe("same")

	r := f.sync()

	ownPortFile(t, same, []byte("recipe command\n"), "recipe command cleanup deleted an outside file")
	ownPortCode(t, r, 1)
}

func TestOwnPortLegacyOverrideMigrationDoesNotWriteThroughOutsideRecipeDir(t *testing.T) {
	f := ownPortNew(t)
	ownPortRemoveAll(t, f.skills)
	outside := f.outside("outside-recipes")
	ownPortMkdir(t, filepath.Join(outside, "probe"))
	ownPortWrite(t, filepath.Join(f.project, "ai-specs", ".recipe", "probe", "overrides", "user.txt"),
		[]byte("legacy override\n"))
	ownPortSymlink(t, filepath.Join(outside, "probe"), filepath.Join(f.project, "ai-specs", "recipes", "probe"))

	f.sync()

	ownPortMissing(t, filepath.Join(outside, "probe", "overrides"), "legacy migration wrote outside the project")
}

func TestOwnPortLegacyBinCleanupDoesNotFollowOutsideBinDir(t *testing.T) {
	f := ownPortNew(t)
	ownPortRemoveAll(t, f.skills)
	outside := f.outside("outside-bin")
	guardian := filepath.Join(outside, "premerge_guardian.py")
	ownPortWrite(t, guardian, []byte("# user owned\n"))
	ownPortSymlink(t, outside, filepath.Join(f.project, "ai-specs", "bin"))

	f.sync()

	ownPortFile(t, guardian, []byte("# user owned\n"), "legacy cleanup deleted an outside file")
}

func TestOwnPortManagedDirRefusalDoesNotCreateCLICache(t *testing.T) {
	f := ownPortNew(t)
	ownPortRemoveAll(t, f.skills)
	outside := f.outside("outside")
	commands := filepath.Join(f.project, "ai-specs", "commands")
	ownPortRemoveAll(t, commands)
	ownPortSymlink(t, outside, commands)
	before := ownPortSnaps(t, f.project, outside, f.home)

	r := f.sync()

	ownPortCode(t, r, 1)
	ownPortSame(t, "managed dir refusal", before, f.project, outside, f.home)
}

func TestOwnPortDanglingRecipeLinkDoesNotBlockSync(t *testing.T) {
	f := ownPortNew(t)
	ownPortRemoveAll(t, f.skills)
	target := filepath.Join(f.base, "missing")
	link := filepath.Join(f.project, "ai-specs", "recipes", "retired")
	ownPortSymlink(t, target, link)

	r := f.sync()

	ownPortCode(t, r, 0)
	if r.Stderr != "" {
		t.Errorf("stderr = %q, want empty", r.Stderr)
	}
	if got, err := os.Readlink(link); err != nil || got != target {
		t.Errorf("link = %q (%v), want %q", got, err, target)
	}
	ownPortMissing(t, target, "dangling target")
}

func TestOwnPortRecipeReadmeFileSymlinkDoesNotBlockSync(t *testing.T) {
	f := ownPortNew(t)
	ownPortRemoveAll(t, f.skills)
	outside := filepath.Join(f.base, "README.md")
	ownPortWrite(t, outside, []byte("user notes\n"))
	link := filepath.Join(f.project, "ai-specs", "recipes", "README.md")
	ownPortSymlink(t, outside, link)

	ownPortCode(t, f.sync(), 0)
	if !ownPortIsSymlink(link) {
		t.Error("README link was replaced")
	}
	ownPortFile(t, outside, []byte("user notes\n"), "outside README")
}

func TestOwnPortBundledUnlinkFailureKeepsExistingDiagnostic(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires unlink permission denial")
	}
	f := ownPortNew(t)
	ownPortRemoveAll(t, f.skills)
	const name = "rules-audit.md"
	data, err := os.ReadFile(filepath.Join(f.home, "bundled-commands", name))
	if err != nil {
		t.Fatal(err)
	}
	commands := filepath.Join(f.project, "ai-specs", "commands")
	ownPortWrite(t, filepath.Join(commands, name), data)
	if err := os.Chmod(commands, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(commands, 0o755) })

	r := f.sync()

	ownPortCode(t, r, 0)
	ownPortContains(t, "stderr", r.Stderr, "  ! failed to remove leftover ai-specs/commands/"+name+":")
}

// ── recipe skill orphans ────────────────────────────────────────────────────

const ownPortRecipeTwoSkills = `[recipe]
id = "twoskills"
name = "Two skills"
description = "fixture"
version = "1.0.0"

[provides]
skills = [{ id = "aa", source = "bundled" }, { id = "bb", source = "bundled" }]
`

const ownPortBothSkills = `[{ id = "aa", source = "bundled" }, { id = "bb", source = "bundled" }]`
const ownPortOnlyAA = `[{ id = "aa", source = "bundled" }]`

type ownPortOrphanFx struct {
	*ownPortFx
	recipe      string
	skillCopies string
	resolved    string
}

func ownPortNewOrphan(t *testing.T) *ownPortOrphanFx {
	t.Helper()
	f := ownPortNew(t)
	f.dropClaude()
	ownPortWrite(t, filepath.Join(f.project, "AGENTS.md"), []byte("# brief\n"))
	f.manifest("[project]\nname = 'skill-orphans'\n\n[brief]\nrender = false\n\n" +
		"[agents]\nenabled = ['claude']\n\n[recipes.twoskills]\nenabled = true\n")
	o := &ownPortOrphanFx{ownPortFx: f}
	o.recipe = PopulateCatalog(t, f.home, "twoskills", ownPortRecipeTwoSkills)
	for _, skill := range []string{"aa", "bb"} {
		ownPortWrite(t, filepath.Join(o.recipe, "skills", skill, "SKILL.md"), []byte("# "+skill+"\n"))
	}
	o.skillCopies = filepath.Join(f.cache(), ".recipe", "twoskills", "skills")
	o.resolved = filepath.Join(f.cache(), "resolved-skills")
	return o
}

func (o *ownPortOrphanFx) setSkills(skills string) {
	o.t.Helper()
	body := strings.Replace(ownPortRecipeTwoSkills, ownPortBothSkills, skills, 1)
	ownPortWrite(o.t, filepath.Join(o.recipe, "recipe.toml"), []byte(body))
}

func (o *ownPortOrphanFx) seed() Result {
	o.t.Helper()
	r := o.sync()
	ownPortCode(o.t, r, 0)
	if r.Stderr != "" {
		o.t.Fatalf("stderr = %q, want empty", r.Stderr)
	}
	return r
}

func (o *ownPortOrphanFx) wantFile(path, content string) {
	o.t.Helper()
	ownPortFile(o.t, path, []byte(content), "materialized skill")
}

func TestOwnPortDroppedSkillIsPrunedFromEveryMaterializedPlace(t *testing.T) {
	o := ownPortNewOrphan(t)
	o.seed()
	for _, skill := range []string{"aa", "bb"} {
		o.wantFile(filepath.Join(o.skillCopies, skill, "SKILL.md"), "# "+skill+"\n")
		o.wantFile(filepath.Join(o.resolved, skill, "SKILL.md"), "# "+skill+"\n")
	}
	lockPath := filepath.Join(o.project, "ai-specs", ".ai-specs.lock")

	o.setSkills(ownPortOnlyAA)
	o.seed()

	ownPortMissing(t, filepath.Join(o.skillCopies, "bb"), "dropped skill copy")
	ownPortMissing(t, filepath.Join(o.resolved, "bb"), "dropped resolved skill")
	o.wantFile(filepath.Join(o.skillCopies, "aa", "SKILL.md"), "# aa\n")
	o.wantFile(filepath.Join(o.resolved, "aa", "SKILL.md"), "# aa\n")
	if strings.Contains(ReadFile(t, lockPath), "bb") {
		t.Error("lock still mentions the dropped skill")
	}

	before, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	r := o.seed()
	if strings.Contains(r.Stdout, "removed orphaned") {
		t.Errorf("second sync removed something:\n%s", r.Stdout)
	}
	if after, err := os.ReadFile(lockPath); err != nil || !bytes.Equal(before, after) {
		t.Errorf("second sync rewrote the lock (err=%v)", err)
	}
	ownPortMissing(t, filepath.Join(o.resolved, "bb"), "second sync")
}

func TestOwnPortProjectLocalSkillWithTheSameNameSurvives(t *testing.T) {
	o := ownPortNewOrphan(t)
	local := filepath.Join(o.project, "ai-specs", "skills", "bb", "SKILL.md")
	ownPortWrite(t, local, []byte("# local\n"))
	o.seed()
	// The local tier wins the resolved set; the cache copy stays the recipe's.
	o.wantFile(filepath.Join(o.resolved, "bb", "SKILL.md"), "# local\n")

	o.setSkills(ownPortOnlyAA)
	ownPortCode(t, o.sync(), 0)

	ownPortMissing(t, filepath.Join(o.skillCopies, "bb"), "dropped recipe copy")
	o.wantFile(filepath.Join(o.resolved, "bb", "SKILL.md"), "# local\n")
	o.wantFile(local, "# local\n")
}

func TestOwnPortRedirectedRecipeCacheRefusalIsWriteFree(t *testing.T) {
	o := ownPortNewOrphan(t)
	o.seed()
	outside := filepath.Join(o.base, "outside-skills")
	if err := os.Rename(o.skillCopies, outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, o.skillCopies); err != nil {
		t.Fatal(err)
	}
	o.setSkills(ownPortOnlyAA)
	before := ownPortSnaps(t, o.project, o.home, outside)

	r := o.sync()

	ownPortCode(t, r, 1)
	ownPortContains(t, "stderr", r.Stderr, "refuse to write")
	ownPortSame(t, "redirected recipe cache", before, o.project, o.home, outside)
}

func TestOwnPortFreshSkilllessRecipeDoesNotCreateRecipeCache(t *testing.T) {
	o := ownPortNewOrphan(t)
	o.setSkills("[]")
	o.seed()
	ownPortMissing(t, filepath.Join(o.cache(), ".recipe"), "skill-less recipe")
}

func TestOwnPortRedirectedMarkerCannotAuthorizeAPrune(t *testing.T) {
	o := ownPortNewOrphan(t)
	o.seed()
	ownPortWrite(t, filepath.Join(o.skillCopies, "handmade", "SKILL.md"), []byte("# user-authored\n"))
	outside := o.outside("outside")
	record := filepath.Join(outside, "record")
	ownPortWrite(t, record, []byte("handmade\n"))
	marker := filepath.Join(filepath.Dir(o.skillCopies), ".ai-specs-owned-skills")
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(record, marker); err != nil {
		t.Fatal(err)
	}
	before := ownPortSnaps(t, o.project, o.home, outside)

	r := o.sync()

	ownPortCode(t, r, 1)
	ownPortContains(t, "stderr", r.Stderr, marker)
	ownPortSame(t, "redirected marker", before, o.project, o.home, outside)
}

func TestOwnPortUnownedShapedCacheSkillSurvives(t *testing.T) {
	o := ownPortNewOrphan(t)
	o.seed()
	handmade := filepath.Join(o.skillCopies, "handmade", "SKILL.md")
	ownPortWrite(t, handmade, []byte("# hand-authored\n"))
	o.setSkills(ownPortOnlyAA)
	o.seed()
	o.wantFile(handmade, "# hand-authored\n")
}

func TestOwnPortUnrelatedCacheFileLinkDoesNotBlockSync(t *testing.T) {
	o := ownPortNewOrphan(t)
	o.seed()
	notes := filepath.Join(o.base, "notes.md")
	ownPortWrite(t, notes, []byte("notes\n"))
	ownPortSymlink(t, notes, filepath.Join(o.cache(), ".recipe", "README.md"))
	o.seed()
	ownPortFile(t, notes, []byte("notes\n"), "notes")
}

func TestOwnPortStandaloneRejectsRedirectedResolvedSkills(t *testing.T) {
	o := ownPortNewOrphan(t)
	o.seed()
	outside := filepath.Join(o.base, "outside")
	if err := os.Rename(o.resolved, outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, o.resolved); err != nil {
		t.Fatal(err)
	}
	o.setSkills(ownPortOnlyAA)
	before := ownPortSnaps(t, o.project, o.home, outside)

	ownPortCode(t, o.run("sync-agent", "--claude"), 1)
	ownPortSame(t, "redirected resolved-skills", before, o.project, o.home, outside)
}

// ── CLI cache containment ───────────────────────────────────────────────────

const ownPortCommandRecipe = `[recipe]
id = "jd-cmd"
name = "jd-cmd"
description = "containment fixture"
version = "1.0.0"

[provides]
commands = [{ id = "jd-demo", path = "commands/jd-demo.md" }]
`

const ownPortSkillRecipe = `[recipe]
id = "jd-skill"
name = "jd-skill"
description = "containment fixture"
version = "1.0.0"

[provides]
skills = [{ id = "jd-skill-a", source = "bundled" }]
`

func ownPortContainFx(t *testing.T, recipes string) *ownPortFx {
	t.Helper()
	f := ownPortNew(t)
	f.dropClaude()
	ownPortWrite(t, filepath.Join(f.project, "AGENTS.md"), []byte("# brief\n"))
	f.manifest("[project]\nname = 'jd'\n\n[agents]\nenabled = ['claude']\n\n" + recipes)
	return f
}

func TestOwnPortSymlinkedLiveCacheCommandRefusesBeforeWriting(t *testing.T) {
	f := ownPortContainFx(t, "[recipes.jd-cmd]\nenabled = true\nversion = \"1.0.0\"\n")
	rdir := PopulateCatalog(t, f.home, "jd-cmd", ownPortCommandRecipe)
	ownPortWrite(t, filepath.Join(rdir, "commands", "jd-demo.md"), []byte("# jd-demo\n"))
	cmd := filepath.Join(f.cache(), "commands", "jd-demo.md")
	ownPortCode(t, f.sync(), 0)

	outside := f.outside("outside")
	target := filepath.Join(outside, "jd-demo.md")
	ownPortWrite(t, target, []byte("# outside\n"))
	if err := os.Remove(cmd); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, cmd); err != nil {
		t.Fatal(err)
	}
	before := ownPortSnaps(t, f.project, f.home, outside)

	r := f.sync()

	ownPortCode(t, r, 1)
	ownPortContains(t, "stderr", r.Stderr, "refuse to write")
	ownPortSame(t, "live cache command", before, f.project, f.home, outside)
	ownPortFile(t, target, []byte("# outside\n"), "outside command")
}

func TestOwnPortSymlinkedRecipeSkillsDirRefusesStandaloneSyncAgent(t *testing.T) {
	f := ownPortContainFx(t, "[recipes.jd-skill]\nenabled = true\nversion = \"1.0.0\"\n")
	rdir := PopulateCatalog(t, f.home, "jd-skill", ownPortSkillRecipe)
	ownPortWrite(t, filepath.Join(rdir, "skills", "jd-skill-a", "SKILL.md"), []byte("# jd-skill-a\n"))
	skills := filepath.Join(f.cache(), ".recipe", "jd-skill", "skills")
	ownPortCode(t, f.sync(), 0)
	ownPortFile(t, filepath.Join(skills, "jd-skill-a", "SKILL.md"), []byte("# jd-skill-a\n"), "seeded skill")

	outside := f.outside("outside")
	real := filepath.Join(outside, "skills")
	ownPortWrite(t, filepath.Join(real, "jd-skill-a", "SKILL.md"), []byte("# outside\n"))
	ownPortRemoveAll(t, skills)
	if err := os.Symlink(real, skills); err != nil {
		t.Fatal(err)
	}
	before := ownPortSnaps(t, f.project, f.home, outside)

	r := f.run("sync-agent")

	ownPortCode(t, r, 1)
	ownPortContains(t, "stderr", r.Stderr, "refuse to write")
	ownPortSame(t, "redirected recipe skills", before, f.project, f.home, outside)
	ownPortFile(t, filepath.Join(real, "jd-skill-a", "SKILL.md"), []byte("# outside\n"), "outside skill")
}

func TestOwnPortSymlinkedGateBackupsDirRefusesRefreshGates(t *testing.T) {
	f := ownPortContainFx(t, "[recipes.worktree-flow]\nenabled = true\n")
	ownPortCode(t, f.sync(), 0)

	outside := f.outside("outside")
	backups := filepath.Join(f.cache(), "backups")
	if _, err := os.Lstat(backups); err == nil {
		ownPortMkdir(t, filepath.Join(outside, "backups"))
		if err := os.Remove(backups); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(outside, "backups"), backups); err != nil {
		t.Fatal(err)
	}
	before := ownPortSnaps(t, f.project, f.home, outside)

	r := f.run("sync", "--refresh-gates")

	ownPortCode(t, r, 1)
	ownPortContains(t, "stderr", r.Stderr, "refuse to write")
	ownPortSame(t, "gate backups", before, f.project, f.home, outside)
}
