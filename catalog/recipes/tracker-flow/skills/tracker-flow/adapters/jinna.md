# jinna adapter (`provider = "jinna"`)

Use this adapter with the shared workflow in [`../SKILL.md`](../SKILL.md). The item
kind is an OpenProject **work package**. This adapter covers the former `jinna-tracker`
scope under the tracker-flow contract.

## Scope boundary (S5)

tracker-flow never migrates or copies existing Trello boards or cards to OpenProject, or
to any other provider. Switching `provider` to `jinna` starts fresh in OpenProject. Items
in the previous tracker stay where they are. Do not offer or perform any copy or move of
items between providers.

## Where the MCP server comes from

`tracker-flow` provisions the `jinna` HTTP OAuth MCP server directly when
`provider = "jinna"` (`when_config = { provider = "jinna" }`). It points at
OpenProject's own streamable HTTP MCP endpoint (`${OPENPROJECT_BASE_URL}/mcp`,
OpenProject 17.2+ Enterprise add-on / Community 18.0+, `timeout = 30000`) and
authenticates with a pre-registered confidential OAuth application (scope `mcp`,
redirect URI `http://localhost:8787/callback`). No local CLI or transport mode is
involved.

Configure these in `ai-specs.env` (never commit real values):
- `OPENPROJECT_BASE_URL`
- `OPENPROJECT_OAUTH_CLIENT_ID`
- `OPENPROJECT_OAUTH_CLIENT_SECRET`

Cursor, OpenCode, and Oh My Pi receive the OAuth block directly from `ai-specs sync`.
Claude Code, Codex, and Pi omit it with a warning because those runtimes do not expand
env references inside `oauth` or `url`; register it manually in those runtimes (see
`catalog/recipes/tracker-flow/README.md`).

For Claude Code:
```sh
MCP_CLIENT_SECRET="$OPENPROJECT_OAUTH_CLIENT_SECRET" claude mcp add-json --scope local --client-secret jinna \
  "{\"type\":\"http\",\"url\":\"$OPENPROJECT_BASE_URL/mcp\",\"oauth\":{\"clientId\":\"$OPENPROJECT_OAUTH_CLIENT_ID\",\"callbackPort\":8787,\"scopes\":\"mcp\"}}"
```
If a previous login stored a wrong client ID, run `claude mcp logout jinna` before or
after re-registering.

> The standalone `jinna-mcp-recipe` has been folded into `tracker-flow`. Any manifest
> still declaring `[recipes.jinna-mcp-recipe]` is migrated automatically by
> `ai-specs sync` (and flagged by `ai-specs doctor` until synced).

## Configuration

| Field | Required | Default | Description |
|---|---|---|---|
| `project` | No | `""` | Optional OpenProject project identifier that scopes the work packages. |
| `item_template` | No | `""` | Optional custom template path strictly inside the project root; falls back to `ai-specs/recipes/tracker-flow/work-package-template.md`, then the bundled default. |
| `ledger_mode` | No | `ask` | Canonical Tracker mode. Checkpoints never block. |
| `gate_mode` | No | `warn` | Deprecated compatibility only; prefer `ledger_mode`. |

`board_id`, `team_key`, `project_key`, and the Trello list keys do not apply to jinna.

## Template

When creating or updating an OpenProject work package body, resolve the template in order:
1. `[recipes.tracker-flow.config].item_template` (when configured)
2. `ai-specs/recipes/tracker-flow/work-package-template.md` (materialized for `provider = "jinna"`)
3. Bundled `templates/jinna-work-package.md` (or shared `templates/card-*.md` for type-specific items)

## Work-package flow

Use the work-package tools that the `jinna` MCP server exposes. Confirm their names with the
running server before relying on them. Do not assume a name. The steps are:

1. **Session bootstrap.** Read `project` from the config when set. List the open work
   packages in that project, match on the work-package id in branch names or comments,
   on keywords in subjects, or on change references in comments and descriptions, then
   present the recommended next task.
2. **Item link.** Search for an existing work package that matches the change. When none
   exists, create one in the project from a bundled template and post the linking
   comment. Then record the link with the work-package id as `item_id`:

   ```bash
   ai-specs changes tracker --root "$PWD" --link <work-package-id> --url <openproject-url>
   ```

3. **State sync.** Move the work package to the status that matches the phase. Use the
   statuses the OpenProject project defines (for example `In progress`, `In review`,
   `Closed`). The status names belong to the project, so read them from the server rather
   than hardcoding them.
4. **Progress comment.** Post the structured progress comment on the work package.

Bind the work package locally with `native_type` set to `work-package`:

```bash
ai-specs worktree-gate --ledger --checkpoint apply-start --ledger-mode <mode> \
  --project-root <root> \
  --write '{"kind":"bind","item_id":"<work-package-id>","url":"<openproject-url>","native_type":"work-package","state":"in-progress","provider":{"status":"<status name>"}}'
```

## Writes

A write goes once through the `jinna` server. Do not automatically proxy, switch, or
replay writes: no proxy, no endpoint switching, no write replay, and no automatic retries.
A write that fails is reported as failed.

- `ai-specs sync` and `ai-specs doctor` are local materialization checks; they do not contact OpenProject.
- If the server is unavailable or login fails, report the exact error.
- The MCP timeout is 30 seconds. It is not the remote OpenProject API SLA; a slow self-hosted instance can still exceed it.

## Remote reconciliation (jinna)

jinna's reconcile mapping is declared in `[config.reconcile_providers.jinna]` in
`recipe.toml` and stamped into `[recipes.tracker-flow.config.reconcile]` by
`ai-specs sync`:

- `scope_field = "project"`, `max_age_seconds = 900`
- `delivery` → `property = "status"`, `config_field = "default_status"` (default `In progress`)
- `review` → `property = "status"`, `config_field = "review_status"` (default `In review`)
- `merge` → `property = "status"`, `config_field = "done_status"` (default `Closed`)

Explicit project values under `[recipes.tracker-flow.config.reconcile]` override the
recipe default. If `project` or the mapping is absent, reconciliation reports the
explicit non-agreeing outcome `unconfigured`.

## Availability

If the `jinna` MCP server is not enabled, not configured or not reachable, report the exact
blocker. Log to `.recipe/tracker-flow/warnings.log`, skip its calls for the rest of the
session, and do not invent a fallback provider or copy items anywhere.
