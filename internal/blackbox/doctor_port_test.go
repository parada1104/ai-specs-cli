// Ported from tests/test_doctor.py and tests/test_doctor_readonly.py: the doctor
// cases with no Go counterpart, driven through the process boundary. Pure check
// logic stays pinned by the internal/doctor unit tests that retired the rest.
package blackbox

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var (
	docPortRowRe     = regexp.MustCompile(`(?m)^[ \t]*(OK|INFO|WARN|ERROR)[ \t]+(\S+)[ \t]+(.*)$`)
	docPortSummaryRe = regexp.MustCompile(`(?m)^Summary: \d+ OK, \d+ INFO, \d+ WARN, (\d+) ERROR$`)
	docPortEnabledRe = regexp.MustCompile(`(?m)^enabled\s*=\s*\[.*?\][ \t]*$`)
)

type docPortRow struct{ sev, name, body string }

func docPortRows(out string) []docPortRow {
	var rows []docPortRow
	for _, m := range docPortRowRe.FindAllStringSubmatch(out, -1) {
		rows = append(rows, docPortRow{m[1], m[2], m[3]})
	}
	return rows
}

func docPortNamed(out, name string) []docPortRow {
	var rows []docPortRow
	for _, r := range docPortRows(out) {
		if r.name == name {
			rows = append(rows, r)
		}
	}
	return rows
}

// docPortWantRow fails unless a rendered row has this severity and name and a
// body (message plus guidance) containing every part.
func docPortWantRow(t *testing.T, out, sev, name string, parts ...string) docPortRow {
	t.Helper()
	for _, r := range docPortNamed(out, name) {
		if r.sev == sev && !slices.ContainsFunc(parts, func(p string) bool { return !strings.Contains(r.body, p) }) {
			return r
		}
	}
	t.Fatalf("no %s %s row containing %q in:\n%s", sev, name, parts, out)
	return docPortRow{}
}

func docPortWantExit(t *testing.T, res Result, want int) {
	t.Helper()
	if res.Code != want {
		t.Fatalf("exit = %d, want %d:\n%s", res.Code, want, res.Output())
	}
}

type docPortFx struct {
	t             *testing.T
	project, home string
}

// docPortEmpty is an empty project dir plus an isolated home; a sequence of
// commands needs one shared home (see Options.Home).
func docPortEmpty(t *testing.T) *docPortFx {
	t.Helper()
	base := TempDir(t)
	f := &docPortFx{t: t, home: isolatedHomeIn(t, base, true), project: filepath.Join(base, "project")}
	mustMkdir(t, f.project)
	return f
}

// docPortNew mirrors ai_specs_init: a CLI init, then [agents].enabled patched.
func docPortNew(t *testing.T, agents ...string) *docPortFx {
	t.Helper()
	f := docPortEmpty(t)
	f.initProject(agents...)
	return f
}

func (f *docPortFx) initProject(agents ...string) {
	f.t.Helper()
	f.must("init")
	text := ReadFile(f.t, f.manifest())
	if !docPortEnabledRe.MatchString(text) {
		f.t.Fatalf("no [agents].enabled line to patch in:\n%s", text)
	}
	quoted := make([]string, len(agents))
	for i, agent := range agents {
		quoted[i] = strconv.Quote(agent)
	}
	WriteFile(f.t, f.manifest(), docPortEnabledRe.ReplaceAllLiteralString(text, "enabled = ["+strings.Join(quoted, ", ")+"]"))
}

func (f *docPortFx) path(rel string) string { return filepath.Join(f.project, filepath.FromSlash(rel)) }
func (f *docPortFx) manifest() string       { return f.path("ai-specs/ai-specs.toml") }
func (f *docPortFx) cache(rel string) string {
	return filepath.Join(CacheProjectDir(f.t, f.project, f.home), filepath.FromSlash(rel))
}
func (f *docPortFx) appendManifest(s string) {
	WriteFile(f.t, f.manifest(), ReadFile(f.t, f.manifest())+s)
}
func (f *docPortFx) run(args ...string) Result {
	f.t.Helper()
	return RunWith(f.t, f.project, Options{Home: f.home}, args...)
}
func (f *docPortFx) doctor() Result { return f.run("doctor") }
func (f *docPortFx) must(args ...string) {
	f.t.Helper()
	docPortWantExit(f.t, f.run(args...), 0)
}

func docPortSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			snap[rel] = "symlink -> " + target
		case info.IsDir():
			snap[rel] = "dir " + info.Mode().String()
		default:
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			snap[rel] = fmt.Sprintf("file %s %x", info.Mode(), sha256.Sum256(data))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return snap
}

func docPortDelta(before, after map[string]string) []string {
	var lines []string
	for rel, was := range before {
		if now, ok := after[rel]; !ok {
			lines = append(lines, "removed: "+rel)
		} else if now != was {
			lines = append(lines, "changed: "+rel+"\n  before="+was+"\n  after ="+now)
		}
	}
	for rel := range after {
		if _, ok := before[rel]; !ok {
			lines = append(lines, "added: "+rel)
		}
	}
	sort.Strings(lines)
	return lines
}

// docPortDoctorReadOnly runs doctor and fails when it changed the project tree
// or the install home (paths, modes, contents, symlink targets).
func docPortDoctorReadOnly(t *testing.T, f *docPortFx) Result {
	t.Helper()
	beforeProject, beforeHome := docPortSnapshot(t, f.project), docPortSnapshot(t, f.home)
	res := f.doctor()
	if delta := docPortDelta(beforeProject, docPortSnapshot(t, f.project)); len(delta) > 0 {
		t.Errorf("doctor modified the project tree:\n%s\nstderr=%q", strings.Join(delta, "\n"), res.Stderr)
	}
	if delta := docPortDelta(beforeHome, docPortSnapshot(t, f.home)); len(delta) > 0 {
		t.Errorf("doctor modified the install home:\n%s\nstderr=%q", strings.Join(delta, "\n"), res.Stderr)
	}
	return res
}

func docPortGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// test_doctor.py::test_help_lists_doctor
func TestDocPortHelpListsDoctor(t *testing.T) {
	res := RunWith(t, "", Options{NoProjectPath: true}, "help")
	docPortWantExit(t, res, 0)
	if !strings.Contains(res.Stdout, "doctor") || !strings.Contains(strings.ToLower(res.Stdout), "diagnose") {
		t.Errorf("help must list doctor with a diagnose description:\n%s", res.Stdout)
	}
}

// test_doctor.py: test_doctor_accepts_target_path, test_manifest_exists_reports_ok,
// test_agents_md_exists_reports_ok, test_no_enabled_agents_reports_warn,
// test_bundled_skills_present_reports_ok, test_bundled_commands_present_reports_ok,
// test_bundled_command_present_reports_ok_by_name, test_no_mcp_servers_reports_warn,
// test_healthy_project_exits_zero, test_doctor_no_hook_recipes_quiet.
func TestDocPortHealthyInitProject(t *testing.T) {
	f := docPortNew(t)
	res := f.doctor()
	docPortWantExit(t, res, 0)
	if res.Stderr != "" {
		t.Errorf("stderr = %q, want empty", res.Stderr)
	}
	for _, want := range []string{"\nai-specs doctor\n", "  target: " + f.project + "\n"} {
		if !strings.Contains(res.Stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, res.Stdout)
		}
	}
	docPortWantRow(t, res.Stdout, "OK", "manifest", "ai-specs/ai-specs.toml found")
	docPortWantRow(t, res.Stdout, "OK", "agents-md", "AGENTS.md found")
	docPortWantRow(t, res.Stdout, "WARN", "agents", "no agents enabled")
	docPortWantRow(t, res.Stdout, "WARN", "mcp", "no [mcp.*] entries declared")
	for _, skill := range []string{"context-precedence", "harness-lifecycle", "harness-migrate", "harness-recipes", "harness-skills-deps", "session-bootstrap", "skill-creator", "skill-sync"} {
		docPortWantRow(t, res.Stdout, "OK", "bundled-skill", ".bundled/skills/"+skill+" present")
	}
	for _, command := range []string{"rules-audit", "skills-as-rules"} {
		docPortWantRow(t, res.Stdout, "OK", "bundled-commands", ".bundled/commands/"+command+".md present")
	}
	if rows := docPortNamed(res.Stdout, "gate-provenance"); len(rows) != 0 {
		t.Errorf("a project without hook recipes must have no gate-provenance rows: %+v", rows)
	}
	if m := docPortSummaryRe.FindStringSubmatch(res.Stdout); m == nil || m[1] != "0" {
		t.Errorf("want a Summary line with 0 ERROR:\n%s", res.Stdout)
	}
}

