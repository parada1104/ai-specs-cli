# Tracker Flow

Provider-neutral tracker integration for ai-specs projects. One recipe covers Trello,
Linear and jinna (OpenProject work packages) through `provider`.

## Installation

```bash
ai-specs recipe add tracker-flow
ai-specs recipe init tracker-flow
```

This installs:

- **Skill**: `tracker-flow` — the shared workflow (session bootstrap, item link, state
  sync, progress comment, ledger checkpoints) plus one adapter per provider in
  `skills/tracker-flow/adapters/` (`trello.md`, `linear.md`, `jinna.md`).
- **Templates**: `card-feature.md`, `card-bug.md`, `card-spike.md`, `card-epic.md`,
  `card-handoff.md`, `card-decision.md` — item description templates for any provider.
  The `card-` prefix is kept for compatibility.
- **Command**: `tracker-workflow` — quick-reference command with a section per provider.

`ai-specs recipe add` only declares the recipe in `ai-specs/ai-specs.toml` and writes
placeholder config. `ai-specs sync` materializes the bundled assets.
`ai-specs recipe init tracker-flow` prints a read-only setup brief so the project can
confirm `provider` and its mapping before sync.

## Providers

| `provider` | Item | Config | MCP |
|---|---|---|---|
| `trello` (default) | Trello card | `board_id` (shortLink, board URL, or ARI), `default_list`, `review_list`, `done_list` | `trello` preset (Atlassian official remote MCP `https://mcp.trello.com/v1`, HTTP, OAuth 2.1 DCR) |
| `linear` | Linear issue (`ROB-14`) | `team_key` | `linear` preset (official remote MCP `https://mcp.linear.app/mcp`, HTTP, OAuth 2.1 DCR) |
| `jinna` | OpenProject work package | optional `project` | the `jinna` MCP of the separately enabled `jinna-mcp-recipe` |

Only the bound provider's MCP preset renders. All three providers use zero-secret
remote HTTP MCP with OAuth (no `TRELLO_*` env vars, no API keys, and no `npx` / Node
CLI dependency).

**S5: no migration between providers.** tracker-flow never migrates or copies existing
Trello boards or cards to Linear, to OpenProject, or to any other provider. Switching
`provider` starts fresh in the new tracker. The old tracker keeps its items where they are.

## Migration from trello-mcp-workflow

`ai-specs sync` migrates a manifest that declares `[recipes.trello-mcp-workflow]` to
`[recipes.tracker-flow]` with `provider = "trello"`, keeps every other key, and moves
project-owned files from `ai-specs/recipes/trello-mcp-workflow/` to
`ai-specs/recipes/tracker-flow/` when the target does not exist. It does not copy boards
or cards to any provider.

## User-owned template files

The card templates are declarative `[[provides.user_files]]` installed into
`ai-specs/recipes/tracker-flow/templates/` (mode `0644`, never overwritten after
local edits). Sync records the last CLI-written bytes in `[managed.*]` in
`ai-specs/.ai-specs.lock` with `kind = "user-file"`. Legacy files under
`ai-specs/recipes/tracker-flow/overrides/templates/` are migrated automatically
on `ai-specs sync` without overwriting conflicting files.

| State | Behavior |
|---|---|
| `current` | Matches recorded lock hash; refreshed cleanly if the catalog default updates. |
| `modified` | User-edited; preserved silently without clobbering (0 warnings in `doctor`). |
| `untracked` | Backfilled if byte-identical to default; otherwise preserved silently. |
| `missing` | Recreated from catalog default on the next `ai-specs sync`. |

Inspect or restore defaults with `ai-specs recipe files`:

```bash
ai-specs recipe files tracker-flow
ai-specs recipe files --reset tracker-flow --file card-feature.md
```

`--reset` backs up any modified or divergent file into the project cache before
restoring the catalog default and prints the exact backup path.

Runtime hook scripts follow gate provenance instead of template policy. An explicit
refresh (`ai-specs sync --refresh-gates`, or `rm <hook> && ai-specs sync`) replaces a
customized hook only after its exact pre-refresh bytes are saved to a cache-only backup.

## Configuration

Add configuration under `[recipes.tracker-flow.config]` in `ai-specs/ai-specs.toml`:

| Field | Required | Default | Description |
|---|---|---|---|
| `provider` | No | `trello` | `trello`, `linear` or `jinna`. Selects the adapter and the MCP preset. |
| `board_id` | When `provider = "trello"` | — | Trello board identifier: 8-char shortLink, board URL (`https://trello.com/b/<shortLink>/...`), or board ARI (`ari:cloud:trello::board/workspace/<workspaceId>/<boardId>`). Bare 24-hex legacy objectIds are rejected. |
| `team_key` | When `provider = "linear"` | — | Linear team key, uppercase (for example `ROB`). |
| `project` | No | `""` | OpenProject project for `provider = "jinna"`. |
| `default_list` | No | `In Progress` | Trello: list where new cards land. |
| `epic_list` | No | `Epic` | Trello: list for epic-type cards. |
| `review_list` | No | `Review` | Trello: list for the review lifecycle event. |
| `done_list` | No | `Done` | Trello: list for the merge lifecycle event. |
| `published_list` | No | — | Trello: optional list meaning released; leave unset when absent. |
| `gate_mode` | No | `warn` | **Deprecated compatibility only.** The tracker is advisory and never blocks. Consulted only when `ledger_mode` is unset. |
| `ledger_mode` | No | `ask` | **Canonical** Tracker mode: `always` / `ask` / `off` / `warn` (deprecated). Tracker checkpoints never block. |
| `reconcile` | No | — | Remote-reconciliation mapping (`scope_field`, `max_age_seconds`, `expectations`). Per-provider mappings ship under `[config.reconcile_providers.{trello,linear,jinna}]`. |

