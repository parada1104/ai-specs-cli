## ADDED Requirements

### Requirement: Skill registry artifact and writer are retired

The system SHALL NOT generate a skill registry artifact: no writer of
`ai-specs/.skill-registry.md` or `.atl/skill-registry.md` exists. The only reader
of `.atl/skill-registry.md` SHALL be `ai-specs rules-audit`, which reads it
read-only when present. `AGENTS.md` SHALL NOT render an `<available_skills>`
block.

#### Scenario: rules-audit reads an existing registry

- **GIVEN** a project with `.atl/skill-registry.md` listing skill ids in backticks
- **WHEN** `ai-specs rules-audit` runs
- **THEN** the inventory SHALL report the registry as present with those skill ids
- **AND** the file SHALL NOT be modified

#### Scenario: rules-audit tolerates a missing registry

- **GIVEN** a project without `.atl/skill-registry.md`
- **WHEN** `ai-specs rules-audit` runs
- **THEN** the inventory SHALL report the registry as not present with no skill ids

#### Scenario: AGENTS.md has no skill index block

- **WHEN** `ai-specs sync` regenerates `AGENTS.md`
- **THEN** `AGENTS.md` SHALL NOT contain an `<available_skills>` block
