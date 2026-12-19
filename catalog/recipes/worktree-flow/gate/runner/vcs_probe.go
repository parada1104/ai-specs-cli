package runner

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ai-specs.dev/worktree-gate/shared"
)

// vcsMergeProbe queries a VCS host CLI (read-only) for merge commits bound to
// a branch's exact head SHA. Missing, failing, or unauthenticated CLIs fail
// open by returning nil so cleanup preserves the candidate instead of guessing.
type vcsMergeProbe interface {
	provider() string
	mergeCommits(repoRoot, branch, sha string) []string
}

type ghMergeProbe struct{}

func (ghMergeProbe) provider() string { return "github" }

func (ghMergeProbe) mergeCommits(repoRoot, branch, sha string) []string {
	cmd := exec.Command("gh", "pr", "list", "--head", branch, "--state", "all", "--json", "headRefOid,mergeCommit")
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return nil
	}
	var prs []ghPRRecord
	if err := json.Unmarshal(output, &prs); err != nil {
		return nil
	}
	var oids []string
	for _, pr := range prs {
		if pr.MergeCommit == nil || pr.MergeCommit.OID == "" {
			continue
		}
		if pr.HeadRefOID == "" || pr.HeadRefOID != sha {
			continue
		}
		oids = append(oids, pr.MergeCommit.OID)
	}
	return oids
}

type glabMRRecord struct {
	SourceBranch    string `json:"source_branch"`
	TargetBranch    string `json:"target_branch"`
	SHA             string `json:"sha"`
	MergeCommitSHA  string `json:"merge_commit_sha"`
	SquashCommitSHA string `json:"squash_commit_sha"`
	WebURL          string `json:"web_url"`
}

type glabMergeProbe struct{}

func (glabMergeProbe) provider() string { return "gitlab" }

func (glabMergeProbe) mergeCommits(repoRoot, branch, sha string) []string {
	var mrs []glabMRRecord
	cmd := exec.Command("glab", "mr", "list", "--merged", "--source-branch", branch, "--output", "json")
	cmd.Dir = repoRoot
	if output, err := cmd.Output(); err == nil {
		if err := json.Unmarshal(output, &mrs); err != nil {
			return nil
		}
	} else {
		// Proxies that reject %2F in URL paths break `glab mr list` (often 404);
		// fall back to resolving the numeric project ID via `glab api`.
		var ok bool
		if mrs, ok = glabAPIMergeRequests(repoRoot, "merged", branch); !ok {
			return nil
		}
	}
	var oids []string
	for _, mr := range mrs {
		if mr.SourceBranch != "" && mr.SourceBranch != branch {
			continue
		}
		if mr.SHA == "" || mr.SHA != sha {
			continue
		}
		if mr.MergeCommitSHA != "" {
			oids = append(oids, mr.MergeCommitSHA)
		}
		if mr.SquashCommitSHA != "" && mr.SquashCommitSHA != mr.MergeCommitSHA {
			oids = append(oids, mr.SquashCommitSHA)
		}
	}
	return oids
}

func parseGitLabProjectPath(remoteURL string) (projectPath, repoName string) {
	raw := strings.TrimSpace(remoteURL)
	if raw == "" {
		return "", ""
	}
	var p string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return "", ""
		}
		p = u.Path
	} else if idx := strings.Index(raw, ":"); idx >= 0 && !strings.Contains(raw[:idx], "/") {
		// SCP-like SSH form: git@host:group/sub/repo.git
		p = raw[idx+1:]
	} else {
		return "", ""
	}
	p = strings.Trim(strings.TrimSuffix(strings.TrimSpace(p), ".git"), "/")
	if p == "" {
		return "", ""
	}
	parts := strings.Split(p, "/")
	if len(parts) < 2 {
		return "", ""
	}
	for _, seg := range parts {
		if seg == "" {
			return "", ""
		}
	}
	return p, parts[len(parts)-1]
}

func glabResolveProjectID(repoRoot string) (int, bool) {
	remoteURL := strings.TrimSpace(git(repoRoot, "remote", "get-url", "origin"))
	projectPath, repoName := parseGitLabProjectPath(remoteURL)
	if projectPath == "" || repoName == "" {
		return 0, false
	}
	endpoint := "projects?search=" + url.QueryEscape(repoName) + "&simple=true&per_page=100"
	cmd := exec.Command("glab", "api", endpoint)
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err != nil {
		return 0, false
	}
	var projects []struct {
		ID                int    `json:"id"`
		PathWithNamespace string `json:"path_with_namespace"`
	}
	if err := json.Unmarshal(out, &projects); err != nil {
		return 0, false
	}
	for _, proj := range projects {
		if proj.ID > 0 && strings.EqualFold(strings.Trim(proj.PathWithNamespace, "/"), projectPath) {
			return proj.ID, true
		}
	}
	return 0, false
}

