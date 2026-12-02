## MODIFIED Requirements

### Requirement: `skills list` reports registered, local, and catalog skills

The `ai-specs skills list` command SHALL print four sections, in this order:
registered `[[deps]]` entries with sync status (`Registered deps`), CLI-bundled
skills (`Bundled skills (CLI-shipped)`) read from the project cache
`{cache}/.bundled/skills/`, local skills in `ai-specs/skills/` (`Local skills`,
excluding registered dep ids and bundled skill ids), and available catalog
skills in `catalog/skills/` (`Available catalog skills`). A dep SHALL show
`✓ installed` when `ai-specs/.deps/<id>/skills/<id>/SKILL.md` exists and
`✗ not synced` otherwise. When there are no `[[deps]]` entries, the deps section
SHALL show `(none)`. The command SHALL NOT create the cache directory or write
any project file.

#### Scenario: Output shows the four sections

- **GIVEN** a project with `ai-specs/ai-specs.toml`
- **WHEN** the user runs `ai-specs skills list`
- **THEN** the output SHALL show four sections:
  - registered `[[deps]]` with sync status
  - CLI-bundled skills from the project cache `{cache}/.bundled/skills/`
  - local skills in `ai-specs/skills/`
  - available catalog skills in `catalog/skills/`

#### Scenario: Empty deps section shows (none)

- **GIVEN** no `[[deps]]` entries
- **WHEN** the user runs `ai-specs skills list`
- **THEN** the deps section SHALL show `(none)`