// test_doctor.py::test_doctor_is_read_only and the whole of test_doctor_readonly.py.
func TestDocPortDoctorWritesNothing(t *testing.T) {
	frame := func(t *testing.T, res Result) {
		t.Helper()
		for _, want := range []string{"ai-specs doctor", "  target: ", "Summary: "} {
			if !strings.Contains(res.Stdout, want) {
				t.Errorf("stdout lacks %q:\n%s", want, res.Stdout)
			}
		}
	}

	t.Run("initialized project", func(t *testing.T) {
		res := docPortDoctorReadOnly(t, docPortNew(t))
		docPortWantExit(t, res, 0)
		frame(t, res)
	})

	t.Run("unsynced two-agent project with recipes", func(t *testing.T) {
		f := docPortEmpty(t)
		WriteFile(t, f.manifest(), "[project]\nname = 'doctor-readonly'\n\n[agents]\nenabled = ['claude', 'pi']\n\n"+
			"[recipes.vcs-flow]\nenabled = true\n\n[recipes.worktree-flow]\nenabled = true\n")
		mustMkdir(t, f.path("ai-specs/skills"))
		mustMkdir(t, f.path("ai-specs/commands"))

		res := docPortDoctorReadOnly(t, f)
		frame(t, res)
		m := docPortSummaryRe.FindStringSubmatch(res.Stdout)
		if m == nil {
			t.Fatalf("no Summary line in stdout:\n%s", res.Stdout)
		}
		want := 0
		if m[1] != "0" {
			want = 1
		}
		if res.Code != want {
			t.Errorf("exit = %d, want %d for %q", res.Code, want, m[0])
		}
	})
}

// test_doctor.py: test_agents_md_missing_reports_error, test_manifest_missing_reports_error,
// test_project_with_errors_exits_nonzero, test_unknown_enabled_agent_reports_error,
// test_enabled_agent_output_missing_reports_error, test_render_disabled_missing_agents_md_reports_error,
// test_instruction_symlink_invalid_reports_error, test_bundled_skill_missing_reports_error,
// test_bundled_command_missing_reports_error, test_invalid_agent_exits_nonzero.
func TestDocPortErrorsFailTheRun(t *testing.T) {
	cases := []struct {
		name       string
		setup      func(f *docPortFx)
		check, sev string
		parts      []string
	}{
		{"manifest missing", func(f *docPortFx) {}, "manifest", "ERROR", []string{"missing", "init"}},
		{"AGENTS.md missing", func(f *docPortFx) {
			WriteFile(f.t, f.manifest(), "[project]\nname = \"orphan\"\n")
		}, "agents-md", "ERROR", []string{"AGENTS.md missing", "sync"}},
		{"AGENTS.md missing with render disabled", func(f *docPortFx) {
			f.initProject()
			if err := os.Remove(f.path("AGENTS.md")); err != nil {
				f.t.Fatal(err)
			}
			f.appendManifest("\n[brief]\nrender = false\n")
		}, "agents-md", "ERROR", []string{"brief.render = false"}},
		{"unknown agent", func(f *docPortFx) { f.initProject("fakerobot") },
			"agents", "ERROR", []string{"unsupported agent: fakerobot"}},
		{"enabled agent output missing", func(f *docPortFx) {
			f.initProject("claude")
			if err := os.Remove(f.path("AGENTS.md")); err != nil {
				f.t.Fatal(err)
			}
		}, "CLAUDE.md", "ERROR", []string{"missing"}},
		{"instruction symlink replaced by a file", func(f *docPortFx) {
			f.initProject("claude")
			f.must("sync-agent")
			if err := os.Remove(f.path("CLAUDE.md")); err != nil {
				f.t.Fatal(err)
			}
			WriteFile(f.t, f.path("CLAUDE.md"), "stale content")
		}, "CLAUDE.md", "ERROR", []string{"not a symlink"}},
		{"bundled skill missing from the cache", func(f *docPortFx) {
			f.initProject()
			if err := os.RemoveAll(f.cache(".bundled/skills/skill-sync")); err != nil {
				f.t.Fatal(err)
			}
		}, "bundled-skill", "ERROR", []string{"skill-sync"}},
		{"bundled command missing from the cache", func(f *docPortFx) {
			f.initProject()
			if err := os.Remove(f.cache(".bundled/commands/rules-audit.md")); err != nil {
				f.t.Fatal(err)
			}
		}, "bundled-commands", "ERROR", []string{"rules-audit", "sync"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := docPortEmpty(t)
			tc.setup(f)
			res := f.doctor()
			docPortWantExit(t, res, 1)
			docPortWantRow(t, res.Stdout, tc.sev, tc.check, tc.parts...)
		})
	}
}

