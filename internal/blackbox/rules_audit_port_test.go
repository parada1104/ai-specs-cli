package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Port of tests/test_rules_audit.py and tests/test_rules_audit_readonly.py:
// every scan drives `ai-specs rules-audit` through the process boundary.

type rulesPortScan = map[string]any

// rulesPortRun scans root with the given install home and decodes the JSON inventory.
func rulesPortRun(t *testing.T, home, root string) rulesPortScan {
	t.Helper()
	res := RunWith(t, root, Options{Home: home}, "rules-audit")
	if res.Code != 0 {
		t.Fatalf("rules-audit exit = %d, want 0\nstderr: %s", res.Code, res.Stderr)
	}
	var data rulesPortScan
	if err := json.Unmarshal([]byte(res.Stdout), &data); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, res.Stdout)
	}
	return data
}

func rulesPortSources(t *testing.T, data rulesPortScan) map[string]any {
	t.Helper()
	sources, ok := data["sources"].(map[string]any)
	if !ok {
		t.Fatalf("sources is not an object: %#v", data["sources"])
	}
	return sources
}

func rulesPortList(t *testing.T, data rulesPortScan, key string) []map[string]any {
	t.Helper()
	raw, ok := rulesPortSources(t, data)[key].([]any)
	if !ok {
		t.Fatalf("sources.%s is not a list: %#v", key, rulesPortSources(t, data)[key])
	}
	items := make([]map[string]any, len(raw))
	for i, entry := range raw {
		items[i], ok = entry.(map[string]any)
		if !ok {
			t.Fatalf("sources.%s[%d] is not an object: %#v", key, i, entry)
		}
	}
	return items
}

func rulesPortStrings(t *testing.T, v any) []string {
	t.Helper()
	raw, ok := v.([]any)
	if !ok {
		t.Fatalf("not a list: %#v", v)
	}
	out := make([]string, len(raw))
	for i, e := range raw {
		out[i], ok = e.(string)
		if !ok {
			t.Fatalf("list element %d is not a string: %#v", i, e)
		}
	}
	return out
}

func rulesPortHas(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// rulesPortSection returns the agents_md_sections entry with the given heading.
func rulesPortSection(t *testing.T, data rulesPortScan, heading string) map[string]any {
	t.Helper()
	for _, s := range rulesPortList(t, data, "agents_md_sections") {
		if s["heading"] == heading {
			return s
		}
	}
	t.Fatalf("no section with heading %q", heading)
	return nil
}

func rulesPortHeadings(t *testing.T, data rulesPortScan) []string {
	t.Helper()
	var headings []string
	for _, s := range rulesPortList(t, data, "agents_md_sections") {
		if h, ok := s["heading"].(string); ok {
			headings = append(headings, h)
		}
	}
	return headings
}

func rulesPortRule(t *testing.T, root, name, content string) {
	t.Helper()
	WriteFile(t, filepath.Join(root, ".cursor", "rules", name), content)
}

func rulesPortFirstRule(t *testing.T, data rulesPortScan) map[string]any {
	t.Helper()
	rules := rulesPortList(t, data, "cursor_rules")
	if len(rules) == 0 {
		t.Fatal("no cursor rules in the inventory")
	}
	return rules[0]
}

func rulesPortRecipes(t *testing.T, item map[string]any) []string {
	t.Helper()
	return rulesPortStrings(t, item["candidate_recipes"])
}

// rulesPortSnapshot records every entry under root without following symlinks:
// kind, mode, mtime, and content hash or link target.
func rulesPortSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	state := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		desc := info.Mode().String() + " " + info.ModTime().String()
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			desc += " -> " + target
		case info.Mode().IsRegular():
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			desc += " " + hex.EncodeToString(sum[:])
		}
		state[rel] = desc
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return state
}

func rulesPortDelta(before, after map[string]string) []string {
	var lines []string
	for rel, a := range before {
		b, ok := after[rel]
		switch {
		case !ok:
			lines = append(lines, "removed: "+rel)
		case a != b:
			lines = append(lines, "changed: "+rel+"\n  before="+a+"\n  after ="+b)
		}
	}
	for rel := range after {
		if _, ok := before[rel]; !ok {
			lines = append(lines, "added: "+rel)
		}
	}
	return lines
}

func rulesPortModeAFixture(t *testing.T, root string) {
	t.Helper()
	rulesPortRule(t, root, "api.mdc",
		"---\ndescription: API conventions\nglobs: [apps/api/**]\nalwaysApply: false\n---\nUse strict typing in handlers.\n")
	WriteFile(t, filepath.Join(root, ".cursorrules"), "Legacy monolithic rules.\n")
	WriteFile(t, filepath.Join(root, "AGENTS.md"), "# AGENTS\n\n## Workflow Rules\n\nAlways run tests in a worktree.\n")
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = \"fixture\"\n\n[agents]\nenabled = [\"cursor\"]\n")
}

