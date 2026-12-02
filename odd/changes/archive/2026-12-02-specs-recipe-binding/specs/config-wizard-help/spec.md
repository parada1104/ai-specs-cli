# Delta for config-wizard-help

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

### Requirement: Curated how-to-get help for known MCP env vars

The harness env scaffold SHALL maintain a curated help map for known MCP env var names. When prompting or generating `ai-specs.env.example`, known vars SHALL include how-to-get guidance (with a URL when applicable). Unknown vars SHALL keep the existing purpose string (`required by <mcp> (<recipe>)`).

#### Scenario: Trello env vars include help links in ai-specs.env.example
- **GIVEN** an enabled `trello-mcp-workflow` recipe
- **WHEN** `ai-specs.env.example` is generated
- **THEN** the `TRELLO_API_KEY` and `TRELLO_TOKEN` lines SHALL include help text
  referencing https://trello.com/power-ups/admin
