# Tracker Flow

Provider-neutral tracker integration for ai-specs projects. One recipe covers Trello,
Linear, jinna (OpenProject work packages) and Jira through `provider`.

## Installation

```bash
ai-specs recipe add tracker-flow
ai-specs recipe init tracker-flow
```

This installs:

- **Skill**: `tracker-flow` — the shared workflow (session bootstrap, item link, state
  sync, progress comment, ledger checkpoints) plus one adapter per provider in
  `skills/tracker-flow/adapters/` (`trello.md`, `linear.md`, `jinna.md`, `jira.md`).
- **Provider-native body templates**: `card-template.md` (`trello`), `issue-template.md`
  (`linear` / `jira`), `work-package-template.md` (`jinna`) — materialized under
  `ai-specs/recipes/tracker-flow/` via `[[provides.user_files]]`.
- **Type-specific templates**: `card-feature.md`, `card-bug.md`, `card-spike.md`, `card-epic.md`,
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
| `jinna` | OpenProject work package | optional `project` | `jinna` preset (OpenProject native HTTP OAuth MCP `${OPENPROJECT_BASE_URL}/mcp`, folded from `jinna-mcp-recipe`) |
| `jira` | Jira issue (`PROJ-123`) | `project_key`, `jira_default_status`, `jira_review_status`, `jira_done_status` | `jira` preset (Atlassian Remote MCP v2 `https://mcp.atlassian.com/v2/mcp`, HTTP, OAuth 2.1 DCR) |

Only the bound provider's MCP preset renders. `trello`, `linear`, and `jira` use
zero-secret remote HTTP OAuth 2.1 DCR MCPs (no static API keys or `npx` / Node CLI
dependency). `vcs-flow` (`provider = "bitbucket"`) and `tracker-flow` (`provider = "jira"`)
coexist cleanly in the same project using distinct MCP server IDs (`bitbucket` and `jira`).
`jinna` uses OpenProject's pre-registered OAuth client (`OPENPROJECT_BASE_URL`,
`OPENPROJECT_OAUTH_CLIENT_ID` and, only for a confidential application,
`OPENPROJECT_OAUTH_CLIENT_SECRET` in `ai-specs.env`).

**S5: no migration between providers.** tracker-flow never migrates or copies existing
Trello boards or cards to Linear, to OpenProject, or to any other provider. Switching
`provider` starts fresh in the new tracker. The old tracker keeps its items where they are.

## Migration from trello-mcp-workflow and jinna-mcp-recipe

`ai-specs sync` migrates a manifest that declares `[recipes.trello-mcp-workflow]` to
`[recipes.tracker-flow]` with `provider = "trello"`, keeps every other key, and moves
project-owned files from `ai-specs/recipes/trello-mcp-workflow/` to
`ai-specs/recipes/tracker-flow/` when the target does not exist. It does not copy boards
or cards to any provider.

`ai-specs sync` also folds any legacy `[recipes.jinna-mcp-recipe]` section into
`[recipes.tracker-flow]` (`provider = "jinna"` when not already configured), drops the
retired `mode` key, preserves existing `[recipes.tracker-flow]` settings, and removes
stale `ai-specs/recipes/jinna-mcp-recipe/` artifacts. Until synced, `ai-specs doctor`
emits a warning on unmigrated `[recipes.jinna-mcp-recipe]`.

## OpenProject (`provider = "jinna"`) OAuth setup

OpenProject does not support dynamic client registration yet, so an administrator
creates an OAuth application in OpenProject (**Administration > Authentication > OAuth
applications**, scope `mcp`, redirect URI `http://localhost:8787/callback`). Set these in `ai-specs.env` (never commit real values), or store them with
`ai-specs credentials set <NAME>`:

```sh
OPENPROJECT_BASE_URL="https://openproject.example.com"
OPENPROJECT_OAUTH_CLIENT_ID="<client-id>"
# only if the application is confidential
OPENPROJECT_OAUTH_CLIENT_SECRET="<client-secret>"
```

The secret is optional. ai-specs always uses PKCE, so an application with **Confidential**
unchecked needs only the client ID. OpenProject checks that box by default, and then it
requires the secret. If you do not know which one you have, leave the secret out and log
in: when OpenProject answers `invalid_client`, the error says what to check. A wrong or old
secret is rejected too, so remove it if the application is not confidential. Whoever logs
in still needs an OpenProject account with access to the project.

Then run `ai-specs sync` and log in once:

```sh
ai-specs mcp login jinna
```

`jinna` works in every agent: each config starts it with `ai-specs mcp run jinna`,
which loads the values and uses the stored login. If you registered `jinna` by hand
before, remove that entry (for Claude Code: `claude mcp remove --scope local jinna`).

OpenProject runtime boundaries:
- `ai-specs sync` and `ai-specs doctor` are local materialization checks; they do not contact OpenProject.
- If the server is unavailable or login fails, report the exact error. No endpoint switching, no write replay, and no automatic retries: the bridge forwards each message once. When a login or session expired it renews it, and a `tools/call` is reported as not executed instead of being sent again.
- The MCP timeout is 30 seconds. It is not the remote OpenProject API SLA; a slow self-hosted instance can still exceed it.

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
| `provider` | No | `trello` | `trello`, `linear`, `jinna` or `jira`. Selects the adapter and the MCP preset. |
| `item_template` | No | `""` | Optional path (relative or absolute, strictly inside the project root) overriding the materialized provider body template (`card-template.md`, `issue-template.md`, or `work-package-template.md`). Validated by `ai-specs doctor`. |
| `board_id` | When `provider = "trello"` | — | Trello board identifier: 8-char shortLink, board URL (`https://trello.com/b/<shortLink>/...`), or board ARI (`ari:cloud:trello::board/workspace/<workspaceId>/<boardId>`). Bare 24-hex legacy objectIds are rejected. |
| `team_key` | When `provider = "linear"` | — | Linear team key, uppercase (for example `ROB`). |
| `project` | No | `""` | OpenProject project for `provider = "jinna"`. |
| `project_key` | When `provider = "jira"` | — | Jira project key, uppercase (for example `PROJ`). |
| `jira_default_status` | No | `In Progress` | Jira: workflow status for active work. |
| `jira_review_status` | No | `In Review` | Jira: workflow status for the review lifecycle event. |
| `jira_done_status` | No | `Done` | Jira: workflow status for the merge lifecycle event. |
| `default_list` | No | `In Progress` | Trello: list where new cards land. |
| `epic_list` | No | `Epic` | Trello: list for epic-type cards. |
| `review_list` | No | `Review` | Trello: list for the review lifecycle event. |
| `done_list` | No | `Done` | Trello: list for the merge lifecycle event. |
| `published_list` | No | — | Trello: optional list meaning released; leave unset when absent. |
| `gate_mode` | No | `warn` | **Deprecated compatibility only.** The tracker is advisory and never blocks. Consulted only when `ledger_mode` is unset. |
| `ledger_mode` | No | `ask` | **Canonical** Tracker mode: `always` / `ask` / `off` / `warn` (deprecated). Tracker checkpoints never block. |
| `reconcile` | No | — | Remote-reconciliation mapping (`scope_field`, `max_age_seconds`, `expectations`). Per-provider mappings ship under `[config.reconcile_providers.{trello,linear,jinna,jira}]`. |

### Example

```toml
[recipes.tracker-flow]
enabled = true
version = "2.0.0"

[recipes.tracker-flow.config]
provider = "linear"
team_key = "ROB"
```

The `provider` key is validated against `trello | linear | jinna | jira`. A `required_when`
field such as `board_id`, `team_key`, or `project_key` is enforced by `ai-specs sync` and by the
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
and link, and it is the generic binding command whatever planning flow the work follows:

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
on stderr and exits `0`. It never blocks a source change or a lifecycle boundary.

The `tracker-card-gate` hook hosts three of them. `work-start` speaks on the first product
write of a branch that has no recorded item or decline, **once per branch**: the hook then
stays silent about the missing item until `pr-review`, so the notice does not repeat on
every edit. `apply-start` keeps reporting conflicts on later writes. The marker is the
branch's own `ai-specs-work-start` key in the local Git config, which Git removes with the
branch. It is set only when the agent gets the notice: Claude Code, pi and omp do. OpenCode
drops it, Antigravity may not show it, and Cursor has no hook before a file edit. The declared integration branch and a worktree declared a workstream get no notice.

| Mode | Behavior |
|------|----------|
| `off` | Tracker checkpoints skip (doctor still reports the witness). |
| `ask` (default) | Prompt at each checkpoint; an explicit opt-out is lifecycle-scoped. |
| `warn` (deprecated) | stderr verdict, never blocks. |
| `always` | Strictest verdict: `block`, still reported and never enforced by the hook. |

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