func TestRulesPortReadOnlyInvariant(t *testing.T) {
	root := TempDir(t)
	home := IsolatedHome(t, true)
	rulesPortModeAFixture(t, root)
	before := rulesPortSnapshot(t, root)
	rulesPortRun(t, home, root)
	if delta := rulesPortDelta(before, rulesPortSnapshot(t, root)); len(delta) != 0 {
		t.Fatalf("rules-audit modified the project tree:\n%s", strings.Join(delta, "\n"))
	}
}

// TestRulesPortReadOnlySnapshot: the rich legacy surface leaves both the
// project and the install home byte-identical, exit 0, schema_version 1.
func TestRulesPortReadOnlySnapshot(t *testing.T) {
	project := TempProject(t, "rules-audit-readonly", "claude", "pi")
	home := IsolatedHome(t, true)
	WriteFile(t, filepath.Join(project, ".cursor", "rules", "rules.mdc"),
		"---\ndescription: workflow rules\nalwaysApply: true\n---\n# Workflow\nRun tests first.\n")
	WriteFile(t, filepath.Join(project, ".cursorrules"), "Use the vault and open a pull request.\n")
	WriteFile(t, filepath.Join(project, "AGENTS.md"),
		"# Overview\nSee the `tdd-flow` skill.\n\n## Runtime notes\nThe Trello board is the source of truth.\n")
	WriteFile(t, filepath.Join(project, "ai-specs", "skills", "local-skill", "SKILL.md"), "# local skill\n")
	WriteFile(t, filepath.Join(project, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'rules-audit-readonly'\n\n[agents]\nenabled = ['claude', 'pi']\n\n[recipes.tdd-flow]\nenabled = true\n")

	beforeProject := rulesPortSnapshot(t, project)
	beforeHome := rulesPortSnapshot(t, home)

	res := RunWith(t, project, Options{Home: home}, "rules-audit")

	if delta := rulesPortDelta(beforeProject, rulesPortSnapshot(t, project)); len(delta) != 0 {
		t.Errorf("rules-audit modified the project tree:\n%s\nstderr=%q", strings.Join(delta, "\n"), res.Stderr)
	}
	if delta := rulesPortDelta(beforeHome, rulesPortSnapshot(t, home)); len(delta) != 0 {
		t.Errorf("rules-audit modified the install home:\n%s\nstderr=%q", strings.Join(delta, "\n"), res.Stderr)
	}
	if res.Code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr=%q)", res.Code, res.Stderr)
	}
	var payload rulesPortScan
	if err := json.Unmarshal([]byte(res.Stdout), &payload); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, res.Stdout)
	}
	if payload["schema_version"] != float64(1) {
		t.Errorf("schema_version = %#v, want 1", payload["schema_version"])
	}
}

func TestRulesPortModeBWithAgentsMDIsModeA(t *testing.T) {
	root := TempDir(t)
	WriteFile(t, filepath.Join(root, "package-lock.json"), "{}")
	WriteFile(t, filepath.Join(root, "AGENTS.md"), "# Runtime brief\n")
	if got := rulesPortRun(t, IsolatedHome(t, true), root)["mode"]; got != "A" {
		t.Fatalf("mode = %#v, want A", got)
	}
}

func TestRulesPortCandidateRecipes(t *testing.T) {
	cases := []struct {
		name, desc, body string
		want, wantNot    []string
	}{
		{name: "benign wording has no false matches", desc: "Preferred approach for processing", body: "Keep changes minimal.\n"},
		{name: "write a test plan", desc: "Policy", body: "Write a test plan before shipping.\n"},
		{name: "git status", desc: "Policy", body: "Use git status to verify the tree.\n"},
		{
			name: "tdd and worktree keywords", desc: "TDD policy",
			body: "Always run tdd in a worktree before opening a pull request.\n",
			want: []string{"tdd-flow", "worktree-flow"},
		},
		{
			name: "run tests alone is not tdd-flow", desc: "CI policy",
			body:    "CI pipeline must run tests on every push.\n",
			wantNot: []string{"tdd-flow"},
		},
		{
			name: "intentional tdd phrases match tdd-flow", desc: "TDD policy",
			body: "Follow test-driven development: red-green-refactor cycle.\n",
			want: []string{"tdd-flow"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := TempDir(t)
			rulesPortRule(t, root, "rule.mdc", "---\ndescription: "+tc.desc+"\n---\n"+tc.body)
			item := rulesPortFirstRule(t, rulesPortRun(t, IsolatedHome(t, true), root))
			got := rulesPortRecipes(t, item)
			if len(tc.want) == 0 && len(tc.wantNot) == 0 && len(got) != 0 {
				t.Errorf("candidate_recipes = %v, want empty", got)
			}
			for _, w := range tc.want {
				if !rulesPortHas(got, w) {
					t.Errorf("candidate_recipes = %v, missing %q", got, w)
				}
			}
			for _, w := range tc.wantNot {
				if rulesPortHas(got, w) {
					t.Errorf("candidate_recipes = %v, must not contain %q", got, w)
				}
			}
		})
	}
}

