# recipe-config Specification

## Purpose

Define how recipes declare configuration schemas and how per-project config values are merged during sync.
## Requirements

### Requirement: Config schema declaration in recipe.toml

A recipe MAY declare a configuration schema in a top-level `[config]` table. Every key in `[config]` SHALL be a table; a non-table value SHALL fail validation. A table that declares `required` SHALL be a config field: `required` MUST be a boolean, and the field MAY also declare `type` (string), `default` (any), `validation` (table), `enum` (array of non-empty strings), and `help_text` (string). Any other key in a field table SHALL fail validation with an error naming the unknown key.

A `[config.X]` table without `required` SHALL be a non-standard section: it is recorded without error and is not a config field. Sections whose name has a declared structured shape (for example `reconcile`) are validated against that shape instead.

#### Scenario: Valid config schema with required field
- **GIVEN** a `recipe.toml` with `[config.board_id]` where `required = true` and `type = "string"`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass
- **AND** the config schema SHALL be recorded

#### Scenario: Valid config schema with default value
- **GIVEN** a `recipe.toml` with `[config.timeout]` where `required = false`, `type = "integer"`, and `default = 30`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass
- **AND** the default value SHALL be recorded

#### Scenario: Recipe with no config schema
- **GIVEN** a `recipe.toml` that contains no `[config]` table
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass
- **AND** the recipe SHALL be treated as having an empty config schema

#### Scenario: Config table without required is a non-standard section
- **GIVEN** a `recipe.toml` with a `[config.board_isolation]` table that does not declare `required`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass
- **AND** the table SHALL be recorded as a non-standard section, not as a config field

#### Scenario: Unknown field key rejected
- **GIVEN** a `recipe.toml` with `[config.timeout]` where `required = false` and an unsupported key `bogus = 1`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit error naming the unknown key `bogus`

### Requirement: Config values in manifest

A project MAY provide per-recipe config values in `[recipes.<id>.config]`. Sync SHALL merge these values with recipe defaults. Init workflows MAY propose values for `[recipes.<id>.config]`, but proposed values SHOULD align with the recipe `[config]` schema and SHALL NOT bypass sync-time required-field validation.

Sync SHALL pass the merged config to the recipe's `[[hooks]]` entries (`event` and `action`, both required strings). Hooks run in declaration order and are dispatched by `action`.

#### Scenario: Manifest overrides default
- **GIVEN** a recipe with `[config.timeout]` where `default = 30`
- **AND** the manifest declares `[recipes.my-recipe.config]` with `timeout = 60`
- **WHEN** sync merges config
- **THEN** the effective value for `timeout` SHALL be `60`

#### Scenario: Manifest provides required value
- **GIVEN** a recipe with `[config.board_id]` where `required = true`
- **AND** the manifest declares `[recipes.my-recipe.config]` with `board_id = "abc123"`
- **WHEN** sync merges config
- **THEN** the effective value for `board_id` SHALL be `"abc123"`
- **AND** sync SHALL proceed without error

#### Scenario: Missing required config value
- **GIVEN** a recipe with `[config.board_id]` where `required = true`
- **AND** the manifest does NOT provide `board_id` under `[recipes.my-recipe.config]`
- **WHEN** sync merges config
- **THEN** sync SHALL fail with an explicit error naming the missing required field

#### Scenario: Manifest config for recipe without schema
- **GIVEN** a recipe with no `[config]` table
- **AND** the manifest declares `[recipes.my-recipe.config]` with `foo = "bar"`
- **WHEN** sync merges config
- **THEN** sync SHALL emit a warning about unknown config fields
- **AND** sync SHALL NOT fail

#### Scenario: Config available to hooks
- **GIVEN** a recipe with `[config.board_id]` where `required = true`
- **AND** the manifest provides `board_id` under `[recipes.my-recipe.config]`
- **AND** the recipe declares a `[[hooks]]` entry with `event = "sync"` and `action = "validate-config"`
- **WHEN** sync executes the recipe hooks
- **THEN** the merged config values SHALL be passed to the hook runner
- **AND** the `validate-config` hook SHALL validate against those merged values

