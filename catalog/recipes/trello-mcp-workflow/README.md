# Trello MCP Workflow

Automated Trello board integration for ai-specs projects.

## Installation

```bash
ai-specs recipe add trello-mcp-workflow
ai-specs recipe init trello-mcp-workflow
```

This installs:

- **Skill**: `trello-mcp-workflow` — runtime skill with 4 capabilities (session-bootstrap, card-linking, state-sync, progress-comment).
- **Templates**: `card-feature.md`, `card-bug.md`, `card-spike.md`, `card-epic.md`, `card-handoff.md` — Trello card description templates.
- **Command**: `trello-workflow` — quick-reference command file for agents.

`ai-specs recipe add` only declares the recipe in `ai-specs/ai-specs.toml` and writes placeholder config.
`ai-specs sync` materializes the bundled assets.
`ai-specs recipe init trello-mcp-workflow` prints a read-only setup brief so the
project can confirm `board_id`, list mappings, and MCP readiness before sync.

## Template override ownership

The card templates are governed `condition = "not_exists"` overrides. Sync records
the last CLI-written bytes in `[managed.*]` in `ai-specs/.ai-specs.lock`:

| State / policy | Behavior |
|---|---|
| Managed current | No rewrite and no warning. |
| Managed stale + `auto` (default) | Refresh from the current catalog and update the lock. |
| Managed stale + `confirm` or `never-force` | Preserve and warn; refresh explicitly when ready. |
| User-modified or untracked custom | Preserve and warn; never force-overwrite. |

To intentionally replace a customized template, delete that target and sync:

```bash
rm ai-specs/recipes/trello-mcp-workflow/overrides/templates/card-feature.md
ai-specs sync
```

Runtime hook scripts follow gate provenance instead of template policy. Sync
records a baseline of the exact bytes the CLI last rendered for each generated
hook; a byte mismatch or missing baseline is preserved with a warning, and an
explicit refresh (`ai-specs sync --refresh-gates`, or `rm <hook> && ai-specs sync`)
replaces a customized hook only after its exact pre-refresh bytes are saved to a
cache-only immutable backup. The ownership policy for templates is separate.

## Configuration

Add configuration under `[recipes.trello-mcp-workflow.config]` in `ai-specs/ai-specs.toml`:

| Field | Required | Default | Description |
|---|---|---|---|
| `board_id` | Yes | — | Trello board ID for the project. |
| `default_list` | No | `In Progress` | List name where new cards are created. |
| `epic_list` | No | `Epic` | List name where epic-type cards are placed. |
| `gate_mode` | No | `warn` | **Deprecated compatibility only.** Legacy `off` / `warn` / `always`; the Trello tracker is advisory and never blocks source changes. Consulted only when `ledger_mode` is unset; prefer `ledger_mode`. |
| `ledger_mode` | No | `ask` | **Canonical** Tracker mode: `always` / `ask` / `off`. `always` is the strictest verdict (the Plan Build `work-start` checkpoint may still block on it); `ask` prompts per checkpoint (opt-out is lifecycle-scoped); `off` skips the Tracker checkpoints; `warn` is the deprecated report-only value. Tracker checkpoints never block: a `block` / `ask` / `needs-item` verdict is reported and the host continues. Overrides `gate_mode`. |
| `reconcile` | No | — | Declarative remote-reconciliation mapping (`scope_field`, `max_age_seconds`, `expectations`). The recipe schema validates the declared shape and sync carries the project's block through unchanged. The Go gate reads only the project manifest, so an unbound block means every comparison is `unconfigured`, never a default. |

### Example

```toml
[recipes.trello-mcp-workflow]
enabled = true
version = "1.4.0"

[recipes.trello-mcp-workflow.config]
board_id = "69ec097f13e2d38ecd89a557"
```

The optional remote-reconciliation mapping declares which config fields a
comparison may read, is validated on load/sync (unknown keys, wrong types, or an
expectations list over the bound are rejected), and can be set with
`ai-specs recipe configure trello-mcp-workflow --set 'reconcile={...}'`:

```toml
[recipes.trello-mcp-workflow.config.reconcile]
scope_field = "board_id"
max_age_seconds = 900

[[recipes.trello-mcp-workflow.config.reconcile.expectations]]
event = "delivery"
property = "list"
config_field = "default_list"
```

