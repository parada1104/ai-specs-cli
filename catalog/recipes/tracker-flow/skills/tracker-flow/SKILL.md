---
name: tracker-flow
description: >
  Provider-neutral tracker workflow for ai-specs projects. Provides session
  bootstrapping, item linking, state synchronization, progress comments and
  ledger checkpoints for the tracker bound by [recipes.tracker-flow.config]
  provider (trello, linear, jinna or jira). The provider adapter in adapters/ supplies
  the MCP tools and provider rules.
license: MIT
metadata:
  author: ai-specs
  version: "2.0"
  scope: runtime
  auto_invoke:
    - "New structured change or feature request"
    - "Active change is missing a linked tracker item"
    - "Resuming work on a change with a stale or unknown tracker item"
    - "Reconciling the ledger item against live provider state"
---

# Tracker Flow

This skill is the shared workflow for every tracker provider. It owns the item
vocabulary (tracker item, state, progress comment, ledger checkpoint) and the
link/sync/report steps. Provider specifics live in one adapter, selected by
`provider`:

| `provider` | Adapter | Item kind | Transport |
|------------|---------|-----------|-----------|
| `trello` (default) | [`adapters/trello.md`](adapters/trello.md) | Trello card | Atlassian official Trello Remote MCP (`https://mcp.trello.com/v1`, HTTP, OAuth 2.1 DCR) |
| `linear` | [`adapters/linear.md`](adapters/linear.md) | Linear issue | Official Linear Remote MCP (`https://mcp.linear.app/mcp`, HTTP, OAuth 2.1 DCR) |
| `jinna` | [`adapters/jinna.md`](adapters/jinna.md) | OpenProject work package | OpenProject native HTTP OAuth MCP (`${OPENPROJECT_BASE_URL}/mcp`, folded into `tracker-flow`) |
| `jira` | [`adapters/jira.md`](adapters/jira.md) | Jira issue | Atlassian Remote MCP v2 (`https://mcp.atlassian.com/v2/mcp`, HTTP, OAuth 2.1 DCR) |

Read `provider` from `[recipes.tracker-flow.config]` in `ai-specs/ai-specs.toml`
first, then read the matching adapter and follow its tool names, guards and
configuration. Stop with the exact blocker when the adapter's MCP server is not
configured or not reachable.

## Scope boundary (S5)

The tracker-flow recipe never migrates, copies or moves existing items between
providers. It does not copy Trello boards or cards into Linear, and it does not
copy Linear issues into Trello or OpenProject. Switching `provider` starts fresh in
the new tracker, and the old tracker keeps its items where they are. Do not offer
or perform such a copy.

## Prerequisites

- The bound provider's MCP server is configured and reachable in the runtime
  environment (see the adapter).
- The project config is valid for the bound provider (for example `board_id` for
  trello, `team_key` for linear, `project_key` for jira). `ai-specs sync` validates it through the
  `validate-config` hook.
- Only the tools named in the adapter are used. Any tool the adapter forbids is
  never invoked.

## Configuration

| Field | Providers | Description |
|---|---|---|
| `provider` | all | `trello` (default), `linear`, `jinna` or `jira`. Selects the adapter. |
| `item_template` | all | Optional path strictly inside the project root overriding the materialized provider template. |
| `ledger_mode` | all | **Canonical** Tracker mode: `always` / `ask` / `off` / `warn` (deprecated). Tracker checkpoints never block: a `block` / `ask` / `needs-item` verdict is reported and the host continues. |
| `gate_mode` | all | **Deprecated compatibility only**, consulted only when `ledger_mode` is unset. Prefer `ledger_mode`. |
| `reconcile` | all | Declarative remote-reconciliation mapping (`scope_field`, `max_age_seconds`, `expectations`). Per-provider mappings live in `[config.reconcile_providers.{trello,linear,jinna,jira}]` and `ai-specs sync` stamps the active one into `[recipes.tracker-flow.config.reconcile]`; an explicit project block overrides it. |

Provider-specific keys (`board_id`, `default_list`, `review_list`, `done_list`,
`published_list`, `board_isolation`, `team_key`, `project`, `project_key`,
`jira_default_status`, `jira_review_status`, `jira_done_status`) are documented in the
adapter for that provider. Configuration is read from
`[recipes.tracker-flow.config]` in `ai-specs/ai-specs.toml`.

## Session bootstrap

Trigger: session start when the bootstrap marker exists under the project cache
(`<AI_SPECS_HOME>/cache/projects/<hash>-<name>/.recipe/tracker-flow/bootstrap-ready`;
legacy project-local fallback `.recipe/tracker-flow/bootstrap-ready`), or when the
agent explicitly starts the bootstrap. The marker is written only for provider
`trello`; other providers bootstrap from config.