// test_doctor.py: test_enabled_agent_output_present_reports_ok, test_pi_output_present_reports_ok,
// test_instruction_symlink_valid_reports_ok, test_skill_symlink_valid_reports_ok,
// test_copied_skill_directory_valid_reports_ok, test_stale_commands_reports_warn.
func TestDocPortSyncedAgentsAreHealthy(t *testing.T) {
	cases := []struct {
		agent string
		rows  []docPortRow
	}{
		{"claude", []docPortRow{{"OK", "CLAUDE.md", "symlink valid"}, {"OK", ".claude/skills", "symlink valid"}}},
		{"pi", []docPortRow{{"OK", ".pi/skills", "symlink valid"}}},
		{"opencode", []docPortRow{{"OK", ".opencode/skills", "copied skill directory present"}}},
	}
	for _, tc := range cases {
		t.Run(tc.agent, func(t *testing.T) {
			f := docPortNew(t, tc.agent)
			f.must("sync-agent")
			res := f.doctor()
			docPortWantExit(t, res, 0)
			docPortWantRow(t, res.Stdout, "OK", "agents", "enabled: "+tc.agent)
			for _, row := range tc.rows {
				docPortWantRow(t, res.Stdout, row.sev, row.name, row.body)
			}
		})
	}

	// The Python case asserted "WARN" and "stale" anywhere in stdout and passed on
	// the unrelated `managed_stale` brief state. The contract the Go unit test
	// TestCheckAgentCommands/user-commands-are-not-stale pins is that a user file
	// is not stale; assert that on the rendered row.
	t.Run("an extra user command is not stale", func(t *testing.T) {
		f := docPortNew(t, "opencode")
		f.must("sync-agent")
		WriteFile(t, f.path(".opencode/commands/user-extra.md"), "# user\n")
		// Resync must preserve user-extra.md with a notice and doctor must stay green.
		synced := f.run("sync")
		docPortWantExit(t, synced, 0)
		if !strings.Contains(synced.Stderr, "! preserved non-managed file .opencode/commands/user-extra.md") {
			t.Errorf("sync stderr missing preservation notice:\n%s", synced.Stderr)
		}
		if got := ReadFile(t, f.path(".opencode/commands/user-extra.md")); got != "# user\n" {
			t.Errorf("user-extra.md changed: %q", got)
		}
		res := f.doctor()
		docPortWantExit(t, res, 0)
		docPortWantRow(t, res.Stdout, "OK", ".opencode/commands", "in sync")
		for _, row := range docPortNamed(res.Stdout, ".opencode/commands") {
			if row.sev != "OK" {
				t.Errorf(".opencode/commands row = %+v, want OK", row)
			}
		}
	})
}

