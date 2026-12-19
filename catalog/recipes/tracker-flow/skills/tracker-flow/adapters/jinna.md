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

tracker-flow ships **no** jinna MCP server and no `[[provides.mcp]]` preset for this
provider. The tools come from the `jinna` MCP server of **`jinna-mcp-recipe`**, which is
a separately enabled recipe. Enable it in the project before using this provider. It
registers one HTTP server, `jinna`, for OpenProject's own MCP endpoint
(`${OPENPROJECT_BASE_URL}/mcp`), authenticated with OAuth. No local CLI or transport mode
is involved.

`jinna-mcp-recipe` is a standalone MCP recipe. tracker-flow does not migrate it, and it
keeps its own README and init.

## Configuration

| Field | Required | Default | Description |
|---|---|---|---|
| `project` | No | `""` | Optional OpenProject project identifier that scopes the work packages. |
| `ledger_mode` | No | `ask` | Canonical Tracker mode. Checkpoints never block. |
| `gate_mode` | No | `warn` | Deprecated compatibility only; prefer `ledger_mode`. |

`board_id`, `team_key` and the Trello list keys do not apply to jinna.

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

A write goes once through the `jinna` server. A write that fails is reported as failed;
never replay or switch it to another server.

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
