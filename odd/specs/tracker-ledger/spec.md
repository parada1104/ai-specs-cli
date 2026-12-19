# tracker-ledger Specification

## Purpose

Provide one durable, Go-authored record of the primary tracked item for the
`tracker` capability: its work identity, its evidence, its lifecycle state, and
its conflicts — graded once by a single authoritative predicate and consumed at
the checkpoints that already exist. The ledger replaces the current state where
"what is the tracked item for this work" is split across three independent
graders and a temp-file binding map, without inventing a generic ledger
framework, a generic capability registry, a second ledger
store/witness/checkpoint surface, or provider vocabulary in core. Additional
domains are added as independent, provider-neutral domain ports over the same
core; the Worktree port is specified separately by the worktree-flow spec.

Decisions D1–D19 (proposal) and A1–A11 (design) are closed inputs; this spec
elaborates them and does not reopen them. Where names appear (flags, JSON keys,
witness `state` values, store path), the design contract is authoritative.

## Requirements

### Requirement: Durable binding witness

The sync/materialization path MUST persist the already-computed `tracker`
binding outcome as a durable witness at `<git-common-dir>/ai-specs/ledger/witness.json`,
written atomically (temp file in the destination directory + atomic replace)
and surviving sync exit. The witness MUST record exactly one state: `bound`
(the capability resolves to exactly one enabled recipe), `ambiguous` (two or
more enabled recipes declare `tracker` with no explicit binding), `unbound`
(no enabled recipe declares `tracker`), or `declared-not-bound` (a tracking
declaration exists but the capability is not bound). The witness MUST NOT be
deleted by the resolved-config exit trap. The ledger binary MUST treat the
witness as read-only input: it MUST NOT re-derive catalog or manifest bindings,
and it MUST treat a missing, unreadable, or unknown-version witness as dormant
with reason `witness-missing`.

#### Scenario: Witness survives sync

- GIVEN a sync that resolves `tracker` to one enabled recipe
- WHEN sync completes and its EXIT trap removes the resolved-config temp file
- THEN the witness file exists at `<git-common-dir>/ai-specs/ledger/witness.json`
  with state `bound` and the bound recipe id

#### Scenario: Ambiguous binding recorded as ambiguous

- GIVEN two enabled recipes both declare the `tracker` capability and no
  explicit binding resolves them
- WHEN sync writes the witness
- THEN the witness state is `ambiguous` with the candidate recipe ids recorded,
  and no provider is guessed or selected

#### Scenario: Missing witness is dormant, never bound

- GIVEN no witness file exists (fresh clone, unsynced checkout, or rollback)
- WHEN the ledger evaluates any checkpoint
- THEN the ledger reports dormant with reason `witness-missing` and never
  synthesizes or guesses a provider

### Requirement: Binding-only activation

The ledger MUST be active for a checkpoint only when the witness state is
`bound`. A declaration alone (a tracking block in project config) is supply,
not activation. Dormant and ambiguous states MUST keep every checkpoint
behaviorally inactive (skip the ledger, no prompt, no block) while remaining
visible as specified below. No state — declared, ambiguous, unbound, or
witness-missing — MAY cause the ledger to infer or synthesize a provider.

#### Scenario: Bound witness activates the ledger

- GIVEN the witness state is `bound`
- WHEN any checkpoint host invokes the ledger verdict
- THEN the ledger is active and returns a lifecycle verdict for the checkpoint

#### Scenario: Declared but not bound stays inactive

- GIVEN a project declares tracking in its config but no enabled recipe
  provides the `tracker` capability
- WHEN a checkpoint host invokes the ledger verdict
- THEN the ledger reports dormant (state `declared-not-bound`), the checkpoint
  proceeds as if the ledger were absent, and the verdict decision is `dormant`

### Requirement: Doctor-only dormancy visibility

