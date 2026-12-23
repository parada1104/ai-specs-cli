# tracker-workflow

Quick reference for the tracker-flow skill. The bound provider comes from
`[recipes.tracker-flow.config]` `provider` (`trello`, `linear`, `jinna` or `jira`). The shared
workflow is in `skills/tracker-flow/SKILL.md`; the provider rules are in its adapter.

## Capabilities

| Capability | When to Invoke |
|---|---|
| Session bootstrap | Session start; detect the active item and recommend the next task. |
| Item link | On a new structured change; link or create the item and record it with `ai-specs changes tracker --link`. |
| State sync | On phase transitions; move the item and update its state or label. |
| Progress comment | After apply and verify phases; post a structured progress update. |

## Item link section

Every active change records its tracker item as a ledger row:
`ai-specs changes tracker --root "$PWD" --link <item-id> --url <url>` (or `--skip` to record
the decline). A `## Tracker` section in `proposal.md` (fallback `tasks.md`) may restate the
link for humans, but no host grades that text. Exemption: the recorded decline (`--skip`).
See the skill's **Item link** section for the canonical shape.

`## Tracker` is **artifact sugar only**: it is presentation, never authority, it is **never
read as evidence**, and it **never opens or binds** a ledger row. Rows are opened, linked,
closed, and exempted only by explicit writes.

## Provider sections

### trello (default)

- Item kind: Trello **card**. Adapter: `skills/tracker-flow/adapters/trello.md`.
- Config: `board_id` (required: 8-char shortLink, board URL `https://trello.com/b/<shortLink>/...`,
  or board ARI `ari:cloud:trello::board/workspace/<workspaceId>/<boardId>` — bare 24-hex legacy
  objectIds are rejected), `default_list`, `review_list`, `done_list`, optional `published_list`.
- MCP: `trello` preset (Atlassian official Trello Remote MCP, HTTP `https://mcp.trello.com/v1`,
  OAuth 2.1 DCR; zero API keys or `npx`).
- Board isolation applies: never call `trelloReadWorkspace`, `trelloReadInbox`,
  `trelloWriteInbox`, `trelloReadPlanner`, or `trelloWritePlanner`; follow restricted tool
  action limits in `adapters/trello.md`.
- Observation: `trelloReadCard(action="get", cardIdOrUrl=...)` reads the card before a
  `--reconcile` comparison; verify `boardId`/`board.id` equals the configured board ARI first.

### linear

- Item kind: Linear **issue** (identifier such as `ROB-14`). Adapter:
  `skills/tracker-flow/adapters/linear.md`.
- Config: `team_key` (required, uppercase, for example `ROB`), `default_state`, `review_state`,
  `done_state`.
- MCP: `linear` preset (official Linear Remote MCP, HTTP `https://mcp.linear.app/mcp`,
  OAuth 2.1 DCR; zero API keys or `npx`).
- Reconcile mapping ships under `[config.reconcile_providers.linear]`.

### jinna

- Item kind: OpenProject **work package**. Adapter: `skills/tracker-flow/adapters/jinna.md`.
- Config: optional `project`, `default_status`, `review_status`, `done_status`.
- MCP: `jinna` preset folded into `tracker-flow` (`${OPENPROJECT_BASE_URL}/mcp`, HTTP with
  OAuth; `OPENPROJECT_BASE_URL`, `OPENPROJECT_OAUTH_CLIENT_ID`, and
  `OPENPROJECT_OAUTH_CLIENT_SECRET` only for a confidential application).
- Reconcile mapping ships under `[config.reconcile_providers.jinna]`.

### jira

- Item kind: Jira **issue** (key such as `PROJ-123`). Adapter: `skills/tracker-flow/adapters/jira.md`.
- Config: `project_key` (required, uppercase, for example `PROJ`), `jira_default_status`,
  `jira_review_status`, `jira_done_status`.
- MCP: `jira` preset (Atlassian Remote MCP v2, HTTP `https://mcp.atlassian.com/v2/mcp`,
  OAuth 2.1 DCR; zero static tokens or `npx`). Coexists cleanly with `vcs-flow`'s `bitbucket`
  preset under distinct server IDs.
- Reconcile mapping ships under `[config.reconcile_providers.jira]`.

Switching provider starts fresh in the new tracker. Items are never copied or moved between
providers.

## Provider-backed lifecycle seam

