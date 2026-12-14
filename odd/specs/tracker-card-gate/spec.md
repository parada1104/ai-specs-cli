# tracker-card-gate Specification

## Purpose

Define the `trello-mcp-workflow` portable `pre-tool-use` tracker-card gate hook: its
activation predicate, production-path enforcement modes, `openspec/**` exemption,
fail-open behavior, optional shell-mode coverage, and the dogfood default.

## Requirements

### Requirement: Pre-tool-use tracker card gate hook

The `tracker-flow` recipe (every `provider`) SHALL distribute two non-blocking `pre-tool-use`
runtime hooks through `[[provides.hooks]]` with `blocking = false`:
`tracker-card-gate` (matcher `Edit|Write|MultiEdit|NotebookEdit`) and
`tracker-card-gate-shell` (matcher `Bash|Shell|Execute|Terminal`). Both SHALL be
served by the CLI verb `ai-specs tracker-card-gate`; sync SHALL NOT materialize
`hooks/tracker-card-gate.sh`, and each renderer SHALL wire the verb instead.
Semantic model: the ledger is the only grader. The verb maps a product-path write
to the `apply-start` checkpoint and `gh pr create` to the `pr-review` checkpoint.
With `--root <root> --checkpoint pre-merge` (or the retained alias
`--stage pre-merge`) it grades `pre-merge` directly.

The verb SHALL read one pre-tool-use event as JSON on stdin and classify it. Every
verdict is advisory: a `block`, `ask`, or `needs-item` outcome SHALL be reported on
stderr and the exit code SHALL be `0`. Exit `2` SHALL be reserved for a host-mode
usage error (an unknown option, a missing `--root`, an invalid checkpoint or stage,
or the retired `--checkpoint archive-close` / `--stage pre-archive`). Every other
parse, lookup, or git failure SHALL fail open (exit `0`).

The proof that work is tracked SHALL be the ledger row written by
`ai-specs changes tracker --root <root> --link <id> [--url <url>]`, or a recorded
exemption (a `--skip` decline, an `exempt` write, or an adjudication). A `## Tracker`
text section SHALL NOT be proof and SHALL NOT be read by the gate. The gate MUST NOT
call any tracker provider's MCP.

#### Scenario: Hooks are declared non-blocking and CLI-served

- **GIVEN** the catalog `tracker-flow` recipe
- **WHEN** `recipe.toml` is inspected
- **THEN** it MUST declare `[[provides.hooks]]` entries `tracker-card-gate` and
  `tracker-card-gate-shell`, each with `event = "pre-tool-use"` and
  `blocking = false`
- **AND** sync MUST NOT materialize `tracker-card-gate.sh` into the project

#### Scenario: A verdict is reported and never blocks

- **GIVEN** the gate is active in `always` mode on a change worktree with no recorded
  item
- **WHEN** a product-path `Write` is graded at `apply-start`
- **THEN** stderr MUST report `blocked at apply-start` with reason `needs-item` and
  state that the Tracker is advisory
- **AND** the exit code MUST be `0`

#### Scenario: Retired checkpoint is a usage error

- **GIVEN** `ai-specs tracker-card-gate --root <root> --checkpoint archive-close`
- **WHEN** the verb runs
- **THEN** it MUST exit `2`
- **AND** stderr MUST name `ai-specs worktree-cleanup` as the replacement

### Requirement: Gate activation predicate

The gate SHALL be active only when the ledger is bound (the binding witness state is
`bound`) and the effective ledger mode is not `off`. The effective mode SHALL resolve
in this order, first valid hit wins: the `TRACKER_LEDGER_MODE` environment value, the
bound recipe's `ledger_mode`, the bound recipe's `gate_mode` (`off` to `off`, `always`
to `always`, `warn` or any invalid value to `warn`), the legacy
`TRACKER_CARD_GATE_MODE` environment value and the synced `gate_mode` hint (the hint
only when it is `off` or `always`), and finally `ask`. Supported modes are `always`,
`ask`, and `off`; `warn` is the deprecated report-only value and `gate_mode` is
deprecated in favour of `ledger_mode`. A bootstrap marker SHALL NOT be an activation
condition.

Product paths SHALL come from `gates.LoadProductScope`: a graded path outside the
planning trees `odd/` and `openspec/`, minus the project's `product_exclude` globs. No
folder list SHALL decide that a path is product work. A worktree that is not a change
SHALL never be asked for an item.

When the gate is inactive the verb MUST exit `0` without output.

