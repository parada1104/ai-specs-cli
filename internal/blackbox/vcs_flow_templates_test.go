package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVcsFlowTemplatesMaterializePerProviderAndGitTracked(t *testing.T) {
	cases := []struct {
		provider string
		wantFile string
		absent   string
		wantText []string
	}{
		{
			provider: "github",
			wantFile: "ai-specs/recipes/vcs-flow/pr-template.md",
			absent:   "ai-specs/recipes/vcs-flow/mr-template.md",
			wantText: []string{"# Pull Request:", "## Summary", "## Verification / Evidence", "## Linked Issue / Card", "Closes #", "## Checklist"},
		},
		{
			provider: "gitlab",
			wantFile: "ai-specs/recipes/vcs-flow/mr-template.md",
			absent:   "ai-specs/recipes/vcs-flow/pr-template.md",
			wantText: []string{"# Merge Request:", "Merge Request", "## Summary", "## Verification / Evidence", "## Closing / Refs", "Refs #", "## Checklist"},
		},
		{
			provider: "bitbucket",
			wantFile: "ai-specs/recipes/vcs-flow/pr-template.md",
			absent:   "ai-specs/recipes/vcs-flow/mr-template.md",
			wantText: []string{"# Pull Request:", "## Reviewers / Branch Handling", "closeSourceBranch: false", "ai-specs worktree-cleanup", "## Linked Issue / Card"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			e := vfpSynced(t, tc.provider)
			gotPath := e.path(tc.wantFile)
			body := ReadFile(t, gotPath)
			rcpProsePortWantIn(t, body, tc.wantText...)
			rcpProsePortWantMissing(t, e.path(tc.absent), "other provider template must not exist")

			// Verify git check-ignore does NOT ignore the materialized template.
			initCmd := exec.Command("git", "init", "-q", e.root)
			if out, err := initCmd.CombinedOutput(); err != nil {
				t.Fatalf("git init: %v: %s", err, out)
			}
			check := exec.Command("git", "-C", e.root, "check-ignore", tc.wantFile)
			if out, err := check.CombinedOutput(); err == nil {
				t.Fatalf("expected %s to NOT be gitignored, got exit 0: %s", tc.wantFile, out)
			}
		})
	}
}

func TestVcsFlowTemplatesProviderSwitchAndReset(t *testing.T) {
	t.Run("github to gitlab prunes unmodified pr-template.md and creates mr-template.md", func(t *testing.T) {
		e := vfpSynced(t, "github")
		prPath := e.path("ai-specs/recipes/vcs-flow/pr-template.md")
		mrPath := e.path("ai-specs/recipes/vcs-flow/mr-template.md")
		rcpProsePortWantFile(t, prPath, "github pr-template")

		e.setConfig(`provider = "github"`, `provider = "gitlab"`)
		r := e.mustSync()
		rcpProsePortWantIn(t, r.Stdout, "removed inactive user-file ai-specs/recipes/vcs-flow/pr-template.md")
		rcpProsePortWantMissing(t, prPath, "unmodified pr-template.md must be pruned")
		rcpProsePortWantIn(t, ReadFile(t, mrPath), "# Merge Request:")
	})

	t.Run("github to gitlab preserves user-modified pr-template.md with notice", func(t *testing.T) {
		e := vfpSynced(t, "github")
		prPath := e.path("ai-specs/recipes/vcs-flow/pr-template.md")
		mrPath := e.path("ai-specs/recipes/vcs-flow/mr-template.md")
		custom := "# Custom GitHub PR\nMy team edits\n"
		if err := os.WriteFile(prPath, []byte(custom), 0o644); err != nil {
			t.Fatal(err)
		}

		e.setConfig(`provider = "github"`, `provider = "gitlab"`)
		r := e.mustSync()
		rcpProsePortWantIn(t, r.Stdout, "preserved modified user-file ai-specs/recipes/vcs-flow/pr-template.md")
		if got := ReadFile(t, prPath); got != custom {
			t.Fatalf("modified pr-template.md changed: got %q, want %q", got, custom)
		}
		rcpProsePortWantIn(t, ReadFile(t, mrPath), "# Merge Request:")
	})

	t.Run("github to bitbucket refreshes unmodified pr-template.md and preserves modified", func(t *testing.T) {
		e := vfpSynced(t, "github")
		prPath := e.path("ai-specs/recipes/vcs-flow/pr-template.md")
		rcpProsePortWantIn(t, ReadFile(t, prPath), "Closes #")

		e.setConfig(`provider = "github"`, `provider = "bitbucket"`)
		e.mustSync()
		rcpProsePortWantIn(t, ReadFile(t, prPath), "closeSourceBranch: false")

		custom := "# Custom Bitbucket PR\n"
		if err := os.WriteFile(prPath, []byte(custom), 0o644); err != nil {
			t.Fatal(err)
		}
		e.setConfig(`provider = "bitbucket"`, `provider = "github"`)
		e.mustSync()
		if got := ReadFile(t, prPath); got != custom {
			t.Fatalf("modified pr-template.md clobbered on github switch: got %q", got)
		}
	})

	t.Run("recipe files listing and reset backs up edited md", func(t *testing.T) {
		e := vfpSynced(t, "github")
		prPath := e.path("ai-specs/recipes/vcs-flow/pr-template.md")
		defaultBody := ReadFile(t, prPath)

		listRes := RunWith(t, e.root, Options{Home: e.home, NoProjectPath: true}, "recipe", "files", "vcs-flow", "--root", e.root)
		rcpProsePortWantExit(t, listRes, 0)
		rcpProsePortWantIn(t, listRes.Stdout,
			"[active  ]  [current  ]  vcs-flow        ai-specs/recipes/vcs-flow/pr-template.md  — GitHub pull request body template",
			"[inactive]  [missing  ]  vcs-flow        ai-specs/recipes/vcs-flow/mr-template.md  — GitLab merge request body template",
			"[inactive]  [missing  ]  vcs-flow        ai-specs/recipes/vcs-flow/pr-template.md  — Bitbucket pull request body template",
		)

		edited := "# Team-customized PR template\n"
		if err := os.WriteFile(prPath, []byte(edited), 0o644); err != nil {
			t.Fatal(err)
		}
		modRes := RunWith(t, e.root, Options{Home: e.home, NoProjectPath: true}, "recipe", "files", "vcs-flow", "--root", e.root)
		rcpProsePortWantExit(t, modRes, 0)
		rcpProsePortWantIn(t, modRes.Stdout, "[active  ]  [modified ]  vcs-flow        ai-specs/recipes/vcs-flow/pr-template.md")

		resetRes := RunWith(t, e.root, Options{Home: e.home, NoProjectPath: true}, "recipe", "files", "--reset", "vcs-flow", "--root", e.root)
		rcpProsePortWantExit(t, resetRes, 0)
		if got := ReadFile(t, prPath); got != defaultBody {
			t.Fatalf("reset did not restore default template:\ngot:  %q\nwant: %q", got, defaultBody)
		}
		var backupPath string
		for _, line := range strings.Split(resetRes.Stdout, "\n") {
			if idx := strings.Index(line, "backup saved at "); idx >= 0 {
				backupPath = strings.TrimSpace(line[idx+len("backup saved at "):])
			}
		}
		if backupPath == "" || !strings.HasSuffix(backupPath, ".md") {
			t.Fatalf("reset output did not print .md backup path:\n%s", resetRes.Stdout)
		}
		if got := ReadFile(t, backupPath); got != edited {
			t.Fatalf("backup %s content = %q, want %q", backupPath, got, edited)
		}
	})
}

