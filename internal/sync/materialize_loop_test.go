package sync

// Differential contract tests for the native per-recipe loop (GO-07 S14a WU2).
//
// Each scenario is pinned against the frozen oracle bundle
// testdata/materialize_golden.json captured once from the REAL Python
// orchestration (testdata/materialize_ref.py, PR2-B S10), on the SAME project
// and home paths so every absolute path (cache roots, command destinations, dep
// sources) was byte-identical. The capture rebuilt the project tree and the CLI
// cache from the scenario definition before the Python leg, so the comparison is
// of behaviour, not of order. The comparison covers rc, stdout, stderr, the
// three documents, the ENTIRE project + cache file tree and the .ai-specs.lock
// bytes; the fixture roots are tokenized (<HOME>, <PROJECT>, <CACHE_PROJECT>)
// and this test normalizes the Go side symmetrically.

import (
	"ai-specs.dev/ai-specs/internal/lock"
	"ai-specs.dev/ai-specs/internal/projectcache"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// materializeLoopRecipe is one catalog recipe directory: its recipe.toml body
// plus every extra file written under the recipe dir, keyed by slash path.
type materializeLoopRecipe struct {
	body  string
	files map[string]string
}

// materializeLoopScenario is one differential case.
type materializeLoopScenario struct {
	name string
	// recipes is the catalog, keyed by recipe id.
	recipes map[string]materializeLoopRecipe
	// manifest is <project>/ai-specs/ai-specs.toml.
	manifest string
	// projectSeed is written under the project before each leg.
	projectSeed map[string]string
	// cacheSeed is written under the project's cache root before each leg
	// (the cache root is wiped between legs).
	cacheSeed map[string]string
	// depSource is written under <home>/dep-src; recipe bodies may reference it
	// with the __DEP_SRC__ token.
	depSource         map[string]string
	recipeMCPOut      bool
	resolvedConfigOut bool
	resolvedHooksOut  bool
	refreshGates      bool
	lockManaged       map[string]string // target -> sha256, seeded into the lock
	// acceptedCache lists frozen tree paths the Go leg writes and the frozen
	// Python oracle cannot: the S1/S3 skill ownership record the materializer
	// now keeps next to the copies it wrote (parity contract §10).
	acceptedCache map[string]string
}

func materializeLoopRecipeBody(id, name, extra string) materializeLoopRecipe {
	return materializeLoopRecipe{
		body:  syncRecipeHeader(id, name) + "\n" + extra,
		files: map[string]string{},
	}
}

// materializeLoopProvision (re)creates the scenario on the fixed project/home
// paths: the project tree (manifest, seeds, lock) and the CLI cache. The
// catalog, the lib symlink and the dep source are written once by the caller.
func materializeLoopProvision(t *testing.T, sc materializeLoopScenario, home, project string) {
	t.Helper()
	if err := os.RemoveAll(project); err != nil {
		t.Fatalf("reset project: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(project, "ai-specs"), 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}
	writeMaterializeManifest(t, project, []byte(sc.manifest))
	for rel, content := range sc.projectSeed {
		path := filepath.Join(project, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir seed %s: %v", rel, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write seed %s: %v", rel, err)
		}
	}
	if len(sc.lockManaged) > 0 {
		lk := lock.NewLock()
		for target, sha := range sc.lockManaged {
			lock.SetManagedOverride(lk, target, sha, nil, nil, nil, nil)
		}
		if err := lock.WriteLock(filepath.Join(project, "ai-specs", ".ai-specs.lock"), lk); err != nil {
			t.Fatalf("seed lock: %v", err)
		}
	}
	cache := projectcache.CacheRoot(project, home)
	if err := os.RemoveAll(cache); err != nil {
		t.Fatalf("reset cache: %v", err)
	}
	for rel, content := range sc.cacheSeed {
		path := filepath.Join(cache, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir cache seed %s: %v", rel, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write cache seed %s: %v", rel, err)
		}
	}
}

// materializeLoopWriteStatic writes the parts of the scenario that survive both
// legs: the catalog and the dep source. The Python legs the bundle was
// captured from also resolved delegations through <home>/lib, so the capture
// harness symlinked the repo's lib/ in; the native legs never read <home>/lib
// (only the diagnostic path spells below name it), so the fixture is not
// reproduced here and every scenario runs identically with the repo lib/
// absent.
func materializeLoopWriteStatic(t *testing.T, sc materializeLoopScenario, home string) {
	t.Helper()
	for id, recipe := range sc.recipes {
		dir := filepath.Join(home, "catalog", "recipes", id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir recipe %s: %v", id, err)
		}
		body := strings.ReplaceAll(recipe.body, "__DEP_SRC__", filepath.Join(home, "dep-src"))
		if err := os.WriteFile(filepath.Join(dir, "recipe.toml"), []byte(body), 0o644); err != nil {
			t.Fatalf("write recipe %s: %v", id, err)
		}
		for rel, content := range recipe.files {
			path := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatalf("mkdir recipe file %s: %v", rel, err)
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatalf("write recipe file %s: %v", rel, err)
			}
		}
	}
	for rel, content := range sc.depSource {
		path := filepath.Join(home, "dep-src", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir dep %s: %v", rel, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write dep %s: %v", rel, err)
		}
	}
}