Dormancy and ledger infrastructure failure MUST be visible through a `doctor` check
named `tracker-ledger` and through nowhere else (dormancy covers unbound, ambiguous,
declared-not-bound, and missing witness while a tracker-capable recipe is enabled).
The runtime brief and generated agent files MUST NOT gain a static
per-project dormancy line. Severity MUST be: `unbound` → INFO; `ambiguous` →
WARN; `declared-not-bound` → WARN; witness missing while a tracker-capable
recipe is enabled → WARN; infrastructure unevaluable → ERROR; a recorded
unresolved conflict → WARN. A bound, conflict-free ledger MUST render OK.

#### Scenario: Dormant project renders in doctor only

- GIVEN the witness state is `ambiguous`
- WHEN doctor runs
- THEN the `tracker-ledger` check reports WARN with guidance to add an explicit
  binding, and no runtime-brief or generated agent file contains a dormancy
  line for the project

#### Scenario: Bound and healthy renders OK

- GIVEN the witness state is `bound`, an open primary item exists for the
  current identity, and no conflict is recorded
- WHEN doctor runs
- THEN the `tracker-ledger` check reports OK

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

### Requirement: Human adjudication of conflicts and new primary after branch reuse

The ledger MUST reconcile four evidence sides — local ledger state, remote provider evidence,
code/change artifact state, and Git/PR evidence — while this slice produces only the local side (T10):
the markdown `## Tracker` text is not an evidence producer, because the change-to-item link is the ledger
row an explicit `ai-specs changes tracker --link` write records and no document may contest it. The
`remote`, `code`, and `git` sides remain accepted by the model as unavailable (an empty side) and have no
producer yet. Any disagreement between produced sides MUST produce a recorded conflict with no default
winner: the host MUST present the
conflicting evidence to a human at the terminal, and the human decision MUST be persisted in the ledger
as an append-only decision (kind `adjudicate`, with a choice among the sides or exemption) alongside a
conflict snapshot on the item. The ledger MUST never pick a winning side on its own.

When a branch is reused after its item was closed, the ledger MUST NOT reopen or re-create the item by
heuristic at any grade; a new primary item MUST be opened only through an explicit `open` write and MUST
remain distinct from the closed item. Two open items for one identity MUST be treated as a conflict
requiring human adjudication, never as a silent pick.

#### Scenario: Disagreement presents evidence and persists the human choice

- GIVEN a bound ledger with two open items for one identity
- WHEN a checkpoint grades the work
- THEN the verdict records the conflict, the host presents the produced evidence sides (`local` is
  unavailable while two rows are open, and `remote`, `code`, and `git` stay unavailable), and only after
  the human answers is the decision appended to the ledger; the next grade for
  the same input reflects the persisted decision

#### Scenario: Branch reuse after closed work opens a new item only by explicit write

- GIVEN an identity whose primary item is closed and new work begins on the same branch under a new
  change identity
- WHEN an explicit `open` write is issued for the new identity
- THEN a new open primary item is opened for the new identity and the closed item remains closed in the
  store

#### Scenario: Two open items are a conflict, not a pick

- GIVEN the store contains two open items for the same identity
- WHEN the ledger grades a checkpoint
- THEN the verdict is a conflict requiring human adjudication and no item is selected as primary without
  a persisted human decision

#### Scenario: Closed work is not reopened by grade

- GIVEN an identity whose primary item is closed and new work beginning on the same branch
- WHEN checkpoints grade without any write
- THEN no grade reopens or creates an item; a new primary appears only after an explicit `open` write

### Requirement: Executable five-checkpoint lifecycle verdicts

