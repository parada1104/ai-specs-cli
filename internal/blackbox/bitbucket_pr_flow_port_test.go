// Bitbucket adapter port tests for vcs-flow (Atlassian Remote MCP v2).
// Bitbucket uses https://mcp.atlassian.com/v2/mcp with OAuth 2.1 DCR; no bb CLI
// or @pilatos/bitbucket-cli package is required.
package blackbox

import (
	"regexp"
	"strings"
	"testing"
)

func TestBitbucketPortAdapterUsesAtlassianRemoteMCPv2(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	rcpProsePortWantIn(t, adapter,
		"https://mcp.atlassian.com/v2/mcp",
		"OAuth 2.1",
		"Server ID: **`bitbucket`**",
		"atlassianUserInfo",
		"discover",
		"executeRead",
		"executeWrite",
		"executeDestructive",
		"getAccessibleAtlassianResources",
	)
	rcpProsePortWantNotIn(t, adapter,
		"@pilatos/bitbucket-cli",
		"npm i -g",
		"brew install bb-cli",
		"PHP bb-cli",
		"command -v bb",
		"bb auth show",
		"bb auth status",
		"bb auth save",
		"bb pr create",
		"bb pr view",
		"bb pr merge",
	)
}

func TestBitbucketPortAdapterPreflightChecksWorkspaces(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	rcpProsePortWantIn(t, adapter,
		`executeRead(name="listBitbucketWorkspaces", inputs={})`,
		"values[].slug",
		"expected_owner",
	)
}

func TestBitbucketPortAdapterCreatesAndViewsPRsWithExactSHAs(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	rcpProsePortWantIn(t, adapter,
		"listBitbucketRepoPullRequests",
		"createBitbucketRepoPullRequest",
		"getBitbucketRepoPullRequest",
		"getBitbucketRepoPullRequestMergeability",
		"getBitbucketRepoPullRequestDiff",
		"listBitbucketRepoPullRequestComments",
		"addBitbucketRepoPullRequestComment",
		"updateBitbucketRepoPullRequestComment",
		"resolveBitbucketRepoPullRequestComment",
		"reopenBitbucketRepoPullRequestComment",
		"approveBitbucketRepoPullRequest",
		"requestChangesOnBitbucketRepoPullRequest",
		"mergeBitbucketRepoPullRequest",
		"source.commit.hash",
		"merge_commit.hash",
		"links.html.href",
		"responseFields",
		"prId",
		"never `pullRequestId`",
		"blocking: true",
		"closeSourceBranch: false",
	)
}

func TestBitbucketPortAdapterGuardsRemoteAndParsesWorkspaceOwner(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	rcpProsePortWantIn(t, adapter,
		`REMOTE=$(git remote | grep -E '^(origin|bitbucket|upstream)$' | head -1)`,
		`[ -n "$REMOTE" ] || REMOTE="origin"`,
		"workspace segment",
	)
}

func TestBitbucketPortAdapterKeepsProtectedHeadsAndDeliveryRecord(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	rcpProsePortWantIn(t, adapter,
		"Keep `closeSourceBranch: false`",
		"Never delete a protected head",
		"ai-specs delivery record",
		"ai-specs worktree-cleanup",
	)
	rcpProsePortWantNotIn(t, strings.Join(vfpActiveLines(adapter), "\n"), "--close-source-branch")
}

func TestBitbucketPortAdapterHasNoPhpIdentityGuard(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	if regexp.MustCompile(`(?i)PHP`).MatchString(adapter) {
		t.Errorf("bitbucket adapter must not reference PHP bb-cli:\n%s", adapter)
	}
}