## Tracker-domain adapter

This recipe is a **Tracker-domain adapter**: it provides the `tracker` capability
and extends the one autonomous Go ledger by *mapping*, never by grading. The
mapping is declarative data in `[config.reconcile]` — it names the config field
that carries the scope and, per event, the neutral property each native value must
show. The Go core reads only the project manifest and hardcodes no Trello field,
list, or property name, so another provider (Jira, Linear) can declare the same
shape and feed the same neutral expectation/observation comparator.

Adapter mapping and Tracker-domain policy are separate surfaces. `ledger_mode` /
`gate_mode` decide *when* the ledger speaks and live in `[config.<recipe>]`;
`[config.reconcile]` only declares *what* the recipe maps. The mapping surface
rejects a policy key, and an unbound mapping is an explicit `unconfigured`, never
a default.

## Card-per-change contract

The change-to-item link is the ledger row `ai-specs changes tracker --link` records:

```bash
ai-specs changes tracker --root "$PWD" --link <24-hex> --url https://trello.com/c/...
```

A `## Tracker` section in `proposal.md` (fallback `tasks.md`) is **optional**: a
human-facing restatement of the recorded link for readers, never a field to fill
in and never a step. When a change carries one, this is its presentation shape:

```markdown
## Tracker

- **card_id**: `<24-hex>`
- **url**: https://trello.com/c/...
```

No link is written there and nothing requires it: the ledger row above is the
link. Neither that section nor the `tracker.none` exemption is the grader or an
evidence side — no host reads a document to decide whether a change is linked, so
no plan text can contest a recorded link (T10). The ledger is
the only authority: the `tracker-card-gate` hook reports the `apply-start` /
`pr-review` Go verdict (advisory, never blocking), and `doctor`
renders its finding. The only documented exemption is
`openspec/changes/<slug>/tracker.none` (conceptual name `tracker:none`) with a
one-line reason — logged and rare. Archives are grandfathered.

The global contract is also declared in `openspec/config.yaml` under `tracking:`
(soft guidance for SDD agents). Operational `ledger_mode` / `gate_mode` /
`board_id` still come from recipe config in `ai-specs.toml`.

## Gate modes

The ledger is the only grader. The five checkpoints (`work-start`, `apply-start`,
`pr-review`, `pre-merge`, `archive-close`) all reach the same verified Go
`--ledger` predicate; this recipe only supplies the mode and the hooks.

**Every Tracker verdict is advisory.** The Trello-recipe hooks (path
`apply-start`, shell `pr-review`) and the direct lifecycle host (`pre-merge`)
report a Go `block` / `ask` / `needs-item` on stderr and still
exit `0` — they never block a source change or a lifecycle boundary. Only the
Plan Build `work-start` host keeps its own blocking authorization, separately.
A Tracker non-zero verdict is informational; do not stop unrelated source work
on it.

### Tracker lifecycle host (`pre-merge`)

The `pre-merge` checkpoint is Plan Build-independent: the
`ai-specs tracker-card-gate` verb grades it with **no `openspec/` tree**. It is
also advisory —
it reports every verdict and exits `0`, so a lifecycle check never blocks merge
or close. Run its direct host mode at the lifecycle boundary — it is the generic
command a future Jira/Linear recipe reuses unchanged:

```bash
ai-specs tracker-card-gate --root "$PWD" --checkpoint pre-merge <slug>
```

`--root` is required (the resolved project root, never the process cwd) and the
slug is optional. `--stage pre-merge` remains a compatibility alias for
`--checkpoint pre-merge`.

**`archive-close` is not a host checkpoint.** Tracker item closure is recorded by
`ai-specs worktree-cleanup` after the merge, so `--checkpoint archive-close` and
`--stage pre-archive` are usage errors that name that replacement (T10). The
`archive-close` ledger checkpoint itself stays: cleanup writes it, and it is
tracker item closure, never an OpenSpec archive — it never moves
`openspec/changes/<slug>/` and never infers closure from archive state. The host
is acquisition only (JSON bridge): no provider write, no network, no second
grader.

This host and the ledger it calls are the generic Tracker domain, not Trello. A
provider recipe contributes **only** its `[config.reconcile]` native-state mapping:
provider recipes do not enable, configure, or implement the ledger, and they never
grade.