func TestRulesPortTolerantFrontmatterExtractsDespiteBadLine(t *testing.T) {
	root := TempDir(t)
	rulesPortRule(t, root, "partial.mdc",
		"---\ndescription: API conventions\nglobs: [apps/api/**]\n  unsupported: nested\nalwaysApply: false\n---\nBody.\n")
	item := rulesPortFirstRule(t, rulesPortRun(t, IsolatedHome(t, true), root))
	if item["description"] != "API conventions" {
		t.Errorf("description = %#v", item["description"])
	}
	if got := rulesPortStrings(t, item["globs"]); !reflect.DeepEqual(got, []string{"apps/api/**"}) {
		t.Errorf("globs = %v", got)
	}
	if item["always_apply"] != false {
		t.Errorf("always_apply = %#v, want false", item["always_apply"])
	}
}

func TestRulesPortProjectHeadingWithVaultIsKeepInBrief(t *testing.T) {
	root := TempDir(t)
	WriteFile(t, filepath.Join(root, "AGENTS.md"), "# AGENTS\n\n## Project\n\nUse the Vault for canonical notes.\n")
	section := rulesPortSection(t, rulesPortRun(t, IsolatedHome(t, true), root), "Project")
	if section["classification"] != "keep_in_brief" {
		t.Fatalf("classification = %#v, want keep_in_brief", section["classification"])
	}
}

func TestRulesPortReprojectIsNotKeepInBrief(t *testing.T) {
	root := TempDir(t)
	WriteFile(t, filepath.Join(root, "AGENTS.md"), "# AGENTS\n\n## Reproject\n\nSome body text here.\n")
	section := rulesPortSection(t, rulesPortRun(t, IsolatedHome(t, true), root), "Reproject")
	if section["classification"] == "keep_in_brief" {
		t.Fatalf("Reproject must not match the project token by substring: %#v", section)
	}
}

func TestRulesPortAgentsMDH1H3AndPreambleSections(t *testing.T) {
	root := TempDir(t)
	WriteFile(t, filepath.Join(root, "AGENTS.md"),
		"Intro before headings.\n\n# Runtime Brief\n\nTop-level body.\n\n### Workflow Rules\n\nNested workflow text.\n")
	data := rulesPortRun(t, IsolatedHome(t, true), root)
	if len(rulesPortList(t, data, "agents_md_sections")) == 0 {
		t.Fatal("no sections")
	}
	headings := rulesPortHeadings(t, data)
	for _, want := range []string{"Runtime Brief", "Workflow Rules"} {
		if !rulesPortHas(headings, want) {
			t.Errorf("headings = %v, missing %q", headings, want)
		}
	}
}

func TestRulesPortManifestArrayFormRespectsEnabledFlag(t *testing.T) {
	root := TempDir(t)
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[[recipes]]\nid = \"worktree-flow\"\nenabled = false\n\n[[recipes]]\nid = \"tdd-flow\"\nenabled = true\n")
	manifest := rulesPortSources(t, rulesPortRun(t, IsolatedHome(t, true), root))["manifest"].(map[string]any)
	recipes := rulesPortStrings(t, manifest["recipes"])
	if rulesPortHas(recipes, "worktree-flow") {
		t.Errorf("recipes = %v, enabled = false entry must be filtered", recipes)
	}
	if !rulesPortHas(recipes, "tdd-flow") {
		t.Errorf("recipes = %v, missing tdd-flow", recipes)
	}
}

func TestRulesPortFences(t *testing.T) {
	cases := []struct {
		name, agents string
		notHeadings  []string
	}{
		{
			name:        "backtick fence",
			agents:      "# Real Section\n\nHere is an example:\n\n```\n# fake heading inside fence\n## another fake\n```\n\nTrailing text.\n",
			notHeadings: []string{"fake heading inside fence", "another fake"},
		},
		{
			name:        "tilde fence",
			agents:      "# Real Section\n\nExample:\n\n~~~\n# fake tilde heading\n## another tilde fake\n~~~\n\nTrailing text.\n",
			notHeadings: []string{"fake tilde heading", "another tilde fake"},
		},
		{
			name:        "unterminated fence",
			agents:      "# Real Section\n\nSome body text.\n\n```\n# spurious heading inside unterminated fence\nmore code\n",
			notHeadings: []string{"spurious heading inside unterminated fence"},
		},
		{
			name:        "close fence with trailing text does not close",
			agents:      "# Real Section\n\nExample:\n\n```bash\nls\n```  # done\n# this is a shell comment, not a heading\nmore code\n```\n\nTrailing text.\n",
			notHeadings: []string{"this is a shell comment, not a heading"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := TempDir(t)
			WriteFile(t, filepath.Join(root, "AGENTS.md"), tc.agents)
			headings := rulesPortHeadings(t, rulesPortRun(t, IsolatedHome(t, true), root))
			for _, h := range tc.notHeadings {
				if rulesPortHas(headings, h) {
					t.Errorf("headings = %v, must not contain %q", headings, h)
				}
			}
			if !rulesPortHas(headings, "Real Section") {
				t.Errorf("headings = %v, missing Real Section", headings)
			}
		})
	}
}

