# Delta for tracker-ledger

## MODIFIED Requirements

### Requirement: One primary item per work identity

The ledger MUST represent at most one primary (open) tracked item per work
identity. Work identity MUST be derived from the repository Git common dir and
the current short branch name, optionally enriched by an active change slug.
The ledger store MUST be the v2 file `<git-common-dir>/ai-specs/ledger/state.json`,
written atomically, with one section per domain: `tracker`, `worktree`, and `plan`.
A v1 file at that path MUST be normalized into sections on read and rewritten as v2
by the first write. `<git-common-dir>/ai-specs/ledgers/tracker.json` is only a
read-only migration source: rows it holds that `state.json` lacks are part of the
answer and the next write carries them into `state.json`, and it MUST never be
written. A missing store MUST read as an empty item set and a corrupt store MUST read
as unevaluable (never as a synthesized item). When identity cannot be derived —
detached HEAD, unborn branch, or no Git common dir — the verdict MUST be
`identity_unavailable`, never a heuristic substitution. A branch rename MUST produce
a new identity. The same branch checked out in two worktrees MUST be one identity (the
common dir is shared).

Change-slug enrichment MUST add the slug only when exactly one change folder
resolves for the identity, using archive-aware resolution (active
`changes/<slug>/`, else the latest dated `archive/YYYY-MM-DD-<slug>/`, else the
legacy undated `archive/<slug>/`). When several active change folders exist,
the identity MUST omit the slug and report a change collision. A stored slug
MUST NOT change when its folder is archived mid-item.

#### Scenario: Identity derived from common dir and branch

- GIVEN a repository with a named branch and zero or one active change folder
- WHEN the ledger derives work identity
- THEN the identity is the realpath of the Git common dir plus the current
  short branch, enriched with the change slug when exactly one folder resolves

#### Scenario: Detached HEAD is unavailable, not guessed

- GIVEN the working tree is in detached HEAD state
- WHEN the ledger derives work identity at a checkpoint
- THEN the verdict is `identity_unavailable` and no item is selected, created,
  or guessed

#### Scenario: Several active changes omit the slug

- GIVEN two active change folders exist for the current work
- WHEN the ledger derives work identity
- THEN the identity omits the change slug and the verdict reports a
  `change-ambiguous` collision

#### Scenario: Archived change keeps its slug

- GIVEN an open ledger item enriched with a change slug whose folder was
  archived mid-item
- WHEN the identity is re-derived
- THEN the stored slug is unchanged and the folder resolves through the
  archive-aware lookup

#### Scenario: The legacy tracker file is read-only

- GIVEN rows exist only in `ledgers/tracker.json`
- WHEN a checkpoint grades
- THEN those rows answer the grade, a note says they are part of the answer, and
  `tracker.json` is not modified

### Requirement: Modes always, ask, and warn with checkpoint-scoped opt-outs and warn-first adoption

The ledger SHALL accept the project modes `always`, `ask`, and `off`; `warn` SHALL be
accepted as a deprecated report-only value. `off` never reaches the grader: it
disables the checkpoint before grading (a project with no bound tracker is dormant,
which is `off` too). The effective mode SHALL resolve in this order, first valid hit
wins: the `TRACKER_LEDGER_MODE` environment value, the bound recipe's `ledger_mode`,
the bound recipe's `gate_mode` (`off` to `off`, `always` to `always`, `warn` or any
invalid value to `warn`), the legacy `TRACKER_CARD_GATE_MODE` environment value and
the synced `gate_mode` hint (the hint only when it is `off` or `always`), and finally
`ask`. A tracker that is enabled with no mode configured SHALL therefore run in `ask`.
The worktree gate's mode MUST NOT be read as the ledger mode.

The grader SHALL apply the posture of the mode to a `needs-item`, `conflict`, or
`identity_unavailable` outcome:

- `always`: the verdict is `block`. This is the only mode whose verdict is `block`.
  The ledger MUST NOT perform provider create/update calls; it reports the block until
  a human or agent records the item.