1. Run the adapter's provider guard first (for trello, session board resolution). If
   it fails and provider calls are skipped, end the bootstrap gracefully.
2. Read the provider settings from `[recipes.tracker-flow.config]`.
3. Query the tracker for structure (the adapter names the calls: board/team/project
   context and its workflow states or lists).
4. Detect the active item: fetch the items in the active states/lists the adapter
   names, and match on labels, keywords in titles, or change references in comments
   and descriptions. If several candidates match, prefer the most recent activity.
5. Present the recommended next task: item title and identifier, current state,
   current phase label, and a suggested action (continue phase, start next phase,
   review).
6. Keep the structured primitives (item id, state id, label ids) in the session
   context so later steps do not re-query them.
7. Graceful degradation: if a provider call fails, emit a warning to stderr, continue
   without tracker context and log the failure to
   `.recipe/tracker-flow/warnings.log`.

## Item link (`ai-specs changes tracker`)

Trigger: a new structured change or feature request.

1. Detect whether an item is already linked: read the recorded link with
   `ai-specs changes tracker --root "$PWD" --json` (the ledger row is the link, not a
   document). Search recent comments on candidate items for references to the
   branch or the change folder path, when the project keeps one.
2. If an item exists, post a structured linking comment with the change name, the
   branch, the change folder path (relative to the project root) when there is one,
   and the expected artifacts.
3. If no item exists, create one from a bundled template in the provider's initial
   state (the adapter names the state or list). Template type: `feature`, `bug`,
   `spike`, `epic` or `handoff`. Then post the same linking comment.
4. Record the link through the CLI before apply/production work (optionally capturing
   the initial provider state and opaque provider metadata):

   ```bash
   ai-specs changes tracker --root "$PWD" --link <item-id> --url <url> [--state <state>] [--provider-json '<json>']
   ```

5. Only omit an item by recording the decline with
   `ai-specs changes tracker --root "$PWD" --skip`. Log the exemption. This is rare:
   declining item creation without a recorded decline is not a free pass. No grader
   reads a `tracker.none` file.

6. Lifecycle maintenance commands:

   ```bash
   ai-specs changes tracker --root "$PWD" --coverage
   ai-specs changes tracker --root "$PWD" --branch <branch> --close [--merged-sha <sha>]
   ai-specs changes tracker --root "$PWD" --branch <branch> --abandon --reason '<reason>'
   ai-specs changes tracker --root "$PWD" --compact [--dry-run]
   ```

A `## Tracker` section in `proposal.md` (fallback `tasks.md`) may restate the link
for humans. It is **artifact sugar only**: presentation, never authority, and never read as evidence; the ledger row is the link, no host grades that
text, and it never opens or binds a ledger row.

### Templates

Resolve the provider-native body template in order:
1. `[recipes.tracker-flow.config].item_template` (when set, strictly inside the project root)
2. Materialized provider template under `ai-specs/recipes/tracker-flow/`:
   - `trello` → `card-template.md` (`templates/trello-card.md`)
   - `linear` / `jira` → `issue-template.md` (`templates/linear-issue.md` or `templates/jira-issue.md`)
   - `jinna` → `work-package-template.md` (`templates/jinna-work-package.md`)
3. Bundled recipe default (and type-specific `ai-specs/recipes/tracker-flow/templates/card-*.md`).

Type-specific templates install to `ai-specs/recipes/tracker-flow/templates/`:

| Template | File | Use Case |
|---|---|---|
| Feature | `card-feature.md` | New capabilities, commands, recipes, skills. |
| Bug | `card-bug.md` | Regressions or fixes with reproduction steps. |
| Spike | `card-spike.md` | Research with go/no-go conclusion. |
| Epic | `card-epic.md` | Grouping items; no direct code implementation. |
| Handoff | `card-handoff.md` | Session continuity between agents. |
| Decision | `card-decision.md` | Tradeoff recorded in the canonical decision store. |

The file names keep the `card-` prefix for compatibility; the content applies to
any provider's item.

## State sync

Trigger: a phase transition defined by the project's workflow (for example design →
implementation → review → done).

1. Identify the linked item from the session context or change metadata. Run the
   adapter's guard before any read or write on it.
2. Resolve the target state through the adapter's mapping (phase to state or list).
3. Move the item to the target state with the adapter's transition call.
4. Update the phase label through the adapter, when the provider has labels.
5. Post a phase-transition comment.

If the target state does not exist in the provider, emit a warning, skip the move,
continue with the label update, and log the failure to
`.recipe/tracker-flow/warnings.log`. The phase mappings are project-specific and set
in the adapter or the project conventions.

## Progress comment

Trigger: after significant implementation milestones or at project review points.

1. Identify the linked item and run the adapter's guard.
2. Collect progress data (changed files, test results, review notes) from the
   workspace. If a source is unavailable, mark that section `unavailable`.
