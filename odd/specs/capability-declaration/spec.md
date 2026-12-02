# capability-declaration Specification

## Purpose

Define how recipes declare semantic capabilities via the `[[capabilities]]` table in `recipe.toml`.

## Requirements

### Requirement: Capability table syntax

A recipe MAY declare zero or more capabilities using `[[capabilities]]` tables. Each table SHALL contain an `id` field whose value is a non-empty kebab-case string (`^[a-z0-9]+(-[a-z0-9]+)*$`: lowercase letters and digits, single hyphens between segments, no leading, trailing or repeated hyphen); surrounding whitespace is trimmed before the shape is checked, so `id = "  tracker  "` is accepted as `tracker`.

#### Scenario: Valid single capability declaration
- **GIVEN** a `recipe.toml` with `[[capabilities]]` and `id = "tracker"`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass
- **AND** the capability SHALL be recorded for binding resolution

#### Scenario: Valid multiple capability declarations
- **GIVEN** a `recipe.toml` with two `[[capabilities]]` tables having ids `"tracker"` and `"canonical-memory"`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass
- **AND** both capabilities SHALL be recorded

#### Scenario: Surrounding whitespace is trimmed
- **GIVEN** a `recipe.toml` with `[[capabilities]]` and `id = "  tracker  "`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass
- **AND** the capability SHALL be recorded with the id `"tracker"`

#### Scenario: Missing capability id
- **GIVEN** a `recipe.toml` with `[[capabilities]]` that omits the `id` field
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with the error `missing or invalid required field 'id'`

#### Scenario: Empty capability id
- **GIVEN** a `recipe.toml` with `[[capabilities]]` and `id = ""` (or an `id` of only whitespace)
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with the error `missing or invalid required field 'id'`

#### Scenario: Non-kebab capability id
- **GIVEN** a `recipe.toml` with `[[capabilities]]` and `id = "Tracker_Ledger"` (or `id = "tracker-"`)
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with `capability id 'Tracker_Ledger' must be kebab-case`

#### Scenario: Recipe with no capabilities
- **GIVEN** a `recipe.toml` that contains no `[[capabilities]]` tables
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass
- **AND** the recipe SHALL be treated as having zero declared capabilities

#### Scenario: Duplicate capability ids within a recipe
- **GIVEN** a `recipe.toml` with two `[[capabilities]]` tables both having `id = "tracker"`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an error `duplicate capability id 'tracker'`

### Requirement: Capability id validation is covered by tests

The recipe parser tests SHALL cover the missing-id, empty-id, and duplicate-id errors of `[[capabilities]]` tables.

#### Scenario: Error cases are pinned by tests
- **GIVEN** the recipe schema test suite
- **WHEN** it runs
- **THEN** it SHALL assert the missing-id, empty-id, and duplicate-id failures
