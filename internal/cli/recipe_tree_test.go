package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/schema"
)

// ROB-15 S1/S2/S4: on a terminal, `recipe add` walks a recipe with branch keys
// as a tree: the branch key (provider) first, then the CLI gate over the
// answered provider (its "Install <bin> now?" offer), then only the fields of
// that provider, then the provider's MCP and its env. Off the terminal the
// verb is unchanged.

const recipeTreeFixture = `[recipe]
id = "tree"
name = "tree recipe"
description = "fixture recipe tree"
version = "1.0.0"

[[deps.cli]]
binary = "ghx"
purpose = "github CLI"
when_config = { provider = "github" }

[[deps.cli]]
binary = "glx"
purpose = "gitlab CLI"
when_config = { provider = "gitlab" }

[config.provider]
required = false
type = "string"
default = "github"
enum = ["github", "gitlab"]

[config.board]
required = false
type = "string"
required_when = { provider = "gitlab" }

[config.scope]
required = false
type = "string"

[[provides.mcp]]
id = "gl"
command = "gl"
env = { GL_TOKEN = "$GL_TOKEN" }
when_config = { provider = "gitlab" }

[[provides.mcp]]
id = "hub"
command = "hub"
when_config = { provider = "github" }
`

type recipeTreeRun struct {
	stdout, stderr string
	code           int
	transcript     []string
	gated          []map[string]any
	envScopes      [][]string
	manifest       string
	opened         int
	closed         int
}

func runRecipeTree(t *testing.T, tty bool, p *scriptedWizardPrompts, gate wizardDepGateOutcome) recipeTreeRun {
	t.Helper()
	return runRecipeTreeFixture(t, "tree", recipeTreeFixture, tty, p, gate)
}

func runRecipeTreeFixture(t *testing.T, recipeID, recipeBody string, tty bool, p *scriptedWizardPrompts, gate wizardDepGateOutcome) recipeTreeRun {
	t.Helper()
	home := t.TempDir()
	skillsWriteFile(t, filepath.Join(home, "catalog", "recipes", recipeID, "recipe.toml"), recipeBody)
	project := t.TempDir()
	manifest := filepath.Join(project, "ai-specs", "ai-specs.toml")
	skillsWriteFile(t, manifest, "[project]\nname = \""+recipeID+"\"\n")

	var run recipeTreeRun
	seams := recipeTailSeams{
		openWizard: func(io.Reader, io.Writer) (wizardPrompts, func(), int) {
			run.opened++
			return p, func() { run.closed++ }, 0
		},
		depGate: func(loaded *schema.Recipe, cfg map[string]any) wizardDepGateOutcome {
			run.gated = append(run.gated, cfg)
			return gate
		},
		envOffer: func(_ string, ids []string) error {
			run.envScopes = append(run.envScopes, ids)
			return nil
		},
	}
	var stdout, stderr bytes.Buffer
	run.code = runRecipeAddFlow([]string{"recipe", "add", recipeID, project}, home,
		strings.NewReader(""), &stdout, &stderr, "", tty, seams)
	run.stdout, run.stderr = stdout.String(), stderr.String()
	run.transcript = p.transcript
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	run.manifest = string(data)
	return run
}

// wantTranscriptOrder asserts each prefix matches the transcript line at the
// same position and that no prompt follows the last one.
func wantTranscriptOrder(t *testing.T, got []string, prefixes ...string) {
	t.Helper()
	if len(got) != len(prefixes) {
		t.Fatalf("transcript has %d calls, want %d:\n%s", len(got), len(prefixes), strings.Join(got, "\n"))
	}
	for i, prefix := range prefixes {
		if !strings.HasPrefix(got[i], prefix) {
			t.Errorf("transcript[%d] = %q, want prefix %q", i, got[i], prefix)
		}
	}
}

