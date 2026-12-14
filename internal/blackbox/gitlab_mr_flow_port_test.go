// GitLab adapter port tests for vcs-flow (ROB-6). Ported from the retired
// gitlab-mr-flow recipe: the glab/jq preflight, the --sha pinned merge and the
// protected-head rule carry over; the recipe id and config table are vcs-flow.
package blackbox

import (
	"strings"
	"testing"
)

func TestGitlabPortAdapterChecksGlabJqAndAuth(t *testing.T) {
	adapter := vfpAdapter(t, "gitlab")
	rcpProsePortWantIn(t, adapter, "command -v glab", "glab auth status", "command -v jq")
}

func TestGitlabPortAdapterCreatesMrWithExplicitPushAndYes(t *testing.T) {
	adapter := vfpAdapter(t, "gitlab")
	rcpProsePortWantIn(t, adapter, "git push -u $REMOTE <branch-name>",
		"glab mr create --source-branch <branch-name> --target-branch <base_branch>", "--yes")
}

func TestGitlabPortAdapterPinsApprovedShaAndMergesWithIt(t *testing.T) {
	adapter := vfpAdapter(t, "gitlab")
	rcpProsePortWantIn(t, adapter, `APPROVED_SHA=$(glab mr view <mr-iid> --output json | jq -r '.sha')`, `--sha "$APPROVED_SHA"`)
}

func TestGitlabPortAdapterRemovesSourceBranchOnlyForFeatureHeads(t *testing.T) {
	adapter := vfpAdapter(t, "gitlab")
	var feature, protected []string
	for _, ln := range vfpActiveLines(adapter) {
		if !strings.HasPrefix(ln, "glab mr merge") {
			continue
		}
		if strings.Contains(ln, "--remove-source-branch") {
			feature = append(feature, ln)
		} else {
			protected = append(protected, ln)
		}
	}
	if len(feature) == 0 {
		t.Error("the feature-head merge must pass --remove-source-branch")
	}
	if len(protected) == 0 {
		t.Error("the protected-head merge line must omit --remove-source-branch")
	}
}

func TestGitlabPortAdapterResolvesGuardedRemoteAndParsesGroup(t *testing.T) {
	adapter := vfpAdapter(t, "gitlab")
	rcpProsePortWantIn(t, adapter, `REMOTE=$(git remote | grep -E '^(origin|gitlab|upstream)$' | head -1)`,
		`[ -n "$REMOTE" ] || REMOTE="origin"`, "first path segment")
}

func TestGitlabPortAdapterMergeCommitFromMergeOrSquashSha(t *testing.T) {
	adapter := vfpAdapter(t, "gitlab")
	rcpProsePortWantIn(t, adapter, `.merge_commit_sha // .squash_commit_sha`)
}

func TestGitlabPortAdapterDoesNotAutoMergeOrUseFill(t *testing.T) {
	adapter := vfpAdapter(t, "gitlab")
	rcpProsePortWantNotIn(t, strings.ToLower(adapter), "auto-merge", "--fill")
}

func TestGitlabPortAdapterExplainsAutoSwitchHasNoEffect(t *testing.T) {
	adapter := vfpAdapter(t, "gitlab")
	rcpProsePortWantIn(t, adapter, "auto_switch_account` has no effect")
}
