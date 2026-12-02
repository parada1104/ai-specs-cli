## MODIFIED Requirements

### Requirement: Hook execution during sync

Hooks SHALL execute after all primitives (skills, commands, MCP presets, templates, docs) have been materialized. Hook failures SHALL cause sync to fail. Sync SHALL recognize the following hook actions: `validate-config`, `bootstrap-board`, `link-trello-card`, `sync-card-state`, `comment-verification`. Recipes MAY declare additional hook actions; unrecognized actions SHALL emit a warning and be skipped. Only `validate-config` enforces required config fields; `bootstrap-board` does not.

#### Scenario: Successful hook execution
- **GIVEN** a recipe declares an `on-sync` hook with `action = "validate-config"`
- **AND** all required config values are present and valid
- **WHEN** sync executes the hook after materialization
- **THEN** the hook SHALL complete successfully
- **AND** sync SHALL continue to the next recipe

#### Scenario: Hook validation failure
- **GIVEN** a recipe declares an `on-sync` hook with `action = "validate-config"`
- **AND** a required config value is missing or invalid
- **WHEN** sync executes the hook after materialization
- **THEN** the hook SHALL raise an error
- **AND** sync SHALL fail with an explicit error naming the recipe and the failed hook action

#### Scenario: Hooks execute in declaration order
- **GIVEN** a recipe declares two `[[hooks]]` tables: first `validate-config`, then `bootstrap-board`
- **WHEN** sync executes hooks for this recipe
- **THEN** `validate-config` SHALL execute before `bootstrap-board`

#### Scenario: Bootstrap-board hook creates marker file
- **GIVEN** a recipe declares an `on-sync` hook with `action = "bootstrap-board"`
- **WHEN** sync executes the hook after materialization
- **THEN** the hook SHALL create directory `<cache>/.recipe/<recipe-id>/` if it does not exist
- **AND** write a file `<cache>/.recipe/<recipe-id>/bootstrap-ready` holding exactly three lines: `board_id=<value>`, `default_list=<value>` and `epic_list=<value>`, taken from the recipe's merged config (`default_list` defaults to `In Progress` and `epic_list` to `Epic` when absent)

#### Scenario: Bootstrap-board hook receives project root
- **GIVEN** a recipe declares an `on-sync` hook with `action = "bootstrap-board"`
- **WHEN** sync executes the hook
- **THEN** the hook runner SHALL receive the project root and the CLI home as parameters
- **AND** the marker file SHALL be written under the per-project cache derived from them (`<cache>` is `<AI_SPECS_HOME>/cache/projects/<project-key>`), not inside the project tree

#### Scenario: Deferred hook action prints informational notice
- **GIVEN** a recipe declares an `on-sync` hook with `action = "link-trello-card"`, `action = "sync-card-state"`, or `action = "comment-verification"`
- **WHEN** sync executes the hook after materialization
- **THEN** the hook SHALL print an informational notice (not a warning) that the action is deferred to agent runtime
- **AND** sync SHALL continue without failure

#### Scenario: Unsupported hook event or action
- **GIVEN** a recipe declares a hook with `event = "on-sync"` and `action = "unknown-action"`
- **WHEN** sync encounters this hook
- **THEN** sync SHALL emit a warning naming the unsupported action
- **AND** sync SHALL skip the hook without failing