func glabAPIMergeRequests(repoRoot, state, branch string) ([]glabMRRecord, bool) {
	id, ok := glabResolveProjectID(repoRoot)
	if !ok {
		return nil, false
	}
	endpoint := fmt.Sprintf("projects/%d/merge_requests?state=%s&per_page=100",
		id, url.QueryEscape(state))
	if strings.Contains(branch, "/") {
		// Avoid %2F in the query string as well; filter mr.SourceBranch locally.
		endpoint += "&order_by=updated_at&sort=desc"
	} else {
		endpoint += "&source_branch=" + url.QueryEscape(branch)
	}
	cmd := exec.Command("glab", "api", endpoint)
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	var mrs []glabMRRecord
	if err := json.Unmarshal(out, &mrs); err != nil {
		return nil, false
	}
	return mrs, true
}

type bbPRView struct {
	SourceBranch string
	HeadSHA      string
	DestBranch   string
	MergeSHA     string
	URL          string
}

type bbMergeProbe struct{}

func (bbMergeProbe) provider() string { return "bitbucket" }

func (bbMergeProbe) mergeCommits(repoRoot, branch, sha string) []string {
	cmd := exec.Command("bb", "pr", "list", "--state", "MERGED", "--source", branch, "--json")
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return nil
	}
	records, ok := parseBBPRList(output)
	if !ok {
		return nil
	}
	var oids []string
	for _, pr := range records {
		if pr.SourceBranch != "" && pr.SourceBranch != branch {
			continue
		}
		if pr.HeadSHA == "" || pr.HeadSHA != sha {
			continue
		}
		if pr.MergeSHA != "" {
			oids = append(oids, pr.MergeSHA)
		}
	}
	return oids
}

func parseBBPRList(raw []byte) ([]bbPRView, bool) {
	var list []map[string]any
	if err := json.Unmarshal(raw, &list); err != nil {
		var wrapped struct {
			PullRequests []map[string]any `json:"pullRequests"`
			Values       []map[string]any `json:"values"`
		}
		if err2 := json.Unmarshal(raw, &wrapped); err2 != nil {
			return nil, false
		}
		switch {
		case wrapped.PullRequests != nil:
			list = wrapped.PullRequests
		case wrapped.Values != nil:
			list = wrapped.Values
		default:
			return nil, false
		}
	}
	out := make([]bbPRView, 0, len(list))
	for _, item := range list {
		out = append(out, decodeBBPRMap(item))
	}
	return out, true
}

func decodeBBPRMap(m map[string]any) bbPRView {
	var v bbPRView
	// Source branch & head commit (nested Bitbucket API shape or flat @pilatos/bitbucket-cli shape).
	if src, ok := m["source"].(map[string]any); ok {
		if br, ok := src["branch"].(map[string]any); ok {
			v.SourceBranch = firstNonEmptyString(br["name"])
		}
		if commit, ok := src["commit"].(map[string]any); ok {
			v.HeadSHA = firstNonEmptyString(commit["hash"], commit["sha"])
		}
	}
	if v.SourceBranch == "" {
		v.SourceBranch = firstNonEmptyString(m["source_branch"], m["sourceBranch"], m["from_branch"])
	}
	if v.HeadSHA == "" {
		v.HeadSHA = firstNonEmptyString(m["head_sha"], m["source_commit"], m["head_commit"], m["sha"])
	}
	// Destination branch.
	if dst, ok := m["destination"].(map[string]any); ok {
		if br, ok := dst["branch"].(map[string]any); ok {
			v.DestBranch = firstNonEmptyString(br["name"])
		}
	}
	if v.DestBranch == "" {
		v.DestBranch = firstNonEmptyString(m["destination_branch"], m["destinationBranch"], m["to_branch"], m["base_branch"])
	}
	// Merge commit.
	switch mc := m["merge_commit"].(type) {
	case string:
		v.MergeSHA = strings.TrimSpace(mc)
	case map[string]any:
		v.MergeSHA = firstNonEmptyString(mc["hash"], mc["sha"], mc["oid"])
	}
	if v.MergeSHA == "" {
		v.MergeSHA = firstNonEmptyString(m["merge_commit_sha"], m["mergeCommitSha"])
	}
	// URL.
	if links, ok := m["links"].(map[string]any); ok {
		if html, ok := links["html"].(map[string]any); ok {
			v.URL = firstNonEmptyString(html["href"])
		}
	}
	if v.URL == "" {
		v.URL = firstNonEmptyString(m["url"], m["web_url"], m["html_url"])
	}
	return v
}

