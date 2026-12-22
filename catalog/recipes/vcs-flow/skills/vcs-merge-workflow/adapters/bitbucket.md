# Adapter: Bitbucket (`provider = "bitbucket"`)

Transport: Atlassian's official Remote MCP v2 (`https://mcp.atlassian.com/v2/mcp`)
over HTTP with **OAuth 2.1 Dynamic Client Registration (DCR)** — no API keys,
passwords, `client_secret`, or CLI required. Read the shared preflight and
the shared remote owner check in `../SKILL.md` first.

Server ID: **`bitbucket`**. On first use, your runtime opens a browser login
where you authorize access to your Bitbucket Cloud workspace.

## Meta-tools and operations

The `bitbucket` MCP server exposes these meta-tools:

- `atlassianUserInfo`
- `discover`
- `executeRead`
- `executeWrite`
- `executeDestructive`
- `getAccessibleAtlassianResources`

Always call the exact operation names listed below, or call `discover` first.
Never invent operation names or guess parameter names.

| Step | Call |
|------|------|
| Auth / workspaces | `executeRead(name="listBitbucketWorkspaces", inputs={})` |
| List PRs | `executeRead(name="listBitbucketRepoPullRequests", inputs={ workspaceId, repoId, state: "OPEN"\|"MERGED"\|"DECLINED", q?, pagelen? })` |
| Create PR | `executeWrite(name="createBitbucketRepoPullRequest", inputs={ workspaceId, repoId, title, sourceBranch, targetBranch, description, closeSourceBranch: false })` |
| View PR & SHAs | `executeRead(name="getBitbucketRepoPullRequest", inputs={ workspaceId, repoId, prId }, responseFields=["id","state","source.branch.name","source.commit.hash","merge_commit.hash","links.html.href"])` |
| Mergeability | `executeRead(name="getBitbucketRepoPullRequestMergeability", inputs={ workspaceId, repoId, prId })` |
| Read diff | `executeRead(name="getBitbucketRepoPullRequestDiff", inputs={ workspaceId, repoId, prId })` |
| List comments | `executeRead(name="listBitbucketRepoPullRequestComments", inputs={ workspaceId, repoId, prId })` |
| Add comment | `executeWrite(name="addBitbucketRepoPullRequestComment", inputs={ workspaceId, repoId, prId, content, parentCommentId?, inlinePath?, inlineToLine?, inlineFromLine? })` |
| Update comment | `executeWrite(name="updateBitbucketRepoPullRequestComment", inputs={ workspaceId, repoId, prId, commentId, content })` |
| Resolve / reopen comment | `executeWrite(name="resolveBitbucketRepoPullRequestComment", ...)` / `executeWrite(name="reopenBitbucketRepoPullRequestComment", ...)` |
| Approve / request changes | `executeWrite(name="approveBitbucketRepoPullRequest", ...)` / `executeWrite(name="requestChangesOnBitbucketRepoPullRequest", ...)` |
| Merge PR | `executeDestructive(name="mergeBitbucketRepoPullRequest", inputs={ workspaceId, repoId, prId, mergeStrategy: "squash"\|..., closeSourceBranch: false, message? })` |

> **Parameter type rule:** `prId` MUST be a numeric integer (always `prId`, never `pullRequestId`).

## Preflight

No CLI check is required. Before pushing:

1. Call `executeRead(name="listBitbucketWorkspaces", inputs={})` via the
   `bitbucket` MCP server.
2. If the call fails with an auth error or the `bitbucket` MCP server is not
   connected → **Blocker**: complete the OAuth 2.1 browser login for the
   `bitbucket` MCP server (`https://mcp.atlassian.com/v2/mcp`) and retry.
3. Extract `values[].slug` from the response.
4. Resolve `$REMOTE` and parse `<workspace>` and `<repo>` below.
5. Verify `<workspace>` appears in the accessible workspace slugs. If it does
   not → **Blocker**: the authenticated Atlassian account cannot access
   workspace `<workspace>`. Re-authorize the MCP server with an account that
   has access to that workspace and retry.
6. When `expected_owner` is set, the shared remote owner check compares
   `<workspace>` with `expected_owner`; a mismatch blocks, and
   `auto_switch_account` has no effect (OAuth account switching is done in the
   browser session).

## Remote and owner parsing

```bash
REMOTE=$(git remote | grep -E '^(origin|bitbucket|upstream)$' | head -1)
[ -n "$REMOTE" ] || REMOTE=$(git remote | head -1)
[ -n "$REMOTE" ] || REMOTE="origin"
```

Parse the workspace segment (`workspaceId`) and repository slug (`repoId`) from
`git remote get-url "$REMOTE"` (e.g. `git@bitbucket.org:<workspace>/<repo>.git`,
`ssh://git@bitbucket.org/<workspace>/<repo>.git`,
`https://bitbucket.org/<workspace>/<repo>.git`, or
`https://<user>@bitbucket.org/<workspace>/<repo>.git`). The shared owner check
compares `<workspace>` with `expected_owner`.

