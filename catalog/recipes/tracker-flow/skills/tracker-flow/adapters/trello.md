# Trello adapter (`provider = "trello"`)

Use this adapter with the shared workflow in [`../SKILL.md`](../SKILL.md). It holds
every Trello-specific rule: the official Atlassian Remote MCP tools, board isolation,
session board resolution, the list and label mappings, and the reconcile mapping. The
item kind is a Trello **card**.

## Scope boundary (S5)

tracker-flow never migrates or copies existing Trello boards or cards to Linear, to
OpenProject, or to any other provider. Switching `provider` away from `trello` starts
fresh in the new tracker. The Trello board keeps its cards where they are. Do not offer
or perform such a copy.

## Prerequisites

- Trello MCP server configured and reachable in the runtime environment. The `trello`
  preset is Atlassian's official Trello Remote MCP: Streamable HTTP at
  `https://mcp.trello.com/v1` with **OAuth 2.1 DCR** (browser consent on first use).
  No `TRELLO_API_KEY` or `TRELLO_TOKEN` is stored in `ai-specs.env`, and no `npx` or
  Node.js runtime is required.
- On session start, read `board_id` from `[recipes.tracker-flow.config]` in
  `ai-specs/ai-specs.toml`. The official MCP accepts an **8-char shortLink** (e.g.
  `7WKHD7dO`), a **Trello board URL** (`https://trello.com/b/<shortLink>/...`), or a
  **board ARI** (`ari:cloud:trello::board/workspace/<workspaceId>/<boardId>`). It does
  **not** accept a bare 24-hex legacy objectId.
- The board identifier is available either in recipe config (`board_id`) or in the
  bootstrap marker file (`<AI_SPECS_HOME>/cache/projects/<hash>-<name>/.recipe/tracker-flow/bootstrap-ready`;
  legacy project-local fallback: `.recipe/tracker-flow/bootstrap-ready`).
- Only use the board-scoped tools and actions listed below. Forbidden tools and
  forbidden actions MUST NOT be invoked. See Board Isolation below.

## Configuration

| Field | Required | Default | Description |
|---|---|---|---|
| `board_id` | Yes (`required_when provider = "trello"`) | — | Trello board identifier accepted by `https://mcp.trello.com/v1`: 8-char shortLink (e.g. `7WKHD7dO`), board URL (`https://trello.com/b/<shortLink>/...`), or board ARI (`ari:cloud:trello::board/workspace/<workspaceId>/<boardId>`). Bare 24-hex legacy objectIds are rejected. |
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

## Template

When creating or updating a Trello card body, resolve the template in order:
1. `[recipes.tracker-flow.config].item_template` (when configured)
2. `ai-specs/recipes/tracker-flow/card-template.md` (materialized for `provider = "trello"`)
3. Bundled `templates/trello-card.md` (or shared `templates/card-*.md` for type-specific items)

---

## Board Isolation

The official Trello MCP (`https://mcp.trello.com/v1`) is stateless and groups actions
under domain tools instead of a stateful active-board setter. The recipe enforces
board isolation so that the agent never reads or mutates Trello data outside the
configured `board_id`. Every capability MUST comply with these rules.

### Forbidden Tools

| Tool | Restriction | Rationale |
|---|---|---|
| `trelloReadWorkspace` | **Forbidden** — never invoke | Enumerates workspaces/boards outside the configured board; leaks scope |
| `trelloReadInbox` | **Forbidden** — never invoke | Reads personal inbox outside the configured board; leaks scope |
| `trelloWriteInbox` | **Forbidden** — never invoke | Mutates personal inbox outside the configured board |
| `trelloReadPlanner` | **Forbidden** — never invoke | Reads personal planner outside the configured board; leaks scope |
| `trelloWritePlanner` | **Forbidden** — never invoke | Mutates personal planner outside the configured board |

If a step references one of these tools, the call MUST be skipped and a warning emitted
to stderr. Violations MUST be logged to `.recipe/tracker-flow/warnings.log`.

