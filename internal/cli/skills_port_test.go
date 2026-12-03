package cli

// Ports of the `skills` verb cases the frozen differentials in skills_test.go do
// not pin (odd/tasks/suite-go-9-skills-deps.md, slice A). Each test names the
// retired tests/test_skills_{add,list,remove}.py case it carries.

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

// portSkill renders a SKILL.md with a one-line description.
func portSkill(name, desc string) string {
	return "---\nname: " + name + "\ndescription: " + desc + "\n---\n# " + name + "\n\nBody.\n"
}

// portProject writes a project holding only the given manifest.
func portProject(t *testing.T, manifest string) string {
	t.Helper()
	proj := t.TempDir()
	skillsWriteFile(t, filepath.Join(proj, "ai-specs", "ai-specs.toml"), manifest)
	return proj
}

func portRun(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Run(args, t.TempDir(), nil, &out, &errOut)
	return code, out.String(), errOut.String()
}

func portReadManifest(t *testing.T, proj string) string {
	t.Helper()
	return readManifest(t, proj)
}

// portDepIDs parses the manifest and returns the [[deps]] ids in order.
func portDepIDs(t *testing.T, proj string) []string {
	t.Helper()
	root, err := toml.Parse([]byte(portReadManifest(t, proj)))
	if err != nil {
		t.Fatalf("manifest is not valid TOML: %v\n%s", err, portReadManifest(t, proj))
	}
	deps, _ := root.Tables("deps")
	var ids []string
	for _, d := range deps {
		id, _ := d.String("id")
		ids = append(ids, id)
	}
	return ids
}

func portDep(t *testing.T, proj, id string) *toml.Table {
	t.Helper()
	root, err := toml.Parse([]byte(portReadManifest(t, proj)))
	if err != nil {
		t.Fatal(err)
	}
	deps, _ := root.Tables("deps")
	for _, d := range deps {
		if got, _ := d.String("id"); got == id {
			return d
		}
	}
	t.Fatalf("dep %q not found in manifest", id)
	return nil
}

// portAdd registers a dep through the verb, with no sync.
func portAdd(t *testing.T, proj, id, url string) {
	t.Helper()
	code, _, stderr := portRun(t, "skills", "add", url, proj, "--id", id, "--no-sync")
	if code != 0 {
		t.Fatalf("skills add %s: exit %d, stderr %q", id, code, stderr)
	}
}

// ── skills add ──

// test_skills_add.SkillsAddCliTests.test_add_rejects_invalid_id
func TestSkillsAddRejectsNonKebabID(t *testing.T) {
	proj := portProject(t, "[project]\nname = \"test\"\n")
	before := portReadManifest(t, proj)

	code, stdout, stderr := portRun(t, "skills", "add", "https://github.com/test/My-Uppercase-Skill",
		proj, "--id", "Uppercase-Is-Not-Kebab", "--no-sync")

	if code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
	if want := "ERROR: derived/provided id is not kebab-case: 'Uppercase-Is-Not-Kebab' — pass --id explicitly.\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if after := portReadManifest(t, proj); after != before {
		t.Errorf("manifest changed by a refused add:\n%s", after)
	}
}

