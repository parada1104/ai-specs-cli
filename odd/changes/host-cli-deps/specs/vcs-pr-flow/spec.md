## MODIFIED Requirements

### Requirement: Read-only VCS merge probes and delivery sync (`item:248` S4)

Cleanup merge detection queries a provider-dispatched read-only `vcsMergeProbe` supporting
`github` (`gh`) and `gitlab` (`glab`) with exact head-SHA matching and
fail-open behavior when a CLI is absent or fails. `ai-specs delivery sync` probes the
configured VCS CLI read-only and upserts `pr_url`, `provider`, `base_branch`,
`approved_head_sha`, `merged_sha`, and `tracker_item_id` (explicit `--tracker-item` or
auto-resolved from the branch's unique open tracker row) into `state.json -> .delivery`.
Bitbucket has no CLI and is never probed: its evidence is the delivery record written from
its MCP. When the host cannot be asked (CLI missing, no login, Bitbucket), `delivery sync`
MUST exit 1 and cleanup MUST keep the branch, both naming the cause and the next command:
`ai-specs deps install`, `gh|glab auth login`, or `ai-specs delivery record` with the values to fill.
`adapters/gitlab.md` MUST NOT pass `--remove-source-branch` on `glab mr merge`,
`adapters/bitbucket.md` MUST use Atlassian Remote MCP v2 (`listBitbucketWorkspaces`, no `bb` CLI required), and `adapters/github.md` MUST document
that `tracker-card-gate` is always advisory (exit `0`).

#### Scenario: Bitbucket delivery sync names the way out
- GIVEN the provider is `bitbucket`
- WHEN `ai-specs delivery sync` runs
- THEN it exits 1, runs no CLI and prints the `ai-specs delivery record` command to run with values from the bitbucket MCP

#### Scenario: Cleanup explains a kept Bitbucket branch once
- GIVEN two unmerged-looking branches of a Bitbucket repository
- WHEN `ai-specs worktree-cleanup` runs
- THEN both are kept and the hint about `ai-specs delivery record` is printed once
