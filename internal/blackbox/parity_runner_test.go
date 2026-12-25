package blackbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

// The parity runner compares the FROZEN goldens under tests/parity/goldens
// against a live run of the Go binary: full emitted tree (paths, modes, content
// hashes, symlink targets), exit code and normalized stdout/stderr of every
// step. The goldens are read-only: there is deliberately no update path, so the
// comparison can never degrade into Go compared with Go.

const (
	parityGateAbsent  = "gate-absent"
	parityGatePresent = "gate-present"
)

func parityGoldensDir() string { return filepath.Join(repoRoot, "tests", "parity", "goldens") }

// ── Normalization registry ───────────────────────────────────────────────
// Each rule is a named, justified transformation applied identically to the
// golden side and the live side, anchored to one surface.

type parityCtx struct {
	projectRoot, home, scratch string
	argv                       []string
}

func (c parityCtx) verb(prefix ...string) bool {
	if len(c.argv) < len(prefix) {
		return false
	}
	for i, p := range prefix {
		if c.argv[i] != p {
			return false
		}
	}
	return true
}

type parityNorm struct {
	id            string
	surfaces      []string
	justification string
	fn            func(text string, ctx parityCtx) string
}

const (
	parityHelpHubPrefix  = "  hub [path] Interactive status + command menu (also bare "
	parityHelpTailAnchor = "\n  help Show this help"
)

var (
	parityVarFolders    = regexp.MustCompile(`/(?:private/)?var/folders/[^\s"']+`)
	parityRandomTemp    = regexp.MustCompile(`(ai-specs-(?:recipe-mcp|vendor)-)[A-Za-z0-9_]+`)
	parityCacheKey      = regexp.MustCompile(`(cache/projects/)[0-9a-f]+(-project)`)
	parityISOTimestamp  = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?`)
	parityCloneStatus   = regexp.MustCompile(`(?m)^(fatal: [^\n]*\n)  ✗ exit status \d+\n`)
	parityTrackerLedger = regexp.MustCompile(`(?m)^(  ERROR  tracker-ledger   ).*the tracker ledger is failing open.*$`)
	parityBareVersion   = regexp.MustCompile(`(?m)^\d+\.\d+\.\d+$`)
	parityGateStamp     = regexp.MustCompile(`(?m)^(  OK +worktree-gate +Go binary )(\d+\.\d+\.\d+)` +
		`( at <TEMP>/cache/bin/worktree-gate/)(\d+\.\d+\.\d+)(/[^/\n]+/worktree-gate; selftest passed )`)
)

var parityVersionStamps = []struct {
	re   *regexp.Regexp
	repl string
}{
	{regexp.MustCompile(`installed \d+\.\d+\.\d+`), "installed <CLI_VERSION>"},
	{regexp.MustCompile(`last sync \d+\.\d+\.\d+`), "last sync <CLI_VERSION>"},
	{regexp.MustCompile(`version: \d+\.\d+\.\d+`), "version: <CLI_VERSION>"},
	{regexp.MustCompile(`cli_version = "\d+\.\d+\.\d+"`), `cli_version = "<CLI_VERSION>"`},
	{regexp.MustCompile(`"cli_version": "\d+\.\d+\.\d+"`), `"cli_version": "<CLI_VERSION>"`},
	{regexp.MustCompile(`stamped_gate_version="\d+\.\d+\.\d+"`), `stamped_gate_version="<CLI_VERSION>"`},
}

// The Cursor deny wrapper line the Go renderer emits. The frozen tree hashes
// were computed over a canonicalized wrapper, so this exact line maps to a marker.
const (
	parityGoDenyLine = `  printf '{"permission":"deny","agent_message":"%s"}' "$(printf %s "$out" | LC_ALL=C awk 'BEGIN{esc["\\"]="\\\\";esc["\""]="\\\"";esc["\r"]="\\r";esc["\t"]="\\t";esc["\b"]="\\b";esc["\f"]="\\f";for(i=1;i<32;i++){c=sprintf("%c",i);if(!(c in esc))esc[c]=sprintf("\\u%04x",i)}} {line=$0;if(NR>1)printf "%s","\\n";for(i=1;i<=length(line);i++){c=substr(line,i,1);printf "%s",((c in esc)?esc[c]:c)}}')"` + "\n"
	parityDenyMarker = "<T7-CURSOR-DENY-LINE>"
)

// Help lines for verbs added after the goldens were frozen.
var parityNewHelpLines = []struct{ id, line, why string }{
	{"N14-gate-help-verb",
		"  worktree-gate [gate args...]  Run the worktree gate (arguments passed through unchanged)\n",
		"gate-into-cli: the gate is a CLI verb the frozen help never listed."},
	{"N18-changes-status-help-verb",
		"  changes status --root <repo-root>  Report the phase of this branch and what comes next (read-only)\n",
		"change-ledger-v2 T7: a verb the frozen goldens predate."},
	{"N19-changes-next-help-verb",
		"  changes next --root <repo-root>  Print the one next step\n",
		"change-ledger-v2 T8: a verb the frozen goldens predate."},
	{"N20-changes-target-help-verb",
		"  changes target --root <repo-root>  Record the branch this worktree integrates into (--set overrides)\n",
		"change-ledger-v2 T8b: a verb the frozen goldens predate."}, {"N21-delivery-help-verb",
		"  delivery record|show --root <repo-root> --branch <b>  Record or show a branch's delivery/PR record (ledger section)\n",
		"ROB-6 T2: the delivery/PR ledger verb the frozen goldens predate."},
	{"N26-deps-help-verb",
		"  deps [install [name...]] [--root <dir>] [--yes]  List the host tools recipes need; install them after a yes\n",
		"host-cli-deps: the host-needs verb the frozen goldens predate."},
	{"N30-setup-help-verb",
		"  setup [--agents <list>|none] [--list]  Install the global ai-specs skill in your coding agents\n",
		"setup-skill-global: the machine-layer verb the frozen goldens predate."},
}

