# Jira adapter (`provider = "jira"`)

Use this adapter with the shared workflow in [`../SKILL.md`](../SKILL.md). The item
kind is a Jira **issue**, identified by its issue key such as `PROJ-123`.

## Scope boundary (S5)

tracker-flow never migrates or copies existing boards, cards, or issues between
providers. Switching `provider` to `jira` starts fresh in Jira. Previous trackers keep
their items where they are. Do not offer or perform any copy or move of items between
providers.

## Prerequisites

- The Jira MCP server is Atlassian's official Remote MCP v2:
  `https://mcp.atlassian.com/v2/mcp` (Streamable HTTP, **OAuth 2.1 DCR**).
  No static API token is stored in `ai-specs.env`, and no `npx` or Node.js runtime is
  required.
- When `vcs-flow` (`provider = "bitbucket"`) is also enabled in the same project, both
  recipes use Atlassian Remote MCP v2 under distinct server IDs (`bitbucket` and `jira`)
  with zero collision across all supported runtimes.
- `project_key` is set in `[recipes.tracker-flow.config]`. It is the uppercase prefix of
  the project's issue keys (for example `PROJ` for `PROJ-123`).
- Confirm the exact Jira tool names exposed by the running MCP server before relying on
  them (search/read issue, create/update issue, list transitions, transition issue, add
  comment).

## Configuration

| Field | Required | Default | Description |
|---|---|---|---|
| `project_key` | Yes (`required_when provider = "jira"`) | — | Jira project key, matching `^[A-Z][A-Z0-9_]*$`. Example: `PROJ`. |
| `jira_default_status` | No | `In Progress` | Workflow status when an issue is actively being worked on. |
| `jira_review_status` | No | `In Review` | Workflow status an issue must reach when the `review` lifecycle event reconciles. |
| `jira_done_status` | No | `Done` | Workflow status an issue must reach when the `merge` lifecycle event reconciles. |
| `item_template` | No | `""` | Optional custom template path strictly inside the project root; falls back to `ai-specs/recipes/tracker-flow/issue-template.md`, then the bundled default. |
| `ledger_mode` | No | `ask` | Canonical Tracker mode. Checkpoints never block. |
| `gate_mode` | No | `warn` | Deprecated compatibility only; prefer `ledger_mode`. |

`board_id`, `team_key`, `project`, and Trello list keys do not apply to Jira.

## Template

When creating or updating a Jira issue body, resolve the template in order:
1. `[recipes.tracker-flow.config].item_template` (when configured)
2. `ai-specs/recipes/tracker-flow/issue-template.md` (materialized for `provider = "jira"`)
3. Bundled `templates/jira-issue.md` (or shared `templates/card-*.md` for type-specific items)

## Workflow statuses

| SDD Phase | Jira status |
|---|---|
| proposal | Backlog |
| specs | To Do |
| design | To Do |
| tasks | To Do |
| apply | `jira_default_status` (default `In Progress`) |
| verify | `jira_review_status` (default `In Review`) |
| archive | `jira_done_status` (default `Done`) |

Status names must match the project's workflow. Read available transitions from the
server before transitioning an issue.

## Session bootstrap (Jira)

1. Read `project_key` from `[recipes.tracker-flow.config]`. Verify the project is
   accessible via the `jira` MCP server.
2. Fetch open issues in the project matching `jira_default_status` and
   `jira_review_status`.
3. Match on issue keys in branch names or comments (for example `PROJ-123`), keywords
   in summaries, or change references in comments/descriptions.
4. Present the recommended next task with issue key, summary, status, and suggested
   action.

## Item link (Jira)

1. Look for an existing issue referencing the change folder path.
2. If found, post the linking comment with the change name, folder path, and expected
   artifacts.
3. If none exists, create an issue in `project_key` using the resolved template and post
   the linking comment.
4. Record the link through the CLI using the Jira issue key as `item_id`:

   ```bash
   ai-specs changes tracker --root "$PWD" --link PROJ-123 --url https://<site>.atlassian.net/browse/PROJ-123
   ```

## State sync (Jira)

1. Identify the linked issue and read its available workflow transitions.
2. Resolve the target status from the mapping above.
3. Execute the transition and post a phase-transition comment.

If the target status is unreachable or missing, warn, skip the transition, and log to
`.recipe/tracker-flow/warnings.log`.

## Bind payload (Jira)

After the issue exists, bind it locally with `native_type` set to `issue`:

```bash
ai-specs worktree-gate --ledger --checkpoint apply-start --ledger-mode <mode> \
  --project-root <root> \
  --write '{"kind":"bind","item_id":"PROJ-123","url":"https://<site>.atlassian.net/browse/PROJ-123","native_type":"issue","state":"in-progress","provider":{"status":"In Progress"}}'
```

## Remote reconciliation (Jira)

Jira's reconcile mapping is declared in `[config.reconcile_providers.jira]` in
`recipe.toml` and stamped into `[recipes.tracker-flow.config.reconcile]` by
`ai-specs sync`:

- `scope_field = "project_key"`, `max_age_seconds = 900`
- `delivery` → `property = "status"`, `config_field = "jira_default_status"` (default `In Progress`)
- `review` → `property = "status"`, `config_field = "jira_review_status"` (default `In Review`)
- `merge` → `property = "status"`, `config_field = "jira_done_status"` (default `Done`)

Explicit project values under `[recipes.tracker-flow.config.reconcile]` override the
recipe default. If `project_key` or the mapping is absent, reconciliation reports
`unconfigured`.

## Availability

If the `jira` MCP server cannot authenticate or reach Atlassian Cloud, warn once, skip
Jira calls for the rest of the session, and log to `.recipe/tracker-flow/warnings.log`.
Do not invent a fallback provider or copy items anywhere.
