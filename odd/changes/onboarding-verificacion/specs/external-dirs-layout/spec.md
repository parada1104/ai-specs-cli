# Delta: external-dirs-layout

## MODIFIED Requirements

### Requirement: CLI-bundled skills never materialize in-project

CLI-bundled skills (recipe-independent skills shipped under
`$AI_SPECS_HOME/bundled-skills/`) SHALL be flattened into the cache at
`{cache}/.bundled/skills/{id}/` and MUST NOT be written into `ai-specs/skills/`
or committed to the project. Sync SHALL delete a leftover in-project copy
(`RemoveBundledSkillLeftovers`) only when every file in the copy equals the bundled
source's file or matches the hash recorded for it in the lock (both compared with CRLF
normalized to LF). A copy with an edited `SKILL.md`, or with any other file, is
customized: sync SHALL keep all of it and print a warning to stderr. An `ai-specs/skills/{id}/` with no
bundled counterpart is never touched, except a retired skill (`harness-lifecycle`,
`harness-migrate`, `harness-recipes`, `harness-skills-deps`) that matches its lock hashes. A
retired copy that the lock records and the user changed is kept with a warning too.

#### Scenario: Leftover bundled skills removed on sync

- **GIVEN** `ai-specs/skills/{context-precedence,skill-creator,skill-sync}`
  materialized by a prior CLI version and equal to the bundled source
- **WHEN** sync runs
- **THEN** those directories are deleted from the project
- **AND** the skills resolve from `{cache}/.bundled/skills/`

#### Scenario: Untouched copy from an older CLI is removed via the lock hash

- **GIVEN** `ai-specs/skills/skill-creator/SKILL.md` differs from the current bundled
  source but matches the hash the lock records for `skill-creator`
- **WHEN** sync runs
- **THEN** that directory is deleted from the project

#### Scenario: Untouched copy of a retired skill is removed

- **GIVEN** `ai-specs/skills/harness-recipes/SKILL.md` matches the hash the lock records
- **WHEN** sync runs with a CLI that no longer ships it
- **THEN** that directory is deleted; without a matching hash it is kept

#### Scenario: A file the user added keeps the copy

- **GIVEN** an untouched `SKILL.md` and a `NOTES.md` of the user in
  `ai-specs/skills/harness-recipes/`
- **WHEN** sync runs
- **THEN** both files stay, and stderr names `NOTES.md`

#### Scenario: Customized copy is preserved with a warning

- **GIVEN** `ai-specs/skills/skill-creator/SKILL.md` differs from the bundled source
  and from the lock hash
- **WHEN** sync runs
- **THEN** the copy is NOT deleted
- **AND** stderr contains `keeping customized ai-specs/skills/skill-creator/ (differs from CLI-bundled source and lock; resolve manually)`