The ledger MUST produce executable verdicts — computed by the same Go
predicate for every host — at exactly five checkpoints: `work-start`,
`apply-start`, `pr-review`, `pre-merge`, and `archive-close`. Work-start MUST
fire before the SDD/OpenSpec proposal phase when that is in play, and before
the first non-read-only production write otherwise; no checkpoint MAY require
a change folder to exist. Path-based hosts MUST never block `openspec/**`
writes. The verdict command MUST exit `0` for `allow`, `ask`, `dormant`, and
reported `unevaluable` outcomes, and exit `2` only when the host must stop (a
`block` decision or a failed decision persist). The verdict output MUST be
machine-readable JSON carrying at minimum the capability, activation state,
checkpoint, mode, decision (`allow` | `block` | `ask` | `dormant` |
`unevaluable`), reason, identity, primary item, conflict, and doctor finding.
The same fixture input MUST yield the same verdict at every host that reaches
the predicate.

#### Scenario: All five checkpoints reach one predicate

- GIVEN a pinned fixture input (identity, evidence, mode, checkpoint)
- WHEN each checkpoint host invokes the ledger (`work-start` via the
  plan-build gate, `apply-start`/`pr-review` via the tracker gate in hook mode,
  `pre-merge` via that same tracker gate in direct host mode
  `--root <root> --checkpoint pre-merge`, and `archive-close` via the verified
  worktree cleanup at the merge boundary)
- THEN every host observes the same decision, conflict, and exit code for that
  input
- AND a checkpoint is requested only from its own host: the tracker gate's direct
  mode grades `pre-merge` alone and refuses the retired `archive-close` alias
  with a usage error naming `ai-specs worktree-cleanup`, which records that
  checkpoint after the merge

#### Scenario: Work-start without a change folder

- GIVEN no change folder exists and the first non-read-only production write
  is attempted
- WHEN the work-start checkpoint grades the write
- THEN the ledger returns a verdict and the host behavior follows the mode;
  the absence of a change folder alone does not skip or fail the checkpoint

#### Scenario: openspec writes are never blocked

- GIVEN the ledger is active in `always` mode with no primary item
- WHEN a host observes a write under `openspec/**`
- THEN the write is not blocked by the ledger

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

### Requirement: Scope boundaries

The ledger core MUST be organized as domain ports, not as a capability registry.
A **domain port** is one independently specified, provider-neutral predicate over
normalized observations that lives inside the same single ledger core; it owns its
own observation shape, its own outcome vocabulary, and its own consumers, and it
is reached through its own explicit contract rather than a shared generic
registry. Tracker is the first domain port, specified below. Worktree MAY be
specified as a second domain port by the worktree-flow spec, provided it does not
become a second ledger. The ledger MUST NOT introduce a multi-capability ledger
framework, a generic capability registry or capability parameterization, a second
ledger store, witness, or checkpoint surface, a per-provider grader or any
provider code in the core, or a ledger plugin API. Each domain port MUST remain
independent: the Worktree port MUST NOT read, write, or depend on the Tracker
binding witness, the Tracker store, or the five Tracker checkpoints, and MUST NOT
be expressed in Tracker lifecycle vocabulary. Every core evaluator — Tracker as
well as any additional domain port — MUST remain pure and provider-neutral: it
reads a normalized observation and returns a deterministic outcome, and it MUST
NOT shell out, touch the filesystem, perform network or provider calls, or read
provider configuration. It MUST NOT
migrate, rewrite, or blanket-revalidate historical archives or in-flight
changes. Provider item vocabulary (provider ids beyond the bound recipe id,
board/list/label/issue-type shapes, provider config fields) MUST stay
provider-private in recipe configuration and in an opaque provider object on
the item that the predicate does not read; core item fields MUST remain
provider-neutral (item id, provider id, native type, URL, state, exemption,
evidence references). The ledger MUST NOT perform any provider create, update,
move, comment, or label call in this slice; the generic `bind` writer and the
VCS-boundary archive-close writer are local lifecycle writers and perform no such
call and no network access. Provider configuration MUST live
in recipe configuration, never in ledger core.

#### Scenario: No generic capability ledger

