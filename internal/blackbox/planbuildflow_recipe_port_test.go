// Ported from tests/test_plan_build_flow_recipe.py (slice 13A, 45 cases).
//
// PlanBuildFlowRecipeTests drive `recipe add` and `sync` through the compiled
// binary; PlanBuildFlowGoldenContentTests read the recipe's own catalog surfaces
// (recipe.toml parsed with internal/toml, SKILL.md, README, docs, CHANGELOG).
//
// CHANGELOG truth for the 1.8.0 pin: the file carries a `## [0.21.0]` heading
// and the three `plan-build-flow` upgrade lines all sit above it, two of them
// (1.5.0 -> 1.6.0, 1.6.0 -> 1.7.0) below `## [0.22.0]`. The Python split at
// 0.21.0 is the one the file supports, so that is the one ported; a split at
// 0.22.0 (internal/gates docs_contract_test.go) would fail two of the three.
// The "unreleased" name of that slice overstates it: it is most of the file.
package blackbox

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

const pbfPortID = "plan-build-flow"

var pbfPortStoreEnum = []string{"openspec", "engram", "both"}

var pbfPortFirstFiveRules = []string{
	"Classify each substantial change from the artifacts it carries instead of from a declared or requested depth, in openspec mode only: no plan is `none`, a plan alone (a tasks-only change) is `light`, a plan plus a delta is `standard`, and a delta with no plan is allowed; nothing declares a depth, no tier has artifact minima, and `full` does not exist. In odd mode there is no tier: ODD owns the plan and the small/large judgment, and ai-specs grades only the spec artifacts (`odd/changes/<change>/specs`, `odd/specs`) and the objective refutations.",
	"In openspec mode, direct implementation requests without a change folder need no plan when the change stays `none` or carries only a delta, and approval verbs never skip the plan a `light` or `standard` change needs; in odd mode no plan is required, parsed or graded by ai-specs.",
	"In openspec mode, do not open a PR until the change's plan parses (`## Specs` and `## Tasks`, plus `## Log` with `L1` from `standard` up), until the delivery evidence the guardian grades — the plan and the delta — is contributed by the change's own diff, and until that evidence is committed; `proposal.md` and `design.md` are optional and honoured when present, and a `standard` change is blocked until a passing verify receipt for HEAD exists (`ai-specs verify --root <root>`). In odd mode, do not open a PR until the change's deltas are promoted and archived and the objective refutations pass; the plan's shape and verification belong to ODD.",
	"After authorization, implement and validate in the change worktree when isolated worktrees are enabled.",
	"In openspec mode, before merge on the review branch: run `ai-specs verify --root <root>` on the committed HEAD so its verify receipt exists, graded from `standard` up and advisory for `light` (`proposal.md` and `design.md` stay optional; ODD grades the receipt only when `[project].test_command` is declared), then promote canonical specs so every delta under specs/<domain>/spec.md is composed into openspec/specs/<domain>/spec.md (the promoter is the only writer and the guardian only validates), then pass the pre-archive guardian, then archive the change folder at openspec/changes/archive/YYYY-MM-DD-<slug>/ using a valid ISO calendar date, then run the pre-merge guardian again; an unpromoted or unresolved delta blocks a `standard` change, exact undated archive/<slug>/ is legacy fallback only, ambiguity and malformed or near-match candidates block, and archive is never deferred until after merge. In odd mode, archive before the pull request: `ai-specs changes finish --root .` promotes each delta into `odd/specs/`, verifies its parity while the delta still exists, archives the change folder at `odd/changes/archive/YYYY-MM-DD-<slug>/` and grades the branch, so the merge owes no later step and no rule reads the archive manifest.",
}

// ---- helpers ----

func pbfPortRead(t *testing.T, parts ...string) string {
	t.Helper()
	return ReadFile(t, filepath.Join(append([]string{repoRoot}, parts...)...))
}

func pbfPortRecipeDir() []string { return []string{"catalog", "recipes", pbfPortID} }

func pbfPortRecipeText(t *testing.T) string {
	return pbfPortRead(t, append(pbfPortRecipeDir(), "recipe.toml")...)
}

func pbfPortReadme(t *testing.T) string {
	return pbfPortRead(t, append(pbfPortRecipeDir(), "README.md")...)
}

func pbfPortSkill(t *testing.T) string {
	t.Helper()
	parts := []string{pbfPortRead(t, append(pbfPortRecipeDir(), "skills", pbfPortID, "SKILL.md")...)}
	refsDir := filepath.Join(append([]string{repoRoot}, append(pbfPortRecipeDir(), "skills", pbfPortID, "references")...)...)
	if entries, err := os.ReadDir(refsDir); err == nil {
		var names []string
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") {
				names = append(names, entry.Name())
			}
		}
		slices.Sort(names)
		for _, name := range names {
			parts = append(parts, pbfPortRead(t, append(pbfPortRecipeDir(), "skills", pbfPortID, "references", name)...))
		}
	}
	return strings.Join(parts, "\n")
}

func pbfPortCatalog(t *testing.T) string { return pbfPortRead(t, "docs", "recipes-catalog.md") }

func pbfPortNorm(s string) string { return strings.Join(strings.Fields(s), " ") }

func pbfPortRecipe(t *testing.T) *toml.Table {
	t.Helper()
	tbl, err := toml.Parse([]byte(pbfPortRecipeText(t)))
	if err != nil {
		t.Fatalf("parsing recipe.toml: %v", err)
	}
	return tbl
}

func pbfPortSub(t *testing.T, tbl *toml.Table, key string) *toml.Table {
	t.Helper()
	sub, ok := tbl.Table(key)
	if !ok {
		t.Fatalf("missing table %q", key)
	}
	return sub
}

func pbfPortStrings(t *testing.T, tbl *toml.Table, key string) []string {
	t.Helper()
	arr, ok := tbl.Array(key)
	if !ok {
		t.Fatalf("missing array %q", key)
	}
	out := make([]string, len(arr))
	for i, v := range arr {
		s, ok := v.(string)
		if !ok {
			t.Fatalf("%s[%d] is %T, not a string", key, i, v)
		}
		out[i] = s
	}
	return out
}