func TestVcsFlowDoctorPrTemplateCheck(t *testing.T) {
	e := vfpSynced(t, "github")

	// Valid regular file inside root -> OK.
	customTpl := e.path(".github", "PULL_REQUEST_TEMPLATE.md")
	if err := os.MkdirAll(filepath.Dir(customTpl), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(customTpl, []byte("# Repo PR\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := ReadFile(t, e.manifestPath())
	withTpl := func(val string) {
		var updated string
		if strings.Contains(manifest, `pr_template = ""`) {
			updated = strings.Replace(manifest, `pr_template = ""`, `pr_template = "`+val+`"`, 1)
		} else {
			updated = strings.Replace(manifest, `provider = "github"`, "provider = \"github\"\npr_template = \""+val+"\"", 1)
		}
		if err := os.WriteFile(e.manifestPath(), []byte(updated), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	withTpl(".github/PULL_REQUEST_TEMPLATE.md")
	okRes := RunWith(t, e.root, Options{Home: e.home}, "doctor")
	rcpProsePortWantIn(t, okRes.Stdout, "OK     pr-template")

	// Missing file -> WARN.
	withTpl(".github/DOES_NOT_EXIST.md")
	missRes := RunWith(t, e.root, Options{Home: e.home}, "doctor")
	rcpProsePortWantIn(t, missRes.Stdout, "WARN   pr-template", "does not exist")

	// Escaping relative path -> WARN.
	withTpl("../outside.md")
	escRes := RunWith(t, e.root, Options{Home: e.home}, "doctor")
	rcpProsePortWantIn(t, escRes.Stdout, "WARN   pr-template", "escapes project root")

	// Absolute path outside root -> WARN.
	outside := filepath.Join(t.TempDir(), "ext-pr.md")
	if err := os.WriteFile(outside, []byte("ext\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	withTpl(filepath.ToSlash(outside))
	absRes := RunWith(t, e.root, Options{Home: e.home}, "doctor")
	rcpProsePortWantIn(t, absRes.Stdout, "WARN   pr-template", "escapes project root")
}

func TestVcsFlowProseDocumentsTemplateResolution(t *testing.T) {
	rcpProsePortWantIn(t, vfpSkill(t),
		"## PR/MR Template Resolution",
		"[recipes.vcs-flow.config].pr_template",
		"ai-specs/recipes/vcs-flow/pr-template.md",
		"ai-specs/recipes/vcs-flow/mr-template.md",
		"never invent",
	)
	rcpProsePortWantIn(t, vfpAdapter(t, "github"),
		"ai-specs/recipes/vcs-flow/pr-template.md",
		`pr_template = ".github/PULL_REQUEST_TEMPLATE.md"`,
	)
	rcpProsePortWantIn(t, vfpAdapter(t, "gitlab"),
		"ai-specs/recipes/vcs-flow/mr-template.md",
		`pr_template = ".gitlab/merge_request_templates/Default.md"`,
	)
	rcpProsePortWantIn(t, vfpAdapter(t, "bitbucket"),
		"ai-specs/recipes/vcs-flow/pr-template.md",
		"pr_template",
	)
	rcpProsePortWantIn(t, vfpCommand(t),
		"PR/MR Template Resolution",
		"ai-specs/recipes/vcs-flow/pr-template.md",
		"ai-specs/recipes/vcs-flow/mr-template.md",
	)
	rcpProsePortWantIn(t, vfpReadme(t),
		"pr_template",
		"ai-specs recipe files vcs-flow",
		"--reset vcs-flow",
	)
	e := vfpSynced(t, "github")
	rcpProsePortWantIn(t, ReadFile(t, e.path("AGENTS.md")), "ai-specs/recipes/vcs-flow/pr-template.md")
}