- GIVEN the ledger implementation
- WHEN a domain beyond Tracker is considered
- THEN it MUST be introduced as its own explicitly specified domain port with
  its own contract and its own explicit change
- AND no generic ledger framework, capability registry, capability
  parameterization, or second store/witness/checkpoint surface exists

#### Scenario: Domain ports stay independent

- GIVEN the Tracker-domain port with its binding witness, store, and checkpoints
- WHEN the Worktree domain port evaluates a candidate
- THEN it reads only its own normalized observation, depends on no Tracker
  witness, store, checkpoint, or item surface, and returns only its own outcome
  vocabulary
- AND both evaluators remain pure and provider-neutral

#### Scenario: Provider vocabulary stays out of core

- GIVEN a tracker recipe with provider-specific configuration (board, list, or
  issue-type shapes)
- WHEN the ledger stores and grades items
- THEN the predicate reads only core neutral fields and the opaque provider
  object, and no provider-specific field appears in ledger core, the artifact
  section contract, or the exemption file contract

#### Scenario: History is untouched

- GIVEN archived changes and in-flight changes recorded before the ledger
- WHEN the ledger ships
- THEN no archive is migrated, rewritten, or revalidated; forward work only

### Requirement: Tracker domain port with declarative provider adapters

The ledger core MUST be an autonomous grader with no provider vocabulary: its item fields, lifecycle state
machine, conflict predicate, and checkpoint verdicts MUST be provider-neutral. Tracker is a **domain port**
of that core, not a provider. A provider recipe (the `tracker-flow` providers `trello`, `linear` and `jinna` today; others later) extends the port by
declaring a **declarative adapter mapping** — native state values bound to neutral properties, e.g.
`[config.reconcile]` with `scope_field`, `max_age_seconds`, and per-event `expectations` — that the Go
core reads from the project manifest. Recipe configuration is an adapter input only: it MUST NOT enable,
disable, or change ledger behavior or grading, and `ledger_mode` / `gate_mode` stay Tracker-domain policy
separate from the mapping surface. An absent or unbound adapter MUST stay dormant or report an explicit
`unconfigured` comparison, never a default, and no provider may be guessed. Adding a provider MUST add
only mapping data: it MUST NOT add provider-specific Go, a second grader, or a core change.

#### Scenario: One core comparator, declarative adapters

- GIVEN the Tracker-domain core and any bound provider recipe
- WHEN a checkpoint grades or reconciles an item
- THEN the comparison runs in the one Go predicate against neutral expectations
- AND the provider contributes only its declarative mapping

#### Scenario: Mapping never conditions ledger behavior

- GIVEN a provider recipe that declares an adapter mapping
- WHEN its `[config.reconcile]` table is inspected
- THEN it declares only native-value-to-neutral-property mapping keys
- AND `ledger_mode` / `gate_mode` are absent from it

#### Scenario: Absent adapter is dormant, never guessed

- GIVEN no bound adapter, or an item whose native state is outside the declared mapping
- WHEN a comparison is requested
- THEN the outcome is dormant or an explicit `unconfigured`
- AND no provider or default state is synthesized

### Requirement: Synthetic provider fixture and parity corpus

Ledger behavior MUST be proven by a synthetic tracker provider fixture recipe
under the internal test-recipe fixtures area (gated by the internal-test-recipe
environment flag) that declares the `tracker` capability — with no MCP, no
network, and no live provider — plus a pinned verdict corpus of
`(identity + evidence + mode + checkpoint) → (decision, conflict, exit)` cases
covering at minimum: no witness (dormant), bound with empty store per mode,
consistent evidence (allow), four-side disagreement without a decision (ask or
block by mode), a persisted decision, a checkpoint-scoped opt-out, branch reuse
after close (new item), two open items (conflict), detached HEAD per mode,
missing-binary host behavior, a code-vs-ledger conflict, a `tracker.none`
exemption, an idempotent reopen, a link mismatch, a same-second item-id
collision, a `change-ambiguous` refusal, and a write-failure case. Parity tests
MUST drive the built binary through the corpus, and the migrated host tests
MUST exercise the bridge rather than a second grader.

