# config-wizard-help Specification

## Purpose

Define recipe-configuration help behavior: native hidden-input and select prompting for MCP
environment variables, curated how-to-get guidance for known env vars, `boolean`
type normalization, and `help_text` exposure for catalog config fields.

## Requirements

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
- **GIVEN** an enabled `tracker-flow` recipe with `provider = "trello"`
- **WHEN** `ai-specs.env.example` is generated
- **THEN** the `TRELLO_API_KEY` and `TRELLO_TOKEN` lines SHALL include help text
  referencing https://trello.com/power-ups/admin

### Requirement: Config type alias boolean normalizes to bool

When a recipe config field declares `type = "boolean"`, the schema parser SHALL
normalize the stored type to `"bool"` so the config wizard uses a confirm prompt.

#### Scenario: Catalog-style boolean field parses as bool
- **GIVEN** a `recipe.toml` with `[config.auto_switch_account]` where
  `required = false`, `type = "boolean"`, `default = false`
- **WHEN** the recipe is parsed
- **THEN** `config_schema.fields["auto_switch_account"].type` SHALL equal `"bool"`

### Requirement: Catalog config fields expose help_text for the wizard

Catalog recipes that declare ConfigFields SHALL include `help_text` describing
what the field means and, where useful, where to obtain the value (with a link).
The config wizard SHALL display `help_text` before prompting (existing behavior).

#### Scenario: board_id and integration_branch have help_text
- **GIVEN** the catalog recipes `tracker-flow` and `worktree-flow`
- **WHEN** their `recipe.toml` config tables are read
- **THEN** `board_id` and `integration_branch` SHALL each have non-empty `help_text`
