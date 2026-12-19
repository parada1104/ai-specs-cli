package tracker

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// vcsFlowRoot is the unified vcs-flow recipe (ROB-6): one shared skill plus the
// per-provider adapters it selects by the `provider` config key.
var vcsFlowRoot = filepath.Join("..", "..", "catalog", "recipes", "vcs-flow")

func TestVCSRecipesNoP0Bugs(t *testing.T) {
	files := []string{
		filepath.Join(vcsFlowRoot, "commands", "pr-create.md"),
		filepath.Join(vcsFlowRoot, "skills", "vcs-merge-workflow", "SKILL.md"),
		filepath.Join(vcsFlowRoot, "skills", "vcs-merge-workflow", "adapters", "github.md"),
		filepath.Join(vcsFlowRoot, "skills", "vcs-merge-workflow", "adapters", "gitlab.md"),
		filepath.Join(vcsFlowRoot, "skills", "vcs-merge-workflow", "adapters", "bitbucket.md"),
	}

	bashBlockRE := regexp.MustCompile("(?ms)^[ \\t]*```bash\\n(.*?)\\n[ \\t]*```")
	topLevelReturnRE := regexp.MustCompile(`(?m)^\s*return\s+1\b`)

	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		text := string(raw)

		if strings.Contains(text, "{config.expected_owner}") {
			t.Errorf("%s still contains literal {config.expected_owner}", path)
		}
		if strings.Contains(text, "{config.auto_switch_account}") {
			t.Errorf("%s still contains literal {config.auto_switch_account}", path)
		}

		for _, m := range bashBlockRE.FindAllStringSubmatch(text, -1) {
			if topLevelReturnRE.MatchString(m[1]) {
				t.Errorf("%s contains 'return 1' inside a bash block", path)
			}
		}
	}

	// Every adapter resolves $REMOTE and guards it against an empty result.
	adapters := []string{
		filepath.Join(vcsFlowRoot, "skills", "vcs-merge-workflow", "adapters", "github.md"),
		filepath.Join(vcsFlowRoot, "skills", "vcs-merge-workflow", "adapters", "gitlab.md"),
		filepath.Join(vcsFlowRoot, "skills", "vcs-merge-workflow", "adapters", "bitbucket.md"),
	}
	for _, path := range adapters {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		text := string(raw)
		if strings.Contains(text, `head -1 || echo "origin"`) {
			t.Errorf("%s still has pipeline 'head -1 || echo \"origin\"' bug leaving REMOTE empty", path)
		}
		if !strings.Contains(text, `[ -n "$REMOTE" ]`) {
			t.Errorf("%s must guard against empty $REMOTE with [ -n \"$REMOTE\" ]", path)
		}
	}

	// Step 9 of the shared workflow runs from the main repo root before the base sync.
	skill := filepath.Join(vcsFlowRoot, "skills", "vcs-merge-workflow", "SKILL.md")
	raw, err := os.ReadFile(skill)
	if err != nil {
		t.Fatalf("read %s: %v", skill, err)
	}
	_, afterStep9, ok := strings.Cut(string(raw), "9. After the ")
	if !ok {
		t.Fatalf("%s missing Step 9", skill)
	}
	for _, m := range bashBlockRE.FindAllStringSubmatch(afterStep9, -1) {
		block := m[1]
		checkoutIdx := strings.Index(block, "git checkout <base_branch>")
		if checkoutIdx < 0 {
			continue
		}
		cdIdx := strings.Index(block, "cd <main-repo-root>")
		if cdIdx < 0 || cdIdx > checkoutIdx {
			t.Errorf("%s Step 9 bash block runs 'git checkout <base_branch>' without preceding 'cd <main-repo-root>':\n%s", skill, block)
		}
	}
}