// test_skills_add.SkillsAddCliTests.test_add_refuses_traversal_and_separator_ids
func TestSkillsAddRefusesTraversalAndSeparatorIDs(t *testing.T) {
	for _, badID := range []string{"../pwned", "sub/dir", "/abs", "..", "."} {
		t.Run(badID, func(t *testing.T) {
			proj := portProject(t, "[project]\nname = \"test\"\n")
			before := portReadManifest(t, proj)

			code, stdout, stderr := portRun(t, "skills", "add", "https://github.com/test/repo.git",
				proj, "--id", badID, "--no-sync")

			if code != 2 {
				t.Errorf("exit = %d, want 2 (id %q must be refused)", code, badID)
			}
			if want := "ERROR: refusing invalid dep id: '" + badID + "'\n"; stderr != want {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			after := portReadManifest(t, proj)
			if after != before || strings.Contains(after, "[[deps]]") {
				t.Errorf("manifest written by a refused add:\n%s", after)
			}
		})
	}
}

// portAutoSyncSeam drives `skills add` through the built binary with
// AI_SPECS_GO_BIN pointing at a stub that logs its argv, offline, against the
// vendoring fixture, and returns the stub log path plus the run's evidence.
func portAutoSyncSeam(t *testing.T, executable bool) (proj, log string, stdout, stderr []byte, code int) {
	t.Helper()
	bin, root := smokeSetup(t)
	home := skillsListHome(t, root)
	_, _, fixtureRoot := skillsAddFixtures(t, root)
	proj = t.TempDir()
	skillsWriteFile(t, filepath.Join(proj, "ai-specs", "ai-specs.toml"), addManifestOK)

	base := t.TempDir()
	log = filepath.Join(base, "argv.log")
	stub := filepath.Join(base, "ai-specs-stub")
	mode := os.FileMode(0o644)
	if executable {
		mode = 0o755
	}
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + log + "\nexit 0\n"
	if err := os.WriteFile(stub, []byte(script), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stub, mode); err != nil { // the umask must not decide the mode under test
		t.Fatal(err)
	}

	env := append(skillsAddEnv(home, "", fixtureRoot), "AI_SPECS_GO_BIN="+stub, "AI_SPECS_GATE_OFFLINE=1")
	stdout, stderr, code = runOne(bin,
		[]string{"skills", "add", "https://github.com/kepano/obsidian-skills", proj, "--subdir", "skills/defuddle"},
		env, t.TempDir())
	return proj, log, stdout, stderr, code
}

// test_skills_add.AutoSyncRouteTests.test_auto_sync_runs_natively_even_with_a_usable_seam
func TestSkillsAddAutoSyncNeverExecutesAUsableSeamStub(t *testing.T) {
	proj, log, stdout, stderr, code := portAutoSyncSeam(t, true)

	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(string(stdout), "▸ ai-specs sync") {
		t.Errorf("stdout = %q, want the sync banner", stdout)
	}
	if _, err := os.Stat(log); err == nil {
		data, _ := os.ReadFile(log)
		t.Errorf("the native route executed the legacy seam stub: %q", data)
	}
	if !isDirectory(filepath.Join(proj, "ai-specs", ".deps", "obsidian-skills")) {
		t.Error("the native sync did not vendor ai-specs/.deps/obsidian-skills")
	}
	if fi, err := os.Stat(filepath.Join(proj, "ai-specs", ".ai-specs.lock")); err != nil || !fi.Mode().IsRegular() {
		t.Errorf("the native sync did not write the lock: %v", err)
	}
}

// test_skills_add.AutoSyncRouteTests.test_auto_sync_ignores_a_non_executable_seam
func TestSkillsAddAutoSyncIgnoresANonExecutableSeam(t *testing.T) {
	_, log, stdout, stderr, code := portAutoSyncSeam(t, false)

	if _, err := os.Stat(log); err == nil {
		t.Error("an unusable seam was executed")
	}
	if !strings.Contains(string(stdout), "▸ ai-specs sync") {
		t.Errorf("stdout = %q, want the sync banner (stderr %q)", stdout, stderr)
	}
	if code != 0 {
		t.Errorf("exit = %d, stderr = %q", code, stderr)
	}
}

// ── skills list ──

// portListHome is a synthetic home whose catalog holds one skill, so the
// catalog section does not depend on the shipped catalog.
func portListHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	skillsWriteFile(t, filepath.Join(home, "catalog", "skills", "cat-skill", "SKILL.md"),
		portSkill("cat-skill", "A catalog skill"))
	return home
}

func portList(t *testing.T, home, proj string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Run([]string{"skills", "list", proj}, home, nil, &out, &errOut)
	return code, out.String(), errOut.String()
}

const portVendoredDep = `[project]
name = "test"

[[deps]]
id = "vendored-skill"
source = "https://github.com/test/repo.git"
scope = ["root"]
`