// pbfPortTables reads an array of tables, written either as [[x]] or inline.
func pbfPortTables(t *testing.T, tbl *toml.Table, key string) []*toml.Table {
	t.Helper()
	v, ok := tbl.Get(key)
	if !ok {
		return nil
	}
	switch x := v.(type) {
	case []*toml.Table:
		return x
	case []any:
		out := make([]*toml.Table, len(x))
		for i, e := range x {
			sub, ok := e.(*toml.Table)
			if !ok {
				t.Fatalf("%s[%d] is %T, not a table", key, i, e)
			}
			out[i] = sub
		}
		return out
	}
	t.Fatalf("%s is %T, not an array of tables", key, v)
	return nil
}

func pbfPortStr(t *testing.T, tbl *toml.Table, key string) string {
	t.Helper()
	s, ok := tbl.String(key)
	if !ok {
		t.Fatalf("missing string %q", key)
	}
	return s
}

func pbfPortBool(t *testing.T, tbl *toml.Table, key string) bool {
	t.Helper()
	b, ok := tbl.Bool(key)
	if !ok {
		t.Fatalf("missing bool %q", key)
	}
	return b
}

func pbfPortRules(t *testing.T) []string {
	t.Helper()
	return pbfPortStrings(t, pbfPortSub(t, pbfPortSub(t, pbfPortRecipe(t), "provides"), "brief"), "workflow_rules")
}

func pbfPortHooks(t *testing.T, tbl *toml.Table) [][2]string {
	t.Helper()
	var out [][2]string
	for _, h := range pbfPortTables(t, tbl, "hooks") {
		out = append(out, [2]string{pbfPortStr(t, h, "event"), pbfPortStr(t, h, "action")})
	}
	return out
}

func pbfPortHas(t *testing.T, text string, phrases ...string) {
	t.Helper()
	for _, p := range phrases {
		if !strings.Contains(text, p) {
			t.Errorf("missing %q", p)
		}
	}
}

func pbfPortLacks(t *testing.T, text string, phrases ...string) {
	t.Helper()
	for _, p := range phrases {
		if strings.Contains(text, p) {
			t.Errorf("unexpected %q", p)
		}
	}
}

func pbfPortMatches(t *testing.T, text, pattern string) bool {
	t.Helper()
	return regexp.MustCompile(pattern).MatchString(text)
}

// pbfPortCut removes the first line equal to header and every following line
// up to (not including) the next line stop() accepts, or the end of the text.
func pbfPortCut(t *testing.T, raw, header string, stop func(string) bool) string {
	t.Helper()
	lines := strings.SplitAfter(raw, "\n")
	for i, l := range lines {
		if l != header+"\n" {
			continue
		}
		j := i + 1
		for j < len(lines) && !stop(lines[j]) {
			j++
		}
		return strings.Join(lines[:i], "") + strings.Join(lines[j:], "")
	}
	t.Fatalf("section %q must be present", header)
	return ""
}

func pbfPortWithoutStoreTable(t *testing.T, raw string) string {
	t.Helper()
	return pbfPortCut(t, raw, "[config.artifact_store_default]", func(l string) bool { return strings.HasPrefix(l, "[") })
}

func pbfPortWithoutDeliveryContracts(t *testing.T, raw string) string {
	t.Helper()
	return pbfPortCut(t, raw, "## Delivery contracts", func(l string) bool { return strings.HasPrefix(l, "## ") })
}

// pbfPortSection is one SKILL.md section body, whitespace-normalized, up to the
// next heading of the same or a shallower level.
func pbfPortSection(t *testing.T, heading string, level int) string {
	t.Helper()
	marker := strings.Repeat("#", level)
	next := regexp.MustCompile("^#{1," + string(rune('0'+level)) + "} ")
	lines := strings.SplitAfter(pbfPortSkill(t), "\n")
	for i, l := range lines {
		if l != marker+" "+heading+"\n" {
			continue
		}
		var body []string
		for _, b := range lines[i+1:] {
			if next.MatchString(b) {
				break
			}
			body = append(body, b)
		}
		return pbfPortNorm(strings.Join(body, ""))
	}
	t.Fatalf("missing skill section %s %s", marker, heading)
	return ""
}

func pbfPortSurface(t *testing.T) string {
	t.Helper()
	recipe := pbfPortWithoutStoreTable(t, pbfPortRecipeText(t))
	readme := pbfPortWithoutDeliveryContracts(t, pbfPortReadme(t))
	return strings.ToLower(strings.Join([]string{recipe, readme, pbfPortSkill(t)}, "\n"))
}

// pbfPortAllowedExternal drops the ODD state-directory mentions of the external product.
func pbfPortAllowedExternal(surface string) string {
	s := strings.ReplaceAll(surface, "<git-common-dir>/gentle-ai/", "")
	return strings.ReplaceAll(s, "gentle ai state directory", "")
}

// ---- CLI fixture ----

type pbfPortEnv struct {
	t                *testing.T
	base, home, root string
}