// parityTreeDeviations are frozen tree entries a registered deviation replaces
// with the live entry for one fixture. Only the entry named here is waived; the
// live content is pinned by its own test (TestParityAllRecipesSetupEnablesTheShippedCatalog).
var parityTreeDeviations = []struct{ id, fixture, rel, why string }{
	{"N22-vcs-flow-replaces-vcs-recipes", "all-recipes-enabled", "ai-specs/ai-specs.toml",
		"ROB-6 S6: the manifest names [recipes.vcs-flow] where the frozen one named the three retired VCS recipes; frozen goldens predate it"},
	{"N25-tracker-flow-manifest-template", "fresh-init", "ai-specs/ai-specs.toml",
		"ROB-14 T1a: the init template names [recipes.tracker-flow] (provider = trello) in its commented recipe block and [[bindings]]; the HEAD build differs from the live one by exactly those lines"},
	{"N25-tracker-flow-env-example", "all-recipes-enabled", "ai-specs.env.example",
		"ROB-14 T1a: the generated env example says required by trello (tracker-flow, ...) where the frozen one says (trello-mcp-workflow, ...); HEAD and live builds differ only by that rename"},
	{"N25-tracker-flow-doctor-manifest", "doctor-degraded", "ai-specs/ai-specs.toml",
		"ROB-14 T1c: the fixture manifest enables [recipes.tracker-flow] where the frozen one enabled trello-mcp-workflow, so doctor's recipe-dep check runs against the shipped recipe; the only changed ids are the recipe id"},
	{"N28-launcher-lock", "cache-layout", "ai-specs/.ai-specs.lock", parityEnvTexts},
	{"N28-worktree-texts", "cache-layout", ".opencode/commands/worktree-new.md", parityEnvTexts},
	{"N29-cleanup-proof-texts", "cache-layout", ".opencode/commands/worktree-clean.md", parityCleanupProof},
	{"N28-launcher-lock", "hooks-five-runtimes", "ai-specs/.ai-specs.lock", parityEnvTexts},
	{"N29-cleanup-proof-texts", "hooks-five-runtimes", ".opencode/commands/worktree-clean.md", parityCleanupProof},
	{"N28-worktree-texts", "hooks-five-runtimes", ".opencode/commands/worktree-new.md", parityEnvTexts},
	{"N28-launcher-lock", "mcp-per-agent", "ai-specs/.ai-specs.lock", parityLauncher},
	{"N28-launcher", "mcp-per-agent", ".codex/config.toml", parityLauncher},
	{"N28-launcher", "mcp-per-agent", ".cursor/mcp.json", parityLauncher},
	{"N28-launcher", "mcp-per-agent", ".gemini/settings.json", parityLauncher},
	{"N28-launcher", "mcp-per-agent", ".mcp.json", parityLauncher},
	{"N28-launcher", "mcp-per-agent", ".omp/mcp.json", parityLauncher},
	{"N28-launcher", "mcp-per-agent", ".pi/mcp.json", parityLauncher},
	{"N28-launcher", "mcp-per-agent", "opencode.json", parityLauncher},
	{"N29-opencode-patch", "cache-layout", ".opencode/plugin/worktree-flow-worktree-gate.ts", parityPatchTools},
	{"N29-opencode-patch", "hooks-five-runtimes", ".opencode/plugin/worktree-flow-worktree-gate.ts", parityPatchTools},
	{"N33-worktree-new-lock", "orphan-cleanup", "ai-specs/.ai-specs.lock", parityPlanningTexts},
	{"N33-worktree-new-lock", "doctor-healthy", "ai-specs/.ai-specs.lock", parityPlanningTexts},
}

const (
	parityPlanningTexts = "retirar-plan-build-flow: /worktree-new no longer names the planning gate, so its recorded sha moves"
	parityEnvTexts      = "env-sin-direnv: the shipped text no longer mentions direnv or .envrc"
	parityCleanupProof  = "fix-worktree-flow-borrado: /worktree-clean explains the kept branches and the new skip reason"
	parityPatchTools    = "gate-opencode-file-path: file-write matchers also name apply_patch and patch in the OpenCode plugin, pinned by internal/sync/hooksrender_opencode_test.go"
	parityLauncher      = "env-sin-direnv: entries with variables are rendered as `ai-specs mcp run`, pinned by internal/sync/mcplaunch_test.go"
)

// The retired VCS recipes' lines in the frozen sync output of the all-recipes
// fixture: their recipe blocks, their names in the syncing list, and the two
// capability/tag warnings that only three VCS providers could produce.
var (
	parityRetiredVCSBlock = regexp.MustCompile(`(?m)^  ▸ recipe (?:bitbucket-pr-flow|git-pr-flow|gitlab-mr-flow)\n(?:    .*\n)*`)
	parityRetiredVCSList  = regexp.MustCompile(`(?m)^  syncing recipes → .*$`)
	parityRetiredVCSName  = regexp.MustCompile(`(?:bitbucket-pr-flow|git-pr-flow|gitlab-mr-flow), `)
	parityRetiredVCSWarn  = regexp.MustCompile(`(?m)^  ! (?:capability ambiguity: capability\.id='vcs-pr-flow' declared by bitbucket-pr-flow, git-pr-flow, gitlab-mr-flow\.|tag overlap: recipes bitbucket-pr-flow, git-pr-flow, gitlab-mr-flow share tag 'vcs').*\n`)
)

// The retired playwright-mcp recipe's lines in the frozen sync output (ROB-8 S6):
// its recipe block, its name in the syncing list and the tag-overlap warning it
// shared with jinna-mcp-recipe. The merged playwright-ui-flow carries none of them.
var (
	parityRetiredPWBlock = regexp.MustCompile(`(?m)^  ▸ recipe playwright-mcp\n(?:    .*\n)*`)
	parityRetiredPWWarn  = regexp.MustCompile(`(?m)^  ! tag overlap: recipes jinna-mcp-recipe, playwright-mcp share tag 'mcp'.*\n`)
	parityPWSyncList     = regexp.MustCompile(`(?m)^  syncing recipes → .*$`)
	parityPWName         = regexp.MustCompile(`playwright-mcp, `)
)