### Restricted Tools

| Tool | Allowed actions | Forbidden actions |
|---|---|---|
| `trelloReadBoard` | `get`, `list_labels`, `list_custom_fields`, `list_activity` (always with configured `boardId`) | NEVER `action="list"` or `action="list_by_workspace"` |
| `trelloSearch` | `search_cards` with `boardIds: [<boardARI>]` | NEVER `action="search_boards"` and NEVER `action="search_cards"` without `boardIds: [<boardARI>]` |
| `trelloWriteBoard` | `create_label`, `update_label` (with `boardId=<boardARI>`) | NEVER `action="create"`, `action="update"`, or `action="archive"` |
| `trelloWriteCard` | `create`, `update`, `move`, `archive`, `mark_done`, `attach_label`, `detach_label`, `add_comment`, `update_comment` (with ARIs) | NEVER `action="move"` with a foreign `boardId` (omit `boardId` to stay on the configured board) |

Violations MUST be skipped, warned on stderr, and logged to
`.recipe/tracker-flow/warnings.log`.

### Session Board Resolution

Because the official MCP is stateless, every session resolves and caches the canonical
board identity once before any other Trello call:

1. Read `board_id` (8-char shortLink, board URL, or board ARI) from
   `[recipes.tracker-flow.config]` in `ai-specs/ai-specs.toml` (or the bootstrap marker).
2. Call `trelloReadBoard(action="get", boardId=<configured board_id>)` once per session
   to verify access and resolve:
   - the canonical board ARI (`id`, e.g. `ari:cloud:trello::board/workspace/<workspaceId>/<boardId>`),
   - `objectId`, `shortLink`, and `url`,
   - the first 25 open `lists[]` (`id`, `name`).
   If `listsHasMore` is true, paginate via
   `trelloReadList(action="list_by_board", boardId=<boardARI>)`.
3. If the call fails or access is denied, log a warning with timestamp and capability
   name to `.recipe/tracker-flow/warnings.log`, then skip Trello operations for this
   session.

### Card Board Validation

Before updating, moving, or commenting on any card given by URL or ARI, the agent MUST:

1. Call `trelloReadCard(action="get", cardIdOrUrl=<card URL or ARI>)`.
2. Verify the returned `boardId` (or `board.id`) equals the configured board's
   canonical ARI (`<boardARI>`).
3. On mismatch, log a warning to `.recipe/tracker-flow/warnings.log` with card ID and
   board ARI, then abort the operation.

---

## Trello capability mapping

The shared workflow names the steps; these are the exact verified
`https://mcp.trello.com/v1` calls for each. Write actions require **ARIs** (`cardId`,
`listId`, `labelId`), never bare URLs or shortLinks.

- **Session bootstrap.** Run session board resolution (`trelloReadBoard(action="get", boardId=<configured board_id>)`, plus `trelloReadList(action="list_by_board", boardId=<boardARI>)` when `listsHasMore` is true). Fetch cards in `default_list` and `review_list` with `trelloReadCard(action="list_by_list", listId=<listARI>)` (or `trelloReadCard(action="list_by_board", boardId=<boardARI>)`). Match on labels, keywords, or change references in comments (`trelloReadCard(action="list_comments", cardId=<cardARI>)`) and descriptions. When searching, use `trelloSearch(action="search_cards", query=..., boardIds=[<boardARI>])` only.
- **Item link.** Run session board resolution. When a candidate card is given by URL or ARI, run card board validation (`trelloReadCard(action="get", cardIdOrUrl=...)`). When a card exists, post the linking comment with `trelloWriteCard(action="add_comment", cardId=<cardARI>, text=...)`. When none exists, create the card from a template in `default_list` with `trelloWriteCard(action="create", listId=<listARI>, ...)` and post the linking comment. Record the link with `ai-specs changes tracker --root "$PWD" --link <card-id> --url https://trello.com/c/...`.
- **State sync.** Run session board resolution and card board validation. Resolve the target list ARI from the cached `lists[]` (or `trelloReadList(action="list_by_board", boardId=<boardARI>)`). Move the card with `trelloWriteCard(action="move", cardId=<cardARI>, listId=<listARI>)` — **omit `boardId`** so moves stay strictly on the configured board. Update phase labels with `trelloReadBoard(action="list_labels", boardId=<boardARI>)`, `trelloWriteBoard(action="create_label" | "update_label", boardId=<boardARI>, ...)` when needed, and `trelloWriteCard(action="attach_label" | "detach_label", cardId=<cardARI>, labelId=<labelARI>)`. Post the phase-transition comment with `trelloWriteCard(action="add_comment", cardId=<cardARI>, text=...)`. If the target list is missing, warn, skip the move and continue with the label update.
- **Progress comment.** Run session board resolution and card board validation, then post with `trelloWriteCard(action="add_comment", cardId=<cardARI>, text=...)`.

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