// test_doctor.py: test_pi_is_in_platform_dict, test_pi_not_rejected_as_unknown_agent,
// test_omp_is_in_platform_dict, test_omp_not_rejected_as_unknown_agent, test_mcp_config_present_reports_ok,
// test_mcp_config_missing_reports_error, and the PlatformGetTests: pi_skills_dir, pi_mcp_config_path,
// pi_mcp_key, pi_instructions_path_empty, pi_commands_dir_empty, pi_agents_dir_empty, omp_skills_dir,
// omp_mcp_config_path, omp_mcp_key, omp_instructions_path_native_slot, omp_commands_dir,
// omp_agents_dir_empty, opencode_mcp_key_unchanged. Also the (iii) mcp-pi / mcp-omp check names.
func TestDocPortMcpConfigPerAgent(t *testing.T) {
	cases := []struct {
		agent, config, key string
		present, absent    []string
	}{
		{"claude", ".mcp.json", "mcpServers", []string{"CLAUDE.md", ".claude/skills"}, nil},
		{"pi", ".pi/mcp.json", "mcpServers", []string{".pi/skills"}, []string{".pi/commands", ".pi/agents"}},
		{"omp", ".omp/mcp.json", "mcpServers", []string{".omp/skills", ".omp/commands", ".omp/AGENTS.md"}, []string{".omp/agents"}},
		{"opencode", "opencode.json", "mcp", []string{".opencode/skills"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.agent, func(t *testing.T) {
			f := docPortNew(t, tc.agent)
			f.appendManifest("\n[mcp.demo]\ncommand = \"npx\"\n")

			before := f.doctor()
			docPortWantExit(t, before, 1)
			docPortWantRow(t, before.Stdout, "ERROR", "mcp-"+tc.agent, tc.config+" missing")
			docPortWantRow(t, before.Stdout, "OK", "agents", "enabled: "+tc.agent)
			if strings.Contains(strings.ToLower(before.Stdout), "unsupported agent") {
				t.Errorf("%s must not be rejected as an unsupported agent:\n%s", tc.agent, before.Stdout)
			}
			for _, name := range tc.present {
				if len(docPortNamed(before.Stdout, name)) == 0 {
					t.Errorf("no %s check rendered:\n%s", name, before.Stdout)
				}
			}
			for _, name := range tc.absent {
				if rows := docPortNamed(before.Stdout, name); len(rows) != 0 {
					t.Errorf("%s must render no check: %+v", name, rows)
				}
			}
			if tc.agent == "pi" {
				for _, row := range docPortRows(before.Stdout) {
					if strings.HasSuffix(row.name, ".md") && row.name != "AGENTS.md" {
						t.Errorf("pi has no instructions file, got check %q", row.name)
					}
				}
			}

			f.must("sync-agent")
			var data map[string]any
			if err := json.Unmarshal([]byte(ReadFile(t, f.path(tc.config))), &data); err != nil {
				t.Fatalf("%s: %v", tc.config, err)
			}
			if servers, _ := data[tc.key].(map[string]any); servers["demo"] == nil {
				t.Errorf("%s: server demo not under %q: %v", tc.config, tc.key, data)
			}
			if tc.key == "mcp" {
				if _, ok := data["mcpServers"]; ok {
					t.Errorf("%s must not carry an mcpServers key: %v", tc.config, data)
				}
			}
			after := f.doctor()
			docPortWantExit(t, after, 0)
			docPortWantRow(t, after.Stdout, "OK", "mcp-"+tc.agent, tc.config+" present")
		})
	}
}

// test_doctor.py: test_tracked_bundled_leftover_warns_without_git_rm and
// test_tracked_bundled_command_leftover_warns_without_git_rm. The skill variant had
// no Go counterpart; internal/blackbox TestExtCleanPortDoctorFindsTrackedCommandWithMissingWorkingTreeCopy
// never asserted the WARN severity, the remedy or the untouched index.
func TestDocPortTrackedBundledLeftover(t *testing.T) {
	cases := []struct {
		name, rel, leftover, remedy, asset string
	}{
		{"skill", "ai-specs/skills/skill-creator", "ai-specs/skills/skill-creator/SKILL.md", "git rm -r --cached", "skill-creator"},
		{"command", "ai-specs/commands/rules-audit.md", "ai-specs/commands/rules-audit.md", "git rm --cached", "rules-audit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := docPortEmpty(t)
			docPortGit(t, f.project, "init", "-q")
			f.initProject()
			WriteFile(t, f.path(tc.leftover), "# leftover\n")
			docPortGit(t, f.project, "add", "-A")
			docPortGit(t, f.project, "commit", "-qm", "track bundled leftover")
			if err := os.RemoveAll(f.path(tc.rel)); err != nil {
				t.Fatal(err)
			}
			before := docPortGit(t, f.project, "ls-files", "-s")
			if !strings.Contains(before, tc.leftover) {
				t.Fatalf("setup: %s is not tracked:\n%s", tc.leftover, before)
			}

			res := f.doctor()
			docPortWantRow(t, res.Stdout, "WARN", "tracked-bundled-leftover", tc.remedy, tc.asset)
			if after := docPortGit(t, f.project, "ls-files", "-s"); after != before {
				t.Errorf("doctor changed the git index:\nbefore:\n%s\nafter:\n%s", before, after)
			}
		})
	}
}

