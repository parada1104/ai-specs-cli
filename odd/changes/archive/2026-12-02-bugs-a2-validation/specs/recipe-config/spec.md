# Delta for recipe-config

## MODIFIED Requirements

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
