# session-bootstrap Specification

## Purpose

Define how `session-bootstrap` resolves session focus: consult the bound `tracker`
capability for new or ambiguous changes, degrade gracefully when it is unavailable,
and keep tracker consultation optional when no tracker capability is bound.

## Requirements

### Requirement: Mandatory tracker consult when tracker is bound

`session-bootstrap` (core bundled skill `bundled-skills/session-bootstrap`) SHALL be
capability-agnostic and MUST consult the bound **tracker** capability for **new** or
**ambiguous** changes / focus resolution when a project has a **tracker** capability
bound (auto-bound or explicitly bound to a provider recipe such as `tracker-flow` with `provider = "trello"`).

Memory-first ordering MAY remain (query memory, then runtime brief), but
tracker consultation is no longer optional on the new/ambiguous path. The soft
phrase "only if needed" / "only checks the tracker capability when gaps or
contradictions remain" MUST NOT be the governing rule when a tracker capability
is bound and the focus is new or ambiguous.

If the tracker capability/MCP is unavailable, bootstrap SHALL continue with
available sources and state the gap (availability degrade), without treating a
missing link artifact on an active change as unavailability.

#### Scenario: Bound tracker consulted for ambiguous focus

- **GIVEN** the project binds a `tracker` capability provider
- **AND** the user request is ambiguous (e.g. "continuar", "apply" without a
  change name, "siguiente card")
- **WHEN** `session-bootstrap` resolves session focus
- **THEN** it MUST consult the tracker capability after memory/brief as part of
  focus resolution
- **AND** MUST NOT skip the tracker solely because memory returned some context

#### Scenario: Bound tracker consulted for a new structured change

- **GIVEN** the project binds a `tracker` capability provider
- **AND** the session is starting or focusing a new structured OpenSpec change
- **WHEN** `session-bootstrap` runs
- **THEN** it MUST consult the tracker capability for work-state context
  relevant to that change (active card / link status)

#### Scenario: No tracker bound keeps consult optional

- **GIVEN** the project has no bound `tracker` capability provider
- **WHEN** `session-bootstrap` resolves focus for an ambiguous request
- **THEN** it MUST NOT require a tracker consultation
- **AND** MAY resolve focus from memory, brief, and other configured sources

#### Scenario: Tracker unavailable degrades without blocking bootstrap

- **GIVEN** a tracker capability is bound
- **AND** the tracker provider/MCP is unavailable
- **WHEN** `session-bootstrap` would consult the tracker for a new/ambiguous change
- **THEN** it MUST state the gap and continue with available sources
- **AND** MUST NOT block the session start

### Requirement: Core bilingual bootstrap

`session-bootstrap` SHALL ship as a core bundled skill that every project receives on
`ai-specs sync` without enabling a recipe. Its referential-ambiguity triggers SHALL be
listed in Spanish and English, each Spanish trigger paired with its English
equivalent, and it SHALL state the resolved focus in the user's language.

#### Scenario: English continuation request is treated as ambiguous

- **GIVEN** the user writes "continue with the next one" without naming a card
- **WHEN** `session-bootstrap` evaluates the request
- **THEN** it MUST treat the focus as unclear, as it does for "continuar con la siguiente"
- **AND** MUST query the memory capability for `next_focus` before executing

#### Scenario: Core skill reaches a project without recipes

- **GIVEN** a project with no `[recipes.*]` enabled
- **WHEN** `ai-specs sync` runs
- **THEN** the project cache MUST contain `.bundled/skills/session-bootstrap/SKILL.md`

### Requirement: Bootstrap defers source conflicts to context-precedence

`session-bootstrap` SHALL NOT carry its own source hierarchy. When sources diverge it
SHALL resolve them with the `context-precedence` skill and ask one concrete question
only when that skill does not settle the conflict.

#### Scenario: Diverging sources

- **GIVEN** memory and the canonical store disagree about a recorded decision
- **WHEN** `session-bootstrap` resolves focus
- **THEN** it MUST apply the `context-precedence` order
- **AND** MUST NOT apply a separate truth list of its own
