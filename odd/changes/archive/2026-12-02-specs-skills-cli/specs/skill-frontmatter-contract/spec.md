## MODIFIED Requirements

### Requirement: Canonical local skill frontmatter
The system MUST define canonical frontmatter for local `SKILL.md` files, including required identity and provenance fields and optional sync metadata. A local `SKILL.md` MUST be validated by `ai-specs skills validate <skill_md_path>`, which reads the frontmatter in compatibility mode.

#### Scenario: Canonical local skill parses successfully
- **GIVEN** a local `SKILL.md` with `name`, `description`, `license`, `metadata.author`, `metadata.version`, and optional `metadata.scope` plus `metadata.auto_invoke`
- **WHEN** `ai-specs skills validate` reads it
- **THEN** the skill MUST be accepted with exit code 0
- **AND** one JSON line with `enabled`, `name`, `scope`, `auto_invoke`, and `warnings` MUST be printed on stdout

#### Scenario: Manual-only local skill remains valid
- **GIVEN** a local `SKILL.md` without `metadata.scope` or `metadata.auto_invoke`
- **WHEN** `ai-specs skills validate` reads it
- **THEN** the skill MUST remain valid
- **AND** the JSON line MUST report `"enabled": false` with empty `scope` and `auto_invoke`

#### Scenario: Compatibility mode normalizes legacy local metadata
- **GIVEN** a first-party local skill missing `license`, `metadata.author`, or `metadata.version`, or using scalar `metadata.scope` or `metadata.auto_invoke`
- **WHEN** `ai-specs skills validate` reads it
- **THEN** the system MUST normalize the skill with compatibility defaults (`Apache-2.0`, `unknown`, `1.0`) and a scalar list becomes a one-item list, each reported in `warnings`
- **AND** a missing `name` or `description`, a `name` that is not lowercase kebab-case, a `metadata.version` that is not a semantic version, or a non-mapping `metadata` MUST still fail with exit code 1 and a JSON error line on stderr

### Requirement: Auto-invoke metadata validation
The system MUST validate that skills intended for Auto-invoke have complete sync metadata. The validation MUST be performed by `ai-specs skills validate`, which the `skill-sync` bundled skill invokes for each `SKILL.md`; `ai-specs sync` MUST NOT invoke that validation.

#### Scenario: Incomplete sync metadata fails actionably
- **GIVEN** a skill declares `metadata.scope` without `metadata.auto_invoke`, or `metadata.auto_invoke` without `metadata.scope`
- **WHEN** `ai-specs skills validate` reads it
- **THEN** the command MUST fail with exit code 1
- **AND** stderr MUST carry a JSON error naming the missing field (`metadata.scope` or `metadata.auto_invoke`), its message, and the skill path

#### Scenario: Complete sync metadata is validated by skills validate
- **GIVEN** a local skill with complete `metadata.scope` and `metadata.auto_invoke`
- **WHEN** `ai-specs skills validate` reads it
- **THEN** the command MUST exit 0 and report `"enabled": true` with the `scope` and `auto_invoke` values

#### Scenario: Sync does not run the sync-metadata validation
- **GIVEN** a local skill with `metadata.scope` and `metadata.auto_invoke`
- **WHEN** `ai-specs sync` runs
- **THEN** sync MUST NOT invoke `ai-specs skills validate`
- **AND** `AGENTS.md` MUST NOT contain Auto-invoke rows