## Create the PR

Resolve the PR body template (see **PR/MR Template Resolution** in `../SKILL.md`):
use `[recipes.vcs-flow.config].pr_template` if set, otherwise the materialized
`ai-specs/recipes/vcs-flow/pr-template.md`, otherwise the bundled default.

Push explicitly first:

```bash
git push -u $REMOTE <branch-name>
```

Then create the PR through the `bitbucket` MCP server:

```text
executeWrite(
  name="createBitbucketRepoPullRequest",
  inputs={
    workspaceId: "<workspace>",
    repoId: "<repo>",
    title: "<title>",
    sourceBranch: "<branch-name>",
    targetBranch: "<base_branch>",
    description: "<summary and verification>",
    closeSourceBranch: false
  }
)
```

Keep `closeSourceBranch: false` on creation so protected heads are never closed
by Bitbucket.

## Inspect, review, and comments

- List open/merged/declined PRs with `listBitbucketRepoPullRequests` (optional
  `q` filter and `pagelen`).
- Read the PR diff with `getBitbucketRepoPullRequestDiff`.
- Read comments with `listBitbucketRepoPullRequestComments`.
- Post a general, reply, or inline comment with
  `addBitbucketRepoPullRequestComment` (`content`, optional `parentCommentId`,
  `inlinePath`, `inlineToLine` / `inlineFromLine`).
- Edit, resolve, or reopen comments with `updateBitbucketRepoPullRequestComment`,
  `resolveBitbucketRepoPullRequestComment`, and
  `reopenBitbucketRepoPullRequestComment`.
- Record review state with `approveBitbucketRepoPullRequest` or
  `requestChangesOnBitbucketRepoPullRequest`.

## Approved SHA, mergeability, and merge

Read the exact PR state, source head SHA, and link through `responseFields`
(verified contract — closes the old CLI verification gap):

```text
executeRead(
  name="getBitbucketRepoPullRequest",
  inputs={
    workspaceId: "<workspace>",
    repoId: "<repo>",
    prId: <numeric-pr-id>
  },
  responseFields=[
    "id",
    "state",
    "source.branch.name",
    "source.commit.hash",
    "merge_commit.hash",
    "links.html.href"
  ]
)
```

Confirm `source.commit.hash` matches the approved local revision (`git rev-parse HEAD`)
and check mergeability before merging:

```text
executeRead(
  name="getBitbucketRepoPullRequestMergeability",
  inputs={
    workspaceId: "<workspace>",
    repoId: "<repo>",
    prId: <numeric-pr-id>
  }
)
```

Stop if any returned check reports `blocking: true`.

Once approved and unblocked, merge with the strategy the user chose:

```text
executeDestructive(
  name="mergeBitbucketRepoPullRequest",
  inputs={
    workspaceId: "<workspace>",
    repoId: "<repo>",
    prId: <numeric-pr-id>,
    mergeStrategy: "squash",
    closeSourceBranch: false,
    message: "<optional commit message>"
  }
)
```

Keep `closeSourceBranch: false` for protected heads. For feature heads, cleanup
(worktree removal, remote branch deletion + verification, local branch removal,
and base sync) is handled by `ai-specs worktree-cleanup`, whose git-based merge
proof needs no CLI. When a branch is kept as unmerged but its PR is merged, run
`git fetch`, record the full 40-character `--approved-sha` (the PR source
commit, which must be the branch tip) and `--merged-sha` (the merge commit) with
`ai-specs delivery record`, then rerun `ai-specs worktree-cleanup`.

## Merge commit (for the delivery ledger)

After creating or merging the PR, read `links.html.href`, `source.commit.hash`,
and (once merged) `merge_commit.hash` from `getBitbucketRepoPullRequest` with
`responseFields`, then record them in the delivery ledger:

```bash
# After creation:
ai-specs delivery record --root <main-repo-root> --branch <branch-name> \
  --pr-url "<links.html.href>" --provider bitbucket --base <base_branch>

# After approval:
ai-specs delivery record --root <main-repo-root> --branch <branch-name> \
  --approved-sha "<source.commit.hash>"

# After merge:
ai-specs delivery record --root <main-repo-root> --branch <branch-name> \
  --merged-sha "<merge_commit.hash>"
```

Note: `ai-specs delivery sync --root <main-repo-root> --branch <branch-name> --provider bitbucket`
queries nothing, because Bitbucket has no CLI: it prints the `delivery record`
command to run. Read the exact fields from `getBitbucketRepoPullRequest`, record
them, and run `ai-specs worktree-cleanup` after merge.

## Notes

- Keep `closeSourceBranch: false` and Bitbucket UI "Close source branch" off
  for protected heads.
- Never delete a protected head.
- Feature-head cleanup (worktree, local branch, remote branch) is done by
  `ai-specs worktree-cleanup`. The manual fallback in `../SKILL.md` is only for
  when that command is unavailable.
