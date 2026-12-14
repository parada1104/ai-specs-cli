## MODIFIED Requirements

### Requirement: Slash command wrapper invocation

The slash command `/recipe-init <id>` SHALL invoke `ai-specs recipe init <id>` via shell, capture its stdout (the recipe init brief plus the embedded `init.md` contract), and instruct the agent to follow the contract sequentially. The slash command SHALL NOT add logic beyond invocation and instruction; all configuration logic SHALL remain in `init.md`.

#### Scenario: Successful slash command invocation

- **GIVEN** the user invokes `/recipe-init tracker-flow`
- **WHEN** the slash command runs
- **THEN** it SHALL execute `ai-specs recipe init tracker-flow`
- **AND** SHALL pass the captured output to the agent context
- **AND** the agent SHALL proceed to follow the embedded contract

#### Scenario: Slash command with unknown recipe id

- **GIVEN** the user invokes `/recipe-init nonexistent-recipe`
- **WHEN** the slash command runs
- **THEN** the underlying shell SHALL exit with a non-zero status and a human-readable error
- **AND** the agent SHALL relay the error to the user without proceeding to write the manifest