#### Scenario: Inactive when the tracker is unbound

- **GIVEN** the witness state is not `bound`
- **AND** a product-path `Write` is attempted
- **WHEN** the verb grades the event
- **THEN** it MUST exit `0` and report nothing

#### Scenario: Inactive when the mode is off

- **GIVEN** the ledger is bound and the effective mode resolves to `off`
- **AND** a product-path `Write` is attempted
- **WHEN** the verb grades the event
- **THEN** it MUST exit `0` and report nothing

#### Scenario: Mode resolution order

- **GIVEN** `ledger_mode = "ask"` and `gate_mode = "always"` in the bound recipe
  config and no `TRACKER_LEDGER_MODE`
- **WHEN** the effective mode resolves
- **THEN** it MUST be `ask`
- **AND** with `TRACKER_LEDGER_MODE=always` set it MUST be `always`

#### Scenario: A grade without a verdict is reported

- **GIVEN** the gate is active and a checkpoint produces no verdict (an unresolved
  mode, a lock timeout, or a corrupt store)
- **WHEN** the verb grades the event
- **THEN** stderr MUST report that the checkpoint could not be graded, as advisory
- **AND** the exit code MUST be `0`

### Requirement: Production-path enforcement by mode

When the gate is active and a matched file-write tool targets a product path, the verb
SHALL grade the `apply-start` checkpoint, and the outcome SHALL depend on the ledger:

- a recorded provider-backed item, `--skip` decline, `exempt` write, or adjudication
  for the change: no report;
- mode `always` and no item: stderr reports `blocked at apply-start`;
- mode `ask` and no item: stderr prints the evidence sides and choices, then offers the
  opt-out on a terminal and otherwise informs and continues, naming
  `ai-specs changes tracker --link <item-id>` and `--skip`;
- mode `warn` (deprecated) and no item: stderr reports `needs-item` with the same two
  commands.

In every case the exit code SHALL be `0`.

#### Scenario: always reports a missing item without blocking

- **GIVEN** mode `always` and a change worktree with no recorded item
- **WHEN** a product-path `Write` is graded
- **THEN** stderr MUST report `blocked at apply-start` as advisory
- **AND** the exit code MUST be `0`

#### Scenario: ask without a terminal informs and continues

- **GIVEN** mode `ask`, a change worktree with no recorded item, and no terminal
- **WHEN** a product-path `Write` is graded
- **THEN** stderr MUST name `ai-specs changes tracker --link <item-id>` and `--skip`
- **AND** the exit code MUST be `0`

#### Scenario: A recorded link is silent

- **GIVEN** an item recorded with `ai-specs changes tracker --link <id>`
- **WHEN** a product-path `Write` is graded in any mode
- **THEN** the verb MUST report nothing and exit `0`

#### Scenario: A recorded decline is silent

- **GIVEN** a decline recorded with `ai-specs changes tracker --skip`
- **WHEN** a product-path `Write` is graded
- **THEN** the verb MUST report nothing and exit `0`

### Requirement: openspec paths never blocked

Writes under the planning trees `openspec/**` and `odd/**` SHALL NOT be product paths
and the gate SHALL NOT grade them, in any mode, so planning files and the act of
recording the link never deadlock. The gate SHALL NOT block any path.

#### Scenario: Writing a planning file without a recorded item is not graded

- **GIVEN** the gate is active in `always` mode and no item is recorded
- **AND** a `Write` targets `openspec/changes/<slug>/proposal.md` or
  `odd/changes/<slug>/plan.md`
- **WHEN** the verb runs
- **THEN** it MUST exit `0` and report nothing

### Requirement: Fail-open on parse and lookup errors

Malformed stdin JSON, missing path/command fields, and unexpected lookup errors MUST
fail open (exit `0`). A buggy guard must never wedge all editing.

#### Scenario: Malformed JSON fails open

- **GIVEN** stdin is malformed JSON
- **WHEN** the hook runs
- **THEN** it MUST exit `0`

#### Scenario: Missing file_path on a file-write event fails open

- **GIVEN** a file-write-shaped event with no extractable path
- **WHEN** the hook runs
- **THEN** it MUST exit `0`

### Requirement: Optional shell-mode PR and archive coverage