3. Post a structured comment:

   ```markdown
   ## Progress: {phase}

   **Status**: {description of current state}
   **Files Changed**: {count} files — added: {list}, modified: {list}, removed: {list}
   ```

## Ledger checkpoints

The ledger is the only grader. Its checkpoints (`work-start`, `apply-start`,
`pr-review`, `pre-merge`, `archive-close`) are provider-neutral and run on the same
verified Go predicate. The tracker host only supplies the mode and the hooks.

- **Every Tracker verdict is advisory.** A `block` / `ask` / `needs-item` verdict is
  reported on stderr and the host exits `0`. It never blocks source changes, a merge,
  a close or unrelated work.
- **`work-start` speaks once.** The hook reports a branch with no recorded item or
  decline on its first product write, then stays silent about it until `pr-review`.
  Answer that notice when it appears: link the item or record the human's decline.
- **Activation** is proven by the binding witness that `ai-specs sync` writes. A
  missing or unreadable witness means the ledger is dormant. No provider is guessed.
- **Explicit writes only.** Items are opened, linked, closed and exempted by explicit
  writes. `bind` combines open and link:

  ```bash
  ai-specs worktree-gate --ledger --checkpoint apply-start --ledger-mode <mode> \
    --project-root <root> \
    --write '{"kind":"bind","item_id":"<item-id>","url":"<url>","native_type":"<item-kind>","state":"in-progress","provider":{}}'
  ```

  The `provider` object is an opaque snapshot the Go core stores without reading. Its
  fields belong to the adapter, never to the ledger core. `native_type` is the
  adapter's item kind as a JSON string (`"card"` for trello, `"issue"` for linear/jira, `"work-package"` for jinna).
- **Ask path (`ledger_mode = ask`).** The gate can return `needs-item` (decision
  `ask`). The options are to create or link the provider item and then bind it locally, or to
  record the human's explicit decline once with
  `--decide '{"checkpoint":"apply-start","kind":"opt-out","choice":"continue"}'`. The
  decline is lifecycle-scoped and is **not repeated** at every checkpoint; it is never inferred. Without a terminal the prompt is
  advisory and records nothing.
- **Lifecycle host.** The `pre-merge` checkpoint has its own verb:

  ```bash
  ai-specs tracker-card-gate --root "$PWD" --checkpoint pre-merge <slug>
  ```

  `--root` is required and is the resolved project root. The slug is optional.
- **Tracker item closure is not a host checkpoint.** `ai-specs worktree-cleanup` records it
  after the merge. `--checkpoint archive-close` and `--stage pre-archive` are usage
  errors that name that replacement.
- **Ledger state** stays in `<git-common-dir>/ai-specs/ledger/state.json` (v2 unified store;
  `ledgers/tracker.json` is a read-only legacy predecessor only). Closed rows and targets
  archive to `<git-common-dir>/ai-specs/ledger/archive/YYYY-MM.json` via
  `ai-specs changes tracker --compact`. Nothing is written into the repository tree.

Provider adapters only map native state (see Remote reconciliation). They never
enable, configure or implement the ledger, and they never grade items.

## Remote reconciliation (explicit, off the hot path)

Reconciling against what the provider reports is a separate, explicit comparison.
The agent reads the item through the adapter's MCP calls and the Go gate compares the
observation with the recipe's expectations. It is never automatic and never a
provider write. It is a sidecar: the graded exit code does not change.

1. **Observe through the adapter** (its guard still applies). Report only what you
   actually read, never the state you expected.
2. **Write the observation payload outside the repository** (for example to
   `$(mktemp)`). It is a closed shape: `provider_id`, `scope`, `item_id`,
   `observed_at`, `event`, `properties`. Unknown keys are rejected. `observed_at` is
   the moment of the read. The payload has a size budget of 1048576 bytes; a larger
   file is `observation-invalid`.
3. **Compare with the gate**, naming the event:

   ```bash
   ai-specs worktree-gate --ledger --checkpoint apply-start --project-root "$PWD" \
     --reconcile "$OBSERVATION" --reconcile-event delivery
   ```

   Reconciliation is read-only: it refuses `--write` or `--decide` in the same call
   (exit 2), never writes the store and never resolves a decision. The Go ledger stays **provider-neutral** and performs **no provider write**; provider calls live only in the adapter.