// test_skills_list.SkillsListTests.test_lists_deps_local_and_catalog
func TestSkillsListRendersDepsLocalAndCatalogTogether(t *testing.T) {
	proj := portProject(t, portVendoredDep)
	skillsWriteFile(t, filepath.Join(proj, "ai-specs", "skills", "local-skill", "SKILL.md"),
		portSkill("local-skill", "A local skill description"))

	code, out, stderr := portList(t, portListHome(t), proj)

	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{
		"  vendored-skill\n    source:     https://github.com/test/repo.git\n",
		"  local-skill\n    A local skill description\n",
		"  cat-skill\n    A catalog skill\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout missing %q:\n%s", want, out)
		}
	}
}

// test_skills_list.SkillsListTests.test_malformed_manifest_no_traceback
func TestSkillsListMalformedManifestLeaksNoTraceback(t *testing.T) {
	proj := portProject(t, "[project]\nname = \"test\"\n[[deps]]\nid = \n")

	_, out, stderr := portList(t, portListHome(t), proj)

	for _, leak := range []string{"Traceback (most recent call last)", "tomllib.TOMLDecodeError"} {
		if strings.Contains(out+stderr, leak) {
			t.Errorf("output leaks %q:\nstdout %q\nstderr %q", leak, out, stderr)
		}
	}
	if !strings.Contains(stderr, "manifest invalid") {
		t.Errorf("stderr = %q, want the one-line manifest diagnostic", stderr)
	}
}

// test_skills_list.SkillsListTests.test_local_skills_excludes_registered_deps
func TestSkillsListLocalSectionExcludesVendoredDeps(t *testing.T) {
	proj := portProject(t, portVendoredDep)
	skillsWriteFile(t, filepath.Join(proj, "ai-specs", "skills", "local-skill", "SKILL.md"),
		portSkill("local-skill", "Real local skill"))
	skillsWriteFile(t, filepath.Join(proj, "ai-specs", ".deps", "vendored-skill", "skills", "vendored-skill", "SKILL.md"),
		portSkill("vendored-skill", "Vendored desc"))

	code, out, stderr := portList(t, portListHome(t), proj)

	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	_, afterLocal, ok := strings.Cut(out, "Local skills")
	if !ok {
		t.Fatalf("no Local skills section:\n%s", out)
	}
	local, _, _ := strings.Cut(afterLocal, "Available catalog")
	if strings.Contains(local, "vendored-skill") {
		t.Errorf("local section lists a vendored dep:\n%s", local)
	}
	if !strings.Contains(local, "local-skill") {
		t.Errorf("local section misses the real local skill:\n%s", local)
	}
}

// test_skills_list.SkillsListTests.test_dep_status_not_synced_ignores_stale_skills_dir
func TestSkillsListStaleLegacyCopyIsNotInstalled(t *testing.T) {
	proj := portProject(t, portVendoredDep)
	skillsWriteFile(t, filepath.Join(proj, "ai-specs", "skills", "vendored-skill", "SKILL.md"),
		portSkill("vendored-skill", "Stale legacy copy"))

	code, out, stderr := portList(t, portListHome(t), proj)

	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(out, "✗ not synced") {
		t.Errorf("stdout lacks the not-synced status:\n%s", out)
	}
	if strings.Contains(out, "✓ installed") {
		t.Errorf("a legacy copy under ai-specs/skills/ counted as installed:\n%s", out)
	}
}

// ── skills remove ──

// portTwoDeps builds a project with the given ids registered through `skills
// add`, so the manifest carries the verb's real array fields.
func portTwoDeps(t *testing.T, ids ...string) string {
	t.Helper()
	proj := portProject(t, "[project]\nname = \"test\"\n")
	for _, id := range ids {
		portAdd(t, proj, id, "https://github.com/test/"+id+".git")
	}
	return proj
}

func portRemove(t *testing.T, id, proj string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Run([]string{"skills", "remove", id, proj}, t.TempDir(), nil, &out, &errOut)
	return code, out.String(), errOut.String()
}

func portStrings(t *testing.T, tbl *toml.Table, key string) []string {
	t.Helper()
	arr, _ := tbl.Array(key)
	var out []string
	for _, v := range arr {
		s, _ := v.(string)
		out = append(out, s)
	}
	return out
}

