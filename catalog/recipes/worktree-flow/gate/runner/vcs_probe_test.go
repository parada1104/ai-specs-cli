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
				return fmt.Sprintf(`{"pullRequests":[{"source":{"branch":{"name":"%s"},"commit":{"hash":"%s"}},"destination":{"branch":{"name":"main"}},"merge_commit":{"hash":"%s"},"links":{"html":{"href":"https://bitbucket.org/acme/repo/pull-requests/3"}}}]}`, branch, headSHA, mergeSHA)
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
				installFakeCLI(t, binDir, host.cli, strictVCSProbeShim(host.cli, branch, host.jsonFmt(branch, headSHA, mergeSHA)))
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

func strictVCSProbeShim(cli, wantBranch, listJSON string) string {
	switch cli {
	case "glab":
		return fmt.Sprintf(`[ "$1" = "mr" ] && [ "$2" = "list" ] || exit 2
has_merged=0
got_source=""
shift 2
while [ "$#" -gt 0 ]; do
  case "$1" in
    --state|--state=*) echo "ERROR: Unknown flag: --state." >&2; exit 2 ;;
    --merged|-M) has_merged=1; shift ;;
    --source-branch|-s) got_source="$2"; shift 2 ;;
    --output|-F) shift 2 ;;
    *) shift ;;
  esac
done
[ "$has_merged" -eq 1 ] || { echo "missing --merged" >&2; exit 2; }
[ "$got_source" = '%s' ] || { echo "bad --source-branch: $got_source" >&2; exit 2; }
printf '%%s\n' '%s'`, wantBranch, listJSON)
	case "bb":
		return fmt.Sprintf(`if [ "$1" = "pr" ] && [ "$2" = "view" ]; then
  case "$3" in
    ''|*[!0-9]*|0) echo "invalid PR ID: $3" >&2; exit 2 ;;
  esac
  exit 0
fi
[ "$1" = "pr" ] && [ "$2" = "list" ] || exit 2
got_source=""
shift 2
while [ "$#" -gt 0 ]; do
  case "$1" in
    --source) got_source="$2"; shift 2 ;;
    --state|--format) shift 2 ;;
    *) shift ;;
  esac
done
[ "$got_source" = '%s' ] || { echo "bad --source: $got_source" >&2; exit 2; }
printf '%%s\n' '%s'`, wantBranch, listJSON)
	default:
		return fmt.Sprintf(`printf '%%s\n' '%s'`, listJSON)
	}
}

func TestVCSMergeProbeBitbucketFlatShapeAndFailOpen(t *testing.T) {
	root := initProbeRepo(t, "https://bitbucket.org/acme/repo.git")
	binDir := t.TempDir()
	flatJSON := `[{"source_branch":"feat/flat","head_sha":"1111111111111111111111111111111111111111","destination_branch":"main","merge_commit_sha":"2222222222222222222222222222222222222222","url":"https://bitbucket.org/acme/repo/pull-requests/12"}]`
	installFakeCLI(t, binDir, "bb", strictVCSProbeShim("bb", "feat/flat", flatJSON))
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

func TestInspectBitbucketDeliveryPullRequestsWrapperNeverCallsViewWithBranch(t *testing.T) {
	root := initProbeRepo(t, "https://bitbucket.org/acme/repo.git")
	binDir := t.TempDir()
	const branch = "feat/bb-wrapper"
	const headSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const mergeSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const prURL = "https://bitbucket.org/acme/repo/pull-requests/17"
	shim := fmt.Sprintf(`if [ "$1" = "pr" ] && [ "$2" = "view" ]; then
  case "$3" in
    ''|*[!0-9]*|0) echo "bb pr view requires positive integer id, got: $3" >&2; exit 2 ;;
  esac
  exit 2
fi
[ "$1" = "pr" ] && [ "$2" = "list" ] || exit 2
got_source=""
got_state=""
shift 2
while [ "$#" -gt 0 ]; do
  case "$1" in
    --source) got_source="$2"; shift 2 ;;
    --state) got_state="$2"; shift 2 ;;
    *) shift ;;
  esac
done
[ "$got_source" = '%s' ] || { echo "missing or wrong --source: $got_source" >&2; exit 2; }
if [ "$got_state" = "OPEN" ]; then
  printf '%%s\n' '{"pullRequests":[]}'
  exit 0
fi
if [ "$got_state" = "MERGED" ]; then
  printf '%%s\n' '{"pullRequests":[{"id":17,"source":{"branch":{"name":"%s"},"commit":{"hash":"%s"}},"destination":{"branch":{"name":"main"}},"merge_commit":{"hash":"%s"},"links":{"html":{"href":"%s"}}}]}'
  exit 0
fi
exit 2`, branch, branch, headSHA, mergeSHA, prURL)
	installFakeCLI(t, binDir, "bb", shim)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	res, ok := InspectDelivery(root, "bitbucket", branch)
	if !ok {
		t.Fatal("InspectDelivery(bitbucket) returned ok=false, want true")
	}
	if res.Provider != "bitbucket" || res.PRURL != prURL || res.BaseBranch != "main" ||
		res.ApprovedHeadSHA != headSHA || res.MergedSHA != mergeSHA {
		t.Fatalf("InspectDelivery(bitbucket) = %+v", res)
	}
}

func TestInspectGitLabDeliveryFallbackToList(t *testing.T) {
	root := initProbeRepo(t, "https://gitlab.com/acme/repo.git")
	binDir := t.TempDir()
	const branch = "feat/glab-fallback"
	const headSHA = "cccccccccccccccccccccccccccccccccccccccc"
	const mergeSHA = "dddddddddddddddddddddddddddddddddddddddd"
	const mrURL = "https://gitlab.com/acme/repo/-/merge_requests/23"
	shim := fmt.Sprintf(`if [ "$1" = "mr" ] && [ "$2" = "view" ]; then
  echo "no open mr" >&2
  exit 1
fi
[ "$1" = "mr" ] && [ "$2" = "list" ] || exit 2
has_all=0
got_source=""
shift 2
while [ "$#" -gt 0 ]; do
  case "$1" in
    --state|--state=*) echo "ERROR: Unknown flag: --state." >&2; exit 2 ;;
    --all|-A) has_all=1; shift ;;
    --source-branch|-s) got_source="$2"; shift 2 ;;
    --output|-F) shift 2 ;;
    *) shift ;;
  esac
done
[ "$has_all" -eq 1 ] || { echo "missing --all" >&2; exit 2; }
[ "$got_source" = '%s' ] || { echo "bad --source-branch: $got_source" >&2; exit 2; }
printf '%%s\n' '[{"source_branch":"%s","target_branch":"main","sha":"%s","merge_commit_sha":"%s","web_url":"%s"}]'`, branch, branch, headSHA, mergeSHA, mrURL)
	installFakeCLI(t, binDir, "glab", shim)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	res, ok := InspectDelivery(root, "gitlab", branch)
	if !ok {
		t.Fatal("InspectDelivery(gitlab) fallback returned ok=false, want true")
	}
	if res.Provider != "gitlab" || res.PRURL != mrURL || res.BaseBranch != "main" ||
		res.ApprovedHeadSHA != headSHA || res.MergedSHA != mergeSHA {
		t.Fatalf("InspectDelivery(gitlab) fallback = %+v", res)
	}
}
