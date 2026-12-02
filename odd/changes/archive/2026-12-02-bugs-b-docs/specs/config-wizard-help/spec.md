## MODIFIED Requirements

### Requirement: MCP env-var prompting uses valid questionary API

MCP environment variables whose names contain `API_KEY`, `TOKEN`, `SECRET`, `PASSWORD`, or `APIKEY` SHALL be prompted with the CLI's native hidden-input prompt (`Password`, instruction `(hidden input)`) when the harness env offer (`OfferHarnessEnv`, which calls `promptEnvVars`) prompts for the variables collected from enabled recipes during `ai-specs configure-recipes`, recipe add, or init. A variable with declared allowed values SHALL be prompted with a select, and any other variable with a text prompt. No `questionary` library is used.

#### Scenario: Secret env var prompt is hidden
- **GIVEN** an enabled recipe that requires `TRELLO_API_KEY` / `TRELLO_TOKEN`
- **WHEN** `promptEnvVars` prompts for those variables
- **THEN** each SHALL be asked with the hidden-input prompt
- **AND** the typed value SHALL NOT be echoed

#### Scenario: configure-recipes soft-fails on env prompt errors
- **GIVEN** the harness env offer fails with an error or a recovered panic
- **WHEN** `ai-specs configure-recipes` reaches the env offer after recipe config
- **THEN** it SHALL print `Harness env offer skipped: <error>` and exit 0
- **AND** the recipe config already written SHALL stand
- **AND** it SHALL NOT abort the process with an unhandled traceback