// test_skills_remove.SkillsRemoveCliTests.test_remove_last_dep_with_array_fields
func TestSkillsRemoveLastDepKeepsTheSurvivorIntact(t *testing.T) {
	proj := portTwoDeps(t, "first-skill", "second-skill")

	code, _, stderr := portRemove(t, "second-skill", proj)

	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if got := portDepIDs(t, proj); !reflect.DeepEqual(got, []string{"first-skill"}) {
		t.Fatalf("deps = %v, want [first-skill]", got)
	}
	survivor := portDep(t, proj, "first-skill")
	if src, _ := survivor.String("source"); src != "https://github.com/test/first-skill.git" {
		t.Errorf("survivor source = %q", src)
	}
	if got := portStrings(t, survivor, "scope"); !reflect.DeepEqual(got, []string{"root"}) {
		t.Errorf("survivor scope = %v", got)
	}
	if got := portStrings(t, survivor, "auto_invoke"); !reflect.DeepEqual(got, []string{"When working on first-skill"}) {
		t.Errorf("survivor auto_invoke = %v", got)
	}
	root, _ := toml.Parse([]byte(portReadManifest(t, proj)))
	project, _ := root.Table("project")
	for _, leaked := range []string{"scope", "auto_invoke", "vendor_attribution"} {
		if _, ok := project.Get(leaked); ok {
			t.Errorf("%q leaked into [project]", leaked)
		}
	}
	if strings.Contains(portReadManifest(t, proj), "second-skill") {
		t.Errorf("removed id still in the manifest:\n%s", portReadManifest(t, proj))
	}
}

// test_skills_remove.SkillsRemoveCliTests.test_remove_middle_dep
func TestSkillsRemoveMiddleDepKeepsBothNeighbours(t *testing.T) {
	proj := portTwoDeps(t, "alpha", "beta", "gamma")

	code, _, stderr := portRemove(t, "beta", proj)

	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if got := portDepIDs(t, proj); !reflect.DeepEqual(got, []string{"alpha", "gamma"}) {
		t.Fatalf("deps = %v, want [alpha gamma]", got)
	}
	for _, id := range []string{"alpha", "gamma"} {
		dep := portDep(t, proj, id)
		if src, _ := dep.String("source"); src != "https://github.com/test/"+id+".git" {
			t.Errorf("%s source = %q", id, src)
		}
		if got := portStrings(t, dep, "auto_invoke"); !reflect.DeepEqual(got, []string{"When working on " + id}) {
			t.Errorf("%s auto_invoke = %v", id, got)
		}
	}
}

// test_skills_remove.SkillsRemoveCliTests.test_remove_substring_id_does_not_remove_superstring
func TestSkillsRemoveSubstringIDKeepsTheSuperstring(t *testing.T) {
	proj := portProject(t, "[project]\nname = \"test\"\n")
	portAdd(t, proj, "foo", "https://github.com/test/foo.git")
	portAdd(t, proj, "foo-bar", "https://github.com/test/foobar.git")

	code, _, stderr := portRemove(t, "foo", proj)

	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if got := portDepIDs(t, proj); !reflect.DeepEqual(got, []string{"foo-bar"}) {
		t.Errorf("deps = %v, want [foo-bar]", got)
	}
}

// test_skills_remove.SkillsRemoveCliTests.test_remove_tolerates_already_invalid_manifest
func TestSkillsRemoveToleratesAnAlreadyInvalidManifest(t *testing.T) {
	proj := portProject(t, "[project]\nname = \"test\"\nbroken line\n[[deps]]\nid = \"my-skill\"\n")

	code, stdout, stderr := portRemove(t, "my-skill", proj)

	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "  ✓ removed [[deps]] 'my-skill' from ") {
		t.Errorf("stdout = %q, want the removal line", stdout)
	}
	if got := portReadManifest(t, proj); strings.Contains(got, "[[deps]]") {
		t.Errorf("[[deps]] still in the manifest:\n%s", got)
	}
}

