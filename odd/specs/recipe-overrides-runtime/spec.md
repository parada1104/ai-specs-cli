# recipe-overrides-runtime Specification

## Purpose

Define the runtime override loading contract for recipe-bundled skills, allowing projects to customize recipe-provided behavior without modifying cache-staged origin files.

## Requirements

### Requirement: Override config loading

No loader reads `ai-specs/recipes/{recipe-id}/overrides/config.toml`. The CLI SHALL NOT apply a file at that path as configuration; recipe configuration comes from `[recipes.{recipe-id}.config]` in `ai-specs.toml`.

#### Scenario: Override config file is not read

- **GIVEN** recipe `my-recipe` is enabled
- **AND** `ai-specs/recipes/my-recipe/overrides/config.toml` exists
- **WHEN** sync runs
- **THEN** the file SHALL NOT change the resolved configuration of `my-recipe`
- **AND** sync SHALL NOT fail because of the file

### Requirement: Override template loading

The override surface is the seeded template tree. A recipe's `[[provides.templates]]` entries with `condition = "not_exists"` SHALL be seeded by sync under `ai-specs/recipes/{recipe-id}/overrides/templates/` when absent. The CLI SHALL NOT load templates from that directory at runtime. A seeded file is a project file: sync SHALL preserve it according to `override-ownership`, and the recipe-artifact prune SHALL NOT select a path under `overrides/`.

#### Scenario: Template is seeded under overrides

- **GIVEN** an enabled recipe whose `[[provides.templates]]` entry has `condition = "not_exists"` and `target = "ai-specs/recipes/my-recipe/overrides/templates/custom.md"`
- **AND** no file exists at that target
- **WHEN** sync runs
- **THEN** the file SHALL be written at the target

#### Scenario: Edited seeded template is preserved

- **GIVEN** a seeded template that the user has edited
- **WHEN** sync runs
- **THEN** the file SHALL remain unchanged, per `override-ownership`

### Requirement: Overrides apply only to their parent recipe

No runtime override loader exists, so no file under `ai-specs/recipes/{recipe-id}/overrides/` SHALL be applied to any recipe. Each seeded template belongs to the recipe whose `[[provides.templates]]` entry declares its target.

#### Scenario: No override is applied at runtime

- **GIVEN** files under `ai-specs/recipes/recipe-a/overrides/`
- **WHEN** a skill runs under `recipe-b` or under `recipe-a`
- **THEN** the CLI SHALL NOT apply those files as overrides to either recipe

### Requirement: Override migration from legacy origin

When leftover in-project `ai-specs/.recipe/{recipe-id}/overrides/` exists and `ai-specs/recipes/{recipe-id}/overrides/` is absent, sync SHALL migrate overrides to the in-project recipes path before deleting legacy origin trees. When the destination already exists, sync SHALL NOT overwrite it and SHALL keep the legacy tree.

#### Scenario: Migrate before leftover rm

- **GIVEN** leftover `ai-specs/.recipe/my-recipe/overrides/`
- **AND** `ai-specs/recipes/my-recipe/overrides/` does not exist
- **WHEN** sync runs
- **THEN** overrides are migrated to `ai-specs/recipes/my-recipe/overrides/`
- **AND** legacy in-project origin trees are removed afterward

#### Scenario: Existing destination keeps the legacy tree

- **GIVEN** leftover `ai-specs/.recipe/my-recipe/overrides/`
- **AND** `ai-specs/recipes/my-recipe/overrides/` already exists
- **WHEN** sync runs
- **THEN** the existing destination is not modified
- **AND** sync warns that it cannot verify the migration is complete and keeps `ai-specs/.recipe/my-recipe/overrides/`
- **AND** sync skips removing `ai-specs/.recipe/`

### Requirement: Conditional template targets MUST reside under the overrides boundary

`[[provides.templates]]` entries declaring `condition = "not_exists"` in a
recipe manifest MUST target a path under
`ai-specs/recipes/{recipe-id}/overrides/`. The project `.gitignore` only
re-includes the `overrides/` subtree; any conditional template targeting a
bare `ai-specs/recipes/{id}/templates/` or `ai-specs/recipes/{id}/bin/` path
is silently gitignored and therefore un-committable after first
materialization. Recipe authors MUST place conditional template targets under
`overrides/` so the materialized files are tracked project surface.

#### Scenario: Conditional template targets overrides path

- **GIVEN** a recipe `my-recipe` with a `[[provides.templates]]` entry
  declaring `condition = "not_exists"`
- **AND** `target = "ai-specs/recipes/my-recipe/overrides/templates/card-feature.md"`
- **WHEN** `ai-specs sync` materializes the template on a fresh project
- **THEN** the file is written at the declared target path
- **AND** `git check-ignore` confirms the path is NOT ignored (committable)

#### Scenario: Conditional template targets bare path (non-committable)

- **GIVEN** a recipe `my-recipe` with a `[[provides.templates]]` entry
  declaring `condition = "not_exists"`
- **AND** `target = "ai-specs/recipes/my-recipe/templates/card-feature.md"`
  (outside `overrides/`)
- **WHEN** `ai-specs sync` materializes the template
- **THEN** the file is written at the declared target path
- **AND** `git check-ignore` confirms the path IS ignored (un-committable)
- **AND** the file will not appear in `git status` for the project

#### Scenario: Bin script target under overrides

- **GIVEN** a recipe `my-recipe` with a `[[provides.templates]]` entry
  declaring `condition = "not_exists"`
- **AND** `target = "ai-specs/recipes/my-recipe/overrides/bin/cleanup.sh"`
- **WHEN** `ai-specs sync` materializes the script
- **THEN** the file is committable under the `overrides/` boundary