#### Scenario: Corpus pins verdict behavior

- GIVEN the pinned corpus fixtures
- WHEN the parity test drives the built binary with each fixture
- THEN every fixture produces exactly its pinned decision, conflict, and exit
  code

#### Scenario: Hermetic fixture provider

- GIVEN the synthetic tracker provider fixture recipe
- WHEN the test suite runs in a clean environment without MCP or network access
- THEN the fixture activates the ledger through the witness path and all
  ledger tests pass with no external provider contacted

---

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

### Requirement: Explicit item opening by authorized local lifecycle writers

An item MUST be opened only by a deliberate write. Grading MUST be pure: no grade of any checkpoint, in
any mode, MAY create, mutate, or delete store state. Hosts MUST NOT auto-open an item because a
`## Tracker` section parses or because a checkpoint grades `needs-item`. The archived scenario in which
the grade opens the item is superseded: the opening verb lives on the write surface.

The archived **agent-only** L2/DW1 wording is superseded. Opening is no longer agent-only: exactly two
writers are authorized, and both are **local lifecycle writers** that perform no provider or network call.

1. The generic machine write surface (the `open` and `bind` verbs, plus `link`, `close`, and `exempt`),
   invoked deliberately by a host, a human, or a workflow-agnostic caller. It is usable before any apply
   boundary and requires no SDD/ODD/OpenSpec artifact.
2. The VCS-boundary archive-close writer, invoked by the verified worktree cleanup at a merge boundary
   (the `post-merge` hook and its direct cleanup fallback). It closes the matching open primary item for
   the repository common dir and branch at `archive-close`, ignoring any stored change slug.

Neither writer creates, mutates, moves, comments on, or labels a provider item, and neither may be reached
by a grade path. A closed row MUST NOT be reopened by either writer, and a reused branch opens a new
primary only through an explicit write (D17).

#### Scenario: Grading never writes

- GIVEN mode `always` and no open item
- WHEN `work-start` grades the checkpoint
- THEN the verdict is `block` with reason `needs-item` and the store is byte-identical afterward

#### Scenario: Parsing never opens

- GIVEN a `## Tracker` section with a valid `card_id` and no write issued
- WHEN any checkpoint grades
- THEN no item is created and no write surface call is made by the parse alone

#### Scenario: Authorized writers are local and provider-free

- GIVEN a bound ledger and a workflow-agnostic caller (no SDD, ODD, or OpenSpec in play)
- WHEN the generic `bind` writer or the VCS archive-close writer records the lifecycle
- THEN the only durable change is the local store under `<git-common-dir>/ai-specs/ledger/`, no provider
  or network call is performed, and no grade path mutated state

---

### Requirement: VCS-boundary archive-close writer

The lifecycle MUST close automatically at the VCS merge boundary without coupling to SDD, ODD, OpenSpec, or
any agent. A managed `post-merge` trigger MUST invoke the verified worktree cleanup, which closes the
matching item **before** any destructive removal. Cleanup matches the open primary by the repository's Git
common dir and the candidate branch, ignoring any stored change slug, and records the `archive-close`
checkpoint. A missing or already-closed matching item is an idempotent no-op, and a collision of two open
rows for the pair fails closed rather than guessing (D17). No separate host grades the same checkpoint:
the tracker gate's direct mode refuses `--checkpoint archive-close` (and `--stage pre-archive`) with a
usage error that names the verified worktree cleanup, so closure is recorded once, at the merge boundary.

The close MUST be reached only from the merge boundary, and it MUST NOT invent or reopen a row: a branch
whose merge is not proven is preserved. The `post-merge` hook MUST be fail-open for the sealed merge
outcome (it reports failures to stderr and exits `0`), while the destructive cleanup it triggers MUST fail
closed: when the ledger close cannot be persisted, the candidate worktree/branch is preserved rather than
removed, so no work is destroyed without its lifecycle record.

