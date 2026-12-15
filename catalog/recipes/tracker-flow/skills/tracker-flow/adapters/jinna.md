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
a separately enabled recipe. Enable it in the project before using this provider. Its
`mode` decides the transport:

- `local` (default): the local `jinna mcp` stdio server, through the `jinna` binary.
- `remote`: the official OpenProject `/mcp` HTTP endpoint, registered as `jinna-remote`.
- `both`: both servers, registered explicitly. Do not switch writes between them.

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

## Modes and writes

Do not replay or switch writes between `jinna` (local) and `jinna-remote`. A write that
fails on one transport is reported as failed. It is never retried silently on the other.

## Remote reconciliation (jinna)

**jinna reports `unconfigured` until a reconcile mapping ships.** The recipe's
`[config.reconcile]` block is trello-shaped and declares no OpenProject mapping. A reconcile
request for a jinna project returns `unconfigured` with an explanatory detail. It is an
explicit, non-agreeing result and never a default. Rely on the link, the state sync and
the ledger checkpoints until the mapping ships.

## Availability

If the `jinna` MCP server is not enabled, not configured or not reachable, report the exact
blocker. Log to `.recipe/tracker-flow/warnings.log`, skip its calls for the rest of the
session, and do not invent a fallback provider or copy items anywhere.
