## MODIFIED Requirements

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

## ADDED Requirements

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
