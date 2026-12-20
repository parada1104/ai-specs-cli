# Linear adapter (`provider = "linear"`)

Use this adapter with the shared workflow in [`../SKILL.md`](../SKILL.md). The item
kind is a Linear **issue**, identified by its issue identifier such as `ROB-14`.

## Scope boundary (S5)

tracker-flow never migrates or copies existing Trello boards or cards to Linear. Switching
`provider` to `linear` starts fresh in Linear. The Trello board keeps its cards where
they are, and the Linear team starts with the issues it already has. Do not offer or
perform any copy or move of items between Trello and Linear.

## Prerequisites

- The Linear MCP server is Linear's official Streamable HTTP remote server:
  `https://mcp.linear.app/mcp`. No wrapper process, `npx`, or Node.js runtime is required.
- **Authentication is OAuth 2.1 DCR on first use.** The first MCP call opens the browser
  consent flow (PKCE `S256`, Dynamic Client Registration). No API key is stored in `ai-specs.env`,
  and Linear needs no key there.
- `team_key` is set in `[recipes.tracker-flow.config]`. It is the uppercase prefix of
  the team's issue identifiers (for example `ROB` for `ROB-14`).
- Use the Linear MCP tools that the server exposes for: listing teams, reading and
  creating and updating issues, listing a team's workflow states, and posting comments.
  Confirm the exact tool names with the running server before relying on them.

## Configuration

| Field | Required | Default | Description |
|---|---|---|---|
| `team_key` | Yes (`required_when provider = "linear"`) | — | Linear team key, matching `^[A-Z][A-Z0-9_]*$`. Example: `ROB`. |
| `ledger_mode` | No | `ask` | Canonical Tracker mode. Checkpoints never block. |
| `gate_mode` | No | `warn` | Deprecated compatibility only; prefer `ledger_mode`. |

`board_id`, `default_list`, `review_list` and `done_list` are Trello keys and do not
apply to Linear.

## Template

When creating or updating a Linear issue body, resolve the template in order:
1. `[recipes.tracker-flow.config].item_template` (when configured)
2. `ai-specs/recipes/tracker-flow/issue-template.md` (materialized for `provider = "linear"`)
3. Bundled `templates/linear-issue.md` (or shared `templates/card-*.md` for type-specific items)

## Workflow states

Linear issues move through the team's workflow states. The shared phase mapping uses
these state names. Each name must match a state on the team. Rename the mapping in the
project conventions if the team uses other names.

| SDD Phase | Linear state |
|---|---|
| proposal | Backlog |
| specs | Todo |
| design | Todo |
| tasks | Todo |
| apply | In Progress |
| verify | In Review |
| archive | Done |

The phase label is not a Linear concept. Track the phase through the state, and put
the phase name in a comment when the team uses no labels.

## Session bootstrap (Linear)

1. Read `team_key` from `[recipes.tracker-flow.config]`. Resolve the team through the
   MCP team listing and confirm the key matches.
2. Fetch the team's issues in the `In Progress` and `In Review` states.
3. Match on identifiers in branch names or comments (for example `ROB-14`), keywords in
   titles, or change references in comments and descriptions. Prefer the most recent
   activity.
4. Present the recommended next task, with the identifier, title, state and suggested
   action.

## Item link (Linear)

1. Look for an existing issue. Search comments for the change folder path.
2. When an issue exists, post the linking comment with the change name, the change folder
   path and the expected artifacts.
3. When none exists, create an issue in the team in its first state (`Backlog` by
   default) from a bundled template. Then post the linking comment.
4. Record the link through the CLI, using the issue identifier as `item_id`:

   ```bash
   ai-specs changes tracker --root "$PWD" --link ROB-14 --url https://linear.app/<workspace>/issue/ROB-14
   ```

The ledger accepts any non-empty `item_id`, so the identifier is stored as the item id.

## State sync (Linear)

1. Identify the linked issue and resolve its team.
2. Resolve the target state through the mapping above with the MCP workflow-state listing.
3. Move the issue to that state with the MCP issue update.
4. Post a phase-transition comment.

If the target state does not exist on the team, warn, skip the state change and continue.

## Bind payload (Linear)

After the issue exists, bind it locally. `native_type` is `issue`, and the observed
state is the opaque `provider` snapshot:

```bash
ai-specs worktree-gate --ledger --checkpoint apply-start --ledger-mode <mode> \
  --project-root <root> \
  --write '{"kind":"bind","item_id":"ROB-14","url":"https://linear.app/<workspace>/issue/ROB-14","native_type":"issue","state":"in-progress","provider":{"state":"In Progress"}}'
```

## Remote reconciliation (Linear)

Linear's reconcile mapping is declared in `[config.reconcile_providers.linear]` in
`recipe.toml` and stamped into `[recipes.tracker-flow.config.reconcile]` by
`ai-specs sync`:

- `scope_field = "team_key"`, `max_age_seconds = 900`
- `delivery` → `property = "state"`, `config_field = "default_state"` (default `In Progress`)
- `review` → `property = "state"`, `config_field = "review_state"` (default `In Review`)
- `merge` → `property = "state"`, `config_field = "done_state"` (default `Done`)

Explicit project values under `[recipes.tracker-flow.config.reconcile]` override the
recipe default. If `team_key` or the mapping is absent, reconciliation reports the
explicit non-agreeing outcome `unconfigured`.

## Availability

If the MCP server cannot authenticate or cannot reach Linear, warn once, skip Linear calls
for the rest of the session and log to `.recipe/tracker-flow/warnings.log`. Do not
invent a Trello fallback, and never copy items to another provider.