func TestRecipeAddTreeGitlabWalksProviderCliFieldsMcpEnv(t *testing.T) {
	p := &scriptedWizardPrompts{t: t}
	p.confirmQ = []scriptedConfirm{{answer: true, ok: true}, {answer: true, ok: true}}
	p.selectQ = []scriptedSelect{{answer: "gitlab", ok: true}}
	p.textQ = []scriptedTextAnswer{{answers: []string{"B-1"}}, {answers: []string{"repo"}}}
	run := runRecipeTree(t, true, p, wizardDepGateOutcome{Proceed: true})

	if run.code != 0 {
		t.Fatalf("exit = %d, stderr = %q", run.code, run.stderr)
	}
	wantTranscriptOrder(t, run.transcript,
		"confirm: Configure now?",
		"select: tree.provider (optional, string) | choices=[github gitlab]",
		"text: tree.board (required, string)",
		`answer: "B-1" ok=true`,
		"text: tree.scope (optional, string)",
		`answer: "repo" ok=true`,
		"confirm: Configure the gl MCP now? | def=true",
	)
	if len(run.gated) != 1 || run.gated[0]["provider"] != "gitlab" {
		t.Errorf("gate calls = %v, want one over provider=gitlab", run.gated)
	}
	if len(run.envScopes) != 1 || len(run.envScopes[0]) != 1 || run.envScopes[0][0] != "tree" {
		t.Errorf("env offer scopes = %v, want [[tree]]", run.envScopes)
	}
	for _, want := range []string{`provider = "gitlab"`, `board = "B-1"`, `scope = "repo"`} {
		if !strings.Contains(run.manifest, want) {
			t.Errorf("manifest lacks %s:\n%s", want, run.manifest)
		}
	}
}

func TestRecipeAddTreeGithubSkipsOtherProviderFieldsAndEnvlessMcp(t *testing.T) {
	p := &scriptedWizardPrompts{t: t}
	p.confirmQ = []scriptedConfirm{{answer: true, ok: true}}
	p.selectQ = []scriptedSelect{{answer: "github", ok: true}}
	p.textQ = []scriptedTextAnswer{{answers: []string{""}}}
	run := runRecipeTree(t, true, p, wizardDepGateOutcome{Proceed: true})

	if run.code != 0 {
		t.Fatalf("exit = %d, stderr = %q", run.code, run.stderr)
	}
	wantTranscriptOrder(t, run.transcript,
		"confirm: Configure now?",
		"select: tree.provider",
		"text: tree.scope",
		`answer: "" ok=true`,
	)
	if len(run.gated) != 1 || run.gated[0]["provider"] != "github" {
		t.Errorf("gate calls = %v, want one over provider=github", run.gated)
	}
	if len(run.envScopes) != 0 {
		t.Errorf("an env-less MCP must not open the env offer: %v", run.envScopes)
	}
	if want := "  ✓ MCP hub needs no environment variables; the next sync renders it\n"; !strings.Contains(run.stdout, want) {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}
	if !strings.Contains(run.manifest, `provider = "github"`) {
		t.Errorf("manifest lacks the provider answer:\n%s", run.manifest)
	}
}

func TestRecipeAddTreeGateDeclineStopsBeforeFieldsAndWritesNothing(t *testing.T) {
	p := &scriptedWizardPrompts{t: t}
	p.confirmQ = []scriptedConfirm{{answer: true, ok: true}}
	p.selectQ = []scriptedSelect{{answer: "gitlab", ok: true}}
	run := runRecipeTree(t, true, p, wizardDepGateOutcome{})

	if run.code != 0 {
		t.Fatalf("exit = %d, stderr = %q", run.code, run.stderr)
	}
	if run.stderr != "Skipped tree (CLI deps not ready)\n" {
		t.Errorf("stderr = %q, want the frozen Skipped line", run.stderr)
	}
	wantTranscriptOrder(t, run.transcript, "confirm: Configure now?", "select: tree.provider")
	if strings.Contains(run.manifest, `provider = "gitlab"`) {
		t.Errorf("a declined gate must not write the answer:\n%s", run.manifest)
	}
	if len(run.envScopes) != 0 {
		t.Errorf("a declined gate must not reach the env offer: %v", run.envScopes)
	}
}

