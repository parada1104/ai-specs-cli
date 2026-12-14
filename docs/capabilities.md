# Recipe capabilities

A **capability** is an abstract role a recipe can *provide* or *consume*. It is
the seam that keeps the catalog general: foundational recipes speak in terms of
capabilities, and concrete integrations provide them. The tool is a detail; the
capability is the contract.

## Two tiers of recipe

| Tier | Role | Speaks in terms of | Examples |
|------|------|--------------------|----------|
| **Foundational** | Encodes a reusable *pattern*; tool-agnostic and configurable | capabilities | `worktree-flow`, `tdd-flow` |
| **Specific** | A concrete integration that *provides* a capability | a named tool/service | `tracker-flow`, `vault-canonical-store`, future `github-*`, `gitlab-*`, `jira-*` |

A foundational recipe should never hardcode a vendor (Trello, Engram, Obsidian,
GitHub). It refers to the capability it needs (`tracker`, `memory`,
`canonical-store`, …). A project wires a concrete provider to that capability
through the manifest.

## Canonical capabilities

| Capability | Meaning | Typical provider |
|------------|---------|------------------|
| `tracker` | Work-state tracking (cards/issues/work packages, status, dependencies) | `tracker-flow` (`provider` = `trello`, `linear` or `jinna`); future `jira-*`, `github-issues-*` |
| `memory` | Operational/session memory (searchable continuity) | the gentle-ai stack (Engram) |
| `canonical-store` | Durable decisions and handoffs | `vault-canonical-store`; future `notion-*` |
| `vcs-pr-flow` | Branch → PR/MR → review → merge | `vcs-flow` (`provider` = `github` gh, `gitlab` glab, or `bitbucket` @pilatos bb) |
| `test-runner` | Red-green-refactor discipline with a project test command | `tdd-flow` |
| `ui-browser-testing` | Browser UI suites/smokes (+ optional explore surface) | `playwright-ui-flow` (CLI/discipline; optional Playwright MCP with `mcp = true`) |
| `worktree-isolation` | Per-change git worktrees + post-merge cleanup | `worktree-flow` |

This list is the shared vocabulary; new capabilities should be added here before
recipes start declaring them.

## Providing a capability

A recipe declares what it provides in `recipe.toml`:

```toml
[[capabilities]]
id = "tracker"
```

## Consuming a capability (convention)

There is intentionally **no `requires` field** in the schema today — consumption
is a *convention*, not an enforced dependency, to keep the manifest contract
small. A foundational recipe consumes a capability by:

- referring to it by name in its skill text ("the `tracker` capability"), never
  to a specific vendor, and
- documenting the capabilities it expects in its README.

If exactly one enabled recipe provides a capability, `ai-specs sync` auto-binds
it. When several could provide the same capability, the project disambiguates
with an explicit binding:

```toml
[[bindings]]
capability = "tracker"
recipe = "tracker-flow"
```

See [`docs/recipe-schema.md`](recipe-schema.md) for the `[[capabilities]]` and
[`docs/ai-specs-toml.md`](ai-specs-toml.md) for the `[[bindings]]` contracts.

## Capability baselines

A capability id is a contract between a foundational recipe and every provider
that *provides* it. The **baseline** is the smallest provider-neutral surface
that contract guarantees, stated once per capability here. A provider recipe is
an **adapter**: it honors the baseline for one concrete tool. The baseline fixes
*what* is shared, never *how* one vendor implements it.

### The `vcs-pr-flow` baseline

`vcs-pr-flow` is the branch → PR/MR → review → merge pattern. The unified
`vcs-flow` recipe provides it for every host: the `provider` config key selects the
host, and per-provider adapters under its skill supply the CLI commands. The
configuration keys share the same provider-neutral meaning:

| Baseline config key | Meaning |
|---------------------|---------|
| `base_branch` | The integration branch a PR/MR targets. |
| `expected_owner` | The account/org the remote is expected to belong to; empty skips the check. |
| `auto_switch_account` | Whether the provider may switch the active CLI account on a mismatch. |

The baseline fixes the key names and their neutral meaning, not their support:
`auto_switch_account` is a no-op on a CLI with no auth switch (GitLab and
Bitbucket), and the provider-specific commands live in the adapters.