4. **Read the sidecar** (top-level `reconcile` key of the verdict JSON):

   | Outcome | Meaning | Next step |
   |---|---|---|
   | `agree` | Every declared property matches for the requested event, and the observation reported that event. | Conditional expectation met. Not proof of delivery. |
   | `unconfigured` | The mapping, a config value it selects, or the recipe's enabled state is missing. | Re-run `ai-specs sync`; read `detail`. |
   | `unmapped-event` | No expectation is declared for the requested event. | Pending: declare the mapping or drop the request. |
   | `event-mismatch` | The observation reports a different (or no) event. | Never treat the requested event as observed. |
   | `observation-invalid` | Missing, malformed, oversized or unknown keys. | Fix the acquisition; nothing was compared. |
   | `unbound-identity`, `identity-mismatch` | No bound item, or the observation is for another provider, scope or item. | Fix the binding or the observation. |
   | `stale-observation`, `future-observed-at`, `invalid-observed-at`, `invalid-window`, `invalid-clock` | Freshness problem. | Re-read; bind a positive `max_age_seconds` no larger than `9223372036`. |
   | `missing-property`, `property-mismatch` | A declared property was not reported or holds another value. | Present the discrepancy as a pending explicit decision. |

Only `agree` is provider-backed compliance. A selected event is never evidence that it happened, and a
local property match is not a merge or release verification.

**Pending decisions.** Every non-agreeing outcome is a pending explicit decision. Present
the outcome, the requested event against the observed event, the bound identity
(`provider_id`, `scope`, `item_id`; an empty `item_id` means nothing was bound, never
borrow another item's id), the observation age against `max_age_seconds` (unknown is
reported as unknown), and the `findings` verbatim. Then ask exactly one question with
these resolutions: **fix remote state and re-observe**, **record observed state as
truth** (only the human chooses it, and the agent then writes the explicit ledger
record), or **leave pending**. Hard rules:

- No inferred consent: an unanswered or defaulted prompt is not a yes.
- No provider mutation before an explicit human choice.
- Unrelated work continues: a pending decision suspends only the disputed action.
- Headless or unavailable UI leaves the decision pending.

- **Closed items after a merge are locally corroborated.** D17 keeps a closed row out of the primary slot, so a merge comparison has no bound item by default. It binds one only when the observation's `item_id` matches exactly one locally stored closed row for the current identity: that corroborated row is compared read-only, never reopened, and never selected for new work. An id with no local match, or with more than one, stays `unbound-identity` and is presented as a pending decision, never guessed and never trusted from the provider alone.

**Declared mapping.** Each expectation means "when the caller asks about `event`, the property `property` must show the value configured in `config_field`". `config_field_when_set` is an optional conditional target: the merge expectation compares `published_list` when the project configured that list, and `done_list` otherwise. The recipe declares that condition, so a project configures list names only and never hand-authors which property maps to which list; no Published list is invented. `max_age_seconds` must be positive and at most `9223372036`; anything else is `unconfigured`, never a clamped default. The adapter of the bound provider holds its concrete mapping.

## Graceful degradation (general)

- A provider **availability** failure (MCP, network or API down) emits a warning to
  stderr and continues. It never blocks. Log to `.recipe/tracker-flow/warnings.log`
  with timestamp, capability and error detail.
- A **missing link** (no recorded link) is not an availability failure. Do not claim the
  provider is unavailable to skip it. Create or link the item and record it with
  `ai-specs changes tracker --link <id>`, or record the decline with `--skip`.
- If the provider's MCP server is unreachable, skip its calls for the rest of the
  session and log one warning.

## Item contract (provider-neutral)

- The configured tracker tracks state, priority, dependencies and PM visibility.
  The canonical store holds durable decisions and handoffs. Operational memory holds
  session continuity. SDD artifacts hold specs, design and tasks. Do not mix them: an
  item links to its decision or spec records; it does not duplicate them.
- Item types: `epic` (groups items, no direct code), `feature`, `bug` (with
  reproduction and a regression test), `spike` (go/no-go), `decision` (recorded in the
  canonical store) and `handoff` (session continuity).
- Every work item carries: Context, Objective (one sentence), Scope (checklist),
  Out of scope, Acceptance Criteria (verifiable), Dependencies and Notes.
- One session works one explicit request, one item or one change. A blocked item stays
  blocked while its dependencies are open. An item should link or name its SDD change.
- Before moving an item to review or done: verify the acceptance criteria, confirm
  the SDD artifacts if SDD was used, record decisions in the canonical store if they
  change project canon, and leave links to the PR, change, verify report or handoff.

Add to the item when applicable:

```markdown
- [ ] Change created in a dedicated worktree
- [ ] Proposal complete
- [ ] Specs complete
- [ ] Design complete
- [ ] Tasks complete
- [ ] Apply executed
- [ ] Verify report generated
- [ ] PR / merge done if applicable
- [ ] Change archived if applicable
```

## Working with the adapter

Board and list names, team keys, workflow states, identifiers and tool names are never
hardcoded here. Read them from `[recipes.tracker-flow.config]` and from the adapter.
The adapter owns every provider-specific rule: its MCP tools, forbidden or restricted
tools, guards, validation and reconcile mapping.