// The retired jinna-mcp-recipe lines in frozen parity goldens (B4 folds it into tracker-flow).
var (
	parityRetiredJinnaBlock  = regexp.MustCompile(`(?m)^  ▸ recipe jinna-mcp-recipe\n(?:    .*\n)*`)
	parityRetiredJinnaRow    = regexp.MustCompile(`(?m)^\[(?:available|installed|disabled)\s*\]\s+jinna-mcp-recipe\s+[^\n]*\n`)
	parityRetiredJinnaName   = regexp.MustCompile(`jinna-mcp-recipe, `)
	parityRetiredJinnaNotice = regexp.MustCompile(`(?m)^  ✓ (?:migrated \[recipes\.jinna-mcp-recipe\]|removed retired \[recipes\.jinna-mcp-recipe\])[^\n]*\n`)
	parityRetiredJinnaWarn   = regexp.MustCompile(`(?m)^  WARN\s+jinna-mcp-recipe\s+[^\n]*\n`)
	parityRetiredJinnaTree   = regexp.MustCompile(`(?m)^ai-specs/recipes/jinna-mcp-recipe[^\n]*\n`)
	parityRetiredJinnaEnv    = regexp.MustCompile(`(?m)^! OPENPROJECT_(?:BASE_URL|OAUTH_CLIENT_ID|OAUTH_CLIENT_SECRET) has no value in ai-specs\.env[^\n]*\n`)
	parityDoctorOKCount      = regexp.MustCompile(`Summary: (\d+) OK`)
	parityTrackerUserFiles   = regexp.MustCompile(`(  OK     user-files       )[67]( active user file\(s\) \(0 current, 0 modified)(?:, \d+ missing)?(\))`)
)

// The retired plan-build-flow recipe in the frozen output: its row in `recipe list`, its
// block and name in `sync`, and the help lines of the verbs that left with it. The
// no-op's help line replaces the gate's.
var (
	parityRetiredPBFRow   = regexp.MustCompile(`(?m)^\[(?:available|installed|disabled)\s*\]\s+plan-build-flow\s+[^\n]*\n`)
	parityRetiredPBFBlock = regexp.MustCompile(`(?m)^  ▸ recipe plan-build-flow\n(?:    .*\n)*`)
	parityRetiredPBFHelp  = regexp.MustCompile(`(?m)^  (?:migrate --to|specs promote|gates premerge|changes archive|plan-build-gate) .*\n`)
)

var parityEngramRow = regexp.MustCompile(`(?m)^\[available   \]  engram-memory +\d+\.\d+\.\d+ +Engram Memory\n`)

// The check-playwright-env warnings (ROB-8 S4) depend on the machine: node on PATH,
// the browser cache, and whether the fixture's playwright_config exists. Only those
// three warning lines are stripped; the hook's behaviour is pinned by internal/sync.
var parityPlaywrightEnvWarn = regexp.MustCompile(`(?m)^  ! recipe 'Playwright UI Flow': (?:node not found on PATH|no Playwright browsers in |playwright_config ')[^\n]*\n`)

// The env step without direnv. The new wording is rewritten to the frozen one,
// so every other byte of those surfaces stays compared.
var (
	parityEnvHeader = strings.NewReplacer(
		"(gitignored), or store them with\n# \"ai-specs credentials set <NAME>\". MCP servers read them directly.\n",
		"(gitignored). Root .envrc loads it via direnv.\n")
	parityEnvWording = strings.NewReplacer(
		"(ai-specs.env.example)", "(.envrc + ai-specs.env.example)",
		"ai-specs.env).\nArguments", "ai-specs.env + root .envrc).\nArguments")
	parityEnvMissing = regexp.MustCompile(`(?m)^! (\w+) has no value — set it in ai-specs\.env or run: ai-specs credentials set \w+$`)
	parityEnvrcInfo  = regexp.MustCompile(`(?m)^  INFO   envrc  .*\n`)
	parityInfoCount  = regexp.MustCompile(`(Summary: \d+ OK, )(\d+)( INFO)`)
)

// The four harness skills are no longer bundled, and the AGENTS.md bullet names
// the ai-specs skill and guide instead.
const (
	parityPointer       = "For ai-specs operations (init, sync, recipes, skills, doctor), use the `ai-specs` skill, or run `ai-specs guide`."
	parityFrozenPointer = "For ai-specs harness operations (init, sync, recipes, skills/deps, doctor), load the `harness-lifecycle`, `harness-recipes`, or `harness-skills-deps` skills."
)

var (
	parityRetiredSkillRow   = regexp.MustCompile(`(?m)^  (OK|ERROR) +bundled-skill +cache \.bundled/skills/harness-(?:lifecycle|migrate|recipes|skills-deps) .*\n`)
	parityRetiredSkillEntry = regexp.MustCompile(`(?:^|/)ai-specs/skills/harness-(?:lifecycle|migrate|recipes|skills-deps)(?:/|$)`)
)

// parityFrozenBaseline rewrites each AGENTS.md hash in the lock (root and
// subrepos) to the one the frozen wording of that file has.
func parityFrozenBaseline(lockPath, text string) string {
	root := filepath.Dir(filepath.Dir(lockPath))
	subs, _ := filepath.Glob(filepath.Join(root, "*", "AGENTS.md"))
	for _, path := range append(subs, filepath.Join(root, "AGENTS.md")) {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		live, frozen := sha256.Sum256(raw), sha256.Sum256([]byte(strings.ReplaceAll(string(raw), parityPointer, parityFrozenPointer)))
		text = strings.ReplaceAll(text, hex.EncodeToString(live[:]), hex.EncodeToString(frozen[:]))
	}
	return text
}

var parityNorms = parityBuildNorms()