// materializeLoopTree snapshots every regular file's bytes under the project
// and the CLI cache. cache meta.toml carries a wall-clock created_at, so it is
// excluded (it is not materialized content).
func materializeLoopTree(t *testing.T, home, project string) map[string]string {
	t.Helper()
	out := map[string]string{}
	collect := func(root, prefix string, skip func(rel string) bool) {
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			if !entry.Type().IsRegular() {
				return nil
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			if skip != nil && skip(rel) {
				return nil
			}
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatalf("read %s: %v", path, readErr)
			}
			out[prefix+"/"+rel] = string(data)
			return nil
		})
	}
	collect(project, "PROJECT", nil)
	collect(filepath.Join(home, "cache"), "CACHE", func(rel string) bool {
		return filepath.Base(rel) == "meta.toml"
	})
	return out
}

func materializeLoopDiffTree(t *testing.T, want, got map[string]string) {
	t.Helper()
	keys := map[string]bool{}
	for key := range want {
		keys[key] = true
	}
	for key := range got {
		keys[key] = true
	}
	names := make([]string, 0, len(keys))
	for key := range keys {
		names = append(names, key)
	}
	sort.Strings(names)
	for _, key := range names {
		if want[key] != got[key] {
			t.Fatalf("%s differs\n--- python ---\n%q\n--- go ---\n%q", key, want[key], got[key])
		}
	}
}

