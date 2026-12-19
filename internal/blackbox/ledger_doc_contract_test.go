package blackbox

import (
	"bytes"
	"io/fs"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestLedgerDocContractCommandsAndFlagsExist verifies that every `ai-specs ...`
// command and long flag documented under the four flow recipes' skills/ and
// commands/ trees (including adapters/) exists in the real compiled binary.
func TestLedgerDocContractCommandsAndFlagsExist(t *testing.T) {
	recipes := []string{"tracker-flow", "vcs-flow", "worktree-flow", "plan-build-flow"}
	cmdRe := regexp.MustCompile("`ai-specs ([a-z][a-z0-9-]*(?: [a-z][a-z0-9-]*)?)(?: [^`]*)?`")
	fencedCmdRe := regexp.MustCompile(`(?m)^[ \t]*(?:[A-Z_]+=\S+[ \t]+)*ai-specs ([a-z][a-z0-9-]*(?: [a-z][a-z0-9-]*)?)(.*)$`)
	flagRe := regexp.MustCompile(`--[a-z][a-z0-9-]*`)

	helpCache := map[string]string{}
	getHelp := func(cmdPath []string) (string, bool) {
		key := strings.Join(cmdPath, " ")
		if cached, ok := helpCache[key]; ok {
			return cached, cached != ""
		}
		args := append(append([]string{}, cmdPath...), "--help")
		cmd := exec.Command(binary, args...)
		var out, errBuf bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errBuf
		err := cmd.Run()
		text := out.String() + "\n" + errBuf.String()
		// Go flag.FlagSet commands print usage with exit code 2 on --help.
		if (err != nil && !strings.Contains(text, "Usage of ")) || strings.Contains(text, "ERROR: unknown command") || strings.Contains(text, "ERROR: unknown flag") {
			helpCache[key] = ""
			return "", false
		}
		helpCache[key] = text
		return text, true
	}

	rootHelp, ok := getHelp(nil)
	if !ok {
		t.Fatalf("ai-specs --help failed")
	}

	// Known top-level subcommands with sub-verbs.
	hasSubverb := map[string]map[string]bool{
		"changes":  {"status": true, "next": true, "tracker": true, "target": true, "workstream": true, "finish": true, "prepush": true, "start": true},
		"delivery": {"record": true, "show": true, "sync": true},
		"gates":    {"premerge": true, "prearchive": true},
		"recipe":   {"add": true, "init": true, "list": true, "remove": true, "status": true},
		"tracker":  {"evidence": true, "reconcile": true},
	}

	type occurrence struct {
		file  string
		line  string
		cmd   []string
		flags []string
	}
	var checks []occurrence

	for _, recipe := range recipes {
		for _, sub := range []string{"skills", "commands"} {
			dir := filepath.Join(repoRoot, "catalog", "recipes", recipe, sub)
			err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
					return nil
				}
				rel, _ := filepath.Rel(repoRoot, path)
				text := ReadFile(t, path)
				lines := strings.Split(text, "\n")
				inFence := false
				for i := 0; i < len(lines); i++ {
					line := lines[i]
					if strings.HasPrefix(strings.TrimSpace(line), "```") {
						inFence = !inFence
						continue
					}
					var rawMatches [][]string
					if inFence {
						if m := fencedCmdRe.FindStringSubmatch(line); m != nil {
							joined := m[2]
							// Follow line continuations (`\`).
							for strings.HasSuffix(strings.TrimSpace(joined), `\`) && i+1 < len(lines) {
								i++
								joined = strings.TrimSuffix(strings.TrimSpace(joined), `\`) + " " + lines[i]
							}
							rawMatches = append(rawMatches, []string{m[0], m[1], joined})
						}
					} else {
						for _, m := range cmdRe.FindAllStringSubmatch(line, -1) {
							rawMatches = append(rawMatches, []string{m[0], m[1], m[0]})
						}
					}
					for _, m := range rawMatches {
						tokens := strings.Fields(m[1])
						if len(tokens) == 0 {
							continue
						}
						// Ignore prose like `ai-specs repo` / `ai-specs standard` when not a real command.
						if _, ok := getHelp([]string{tokens[0]}); !ok {
							if strings.Contains(rootHelp, "  "+tokens[0]+" ") || strings.Contains(rootHelp, "  "+tokens[0]+"\n") {
								t.Errorf("%s: command %q listed in root help failed --help", rel, tokens[0])
							}
							continue
						}
						cmdPath := []string{tokens[0]}
						if len(tokens) > 1 {
							if subs, ok := hasSubverb[tokens[0]]; ok && subs[tokens[1]] {
								cmdPath = append(cmdPath, tokens[1])
							}
						}
						rest := m[2]
						// Ignore flags inside trailing comments (# ...).
						if hash := strings.Index(rest, " #"); hash >= 0 {
							rest = rest[:hash]
						}
						// Ignore flags after another command (pipes/semicolons/&&).
						for _, sep := range []string{"|", "&&", ";"} {
							if idx := strings.Index(rest, sep); idx >= 0 {
								rest = rest[:idx]
							}
						}
						// Ignore flags inside JSON payloads ('{...}').
						flags := flagRe.FindAllString(rest, -1)
						checks = append(checks, occurrence{file: rel, line: strings.TrimSpace(m[0]), cmd: cmdPath, flags: flags})
					}
				}
				return nil
			})
			if err != nil {
				t.Fatalf("walking %s: %v", dir, err)
			}
		}
	}

	if len(checks) == 0 {
		t.Fatal("expected to discover documented ai-specs commands in catalog recipes")
	}

	seen := map[string]bool{}
	for _, c := range checks {
		help, ok := getHelp(c.cmd)
		if !ok {
			t.Errorf("%s: command `ai-specs %s` does not exist in binary (%s)", c.file, strings.Join(c.cmd, " "), c.line)
			continue
		}
		for _, fl := range c.flags {
			// Skip retired/prohibited flag mentions tested explicitly in prose.
			if strings.Contains(c.line, "usage error") {
				continue
			}
			key := c.file + "|" + strings.Join(c.cmd, " ") + "|" + fl
			if seen[key] {
				continue
			}
			seen[key] = true
			exactFlagRe := regexp.MustCompile(`(^|[\s,\[]|\[)` + regexp.QuoteMeta(fl) + `([\s,=:\]]|$)|(^|[\s,\[]|\[)` + regexp.QuoteMeta(strings.TrimPrefix(fl, "-")) + `([\s,=:\]]|$)`)
			if !exactFlagRe.MatchString(help) {
				t.Errorf("%s: flag %s not found in `ai-specs %s --help` (line: %s)", c.file, fl, strings.Join(c.cmd, " "), c.line)
			}
		}
	}
}

// TestLedgerDocContractNoClosedDriftRegressions guards against reintroducing any
// of the concrete doc/skill/adapter contradictions fixed in S4/S5.
func TestLedgerDocContractNoClosedDriftRegressions(t *testing.T) {
	trackerSkill := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "tracker-flow", "skills", "tracker-flow", "SKILL.md"))
	trackerCmd := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "tracker-flow", "commands", "tracker-workflow.md"))
	trackerReadme := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "tracker-flow", "README.md"))
	trackerRecipe := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "tracker-flow", "recipe.toml"))
	ghAdapter := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "vcs-flow", "skills", "vcs-merge-workflow", "adapters", "github.md"))
	glAdapter := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "vcs-flow", "skills", "vcs-merge-workflow", "adapters", "gitlab.md"))
	bbAdapter := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "vcs-flow", "skills", "vcs-merge-workflow", "adapters", "bitbucket.md"))
	vcsSkill := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "vcs-flow", "skills", "vcs-merge-workflow", "SKILL.md"))

	// 1. ledgers/tracker.json must never be described as the live store.
	for name, text := range map[string]string{
		"tracker-flow/SKILL.md":        trackerSkill,
		"commands/tracker-workflow.md": trackerCmd,
	} {
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "ledgers/tracker.json") &&
				!strings.Contains(strings.ToLower(line), "legacy") &&
				!strings.Contains(strings.ToLower(line), "read-only") &&
				!strings.Contains(strings.ToLower(line), "predecessor") {
				t.Errorf("%s references ledgers/tracker.json as live store: %s", name, line)
			}
		}
		if !strings.Contains(text, "ledger/state.json") {
			t.Errorf("%s must document ledger/state.json", name)
		}
	}

	// 2. Bitbucket adapter uses Atlassian Remote MCP v2 (no `bb auth status` or `bb auth show`).
	if strings.Contains(bbAdapter, "bb auth status") || strings.Contains(bbAdapter, "bb auth show") {
		t.Error("adapters/bitbucket.md must use Atlassian Remote MCP v2 (`listBitbucketWorkspaces`), not `bb auth`")
	}
	if !strings.Contains(bbAdapter, "listBitbucketWorkspaces") {
		t.Error("adapters/bitbucket.md must document listBitbucketWorkspaces preflight")
	}

	// 3. No `--remove-source-branch` in runnable `glab mr merge` lines.
	for _, line := range strings.Split(glAdapter, "\n") {
		if strings.Contains(line, "glab mr merge") && strings.Contains(line, "--remove-source-branch") {
			t.Errorf("adapters/gitlab.md must not pass --remove-source-branch on glab mr merge: %s", line)
		}
	}

	// 4. native_type must never be documented as "work package" (with space).
	workPkgNativeRe := regexp.MustCompile(`native_type[^.\n]*"work package"`)
	for name, text := range map[string]string{
		"tracker-flow/SKILL.md":        trackerSkill,
		"commands/tracker-workflow.md": trackerCmd,
		"tracker-flow/README.md":       trackerReadme,
	} {
		if workPkgNativeRe.MatchString(text) {
			t.Errorf("%s documents native_type as \"work package\" (space) instead of \"work-package\"", name)
		}
	}

	// 5. adapters/github.md must not claim tracker-card-gate blocks with exit 2 in always mode.
	if strings.Contains(ghAdapter, "blocks\nthe command (exit 2)") || strings.Contains(ghAdapter, "exit 2") {
		t.Error("adapters/github.md must not claim tracker-card-gate blocks with exit 2")
	}
	if !strings.Contains(ghAdapter, "exits `0`") {
		t.Error("adapters/github.md must document that tracker-card-gate always exits 0 (advisory)")
	}

	// 6. tracker.none must not be claimed as read by the grader / recipe.
	for name, text := range map[string]string{
		"tracker-flow/SKILL.md":    trackerSkill,
		"tracker-flow/README.md":   trackerReadme,
		"tracker-flow/recipe.toml": trackerRecipe,
	} {
		if strings.Contains(text, "openspec/changes/<slug>/tracker.none") ||
			strings.Contains(text, "or the tracker.none exemption file") ||
			strings.Contains(text, "file is read only in") {
			t.Errorf("%s still claims tracker.none is read by the grader", name)
		}
	}

	// 7. delivery sync must be documented in vcs-merge-workflow SKILL.md and all three adapters.
	for name, text := range map[string]string{
		"vcs-merge-workflow/SKILL.md": vcsSkill,
		"adapters/github.md":          ghAdapter,
		"adapters/gitlab.md":          glAdapter,
		"adapters/bitbucket.md":       bbAdapter,
	} {
		if !strings.Contains(text, "ai-specs delivery sync") {
			t.Errorf("%s must document `ai-specs delivery sync`", name)
		}
	}

	// Keep deterministic import use.
	_ = sort.Strings
}