// test_doctor.py::test_empty_ai_specs_commands_dir_is_healthy
func TestDocPortEmptyAISpecsCommandsDirIsHealthy(t *testing.T) {
	f := docPortNew(t)
	if err := os.RemoveAll(f.path("ai-specs/commands")); err != nil {
		t.Fatal(err)
	}
	res := f.doctor()
	docPortWantExit(t, res, 0)
	for _, line := range strings.Split(res.Stdout, "\n") {
		if (strings.Contains(line, "bundled-command") || strings.Contains(line, "ai-specs/commands")) &&
			(strings.Contains(line, "WARN") || strings.Contains(line, "ERROR")) {
			t.Errorf("an empty ai-specs/commands/ must not be flagged: %q", line)
		}
	}
}

// test_doctor.py: test_bundled_commands_ok_when_only_cache_has_commands (asserting the
// rows exist, which the Python filter did not) and test_cache_managed_commands_not_flagged_as_stale.
func TestDocPortCacheManagedCommands(t *testing.T) {
	t.Run("only the cache has commands", func(t *testing.T) {
		f := docPortNew(t)
		if err := os.RemoveAll(f.path("ai-specs/commands")); err != nil {
			t.Fatal(err)
		}
		mustMkdir(t, f.path("ai-specs/commands"))
		WriteFile(t, f.cache("commands/recipe-cmd.md"), "# recipe command\n")
		rows := docPortNamed(f.doctor().Stdout, "bundled-commands")
		if len(rows) == 0 {
			t.Fatal("no bundled-commands rows")
		}
		for _, row := range rows {
			if row.sev != "OK" {
				t.Errorf("bundled-commands row = %+v, want OK", row)
			}
		}
	})

	t.Run("recipe-declared command is not stale", func(t *testing.T) {
		f := docPortNew(t, "cursor")
		dir := PopulateCatalog(t, f.home, "recipe-demo",
			"[recipe]\nid = 'recipe-demo'\nname = 'Recipe demo'\n"+
				"description = 'cache command fixture'\nversion = '1.0.0'\n"+
				"[provides]\ncommands = [{id = 'recipe-cmd', path = 'recipe-cmd.md'}]\n")
		WriteFile(t, filepath.Join(dir, "recipe-cmd.md"), "# recipe command\n")
		f.appendManifest("\n[recipes.recipe-demo]\nenabled = true\n")
		f.must("sync-agent")
		if got := ReadFile(t, f.path(".cursor/commands/recipe-cmd.md")); got != "# recipe command\n" {
			t.Fatalf("the cache-managed command was not copied to the agent dir: %q", got)
		}
		rows := docPortNamed(f.doctor().Stdout, ".cursor/commands")
		if len(rows) == 0 {
			t.Fatal("no .cursor/commands row")
		}
		for _, row := range rows {
			if row.sev != "OK" || !strings.Contains(row.body, "symlink valid") {
				t.Errorf("cache-managed commands must report OK symlink valid: %+v", row)
			}
		}
	})
}

// test_doctor.py: test_render_disabled_with_agents_md_reports_info (the brief-render INFO row,
// census gap) and test_render_disabled_with_recipe_fragments_reports_warn.
func TestDocPortBriefRenderDisabledReportsInfoAndDeadFragments(t *testing.T) {
	f := docPortNew(t)
	// plan-build-flow contributes brief fragments; the fresh init enables no recipe to dead-letter.
	f.appendManifest("\n[recipes.plan-build-flow]\nenabled = true\n\n[brief]\nrender = false\n")
	res := f.doctor()
	docPortWantExit(t, res, 0)
	docPortWantRow(t, res.Stdout, "INFO", "brief-render", "[brief].render = false")
	docPortWantRow(t, res.Stdout, "WARN", "brief-fragments-unused", "[brief].render = true")
}