func pbfPortNew(t *testing.T) *pbfPortEnv {
	t.Helper()
	base := TempDir(t)
	e := &pbfPortEnv{t: t, base: base, home: isolatedHomeIn(t, base, true), root: filepath.Join(base, "proj")}
	mustMkdir(t, filepath.Join(e.root, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(e.root, "ai-specs", "commands"))
	WriteFile(t, e.manifest(), "[project]\nname = 'fixture'\n\n[agents]\nenabled = ['claude']\n")
	return e
}

func (e *pbfPortEnv) manifest() string {
	return filepath.Join(e.root, "ai-specs", "ai-specs.toml")
}

func (e *pbfPortEnv) run(args ...string) Result {
	e.t.Helper()
	return RunWith(e.t, e.root, Options{Home: e.home, TmpDir: e.base}, args...)
}

func (e *pbfPortEnv) add() Result {
	e.t.Helper()
	r := e.run("recipe", "add", pbfPortID)
	if r.Code != 0 {
		e.t.Fatalf("recipe add %s exit %d: %s", pbfPortID, r.Code, r.Output())
	}
	return r
}

func (e *pbfPortEnv) syncOK() Result {
	e.t.Helper()
	r := e.run("sync")
	if r.Code != 0 {
		e.t.Fatalf("sync exit %d: %s", r.Code, r.Output())
	}
	return r
}

func (e *pbfPortEnv) setConfig(old, new string) {
	e.t.Helper()
	WriteFile(e.t, e.manifest(), strings.ReplaceAll(ReadFile(e.t, e.manifest()), old, new))
}

func (e *pbfPortEnv) agents() string { return ReadFile(e.t, filepath.Join(e.root, "AGENTS.md")) }

func (e *pbfPortEnv) cache() string { return CacheProjectDir(e.t, e.root, e.home) }

func (e *pbfPortEnv) readmePath() string {
	return filepath.Join(e.root, "ai-specs", "recipes", pbfPortID, "README.md")
}

func (e *pbfPortEnv) materializedSkill() string {
	return filepath.Join(e.cache(), ".recipe", pbfPortID, "skills", pbfPortID, "SKILL.md")
}

func pbfPortExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// ---- PlanBuildFlowRecipeTests ----

func TestPlanBuildFlowPortRecipeMaterializesSkillOnly(t *testing.T) {
	e := pbfPortNew(t)
	result := e.add()
	raw := pbfPortRecipe(t)
	if got := pbfPortStr(t, pbfPortSub(t, raw, "recipe"), "id"); got != pbfPortID {
		t.Errorf("recipe id = %q", got)
	}
	provides := pbfPortSub(t, raw, "provides")
	if _, ok := provides.Get("commands"); ok {
		t.Error("provides declares commands")
	}
	found := false
	for _, s := range pbfPortTables(t, provides, "skills") {
		if pbfPortStr(t, s, "id") == "plan-build-flow" && pbfPortStr(t, s, "source") == "bundled" {
			found = true
		}
	}
	if !found {
		t.Error("bundled skill plan-build-flow not declared")
	}
	pbfPortHas(t, result.Stdout, "- skills: plan-build-flow")
	pbfPortLacks(t, result.Stdout, "- commands:")

	e.syncOK()
	if skill := e.materializedSkill(); !pbfPortExists(skill) {
		t.Errorf("missing materialized skill at %s", skill)
	}
	for _, ref := range []string{"tier-and-plan-spec.md", "gates-and-archive.md", "refutations-and-boundaries.md"} {
		refPath := filepath.Join(filepath.Dir(e.materializedSkill()), "references", ref)
		if !pbfPortExists(refPath) {
			t.Errorf("missing materialized reference %s at %s", ref, refPath)
		}
	}
	for _, forbidden := range []string{"plan.md", "build.md", "archive.md"} {
		for _, dir := range []string{filepath.Join(e.cache(), "commands"), filepath.Join(e.root, "ai-specs", "commands")} {
			if pbfPortExists(filepath.Join(dir, forbidden)) {
				t.Errorf("unexpected command %s in %s", forbidden, dir)
			}
		}
	}
}

func TestPlanBuildFlowPortRecipeDeclaresExactStoreSchemaAndHookPair(t *testing.T) {
	e := pbfPortNew(t)
	e.add()
	raw := pbfPortRecipe(t)
	fields := pbfPortSub(t, raw, "config")
	if got := fields.Keys(); !slices.Equal(got, []string{"artifact_store_default", "mode"}) {
		t.Errorf("config keys = %v", got)
	}
	field := pbfPortSub(t, fields, "artifact_store_default")
	if pbfPortBool(t, field, "required") {
		t.Error("artifact_store_default must not be required")
	}
	if got := pbfPortStr(t, field, "type"); got != "string" {
		t.Errorf("type = %q", got)
	}
	if got := pbfPortStr(t, field, "default"); got != "openspec" {
		t.Errorf("default = %q", got)
	}
	if got := pbfPortStrings(t, field, "enum"); !slices.Equal(got, pbfPortStoreEnum) {
		t.Errorf("enum = %v", got)
	}
	if strings.TrimSpace(pbfPortStr(t, field, "help_text")) == "" {
		t.Error("help_text is blank")
	}
	if got := pbfPortHooks(t, raw); !slices.Equal(got, [][2]string{{"on-sync", "validate-config"}}) {
		t.Errorf("hooks = %v", got)
	}

	text := pbfPortRecipeText(t)
	if n := strings.Count(text, "[config.artifact_store_default]"); n != 1 {
		t.Errorf("store table appears %d times", n)
	}
	pbfPortHas(t, text, `enum = ["openspec", "engram", "both"]`)
}

func TestPlanBuildFlowPortRecipeDeclaresTheExecutionModeAsConfig(t *testing.T) {
	e := pbfPortNew(t)
	e.add()
	field := pbfPortSub(t, pbfPortSub(t, pbfPortRecipe(t), "config"), "mode")
	if pbfPortBool(t, field, "required") {
		t.Error("mode must not be required")
	}
	if got := pbfPortStr(t, field, "type"); got != "string" {
		t.Errorf("type = %q", got)
	}
	if got := pbfPortStrings(t, field, "enum"); !slices.Equal(got, []string{"auto", "odd", "openspec"}) {
		t.Errorf("enum = %v", got)
	}
	if _, ok := field.Get("default"); ok {
		t.Error("mode must declare no default")
	}
	if strings.TrimSpace(pbfPortStr(t, field, "help_text")) == "" {
		t.Error("help_text is blank")
	}
	if n := strings.Count(pbfPortRecipeText(t), "[config.mode]"); n != 1 {
		t.Errorf("mode table appears %d times", n)
	}
}

func TestPlanBuildFlowPortBriefAndCatalogReadmeVocabularyClean(t *testing.T) {
	fragments := strings.ToLower(strings.Join(pbfPortRules(t), "\n"))
	pbfPortLacks(t, fragments, "sdd", "spec-driven", "/plan", "/build")
	readme := strings.ToLower(pbfPortWithoutDeliveryContracts(t, pbfPortReadme(t)))
	pbfPortLacks(t, readme, "sdd", "spec-driven")

	e := pbfPortNew(t)
	e.add()
	e.syncOK()
	if pbfPortExists(e.readmePath()) {
		t.Error("the recipe doc is never materialized into the project")
	}
}

func TestPlanBuildFlowPortStoreDefaultsOverrideAndEnumRejection(t *testing.T) {
	e := pbfPortNew(t)
	e.add()
	e.syncOK()
	pbfPortHas(t, e.agents(), "`openspec`")

	e.setConfig(`artifact_store_default = "openspec"`, "artifact_store_default = 'both'")
	e.syncOK()
	content := e.agents()
	pbfPortHas(t, content, "`both`")
	pbfPortLacks(t, content, "`openspec`")

	e.setConfig("artifact_store_default = 'both'", "artifact_store_default = 'vault'")
	failed := e.run("sync")
	if failed.Code == 0 {
		t.Error("a value outside the declared enum must be rejected")
	}
	pbfPortHas(t, failed.Output(), "artifact_store_default")
}

func TestPlanBuildFlowPortMaterializationRendersManifestStoreOverrideIntoAgents(t *testing.T) {
	e := pbfPortNew(t)
	e.add()
	e.setConfig(`artifact_store_default = "openspec"`, "artifact_store_default = 'both'")
	e.syncOK()
	content := e.agents()
	pbfPortHas(t, content, "Default artifact store", "`both`")
	pbfPortLacks(t, content, "{config.artifact_store_default}")
	a, b := strings.Index(content, "Classify each substantial change"), strings.Index(content, "Default artifact store")
	if a < 0 || b < 0 || a >= b {
		t.Errorf("classification rule (%d) must precede the store rule (%d)", a, b)
	}
}

func TestPlanBuildFlowPortMaterializationRendersDefaultStoreIntoAgents(t *testing.T) {
	e := pbfPortNew(t)
	e.add()
	e.syncOK()
	content := e.agents()
	pbfPortHas(t, content, "`openspec`")
	pbfPortLacks(t, content, "{config.artifact_store_default}")
}

func TestPlanBuildFlowPortValidateConfigHookAcceptsEachStoreEnum(t *testing.T) {
	for _, value := range pbfPortStoreEnum {
		t.Run(value, func(t *testing.T) {
			e := pbfPortNew(t)
			e.add()
			if value != "openspec" {
				e.setConfig(`artifact_store_default = "openspec"`, `artifact_store_default = "`+value+`"`)
			}
			if r := e.run("sync"); r.Code != 0 {
				t.Errorf("validate-config must accept %s: exit %d: %s", value, r.Code, r.Output())
			}
		})
	}
}

func TestPlanBuildFlowPortMaterializationPreservesCrossRepoGuidance(t *testing.T) {
	e := pbfPortNew(t)
	e.add()
	e.syncOK()
	readme := strings.ToLower(pbfPortReadme(t))
	skill := strings.ToLower(ReadFile(t, e.materializedSkill()))
	for _, text := range []string{readme, skill} {
		pbfPortHas(t, text, "topology", "central", "superproject", "standalone", "fail-safe")
	}
	pbfPortHas(t, skill, "openspec/changes", "no duplication", "orchestration")
}

func TestPlanBuildFlowPortClassicSDDCommandsUnchanged(t *testing.T) {
	e := pbfPortNew(t)
	legacy := filepath.Join(e.root, "ai-specs", "commands", "legacy-sdd-cmd.md")
	WriteFile(t, legacy, "# Legacy\n")
	WriteFile(t, filepath.Join(e.root, "ai-specs", "skills", "legacy-sdd-skill", "SKILL.md"), "---\nname: legacy\n---\n")
	before := ReadFile(t, legacy)
	e.add()
	e.syncOK()
	if got := ReadFile(t, legacy); got != before {
		t.Errorf("legacy command changed: %q", got)
	}
}

// ---- PlanBuildFlowGoldenContentTests ----

func TestPlanBuildFlowPortRecipeBriefRulesPreserveStoreAndAddPhaseGuidance(t *testing.T) {
	rules := pbfPortRules(t)
	if len(rules) != 12 {
		t.Fatalf("workflow_rules = %d, want 12", len(rules))
	}
	for i, want := range pbfPortFirstFiveRules {
		if rules[i] != want {
			t.Errorf("rules[%d] differs:\n got: %s\nwant: %s", i, rules[i], want)
		}
	}
	pbfPortHas(t, rules[5], "{config.artifact_store_default}")
	if n := strings.Count(rules[5], "{config.artifact_store_default}"); n != 1 {
		t.Errorf("rules[5] placeholder count = %d", n)
	}
	pbfPortHas(t, strings.ToLower(rules[6]), "topology", "superproject")
	pbfPortHas(t, rules[7], "in odd mode", "in openspec mode")
	pbfPortHas(t, rules[8], "gates premerge", "coherence assertion")
	pbfPortHas(t, rules[9], "session-level preflight")
	pbfPortHas(t, rules[10], "artifact-derived plan")
}

func TestPlanBuildFlowPortSkillDocumentsMinimaExploreAndStagedVerifyModes(t *testing.T) {
	pbfPortHas(t, strings.ToLower(pbfPortSkill(t)),
		"proposal.md", "explore.md", "multi-approach", "unknown surface",
		"advisory", "enforcement", "required", "verify receipt",
		"pre-archive", "grandfather")
}

func TestPlanBuildFlowPortReadmeAndCatalogPinRecipe180(t *testing.T) {
	pbfPortHas(t, pbfPortReadme(t), `version = "1.8.0"`)
	pbfPortHas(t, pbfPortCatalog(t), `version = "1.8.0"`)
	changelog := pbfPortRead(t, "CHANGELOG.md")
	pbfPortHas(t, changelog, "## [0.21.0]")
	unreleased := strings.SplitN(changelog, "## [0.21.0]", 2)[0]
	pbfPortHas(t, unreleased, "1.7.0` → `1.8.0", "1.6.0` → `1.7.0", "1.5.0` → `1.6.0")
}

func TestPlanBuildFlowPortSkillStatesDepthAsACoherenceAssertionNotAConflict(t *testing.T) {
	skill := pbfPortNorm(strings.ToLower(pbfPortSkill(t)))
	pbfPortHas(t, skill,
		"coherence assertions, never a choice",
		"a value that contradicts the artifacts blocks",
		"naming the derived tier and both exits",
		"keep the line only when it matches, and drop it freely")
	combined := skill + " " + pbfPortNorm(strings.ToLower(pbfPortReadme(t)))
	pbfPortHas(t, combined,
		"the tier is derived from the artifacts of the change",
		"add a specs/ delta to reach standard, or drop the declaration",
		"no signal tier to compare and no depth conflict to ask about")
	pbfPortLacks(t, combined, "requested depth:", "signal depth:", "decided depth:", "decision source: user")
}

func TestPlanBuildFlowPortSkillStatesTheDepthAnnotationMigration(t *testing.T) {
	skill := pbfPortSkill(t)
	if pbfPortMatches(t, skill, `(?m)^Depth: `) {
		t.Error("a standalone `Depth:` line survives in the skill")
	}
	pbfPortHas(t, pbfPortNorm(skill), "rewriting the `Depth:` line to `standard`")
	readme := pbfPortNorm(pbfPortReadme(t))
	pbfPortHas(t, readme,
		"rewriting `Depth: full` to `Depth: standard`",
		"migrate the change to `Depth: standard` (the plan plus at least one `specs/` delta)")
	for _, retired := range []string{"Requested depth:", "Signal depth:", "Decided depth:", "Decision source:"} {
		pbfPortLacks(t, skill, retired)
		pbfPortLacks(t, readme, retired)
	}
}

func TestPlanBuildFlowPortBriefDescribesAdversarialDepthConflicts(t *testing.T) {
	rules := pbfPortRules(t)
	combined := strings.ToLower(strings.Join(rules, "\n"))
	pbfPortHas(t, combined,
		"classify each substantial change from the artifacts it carries",
		"nothing declares a depth",
		"no tier has artifact minima")
	pbfPortHas(t, rules[5], "{config.artifact_store_default}")
	if n := strings.Count(rules[5], "{config.artifact_store_default}"); n != 1 {
		t.Errorf("rules[5] placeholder count = %d", n)
	}
}

func TestPlanBuildFlowPortSkill71NamesTheODDPlanException(t *testing.T) {
	section := pbfPortSection(t, "7.1 Change folder required", 3)
	pbfPortHas(t, section, "Exception — `odd` mode (Section 4.1)", "`odd/tasks/<change>.md`")
}

func TestPlanBuildFlowPortSkill71DeclaresNothingForAChangeThatOwesNoPlan(t *testing.T) {
	section := pbfPortSection(t, "7.1 Change folder required", 3)
	pbfPortHas(t, section, "Nothing declares the tier", "ai-specs changes workstream")
	pbfPortLacks(t, section, "changes start")
}

func TestPlanBuildFlowPortSkill41NamesODDLayoutAndModeKey(t *testing.T) {
	section := pbfPortSection(t, "4.1 Companion mode (ODD owns the change)", 2)
	pbfPortHas(t, section,
		"[recipes.plan-build-flow.config] mode",
		"`odd/tasks/<change>.md`",
		"`odd/changes/",
		"`odd/specs/")
}

func TestPlanBuildFlowPortSkill72PRGateAcceptsTheODDPlan(t *testing.T) {
	section := pbfPortSection(t, "7.2 PR creation gate (hard stop)", 3)
	pbfPortHas(t, section, "In `odd` mode (Section 4.1)", "`odd/tasks/<change>.md`", "`odd/changes/<change>/`")
}

func TestPlanBuildFlowPortSkillAndReadmeEnumerateTheSixHighRiskItems(t *testing.T) {
	skill := pbfPortSection(t, "Refutations of a `none` change", 3)
	readme := pbfPortNorm(pbfPortReadme(t))
	for surface, text := range map[string]string{"SKILL": skill, "README": readme} {
		t.Run(surface, func(t *testing.T) {
			pbfPortHas(t, text,
				"1 data or irreversible effects that cannot be rebuilt",
				"2 security",
				"3 contracts others already consume",
				"4 concurrency",
				"5 delivery or environment",
				"6 no test would catch a regression",
				"The change's author records the trailer",
				"never a permission the user has to grant")
		})
	}
}

func TestPlanBuildFlowPortSkillHasAmbientAutoInvoke(t *testing.T) {
	text := pbfPortSkill(t)
	pbfPortHas(t, text, "auto_invoke:")
	pbfPortHas(t, strings.ToLower(text), "substantial")
	pbfPortLacks(t, strings.SplitN(text, "auto_invoke", 2)[0], "/plan")
}

func TestPlanBuildFlowPortRecipeSurfaceExcludesSessionControlsAndRemovedContract(t *testing.T) {
	raw := pbfPortRecipe(t)
	keys := pbfPortSub(t, raw, "config").Keys()
	if slices.Contains(keys, "chained_"+"pr_default") {
		t.Error("retired chained PR key is in the schema")
	}
	var modeShaped []string
	for _, k := range keys {
		if strings.Contains(strings.ToLower(k), "mode") {
			modeShaped = append(modeShaped, k)
		}
	}
	if !slices.Equal(modeShaped, []string{"mode"}) {
		t.Errorf("mode-shaped config keys = %v", modeShaped)
	}

	surface := pbfPortSurface(t)
	pbfPortLacks(t, surface, "review_"+"bud"+"get")
	skill := pbfPortSkill(t)
	if !pbfPortMatches(t, skill, `(?im)^#{1,6}\s*7\.5\s+No layer above the agent\b`) {
		t.Error("section 7.5 `No layer above the agent` is missing")
	}
	pbfPortHas(t, pbfPortNorm(skill), "There is no third layer in CI")
	if pbfPortMatches(t, skill, `(?im)^#{1,6}\s*Review workload budget\b`) {
		t.Error("retired Review workload budget section survives")
	}
	if pbfPortMatches(t, skill, `(?im)^\s*WARN:\s*review budget\b`) {
		t.Error("retired review budget warning survives")
	}
	catalogSection := strings.ToLower(pbfPortCatalog(t))
	allowed := pbfPortAllowedExternal(surface)
	for _, term := range []string{"gentle-" + "ai", "gentle-" + "pi"} {
		pbfPortLacks(t, allowed, term)
		pbfPortLacks(t, catalogSection, term)
	}
}

func TestPlanBuildFlowPortConfigHelpTextStatesPersistencePreference(t *testing.T) {
	field := pbfPortSub(t, pbfPortSub(t, pbfPortRecipe(t), "config"), "artifact_store_default")
	pbfPortHas(t, pbfPortStr(t, field, "help_text"), "persistence preference", "readiness")
}

func TestPlanBuildFlowPortBriefRuleSixStatesPersistencePreferenceAndReadinessInvariant(t *testing.T) {
	rule6 := pbfPortRules(t)[5]
	if n := strings.Count(rule6, "{config.artifact_store_default}"); n != 1 {
		t.Errorf("rule 6 placeholder count = %d", n)
	}
	pbfPortHas(t, rule6, "persistence preference", "readiness", "file-backed", "never")
}

func TestPlanBuildFlowPortSkillSeparatesPersistenceFromReadiness(t *testing.T) {
	skill := pbfPortNorm(strings.ToLower(pbfPortSkill(t)))
	pbfPortHas(t, skill,
		"persistence preference", "readiness", "file-backed", "mirror", "memory-only",
		"never replaces", "per-tier file minima", "never consulted for readiness")
}

func TestPlanBuildFlowPortReadmeDeliveryContractsStateFileBackedReadiness(t *testing.T) {
	pbfPortHas(t, strings.ToLower(pbfPortReadme(t)),
		"persistence preference", "file-backed", "openspec/changes/<slug>/", "memory-only", "mirror")
}

func TestPlanBuildFlowPortCatalogDocumentsStorePreferenceAndReadinessInvariant(t *testing.T) {
	pbfPortHas(t, strings.ToLower(pbfPortCatalog(t)),
		"persistence preference", "file-backed", "openspec/changes/<slug>/")
}

func TestPlanBuildFlowPortVersionAndCatalogDocumentationUseCurrentContract(t *testing.T) {
	if got := pbfPortStr(t, pbfPortSub(t, pbfPortRecipe(t), "recipe"), "version"); got != "1.8.0" {
		t.Errorf("recipe version = %q", got)
	}
	for _, text := range []string{pbfPortReadme(t), pbfPortCatalog(t)} {
		pbfPortHas(t, text, "artifact_store_default", "openspec", "engram", "both", "1.8.0")
	}
}

func TestPlanBuildFlowPortPromotionOpenSpecArchiveAndTrackerClosureAreDistinguished(t *testing.T) {
	readme := strings.ToLower(pbfPortNorm(pbfPortReadme(t)))
	pbfPortHas(t, readme, "pre-merge", "tracker item closure", "ai-specs worktree-cleanup", "openspec")
}

func TestPlanBuildFlowPortVerificationEvidenceSourceSelectionContractIsDocumented(t *testing.T) {
	readme := pbfPortNorm(pbfPortReadme(t))
	skill := pbfPortNorm(pbfPortSkill(t))
	pbfPortHas(t, pbfPortNorm(readme), "The gate passes only when that receipt exists for HEAD, every command exits `0`, and the declared commands are the ones the receipt records.")
	pbfPortHas(t, skill,
		"The evidence of a `standard` change is the **verify receipt** of its committed HEAD",
		"`verify-report.md` is no longer read",
		"`ai-specs verify` refuses, writing nothing",
		"a `standard` change additionally needs a passing verify receipt for HEAD")
	pbfPortLacks(t, readme, "Success Criteria", "Success-criteria mapping")
}

func TestPlanBuildFlowPortCrossRepoArtifactScopeRecipeContract(t *testing.T) {
	readme := strings.ToLower(pbfPortReadme(t))
	skill := strings.ToLower(pbfPortSkill(t))
	catalog := strings.ToLower(pbfPortCatalog(t))
	surface := strings.Join([]string{readme, skill, catalog}, "\n")
	for _, text := range []string{readme, skill, catalog} {
		pbfPortHas(t, text, "topology", "central", "superproject")
	}
	for _, text := range []string{skill, catalog} {
		pbfPortHas(t, text, "openspec/changes")
	}
	pbfPortHas(t, surface, "standalone", "fail-safe", "no duplication", "no orchestration")
	pbfPortLacks(t, surface, "[sdd]", "decision matrix", "artifact_root", "per-subrepository")

	raw := pbfPortRecipe(t)
	hooks := pbfPortTables(t, pbfPortSub(t, raw, "provides"), "hooks")
	if len(hooks) != 1 {
		t.Fatalf("provides.hooks = %d, want 1", len(hooks))
	}
	h := hooks[0]
	if pbfPortStr(t, h, "id") != "plan-build-gate" || pbfPortStr(t, h, "event") != "pre-tool-use" ||
		pbfPortStr(t, h, "matcher") != "Edit|Write|MultiEdit|NotebookEdit" || !pbfPortBool(t, h, "blocking") {
		t.Errorf("provided hook = %v", h.Any())
	}
	if got := pbfPortHooks(t, raw); !slices.Equal(got, [][2]string{{"on-sync", "validate-config"}}) {
		t.Errorf("hooks = %v", got)
	}
}

func TestPlanBuildFlowPortImplementationBriefReferencesWorktreeFlow(t *testing.T) {
	raw := pbfPortRecipe(t)
	combined := strings.ToLower(strings.Join(pbfPortRules(t), "\n"))
	pbfPortHas(t, combined, "worktree")
	pbfPortLacks(t, combined, "/build")
	if _, ok := raw.Get("conflicts_with"); ok {
		if slices.Contains(pbfPortStrings(t, raw, "conflicts_with"), "worktree-flow") {
			t.Error("recipe conflicts with worktree-flow")
		}
	}
}

func TestPlanBuildFlowPortSkillDerivesTheTierFromTheArtifacts(t *testing.T) {
	text := pbfPortNorm(strings.ToLower(pbfPortSkill(t)))
	pbfPortHas(t, text,
		"the tier is derived from the artifacts",
		"there is nothing to classify and no size to estimate",
		"the tier of a change is read by the cli",
		"a delta with no plan stays light: a delta never forces a plan",
		"odd's task size",
		"no line count forces a split",
		"the plan grammar (`## specs`, `## tasks`)",
		"a passing verify receipt for head",
		"promotion parity")
	pbfPortLacks(t, text, "change depth classifier", "classify change depth", "signal depth")
}

func TestPlanBuildFlowPortSkillHasPRAndArchiveGates(t *testing.T) {
	raw := pbfPortSkill(t)
	text := strings.ToLower(raw)
	pbfPortHas(t, text, "pr creation gate", "pre-merge archive gate", "pre-merge merge guardian")
	pbfPortHas(t, raw, "ai-specs gates premerge")
	pbfPortHas(t, text, "ships with the cli install")
	pbfPortLacks(t, text, "lib/_internal/premerge_guardian.py", "ai-specs/bin/premerge_guardian.py")
	pbfPortHas(t, text, "gh pr create", "before merge", "--stage pre-archive", "before moving")
}

func TestPlanBuildFlowPortRecipeDoesNotStagePremergeGuardianIntoProject(t *testing.T) {
	var targets []string
	if provides, ok := pbfPortRecipe(t).Table("provides"); ok {
		for _, tpl := range pbfPortTables(t, provides, "templates") {
			targets = append(targets, pbfPortStr(t, tpl, "target"))
		}
	}
	if slices.Contains(targets, "ai-specs/bin/premerge_guardian.py") {
		t.Error("recipe stages the premerge guardian into the project")
	}
	pbfPortHas(t, pbfPortSkill(t), "ai-specs gates premerge")
}

func TestPlanBuildFlowPortBriefMentionsDepthAndPRGate(t *testing.T) {
	combined := strings.ToLower(strings.Join(pbfPortRules(t), "\n"))
	pbfPortHas(t, combined, "classify", "tasks-only", "do not open a pr", "before merge")
}

func TestPlanBuildFlowPortFullTierRemovalCollapsesThePhaseMachine(t *testing.T) {
	normalized := pbfPortNorm(strings.ToLower(pbfPortSkill(t)))
	pbfPortHas(t, normalized,
		"removed: the full tier",
		"the former **full** tier is gone",
		"(`explore -> proposal -> spec/design -> tasks`)",
		"that dispatch is no longer part of this recipe",
		"`depth: full`, or graded with `--tier full`, blocks with the migration message",
		"rewriting the `depth:` line to `standard` and keeping the plan plus its spec delta",
		"standard and light remain collapsed and unchanged",
		"provider-neutral")
	pbfPortLacks(t, normalized,
		"current phase inline", "inline fallback", "stop and preserve",
		"incomplete artifact", "do not skip phases", "tasks waits for both outputs")
}

func TestPlanBuildFlowPortPreflightAndPresentationContractsAreComposed(t *testing.T) {
	skill := strings.ToLower(pbfPortSkill(t))
	readme := strings.ToLower(pbfPortReadme(t))
	combined := pbfPortNorm(skill + "\n" + readme)
	pbfPortHas(t, combined,
		"one session-level authority", "execution mode", "artifact store", "review budget",
		"delivery strategy", "chain strategy", "must never recollect",
		"must never recollect or override them", "intent", "scope", "key decisions",
		"affected areas", "risks", "open questions", "recommendations", "accept",
		"adjust", "stop", "labeled assumptions", "unresolved product decisions block")
}

func TestPlanBuildFlowPortStandardAndLightRemainCollapsed(t *testing.T) {
	skill := pbfPortNorm(strings.ToLower(pbfPortSkill(t)))
	pbfPortHas(t, skill, "standard", "light", "remain collapsed")
	pbfPortLacks(t, skill, "standard planning runs explore", "light planning runs explore")
}

func TestPlanBuildFlowPortPhaseContractStaysOutOfRecipeConfigAndNamedVocabulary(t *testing.T) {
	raw := pbfPortRecipe(t)
	if got := pbfPortSub(t, raw, "config").Keys(); !slices.Equal(got, []string{"artifact_store_default", "mode"}) {
		t.Errorf("config keys = %v", got)
	}
	rules := strings.Join(pbfPortRules(t), "\n")
	allowed := pbfPortAllowedExternal(pbfPortSurface(t))
	for _, term := range []string{"gentle-ai", "gentle ai"} {
		pbfPortLacks(t, strings.ToLower(rules), term)
		pbfPortLacks(t, allowed, term)
	}
}

func TestPlanBuildFlowPortSkillOrdersPromotionBeforeArchiveAndAGuardian(t *testing.T) {
	text := strings.ToLower(pbfPortSkill(t))
	pbfPortHas(t, text, "ai-specs specs promote", "promotion helper", "pre-archive", "archive-tail", "pre-merge guardian")
	normalized := pbfPortNorm(text)
	steps := []string{
		"1. implement and verify.",
		"4. promote canonical specs.",
		"5. in `openspec` mode, before moving the change folder, run the executable pre-archive gate",
		"6. after the pre-archive gate passes, run archive-tail",
		"7. run the pre-merge guardian",
	}
	positions := make([]int, len(steps))
	for i, step := range steps {
		positions[i] = strings.Index(normalized, step)
		if positions[i] < 0 {
			t.Errorf("missing step %q", step)
		}
	}
	if !slices.IsSorted(positions) {
		t.Errorf("lifecycle steps out of order: %v", positions)
	}
	pbfPortHas(t, normalized, "--stage pre-archive")
}

func TestPlanBuildFlowPortSkillSeparatesPromoterWritesFromGuardianValidation(t *testing.T) {
	normalized := pbfPortNorm(strings.ToLower(pbfPortSkill(t)))
	pbfPortHas(t, normalized, "only the promoter writes", "guardian only validates", "read-only")
}

func TestPlanBuildFlowPortBriefRuleOrdersPromotionBeforeThePreArchiveGuardian(t *testing.T) {
	gate := pbfPortNorm(pbfPortRules(t)[4])
	idx := func(s string) int {
		i := strings.Index(gate, s)
		if i < 0 {
			t.Errorf("rule 5 misses %q", s)
		}
		return i
	}
	promote, preArchive := idx("promote canonical specs"), idx("pre-archive guardian")
	archive, guardian := idx("archive the change folder"), idx("pre-merge guardian")
	if !(promote < preArchive && preArchive < archive && archive < guardian) {
		t.Errorf("order promote=%d pre-archive=%d archive=%d guardian=%d", promote, preArchive, archive, guardian)
	}
}

func TestPlanBuildFlowPortReadmeAndCatalogDocumentPromotionRolesAndOrder(t *testing.T) {
	for name, text := range map[string]string{
		"readme":  strings.ToLower(pbfPortReadme(t)),
		"catalog": strings.ToLower(pbfPortCatalog(t)),
	} {
		t.Run(name, func(t *testing.T) {
			normalized := pbfPortNorm(text)
			pbfPortHas(t, normalized, "ai-specs specs promote", "only the promoter writes", "guardian only validates")
			p, a := strings.Index(normalized, "promote"), strings.Index(normalized, "archive-tail")
			if p < 0 || a < 0 || p >= a {
				t.Errorf("promote at %d must precede archive-tail at %d", p, a)
			}
		})
	}
}

// ---- plan-build-flow-read-promoted-specs ----

// pbfPortSkillOnly is SKILL.md alone: the read-first contract must be in the always
// loaded file, not only in a reference the agent may never open.
func pbfPortSkillOnly(t *testing.T) string {
	t.Helper()
	return pbfPortRead(t, append(pbfPortRecipeDir(), "skills", pbfPortID, "SKILL.md")...)
}

func TestPlanBuildFlowPortSkillReadsPromotedSpecsFirstInBothModes(t *testing.T) {
	skill := pbfPortNorm(strings.ToLower(pbfPortSkillOnly(t)))
	pbfPortHas(t, skill,
		"## 3.1 promoted specs first (explore, plan, verify)",
		"`odd/specs/<domain>/spec.md` in `odd` mode",
		"`openspec/specs/<domain>/spec.md` in `openspec` mode",
		"`promoted_specs`",
		"before any broad codebase scan",
		"references/promoted-specs.md",
	)
}

func TestPlanBuildFlowPortSkillCarriesTheExplorerDelegationContract(t *testing.T) {
	skill := pbfPortNorm(strings.ToLower(pbfPortSkillOnly(t)))
	pbfPortHas(t, skill,
		"explorer delegation contract",
		"pass the matching promoted spec paths in the prompt",
		"read them **first**",
		"invariants, api contracts, schemas/tables, state transitions, error codes, and entry-point file paths",
		"instead of rediscovering the domain",
	)
	refs := pbfPortNorm(strings.ToLower(pbfPortSkill(t)))
	pbfPortHas(t, refs, "read these promoted specs first, before scanning any source code", "report any drift")
}

func TestPlanBuildFlowPortSkillExcludesHistoricalLogsFromTheDefaultRead(t *testing.T) {
	skill := pbfPortNorm(strings.ToLower(pbfPortSkillOnly(t)))
	pbfPortHas(t, skill, "specs vs. history", "`odd/tasks/`, `odd/evidence/`", "`openspec/changes/archive/`",
		"not bulk-read by default", "trace historical rationale")
}

func TestPlanBuildFlowPortSkillTrustsButVerifiesAndChecksVerifyCoherence(t *testing.T) {
	skill := pbfPortNorm(strings.ToLower(pbfPortSkillOnly(t)))
	pbfPortHas(t, skill,
		"trust but verify",
		"code is ground truth for current signatures and line numbers",
		"surface the drift and reconcile it in the change's delta",
		"(`added`/`modified`/`removed`) against the promoted spec of each touched domain",
		"both the change's delta/tasks and the existing invariants of every touched promoted spec",
	)
}

func TestPlanBuildFlowPortReferenceDocumentsPromotedSpecAuthoringHygiene(t *testing.T) {
	ref := pbfPortNorm(strings.ToLower(pbfPortRead(t,
		append(pbfPortRecipeDir(), "skills", pbfPortID, "references", "promoted-specs.md")...)))
	pbfPortHas(t, ref,
		"## 7. authoring discipline for promoted specs",
		"invariants", "state transitions", "error codes", "entry-point file paths",
		"narrative changelogs", "code dumps", "line numbers (they drift)",
		"the promoter is the only writer",
	)
}

func TestPlanBuildFlowPortReadmeDescribesTheSpecLoop(t *testing.T) {
	readme := pbfPortNorm(pbfPortReadme(t))
	pbfPortHas(t, readme, "## Spec loop: read → plan → verify → promote", "`promoted_specs`",
		"1. **Read**", "2. **Plan**", "3. **Verify**", "4. **Promote**")
}

func TestPlanBuildFlowPortBriefRuleReadsPromotedSpecsFirst(t *testing.T) {
	rules := pbfPortRules(t)
	last := rules[len(rules)-1]
	pbfPortHas(t, last, "read the promoted specs the request touches", "`odd/specs/`", "`openspec/specs/`",
		"explorer subagent", "do not bulk-read task logs, evidence, or archives", "drift")
	if n := len(last); n > 500 {
		t.Errorf("promoted-spec brief rule is %d bytes; keep it terse (<= 500)", n)
	}
}

func TestPlanBuildFlowPortMaterializationRendersThePromotedSpecRule(t *testing.T) {
	e := pbfPortNew(t)
	e.add()
	e.syncOK()
	content := e.agents()
	pbfPortHas(t, content, "read the promoted specs the request touches")
	a, b := strings.Index(content, "artifact-derived plan"), strings.Index(content, "read the promoted specs the request touches")
	if a < 0 || b < 0 || a >= b {
		t.Errorf("promoted-spec rule (%d) must follow the presentation rule (%d)", b, a)
	}
}
