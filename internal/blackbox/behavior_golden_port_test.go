package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// Ported from tests/test_behavior_goldens.py (+ tests/behavior/).
//
// Deleted: test_go_binary_is_available, a self-test of the Python harness's
// silent legacy fallback; the Go package builds the binary in TestMain and a
// build failure panics.
//
// The golden is frozen and this test has no update path: a delta is a finding
// to fix in the code or justify, never a re-baseline. It fails naming the path.

const behaviorGoldenPath = "tests/behavior/goldens/sync-plan-build-hook.json"

type behaviorGoldenStep struct {
	Label  string   `json:"label"`
	Argv   []string `json:"argv"`
	Exit   int      `json:"exit"`
	Stdout string   `json:"stdout"`
	Stderr string   `json:"stderr"`
}

type behaviorGolden struct {
	Steps []behaviorGoldenStep         `json:"steps"`
	Tree  map[string]map[string]string `json:"tree"`
	Files map[string]string            `json:"files"`
}

var (
	behaviorTimestamp = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z\b`)
	behaviorSHA       = regexp.MustCompile(`\b[0-9a-f]{40}\b`)
	behaviorDate      = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
)

func behaviorNormalize(text, root, install string) string {
	text = strings.ReplaceAll(text, install, "<INSTALL>")
	text = strings.ReplaceAll(text, root, "<ROOT>")
	text = behaviorTimestamp.ReplaceAllString(text, "<TIMESTAMP>")
	text = behaviorSHA.ReplaceAllString(text, "<SHA>")
	return behaviorDate.ReplaceAllString(text, "<DATE>")
}

func behaviorSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// behaviorInstall builds an install root like a real install: dist/ai-specs
// beside the assets. The generated hook command bakes this root in.
func behaviorInstall(t *testing.T) string {
	t.Helper()
	install := filepath.Join(TempDir(t), "install")
	mustMkdir(t, filepath.Join(install, "dist"))
	data, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(install, "dist", "ai-specs"), data, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"templates", "catalog", "bundled-skills", "bundled-commands"} {
		src := filepath.Join(repoRoot, name)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		if err := os.Symlink(src, filepath.Join(install, name)); err != nil {
			t.Fatal(err)
		}
	}
	return install
}

// behaviorDiff returns the first differing line of two texts, for a legible failure.
func behaviorDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(w) || i < len(g); i++ {
		var wl, gl string
		if i < len(w) {
			wl = w[i]
		}
		if i < len(g) {
			gl = g[i]
		}
		if wl != gl {
			return "first difference at line " + strconv.Itoa(i+1) + ":\n  golden: " + wl + "\n  actual: " + gl
		}
	}
	return "no line difference"
}

// test_behavior_goldens.BehaviorGoldenTests.test_sync_plan_build_hook
func TestBehaviorGoldenPortSyncPlanBuildHook(t *testing.T) {
	var want behaviorGolden
	if err := json.Unmarshal([]byte(ReadFile(t, filepath.Join(repoRoot, behaviorGoldenPath))), &want); err != nil {
		t.Fatalf("golden %s: %v", behaviorGoldenPath, err)
	}

	base := TempDir(t)
	root, home := filepath.Join(base, "repo"), filepath.Join(base, "home")
	mustMkdir(t, root)
	mustMkdir(t, home)
	install := behaviorInstall(t)
	env := append(os.Environ(),
		"HOME="+home, "AI_SPECS_HOME="+install, "AI_SPECS_GATE_OFFLINE=1",
		"GIT_CONFIG_NOSYSTEM=1", "TZ=UTC", "LANG=C")

	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q", "-b", "development")
	git("config", "user.email", "eval@example.invalid")
	git("config", "user.name", "behavior golden")
	git("config", "commit.gpgsign", "false")
	WriteFile(t, filepath.Join(root, "README.md"), "# fixture\n")
	git("add", "-A")
	git("commit", "-q", "-m", "initial")
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = \"sync-plan-build-hook\"\n\n[agents]\nenabled = [\"claude\"]\n\n"+
			"[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\nmode = \"openspec\"\n")

	cmd := exec.Command(filepath.Join(install, "dist", "ai-specs"), "sync", ".")
	cmd.Dir, cmd.Env = root, env
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	code := cmd.ProcessState.ExitCode()

	if len(want.Steps) != 1 {
		t.Fatalf("golden holds %d steps, want 1", len(want.Steps))
	}
	step := want.Steps[0]
	// env-sin-direnv: no .envrc is written and the step no longer names it.
	delete(want.Tree, ".envrc")
	delete(want.Files, ".envrc")
	step.Stdout = strings.Replace(step.Stdout, "(.envrc + ai-specs.env.example)", "(ai-specs.env.example)", 1)
	if code != step.Exit {
		t.Errorf("step %q: exit = %d, golden %d", step.Label, code, step.Exit)
	}
	if got := behaviorNormalize(stdout.String(), root, install); got != step.Stdout {
		t.Errorf("step %q: stdout differs; %s", step.Label, behaviorDiff(step.Stdout, got))
	}
	if got := behaviorNormalize(stderr.String(), root, install); got != step.Stderr {
		t.Errorf("step %q: stderr differs; %s", step.Label, behaviorDiff(step.Stderr, got))
	}

	// Whole tree minus the git object store: a digest per file.
	tree := map[string]string{}
	bodies := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			if rel == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		// A symlink to a directory is skipped, as the Python rglob did.
		if info, err := os.Stat(path); err != nil {
			return err
		} else if info.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		text := ""
		if utf8.Valid(data) {
			// retirar-harness: the AGENTS.md bullet was reworded.
			raw := strings.ReplaceAll(string(data), parityPointer, parityFrozenPointer)
			if d.Name() == ".ai-specs.lock" {
				raw = parityFrozenBaseline(path, raw)
			}
			text = behaviorNormalize(parityEnvHeader.Replace(raw), root, install)
			tree[rel] = behaviorSHA256([]byte(text))
		} else {
			tree[rel] = behaviorSHA256(data)
		}
		for _, dir := range []string{".claude/", ".pi/", ".cursor/", "ai-specs/recipes/"} {
			if strings.HasPrefix(rel, dir) {
				if utf8.Valid(data) {
					bodies[rel] = text
				} else {
					bodies[rel] = "<binary>"
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range behaviorUnion(want.Tree, tree) {
		w := want.Tree[path]["sha256"]
		if w != tree[path] {
			t.Errorf("tree entry %s differs: golden sha256 %q, actual %q", path, w, tree[path])
		}
	}
	for _, path := range behaviorUnion(want.Files, bodies) {
		w, wok := want.Files[path]
		g, gok := bodies[path]
		switch {
		case !wok:
			t.Errorf("content of %s differs: not in the golden", path)
		case !gok:
			t.Errorf("content of %s differs: not produced by sync", path)
		case w != g:
			t.Errorf("content of %s differs; %s", path, behaviorDiff(w, g))
		}
	}
}

func behaviorUnion[A, B any](a map[string]A, b map[string]B) []string {
	seen := map[string]bool{}
	for k := range a {
		seen[k] = true
	}
	for k := range b {
		seen[k] = true
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