// test_doctor.py::CliVersionDoctorTests. The policy matrix itself is pinned by
// internal/doctor TestDifferentialCLIVersion; these pin the wiring through the binary.
func TestDocPortCLIVersion(t *testing.T) {
	installed := strings.TrimSpace(ReadFile(t, filepath.Join(repoRoot, "VERSION")))
	lock := func(f *docPortFx, meta string) { WriteFile(t, f.path("ai-specs/.ai-specs.lock"), "[meta]\n"+meta) }

	t.Run("exact pin aligned", func(t *testing.T) {
		f := docPortNew(t)
		f.appendManifest("\n[tool]\nversion = \"" + installed + "\"\npolicy = \"exact\"\n")
		lock(f, "cli_version = \""+installed+"\"\nsynced_at = \"2026-06-23T12:00:00Z\"\n")
		res := f.doctor()
		docPortWantExit(t, res, 0)
		docPortWantRow(t, res.Stdout, "OK", "cli-version", installed)
	})

	t.Run("exact pin mismatch is an error", func(t *testing.T) {
		f := docPortNew(t)
		f.appendManifest("\n[tool]\nversion = \"99.99.99\"\npolicy = \"exact\"\n")
		before := ReadFile(t, f.manifest())
		res := f.doctor()
		docPortWantExit(t, res, 1)
		docPortWantRow(t, res.Stdout, "ERROR", "cli-version", "99.99.99")
		if after := ReadFile(t, f.manifest()); after != before {
			t.Errorf("doctor rewrote the manifest:\n%s", after)
		}
	})

	t.Run("no pin and a stale last sync warns", func(t *testing.T) {
		f := docPortNew(t)
		lock(f, "cli_version = \"0.10.0\"\nsynced_at = \"2026-01-01T00:00:00Z\"\n")
		res := f.doctor()
		docPortWantExit(t, res, 0)
		docPortWantRow(t, res.Stdout, "WARN", "cli-version", "0.10.0")
	})
}

const docPortMcpRecipe = "[recipe]\nid = \"demo-recipe\"\nname = \"Demo\"\ndescription = \"D\"\nversion = \"1.0\"\n\n"

// docPortMcpEnvProject enables a catalog recipe whose MCP preset needs env.
func docPortMcpEnvProject(t *testing.T, presets string) *docPortFx {
	t.Helper()
	f := docPortNew(t)
	PopulateCatalog(t, f.home, "demo-recipe", docPortMcpRecipe+presets)
	f.appendManifest("\n[recipes.demo-recipe]\nenabled = true\nversion = \"1.0\"\n")
	return f
}

const docPortTrelloPreset = "[[provides.mcp]]\nid = \"trello\"\ncommand = \"npx\"\nenv = { TRELLO_TOKEN = \"$TRELLO_TOKEN\" }\n"

// test_doctor.py: test_managed_envrc_and_harness_key_warns (the .envrc exists but has no block;
// internal/doctor TestCheckHarnessEnvLayoutMissingKeysAndEnvrc has no .envrc at all) and
// test_valid_harness_env_value_case_insensitive_no_warn (no Go counterpart).
func TestDocPortHarnessEnv(t *testing.T) {
	t.Run("envrc without the managed block and an empty key", func(t *testing.T) {
		f := docPortMcpEnvProject(t, docPortTrelloPreset)
		WriteFile(t, f.path(".envrc"), "use nix\n")
		WriteFile(t, f.path("ai-specs.env"), "TRELLO_TOKEN=\n")
		res := f.doctor()
		envrc := docPortWantRow(t, res.Stdout, "WARN", "envrc-managed", "missing ai-specs managed block")
		if strings.Contains(strings.ToLower(envrc.body), "stale") {
			t.Errorf("an .envrc with no block is missing, not stale: %q", envrc.body)
		}
		harness := docPortWantRow(t, res.Stdout, "WARN", "harness-env", "TRELLO_TOKEN")
		if strings.Contains(strings.ToLower(harness.body), "secret") {
			t.Errorf("harness-env must not echo secrets: %q", harness.body)
		}
	})

	t.Run("allowed values match case-insensitively", func(t *testing.T) {
		f := docPortMcpEnvProject(t, "[[provides.mcp]]\nid = \"demo\"\ncommand = \"npx\"\n"+
			"env = { DEMO_MODE = \"$DEMO_MODE\" }\nenv_allowed = { DEMO_MODE = [\"on\", \"off\"] }\n")
		WriteFile(t, f.path("ai-specs.env"), "DEMO_MODE=OFF\n")
		res := f.doctor()
		docPortWantRow(t, res.Stdout, "OK", "harness-env", "1 required MCP env key")
		if rows := docPortNamed(res.Stdout, "harness-env-value"); len(rows) != 0 {
			t.Errorf("OFF is a declared value; got %+v", rows)
		}
	})
}