func parityBuildNorms() []parityNorm {
	all := []string{"stdout", "stderr", "tree"}
	norms := []parityNorm{
		{"N1-temp-paths", all,
			"each leg runs in its own throwaway roots; absolute temp paths are harness artifacts",
			func(text string, c parityCtx) string {
				for _, p := range []string{c.projectRoot, c.home, c.scratch} {
					if p != "" {
						text = strings.ReplaceAll(text, p, "<TEMP>")
					}
				}
				return parityVarFolders.ReplaceAllString(text, "<TEMP>")
			}},
		{"N2-help-heredoc-cmdsubst", []string{"stdout"},
			"the frozen help carries a collapsed command-substitution region of the retired heredoc; the Go help prints the literal name, so both collapse the same region",
			func(text string, _ parityCtx) string {
				start := strings.Index(text, parityHelpHubPrefix)
				if start < 0 {
					return text
				}
				end := strings.Index(text[start:], parityHelpTailAnchor)
				if end < 0 {
					return text
				}
				return text[:start] + parityHelpHubPrefix + "<HELP_CMD_SUBST>" + text[start+end:]
			}},
		{"N3-harness-tempfile-names", all,
			"random suffix of the CLI's own tempfile prefixes is a per-run artifact",
			func(text string, _ parityCtx) string { return parityRandomTemp.ReplaceAllString(text, "${1}<RANDOM>") }},
		{"N4-cache-project-key", all,
			"the per-project cache key hashes the project's absolute path, which differs per leg",
			func(text string, _ parityCtx) string {
				return parityCacheKey.ReplaceAllString(text, "${1}<PROJECT_KEY>${2}")
			}},
		{"N5-iso-timestamps", all,
			"wall-clock instants record when a leg ran, not what it did",
			func(text string, _ parityCtx) string { return parityISOTimestamp.ReplaceAllString(text, "<ISO_TS>") }},
		{"N6-help-stderr-cmdsubst", []string{"stderr"},
			"the frozen help stderr is the constant of the retired heredoc channel; scoped to the help verb",
			func(text string, c parityCtx) string {
				if c.verb("help") {
					return "<HELP_CMD_SUBST_STDERR>\n"
				}
				return text
			}},
		{"N9-vendor-clone-failure-status", []string{"stderr"},
			"sync only: the native `  ✗ exit status N` line after git's `fatal:` line; the frozen stderr was stored without it",
			func(text string, c parityCtx) string {
				if !c.verb("sync") {
					return text
				}
				return parityCloneStatus.ReplaceAllString(text, "${1}")
			}},
		{"N10-t7-cursor-deny-line", []string{"tree"},
			"the generated Cursor wrapper must not invoke python3; the frozen tree hashes cover the canonicalized wrapper",
			func(text string, _ parityCtx) string {
				return strings.ReplaceAll(text, parityGoDenyLine, parityDenyMarker+"\n")
			}},
		{"N11-vendor-add-clone-failure-status", []string{"stderr"},
			"add-dep and skills add only: same status-line wrapper as N9",
			func(text string, c parityCtx) string {
				if !c.verb("add-dep") && !c.verb("skills", "add") {
					return text
				}
				return parityCloneStatus.ReplaceAllString(text, "${1}")
			}},
		{"N13-version-stamps", all,
			"CLI version stamps move with every release; the goldens were captured at an older version",
			func(text string, c parityCtx) string {
				for _, v := range parityVersionStamps {
					text = v.re.ReplaceAllString(text, v.repl)
				}
				if c.verb("doctor") {
					text = parityGateStamp.ReplaceAllStringFunc(text, func(m string) string {
						g := parityGateStamp.FindStringSubmatch(m)
						if g[2] != g[4] {
							return m
						}
						return g[1] + "<CLI_VERSION>" + g[3] + "<CLI_VERSION>" + g[5]
					})
				}
				return text
			}},
		{"N13b-bare-version-line", []string{"stdout"},
			"the bare `version` verb prints one semver line that moves with every release",
			func(text string, _ parityCtx) string {
				return parityBareVersion.ReplaceAllString(text, "<CLI_VERSION>")
			}},
	}
	for _, h := range parityNewHelpLines {
		h := h
		norms = append(norms, parityNorm{h.id, []string{"stdout"}, h.why,
			func(text string, c parityCtx) string {
				if !c.verb("help") {
					return text
				}
				return strings.ReplaceAll(text, h.line, "")
			}})
	}
	norms = append(norms, parityNorm{"N22-vcs-flow-replaces-vcs-recipes", []string{"stdout", "stderr"},
		"ROB-6 S6: the three VCS recipes are replaced by vcs-flow; the frozen sync output lists them, the live output does not",
		func(text string, c parityCtx) string {
			if !c.verb("sync") {
				return text
			}
			text = parityRetiredVCSBlock.ReplaceAllString(text, "")
			text = parityRetiredVCSWarn.ReplaceAllString(text, "")
			return parityRetiredVCSList.ReplaceAllStringFunc(text, func(line string) string {
				return parityRetiredVCSName.ReplaceAllString(line, "")
			})
		}})
	norms = append(norms, parityNorm{"N23-playwright-ui-flow-replaces-playwright-mcp", []string{"stdout", "stderr"},
		"ROB-8 S6: playwright-mcp is merged into playwright-ui-flow; the frozen sync output lists the retired recipe, the live output does not",
		func(text string, c parityCtx) string {
			if !c.verb("sync") {
				return text
			}
			text = parityRetiredPWBlock.ReplaceAllString(text, "")
			text = parityRetiredPWWarn.ReplaceAllString(text, "")
			return parityPWSyncList.ReplaceAllStringFunc(text, func(line string) string {
				return parityPWName.ReplaceAllString(line, "")
			})
		}})
	norms = append(norms, parityNorm{"N24-playwright-env-warnings", []string{"stderr"},
		"ROB-8 S4: check-playwright-env warns about this machine's Node, browser cache and playwright_config; the frozen output does not depend on them",
		func(text string, _ parityCtx) string {
			return parityPlaywrightEnvWarn.ReplaceAllString(text, "")
		}})
	norms = append(norms, parityNorm{"N25-tracker-flow-folds-jinna-mcp-recipe", []string{"stdout", "stderr", "tree"},
		"B4: jinna-mcp-recipe is folded into tracker-flow (provider = jinna); strip retired recipe rows/blocks from legacy goldens",
		func(text string, _ parityCtx) string {
			text = parityRetiredJinnaBlock.ReplaceAllString(text, "")
			text = parityRetiredJinnaRow.ReplaceAllString(text, "")
			text = parityRetiredJinnaNotice.ReplaceAllString(text, "")
			text = parityRetiredJinnaWarn.ReplaceAllString(text, "")
			text = parityRetiredJinnaTree.ReplaceAllString(text, "")
			text = parityRetiredJinnaEnv.ReplaceAllString(text, "")
			text = parityTrackerUserFiles.ReplaceAllString(text, "${1}<USER_FILES_COUNT>${2}${3}")
			return parityPWSyncList.ReplaceAllStringFunc(text, func(line string) string {
				return parityRetiredJinnaName.ReplaceAllString(line, "")
			})
		}})
	norms = append(norms, parityNorm{"N27-recipe-git-dep", []string{"stdout"},
		"host-cli-deps: tracker-flow and vcs-flow declare git, so doctor reports one more OK line for each than the frozen goldens",
		func(text string, c parityCtx) string {
			if !c.verb("doctor") {
				return text
			}
			for _, recipe := range []string{"tracker-flow", "vcs-flow"} {
				line := "  OK     recipe-dep       git available for " + recipe + "\n"
				if !strings.Contains(text, line) {
					continue
				}
				text = strings.Replace(text, line, "", 1)
				text = parityDoctorOKCount.ReplaceAllStringFunc(text, func(found string) string {
					n, _ := strconv.Atoi(parityDoctorOKCount.FindStringSubmatch(found)[1])
					return fmt.Sprintf("Summary: %d OK", n-1)
				})
			}
			return text
		}})
	norms = append(norms, parityNorm{"N28-env-without-direnv", []string{"stdout", "stderr", "tree"},
		"env-sin-direnv: no .envrc is written; the step label, the usage, the example header, the missing-value warning and doctor's .envrc row changed",
		func(text string, c parityCtx) string {
			text = parityEnvHeader.Replace(text)
			text = parityEnvWording.Replace(text)
			text = parityEnvMissing.ReplaceAllString(text, "! ${1} has no value in ai-specs.env — run ai-specs configure-recipes")
			if c.verb("doctor") && parityEnvrcInfo.MatchString(text) {
				text = parityEnvrcInfo.ReplaceAllString(text, "")
				text = parityInfoCount.ReplaceAllStringFunc(text, func(m string) string {
					g := parityInfoCount.FindStringSubmatch(m)
					n, _ := strconv.Atoi(g[2])
					return g[1] + strconv.Itoa(n-1) + g[3]
				})
			}
			return text
		}})
	norms = append(norms, parityNorm{"N33-plan-build-flow-retired", []string{"stdout"},
		"retirar-plan-build-flow: the recipe and its verbs are gone; the frozen output lists them",
		func(text string, c parityCtx) string {
			switch {
			case c.verb("recipe"):
				return parityRetiredPBFRow.ReplaceAllString(text, "")
			case c.verb("help"):
				text = strings.ReplaceAll(text, "record the HEAD receipt the gates read", "record a receipt for HEAD")
				return parityRetiredPBFHelp.ReplaceAllString(text, "")
			case c.verb("sync"):
				text = parityRetiredPBFBlock.ReplaceAllString(text, "")
				return strings.ReplaceAll(text, "syncing recipes → plan-build-flow, ", "syncing recipes → ")
			}
			return text
		}})
	norms = append(norms, parityNorm{"N31-retired-harness-skills", []string{"stdout", "tree"},
		"retirar-harness: four bundled skills and their doctor rows are gone, and the AGENTS.md bullet was reworded",
		func(text string, c parityCtx) string {
			text = strings.ReplaceAll(text, parityPointer, parityFrozenPointer)
			text = strings.ReplaceAll(text, "flattened 4 bundled skill(s)", "flattened 8 bundled skill(s)")
			if c.verb("sync") {
				text = strings.ReplaceAll(text, "✓ flattened 6 skill(s)", "✓ flattened 10 skill(s)")
			}
			if c.verb("hub") {
				text = strings.ReplaceAll(strings.ReplaceAll(text, "10 error(s)", "14 error(s)"), "10 ERROR", "14 ERROR")
			}
			if !c.verb("doctor") {
				return text
			}
			removed := map[string]int{}
			for _, row := range parityRetiredSkillRow.FindAllStringSubmatch(text, -1) {
				removed[row[1]]++
			}
			text = parityRetiredSkillRow.ReplaceAllString(text, "")
			for severity, n := range removed {
				count := regexp.MustCompile(`(Summary: .*?)(\d+) ` + severity)
				text = count.ReplaceAllStringFunc(text, func(found string) string {
					g := count.FindStringSubmatch(found)
					total, _ := strconv.Atoi(g[2])
					return fmt.Sprintf("%s%d %s", g[1], total-n, severity)
				})
			}
			return text
		}})
	norms = append(norms, parityNorm{"N32-engram-memory-recipe", []string{"stdout"},
		"engram-memory: a catalog recipe the frozen `recipe list` predates",
		func(text string, c parityCtx) string {
			if !c.verb("recipe", "list") {
				return text
			}
			return parityEngramRow.ReplaceAllString(text, "")
		}})
	return append(norms, parityNorm{"N15-tracker-ledger-probe", []string{"stdout"},
		"doctor's probe checks the installed CLI, so its wording differs; severity and line identity stay compared",
		func(text string, c parityCtx) string {
			if !c.verb("doctor") {
				return text
			}
			return parityTrackerLedger.ReplaceAllString(text, "${1}<TRACKER_LEDGER_FAIL_OPEN>")
		}})
}