Adapter assets stay adapter-specific. A provider's commands belong to the
concrete tool, not to the capability: the shared `vcs-merge-workflow` skill reads
`adapters/github.md`, `adapters/gitlab.md` or `adapters/bitbucket.md` for the
provider it is configured with, and `pr-create` is the single create command. The capability id `vcs-pr-flow` is never
a command id, a skill id, or a config key, so swapping the provider swaps those
ids and touches nothing in the foundational layer.

A baseline is a documented contract, not a new manifest field: selection stays
with `[[bindings]]`, and the schema keeps no `requires` field.

## Tracker lifecycle: the Tracker Ledger

When a `tracker` capability is bound, its lifecycle is graded by **one Go
predicate**, shipped as a `--ledger` mode of the existing verified
`worktree-gate` binary. The provider recipe supplies configuration; it is not the
grader. Core item fields stay provider-neutral (item id, provider id, native type,
URL, state, exemption, evidence references); anything provider-specific lives in
provider recipe config and in an opaque object the predicate never reads. No
provider vocabulary is promoted into the `## Tracker` authoring contract, and no
universal artifact field is introduced.

### The Tracker-domain port

The ledger's domain id is `tracker`, and a provider recipe extends it as an
**adapter**, not as a grader. One pure Go comparator (`ledger.Grade` /
`ledger.Reconcile`) compares neutral expectations against neutral observations and
knows no provider. A provider recipe declares `[config.reconcile]` — `scope_field`,
`max_age_seconds`, and per-event `expectations` that bind a neutral property to a
config field — and the transport supplies the closed observation payload. An
expectation may also declare an optional `config_field_when_set`: that second field
becomes the target only when the project configured it, so one recipe-owned
conditional mapping (the Trello `merge` event targeting a Published list only when
`published_list` is set, and Done otherwise) adds no provider vocabulary to the
comparator and invents no default. Trello is the first adapter; a Jira/Linear
adapter would declare the same shared mapping shape against the same comparator and
need no core change.

Adapter mapping is separate from Tracker-domain policy. `ledger_mode` / `gate_mode`
decide *when* the ledger speaks (`always` / `ask` / `off`, with `warn` deprecated)
and stay out of the mapping surface; `[config.reconcile]` only declares *what* the recipe maps, and a
policy key smuggled into it is rejected. An absent or unbound adapter is dormant
(`unbound` / `witness-missing`) or reports an explicit `unconfigured` comparison —
never a default and never a guessed provider.

- **Activation witness.** `ai-specs sync` persists the already-computed binding
  outcome at `<git-common-dir>/ai-specs/ledger/witness.json`, recording exactly one
  state: `bound`, `ambiguous`, `unbound`, or `declared-not-bound`. A declaration
alone is supply, not activation: only `bound` activates the ledger, and a missing,
unreadable, or unknown-version witness stays dormant (`witness-missing`) without
ever guessing a provider. A project with a manifest but no repository of its own,
inside another ai-specs project's work tree, never writes that project's witness,
hooks or ledger: sync warns (`tracker witness not written: <root> is an ai-specs
project without its own git repository ...`), keeps its hooks under its own root,
and the ledger write verbs (`changes tracker --link/--skip/--decide/--close`, `changes
target`, `worktree-gate --ledger --write/--decide`) refuse with exit 2.
- **Ledger store.** One record per work identity (Git common dir + current short
  branch, optionally enriched by the active change slug) at
  `<git-common-dir>/ai-specs/ledgers/tracker.json`, written atomically, with the
  pre-split `ledger/state.json` readable as a one-release fallback. A missing file
  reads as an empty item set; a corrupt file reads as unevaluable, never as a
  synthesized item. A branch reused after its item closed opens a new item, and two
  open items for one identity are a human conflict, never a silent pick.
- **Five checkpoints.** `work-start` (plan-build gate), `apply-start` and
  `pr-review` (tracker gate), `pre-merge` (tracker gate direct host mode), and
  `archive-close` (the verified worktree cleanup at the merge boundary) all reach
the same predicate and share one exit contract (`0` allow/ask/dormant,
  `2` only when the host must stop). Path hosts never block `openspec/**`.
