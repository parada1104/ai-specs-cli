# Trello adapter (`provider = "trello"`)

Use this adapter with the shared workflow in [`../SKILL.md`](../SKILL.md). It holds
every Trello-specific rule: the MCP tools, board isolation, the board guard, the list
and label mappings and the reconcile mapping. The item kind is a Trello **card**.

## Scope boundary (S5)

tracker-flow never migrates or copies existing Trello boards or cards to Linear, to
OpenProject, or to any other provider. Switching `provider` away from `trello` starts
fresh in the new tracker. The Trello board keeps its cards where they are. Do not offer
or perform such a copy.

## Prerequisites

- Trello MCP server configured and reachable in the runtime environment. The
  `trello` preset is `npx -y @delorenj/mcp-server-trello@1.8.1` with the
  `TRELLO_API_KEY` and `TRELLO_TOKEN` environment variables (`$VAR` references, never
  literal secrets).
- On session start, read `board_id` from `[recipes.tracker-flow.config]` in
  `ai-specs/ai-specs.toml`. The board ID is a 24-hex-character string, not the
  8-character shortLink in the Trello URL.
- The board ID is available either in recipe config (`board_id`) or in the bootstrap
  marker file (`<AI_SPECS_HOME>/cache/projects/<hash>-<name>/.recipe/tracker-flow/bootstrap-ready`;
  legacy project-local fallback: `.recipe/tracker-flow/bootstrap-ready`).
- The agent can use these Trello MCP tools: `trello_get_active_board_info`,
  `trello_get_lists`, `trello_get_cards_by_list_id`, `trello_add_card_to_list`,
  `trello_add_comment`, `trello_move_card`, `trello_update_card_details`,
  `trello_get_card`.
- Forbidden tools `trello_get_my_cards` and `trello_list_boards` MUST NOT be invoked.
  See Board Isolation below.

## Configuration

| Field | Required | Default | Description |
|---|---|---|---|
| `board_id` | Yes (`required_when provider = "trello"`) | — | Trello board ID. Example: `69ec097f13e2d38ecd89a557`. |
| `default_list` | No | `In Progress` | List where new cards land when no phase-specific list applies. |
| `epic_list` | No | `Epic` | List where epic-type cards are placed. |
| `review_list` | No | `Review` | List a card must reach when the `review` lifecycle event reconciles. |
| `done_list` | No | `Done` | List a card must reach when the `merge` lifecycle event reconciles (the default merge target). |
| `published_list` | No | — | Optional list meaning the merge was also published or released. When set, `merge` reconciles against it instead of `done_list`. No default is invented: leave it unset when the board has no such list. |
| `board_isolation` | No | recipe-declared | Forbidden and restricted tool lists and `card_validation_required`. Declared by the recipe. |
| `gate_mode` | No | `warn` | **Deprecated compatibility only**, consulted only when `ledger_mode` is unset. Prefer `ledger_mode`. |
| `ledger_mode` | No | `ask` | **Canonical** Tracker mode: `always` / `ask` / `off` / `warn`. Tracker checkpoints never block. |
| `reconcile` | No | recipe-declared | Remote-reconciliation mapping. Re-run `ai-specs sync` after recipe changes to propagate defaults. |

Lists are matched by name. Each name must match an existing list on the board, and
the board owner creates the list first when it is missing.

---

## Board Isolation

The recipe enforces board isolation so that the agent never reads Trello data outside
the configured `board_id`. Every capability MUST comply with these rules.

### Forbidden Tools

| Tool | Restriction | Rationale |
|---|---|---|
| `trello_get_my_cards` | **Forbidden** — never invoke | Returns cards across all boards; leaks scope |
| `trello_list_boards` | **Forbidden** — never invoke | Enumerates all accessible boards; leaks scope |

If a step references one of these tools, the call MUST be skipped and a warning emitted
to stderr. Violations MUST be logged to `.recipe/tracker-flow/warnings.log`.

### Restricted Tools