#### Scenario: Init proposes schema-aligned config

- **GIVEN** a recipe with `[config.board_id]` where `required = true` and `type = "string"`
- **WHEN** `ai-specs recipe init my-recipe` proposes durable manifest changes
- **THEN** the proposal SHOULD place `board_id` under `[recipes.my-recipe.config]`
- **AND** the proposed value SHOULD be compatible with the recipe config schema

#### Scenario: Init does not satisfy sync by assertion

- **GIVEN** a recipe with required config field `board_id`
- **AND** `ai-specs recipe init my-recipe` proposes `board_id = "abc123"`
- **WHEN** sync later validates the recipe
- **THEN** sync SHALL independently validate the effective config
- **AND** sync SHALL fail if the committed manifest still omits the required field

#### Scenario: Init surfaces unknown config proposal

- **GIVEN** a recipe whose `[config]` schema does not declare `unknown_key`
- **WHEN** `ai-specs recipe init my-recipe` would propose `unknown_key` under `[recipes.my-recipe.config]`
- **THEN** the init brief SHALL warn or reject the out-of-schema key
- **AND** the behavior SHALL NOT weaken sync-time unknown-config warnings

### Requirement: Config field regex validation declaration
A config field MAY declare an optional `validation` table containing `regex` (string). The regex SHALL be treated as a format constraint for the merged config value. A `regex` that is not a string, or that RE2 cannot compile, SHALL fail at parse time with an explicit error naming the field and the key, never later at sync.

#### Scenario: Valid regex validation declaration
- **GIVEN** a `recipe.toml` with `[config.board_id]` where `required = true`, `type = "string"`, and `validation.regex = "^[0-9a-fA-F]{24}$"`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass
- **AND** the config schema SHALL record the regex pattern

#### Scenario: Invalid validation structure rejected
- **GIVEN** a `recipe.toml` with `[config.board_id]` where `validation` is not a table (e.g., `validation = "string"`)
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit error naming the invalid validation structure

#### Scenario: Non-string or uncompilable regex fails at parse

- **GIVEN** a `recipe.toml` with `[config.f]` whose `validation.regex` is `5`, or a pattern RE2 rejects
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with a `*ValidationError` naming `.config.f.validation.regex`
- **AND** no sync step is reached

#### Scenario: Config field without validation parses successfully
- **GIVEN** a `recipe.toml` with `[config.timeout]` where `required = false`, `type = "integer"`, and no `validation` table
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass
- **AND** the config schema SHALL treat validation as absent

### Requirement: Sync enforces config field regex validation
During sync, the `validate-config` hook SHALL evaluate `validation.regex` against merged config values. If a value does not match the declared regex, sync SHALL fail with an explicit error.

#### Scenario: Sync passes when value matches regex
- **GIVEN** a recipe with `[config.board_id]` where `validation.regex = "^[0-9a-fA-F]{24}$"`
- **AND** the manifest declares `[recipes.my-recipe.config]` with `board_id = "69ec0a2099ea20956e371d62"`
- **WHEN** sync executes the `validate-config` hook
- **THEN** sync SHALL proceed without error

#### Scenario: Sync fails when value violates regex
- **GIVEN** a recipe with `[config.board_id]` where `validation.regex = "^[0-9a-fA-F]{24}$"`
- **AND** the manifest declares `[recipes.my-recipe.config]` with `board_id = "short123"`
- **WHEN** sync executes the `validate-config` hook
- **THEN** sync SHALL fail with an explicit error naming the field `board_id` and the expected pattern

#### Scenario: Sync ignores missing validation
- **GIVEN** a recipe with `[config.timeout]` where `required = false`, `type = "integer"`, and no `validation` table
- **AND** the manifest declares `[recipes.my-recipe.config]` with `timeout = 60`
- **WHEN** sync executes the `validate-config` hook
- **THEN** sync SHALL validate presence only and SHALL NOT fail