- **Tracker lifecycle is Plan Build-independent.** The `pre-merge` checkpoint is
  hosted by the `ai-specs tracker-card-gate` verb
  (`--root <root> --checkpoint pre-merge`, optional slug; `--stage pre-merge`
  stays as a compatibility alias). The host
  grades with **no `openspec/` tree** and never infers tracker item closure from
  an OpenSpec archive: `archive-close` is the tracker item close boundary, not
  the spec archive. Only its own host grades that checkpoint — the tracker gate's
  direct mode refuses `--checkpoint archive-close` and `--stage pre-archive` with a
  usage error naming `ai-specs worktree-cleanup`, which records the close after the
  merge (T10).
- **Modes.** One provider-generic project `ledger_mode`: `always`, `ask`, or `off`
  (default `ask` once a tracker is enabled; `warn` stays accepted as the
  deprecated report-only value). `off` disables every tracker checkpoint, and a
  project with no tracker bound is dormant, which is `off` too. An `ask` is
  answered once and recorded through `ai-specs changes tracker`: without a
  terminal it informs and continues, naming `--link <item-id>` after creating the
  provider's card/item or `--skip` for the decline, and a decline covers the rest
  of the lifecycle. A disagreement is answered with one of the six decisions
  (`--decide <choice>`) that the gate recommends from the facts. A worktree that
  is not a change is never asked for an item, and neither is the declared
  integration branch (`[recipes.worktree-flow.config] integration_branch`): every
  checkpoint grades it `allow` (`integration-branch`), `doctor` stays OK there,
  `changes tracker` reports `owed: nothing (integration branch)`, and `--link`, `--skip`
  and `--decide` are refused (exit 2), because cleanup never closes a row on that branch.
- **Dormancy is `doctor` only.** A `tracker-ledger` check reports `unbound` (INFO, or WARN `run ai-specs sync` when the manifest enables a tracker recipe or declares tracking, because the ledger then records nothing; `changes status` prints a `warning:` line for the same case),
  `ambiguous` / `declared-not-bound` / missing witness / recorded conflict (WARN),
  and infrastructure failure (ERROR). The runtime brief gains no dormancy line.
- **Explicit item opening by authorized local writers.** An item is opened only by a
  deliberate write, never because a `## Tracker` section parses. Grading is pure: no
  checkpoint, in any mode, creates, mutates, or deletes store state, so `always` with
  no item blocks and leaves the store byte-identical. At a classified `gh pr create`
  event, the hook separately opens a local lifecycle row for an active bound tracker
  and a proven change, without fabricating a provider item or opt-out. The managed
  Git pre-push hook reaches the same observer through `changes prepush` (the hook
  bytes stay untouched; the behavior is CLI-served), so creation does not depend on
  an agent remembering the tracker checkpoint. These observers must be installed
  and cannot see operations that bypass both hooks.
  Opening is **not** agent-only: the local lifecycle writers include the generic
  machine write surface and the
  VCS-boundary `archive-close` writer invoked
  by verified cleanup at a merge boundary. An explicit maintenance close is also
  available through `changes tracker --root <repo> --branch <branch> --close`: it
  requires an active tracker binding and a local branch tip that is an ancestor of
  the integration branch. If the branch is absent, the command refuses to close
  an open row: restore a verified local ref before trying again. This does not
  query or close a provider card. None performs a provider or network call from a grade path.
- **Coverage and retention.** `ai-specs changes tracker --root <repo> --coverage`
  reports local branches as linked, skipped, no-obligation, missing, or unknown;
  it also reports open rows whose local branches are absent. It never backfills or
  closes rows, and absence of a branch alone is not proof of a merge. The report
  warns above the advisory item-count or size ceiling. Retention is append-only:
  no rows are automatically deleted, and sharing a provider item across units is
  not forbidden. Provider IDs stay opaque; normalize them only using documented
  provider-specific rules.
- **Write surface.** `worktree-gate --ledger --write '<json>'` records exactly five
  kinds beside the existing `--decide`: `open` (open-if-absent under the store lock),
  `bind`, `link` (native id, URL, native type, state, and an opaque provider payload on
  the provider-neutral core fields), `close`, and `exempt`. `--write` and `--decide` are
  mutually exclusive. Writes are idempotent where they can be: a retried `open`
  reports `applied: false` / `already-open`, a repeated `link` or `bind` reports
  `unchanged`, and a second `close` reports `already-closed`. Success adds a
  `write: {kind, applied, reason}` sidecar to the verdict JSON. Every declared
  decision kind and core item field now has a production writer.