func TestRecipeAddTreeMcpDeclineSkipsEnvOffer(t *testing.T) {
	p := &scriptedWizardPrompts{t: t}
	p.confirmQ = []scriptedConfirm{{answer: true, ok: true}, {answer: false, ok: true}}
	p.selectQ = []scriptedSelect{{answer: "gitlab", ok: true}}
	p.textQ = []scriptedTextAnswer{{answers: []string{"B-1"}}, {answers: []string{""}}}
	run := runRecipeTree(t, true, p, wizardDepGateOutcome{Proceed: true})

	if run.code != 0 {
		t.Fatalf("exit = %d, stderr = %q", run.code, run.stderr)
	}
	if len(run.envScopes) != 0 {
		t.Errorf("a declined MCP must not open the env offer: %v", run.envScopes)
	}
	if want := "You can configure the MCP environment later with: ai-specs configure-recipes\n"; !strings.Contains(run.stdout, want) {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}
	if !strings.Contains(run.manifest, `board = "B-1"`) {
		t.Errorf("the answered fields must still be written:\n%s", run.manifest)
	}
}

// S4: off the terminal (CI) nothing is prompted and the frozen guidance stays.
func TestRecipeAddTreeOffTerminalPromptsNothing(t *testing.T) {
	p := &scriptedWizardPrompts{t: t}
	run := runRecipeTree(t, false, p, wizardDepGateOutcome{Proceed: true})

	if run.code != 0 {
		t.Fatalf("exit = %d, stderr = %q", run.code, run.stderr)
	}
	if run.opened != 0 || len(run.transcript) != 0 || len(run.gated) != 0 || len(run.envScopes) != 0 {
		t.Errorf("non-interactive add must not prompt: opened=%d transcript=%v gated=%v env=%v",
			run.opened, run.transcript, run.gated, run.envScopes)
	}
	if !strings.Contains(run.stdout, "Next steps:\n  - Configure required values: ai-specs configure-recipes\n") {
		t.Errorf("stdout = %q, want the frozen Next steps block", run.stdout)
	}
}

const recipeTreeDependentBranchFixture = `[recipe]
id = "tree-dep"
name = "tree dep recipe"
description = "fixture recipe tree with dependent branch key"
version = "1.0.0"

[config.provider]
required = false
type = "string"
default = "trello"
enum = ["linear", "trello"]

[config.board]
required = false
type = "string"
required_when = { provider = "trello" }

[config.scope]
required = false
type = "string"

[[provides.mcp]]
id = "trello"
command = "trello-mcp"
env = { TRELLO_KEY = "$TRELLO_KEY" }
when_config = { board = "B-1" }

[[provides.mcp]]
id = "linear"
command = "linear-mcp"
when_config = { provider = "linear" }
`

func TestRecipeAddTreeDependentBranchLinearSkipsBoardAndTrelloMcp(t *testing.T) {
	p := &scriptedWizardPrompts{t: t}
	p.confirmQ = []scriptedConfirm{{answer: true, ok: true}}
	p.selectQ = []scriptedSelect{{answer: "linear", ok: true}}
	p.textQ = []scriptedTextAnswer{{answers: []string{"team"}}}
	run := runRecipeTreeFixture(t, "tree-dep", recipeTreeDependentBranchFixture, true, p, wizardDepGateOutcome{Proceed: true})

	if run.code != 0 {
		t.Fatalf("exit = %d, stderr = %q", run.code, run.stderr)
	}
	wantTranscriptOrder(t, run.transcript,
		"confirm: Configure now?",
		"select: tree-dep.provider (optional, string) | choices=[linear trello]",
		"text: tree-dep.scope (optional, string)",
		`answer: "team" ok=true`,
	)
	if len(run.envScopes) != 0 {
		t.Errorf("linear branch must not open env offer for trello MCP: %v", run.envScopes)
	}
	if want := "  ✓ MCP linear needs no environment variables; the next sync renders it\n"; !strings.Contains(run.stdout, want) {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}
	for _, want := range []string{`provider = "linear"`, `scope = "team"`} {
		if !strings.Contains(run.manifest, want) {
			t.Errorf("manifest lacks %s:\n%s", want, run.manifest)
		}
	}
	if !strings.Contains(run.manifest, `board = ""`) {
		t.Errorf("linear branch must leave board untouched:\n%s", run.manifest)
	}
	if run.opened != run.closed {
		t.Errorf("opened=%d != closed=%d", run.opened, run.closed)
	}
}