#### Scenario: Post-merge closes the matching item before removal

- GIVEN a merged, clean worktree whose branch has one open ledger item carrying a change slug
- WHEN the managed `post-merge` trigger runs the verified cleanup
- THEN the matching item is closed with an `archive-close` decision before the worktree is removed, and the
  close matched on the branch despite the stored slug

#### Scenario: Post-merge close is idempotent and never reopens

- GIVEN the matching item for a merged branch is already closed
- WHEN the `post-merge` trigger runs cleanup again
- THEN no row is created, rewritten, or reopened, and cleanup reports a successful no-op

#### Scenario: Failed close preserves the candidate (fail closed)

- GIVEN cleanup has proven a worktree merged but the ledger store write fails
- WHEN cleanup runs
- THEN the candidate worktree and branch are preserved and reported as failed, no destructive action is
  taken, and the merge outcome observed by Git is unchanged

#### Scenario: Hook absence is reported instead of re-hosted

- GIVEN a project with no managed `post-merge` hook installed
- WHEN the merge boundary passes
- THEN nothing grades the `archive-close` checkpoint on its own, `ai-specs worktree-cleanup` remains the
  command that records it, and nothing infers a close from an OpenSpec archive

### Requirement: Idempotent, collision-safe writes under a bounded lock

Every write MUST mutate the store under the same exclusive store lock the existing append primitive
uses, with a bounded non-blocking acquisition attempt plus short retry (exact parameters are a design
decision). An `open` write MUST be open-if-absent: a repeated or retried open for an identity that
already has an open primary item MUST NOT create a second item and MUST NOT manufacture a
multiple-open conflict. Item ids MUST be unique: the writer MUST guard the second-precision id
derivation so two opens for one identity in the same second cannot yield two items sharing one id. A
`link` write identical to the item's current link state MUST NOT append a duplicate decision. A `close`
of an already-closed item MUST NOT create anything and MUST be explicitly signaled rather than silently
duplicated. A write for a `change-ambiguous` identity MUST be refused (fail closed) unless the caller
supplies an explicit change slug. The one exception is a branch-level `bind` that omits `change`: it is
matched by common dir and branch, as defined by the machine write surface, instead of being refused. On
lock timeout, grade paths MUST fail open and write paths MUST fail
closed with exit `2` and no store change.

#### Scenario: Retried open stays idempotent

- GIVEN an open primary item for the identity
- WHEN the same `open` write is issued again
- THEN the store still holds exactly one open item for the identity and no multiple-open conflict exists

#### Scenario: Same-second opens do not collide

- GIVEN two `open` writes for the same identity within the same second
- WHEN both are processed under the lock
- THEN the store ends with exactly one open item and all stored item ids are unique

#### Scenario: Repeated link does not duplicate

- GIVEN a `link` write identical to the item's current link state
- WHEN it is issued a second time
- THEN no duplicate `link` decision is appended

#### Scenario: Close after close is explicit

- GIVEN a closed primary item
- WHEN a `close` write is issued again
- THEN the outcome is explicitly signaled (per the design representation) and no new item or duplicate
  `close` decision is silently created

#### Scenario: Change-ambiguous write is refused

- GIVEN an identity whose change collision is `change-ambiguous`
- WHEN a write other than a branch-level `bind` is attempted without an explicit slug
- THEN the write is refused, nothing is persisted, and the command exits `2`

#### Scenario: Lock contention has bounded postures

- GIVEN the store lock is held by another writer
- WHEN a grade path acquires the lock, then a write path attempts it until timeout
- THEN the grade fails open (exit `0`, checkpoint proceeds) and the write fails closed (exit `2`, store
  byte-identical)

---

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