- **`bind` is the generic lifecycle write.** `{"kind":"bind",…}` opens-if-absent and
  links in one locked transaction, appending the existing `open` and `link` decisions
  (no new decision kind). It is usable by SDD, ODD, and no-flow callers alike and
  requires **no** repository tracker artifact (`## Tracker`, `tracker.none`, or an
  `openspec/` tree) and no provider/network call, so a valid external binding can seed
  the branch item before any apply boundary. A `change-ambiguous` identity is refused
  unless the payload carries an explicit slug, and a closed row is never reopened — a
  later explicit `bind` opens a distinct new primary (D17).
- **Automatic close at the VCS boundary.** A managed `post-merge` hook invokes the
  verified worktree cleanup, which closes the matching open item at `archive-close`
  (matched on the Git common dir + branch, ignoring any stored slug) **before** it
  removes a provably merged worktree or local branch. The close is idempotent and never
  reopens a closed row. The hook itself is fail-open for the already-sealed merge
  (failures to stderr, exit `0`), while the destructive cleanup fails closed: a close
  that cannot be persisted preserves the candidate. Cleanup is the only host of that
  checkpoint: the tracker gate's direct mode refuses the retired `archive-close`
  alias and names `ai-specs worktree-cleanup` instead.
- **Failed writes fail closed.** A validation failure, a lock timeout (bounded ~100 ms
  attempt), a `change-ambiguous` identity without an explicit slug, or a store IO
  error persists nothing, leaves the store byte-identical, prints
  `worktree-gate: ledger --write failed: …` on stderr, and exits `2` with no stdout
  JSON. Grade paths keep failing open (missing or unverified binary, unreadable
  evidence, flag-parse errors on verdict calls, grade-path lock timeout).
- **Local evidence, every other side unavailable.** The read-only
  `ai-specs tracker evidence` verb still builds an `--evidence` file from local facts:
  `local` is the ledger's own store snapshot, `code` is the change's `## Tracker`
  `card_id`, `git` is that same native id when a `pr:` is recorded, and `remote` has
  **no producer**. No host feeds that file into a grade (T10): the change-to-item link
  is the ledger row `ai-specs changes tracker --link` records, so the `code` and `git`
  sides stay in the payload as unavailable and no plan text can contest a recorded
  link. The verb never grades, never calls `gh`, MCP, or the network, works from a cold
  CLI install with no project cache, and turns any read failure into an empty side
  (fail open). `ai-specs tracker slug` resolves the single active change for the
  caller. Branch names and PR URLs are deliberately not evidence sides: the conflict
  predicate equality-compares every non-empty side against the local item id.

  Remote reconciliation is a separate, **explicit and opt-in** comparison, never an
  `--evidence` side and never part of the grade: `worktree-gate --ledger --reconcile
  '<observation.json>' --reconcile-event <event>` compares declared properties only.
  The transport acquires the observation, the recipe declares the mapping
  (`[config.reconcile]`), and the gate reads the project manifest — a project without
  the block gets an explicit `unconfigured`, never a default. It writes neither the
  store nor the provider, stays off every hook, and leaves the graded exit code
  unchanged. When the identity has no open primary (D17 keeps a closed row out of
  that slot), a merge comparison binds a closed item only when the observation's
  item id matches exactly one locally stored closed row for the current identity: the
  row is compared read-only, never reopened, and never selected for new work, and a
  missing or ambiguous match stays `unbound-identity`.
- **`tracker.none` is presentation, not a durable exemption on its own.** The human-authored
  `openspec/changes/<slug>/tracker.none` is presentation-only; it becomes
  `Item.Exemption` only through the explicit human/agent `exempt` write, whose reason
  is supplied in the payload. No host auto-records it (R1) — hosts never create,
  modify, or delete the file, and a declared exemption needs no `exempt` write in the
  project tree once the CLI recorded it. Once recorded it is
  honored at every checkpoint as allow/exempt and never registers as a conflict.
  Removing the file does not auto-revoke it — reopening evidence is a human act
  (`--decide '{"kind":"adjudicate","choice":"…"}'` clears the exemption).