func TestRecipeAddTreeDependentBranchTrelloAsksProviderThenBoardThenTrelloMcp(t *testing.T) {
	p := &scriptedWizardPrompts{t: t}
	p.confirmQ = []scriptedConfirm{{answer: true, ok: true}, {answer: true, ok: true}}
	p.selectQ = []scriptedSelect{{answer: "trello", ok: true}}
	p.textQ = []scriptedTextAnswer{{answers: []string{"B-1"}}, {answers: []string{"team"}}}
	run := runRecipeTreeFixture(t, "tree-dep", recipeTreeDependentBranchFixture, true, p, wizardDepGateOutcome{Proceed: true})

	if run.code != 0 {
		t.Fatalf("exit = %d, stderr = %q", run.code, run.stderr)
	}
	wantTranscriptOrder(t, run.transcript,
		"confirm: Configure now?",
		"select: tree-dep.provider (optional, string) | choices=[linear trello]",
		"text: tree-dep.board (required, string)",
		`answer: "B-1" ok=true`,
		"text: tree-dep.scope (optional, string)",
		`answer: "team" ok=true`,
		"confirm: Configure the trello MCP now? | def=true",
	)
	if len(run.envScopes) != 1 || len(run.envScopes[0]) != 1 || run.envScopes[0][0] != "tree-dep" {
		t.Errorf("env offer scopes = %v, want [[tree-dep]]", run.envScopes)
	}
	for _, want := range []string{`provider = "trello"`, `board = "B-1"`, `scope = "team"`} {
		if !strings.Contains(run.manifest, want) {
			t.Errorf("manifest lacks %s:\n%s", want, run.manifest)
		}
	}
	if run.opened != run.closed {
		t.Errorf("opened=%d != closed=%d", run.opened, run.closed)
	}
}

func TestRecipeAddTreeDependentBranchCancelOnBoardWritesNothing(t *testing.T) {
	p := &scriptedWizardPrompts{t: t}
	p.confirmQ = []scriptedConfirm{{answer: true, ok: true}}
	p.selectQ = []scriptedSelect{{answer: "trello", ok: true}}
	p.textQ = []scriptedTextAnswer{{answers: nil}}
	run := runRecipeTreeFixture(t, "tree-dep", recipeTreeDependentBranchFixture, true, p, wizardDepGateOutcome{Proceed: true})

	if run.code != 0 {
		t.Fatalf("exit = %d, stderr = %q", run.code, run.stderr)
	}
	wantTranscriptOrder(t, run.transcript,
		"confirm: Configure now?",
		"select: tree-dep.provider (optional, string) | choices=[linear trello]",
		"text: tree-dep.board (required, string)",
		`answer: "" ok=false`,
	)
	if len(run.envScopes) != 0 {
		t.Errorf("cancelled branch prompt must not reach env offer: %v", run.envScopes)
	}
	if !strings.Contains(run.manifest, `board = ""`) || strings.Contains(run.manifest, "\nscope = ") {
		t.Errorf("cancelled branch prompt must not write wizard values:\n%s", run.manifest)
	}
	if run.opened != run.closed {
		t.Errorf("opened=%d != closed=%d", run.opened, run.closed)
	}
}

// A branch key gated by when_config (not required_when) waits for the key its
// when_config names: board is asked only after provider, and only under trello.
var recipeTreeWhenConfigBranchFixture = strings.Replace(recipeTreeDependentBranchFixture,
	`required_when = { provider = "trello" }`, `when_config = { provider = "trello" }`, 1)

func TestRecipeAddTreeWhenConfigBranchLinearSkipsBoard(t *testing.T) {
	p := &scriptedWizardPrompts{t: t}
	p.confirmQ = []scriptedConfirm{{answer: true, ok: true}}
	p.selectQ = []scriptedSelect{{answer: "linear", ok: true}}
	p.textQ = []scriptedTextAnswer{{answers: []string{"team"}}}
	run := runRecipeTreeFixture(t, "tree-dep", recipeTreeWhenConfigBranchFixture, true, p, wizardDepGateOutcome{Proceed: true})

	if run.code != 0 {
		t.Fatalf("exit = %d, stderr = %q", run.code, run.stderr)
	}
	wantTranscriptOrder(t, run.transcript,
		"confirm: Configure now?",
		"select: tree-dep.provider (optional, string) | choices=[linear trello]",
		"text: tree-dep.scope (optional, string)",
		`answer: "team" ok=true`,
	)
	for _, want := range []string{`provider = "linear"`, `scope = "team"`, `board = ""`} {
		if !strings.Contains(run.manifest, want) {
			t.Errorf("manifest lacks %s:\n%s", want, run.manifest)
		}
	}
	if run.opened != run.closed {
		t.Errorf("opened=%d != closed=%d", run.opened, run.closed)
	}
}

