# trello-state-sync Specification

## Purpose

Synchronize OpenSpec change phase transitions to Trello card state by moving cards to corresponding lists and updating phase labels.

## Requirements

### Requirement: Trigger on SDD phase transitions
The tracker-flow state-sync step (provider `trello`) SHALL be invoked when an OpenSpec change transitions from one SDD phase to another.

#### Scenario: Capability invoked on phase transition
- **WHEN** an OpenSpec change transitions from one SDD phase to another (e.g., `proposal` → `specs`, `specs` → `design`, `design` → `tasks`, `tasks` → `apply`, `apply` → `verify`, or `verify` → `archive`)
- **THEN** the tracker-flow state-sync step (provider `trello`) SHALL be invoked for the linked Trello card

### Requirement: Move card to corresponding list
The tracker-flow state-sync step SHALL move the linked Trello card to the list that corresponds to the new SDD phase.

#### Scenario: Card moved to mapped list
- **WHEN** a phase transition occurs and a phase-to-list mapping is defined in the skill
- **THEN** the tracker-flow state-sync step SHALL move the card to the Trello list corresponding to the new phase

#### Scenario: List mapping resolution
- **WHEN** a phase transition occurs and no explicit mapping exists for the target phase
- **THEN** the tracker-flow state-sync step SHALL use the `default_list` as the fallback target list

### Requirement: Update card labels
The tracker-flow state-sync step SHALL update the card's phase label to reflect the current SDD phase.

#### Scenario: Labels updated to reflect phase
- **WHEN** a card is moved to a new list for a phase transition (`trelloWriteCard(action="move")` without a foreign `boardId`)
- **THEN** the tracker-flow state-sync step SHALL replace the existing phase label with a label corresponding to the new phase

#### Scenario: Label mapping applied
- **WHEN** the target phase has a corresponding label defined in the skill
- **THEN** the tracker-flow state-sync step SHALL remove the previous phase label and add the new phase label on the card

### Requirement: Comment phase change
The tracker-flow state-sync step SHALL post a comment on the card documenting the phase transition.

#### Scenario: Phase change comment posted
- **WHEN** a card is moved to a new list for a phase transition (`trelloWriteCard(action="move")` without a foreign `boardId`)
- **THEN** the tracker-flow state-sync step SHALL post a comment documenting the transition (e.g., "Phase changed: design → tasks")

#### Scenario: Comment includes transition metadata
- **WHEN** the tracker-flow state-sync step posts a phase-transition comment
- **THEN** the comment SHALL include the previous phase, the new phase, and a link to the relevant OpenSpec artifact

### Requirement: Per-phase brief rules for state sync

The recipe `[provides.brief].workflow_rules` and skill guidance SHALL require invoking
The tracker-flow state-sync step on SDD phase transitions for the linked card (list move, phase
label update, and phase comment per existing capability requirements) when the
`tracker-flow` recipe with `provider = "trello"` is enabled and the active change has a recorded card link.

Agents MUST resolve the target card from the ledger row (`ai-specs changes tracker
--root "$PWD" --json`), whose item id and URL `ai-specs changes tracker --link <id>
--url <url>` records, rather than from a `## Tracker` text section or a mythical
folder-schema `trello_card_id` field.

#### Scenario: Brief requires state sync on phase transition

- **GIVEN** the catalog `tracker-flow` recipe with `provider = "trello"`
- **AND** the active change has a card link recorded in the ledger
- **WHEN** the change transitions SDD phase (e.g. `design` → `tasks`)
- **THEN** brief/skill rules MUST require the tracker-flow state-sync step for the linked card
- **AND** the card identity MUST be read from the ledger row

#### Scenario: No state-sync obligation after a recorded decline

- **GIVEN** the active change has a recorded decline (`ai-specs changes tracker --skip`) and no card link
- **WHEN** the change transitions SDD phase
- **THEN** brief/skill rules MUST NOT require a Trello list/label sync for that change

### Requirement: Degrade on availability failure only

The tracker-flow state-sync step SHALL continue to degrade gracefully when Trello MCP /
network / API is unavailable: emit a warning, skip the sync mutation, and do
not block the local phase transition. A missing recorded link on a non-exempt
active change is a missing-link condition for doctor/gate surfaces, not an
availability failure for this capability.

#### Scenario: MCP unavailable warns and continues

- **GIVEN** a phase transition occurs for a change with a recorded card link
- **AND** Trello MCP move/label/comment calls fail due to unavailability
- **WHEN** the tracker-flow state-sync step runs
- **THEN** it MUST emit a warning and MUST NOT block the local phase transition

#### Scenario: Missing link is not reported as unavailable

- **GIVEN** an active non-exempt change has no recorded card link
- **WHEN** an agent considers whether to run the tracker-flow state-sync step
- **THEN** the agent MUST treat the gap as a missing link
- **AND** MUST NOT claim Trello is unavailable as the reason to skip linking