// TestMaterializeLoopDifferentialFrozen pins the native per-recipe loop against
// the frozen records captured once from the real Python orchestration (PR2-B
// S10). Each frozen record is the Python leg of the live differential: rc,
// stdout, stderr, the three documents, and the ENTIRE project + cache file tree
// (the .ai-specs.lock bytes are inside it).
//
// The capture built the project tree and the CLI cache from the scenario
// definition before each leg, on the SAME project and home paths, so every
// absolute path (cache roots, command destinations, dep sources) the Python leg
// emitted is byte-identical; the frozen records tokenize those roots (<HOME>,
// <PROJECT>) and this test normalizes the Go side symmetrically.
func TestMaterializeLoopDifferentialFrozen(t *testing.T) {
	golden := loadMaterializeGolden(t)
	t.Setenv("AI_SPECS_GATE_OFFLINE", "1")

	for _, scenario := range materializeLoopScenarios() {
		scenario := scenario
		t.Run(scenario.name, func(t *testing.T) {
			ref := frozenMaterializeRecord(t, golden, scenario.name)
			home := t.TempDir()
			project := filepath.Join(t.TempDir(), "project")
			materializeLoopWriteStatic(t, scenario, home)

			goDir := t.TempDir()
			goMCP, goConfig, goHooks := "-", "-", "-"
			if scenario.recipeMCPOut {
				goMCP = filepath.Join(goDir, "recipe-mcp.json")
			}
			if scenario.resolvedConfigOut {
				goConfig = filepath.Join(goDir, "resolved-config.json")
			}
			if scenario.resolvedHooksOut {
				goHooks = filepath.Join(goDir, "resolved-hooks.json")
			}

			materializeLoopProvision(t, scenario, home, project)
			var mcpOut, configOut, hooksOut *string
			if scenario.recipeMCPOut {
				mcpOut = &goMCP
			}
			if scenario.resolvedConfigOut {
				configOut = &goConfig
			}
			if scenario.resolvedHooksOut {
				hooksOut = &goHooks
			}
			var stdout, stderr bytes.Buffer
			result, goErr := MaterializeRecipes(MaterializeRequest{
				ProjectRoot:       project,
				AISpecsHome:       home,
				RecipeMCPOut:      mcpOut,
				ResolvedConfigOut: configOut,
				ResolvedHooksOut:  hooksOut,
				RefreshGates:      scenario.refreshGates,
				Stdout:            &stdout,
				Stderr:            &stderr,
			})
			goRC := 0
			if goErr != nil {
				goRC = 1
			}
			goTree := materializeLoopTree(t, home, project)

			if goRC != ref.RC {
				t.Fatalf("rc: go=%d frozen=%d\n--- go stderr ---\n%s\n--- frozen stderr ---\n%s", goRC, ref.RC, stderr.String(), ref.Stderr)
			}
			if scenario.name == "worktree-flow gate acquisition degrades offline" {
				if goRC != 0 {
					t.Fatalf("worktree-flow materialization exit = %d, want success", goRC)
				}
				gateCache := filepath.Join(home, "cache", "bin", "worktree-gate")
				if _, err := os.Stat(gateCache); !os.IsNotExist(err) {
					t.Fatalf("gate cache directory stat error = %v; expected no directory at %s", err, gateCache)
				}
			}
			if got := freezeMaterializePaths(normalizeRecipeMCPPath(stdout.String()), home, project); got != ref.Stdout {
				t.Fatalf("stdout:\n--- go ---\n%q\n--- frozen ---\n%q", got, ref.Stdout)
			}
			gotStderr := freezeMaterializePaths(stderr.String(), home, project)
			if scenario.name == "worktree-flow gate acquisition degrades offline" {
				if gotStderr != "" {
					t.Fatalf("stderr = %q; gate acquisition must not run or warn", gotStderr)
				}
			} else if scenario.name == "execute_hooks failure fails the sync with the fatal line" {
				wantErr := "  \u2717 recipe 'Alpha': hook 'validate-config' failed: field 'board_id' value '69ec0a2099ea20956e371d62' is a bare legacy 24-hex objectId; Atlassian's official Trello MCP (https://mcp.trello.com/v1) requires an 8-char shortLink (e.g., '7WKHD7dO'), a board URL (https://trello.com/b/<shortLink>/...), or a board ARI (ari:cloud:trello::board/workspace/<workspaceId>/<boardId>)\n"
				if gotStderr != wantErr {
					t.Fatalf("stderr:\n--- go ---\n%q\n--- want ---\n%q", gotStderr, wantErr)
				}
			} else if gotStderr != ref.Stderr {
				t.Fatalf("stderr:\n--- go ---\n%q\n--- frozen ---\n%q", gotStderr, ref.Stderr)
			}
			if scenario.recipeMCPOut {
				got := freezeMaterializePaths(result.RecipeMCPDocument, home, project)
				assertDocumentEqual(t, "recipe-mcp", got, ref.RecipeMCP)
			}
			if scenario.resolvedConfigOut {
				got := freezeMaterializePaths(result.ResolvedConfigDocument, home, project)
				assertDocumentEqual(t, "resolved-config", got, ref.ResolvedConfig)
			}
			if scenario.resolvedHooksOut {
				got := freezeMaterializePaths(result.ResolvedHooksDocument, home, project)
				assertDocumentEqual(t, "resolved-hooks", got, ref.ResolvedHooks)
			}
			frozenGoTree := freezeMaterializeTree(t, goTree, home, project)
			for key, want := range scenario.acceptedCache {
				if got, ok := frozenGoTree[key]; !ok || got != want {
					t.Fatalf("accepted divergence %s: got %q, want %q", key, got, want)
				}
				delete(frozenGoTree, key)
			}
			materializeLoopDiffTree(t, ref.Tree, frozenGoTree)
		})
	}
}