| Tool | Restriction | Rationale |
|---|---|---|
| `trello_set_active_board` | **Restricted** — board guard only | Called only by the board guard, and only when the active board differs from `board_id`; a direct call bypasses the guard |

`trello_set_active_board` is owned by the board guard alone. The guard calls it only
when the active board differs from the configured `board_id` (guard step 3, then
re-check). No capability calls it directly, including session bootstrap. A capability
that attempts a direct call MUST skip it and emit a warning.

### Board Guard

The board guard verifies that the Trello MCP server's active board matches the
configured `board_id`. Every capability MUST run the board guard as its first step:

1. Read `board_id` from `[recipes.tracker-flow.config]` in `ai-specs/ai-specs.toml`.
2. Call `trello_get_active_board_info()`.
3. If the returned board ID does not match the configured `board_id`, call
   `trello_set_active_board(board_id)` and retry the check. If it already matches, never
   call it.
4. If the mismatch persists after one retry, log a warning to
   `.recipe/tracker-flow/warnings.log` with timestamp and capability name, then skip
   Trello operations for this session.

### Card idBoard Validation

Before calling `trello_get_card` or `trello_add_comment` on any card, the agent MUST:

1. Call `trello_get_card(cardId, fields="idBoard")`.
2. If the returned `idBoard` does not match the configured `board_id`, log a warning to
   `.recipe/tracker-flow/warnings.log` with card ID and board ID, then abort the
   operation.

---

## Trello capability mapping

The shared workflow names the steps; these are the Trello calls for each.

- **Session bootstrap.** Board guard, then `trello_get_active_board_info()` or
  `trello_get_lists(boardId: <board_id>)` for structure. Fetch cards in `default_list`
  and `review_list` with `trello_get_cards_by_list_id(listId: <id>, boardId: <board_id>)`.
  Match on labels, keywords, or change references in comments and descriptions.
  The bootstrap does not call `trello_set_active_board`; the board guard already made
  the board active.
- **Item link.** Board guard. Check idBoard validation before `trello_get_card`. When a
  card exists, post the linking comment with `trello_add_comment`. When none exists,
  create the card from a template with `trello_add_card_to_list(..., boardId: <board_id>)`
  in `default_list`, then post the linking comment (idBoard validation first). Record
  the link with `ai-specs changes tracker --root "$PWD" --link <card-id> --url https://trello.com/c/...`.
- **State sync.** Board guard, then idBoard validation before `trello_get_card`. Resolve
  the target list ID with `trello_get_lists(boardId: <board_id>)`. Move the card with
  `trello_move_card(cardId, listId, boardId: <board_id>)`. Update labels with
  `trello_update_card_details(cardId, boardId: <board_id>, ...)`. Post the
  phase-transition comment with `trello_add_comment` (idBoard validation first). If the
  target list is missing, warn, skip the move and continue with the label update.
- **Progress comment.** Board guard, idBoard validation, then `trello_add_comment`.

### Phase → List (Trello)

| SDD Phase | Trello List |
|---|---|
| proposal | Backlog |
| specs | Design |
| design | Design |
| tasks | Ready |
| apply | `default_list` (default `In Progress`) |
| verify | `review_list` (default `Review`) |
| archive | `done_list` (default `Done`) |

Lists are named through the configured `default_list`, `review_list` and `done_list`
values, never hardcoded. A project whose board uses other names sets those keys.

### Phase → Label (Trello)

| SDD Phase | Label |
|---|---|
| proposal | `sdd:proposal` |
| specs | `sdd:specs` |
| design | `sdd:design` |
| tasks | `sdd:tasks` |
| apply | `sdd:apply` |
| verify | `sdd:verify` |
| archive | `sdd:archive` |

### Trello card link (`## Tracker`)

The optional presentation section uses the Trello shape:

```markdown
## Tracker

- **card_id**: `<24-hex>`
- **shortLink**: `<8-char>`          # optional
- **url**: https://trello.com/c/...
- **list**: <list name>              # optional
- **pr**: https://github.com/...     # optional
```

