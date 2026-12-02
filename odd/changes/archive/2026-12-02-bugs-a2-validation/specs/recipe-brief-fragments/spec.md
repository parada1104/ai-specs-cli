# Delta for recipe-brief-fragments

## MODIFIED Requirements

### Requirement: Two supported fragment forms

`[provides.brief]` SHALL support two syntactic forms for each contributable section.
Both forms MUST be accepted and normalized internally to a fragment with an optional `Key` (nil for
Form 1) and a `Text`.

**Form 1 — simple string array** (key is nil):
```toml
[provides.brief]
workflow_rules = [
  "Create a dedicated worktree for changes that write artifacts or modify code.",
  "Do not push to `{config.integration_branch}` without a PR.",
]
```

**Form 2 — array of inline-tables with explicit key** (enables semantic deduplication):
```toml
[[provides.brief.context_sources]]
key = "trello-source-of-truth"
text = "Trello is the source of truth for work state and dependencies."
```

A single section MAY NOT mix both forms in the same recipe declaration. Mixed-form
declarations SHALL cause a validation error.

#### Scenario: Non-string fragment text or key is rejected

- **GIVEN** a `recipe.toml` whose `[[provides.brief.<section>]]` entry has `text = 5` or `key = 5`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with `field 'text' must be a string, got int` (or the `key` equivalent)
- **AND** the recipe SHALL NOT reach the renderer, so no empty bullet is ever produced

#### Scenario: Simple array form parsed and normalized

- **GIVEN** a `recipe.toml` where `[provides.brief].workflow_rules` is a TOML string array
- **WHEN** `schema.LoadRecipeToml` (`internal/schema/recipe.go`) parses the recipe
- **THEN** each string SHALL be normalized to a `BriefFragment` with `Key` nil and `Text` equal to the string
- **AND** the resulting `BriefFragments.WorkflowRules` list SHALL preserve declaration order

#### Scenario: Inline-table form parsed and normalized

- **GIVEN** a `recipe.toml` where `[[provides.brief.context_sources]]` entries each declare `key` and `text`
- **WHEN** `schema.LoadRecipeToml` parses the recipe
- **THEN** each entry SHALL be normalized to a `BriefFragment` with the declared `Key` and `Text`
- **AND** the `Key` field SHALL be preserved for semantic deduplication

#### Scenario: Mixed-form declaration rejected

- **GIVEN** a `recipe.toml` where a section uses both a string array value AND inline-table entries
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit error naming the section and stating that mixed forms are not allowed

#### Scenario: Empty section array accepted

- **GIVEN** a `recipe.toml` where `[provides.brief].workflow_rules = []`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass
- **AND** the recipe SHALL contribute zero fragments for that section

#### Scenario: Inline-table missing text field

- **GIVEN** a `[[provides.brief.context_sources]]` entry that declares `key` but omits `text`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit error naming the missing `text` field

#### Scenario: Inline-table missing key field

- **GIVEN** a `[[provides.brief.context_sources]]` entry that declares `text` but omits `key`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit error naming the missing `key` field