- **card_id**: `<card objectId or ARI>`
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
  --write '{"kind":"bind","item_id":"<card-id>","url":"https://trello.com/c/...","native_type":"card","state":"in-progress","provider":{"list":"<list name>"}}'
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
recipe (and `[config.reconcile_providers.trello]`). Observations for Trello are
produced by `trelloReadCard(action="get", cardIdOrUrl=<card URL or ARI>)`, validated
against the configured board's canonical ARI, with the list name resolved through the
cached `lists[]` or `trelloReadList(action="list_by_board", boardId=<boardARI>)`.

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
  "item_id": "<card-id>",
  "observed_at": "<RFC3339 UTC stamp of this read>",
  "event": "<the event you observed, e.g. delivery>",
  "properties": { "list": "<list name you read>" }
}
```

---

## Trello MCP tools reference

| Tool | Actions | Purpose | Board Isolation |
|---|---|---|---|
| `trelloReadBoard` | `get`, `list_labels`, `list_custom_fields`, `list_activity` | Resolve canonical board ARI, lists, labels, custom fields, and board activity. | Always pass configured `boardId`. NEVER `list` or `list_by_workspace`. |
| `trelloReadList` | `list_by_board`, `get`, `list_activity` | Paginate open lists (when `listsHasMore` is true) and inspect list activity. | Always pass `<boardARI>` or a list ARI on that board. |
| `trelloReadCard` | `get`, `list_by_board`, `list_by_list`, `list_comments`, `list_activity` | Read cards, validate card board ARI, fetch comments and activity. | Always verify `boardId`/`board.id == <boardARI>`. |
| `trelloWriteCard` | `create`, `update`, `move`, `archive`, `mark_done`, `attach_label`, `detach_label`, `add_comment`, `update_comment` | Create, update, move, archive, label, and comment on cards. | Requires ARIs. On `move`, NEVER pass a foreign `boardId` (omit `boardId`). |
| `trelloWriteBoard` | `create_label`, `update_label` | Create or update labels on the configured board. | Always pass `boardId=<boardARI>`. NEVER `create`, `update`, or `archive`. |
| `trelloReadChecklist` / `trelloWriteChecklist` | checklist actions | Read or update checklists on cards belonging to the configured board. | Validate the parent card's board ARI first. |
| `trelloSearch` | `search_cards` | Scoped card search when needed. | MUST pass `boardIds: [<boardARI>]`. NEVER `search_boards` or omit `boardIds`. |

## Trello forbidden calls

- **Forbidden tools (never invoke):** `trelloReadWorkspace`, `trelloReadInbox`,
  `trelloWriteInbox`, `trelloReadPlanner`, `trelloWritePlanner`.
- **Forbidden actions on restricted tools:** `trelloReadBoard(action="list" | "list_by_workspace")`,
  `trelloSearch(action="search_boards")`, `trelloSearch(action="search_cards")` without
  `boardIds: [<boardARI>]`, `trelloWriteBoard(action="create" | "update" | "archive")`,
  and `trelloWriteCard(action="move")` with a foreign `boardId`.