| Mode | Behavior |
|------|----------|
| `off` | Tracker checkpoints skip (doctor still reports the witness). |
| `ask` (default) | Prompt at each checkpoint; an explicit opt-out is lifecycle-scoped. |
| `warn` (deprecated) | stderr verdict, never blocks. |
| `always` | Strictest verdict; the Plan Build `work-start` checkpoint may still block on it. Tracker checkpoints report only. |

`ledger_mode` (enum `always|ask|off`, default `ask`, `warn` deprecated) is
canonical and wins whenever it is set. When it is unset the deprecated
`gate_mode` maps forward for compatibility: `off`→skip, `warn`→`warn`,
`always`→`always`. Neither value makes a Tracker checkpoint block: the strictest
Tracker behavior is still a reported verdict. The config section is the **witness-bound** recipe
(`recipes.<witness recipe_id>.config`), so a non-legacy provider recipe drives the
checkpoint; the `trello-mcp-workflow` literal is only the bridge's fallback when no
witness resolves. The worktree gate mode is never read. One-shot env override:
`TRACKER_LEDGER_MODE` (and the legacy `TRACKER_CARD_GATE_MODE`). What is product
work is the project's one product predicate (`gates.LoadProductScope` over the graded
paths outside the planning trees, minus `product_exclude`), not a folder list. The gate
**never** blocks `openspec/**` and **fails open** on a missing or unverified
binary, parse errors, or unavailable IO.

### The write surface

Items are opened, linked, closed, and exempted only by explicit writes — a parsed
`## Tracker` section never opens one, and grading never writes. `bind` is the one
verb that combines open and link.

**`bind` is the generic binding command** for SDD, ODD, and no-flow work alike: it
seeds the branch binding from a valid external tracker item with no `openspec/` (or
any other repository) artifact and no provider/network call:

```bash
ai-specs worktree-gate --ledger --checkpoint apply-start --ledger-mode warn \
  --project-root . \
  --write '{"kind":"bind","item_id":"<24-hex>","url":"https://trello.com/c/...","native_type":"card","state":"in-progress"}'
```

`bind` is open-if-absent plus link in one locked transaction: it creates the primary
item when the identity has none and records the supplied provider-neutral fields and
the open+link decisions either way. A `bind` that omits `change` is a deliberate
branch-level binding: it matches the single open row for the same common dir and
branch regardless of its stored change slug, refuses (fail closed, nothing persisted)
when several open rows exist, and otherwise opens a branch-only item — so external
binding works with no SDD/ODD/OpenSpec artifact. A `bind` that names the change keeps
the slug-keyed identity. A retried `bind` reports `unchanged` instead of duplicating,
and a closed row is never reopened — a later explicit `bind` opens a distinct new
primary (D17). Authoritative state stays in the existing Go
ledger at `<git-common-dir>/ai-specs/ledgers/tracker.json`; the command writes nothing
into the repository tree.

The explicit verbs remain available when a caller wants to control each step:

```bash
ai-specs worktree-gate --ledger --checkpoint apply-start --ledger-mode warn \
  --project-root . --write '{"kind":"open"}'
ai-specs worktree-gate --ledger --checkpoint apply-start --ledger-mode warn --project-root . \
  --write '{"kind":"link","item_id":"<24-hex>","url":"https://trello.com/c/...","native_type":"card","state":"in-progress","provider":{"list":"In Progress"}}'
ai-specs worktree-gate --ledger --checkpoint apply-start --ledger-mode warn \
  --project-root . --write '{"kind":"exempt","reason":"<first line of tracker.none>"}'
```

Tracker item closure is not a hand-written write: `ai-specs worktree-cleanup` records it after the merge (or `ai-specs changes tracker --root <root> --close` once the branch tip is proven merged). The host never grades an archive-close checkpoint.

`--write` and `--decide` are mutually exclusive. Success adds
`"write":{"kind":…,"applied":…,"reason":…}` to the verdict; the idempotent no-ops
are `already-open`, `unchanged`, and `already-closed`. A failed write (invalid
payload, lock timeout, ambiguous identity, store IO) persists nothing, reports
`worktree-gate: ledger --write failed: …` on stderr, and exits `2` with no stdout
JSON. Grade paths keep failing open.