func parityApply(surface, text string, ctx parityCtx) string {
	for _, n := range parityNorms {
		for _, s := range n.surfaces {
			if s == surface {
				text = n.fn(text, ctx)
				break
			}
		}
	}
	return text
}

// ── Tree snapshot ────────────────────────────────────────────────────────

type parityEntry struct{ kind, mode, payload string }

func parityMode(m fs.FileMode) string {
	bits := uint32(m.Perm())
	if m&fs.ModeSetuid != 0 {
		bits |= 0o4000
	}
	if m&fs.ModeSetgid != 0 {
		bits |= 0o2000
	}
	if m&fs.ModeSticky != 0 {
		bits |= 0o1000
	}
	return fmt.Sprintf("0o%o", bits)
}

// paritySnapshot maps rel path -> (kind, mode, payload). payload is "" for
// dirs, the sha256 of the surface-normalized content for UTF-8 files (raw bytes
// otherwise) and the normalized target for symlinks. .git/index and
// .git/logs/ are excluded: they are git's own stat cache and wall-clock reflog.
func paritySnapshot(t *testing.T, root string, ctx parityCtx) map[string]parityEntry {
	t.Helper()
	out := map[string]parityEntry{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root {
			return nil // an unreadable directory keeps its own entry and has no children
		}
		rel, _ := filepath.Rel(root, path)
		if rel == ".git/index" || strings.HasPrefix(rel, ".git/logs/") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			t.Fatalf("lstat %s: %v", path, err)
		}
		mode := parityMode(info.Mode())
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				t.Fatalf("readlink %s: %v", path, err)
			}
			out[rel] = parityEntry{"symlink", mode, parityApply("tree", target, ctx)}
		case info.IsDir():
			out[rel] = parityEntry{"dir", mode, ""}
		case info.Mode().IsRegular():
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("reading %s: %v", path, err)
			}
			if utf8.Valid(raw) {
				text := string(raw)
				if d.Name() == ".ai-specs.lock" {
					text = parityFrozenBaseline(path, text)
				}
				raw = []byte(parityApply("tree", text, ctx))
			}
			sum := sha256.Sum256(raw)
			out[rel] = parityEntry{"file", mode, hex.EncodeToString(sum[:])}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
	return out
}

