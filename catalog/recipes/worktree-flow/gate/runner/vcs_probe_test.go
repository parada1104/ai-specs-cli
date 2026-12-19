package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func installFakeCLI(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	script := "#!/bin/sh\n" + body + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func initProbeRepo(t *testing.T, originURL string) string {
	t.Helper()
	root := t.TempDir()
	cleanupGitTest(t, root, "init", "-q", "-b", "main")
	cleanupGitTest(t, root, "config", "user.email", "probe@example.invalid")
	cleanupGitTest(t, root, "config", "user.name", "probe")
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cleanupGitTest(t, root, "add", ".")
	cleanupGitTest(t, root, "commit", "-qm", "base")
	if originURL != "" {
		cleanupGitTest(t, root, "remote", "add", "origin", originURL)
	}
	return root
}

func TestVCSMergeProbesAllHostsAndStrategies(t *testing.T) {
	strategies := []string{"merge-commit", "fast-forward", "rebase", "squash"}
	hosts := []struct {
		provider  string
		cli       string
		originURL string
		jsonFmt   func(branch, headSHA, mergeSHA string) string
	}{
		{
			provider:  "github",
			cli:       "gh",
			originURL: "https://github.com/acme/repo.git",
			jsonFmt: func(branch, headSHA, mergeSHA string) string {
				return fmt.Sprintf(`[{"headRefOid":"%s","mergeCommit":{"oid":"%s"}}]`, headSHA, mergeSHA)
			},
		},
		{
			provider:  "gitlab",
			cli:       "glab",
			originURL: "https://gitlab.com/acme/repo.git",
			jsonFmt: func(branch, headSHA, mergeSHA string) string {
				return fmt.Sprintf(`[{"source_branch":"%s","target_branch":"main","sha":"%s","merge_commit_sha":"","squash_commit_sha":"%s","web_url":"https://gitlab.com/acme/repo/-/merge_requests/9"}]`, branch, headSHA, mergeSHA)
			},
		},
		{
			provider:  "bitbucket",
			cli:       "bb",
			originURL: "https://bitbucket.org/acme/repo.git",
			jsonFmt: func(branch, headSHA, mergeSHA string) string {
				return fmt.Sprintf(`{"values":[{"source":{"branch":{"name":"%s"},"commit":{"hash":"%s"}},"destination":{"branch":{"name":"main"}},"merge_commit":{"hash":"%s"},"links":{"html":{"href":"https://bitbucket.org/acme/repo/pull-requests/3"}}}]}`, branch, headSHA, mergeSHA)
			},
		},
	}

	for _, host := range hosts {
		for _, strategy := range strategies {
			t.Run(host.provider+"/"+strategy, func(t *testing.T) {
				root := initProbeRepo(t, host.originURL)
				branch := "feat/" + strategy
				cleanupGitTest(t, root, "checkout", "-qb", branch)
				if err := os.WriteFile(filepath.Join(root, "f.txt"), []byte(host.provider+"-"+strategy+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				cleanupGitTest(t, root, "add", ".")
				cleanupGitTest(t, root, "commit", "-qm", "feat work")
				headSHA := strings.TrimSpace(git(root, "rev-parse", "HEAD"))

				cleanupGitTest(t, root, "checkout", "-q", "main")
				switch strategy {
				case "merge-commit":
					cleanupGitTest(t, root, "merge", "-q", "--no-ff", "-m", "merge "+branch, branch)
				case "fast-forward":
					cleanupGitTest(t, root, "merge", "-q", "--ff-only", branch)
				case "rebase":
					cleanupGitTest(t, root, "checkout", "-q", branch)
					cleanupGitTest(t, root, "rebase", "-q", "main")
					cleanupGitTest(t, root, "checkout", "-q", "main")
					cleanupGitTest(t, root, "merge", "-q", "--ff-only", branch)
				case "squash":
					cleanupGitTest(t, root, "merge", "-q", "--squash", branch)
					cleanupGitTest(t, root, "commit", "-qm", "squash "+branch)
				}
				mergeSHA := strings.TrimSpace(git(root, "rev-parse", "HEAD"))

				binDir := t.TempDir()
				installFakeCLI(t, binDir, host.cli, `printf '%s\n' '`+host.jsonFmt(branch, headSHA, mergeSHA)+`'`)
				t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

				if got := detectVCSProvider(root, ""); got != host.provider {
					t.Fatalf("detectVCSProvider = %q, want %q", got, host.provider)
				}
				oids := vcsMergeCommitsCleanup(root, "", branch, headSHA)
				if len(oids) != 1 || oids[0] != mergeSHA {
					t.Fatalf("vcsMergeCommitsCleanup = %v, want [%s]", oids, mergeSHA)
				}
				if !mergeCommitInCandidates(root, oids[0], []string{"main"}) {
					t.Fatalf("expected merge commit %s to be reachable from main", oids[0])
				}

				// Branch reuse guard: a newer unmerged tip MUST NOT match the old PR record.
				cleanupGitTest(t, root, "checkout", "-q", branch)
				if err := os.WriteFile(filepath.Join(root, "reused.txt"), []byte("new work\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				cleanupGitTest(t, root, "add", ".")
				cleanupGitTest(t, root, "commit", "-qm", "reused branch commit")
				reusedTip := strings.TrimSpace(git(root, "rev-parse", "HEAD"))
				if got := vcsMergeCommitsCleanup(root, "", branch, reusedTip); len(got) != 0 {
					t.Fatalf("reused tip %s matched stale PR merge commits: %v", reusedTip, got)
				}
			})
		}
	}
}

func TestVCSMergeProbeBitbucketFlatShapeAndFailOpen(t *testing.T) {
	root := initProbeRepo(t, "https://bitbucket.org/acme/repo.git")
	binDir := t.TempDir()
	installFakeCLI(t, binDir, "bb", `printf '%s\n' '[{"source_branch":"feat/flat","head_sha":"1111111111111111111111111111111111111111","destination_branch":"main","merge_commit_sha":"2222222222222222222222222222222222222222","url":"https://bitbucket.org/acme/repo/pull-requests/12"}]'`)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	oids := vcsMergeCommitsCleanup(root, "", "feat/flat", "1111111111111111111111111111111111111111")
	if len(oids) != 1 || oids[0] != "2222222222222222222222222222222222222222" {
		t.Fatalf("flat bb probe = %v", oids)
	}

	// Missing CLI fails open cleanly without error or panic.
	t.Setenv("PATH", t.TempDir())
	if got := vcsMergeCommitsCleanup(root, "bitbucket", "feat/flat", "1111111111111111111111111111111111111111"); len(got) != 0 {
		t.Fatalf("missing bb CLI returned %v, want empty", got)
	}
}