// test_skills_remove.SkillsRemoveCliTests.test_remove_preserves_multiline_string_blank_lines
func TestSkillsRemovePreservesBlankLinesInsideAMultilineString(t *testing.T) {
	proj := portProject(t, "[project]\nname = \"test\"\n\n[other]\nnotes = \"\"\"\nfirst\n\n\nthird\n\"\"\"\n\n"+
		"[[deps]]\nid = \"my-skill\"\nsource = \"https://github.com/test/repo.git\"\n")

	code, _, stderr := portRemove(t, "my-skill", proj)

	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	root, err := toml.Parse([]byte(portReadManifest(t, proj)))
	if err != nil {
		t.Fatalf("manifest is not valid TOML after removal: %v", err)
	}
	other, _ := root.Table("other")
	if notes, _ := other.String("notes"); notes != "first\n\n\nthird\n" {
		t.Errorf("notes = %q, blank lines inside an untouched multi-line string were collapsed", notes)
	}
	if deps, ok := root.Tables("deps"); ok && len(deps) != 0 {
		t.Errorf("deps = %d entries, want none", len(deps))
	}
}

// test_skills_remove.SkillsRemoveCliTests.test_remove_invalid_result_restores_manifest
func TestSkillsRemoveInvalidResultLeavesTheManifestIntact(t *testing.T) {
	// The first [[deps]] sits inside a multi-line string of [other]; deleting
	// that segment cuts the string open.
	proj := portProject(t, "[other]\ndoc = \"\"\"\n[[deps]]\nid = \"my-skill\"\ninner\n\"\"\"\n\n[[deps]]\nid = \"my-skill\"\n")
	before := portReadManifest(t, proj)

	code, stdout, stderr := portRemove(t, "my-skill", proj)

	if code != 1 {
		t.Errorf("exit = %d, want 1 (a removal that would produce invalid TOML must fail)", code)
	}
	if want := "ERROR: removing skill 'my-skill' would produce invalid TOML: "; !strings.HasPrefix(stderr, want) {
		t.Errorf("stderr = %q, want prefix %q", stderr, want)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if after := portReadManifest(t, proj); after != before {
		t.Errorf("manifest bytes were modified by a refused removal:\n before %q\n after  %q", before, after)
	}
}

// test_skills_remove.SkillsRemoveCliTests.test_remove_refuses_traversal_id_and_preserves_outside_tree
func TestSkillsRemoveRefusesARegisteredTraversalIDAndKeepsTheOutsideTree(t *testing.T) {
	manifest := "[project]\nname = \"test\"\n\n[[deps]]\nid = \"../../pwned\"\n" +
		"source = \"https://github.com/test/repo.git\"\nscope = [\"root\"]\n\n" +
		"[[deps]]\nid = \"real-skill\"\nsource = \"https://github.com/test/real.git\"\nscope = [\"root\"]\n"
	proj := portProject(t, manifest)
	keep := filepath.Join(proj, "pwned", "keep-me.txt")
	skillsWriteFile(t, keep, "data")

	code, stdout, stderr := portRemove(t, "../../pwned", proj)

	if code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
	if want := "ERROR: refusing invalid dep id: '../../pwned'\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if data, err := os.ReadFile(keep); err != nil || string(data) != "data" {
		t.Errorf("a path outside ai-specs/.deps was touched: %v %q", err, data)
	}
	if got := portReadManifest(t, proj); got != manifest {
		t.Errorf("manifest changed by a refused removal:\n%s", got)
	}
}

// test_skills_remove.SkillsRemoveCliTests.test_remove_refuses_separator_and_dot_ids
func TestSkillsRemoveRefusesSeparatorAndDotIDs(t *testing.T) {
	manifest := "[project]\nname = \"test\"\n\n[[deps]]\nid = \"real-skill\"\n" +
		"source = \"https://github.com/test/real.git\"\nscope = [\"root\"]\n"
	for _, badID := range []string{"..", ".", "sub/dir", "/etc", `back\slash`} {
		t.Run(badID, func(t *testing.T) {
			proj := portProject(t, manifest)

			code, stdout, stderr := portRemove(t, badID, proj)

			if code != 2 {
				t.Errorf("exit = %d, want 2 (id %q must be refused)", code, badID)
			}
			if want := "ERROR: refusing invalid dep id: '" + badID + "'\n"; stderr != want {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if got := portReadManifest(t, proj); got != manifest {
				t.Errorf("manifest changed by a refused removal:\n%s", got)
			}
		})
	}
}
