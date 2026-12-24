## MODIFIED Requirements

### Requirement: Harness secrets live in ai-specs.env

When interactive configure/recipe-add collects MCP environment values for
enabled recipes, the system SHALL write those values to project-root
`ai-specs.env` as dotenv `KEY=value` lines. The system SHALL NOT write secret
values into project-root `.envrc`. The system SHALL NOT modify the application's
project-root `.env`.

#### Scenario: Wizard writes harness env file

- **GIVEN** enabled recipes reference `$TRELLO_API_KEY` in MCP env
- **AND** the user provides a value in the interactive prompt
- **WHEN** the env offer path completes successfully
- **THEN** `ai-specs.env` MUST contain `TRELLO_API_KEY=<value>`
- **AND** project-root `.envrc` MUST NOT contain that secret value inline

#### Scenario: Application .env is untouched

- **GIVEN** project-root `.env` already exists with application keys
- **WHEN** the env offer path writes harness values
- **THEN** project-root `.env` MUST be byte-identical to before the run