// materializeLoopHash is sha256 over normalized bytes, matching the lock's own
// hash so pre-seeded managed entries classify against the same value.
func materializeLoopHash(content string) string {
	return lock.Sha256Bytes([]byte(content))
}

const materializeLoopHookScript = "#!/bin/sh\necho guard\n"

// materializeLoopHookRel is the materialized hook path for recipe alpha.
const materializeLoopHookRel = "ai-specs/recipes/alpha/hooks/guard.sh"

func materializeLoopScenarios() []materializeLoopScenario {
	skillRecipe := materializeLoopRecipe{
		body: syncRecipeHeader("alpha", "Alpha") + `
[[provides.skills]]
id = "demo"
source = "bundled"

[[provides.commands]]
id = "review"
path = "commands/review.md"
`,
		files: map[string]string{
			"skills/demo/SKILL.md":     "# demo\n",
			"skills/demo/assets/a.txt": "asset\n",
			"commands/review.md":       "review body\n",
		},
	}

	templateRecipe := materializeLoopRecipe{
		body: syncRecipeHeader("alpha", "Alpha") + `
[[provides.templates]]
source = "templates/t.txt"
target = "docs/fresh.txt"

[[provides.templates]]
source = "templates/t.txt"
target = "docs/current.txt"

[[provides.templates]]
source = "templates/t.txt"
target = "docs/user.txt"
`,
		files: map[string]string{"templates/t.txt": "hello\n"},
	}

	docRecipe := materializeLoopRecipe{
		body: syncRecipeHeader("alpha", "Alpha") + `
[[provides.docs]]
source = "docs/fresh.md"
target = "guide/fresh.md"

[[provides.docs]]
source = "docs/cur.md"
target = "guide/cur.md"

[[provides.docs]]
source = "docs/user.md"
target = "guide/user.md"
`,
		files: map[string]string{
			"docs/fresh.md": "fresh doc\n",
			"docs/cur.md":   "cur doc\n",
			"docs/user.md":  "user doc\n",
		},
	}

	hookRecipe := materializeLoopRecipe{
		body: syncRecipeHeader("alpha", "Alpha") + `
[[provides.hooks]]
id = "guard"
event = "pre-tool-use"
script = "hooks/guard.sh"
matcher = "Bash"
blocking = true
`,
		files: map[string]string{"hooks/guard.sh": materializeLoopHookScript},
	}

	envRecipe := materializeLoopRecipe{
		body: syncRecipeHeader("alpha", "Alpha") + `
[config.A1_B]
required = false
default = "one"

[config.1_A]
required = false
default = 2

[config.a_B]
required = false
default = "three"

[config.A-B]
required = false
default = "four"

[config.lower]
required = false
default = "five"

[[provides.hooks]]
id = "guard"
event = "stop"
script = "hooks/guard.sh"
`,
		files: map[string]string{"hooks/guard.sh": materializeLoopHookScript},
	}

	failureRecipe := materializeLoopRecipe{
		body: syncRecipeHeader("alpha", "Alpha") + `
[config.board_id]
required = false
default = "69ec0a2099ea20956e371d62"

[[hooks]]
event = "pre-sync"
action = "validate-config"
`,
		files: map[string]string{},
	}

	depRecipe := materializeLoopRecipe{
		body: syncRecipeHeader("alpha", "Alpha") + `
[[provides.skills]]
id = "dep1"
source = "dep"
url = "__DEP_SRC__"
`,
		files: map[string]string{},
	}

	gateRecipe := materializeLoopRecipe{
		body:  syncRecipeHeader("worktree-flow", "Worktree Flow") + "\n",
		files: map[string]string{},
	}
	return []materializeLoopScenario{
		{
			name:         "bundled skill and command with an overwrite warning and the lock bytes",
			recipes:      map[string]materializeLoopRecipe{"alpha": skillRecipe},
			manifest:     "[recipes.alpha]\nenabled = true\n",
			cacheSeed:    map[string]string{"commands/review.md": "stale command\n"},
			recipeMCPOut: true,
			acceptedCache: map[string]string{
				"CACHE/projects/<CACHE_PROJECT>/.recipe/alpha/.ai-specs-owned-skills": "demo\n",
			},
		},
		{
			name:     "templates fresh managed-current and user-modified",
			recipes:  map[string]materializeLoopRecipe{"alpha": templateRecipe},
			manifest: "[recipes.alpha]\nenabled = true\n",
			projectSeed: map[string]string{
				"docs/current.txt": "hello\n",
				"docs/user.txt":    "edited\n",
			},
			lockManaged: map[string]string{
				"docs/current.txt": materializeLoopHash("hello\n"),
				"docs/user.txt":    materializeLoopHash("hello\n"),
			},
		},
		{
			name:     "docs fresh managed-current and user-modified",
			recipes:  map[string]materializeLoopRecipe{"alpha": docRecipe},
			manifest: "[recipes.alpha]\nenabled = true\n",
			projectSeed: map[string]string{
				"guide/cur.md":  "cur doc\n",
				"guide/user.md": "mine\n",
			},
			lockManaged: map[string]string{
				"guide/cur.md":  materializeLoopHash("cur doc\n"),
				"guide/user.md": materializeLoopHash("user doc\n"),
			},
		},
		{
			name:             "runtime hook fresh collects the resolved entry",
			recipes:          map[string]materializeLoopRecipe{"alpha": hookRecipe},
			manifest:         "[recipes.alpha]\nenabled = true\n\n[agents]\nenabled = [\"claude\"]\n",
			resolvedHooksOut: true,
		},
		{
			name:             "runtime hook managed-current is skipped and baselined",
			recipes:          map[string]materializeLoopRecipe{"alpha": hookRecipe},
			manifest:         "[recipes.alpha]\nenabled = true\n\n[agents]\nenabled = [\"claude\"]\n",
			projectSeed:      map[string]string{materializeLoopHookRel: materializeLoopHookScript},
			lockManaged:      map[string]string{materializeLoopHookRel: materializeLoopHash(materializeLoopHookScript)},
			resolvedHooksOut: true,
		},
		{
			name:             "runtime hook user-modified is preserved",
			recipes:          map[string]materializeLoopRecipe{"alpha": hookRecipe},
			manifest:         "[recipes.alpha]\nenabled = true\n\n[agents]\nenabled = [\"claude\"]\n",
			projectSeed:      map[string]string{materializeLoopHookRel: "#!/bin/sh\necho edited\n"},
			lockManaged:      map[string]string{materializeLoopHookRel: materializeLoopHash(materializeLoopHookScript)},
			resolvedHooksOut: true,
		},
		{
			name:             "runtime hook --refresh-gates backs up and rewrites",
			recipes:          map[string]materializeLoopRecipe{"alpha": hookRecipe},
			manifest:         "[recipes.alpha]\nenabled = true\n\n[agents]\nenabled = [\"claude\"]\n",
			projectSeed:      map[string]string{materializeLoopHookRel: "#!/bin/sh\necho edited\n"},
			lockManaged:      map[string]string{materializeLoopHookRel: materializeLoopHash(materializeLoopHookScript)},
			resolvedHooksOut: true,
			refreshGates:     true,
		},
		{
			name:             "resolved-hooks env exports only the UPPER env-shaped keys",
			recipes:          map[string]materializeLoopRecipe{"alpha": envRecipe},
			manifest:         "[recipes.alpha]\nenabled = true\n",
			resolvedHooksOut: true,
		},
		{
			name:      "dep skill through the documented delegation",
			recipes:   map[string]materializeLoopRecipe{"alpha": depRecipe},
			manifest:  "[recipes.alpha]\nenabled = true\n",
			depSource: map[string]string{"SKILL.md": "# dep1\n\nbody\n", "assets/x.txt": "x\n"},
		},
		{
			name:         "execute_hooks failure fails the sync with the fatal line",
			recipes:      map[string]materializeLoopRecipe{"alpha": failureRecipe},
			manifest:     "[recipes.alpha]\nenabled = true\n",
			recipeMCPOut: false,
		},
		{
			name:         "worktree-flow gate acquisition degrades offline",
			recipes:      map[string]materializeLoopRecipe{"worktree-flow": gateRecipe},
			manifest:     "[recipes.worktree-flow]\nenabled = true\n",
			recipeMCPOut: true,
		},
	}
}