// test_doctor.py::test_doctor_never_calls_install (census gap iv). The Python canary
// wrote to an unset $CANARY_DIR, so it could never fire; here the marker path is baked
// into each stub, a positive control proves the stub records, and the PATH holds only
// the stubs and sh so direnv is genuinely missing (the brew-install guidance path).
func TestDocPortDoctorNeverCallsInstall(t *testing.T) {
	f := docPortMcpEnvProject(t, docPortTrelloPreset)
	stubs, shDir, markers := TempDir(t), TempDir(t), TempDir(t)
	if err := os.Symlink("/bin/sh", filepath.Join(shDir, "sh")); err != nil {
		t.Fatal(err)
	}
	for _, installer := range []string{"brew", "apt-get"} {
		marker := filepath.Join(markers, "called-"+installer)
		stub := filepath.Join(stubs, installer)
		if err := os.WriteFile(stub, []byte("#!/bin/sh\n: > '"+marker+"'\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := exec.Command(stub).Run(); err != nil {
			t.Fatalf("positive control: %v", err)
		}
		if _, err := os.Stat(marker); err != nil {
			t.Fatalf("positive control: the %s stub did not record a call: %v", installer, err)
		}
		if err := os.Remove(marker); err != nil {
			t.Fatal(err)
		}
	}

	res := RunWith(t, f.project, Options{Home: f.home, Env: map[string]string{"PATH": stubs + string(os.PathListSeparator) + shDir}}, "doctor")
	if !strings.Contains(res.Stdout, "ai-specs doctor") {
		t.Fatalf("doctor did not complete:\n%s", res.Output())
	}
	docPortWantRow(t, res.Stdout, "WARN", "direnv", "brew install direnv")
	if called, _ := filepath.Glob(filepath.Join(markers, "called-*")); len(called) != 0 {
		t.Errorf("doctor must never execute an installer binary: %v", called)
	}
}

// test_doctor.py: test_project_field_reports_without_worktree_flow (no Go counterpart: the
// internal/doctor topology tests always enable worktree-flow or use the legacy alias) and
// test_stale_override_warns against the real worktree-flow catalog recipe.
func TestDocPortRepoTopologyAndOverrides(t *testing.T) {
	t.Run("project field reports without worktree-flow", func(t *testing.T) {
		f := docPortNew(t)
		text := ReadFile(t, f.manifest())
		if !strings.Contains(text, "\n[project]\n") {
			t.Fatalf("no [project] table:\n%s", text)
		}
		WriteFile(t, f.manifest(), strings.Replace(text, "\n[project]\n", "\n[project]\nrepo_topology = \"standalone\"\n", 1))
		res := f.doctor()
		docPortWantRow(t, res.Stdout, "INFO", "repo-topology", "standalone")
		if strings.Contains(res.Stdout, "legacy-recipe") {
			t.Errorf("a project-owned value is not a legacy-recipe source:\n%s", res.Stdout)
		}
	})

	t.Run("stale override warns and stays untouched", func(t *testing.T) {
		f := docPortNew(t)
		f.appendManifest("\n[recipes.worktree-flow]\nenabled = true\n\n[recipes.worktree-flow.config]\nrepo_topology = \"auto\"\n")
		dest := f.path("ai-specs/recipes/worktree-flow/overrides/bin/worktree-cleanup.sh")
		WriteFile(t, dest, "# customized\n")
		res := f.doctor()
		docPortWantRow(t, res.Stdout, "WARN", "stale-override")
		if got := ReadFile(t, dest); got != "# customized\n" {
			t.Errorf("doctor rewrote the override: %q", got)
		}
	})
}

// Recorded gaps (program S7): these Python cases name more than they assert, so they are
// retired without counting as coverage.
//   gap: test_pi_native_true, test_omp_native_true only assert a skills check exists; `native` has no doctor surface.
//   gap: test_pi_invalid_field_exits_nonzero, test_omp_invalid_field_exits_nonzero only assert a skills check exists; no CLI verb takes a platform field.
//   gap: test_omp_runtime_hooks_target only asserts a skills check exists; .omp/extensions has no doctor surface.
//   gap: test_severity_labels_present is satisfied by any of OK/WARN/ERROR plus "Summary" anywhere in stdout.
//   gap: test_non_ok_includes_actionable_guidance asserts nothing unless ERROR appears, and then accepts any of init/sync/missing.