// ── Legs ─────────────────────────────────────────────────────────────────

type parityStepResult struct {
	argv   []string
	rc     int
	stdout string
	stderr string
	tree   map[string]parityEntry
}

type parityLeg struct{ steps []parityStepResult }

func parityStageEntry(t *testing.T, src, dest string) {
	t.Helper()
	info, err := os.Lstat(src)
	if err != nil {
		t.Fatalf("staging %s: %v", src, err)
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			t.Fatalf("readlink %s: %v", src, err)
		}
		if err := os.Symlink(target, dest); err != nil {
			t.Fatalf("symlink %s: %v", dest, err)
		}
	case info.IsDir():
		mustMkdir(t, dest)
		parityChmod(t, dest, 0o755)
		entries, err := os.ReadDir(src)
		if err != nil {
			t.Fatalf("reading %s: %v", src, err)
		}
		for _, e := range entries {
			parityStageEntry(t, filepath.Join(src, e.Name()), filepath.Join(dest, e.Name()))
		}
	default:
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatalf("reading %s: %v", src, err)
		}
		mode := os.FileMode(0o644)
		if info.Mode()&0o100 != 0 {
			mode = 0o755
		}
		if err := os.WriteFile(dest, data, mode); err != nil {
			t.Fatalf("writing %s: %v", dest, err)
		}
		parityChmod(t, dest, mode)
	}
}

// parityStageHome stages the install entries as real copies with canonical
// modes (0755 dirs, 0644 files, 0755 executables), so output mode differences
// measure CLI behavior and not checkout permissions. lib is never staged.
func parityStageHome(t *testing.T, source, base string) string {
	t.Helper()
	home := filepath.Join(base, "cli-home")
	mustMkdir(t, home)
	for _, entry := range installEntries {
		if entry == "lib" {
			continue
		}
		src := filepath.Join(source, entry)
		if _, err := os.Lstat(src); err != nil {
			continue
		}
		parityStageEntry(t, src, filepath.Join(home, entry))
	}
	mustMkdir(t, filepath.Join(home, "cache"))
	return home
}

// parityScratch is a resolved temp dir whose read-only fixture dirs are made
// removable before the temp cleanup runs.
func parityScratch(t *testing.T) string {
	t.Helper()
	dir := TempDir(t)
	t.Cleanup(func() { parityMakeWritable(dir) })
	return dir
}

func parityMakeWritable(path string) {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return
	}
	_ = os.Chmod(path, 0o755)
	entries, _ := os.ReadDir(path)
	for _, e := range entries {
		parityMakeWritable(filepath.Join(path, e.Name()))
	}
}

// parityHostPath is the host PATH without gh, which the goldens have missing and
// hosted CI runners ship: a directory that has it is replaced by links to the rest of
// its files. It lives beside the binary under test, which TestMain removes.
var parityHostPath = sync.OnceValues(func() (string, error) {
	dirs := filepath.SplitList(os.Getenv("PATH"))
	for i, dir := range dirs {
		if _, err := os.Stat(filepath.Join(dir, "gh")); err != nil {
			continue
		}
		farm := filepath.Join(filepath.Dir(binary), "path-without-gh", strconv.Itoa(i))
		if err := os.MkdirAll(farm, 0o755); err != nil {
			return "", err
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return "", err
		}
		for _, e := range entries {
			if e.Name() == "gh" {
				continue
			}
			if err := os.Symlink(filepath.Join(dir, e.Name()), filepath.Join(farm, e.Name())); err != nil {
				return "", err
			}
		}
		dirs[i] = farm
	}
	return strings.Join(dirs, string(os.PathListSeparator)), nil
})

// parityShimPath puts exit-0 stubs for the tools doctor probes (direnv, npx) ahead
// of the host PATH, so those rows read the same on any machine.
func parityShimPath(t *testing.T, scratch string) string {
	t.Helper()
	dir := filepath.Join(scratch, "shims")
	mustMkdir(t, dir)
	for _, tool := range []string{"direnv", "npx"} {
		WriteFile(t, filepath.Join(dir, tool), "#!/bin/sh\nexit 0\n")
		parityChmod(t, filepath.Join(dir, tool), 0o755)
	}
	host, err := parityHostPath()
	if err != nil {
		t.Fatalf("hiding gh from PATH: %v", err)
	}
	return dir + string(os.PathListSeparator) + host
}