- `ask`: the verdict is `ask` (exit `0`) with a prompt carrying the evidence sides and
  the legal choices. A host prompts on a terminal; an explicit opt-out is
  lifecycle-scoped, so it covers every later checkpoint of the identity or change and
  its answered checkpoint is kept as the audit trail. Without a terminal the tracker
  card gate SHALL report and proceed, naming `ai-specs changes tracker --link
  <item-id>` and `--skip`. The plan-build `work-start` host is the exception: without
  a terminal it refuses the write.
- `warn` (deprecated): the verdict is `allow` and the outcome is reported on stderr;
  it never blocks.

In no mode MAY a human decision be inferred. The tracker card gate hosts the
`apply-start`, `pr-review`, and `pre-merge` checkpoints and is advisory (exit `0`) in
every mode, so a `block` verdict is enforced only where a host chooses to stop (the
plan-build `work-start` gate).

#### Scenario: Always yields a block verdict at pre-merge

- GIVEN mode `always`, a bound ledger, and no open primary item at pre-merge
- WHEN `worktree-gate --ledger --checkpoint pre-merge` grades the work
- THEN the verdict is `block` (exit `2`) with reason `needs-item` and no provider
  write is performed
- AND the tracker card gate reports it as advisory and exits `0`

#### Scenario: An ask opt-out covers the lifecycle

- GIVEN mode `ask` and a decline recorded with `ai-specs changes tracker --skip`
- WHEN `apply-start` is graded, then `pre-merge` is graded
- THEN both verdicts are `allow` with reason `opt-out` and neither prompts again

#### Scenario: Ask without a terminal reports and proceeds at the tracker gate

- GIVEN mode `ask` and the tracker card gate running without a terminal
- WHEN it grades `apply-start` with no recorded item
- THEN it reports the pending `needs-item` state, records no opt-out, and exits `0`

#### Scenario: Warn never blocks

- GIVEN mode `warn` and a missing or conflicted item at any checkpoint
- WHEN the host grades the checkpoint
- THEN the verdict and evidence are reported on stderr and the action proceeds
  (exit `0`)

#### Scenario: Default posture is ask

- GIVEN a bound tracker with no `TRACKER_LEDGER_MODE`, `ledger_mode`, `gate_mode`, or
  legacy hint
- WHEN the effective mode resolves
- THEN it is `ask`

#### Scenario: Legacy gate vocabulary maps forward

- GIVEN no `ledger_mode` and `gate_mode = "always"` in the bound recipe config
- WHEN the effective mode resolves
- THEN it is `always`, and `gate_mode = "off"` resolves to `off` while
  `gate_mode = "warn"` resolves to `warn`

### Requirement: Go-authoritative grader with Python bridge only

All ledger decision logic MUST live in the Go module `ai-specs.dev/worktree-gate`
(the `worktree-flow` gate) that the single `ai-specs` CLI binary compiles in. This
covers work-identity derivation, the evidence model, the conflict predicate, the
lifecycle state machine, the write surface and its invariants, and checkpoint
verdicts. The checkpoint hosts (the tracker card gate, the plan-build `work-start`
gate, and cleanup) MUST reach the grader in process, and `ai-specs worktree-gate
--ledger` MUST expose the same entry point; there is no installed-binary
acquisition, digest-verification, or cache step, and no Python bridge. No second
binary, release asset, or trust root MAY exist, and tracker semantics MUST NOT couple
to worktree gate semantics beyond sharing the module and its Git-facts layer.

The change-to-item link MUST be the ledger row. The `## Tracker` markdown section is
presentation only: no host grades it and no grader reads it. The binary `--selftest`
MUST pass offline and, besides compiling its regexps and finding `git`, MUST
exercise the ledger invariants.

#### Scenario: One grader, reached in process

- GIVEN the tracker card gate grading `apply-start`
- WHEN it needs a verdict
- THEN it calls the Go predicate in process, with no lookup of an installed binary
  and no digest or cache step

#### Scenario: Shipping the CLI ships the grader

- GIVEN the released `ai-specs` CLI
- WHEN the ledger mode ships
- THEN no second binary, release asset, or trust root appears

#### Scenario: Selftest covers ledger invariants

- GIVEN the built CLI
- WHEN `ai-specs worktree-gate --selftest` runs offline
- THEN it prints `ok` and has exercised the ledger invariants

### Requirement: Unevaluable, outage, and unsupported behavior