### Evidence sides

`local` is the ledger's own store snapshot and is the only produced side (T10):
the change-to-item link is the recorded ledger row, so the `code` side (once the
change's `## Tracker` `card_id`) and the `pr:`-sourced `git` side stay in the
payload as unavailable, and no host reads a document. The `--evidence` `remote`
side stays **unwired**: remote reconciliation is a separate, explicit
`--reconcile` comparison documented in the `trello-mcp-workflow` skill, and the
grade path stays offline. The read-only `ai-specs tracker evidence` verb keeps its
acquisition behaviour for a caller that asks for it; no host feeds it to a grade.

Where a host finds `openspec/changes/<slug>/tracker.none`, it treats it as evidence
only (blank `code` side) and grades; it never records the exemption itself (R1). The
file is the human act and is never created, modified, or deleted by a host. Durable
recording is the explicit human/agent `--write '{"kind":"exempt","reason":"<one line>"}'`;
removing the file does not revoke a recorded exemption.

### Witness, store, and activation

The tracker recipe supplies configuration and provider-private values; it is not
the grader. Activation is proven by the durable binding witness `ai-specs sync`
writes at `<git-common-dir>/ai-specs/ledger/witness.json` (`bound` / `ambiguous` /
`unbound` / `declared-not-bound`). Only `bound` activates the ledger; a missing or
unreadable witness is dormant (`witness-missing`) and no provider is ever guessed.
The per-identity record lives at
`<git-common-dir>/ai-specs/ledgers/tracker.json`, written atomically; a branch reused
after its item closed opens a new item.

The ledger owes **no item on the declared integration branch**
(`[recipes.worktree-flow.config] integration_branch`): every checkpoint grades `allow`
(`integration-branch`) there, `doctor` shows no missing-item WARN, `ai-specs changes
tracker` reports `owed: nothing (integration branch)`, and `--link`, `--skip` and
`--decide` are refused there (exit 2). Link the card from the change worktree's `--root`.

Dormancy is visible through **`doctor` only** — the `tracker-ledger` check renders
`unbound` (INFO; WARN `run ai-specs sync` when the manifest enables a tracker recipe or
declares tracking, since the ledger then records nothing), `ambiguous` / `declared-not-bound` / missing witness / recorded
conflict (WARN), infrastructure failure (ERROR), plus an INFO when a bound witness has
no `plan-build-flow` recipe enabled (`work-start is unhosted`; the other four
checkpoints keep grading). The runtime brief gains no
per-project dormancy line. The first slice records and reconciles evidence; it
performs **no** Trello MCP/API create, update, move, comment, or label call —
`always` blocks until an item is supplied, it does not create one. Provider item
vocabulary (board, lists, labels, card type) stays in `[config.*]` and out of the
ledger core item fields and the `## Tracker` contract.

Dual hooks share one CLI verb: `tracker-card-gate` (Edit/Write/…) and
`tracker-card-gate-shell` (Bash/Shell/…) both exec `ai-specs tracker-card-gate`,
and the event on stdin decides the checkpoint. Both are declared
`blocking = false`: their metadata is advisory, matching the verb's advisory
verdicts. No `.sh` launcher is materialized into `ai-specs/recipes/`.

## Residual platform gaps

- **Cursor**: no pre-file-write hook — file-write matcher is skipped; shell id
  registers as `beforeShellExecution`.
- **OpenCode**: primary-agent pre-tool-use only — not subagent/MCP tool calls.
- **pi / omp**: this-process only — child processes are not covered.
- **MCP interception**: explicitly **not** implemented. Do not claim the gate
  prevents Trello MCP misuse; brief + skill anti-bypass cover that surface.

## Live evals (manual / nightly)

```bash
EVALS_LIVE=1 ./tests/evals/run-live-trello.sh
```

Not wired into `./tests/validate.sh`. See `tests/evals/scenarios/trello-mcp-workflow/`.

## Ceremony vocabulary note

Ceremony/depth classification lives in `plan-build-flow`, in `openspec` mode only
(depth tiers `Light` / `Standard`; `Full` was removed, and `odd` mode has no tier). The legacy `trivial` / `local_fix` / `behavior_change` /
`domain_change` vocabulary is retired; see the `plan-build-flow` spec for the
retirement and migration mapping.