- **No provider writes.** The ledger records and reconciles evidence, and its two
  authorized lifecycle writers (`bind` and the VCS `archive-close` close) write only
  the local store; none performs an MCP/API create, update, move, comment, or label
  call. `always` blocks until an item is supplied, it does not create one.
- **Witness-derived configuration.** The plan-build work-start gate, the tracker
  gate, the tracker-ledger host, and `doctor` resolve the bound recipe id from the
  witness and read `recipes.<id>.config` for `ledger_mode` / `gate_mode`; the legacy
  literal survives only as the bridge's fallback. No host resolves its config
  section from a hardcoded recipe id. Reading the witness is acquisition, not
  grading.
- **`work-start` host.** `work-start` is hosted by `plan-build-flow`'s
  `ai-specs plan-build-gate` hook, which resolves the witness-bound recipe id in
  process, so `recipes.<witness recipe id>.config` drives its effective mode. A
  tracker-bound project without `plan-build-flow` enabled has an unhosted
  `work-start`; `doctor` reports it as an INFO line
  (`work-start is unhosted`) while the other four checkpoints keep grading.

This is the project-level Python→Go strangler policy applied at the seam it
touches: the ledger row `ai-specs changes tracker --link` records is the single
authority for the change↔item link, no host parses a `## Tracker` section, and
the read-only `tracker evidence` verb only presents it. The legacy Python copies
(the link parser, the hook heredoc, and `doctor`) delegate to that Go authority
or are held by parity tests that fail on divergence. The Python that remains is a
thin acquisition/witness/JSON bridge only.

## Worktree lifecycle: the Worktree domain port

The autonomous ledger core is organized as **domain ports**, not a capability
registry. `Tracker` is its first port; **`worktree`** is a second, independently
specified port. Both are one pure predicate over normalized observations inside the
same verified Go binary — there is no second ledger, no second store/witness/checkpoint
surface, no generic capability parameterization, and no universal artifact schema.
Tracker and Worktree are separate ports with separate contracts; Worktree reuses no
Tracker witness, store, or checkpoint.

### What the Worktree port is

`ledger.EvaluateWorktree` classifies one normalized `WorktreeObservation`
(`detached`, `dirty`, `localMerged`, `prMergeCommit`, `mergeCommitInBase`) into one
outcome (`detached`, `dirty`, `merged`, `unmerged`). It is pure and deterministic: it
never shells out, reads the clock, touches the filesystem, or calls a provider. The
precedence is safety order — detached, then dirty, then merge proof — so an unsafe
candidate is reported for what it is and never looks cleanable on the strength of a
merge proof. A merge needs a positive proof: a local graph/patch/tree proof, or a
provider merge commit that acquisition already proved reachable from a resolved base
candidate. Its reasons are the cleanup contract's own output strings, not Tracker
lifecycle vocabulary.

Worktree-flow is proven by a JSON golden corpus under
`catalog/recipes/worktree-flow/gate/ledger/testdata/worktree-ledger-corpus/` (detached,
dirty, local merged, PR merge commit in base, PR commit outside base, no evidence).
The Go test loads it, and its mutation guard fails if the corpus stops pinning at least
one preserve and one merged case.

### Acquisition, evidence, and the actuator

Acquisition stays in the cleanup actuator (`cleanup.go`) — the single Go actuator that
owns every destructive check (protected branches, worktree-held branches,
remote-deletion ordering, and the ledger close before removal). It gathers git facts,
feeds the normalized observation to the port, and acts only on a `merged` verdict.

The optional provider seam is **read-only acquisition**: after local ancestry/patch/tree
proofs are inconclusive, cleanup may run `gh pr list --head <branch> --state all --json
mergeCommit` and accept a reported merge commit only when it is reachable from one of
the already-resolved local base candidates. Base resolution itself never fetches and
never goes to the network. The seam fails closed: a missing, failing, or malformed `gh`
yields no evidence, so the candidate is preserved. Cleanup performs no provider API
(create/update/move/comment/label) mutation; its destructive actions remain the host
git operations and run only after a proven merge.

## Why this matters

Mixing the pattern and the vendor in one recipe makes it impossible to reuse the
pattern with a different tool. Splitting them means a project assembles its flow
by picking one foundational recipe per capability plus one concrete provider —
and swapping the provider (Trello → Jira, GitHub → GitLab) never touches the
foundational layer.