The ledger MUST degrade along a fail-open blast radius and never become a new way to
break a worktree. A dormant witness MUST skip the ledger at all checkpoints.
`identity_unavailable` MUST block only in `always` mode where the mode table says so
(production writes at `work-start`; `pre-merge`), and MUST be reported without
blocking in `warn` and `ask`. A corrupt store or state IO error MUST yield an
`unevaluable` verdict (reason `store-corrupt`) with a `doctor` ERROR, MUST fail open,
and MUST NOT synthesize items. Because the grader is served by the CLI in process,
the grader itself has no binary-acquisition or cold-cache failure mode.

When a checkpoint yields no verdict (an unresolved mode, a usage error, a lock
timeout, or a corrupt store), the tracker card gate MUST report on stderr that the
checkpoint could not be graded, as advisory, and exit `0`; a deliberately disabled
(`off`) ledger stays silent. `doctor` MUST report an ERROR when the installed CLI is
missing or not executable, or when its ledger verdict is not machine-readable.

Flag-parse errors on verdict calls MUST fail open; a failed decision persist MUST
fail closed (exit `2`). The same fail-closed posture MUST cover the write surface
(L6): a write rejected by payload validation, a write that cannot acquire the store
lock before the bounded timeout, an ambiguous-identity refusal, and a store IO error
during a write MUST each persist nothing, leave the store byte-identical, and exit
`2`. Grade paths MUST keep failing open — a grade-path lock timeout, unreadable
evidence, or a malformed verdict call never blocks.

#### Scenario: Corrupt store never synthesizes

- GIVEN the ledger store file exists but contains invalid JSON
- WHEN a checkpoint grades the work
- THEN the verdict is `unevaluable` (reason `store-corrupt`), behavior follows
  the fail-open rule for the mode, and no item is invented or repaired silently

#### Scenario: An ungradable checkpoint is reported, not silent

- GIVEN a checkpoint that produces no verdict while the ledger mode is not `off`
- WHEN the tracker card gate runs
- THEN stderr reports that the checkpoint could not be graded, as advisory
- AND the exit code is `0`

#### Scenario: Doctor reports a missing CLI

- GIVEN the installed `ai-specs` CLI is missing or not executable
- WHEN `doctor` runs the `tracker-ledger` check
- THEN it reports an ERROR naming the failing-open ledger

#### Scenario: Write-path failures persist nothing and exit 2

- GIVEN an invalid write payload, or a held store lock, or an ambiguous
  identity, or a store IO error on the write path
- WHEN the write executes
- THEN each case persists nothing, leaves the store byte-identical, and exits
  `2`, while the corresponding grade path still fails open

### Requirement: Machine write surface for open, bind, link, close, and exempt

The ledger CLI MUST expose a machine write surface on the existing verdict flow — one JSON-payload write
verb plus the existing `--checkpoint`, following the proven `--decide` pattern: parse → validate → locked
read-modify-write → re-grade → print verdict. It MUST support exactly the kinds `open`, `bind`, `link`,
`close`, and `exempt`, and MUST NOT add a new subcommand tree, second binary, second Go module, or new
release asset.
After this change every declared decision kind and core item field — `DecisionOpen`, `DecisionClose`,
`DecisionLink`, and `Item.{ID, URL, State, NativeType, Provider, Exemption}` — MUST have at least one
production writer; any declared kind still unreachable from production MUST be named as deliberately
deferred or deleted, not left silent. The `open`, `link`, and `close` verbs MUST append a decision of the
corresponding machine-written kind to the item's append-only decision log. The `link` verb MUST record the
provider's native id, URL, native type, and state on the provider-neutral core fields plus an opaque
provider object the predicate does not read. The `exempt` verb MUST set the item's exemption with a
persisted reason.

The `bind` verb is the **generic, workflow-agnostic lifecycle write**: in one locked transaction it opens
the primary item if the identity has none and records the supplied native fields, appending the existing
`open` and `link` decisions (never a new decision kind). It MUST be usable by SDD, ODD, and no-flow callers
alike, MUST require **no** repository tracker artifact (`## Tracker` section, `tracker.none`, or `openspec/`
tree), and MUST perform no provider or network call. A `bind` that omits `change` MUST be a deliberate
**branch-level** binding: it matches the single open row for the same common dir and branch regardless of
the stored change slug, MUST refuse (fail closed, nothing persisted) when several open rows exist, and
otherwise MUST open a new branch-only item. A `bind` whose payload names the change MUST keep the
slug-keyed identity. A retried `bind` for an already-linked item MUST report the idempotent `unchanged`
outcome; and a closed row MUST NOT be reopened — a later explicit `bind` opens a distinct new primary (D17).