### Requirement: Witness-derived provider configuration lookup

The ledger mode / gate mode configuration lookup MUST resolve the bound recipe id from the durable
binding witness (`Binding.RecipeID`) at every host layer — the plan-build work-start gate, the tracker gate (including its direct `--root <root> --checkpoint pre-merge` host mode), and doctor. Reading the witness is acquisition, not grading. When the
witness is missing or unreadable, the lookup MUST fall back to the legacy literal so behavior is
identical to today. No host MAY resolve its config section from a hardcoded provider or recipe literal:
the one literal MUST live in the bridge's fallback, and each host MUST read
`recipes.<witness recipe id>.config`. The witness → recipe id → provider-config seam is the only
provider extension point; no provider-specific behavior enters ledger core.

#### Scenario: Witness recipe id drives mode lookup

- GIVEN a witness bound to a non-legacy fixture recipe id with its own ledger mode config
- WHEN a host resolves the effective ledger mode
- THEN the mode is read from that recipe's config, not from the legacy literal

#### Scenario: Missing witness falls back identically

- GIVEN the witness is missing or unreadable
- WHEN a host resolves the effective ledger mode
- THEN the legacy fallback is used and the effective behavior is unchanged from today

### Requirement: Plan Build-independent tracker checkpoint hosts

The five checkpoints MUST keep their tracker-domain hosts: `work-start` → plan-build-flow gate;
`apply-start` and `pr-review` → tracker card gate; `pre-merge` → that same tracker card gate in direct
host mode (`--root <root> --checkpoint pre-merge`); `archive-close` → the verified worktree cleanup at
the merge boundary. The tracker gate's direct host mode grades `pre-merge` only: `--checkpoint
archive-close` and `--stage pre-archive` are usage errors that name `ai-specs worktree-cleanup`, so one
checkpoint is never graded at two hosts. The `pre-merge` and
`archive-close` checkpoints MUST be executable with no `openspec/` tree, and tracker item closure MUST
stay independent of OpenSpec archive: archive state MUST NOT select, infer, or substitute for a tracker
checkpoint, and the Plan Build artifact guardian MUST NOT host, grade, or write tracker state. Plan Build
owns its own verify → promotion → read-only guardian → archive tail; the tracker gate direct
checkpoint host owns only tracker lifecycle grading. Where `work-start`'s host is not enabled (a tracker-bound project without
plan-build-flow), that limitation MUST be visible through the doctor check or documentation while the
other four checkpoints keep grading.

#### Scenario: Unhosted work-start is visible

- GIVEN a tracker-bound project without plan-build-flow enabled
- WHEN doctor runs
- THEN the unhosted `work-start` checkpoint is reported or documented as a limitation, and the other
  four checkpoints still grade

#### Scenario: Tracker closure without an OpenSpec archive

- GIVEN a tracker-bound change with no `openspec/` tree
- WHEN the verified worktree cleanup records `archive-close` at the merge boundary
- THEN the checkpoint reaches the same Go predicate and returns a verdict
- AND no OpenSpec archive is required, read, or inferred
- AND asking the tracker gate's direct host mode for `archive-close` is refused with the replacement named

#### Scenario: The artifact guardian never hosts a tracker checkpoint

- GIVEN the Plan Build artifact guardian evaluates a change
- WHEN it reports its verdict
- THEN no tracker checkpoint is graded by it
- AND tracker state is never written by it

### Requirement: Write-path failure postures fail closed

A failed write MUST persist nothing and exit `2`, like a failed `--decide` persist (L6): validation
failure, lock timeout, ambiguous-identity refusal, or store IO error MUST leave the store byte-identical
and the output honest about the failure. Grade paths keep the existing fail-open blast radius unchanged
(missing/unverified binary, acquisition failure, flag-parse error on verdict calls, cold cache).

#### Scenario: Failed write exits 2 with no store change

- GIVEN a write with an invalid payload (or a lock timeout, or an ambiguous identity)
- WHEN the write executes
- THEN the command exits `2`, the store is byte-identical, and no item or decision was created

### Requirement: Local evidence with every other side unavailable

The ledger MUST retain the four-side evidence model while this slice produces only the local side (T10).
`local` = the ledger store snapshot. A grade MUST NOT read a change's markdown: `code`, `git`, and
`remote` stay in the payload as unavailable (an empty side means that), because the change-to-item link is
the ledger row an explicit `ai-specs changes tracker --link` write records. The read-only
`ai-specs tracker evidence` verb keeps its acquisition behaviour for a caller that asks for it, and no
host feeds what it returns into a grade. The `remote` side MUST have no producer in this slice — no
tracker MCP read — and the deliberate gap MUST be stated in the docs. Evidence handling MUST keep
working from a cold CLI install with no project cache.

#### Scenario: A recorded link is not contestable by a document

- GIVEN an open item recorded by `ai-specs changes tracker --link` and a plan whose `## Tracker` section
  names a different card
