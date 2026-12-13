package tracker

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestVCSRecipesNoP0Bugs(t *testing.T) {
	recipesRoot := filepath.Join("..", "..", "catalog", "recipes")
	files := []string{
		filepath.Join(recipesRoot, "git-pr-flow", "commands", "pr-create.md"),
		filepath.Join(recipesRoot, "git-pr-flow", "skills", "git-merge-workflow", "SKILL.md"),
		filepath.Join(recipesRoot, "gitlab-mr-flow", "commands", "mr-create.md"),
		filepath.Join(recipesRoot, "gitlab-mr-flow", "skills", "gitlab-merge-workflow", "SKILL.md"),
		filepath.Join(recipesRoot, "bitbucket-pr-flow", "commands", "bb-pr-create.md"),
		filepath.Join(recipesRoot, "bitbucket-pr-flow", "skills", "bitbucket-merge-workflow", "SKILL.md"),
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

	remoteBugFiles := []string{
		filepath.Join(recipesRoot, "gitlab-mr-flow", "commands", "mr-create.md"),
		filepath.Join(recipesRoot, "gitlab-mr-flow", "skills", "gitlab-merge-workflow", "SKILL.md"),
		filepath.Join(recipesRoot, "bitbucket-pr-flow", "commands", "bb-pr-create.md"),
		filepath.Join(recipesRoot, "bitbucket-pr-flow", "skills", "bitbucket-merge-workflow", "SKILL.md"),
	}
	for _, path := range remoteBugFiles {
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

	step9Skills := []string{
		filepath.Join(recipesRoot, "gitlab-mr-flow", "skills", "gitlab-merge-workflow", "SKILL.md"),
		filepath.Join(recipesRoot, "bitbucket-pr-flow", "skills", "bitbucket-merge-workflow", "SKILL.md"),
	}
	for _, path := range step9Skills {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		text := string(raw)
		_, afterStep9, ok := strings.Cut(text, "9. After the ")
		if !ok {
			t.Fatalf("%s missing Step 9", path)
		}
		for _, m := range bashBlockRE.FindAllStringSubmatch(afterStep9, -1) {
			block := m[1]
			checkoutIdx := strings.Index(block, "git checkout <base_branch>")
			if checkoutIdx < 0 {
				continue
			}
			cdIdx := strings.Index(block, "cd <main-repo-root>")
			if cdIdx < 0 || cdIdx > checkoutIdx {
				t.Errorf("%s Step 9 bash block runs 'git checkout <base_branch>' without preceding 'cd <main-repo-root>':\n%s", path, block)
			}
		}
	}
}