#### Scenario: Bind seeds open and link without a repository artifact

- GIVEN a bound identity, an empty store, and no `openspec/` tree or `## Tracker` section
- WHEN a single `bind` write supplies the native id, URL, native type, state, and provider payload
- THEN exactly one open primary item exists with those core fields populated, the open and link decisions
  are appended, the `write` sidecar reports `applied: true`, and no provider or network call was made

#### Scenario: Bind is branch-level without an artifact

- GIVEN several active change folders (a `change-ambiguous` identity) and either no open row or exactly one
  existing open row for the common dir and branch
- WHEN a `bind` write omits `change`
- THEN the single existing open row is linked regardless of its stored slug, or a new branch-only item is
  opened when none exists, and no `openspec/` artifact or provider call is required

#### Scenario: Branch-level bind refuses a collision

- GIVEN two open rows for one common dir and branch
- WHEN a `bind` write omits `change`
- THEN the bind is refused, nothing is persisted, and the command exits `2`

#### Scenario: Repeated bind is idempotent

- GIVEN an item already linked through `bind`
- WHEN the identical `bind` write is issued again
- THEN no second item is created, no duplicate link decision is appended, and the outcome is `unchanged`

#### Scenario: Open creates exactly one primary item

- GIVEN a bound identity and an empty store
- WHEN an `open` write is issued
- THEN exactly one open primary item exists for the identity, the `open` decision is appended, and the
  post-write verdict is re-graded and printed

#### Scenario: Link records native fields

- GIVEN an open primary item
- WHEN a `link` write supplies native id, URL, native type, state, and provider payload
- THEN the core fields are populated, the provider payload stays opaque to the predicate, and a `link`
  decision is appended

#### Scenario: Close closes without reopening

- GIVEN an open primary item
- WHEN a `close` write is issued
- THEN the item is closed, the `close` decision is appended, and the item remains in the store

#### Scenario: Exempt persists a reason

- GIVEN an open primary item
- WHEN an `exempt` write supplies a one-line reason
- THEN `Item.Exemption` is set with the persisted reason and is visible in `state.json`

### Requirement: Persistent tracker.none exemption

The ledger SHALL record an exemption as a persistent, auditable, change-scoped fact in
the store, never as a `tracker.none` file. Two explicit acts record it: the `exempt`
write, which sets `Item.Exemption` with a persisted reason, and the recorded decline
`ai-specs changes tracker --root <root> --skip`, a lifecycle-scoped opt-out decision.
No grade reads a `tracker.none` file.

An exemption MUST be honored by the existing allow/exempt branch at EVERY checkpoint
while it stands, and a recorded decline MUST be honored at every later checkpoint of
its lifecycle; neither MUST re-prompt per checkpoint. An exemption MUST NOT register
as an evidence conflict. Revoking an exemption is a human act: only a persisted
`adjudicate` decision clears `Item.Exemption`, and no grade MAY auto-revoke it.

#### Scenario: Exemption honored at every checkpoint

- GIVEN `Item.Exemption` recorded for the change's item
- WHEN each of the five checkpoints grades
- THEN every checkpoint resolves allow/exempt without prompting and without blocking

#### Scenario: A recorded decline is honored for the lifecycle

- GIVEN a decline recorded with `ai-specs changes tracker --skip`
- WHEN later checkpoints of the same identity grade
- THEN each resolves allow with reason `opt-out` and none prompts again

#### Scenario: Exemption does not conflict

- GIVEN `Item.Exemption` recorded and the code evidence side carrying no card id
- WHEN a checkpoint grades
- THEN the verdict is exempt/allow and no evidence conflict is raised

#### Scenario: Only an adjudication revokes an exemption

- GIVEN `Item.Exemption` recorded
- WHEN an `adjudicate` decision is persisted for the item
- THEN `Item.Exemption` is cleared, and no grade alone ever clears it