- WHEN the apply-start and pre-merge hosts grade
- THEN the recorded item satisfies the checkpoint, the `code` side stays unavailable, and no conflict is
  invented from the document

#### Scenario: Two open rows are the disagreement a host can show

- GIVEN one identity with two open items
- WHEN a checkpoint grades in `ask` mode
- THEN the verdict is a conflict with every side unavailable, the six decisions are offered, and the
  recommendation is `continue` because no side names a value

#### Scenario: Evidence acquisition is offline

- GIVEN a hermetic environment with no network, MCP, or `gh`
- WHEN `ai-specs tracker evidence` runs for a change
- THEN the acquisition completes without any external call

### Requirement: Universal close proofs and stale-row reconciliation (`item:248` S1)

All ledger close paths (`ai-specs worktree-cleanup` and `ai-specs changes tracker --close`)
MUST reuse `runner`'s unified merge-proof pipeline (`ProveBranchMerged`, `ProveCommitInBase`)
and retire both the open lifecycle row and `worktree.targets` via `CloseBranchItem` /
`CloseBranchItemWithProof`. For deleted local branches, `--close` closes automatically when
`delivery.merged_sha` is an ancestor of the resolved base; otherwise it exits `2` and prints
both `--close --merged-sha <sha>` and `--abandon --reason '<motivo>'`. `--abandon` closes
orphaned rows explicitly with `choice: "abandon"` and the required reason without claiming a
merge. Branch reuse after a squash merge (tip diverging from `delivery.approved_head_sha`)
MUST preserve both the branch and the open row.

### Requirement: No auto-open, workstream exclusion, and `--link` snapshots (`item:248` S2)

No host (`pr_create`, `--observe-pr`, `pre-push`) may auto-open ledger rows; every tracker
gate host remains strictly advisory (exit `0`). Workstreams and the declared integration
branch are excluded from row creation. `ai-specs changes tracker --link` accepts optional
`--state <state>` and `--provider-json <json>` (validated as a JSON object) and persists
`tracker_provider` alongside the canonical `native_type` (`card | issue | work-package`).

### Requirement: Monthly compaction and health observability (`item:248` S5)

`ai-specs changes tracker --root <root> --compact [--dry-run] [--json]` archives closed
`worktree` rows, their matching `tracker` rows, and closed `targets` into
`<git-common-dir>/ai-specs/ledger/archive/YYYY-MM.json` under `state.json.lock` with atomic
idempotent writes, preserving all open rows, `opt_outs`, `plan`, and `delivery`.
`ai-specs changes tracker --coverage`, `ai-specs changes status`, and `ai-specs doctor`
report advisory ceiling breaches (suggesting `--compact`), stale open rows whose local
branch is gone, open rows with empty `state` or missing `tracker_provider`, and empty
`delivery` state when stale rows exist.
