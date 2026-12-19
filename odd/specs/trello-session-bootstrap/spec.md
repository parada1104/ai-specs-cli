# trello-session-bootstrap Specification

## Purpose

Enable agents to read the Trello board bootstrap marker and detect the active card at session start, feeding results into the 3-level consensus check.

## Requirements

### Requirement: Board reading on session start
The tracker-flow session-bootstrap step (provider `trello`) SHALL read `board_id` (8-char shortLink, board URL, or board ARI) from `[recipes.tracker-flow.config]` in the project's `ai-specs.toml` or from the bootstrap marker, and SHALL resolve the canonical board ARI via `trelloReadBoard(action="get", boardId=<configured board_id>)` on Atlassian's official Trello Remote MCP (`https://mcp.trello.com/v1`) at the start of an agent session (paginating via `trelloReadList(action="list_by_board", boardId=<boardARI>)` when `listsHasMore` is true). The bootstrap marker is `<AI_SPECS_HOME>/cache/projects/<hash>-<name>/.recipe/tracker-flow/bootstrap-ready`, written by sync's `bootstrap-board` hook with the lines `board_id=`, `default_list=`, and `epic_list=`; the project-local `.recipe/tracker-flow/bootstrap-ready` is only a legacy fallback.

#### Scenario: Recipe reads board on session start
- **WHEN** an agent session starts and the `tracker-flow` recipe with `provider = "trello"` is enabled
- **AND** the `bootstrap-ready` marker exists at the cache path
- **THEN** the tracker-flow session-bootstrap step SHALL read `board_id` and query the board via Trello MCP

#### Scenario: Board validation fails gracefully
- **WHEN** an agent session starts and the Trello MCP query fails (network, invalid board ID, API limit)
- **THEN** the tracker-flow session-bootstrap step SHALL emit a warning to the agent and continue without blocking the session

### Requirement: Active card detection
The tracker-flow session-bootstrap step SHALL detect the active Trello card for the current project by matching cards in the configured `default_list` or by linking to the current OpenSpec change.

#### Scenario: Detect active card from board
- **WHEN** the board query succeeds and one or more cards exist in the `default_list`
- **THEN** the tracker-flow session-bootstrap step SHALL prioritize cards linked to the current OpenSpec change, or fall back to the most recently updated card in the `default_list`

#### Scenario: No active card found
- **WHEN** the board query succeeds but no cards exist in the `default_list`
- **THEN** the tracker-flow session-bootstrap step SHALL report no active card and suggest creating one via the card-linking capability

### Requirement: Present recommended next task
The tracker-flow session-bootstrap step SHALL present the detected active card as a recommended task for the agent session.

#### Scenario: Present detected card as recommendation
- **WHEN** an active card is detected
- **THEN** the tracker-flow session-bootstrap step SHALL present the card name, list, and URL as a recommended task for the current session

### Requirement: Integration with 3-level consensus check
The bootstrap primitive SHALL hand the detected card's structured primitives (card ID, list ID, label IDs) to the session as context, so later capabilities can use them without re-querying. No 3-level consensus check (Trello, OpenSpec, OpenMemory) exists. Trello remains the source of truth for work state and dependencies.

#### Scenario: Detected card is handed to the session
- **WHEN** the tracker-flow session-bootstrap step detects an active card
- **THEN** it SHALL provide the card ID, list ID, and label IDs to the session as context

#### Scenario: Trello is the source of truth
- **WHEN** Trello reports a different active card than another source of session context
- **THEN** Trello SHALL be treated as the source of truth for work state
