# Delta for trello-state-sync

## MODIFIED Requirements

### Requirement: Per-phase brief rules for state sync

The recipe `[provides.brief].workflow_rules` and skill guidance SHALL require invoking
`trello-state-sync` on SDD phase transitions for the linked card (list move, phase
label update, and phase comment per existing capability requirements) when the
`trello-mcp-workflow` recipe is enabled and the active change has a recorded card link.

Agents MUST resolve the target card from the ledger row (`ai-specs changes tracker
--root "$PWD" --json`), whose item id and URL `ai-specs changes tracker --link <id>
--url <url>` records, rather than from a `## Tracker` text section or a mythical
folder-schema `trello_card_id` field.

#### Scenario: Brief requires state sync on phase transition

- **GIVEN** the catalog `trello-mcp-workflow` recipe
- **AND** the active change has a card link recorded in the ledger
- **WHEN** the change transitions SDD phase (e.g. `design` → `tasks`)
- **THEN** brief/skill rules MUST require `trello-state-sync` for the linked card
- **AND** the card identity MUST be read from the ledger row

#### Scenario: No state-sync obligation after a recorded decline

- **GIVEN** the active change has a recorded decline (`ai-specs changes tracker --skip`) and no card link
- **WHEN** the change transitions SDD phase
- **THEN** brief/skill rules MUST NOT require a Trello list/label sync for that change

### Requirement: Degrade on availability failure only

`trello-state-sync` SHALL continue to degrade gracefully when Trello MCP /
network / API is unavailable: emit a warning, skip the sync mutation, and do
not block the local phase transition. A missing recorded link on a non-exempt
active change is a missing-link condition for doctor/gate surfaces, not an
availability failure for this capability.

#### Scenario: MCP unavailable warns and continues

- **GIVEN** a phase transition occurs for a change with a recorded card link
- **AND** Trello MCP move/label/comment calls fail due to unavailability
- **WHEN** `trello-state-sync` runs
- **THEN** it MUST emit a warning and MUST NOT block the local phase transition

#### Scenario: Missing link is not reported as unavailable

- **GIVEN** an active non-exempt change has no recorded card link
- **WHEN** an agent considers whether to run `trello-state-sync`
- **THEN** the agent MUST treat the gap as a missing link
- **AND** MUST NOT claim Trello is unavailable as the reason to skip linking