func TestRecipeAddTreeWhenConfigBranchTrelloAsksProviderThenBoard(t *testing.T) {
	p := &scriptedWizardPrompts{t: t}
	p.confirmQ = []scriptedConfirm{{answer: true, ok: true}, {answer: true, ok: true}}
	p.selectQ = []scriptedSelect{{answer: "trello", ok: true}}
	p.textQ = []scriptedTextAnswer{{answers: []string{"B-1"}}, {answers: []string{"team"}}}
	run := runRecipeTreeFixture(t, "tree-dep", recipeTreeWhenConfigBranchFixture, true, p, wizardDepGateOutcome{Proceed: true})

	if run.code != 0 {
		t.Fatalf("exit = %d, stderr = %q", run.code, run.stderr)
	}
	wantTranscriptOrder(t, run.transcript,
		"confirm: Configure now?",
		"select: tree-dep.provider (optional, string) | choices=[linear trello]",
		"text: tree-dep.board (optional, string)",
		`answer: "B-1" ok=true`,
		"text: tree-dep.scope (optional, string)",
		`answer: "team" ok=true`,
		"confirm: Configure the trello MCP now? | def=true",
	)
	for _, want := range []string{`provider = "trello"`, `board = "B-1"`, `scope = "team"`} {
		if !strings.Contains(run.manifest, want) {
			t.Errorf("manifest lacks %s:\n%s", want, run.manifest)
		}
	}
	if run.opened != run.closed {
		t.Errorf("opened=%d != closed=%d", run.opened, run.closed)
	}
}

const recipeTreeCyclicBranchFixture = `[recipe]
id = "tree-cycle"
name = "tree cycle recipe"
description = "fixture recipe tree with cyclic required_when"
version = "1.0.0"

[[deps.cli]]
binary = "cyc"
purpose = "cycle CLI"

[config.a]
required = false
type = "string"
required_when = { b = "1" }

[config.b]
required = false
type = "string"
required_when = { a = "1" }

[config.c]
required = false
type = "string"

[[provides.mcp]]
id = "cyc-mcp"
command = "cyc-mcp"
env = { CYC_TOKEN = "$CYC_TOKEN" }
`

func TestRecipeAddTreeCyclicBranchDependenciesFailBeforeGateAndWrites(t *testing.T) {
	p := &scriptedWizardPrompts{t: t}
	p.confirmQ = []scriptedConfirm{{answer: true, ok: true}}
	run := runRecipeTreeFixture(t, "tree-cycle", recipeTreeCyclicBranchFixture, true, p, wizardDepGateOutcome{Proceed: true})

	if run.code != 0 {
		t.Fatalf("exit = %d, stderr = %q", run.code, run.stderr)
	}
	if !strings.Contains(run.stdout, "  ! could not open the configuration wizard\n") {
		t.Errorf("stdout = %q, want wizardFailed line", run.stdout)
	}
	wantTranscriptOrder(t, run.transcript, "confirm: Configure now?")
	if len(run.gated) != 0 {
		t.Errorf("cyclic branch dependencies must not reach depGate: %v", run.gated)
	}
	if len(run.envScopes) != 0 {
		t.Errorf("cyclic branch dependencies must not reach envOffer: %v", run.envScopes)
	}
	for _, key := range []string{"a", "b", "c"} {
		if strings.Contains(run.manifest, "\n"+key+" = ") {
			t.Errorf("cyclic branch dependencies must not write %s:\n%s", key, run.manifest)
		}
	}
	if run.opened != run.closed {
		t.Errorf("opened=%d != closed=%d", run.opened, run.closed)
	}
}