The recipe SHALL ship the sibling hook `tracker-card-gate-shell`, served by the same
`ai-specs tracker-card-gate` verb under a distinct hook id, so Cursor's file-write
matcher skip rule cannot swallow shell coverage. Only a high-confidence
`gh pr create` command SHALL be graded, at the `pr-review` checkpoint, under the same
activation predicate and advisory outcomes as a product-path write. Archive commands
SHALL NOT be graded: `archive-close` is recorded by `ai-specs worktree-cleanup` after
the merge. Low-confidence or ambiguous shell commands MUST fail open.

#### Scenario: gh pr create is graded at pr-review and never blocks

- **GIVEN** the gate is active in `always` mode on a change worktree with no recorded
  item
- **AND** stdin is a shell event whose command is `gh pr create`
- **WHEN** the verb runs
- **THEN** stderr MUST report `blocked at pr-review` as advisory
- **AND** the exit code MUST be `0`

#### Scenario: Ambiguous shell command fails open

- **GIVEN** the gate is active
- **AND** the shell command is ambiguous or not a high-confidence `gh pr create`
- **WHEN** the verb runs
- **THEN** it MUST exit `0` and report nothing

#### Scenario: Dual-hook registration

- **GIVEN** the recipe's two hooks
- **WHEN** hooks are rendered for harnesses that match tools by name
- **THEN** there MUST be a file-write hook entry and a distinct shell hook entry, both
  wired to `ai-specs tracker-card-gate`
- **AND** Cursor MUST receive a separate shell-only registration that does not merge
  file-write matcher tokens into the shell matcher

### Requirement: Dogfood default warn

This repository's dogfood manifest SHALL set the deprecated `gate_mode` to `warn`
explicitly (and leave `ledger_mode` unset) so planning and applying a change does not
self-deadlock. Promoting dogfood to `ledger_mode = "always"` is a later config flip
outside this requirement's default.

#### Scenario: Dogfood ai-specs.toml sets warn

- **GIVEN** this repository's `ai-specs/ai-specs.toml`
- **WHEN** the `tracker-flow` recipe config is read
- **THEN** `gate_mode` MUST be `warn`

### Requirement: Anti-bypass brief and skill guidance

Recipe skill and `[provides.brief].workflow_rules` MUST state that a gate
warn/block/ask verdict for a missing card link is never grounds to bypass via shell
writes, skipping sync, or claiming "Trello unavailable" when the gap is a missing
recorded link. The correct response is to create or link the card and record it with
`ai-specs changes tracker --root <root> --link <id> [--url <url>]`, or, when the work
is intentionally untracked, to record the decline with
`ai-specs changes tracker --root <root> --skip`.

#### Scenario: Brief forbids the unavailable excuse for a missing link

- **GIVEN** the catalog `tracker-flow` recipe
- **WHEN** its skill and brief workflow rules are read
- **THEN** they MUST forbid treating a missing recorded link as Trello unavailability
- **AND** MUST direct the agent to record the link with `--link`, or the decline with
  `--skip`, instead of bypassing the gate

### Requirement: Gate item noun and legacy id follow the bound provider

The item noun the tracker gate uses in its verdict and link messages, and the
`native_type` that `ai-specs changes tracker` records for a linked item, follow the bound
provider: `card` for `trello`, `issue` for `linear`, `work package` for `jinna`, and `item`
for any other value. The provider is read from `[recipes.tracker-flow.config].provider` in
`ai-specs/ai-specs.toml`; an unset provider takes the `trello` default. A recipe id other than
`tracker-flow` keeps its id-keyed mapping. The legacy fallback recipe id that the ledger
status and doctor read is `tracker-flow`. Traces S1: "`tracker-flow` soporta `provider = trello | linear | jinna` manteniendo un único contrato de tags y tracker ledger."
A stored ledger item keeps the `provider_id` it was written with.

#### Scenario: Linear provider names an issue
- **GIVEN** `[recipes.tracker-flow.config]` sets `provider = "linear"`
- **WHEN** the tracker gate reports a missing item
- **THEN** the item is named an issue, not a card

#### Scenario: Unset provider names a card
- **GIVEN** `[recipes.tracker-flow]` is enabled without a `provider` key
- **WHEN** the tracker gate reports a missing item
- **THEN** the item is named a card

Pinned: `TestTrackerItemNounFollowsTheTrackerFlowProvider` and
`TestTrackerItemNounKeepsTheIDKeyedMappingForOtherRecipes` (`internal/cli/tracker_item_noun_test.go`).
The legacy id constants (`legacyTrackerRecipeID` in `internal/doctor/checks_tracker.go`,
`statusLegacyTrackerRecipe` in `internal/cli/changesstatus.go`) have no test that pins them by name.