### Example

```toml
[recipes.tracker-flow]
enabled = true
version = "2.0.0"

[recipes.tracker-flow.config]
provider = "linear"
team_key = "ROB"
```

The `provider` key is validated against `trello | linear | jinna`. A `required_when`
field such as `board_id` or `team_key` is enforced by `ai-specs sync` and by the
merge-config check.

## Tracker-domain adapter

This recipe is a **Tracker-domain adapter**: it provides the `tracker` capability and
extends the one autonomous Go ledger by *mapping*, never by grading. The mapping is
declarative data in `[config.reconcile]`; it is trello-shaped today, and `linear` and
`jinna` report `unconfigured` until they declare their own mapping. The Go core reads
only the project manifest and hardcodes no provider field, list or property name.

Adapter mapping and Tracker-domain policy are separate surfaces. `ledger_mode` /
`gate_mode` decide *when* the ledger speaks and live in `[config.tracker-flow]`;
`[config.reconcile]` only declares *what* the recipe maps. The mapping surface rejects
a policy key, and an unbound mapping is an explicit `unconfigured`, never a default.

## Write surface

Items are opened, linked, closed, and exempted only by explicit writes. `bind` combines open
and link, and it is the generic binding command for SDD, ODD, and no-flow work alike:

```bash
ai-specs worktree-gate --ledger --checkpoint apply-start --ledger-mode <mode> \
  --project-root <root> \
  --write '{"kind":"bind","item_id":"<item-id>","url":"<url>","native_type":"<item-kind>","state":"in-progress","provider":{}}'
```

Provider recipes only map native state through `[config.reconcile]`: provider recipes do not enable, configure, or implement the ledger, and they never grade. The bound provider's adapter
supplies `native_type` and the `provider` snapshot.

## Card-per-change contract

The change-to-item link is the ledger row that `ai-specs changes tracker --link` records:

```bash
ai-specs changes tracker --root "$PWD" --link <item-id> --url <url> [--state <state>] [--provider-json '<json>']
```

A `## Tracker` section in `proposal.md` (fallback `tasks.md`) is optional. It is a
human-facing restatement of the recorded link and is never a required step. The ledger is
the only authority. The `tracker-card-gate` hook reports the Go verdict (advisory, never
blocking), and `doctor` renders its finding. The only documented exemption is the recorded
decline (`--skip`); no grader reads `tracker.none`. Use `--close [--merged-sha <sha>]`,
`--abandon --reason '<reason>'`, `--coverage`, and `--compact [--dry-run]` to manage the
lifecycle and archive closed rows.

## Gate modes

The ledger is the only grader. Its checkpoints (`work-start`, `apply-start`, `pr-review`,
`pre-merge`, `archive-close`) are provider-neutral and reach the same verified Go predicate.

**Every Tracker verdict is advisory.** A `block`, `ask` or `needs-item` verdict is reported
on stderr and exits `0`. It never blocks a source change or a lifecycle boundary. Only the
Plan Build `work-start` checkpoint keeps its own blocking authorization.

| Mode | Behavior |
|------|----------|
| `off` | Tracker checkpoints skip (doctor still reports the witness). |
| `ask` (default) | Prompt at each checkpoint; an explicit opt-out is lifecycle-scoped. |
| `warn` (deprecated) | stderr verdict, never blocks. |
| `always` | Strictest verdict; the Plan Build `work-start` checkpoint may still block on it. |

The lifecycle host is `ai-specs tracker-card-gate --root "$PWD" --checkpoint pre-merge <slug>`.
**Tracker item closure is not a host checkpoint.** `--checkpoint archive-close` is a usage error: `ai-specs worktree-cleanup` records tracker item closure
after the merge.

## Residual platform gaps

- **Cursor**: no pre-file-write hook; the file-write matcher is skipped and the shell id
  registers as `beforeShellExecution`.
- **OpenCode**: primary-agent pre-tool-use only, not subagent or MCP tool calls.
- **pi / omp**: this-process only; child processes are not covered.
- **MCP interception**: not implemented. Do not claim the gate prevents provider MCP misuse;
  the brief and the skill's anti-bypass rules cover that surface.

## Live evals (manual / nightly)

```bash
EVALS_LIVE=1 ./tests/evals/run-live-tracker.sh
```

Not wired into `./tests/validate.sh`. See `tests/evals/scenarios/tracker-flow/`.

## Ceremony vocabulary note

Ceremony and depth classification live in `plan-build-flow`, in `openspec` mode only.
`odd` mode has no tier.