func parityRunLeg(t *testing.T, cli string, fx parityFixture, scratch, gateBin string) parityLeg {
	t.Helper()
	home := parityStageHome(t, repoRoot, filepath.Join(scratch, "home"))
	project := filepath.Join(scratch, "project")
	mustMkdir(t, project)
	fx.setup(t, project)
	env := []string{
		"PATH=" + parityShimPath(t, scratch),
		"AI_SPECS_NO_NETWORK=1", "AI_SPECS_GATE_OFFLINE=1", "LC_ALL=C", "LANG=C",
		"HOME=" + filepath.Join(scratch, "user-home"), "TMPDIR=" + scratch, "AI_SPECS_HOME=" + home,
	}
	if gateBin != "" {
		env = append(env, "WORKTREE_GATE_BIN="+gateBin)
		mustMkdir(t, filepath.Join(home, "dist"))
		if err := os.Symlink(gateBin, filepath.Join(home, "dist", "ai-specs")); err != nil {
			t.Fatalf("linking the gate binary: %v", err)
		}
	}
	mustMkdir(t, filepath.Join(scratch, "user-home"))
	ctx := parityCtx{projectRoot: project, home: home, scratch: scratch}
	var leg parityLeg
	for _, step := range fx.steps {
		ctx.argv = step.argv
		argv := append([]string{}, step.argv...)
		if !step.noRoot {
			argv = append(argv, project)
		}
		runCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		cmd := exec.CommandContext(runCtx, cli, argv...)
		cmd.Dir = project
		cmd.Env = env
		cmd.Stdin = strings.NewReader(step.stdin)
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		_ = cmd.Run() // a non-zero exit is a result
		cancel()
		rc := -1
		if cmd.ProcessState != nil {
			rc = cmd.ProcessState.ExitCode()
		}
		leg.steps = append(leg.steps, parityStepResult{
			argv: step.argv, rc: rc,
			stdout: parityApply("stdout", stdout.String(), ctx),
			stderr: parityApply("stderr", stderr.String(), ctx),
			tree:   paritySnapshot(t, project, ctx),
		})
	}
	return leg
}

// ── Goldens ──────────────────────────────────────────────────────────────

func parityGoldenPath(dir, fixture, mode string) string {
	return filepath.Join(dir, mode, fixture+".json")
}

type parityGoldenFile struct {
	Fixture        string `json:"fixture"`
	GateMode       string `json:"gate_mode"`
	LegacyLauncher string `json:"legacy_launcher"`
	Steps          []struct {
		Argv   []string `json:"argv"`
		Rc     int      `json:"rc"`
		Stdout string   `json:"stdout"`
		Stderr string   `json:"stderr"`
		Tree   [][]any  `json:"tree"`
	} `json:"steps"`
}

func parityReadGoldenFile(dir, fixture, mode string) (parityGoldenFile, error) {
	var g parityGoldenFile
	path := parityGoldenPath(dir, fixture, mode)
	data, err := os.ReadFile(path)
	if err != nil {
		return g, fmt.Errorf("parity: no golden for fixture %q in gate mode %q (%s); the corpus is frozen, restore it from git", fixture, mode, path)
	}
	if err := json.Unmarshal(data, &g); err != nil {
		return g, fmt.Errorf("parity: golden %s is not valid: %v", path, err)
	}
	return g, nil
}

func parityTreeFromJSON(items [][]any) map[string]parityEntry {
	tree := map[string]parityEntry{}
	for _, item := range items {
		v := item[1].([]any)
		tree[item[0].(string)] = parityEntry{v[0].(string), v[1].(string), v[2].(string)}
	}
	return tree
}