// TestRulesPortFenceBeforeHeadingBodyNotCorrupted is the offset regression: a
// fence before a real heading must not shift the body slice.
func TestRulesPortFenceBeforeHeadingBodyNotCorrupted(t *testing.T) {
	root := TempDir(t)
	WriteFile(t, filepath.Join(root, "AGENTS.md"),
		"```\n# fake heading inside fence\ncode line two\n```\n\n## Real Heading\n\nUNIQUE_BODY_MARKER some real body text here.\n")
	data := rulesPortRun(t, IsolatedHome(t, true), root)
	if !rulesPortHas(rulesPortHeadings(t, data), "Real Heading") {
		t.Fatalf("headings = %v, missing Real Heading", rulesPortHeadings(t, data))
	}
	body, _ := rulesPortSection(t, data, "Real Heading")["body_excerpt"].(string)
	if !strings.Contains(body, "UNIQUE_BODY_MARKER") {
		t.Errorf("body_excerpt = %q, missing marker", body)
	}
	for _, leaked := range []string{"fake heading inside fence", "code line two"} {
		if strings.Contains(body, leaked) {
			t.Errorf("body_excerpt = %q, must not contain %q", body, leaked)
		}
	}
}

func TestRulesPortHelpListsRulesAudit(t *testing.T) {
	res := RunWith(t, "", Options{NoProjectPath: true}, "help")
	if !strings.Contains(res.Stdout, "rules-audit") {
		t.Fatalf("help does not list rules-audit:\n%s", res.Stdout)
	}
}

// TestRulesPortBundledCommandsDistribution: init + sync flatten bundled commands
// into the cache and fan them out to the agent surfaces, never into
// ai-specs/commands/.
func TestRulesPortBundledCommandsDistribution(t *testing.T) {
	home := IsolatedHome(t, true)
	project := filepath.Join(TempDir(t), "project")
	mustMkdir(t, filepath.Join(project, "ai-specs"))
	run := func(args ...string) {
		t.Helper()
		if res := RunWith(t, project, Options{Home: home}, args...); res.Code != 0 {
			t.Fatalf("%v exit = %d\n%s", args, res.Code, res.Output())
		}
	}
	localNames := func() []string {
		entries, err := os.ReadDir(filepath.Join(project, "ai-specs", "commands"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".md") {
				names = append(names, e.Name())
			}
		}
		return names
	}

	run("init", "--no-tui")
	run("sync")

	bundled := filepath.Join(CacheProjectDir(t, project, home), ".bundled", "commands")
	if _, err := os.Stat(filepath.Join(bundled, "rules-audit.md")); err != nil {
		t.Errorf("rules-audit.md not flattened to the cache: %v", err)
	}
	if text := strings.ToLower(ReadFile(t, filepath.Join(bundled, "skills-as-rules.md"))); strings.Contains(text, "auto-invoke table") {
		t.Error("cached skills-as-rules.md mentions the auto-invoke table")
	}
	if names := localNames(); len(names) != 0 {
		t.Errorf("bundled commands must not be materialized into ai-specs/commands/: %v", names)
	}

	run("init")
	WriteFile(t, filepath.Join(project, "ai-specs", "ai-specs.toml"),
		"[project]\nname = 'fixture'\n\n[agents]\nenabled = ['cursor', 'opencode']\n")
	run("sync")

	if names := localNames(); len(names) != 0 {
		t.Errorf("ai-specs/commands/ must stay empty after init+sync: %v", names)
	}
	for _, rel := range []string{
		".cursor/commands/rules-audit.md",
		".cursor/commands/skills-as-rules.md",
		".opencode/commands/rules-audit.md",
		".opencode/commands/skills-as-rules.md",
	} {
		path := filepath.Join(project, rel)
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			t.Errorf("%s is not a regular file (err=%v)", rel, err)
			continue
		}
		if filepath.Base(rel) == "skills-as-rules.md" &&
			strings.Contains(strings.ToLower(ReadFile(t, path)), "auto-invoke table") {
			t.Errorf("%s mentions the auto-invoke table", rel)
		}
	}
}
