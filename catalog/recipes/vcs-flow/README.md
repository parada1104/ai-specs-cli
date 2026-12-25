# VCS Flow

**Unified pull request (PR) / merge request (MR) and merge flow for feature branches**
on GitHub, GitLab or Bitbucket. One recipe replaces `git-pr-flow`, `gitlab-mr-flow`
and `bitbucket-pr-flow`: the `provider` config key selects the host.

## What it provides

- **Skill** `vcs-merge-workflow` (bundled) — the shared push, PR/MR, approval-gated
  merge and worktree/branch cleanup workflow.
- **Adapters** `skills/vcs-merge-workflow/adapters/{github,gitlab,bitbucket}.md` — the
  command table, auth preflight, remote owner parsing and merge commands for each host.
- **Command** `/pr-create` — thin agent-facing command; stops after opening the PR/MR.
- **User files** (provider-specific PR/MR templates) — materialized into `ai-specs/recipes/vcs-flow/` and tracked by Git so projects can customize them:
  - `github`: `ai-specs/recipes/vcs-flow/pr-template.md` (from `templates/github-pr.md`)
  - `gitlab`: `ai-specs/recipes/vcs-flow/mr-template.md` (from `templates/gitlab-mr.md`)
  - `bitbucket`: `ai-specs/recipes/vcs-flow/pr-template.md` (from `templates/bitbucket-pr.md`)

## Capability

Declares the `vcs-pr-flow` capability. Bind this recipe as the project's VCS host:

```toml
[[bindings]]
capability = "vcs-pr-flow"
recipe = "vcs-flow"
```

## Enable in `ai-specs.toml`

```toml
[recipes.vcs-flow]
enabled = true
version = "1.0.0"

[recipes.vcs-flow.config]
provider = "github"
base_branch = "main"
expected_owner = ""
auto_switch_account = false
pr_template = ""
```

Run `ai-specs sync` to materialize the bundled skill (with its adapters), `/pr-create`,
and this doc.

## Config

| Key                   | Required | Type    | Default  | Description |
| --------------------- | -------- | ------- | -------- | ----------- |
| `provider`            | no       | enum    | `github` | `github` (gh), `gitlab` (glab + jq) or `bitbucket` (Atlassian Remote MCP v2 over HTTP with OAuth 2.1). |
| `base_branch`         | no       | string  | `main`   | Base branch the PR/MR targets. |
| `expected_owner`      | no       | string  | `""`     | Account or owner (GitHub user/org, GitLab group, Bitbucket workspace) the remote should belong to; activates the auth and owner checks when set. |
| `auto_switch_account` | no       | boolean | `false`  | GitHub only: auto-switch the gh account on mismatch (requires gh ≥ 2.40.0). GitLab and Bitbucket block on a mismatch instead. |
| `pr_template`         | no       | string  | `""`     | Optional path strictly inside the project root (relative or absolute) to a custom PR/MR body template (e.g. `.github/PULL_REQUEST_TEMPLATE.md` or `.gitlab/merge_request_templates/Default.md`). |

## PR/MR templates

Template resolution follows a 3-step precedence:

1. Explicit `[recipes.vcs-flow.config].pr_template` (validated by `ai-specs doctor`: `OK` when it resolves to an existing regular file strictly inside the project root; `WARN` if missing, non-regular, or escaping the repo root).
2. Materialized project user file: `ai-specs/recipes/vcs-flow/pr-template.md` (GitHub/Bitbucket) or `ai-specs/recipes/vcs-flow/mr-template.md` (GitLab).
3. Bundled recipe default template under `catalog/recipes/vcs-flow/templates/`.

Inspect or reset materialized templates via the CLI:

```bash
ai-specs recipe files vcs-flow
ai-specs recipe files --reset vcs-flow
```

`--reset` backs up any user-modified or divergent file to the project cache before restoring the catalog default. On a `provider` switch, unmodified inactive templates are pruned cleanly while user-modified templates are preserved with a notice.

## Prerequisites

`git` ≥ 2.31.0 is always required, plus only the CLI or MCP of the selected `provider`:

- `github`: **`gh`** ≥ 2.40.0 installed and authenticated (`gh auth status`).
- `gitlab`: **`glab`** ≥ 1.37.0 installed and authenticated (`glab auth status`), and **`jq`**.
- `bitbucket`: Atlassian's official Remote MCP v2 (`https://mcp.atlassian.com/v2/mcp`),
  provisioned automatically as the `bitbucket` HTTP MCP server with OAuth 2.1
  Dynamic Client Registration (no API keys, passwords, `client_secret`, or CLI
  required; browser login on first use).

`ai-specs doctor` checks only the CLI of the configured provider (`bitbucket` requires no CLI).
For `bitbucket`, `ai-specs delivery sync` queries nothing: record the PR with
`ai-specs delivery record` using what the MCP reports.

## Long-lived branches

Protected heads (`main`, `master`, `development`, `staging`, plus configured
`base_branch` / `integration_branch`) are **not** deleted after merge. Feature heads are
deleted by the verified cleanup step (`ai-specs worktree-cleanup`). Prefer
`release/vX.Y.Z` → `main` for releases, not `development` as the PR/MR source.

## Delivery record

The flow records its evidence in the change ledger's delivery section with
`ai-specs delivery record` (PR/MR URL, provider, base branch, approved head SHA,
merged commit SHA) and reads it back with `ai-specs delivery show`.

## Migrating from the old recipe ids

`git-pr-flow`, `gitlab-mr-flow` and `bitbucket-pr-flow` are removed. Sync migrates
an existing `[recipes.<old-id>]` entry to `[recipes.vcs-flow]` with `provider` set to
the old host, keeping `base_branch` and `expected_owner`.

## Safety note

Never push, create, or merge a PR/MR without explicit user instruction. Feature work goes
through a PR/MR — never a local `git merge`.
