// Ported from tests/test_recipe_config_write.py: `recipe configure` surgical
// manifest writes, observed on ai-specs/ai-specs.toml.
//
// The package has no TOML parser, so where Python re-parsed the manifest the
// port asserts the exact manifest text (dotted and inline cases) or the exact
// lines of one section (insertion cases, whose blank-line layout is not the point).
package blackbox

import (
	"path/filepath"
	"strings"
	"testing"
)

// Recipe with exactly the config fields the scenarios need. branches is an
// unconstrained array so list values pass schema validation and reach the writer.
const configWriteRecipeX = `[recipe]
id = "x"
name = "X"
description = "test recipe x"
version = "1.0.0"

[config.a]
required = false
type = "string"

[config.branch]
required = false
type = "string"

[config.base_branch]
required = false
type = "string"

[config.board_id]
required = false
type = "string"

[config.url]
required = false
type = "string"

[config.k]
required = false
type = "string"

[config.branches]
required = false
type = "array"

[config.auto_remove_merged]
required = false
type = "boolean"

[config.reconcile]
scope_field = "board_id"
max_age_seconds = 900

[[config.reconcile.expectations]]
event = "delivery"
property = "list"
config_field = "default_list"
`

const configWriteRecipeDotted = `[recipe]
id = "my.recipe"
name = "My Recipe"
description = "dotted recipe id fixture"
version = "1.0.0"

[config.base_branch]
required = false
type = "string"
`

const configWriteReconcileInline = "[recipes.x]\nenabled = true\n\n[recipes.x.config]\n" +
	"board_id = \"b1\"\n" +
	"reconcile = { scope_field = \"board_id\", max_age_seconds = 900, " +
	"expectations = [{ event = \"delivery\", property = \"list\", " +
	"config_field = \"default_list\" }] }  # recipe-owned\n"

// configWriteEnv is a project manifest plus the isolated home whose catalog
// declares recipes x and my.recipe.
type configWriteEnv struct {
	home     string
	root     string
	manifest string
}

func configWriteSetup(t *testing.T, manifest string) configWriteEnv {
	t.Helper()
	home := isolatedHomeIn(t, TempDir(t), false)
	PopulateCatalog(t, home, "x", configWriteRecipeX)
	PopulateCatalog(t, home, "my.recipe", configWriteRecipeDotted)
	root := TempDir(t)
	path := filepath.Join(root, "ai-specs", "ai-specs.toml")
	WriteFile(t, path, manifest)
	return configWriteEnv{home: home, root: root, manifest: path}
}

func (e configWriteEnv) configure(t *testing.T, args ...string) Result {
	t.Helper()
	return RunWith(t, e.root, Options{Home: e.home}, append([]string{"recipe", "configure"}, args...)...)
}

func (e configWriteEnv) text(t *testing.T) string {
	t.Helper()
	return ReadFile(t, e.manifest)
}

func configWriteWantExit(t *testing.T, r Result, code int) {
	t.Helper()
	if r.Code != code {
		t.Fatalf("exit = %d, want %d\nstdout:\n%s\nstderr:\n%s", r.Code, code, r.Stdout, r.Stderr)
	}
}

func configWriteWantContains(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("missing %q in:\n%s", want, got)
	}
}

func configWriteWantAbsent(t *testing.T, got, unwanted string) {
	t.Helper()
	if strings.Contains(got, unwanted) {
		t.Errorf("unexpected %q in:\n%s", unwanted, got)
	}
}

func configWriteWantText(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("manifest =\n%s\nwant\n%s", got, want)
	}
}

