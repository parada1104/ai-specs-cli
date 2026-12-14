// Bitbucket adapter port tests for vcs-flow (ROB-6, S5/S7, issue #321). The
// Bitbucket CLI is `@pilatos/bitbucket-cli` only: the PHP `bb-cli` pins of the
// retired bitbucket-pr-flow recipe are flipped here, not preserved.
package blackbox

import (
	"regexp"
	"strings"
	"testing"
)

func TestBitbucketPortAdapterInstallsPilatosPackageAndRejectsOtherBinaries(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	rcpProsePortWantIn(t, adapter, "npm i -g @pilatos/bitbucket-cli", "bare semver", "not `@pilatos/bitbucket-cli`")
	rcpProsePortWantNotIn(t, adapter, "brew install bb-cli", "PHP bb-cli", "not PHP")
}

func TestBitbucketPortAdapterAuthIsBbAuthStatus(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	rcpProsePortWantIn(t, adapter, "bb auth status")
	rcpProsePortWantNotIn(t, adapter, "bb auth show", "bb auth save")
}

func TestBitbucketPortAdapterCreatesPrWithPilatosFlags(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	rcpProsePortWantIn(t, adapter, "bb pr create --source", "--destination", "--title", "--body")
	for _, ln := range vfpActiveLines(adapter) {
		if strings.HasPrefix(ln, "bb pr create") {
			for _, forbidden := range []string{"--base", "--description"} {
				if strings.Contains(ln, forbidden) {
					t.Errorf("executable bb pr create must not use PHP flag %s: %q", forbidden, ln)
				}
			}
		}
	}
}

func TestBitbucketPortAdapterViewsJsonAndManagesComments(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	rcpProsePortWantIn(t, adapter, "bb pr view <pr-id> --json", "bb pr comments add", "reply", "resolve")
	rcpProsePortWantNotIn(t, adapter, "bb pr view <pr-id> --jq")
}

func TestBitbucketPortAdapterMergesWithSquashStrategy(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	rcpProsePortWantIn(t, adapter, "bb pr merge <pr-id> --strategy squash")
	for _, ln := range vfpActiveLines(adapter) {
		if strings.HasPrefix(ln, "bb pr merge") {
			rcpProsePortWantNotIn(t, ln, "--close-source-branch")
		}
	}
}

func TestBitbucketPortAdapterStatesOpenGapForApprovedSha(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	lowered := strings.ToLower(adapter)
	if !strings.Contains(lowered, "open verification gap") {
		t.Error("the approved head SHA is unverified for bb and must be labeled an open verification gap")
	}
	if !strings.Contains(adapter, "Do not guess field names") {
		t.Error("the adapter must refuse to guess the bb JSON field names")
	}
}

func TestBitbucketPortAdapterGuardsRemoteAndParsesWorkspaceOwner(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	rcpProsePortWantIn(t, adapter, `REMOTE=$(git remote | grep -E '^(origin|bitbucket|upstream)$' | head -1)`,
		`[ -n "$REMOTE" ] || REMOTE="origin"`, "workspace segment")
}

func TestBitbucketPortAdapterKeepsProtectedHeadsAndNoSourceBranchFlag(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	rcpProsePortWantIn(t, adapter, "Keep Bitbucket UI \"Close source branch\" off for protected heads", "Never delete a protected head")
	rcpProsePortWantNotIn(t, strings.Join(vfpActiveLines(adapter), "\n"), "--close-source-branch")
}

// The bitbucket skill must not fall back to the PHP `bb` identity guard.
func TestBitbucketPortAdapterHasNoPhpIdentityGuard(t *testing.T) {
	adapter := vfpAdapter(t, "bitbucket")
	if regexp.MustCompile(`(?i)PHP`).MatchString(adapter) {
		t.Errorf("bitbucket adapter must not reference PHP bb-cli:\n%s", adapter)
	}
}