func parityTreeToJSON(tree map[string]parityEntry) [][]any {
	rels := make([]string, 0, len(tree))
	for rel := range tree {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	out := make([][]any, 0, len(rels))
	for _, rel := range rels {
		e := tree[rel]
		out = append(out, []any{rel, []any{e.kind, e.mode, e.payload}})
	}
	return out
}

// parityLoadGolden loads the frozen leg. The frozen text already carries the
// normalizations of its time; the current rules are re-applied on both sides so
// version-like values can be canonicalized without rewriting golden bytes.
func parityLoadGolden(dir, fixture, mode string) (parityLeg, error) {
	g, err := parityReadGoldenFile(dir, fixture, mode)
	if err != nil {
		return parityLeg{}, err
	}
	var leg parityLeg
	for _, s := range g.Steps {
		ctx := parityCtx{argv: s.Argv}
		leg.steps = append(leg.steps, parityStepResult{
			argv: s.Argv, rc: s.Rc,
			stdout: parityApply("stdout", s.Stdout, ctx),
			stderr: parityApply("stderr", s.Stderr, ctx),
			tree:   parityTreeFromJSON(s.Tree),
		})
	}
	return leg, nil
}

// ── Comparison ───────────────────────────────────────────────────────────

// parityNormEntry drops the permission bits of a symlink on both sides: they
// are a platform artefact (Linux reports 0777, Darwin 0755). Kind and target
// stay compared; regular files and dirs keep their mode.
func parityNormEntry(e parityEntry) parityEntry {
	if e.kind == "symlink" {
		e.mode = ""
	}
	return e
}

func parityTreeDelta(golden, live map[string]parityEntry) []string {
	rels := map[string]bool{}
	for rel := range golden {
		rels[rel] = true
	}
	for rel := range live {
		rels[rel] = true
	}
	sorted := make([]string, 0, len(rels))
	for rel := range rels {
		sorted = append(sorted, rel)
	}
	sort.Strings(sorted)
	var lines []string
	for _, rel := range sorted {
		// .git is fixture scaffolding (layout depends on the git binary); the CLI never writes it.
		if rel == ".git" || strings.HasPrefix(rel, ".git/") {
			continue
		}
		a, inA := golden[rel]
		b, inB := live[rel]
		a, b = parityNormEntry(a), parityNormEntry(b)
		switch {
		case !inA:
			lines = append(lines, fmt.Sprintf("    live extra path: %s -> %v", rel, b))
		case !inB:
			lines = append(lines, fmt.Sprintf("    live missing path: %s (golden=%v)", rel, a))
		case a != b:
			lines = append(lines, fmt.Sprintf("    live changed: %s\n      golden=%v\n      live=%v", rel, a, b))
		}
	}
	return lines
}

// parityDiff is the readable per-fixture delta report; empty means zero deltas.
func parityDiff(golden, live parityLeg) []string {
	if len(golden.steps) != len(live.steps) {
		return []string{fmt.Sprintf("  step count differs: golden=%d live=%d", len(golden.steps), len(live.steps))}
	}
	var deltas []string
	for i, a := range golden.steps {
		b := live.steps[i]
		head := fmt.Sprintf("  step %d: `%s`", i, strings.Join(b.argv, " "))
		if a.rc != b.rc {
			deltas = append(deltas, fmt.Sprintf("%s exit code: golden=%d live=%d", head, a.rc, b.rc))
		}
		if a.stdout != b.stdout {
			deltas = append(deltas, fmt.Sprintf("%s stdout differs:\n    golden=%q\n    live  =%q", head, a.stdout, b.stdout))
		}
		if a.stderr != b.stderr {
			deltas = append(deltas, fmt.Sprintf("%s stderr differs:\n    golden=%q\n    live  =%q", head, a.stderr, b.stderr))
		}
		deltas = append(deltas, parityTreeDelta(a.tree, b.tree)...)
	}
	return deltas
}

// parityCompare runs the live leg for one fixture and diffs it against the
// frozen golden. mutate is a control-only hook that alters the live results.
func parityCompare(t *testing.T, goldens, cli string, fx parityFixture, mode, gateBin string, mutate func(*parityLeg)) ([]string, string) {
	t.Helper()
	note := "legacy-vs-go | " + mode
	golden, err := parityLoadGolden(goldens, fx.name, mode)
	if err != nil {
		return []string{"harness error: " + err.Error()}, note
	}
	live := parityRunLeg(t, cli, fx, parityScratch(t), gateBin)
	if mutate != nil {
		mutate(&live)
	}
	for _, d := range parityTreeDeviations {
		if d.fixture != fx.name {
			continue
		}
		for i := range golden.steps {
			if i >= len(live.steps) {
				break
			}
			if _, ok := golden.steps[i].tree[d.rel]; ok {
				if l, ok := live.steps[i].tree[d.rel]; ok {
					golden.steps[i].tree[d.rel] = l
				}
			}
		}
	}
	// N31: the frozen subrepo mirrors hold the retired skills.
	for i := range golden.steps {
		for rel := range golden.steps[i].tree {
			if parityRetiredSkillEntry.MatchString(rel) {
				delete(golden.steps[i].tree, rel)
			}
		}
	}
	// N28: sync no longer creates .envrc.
	for i := range golden.steps {
		if i < len(live.steps) {
			if _, ok := live.steps[i].tree[".envrc"]; !ok {
				delete(golden.steps[i].tree, ".envrc")
			}
		}
	}
	return parityDiff(golden, live), note
}

// parityRunCorpus runs fixtures sequentially and returns the failure count and a report.
func parityRunCorpus(t *testing.T, goldens, cli string, fixtures []parityFixture, mode, gateBin string) (int, string) {
	t.Helper()
	lines := []string{"differential parity harness", "gate mode: " + mode, ""}
	failures := 0
	for _, fx := range fixtures {
		deltas, note := parityCompare(t, goldens, cli, fx, mode, gateBin, nil)
		if len(deltas) > 0 {
			failures++
			lines = append(lines, fmt.Sprintf("✗ %s [%s] — %d delta(s):", fx.name, note, len(deltas)))
			lines = append(lines, deltas...)
		} else {
			lines = append(lines, fmt.Sprintf("✓ %s [%s] — zero deltas", fx.name, note))
		}
		lines = append(lines, "")
	}
	lines = append(lines, fmt.Sprintf("fixtures: %d, failing: %d", len(fixtures), failures))
	return failures, strings.Join(lines, "\n")
}

// ── Gate-present build ───────────────────────────────────────────────────

// parityBuildGate builds pkg into dest (CGO_ENABLED=0) and probes
// `worktree-gate --selftest`: the gate is served by the CLI itself, so the
// pinned WORKTREE_GATE_BIN is a CLI build. A failure is returned loudly.
func parityBuildGate(pkg, dest string) error {
	build := exec.Command("go", "build", "-o", dest, pkg)
	build.Dir = repoRoot
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("parity: worktree-gate build failed\n%s", out)
	}
	probe := exec.Command(dest, "worktree-gate", "--selftest")
	probe.Stderr = io.Discard
	if out, err := probe.Output(); err != nil {
		return fmt.Errorf("parity: worktree-gate CLI probe failed: %v\n%s", err, out)
	}
	return nil
}

func parityGateBinary(t *testing.T) string {
	t.Helper()
	dest := filepath.Join(TempDir(t), "worktree-gate")
	if err := parityBuildGate("./cmd/ai-specs", dest); err != nil {
		t.Fatal(err)
	}
	return dest
}

// TestParityAllRecipesSetupEnablesTheShippedCatalog pins the content the N22 tree
// deviation waives: the all-recipes manifest names the shipped catalog (vcs-flow,
// no retired VCS id) and sync leaves that manifest byte-identical.
func TestParityAllRecipesSetupEnablesTheShippedCatalog(t *testing.T) {
	project := filepath.Join(TempDir(t), "project")
	mustMkdir(t, project)
	paritySetupAllRecipes(t, project)
	manifestPath := filepath.Join(project, "ai-specs", "ai-specs.toml")
	before := ReadFile(t, manifestPath)

	for _, retired := range []string{"git-pr-flow", "gitlab-mr-flow", "bitbucket-pr-flow"} {
		if strings.Contains(before, retired) {
			t.Errorf("all-recipes manifest still names retired %s:\n%s", retired, before)
		}
	}
	if !strings.Contains(before, "[recipes.vcs-flow]\nenabled = true\n") {
		t.Errorf("all-recipes manifest does not enable vcs-flow:\n%s", before)
	}
	for _, id := range parityAllRecipes {
		if _, err := os.Stat(filepath.Join(repoRoot, "catalog", "recipes", id, "recipe.toml")); err != nil {
			t.Errorf("all-recipes lists %s, which is not in the shipped catalog: %v", id, err)
		}
	}

	r := RunWith(t, project, Options{Home: IsolatedHome(t, true)}, "sync", project)
	if strings.Contains(r.Stdout, "migrated [recipes.") {
		t.Errorf("sync migrated a manifest that names no retired id:\n%s", r.Stdout)
	}
	if got := ReadFile(t, manifestPath); got != before {
		t.Errorf("sync changed the all-recipes manifest:\n%s", got)
	}
}