// configWriteSectionLines returns the non-empty lines of the table opened by header.
func configWriteSectionLines(t *testing.T, text, header string) []string {
	t.Helper()
	_, rest, ok := strings.Cut(text, header+"\n")
	if !ok {
		t.Fatalf("missing table %s in:\n%s", header, text)
	}
	var lines []string
	for _, line := range strings.Split(rest, "\n") {
		if strings.HasPrefix(line, "[") {
			break
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func configWriteWantSectionLine(t *testing.T, text, header, want string) {
	t.Helper()
	for _, line := range configWriteSectionLines(t, text, header) {
		if line == want {
			return
		}
	}
	t.Errorf("table %s lacks line %q in:\n%s", header, want, text)
}

// configWriteWantRejected asserts a writer refusal: exit 1, the reason on
// stdout and the manifest byte-identical.
func configWriteWantRejected(t *testing.T, e configWriteEnv, before, reason string, args ...string) {
	t.Helper()
	r := e.configure(t, args...)
	configWriteWantExit(t, r, 1)
	configWriteWantContains(t, r.Stdout, reason)
	configWriteWantText(t, e.text(t), before)
}

func TestConfigWriteReplaceExistingKey(t *testing.T) {
	e := configWriteSetup(t, "[project]\nname = \"p\"\n\n"+
		"[recipes.x]\nenabled = true\nversion = \"1.0\"\n\n"+
		"[recipes.x.config]\nbase_branch = \"main\"  # keep-me-comment\n# other comment\n")
	configWriteWantExit(t, e.configure(t, "x", "--set", "base_branch=develop"), 0)
	text := e.text(t)
	configWriteWantContains(t, text, `base_branch = "develop"`)
	configWriteWantContains(t, text, "# other comment")
	configWriteWantAbsent(t, text, `base_branch = "main"`)
}

func TestConfigWriteInsertMissingKey(t *testing.T) {
	e := configWriteSetup(t, "[recipes.x]\nenabled = true\nversion = \"1.0\"\n\n"+
		"[recipes.x.config]\ndefault_list = \"In Progress\"\n\n"+
		"[recipes.other]\nenabled = false\n")
	configWriteWantExit(t, e.configure(t, "x", "--set", "board_id=0123456789abcdef01234567"), 0)
	text := e.text(t)
	configWriteWantContains(t, text, `board_id = "0123456789abcdef01234567"`)
	configWriteWantContains(t, text, `default_list = "In Progress"`)
	configWriteWantSectionLine(t, text, "[recipes.x.config]", `board_id = "0123456789abcdef01234567"`)
	configWriteWantSectionLine(t, text, "[recipes.x.config]", `default_list = "In Progress"`)
	configWriteWantSectionLine(t, text, "[recipes.other]", "enabled = false")
}

func TestConfigWriteCommentsPreserved(t *testing.T) {
	e := configWriteSetup(t, "[recipes.x]\nenabled = true\nversion = \"1\"\n\n"+
		"[recipes.x.config]\n# keep this exact comment\na = \"1\"\n")
	configWriteWantExit(t, e.configure(t, "x", "--set", `a="2"`), 0)
	configWriteWantContains(t, e.text(t), "# keep this exact comment\n")
}

func TestConfigWriteInsertConfigBlockWhenAbsent(t *testing.T) {
	e := configWriteSetup(t, "[recipes.x]\nenabled = true\nversion = \"1\"\n\n[recipes.y]\nenabled = false\n")
	configWriteWantExit(t, e.configure(t, "x", "--set", "board_id=abc"), 0)
	text := e.text(t)
	configWriteWantSectionLine(t, text, "[recipes.x.config]", `board_id = "abc"`)
	configWriteWantSectionLine(t, text, "[recipes.y]", "enabled = false")
}

func TestConfigWriteAppendFullBlockWhenRecipeAbsent(t *testing.T) {
	e := configWriteSetup(t, "[project]\nname = \"p\"\n")
	configWriteWantExit(t, e.configure(t, "x", "--set", "k=v"), 0)
	text := e.text(t)
	configWriteWantText(t, text, "[project]\nname = \"p\"\n\n[recipes.x]\nenabled = true\n\n[recipes.x.config]\nk = \"v\"\n")
	configWriteWantAbsent(t, text, "version =")
}

func TestConfigWriteBoolSerialization(t *testing.T) {
	e := configWriteSetup(t, "[recipes.x]\nenabled = true\nversion = \"1\"\n\n[recipes.x.config]\n")
	configWriteWantExit(t, e.configure(t, "x", "--set", "auto_remove_merged=true"), 0)
	text := e.text(t)
	configWriteWantContains(t, text, "auto_remove_merged = true")
	configWriteWantAbsent(t, text, "True")
}

// A writer-level rejection leaves the manifest byte-identical.
func TestConfigWriteInvalidWriteRestoresOriginal(t *testing.T) {
	original := "[recipes.x]\nenabled = true\nversion = \"1\"\n\n[recipes.x.config]\n" +
		"branches = [\n  \"main\",\n  \"develop\",\n]\na = \"1\"\n"
	e := configWriteSetup(t, original)
	configWriteWantRejected(t, e, original, "cannot replace multiline value for key 'branches'",
		"x", "--set", `branches=["release"]`)
}

// The CLI rejects a missing --set at the argument boundary, before any write.
func TestConfigWriteEmptyValuesIsNoop(t *testing.T) {
	original := "[recipes.x]\nenabled = true\n"
	e := configWriteSetup(t, original)
	r := e.configure(t, "x", "--json")
	configWriteWantExit(t, r, 2)
	configWriteWantContains(t, r.Stderr, "one of --inspect or --set is required")
	configWriteWantText(t, e.text(t), original)
}

func TestConfigWriteQuotedKeyID(t *testing.T) {
	e := configWriteSetup(t, "[project]\nname = \"p\"\n")
	configWriteWantExit(t, e.configure(t, "my.recipe", "--set", "base_branch=main"), 0)
	text := e.text(t)
	configWriteWantContains(t, text, `[recipes."my.recipe"]`)
	configWriteWantContains(t, text, `[recipes."my.recipe".config]`)
	configWriteWantSectionLine(t, text, `[recipes."my.recipe".config]`, `base_branch = "main"`)
}

func TestConfigWriteInlineCommentSurvivesReplacement(t *testing.T) {
	e := configWriteSetup(t, "[recipes.x]\nenabled = true\n\n[recipes.x.config]\n"+
		"branch = \"main\"  # team decision\n")
	configWriteWantExit(t, e.configure(t, "x", "--set", "branch=develop"), 0)
	configWriteWantContains(t, e.text(t), `branch = "develop"  # team decision`)
}

func TestConfigWriteHashInsideStringIsNotComment(t *testing.T) {
	e := configWriteSetup(t, "[recipes.x]\nenabled = true\n\n[recipes.x.config]\n"+
		"url = \"https://example.test/#fragment\"\n"+
		"branch = \"main\"  # keep\n")
	configWriteWantExit(t, e.configure(t, "x", "--set", "branch=develop"), 0)
	text := e.text(t)
	configWriteWantContains(t, text, `url = "https://example.test/#fragment"`)
	configWriteWantContains(t, text, `branch = "develop"  # keep`)
}

func TestConfigWriteSemanticNoopPreservesOriginalBytes(t *testing.T) {
	original := "[recipes.x]\nenabled = true\n\n[recipes.x.config]\nbranch='main' # formatted\n"
	e := configWriteSetup(t, original)
	configWriteWantExit(t, e.configure(t, "x", "--set", "branch=main"), 0)
	configWriteWantText(t, e.text(t), original)
}

func TestConfigWriteDottedUpdateOfInlineTablePreservesSiblingsAndComment(t *testing.T) {
	e := configWriteSetup(t, configWriteReconcileInline)
	configWriteWantExit(t, e.configure(t, "x", "--set", "reconcile.max_age_seconds=1200"), 0)
	text := e.text(t)
	configWriteWantContains(t, text, "# recipe-owned")
	configWriteWantContains(t, text, `board_id = "b1"`)
	configWriteWantText(t, text, strings.Replace(configWriteReconcileInline, "max_age_seconds = 900", "max_age_seconds = 1200", 1))
}

func TestConfigWriteDottedNestedStructuredValueAssignment(t *testing.T) {
	e := configWriteSetup(t, configWriteReconcileInline)
	configWriteWantExit(t, e.configure(t, "x", "--set",
		`reconcile.expectations=[{event="merge",property="list",config_field="done_list"}]`), 0)
	configWriteWantText(t, e.text(t), "[recipes.x]\nenabled = true\n\n[recipes.x.config]\n"+
		"board_id = \"b1\"\n"+
		"reconcile = { scope_field = \"board_id\", max_age_seconds = 900, "+
		"expectations = [{ event = \"merge\", property = \"list\", config_field = \"done_list\" }] }  # recipe-owned\n")
}

func TestConfigWriteDottedUpdateOfHeaderTableReplacesLeafLine(t *testing.T) {
	e := configWriteSetup(t, "[recipes.x]\nenabled = true\n\n[recipes.x.config]\n"+
		"board_id = \"b1\"\n\n"+
		"[recipes.x.config.reconcile]\n"+
		"scope_field = \"board_id\"\n"+
		"max_age_seconds = 900  # keep\n\n"+
		"[[recipes.x.config.reconcile.expectations]]\n"+
		"event = \"delivery\"\nproperty = \"list\"\nconfig_field = \"default_list\"\n")
	configWriteWantExit(t, e.configure(t, "x", "--set", "reconcile.max_age_seconds=1200"), 0)
	text := e.text(t)
	configWriteWantContains(t, text, "max_age_seconds = 1200  # keep")
	configWriteWantContains(t, text, `scope_field = "board_id"`)
	configWriteWantText(t, text, "[recipes.x]\nenabled = true\n\n[recipes.x.config]\n"+
		"board_id = \"b1\"\n\n"+
		"[recipes.x.config.reconcile]\n"+
		"scope_field = \"board_id\"\n"+
		"max_age_seconds = 1200  # keep\n\n"+
		"[[recipes.x.config.reconcile.expectations]]\n"+
		"event = \"delivery\"\nproperty = \"list\"\nconfig_field = \"default_list\"\n")
}

func TestConfigWriteDottedUpdateCreatesInlineTableWhenAbsent(t *testing.T) {
	e := configWriteSetup(t, "[recipes.x]\nenabled = true\n\n[recipes.x.config]\nboard_id = \"b1\"\n")
	configWriteWantExit(t, e.configure(t, "x", "--set", "reconcile.max_age_seconds=1200"), 0)
	configWriteWantText(t, e.text(t), "[recipes.x]\nenabled = true\n\n[recipes.x.config]\n"+
		"board_id = \"b1\"\nreconcile = { max_age_seconds = 1200 }\n")
}

func TestConfigWriteDottedAndWholeTableForSameRootIsRejected(t *testing.T) {
	e := configWriteSetup(t, configWriteReconcileInline)
	configWriteWantRejected(t, e, configWriteReconcileInline,
		"cannot combine a whole-table and a dotted update for key(s): reconcile",
		"x",
		"--set", `reconcile={scope_field="board_id"}`,
		"--set", "reconcile.max_age_seconds=1200")
}

func TestConfigWriteDottedLeafCollidingWithSubtableIsRejectedWithoutRewrite(t *testing.T) {
	original := "[recipes.x]\nenabled = true\n\n[recipes.x.config]\n" +
		"board_id = \"b1\"\n\n" +
		"[recipes.x.config.reconcile]\n" +
		"scope_field = \"board_id\"\n" +
		"[[recipes.x.config.reconcile.expectations]]\n" +
		"event = \"delivery\"\nproperty = \"list\"\nconfig_field = \"default_list\"\n"
	e := configWriteSetup(t, original)
	configWriteWantRejected(t, e, original, "invalid TOML after config write",
		"x", "--set",
		`reconcile.expectations=[{event="delivery",property="list",config_field="other"}]`)
}

func TestConfigWriteDottedSemanticNoopPreservesOriginalBytes(t *testing.T) {
	e := configWriteSetup(t, configWriteReconcileInline)
	configWriteWantExit(t, e.configure(t, "x", "--set", "reconcile.max_age_seconds=900"), 0)
	configWriteWantText(t, e.text(t), configWriteReconcileInline)
}

func TestConfigWriteMultilineValueIsRejectedWithoutRewrite(t *testing.T) {
	original := "[recipes.x]\nenabled = true\n\n[recipes.x.config]\n" +
		"branches = [\n  \"main\",\n  \"develop\",\n]\n" +
		"other = \"keep\"\n"
	e := configWriteSetup(t, original)
	configWriteWantRejected(t, e, original, "multiline", "x", "--set", `branches=["release"]`, "--json")
}