The ledger row is the link; this section never opens or binds one. Vocabulary that
still says `trello_card_id` means the `card_id` recorded in this section.

### Trello bind payload

After the card exists, perform the exact local bind write. Its observed list is the
opaque `provider` snapshot, and `native_type` is `card`:

```bash
ai-specs worktree-gate --ledger --checkpoint apply-start --ledger-mode <mode> \
  --project-root <root> \
  --write '{"kind":"bind","item_id":"<24-hex>","url":"https://trello.com/c/...","native_type":"card","state":"in-progress","provider":{"list":"<list name>"}}'
```

### Ask path decline (Trello)

When the gate returns `needs-item` in `ask` mode, the agent either creates or links the card and binds
it, or records the human's explicit decline once:

```bash
ai-specs worktree-gate --ledger --checkpoint apply-start --ledger-mode ask --project-root <root> \
  --decide '{"checkpoint":"apply-start","kind":"opt-out","choice":"continue"}'
```

---

## Remote reconciliation mapping (Trello)

The Trello provider's declared mapping is the `[config.reconcile]` table in the
recipe. Observations for Trello are produced by `trello_get_card(cardId, fields="idBoard,idList,name")`,
validated against `board_id`, with the list name resolved through
`trello_get_lists(boardId: <board_id>)`.

Each expectation means "when the caller asks about `event`, the property `property`
must show the value configured in `config_field`". The merge expectation compares
`published_list` when the project configured it, and `done_list` otherwise:

```toml
[recipes.tracker-flow.config]
default_list = "In Progress"
review_list = "Review"
done_list = "Done"
# Optional; set it only when the board has a Published-style list.
# published_list = "Published"

[recipes.tracker-flow.config.reconcile]
scope_field = "board_id"
max_age_seconds = 900

[[recipes.tracker-flow.config.reconcile.expectations]]
event = "delivery"
property = "list"
config_field = "default_list"

[[recipes.tracker-flow.config.reconcile.expectations]]
event = "review"
property = "list"
config_field = "review_list"

[[recipes.tracker-flow.config.reconcile.expectations]]
event = "merge"
property = "list"
config_field = "done_list"
config_field_when_set = "published_list"
```

The mapping is the Trello provider's. It is recipe-declared and stamped during sync when
absent; explicit project values stay as overrides. `max_age_seconds` must be positive and
at most `9223372036`. Anything else is `unconfigured`, never a clamped default.

Observation payload for an event:

```json
{
  "provider_id": "tracker-flow",
  "scope": "<board_id>",
  "item_id": "<24-hex card id>",
  "observed_at": "<RFC3339 UTC stamp of this read>",
  "event": "<the event you observed, e.g. delivery>",
  "properties": { "list": "<list name you read>" }
}
```

---

## Trello MCP tools reference

| Tool | Used By | Purpose | Board Isolation |
|---|---|---|---|
| `trello_get_active_board_info` | bootstrap | Board structure and current state. | Board guard verifies the active board. |
| `trello_get_lists` | bootstrap, state sync | Resolve list names to IDs. | Must pass `boardId: <board_id>`. |
| `trello_get_cards_by_list_id` | bootstrap | Fetch cards in the active lists. | Must pass `boardId: <board_id>`. |
| `trello_get_card` | link, state sync, progress, reconcile | Card details for matching and comments. | Must validate `idBoard` before use. |
| `trello_add_card_to_list` | link | Create a card from a template. | Must pass `boardId: <board_id>`. |
| `trello_add_comment` | link, state sync, progress | Post structured comments. | Must validate `idBoard` before use. |
| `trello_move_card` | state sync | Move a card to a new list. | Must pass `boardId: <board_id>`. |
| `trello_update_card_details` | state sync | Replace phase labels. | Must pass `boardId: <board_id>`. |
| `trello_set_active_board` | board guard only | Switch the active board when it differs. | Restricted. |

## Trello forbidden calls

`trello_get_my_cards` and `trello_list_boards` are never invoked. Board-scoped reads
are the only permitted provider reads.
