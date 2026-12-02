# Delta for trello-session-bootstrap

## MODIFIED Requirements

### Requirement: Board reading on session start
The `trello-session-bootstrap` capability SHALL read `board_id` from `[recipes.trello-mcp-workflow.config]` in the project's `ai-specs.toml` or from the bootstrap marker, and SHALL query the Trello board via MCP at the start of an agent session. The bootstrap marker is `<AI_SPECS_HOME>/cache/projects/<hash>-<name>/.recipe/trello-mcp-workflow/bootstrap-ready`, written by sync's `bootstrap-board` hook with the lines `board_id=`, `default_list=`, and `epic_list=`; the project-local `.recipe/trello-mcp-workflow/bootstrap-ready` is only a legacy fallback.

#### Scenario: Recipe reads board on session start
- **WHEN** an agent session starts and the `trello-mcp-workflow` recipe is enabled
- **AND** the `bootstrap-ready` marker exists at the cache path
- **THEN** the capability SHALL read `board_id` and query the board via Trello MCP

#### Scenario: Board validation fails gracefully
- **WHEN** an agent session starts and the Trello MCP query fails (network, invalid board ID, API limit)
- **THEN** the capability SHALL emit a warning to the agent and continue without blocking the session

### Requirement: Integration with 3-level consensus check
The bootstrap primitive SHALL hand the detected card's structured primitives (card ID, list ID, label IDs) to the session as context, so later capabilities can use them without re-querying. No 3-level consensus check (Trello, OpenSpec, OpenMemory) exists. Trello remains the source of truth for work state and dependencies.

#### Scenario: Detected card is handed to the session
- **WHEN** the capability detects an active card
- **THEN** it SHALL provide the card ID, list ID, and label IDs to the session as context

#### Scenario: Trello is the source of truth
- **WHEN** Trello reports a different active card than another source of session context
- **THEN** Trello SHALL be treated as the source of truth for work state