func firstNonEmptyString(vals ...any) string {
	for _, val := range vals {
		if s, ok := val.(string); ok {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func newVCSMergeProbe(provider string) vcsMergeProbe {
	switch normalizeVCSProvider(provider) {
	case "gitlab":
		return glabMergeProbe{}
	case "bitbucket":
		return bbMergeProbe{}
	default:
		return ghMergeProbe{}
	}
}

func normalizeVCSProvider(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "github", "gh":
		return "github"
	case "gitlab", "glab":
		return "gitlab"
	case "bitbucket", "bb":
		return "bitbucket"
	default:
		return ""
	}
}

// detectVCSProvider picks github, gitlab, or bitbucket from an explicit hint,
// the project manifest's vcs-flow config, or the origin remote URL. Falls back
// to "github" when none matches so legacy gh-based environments keep working.
func detectVCSProvider(repoRoot, hint string) string {
	if p := normalizeVCSProvider(hint); p != "" {
		return p
	}
	if p := vcsProviderFromManifest(repoRoot); p != "" {
		return p
	}
	if p := vcsProviderFromOrigin(repoRoot); p != "" {
		return p
	}
	return "github"
}

func vcsProviderFromManifest(repoRoot string) string {
	path := filepath.Join(repoRoot, "ai-specs", "ai-specs.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	tbl, err := shared.Parse(data)
	if err != nil {
		return ""
	}
	recipes, ok := tbl.Table("recipes")
	if !ok || recipes == nil {
		return ""
	}
	for _, id := range []string{"vcs-flow", "git-pr-flow"} {
		entry, ok := recipes.Table(id)
		if !ok || entry == nil {
			continue
		}
		cfg, ok := entry.Table("config")
		if !ok || cfg == nil {
			continue
		}
		if raw, ok := cfg.String("provider"); ok {
			if p := normalizeVCSProvider(raw); p != "" {
				return p
			}
		}
	}
	return ""
}

func vcsProviderFromOrigin(repoRoot string) string {
	url := strings.ToLower(strings.TrimSpace(git(repoRoot, "remote", "get-url", "origin")))
	switch {
	case strings.Contains(url, "gitlab"):
		return "gitlab"
	case strings.Contains(url, "bitbucket"):
		return "bitbucket"
	case strings.Contains(url, "github"):
		return "github"
	}
	return ""
}

func vcsMergeCommitsCleanup(repoRoot, providerHint, branch, sha string) []string {
	return newVCSMergeProbe(detectVCSProvider(repoRoot, providerHint)).mergeCommits(repoRoot, branch, sha)
}

// DeliveryProbeResult is the read-only PR/MR snapshot collected by
// InspectDelivery for `ai-specs delivery sync`.
type DeliveryProbeResult struct {
	Provider        string
	PRURL           string
	BaseBranch      string
	ApprovedHeadSHA string
	MergedSHA       string
}

// InspectDelivery queries the VCS host CLI (read-only) for the PR/MR associated
// with branch using providerHint, manifest config, or the origin remote URL.
func InspectDelivery(repoRoot, providerHint, branch string) (DeliveryProbeResult, bool) {
	provider := detectVCSProvider(repoRoot, providerHint)
	switch provider {
	case "gitlab":
		return inspectGitLabDelivery(repoRoot, branch)
	case "bitbucket":
		return inspectBitbucketDelivery(repoRoot, branch)
	default:
		return inspectGitHubDelivery(repoRoot, branch)
	}
}

func inspectGitHubDelivery(repoRoot, branch string) (DeliveryProbeResult, bool) {
	cmd := exec.Command("gh", "pr", "view", branch, "--json", "url,baseRefName,headRefOid,mergeCommit")
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err != nil {
		return DeliveryProbeResult{}, false
	}
	var pr struct {
		URL         string `json:"url"`
		BaseRefName string `json:"baseRefName"`
		HeadRefOID  string `json:"headRefOid"`
		MergeCommit *struct {
			OID string `json:"oid"`
		} `json:"mergeCommit"`
	}
	if err := json.Unmarshal(out, &pr); err != nil {
		return DeliveryProbeResult{}, false
	}
	merged := ""
	if pr.MergeCommit != nil {
		merged = strings.TrimSpace(pr.MergeCommit.OID)
	}
	res := DeliveryProbeResult{
		Provider:        "github",
		PRURL:           strings.TrimSpace(pr.URL),
		BaseBranch:      strings.TrimSpace(pr.BaseRefName),
		ApprovedHeadSHA: strings.TrimSpace(pr.HeadRefOID),
		MergedSHA:       merged,
	}
	return res, res.PRURL != "" || res.ApprovedHeadSHA != "" || res.MergedSHA != ""
}

func glabMRToDelivery(mr glabMRRecord) (DeliveryProbeResult, bool) {
	merged := strings.TrimSpace(mr.MergeCommitSHA)
	if merged == "" {
		merged = strings.TrimSpace(mr.SquashCommitSHA)
	}
	res := DeliveryProbeResult{
		Provider:        "gitlab",
		PRURL:           strings.TrimSpace(mr.WebURL),
		BaseBranch:      strings.TrimSpace(mr.TargetBranch),
		ApprovedHeadSHA: strings.TrimSpace(mr.SHA),
		MergedSHA:       merged,
	}
	return res, res.PRURL != "" || res.ApprovedHeadSHA != "" || res.MergedSHA != ""
}

func inspectGitLabDelivery(repoRoot, branch string) (DeliveryProbeResult, bool) {
	cmd := exec.Command("glab", "mr", "view", branch, "--output", "json")
	cmd.Dir = repoRoot
	if out, err := cmd.Output(); err == nil {
		var mr glabMRRecord
		if err := json.Unmarshal(out, &mr); err == nil {
			if res, ok := glabMRToDelivery(mr); ok {
				return res, true
			}
		}
	}
	// Fallback 1: glab mr view may miss merged MRs; query list filtered by source branch.
	var mrs []glabMRRecord
	listCmd := exec.Command("glab", "mr", "list", "--all", "--source-branch", branch, "--output", "json")
	listCmd.Dir = repoRoot
	if out, err := listCmd.Output(); err == nil {
		if err := json.Unmarshal(out, &mrs); err != nil {
			return DeliveryProbeResult{}, false
		}
	} else {
		// Fallback 2: proxies that reject %2F in project paths break `glab mr list`;
		// resolve the numeric project ID via `glab api`.
		var ok bool
		if mrs, ok = glabAPIMergeRequests(repoRoot, "all", branch); !ok {
			return DeliveryProbeResult{}, false
		}
	}
	for _, mr := range mrs {
		if mr.SourceBranch != "" && mr.SourceBranch != branch {
			continue
		}
		if res, ok := glabMRToDelivery(mr); ok {
			return res, true
		}
	}
	return DeliveryProbeResult{}, false
}

func inspectBitbucketDelivery(repoRoot, branch string) (DeliveryProbeResult, bool) {
	// Never pass a branch name to `bb pr view` (@pilatos/bitbucket-cli requires
	// a positive integer PR ID). Always list by --source and decode the wrapper.
	for _, state := range []string{"OPEN", "MERGED"} {
		cmd := exec.Command("bb", "pr", "list", "--source", branch, "--state", state, "--json")
		cmd.Dir = repoRoot
		out, err := cmd.Output()
		if err != nil {
			continue
		}
		records, ok := parseBBPRList(out)
		if !ok || len(records) == 0 {
			continue
		}
		for _, v := range records {
			if v.SourceBranch != "" && v.SourceBranch != branch {
				continue
			}
			res := DeliveryProbeResult{
				Provider:        "bitbucket",
				PRURL:           v.URL,
				BaseBranch:      v.DestBranch,
				ApprovedHeadSHA: v.HeadSHA,
				MergedSHA:       v.MergeSHA,
			}
			if res.PRURL != "" || res.ApprovedHeadSHA != "" || res.MergedSHA != "" {
				return res, true
			}
		}
	}
	return DeliveryProbeResult{}, false
}

// DetectVCSProvider exposes provider detection for `ai-specs delivery sync`.
func DetectVCSProvider(repoRoot, hint string) string {
	return detectVCSProvider(repoRoot, hint)
}