A tracker item is created or linked through the provider's MCP, but the ledger item is bound
locally. After the provider item exists, run the exact `bind` write: one locked transaction
that opens-if-absent and links, with `kind=bind`, the item's `item_id`, `url`, `native_type`
(the adapter's item kind as a JSON string: `"card"` for trello, `"issue"` for linear/jira,
`"work-package"` for jinna), a provider-neutral `state`, and the opaque `provider` snapshot:

```bash
ai-specs worktree-gate --ledger --checkpoint apply-start --ledger-mode <mode> \
  --project-root <root> \
  --write '{"kind":"bind","item_id":"<item-id>","url":"<url>","native_type":"<item-kind>","state":"in-progress","provider":{}}'
```

A retried `bind` reports `unchanged`, and a closed row is never reopened (D17). The write
needs no `openspec/`, SDD or ODD artifact and makes no provider call. State lives in
`<git-common-dir>/ai-specs/ledger/state.json` (v2 unified store; `ledgers/tracker.json` is a read-only legacy predecessor only).

**Ask path (`ledger_mode = ask`).** At cycle start the gate can return a `needs-item` verdict
(decision `ask`). The agent's options are to **create or link** the provider item and then
bind it locally with the write above, or to record the human's explicit decline once with
`--decide '{"checkpoint":"apply-start","kind":"opt-out","choice":"continue"}'`. The decline
is **lifecycle-scoped** and is **not repeated** at every checkpoint. It is never inferred and
creates no item. Without a terminal the prompt is advisory and records nothing.

## Remote reconciliation seam

At a delivery, review, or merge lifecycle transition the agent or the provider adapter reads
the item through the adapter's MCP calls, produces the closed observation payload, and calls
`ai-specs worktree-gate --ledger --checkpoint apply-start --project-root "$PWD" --reconcile "$OBSERVATION" --reconcile-event <event>`.
The closed payload has exactly `provider_id`, `scope`, `item_id`, `observed_at`, `event`, and
`properties`. **Only `agree` is provider-backed compliance**; every other outcome is a pending
decision to present to the human. The Go ledger stays **provider-neutral** and performs **no
provider write**; provider calls live only in the adapter.

Reconciliation is read-only and never changes the graded exit code. Present every non-agreeing
outcome as a pending decision with its requested event, observed event, bound identity and
findings, and let the human choose the resolution. Nothing is resolved by the agent.

## Ledger and gate commands

```bash
ai-specs changes tracker --root "$PWD" --link <item-id> --url <url> [--state <state>] [--provider-json '<json>']
ai-specs changes tracker --root "$PWD" --skip                                            # record the decline
ai-specs changes tracker --root "$PWD" --coverage                                        # audit local branches and stale rows
ai-specs changes tracker --root "$PWD" --branch <branch> --close [--merged-sha <sha>]    # close proven merged row
ai-specs changes tracker --root "$PWD" --branch <branch> --abandon --reason '<reason>'   # abandon orphaned row
ai-specs changes tracker --root "$PWD" --compact [--dry-run]                             # archive closed rows/targets
ai-specs tracker-card-gate --root "$PWD" --checkpoint pre-merge <slug>                   # lifecycle check
```

The tracker is advisory: a `block`, `ask` or `needs-item` verdict is reported and never
blocks source or merge work. `ai-specs worktree-cleanup` records tracker item closure after
the merge; `--checkpoint archive-close` and `--stage pre-archive` are usage errors that name
that replacement.

## Phase mapping

The phase mapping is provider-specific. Trello maps phases to lists and labels, Linear maps
phases to workflow states, Jira maps phases to workflow statuses, and jinna maps phases to
the project's statuses. See the adapter for the table that applies to the bound provider.

## Templates

Provider-native body templates (precedence: `[recipes.tracker-flow.config].item_template` →
materialized file under `ai-specs/recipes/tracker-flow/` → bundled default):
- `trello` → `card-template.md`
- `linear` / `jira` → `issue-template.md`
- `jinna` → `work-package-template.md`

Type-specific templates install to `ai-specs/recipes/tracker-flow/templates/`:

| Type | Template | Use Case |
|---|---|---|
| feature | `card-feature.md` | New capabilities, commands, skills. |
| bug | `card-bug.md` | Regressions or fixes with reproduction steps. |
| spike | `card-spike.md` | Research with go/no-go conclusion. |
| epic | `card-epic.md` | Grouping items; no direct code. |
| handoff | `card-handoff.md` | Session continuity between agents. |
| decision | `card-decision.md` | Tradeoff recorded in the canonical store. |
