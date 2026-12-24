## ADDED Requirements

### Requirement: The CLI ships no harness literacy skills

The CLI MUST NOT bundle `harness-lifecycle`, `harness-recipes`,
`harness-skills-deps` or `harness-migrate`. Agents get that guidance from
`ai-specs guide <topic>` and from the global `ai-specs` skill that
`ai-specs setup` installs. On the next `sync` the four MUST leave the project's
resolved skills and the bundled cache. A project's own skill with one of those
names MUST be kept.

#### Scenario: A synced project loses the retired skills

- **GIVEN** the cache of a project holds the four from an older CLI
- **WHEN** `ai-specs sync` runs
- **THEN** none of them is in `{cache}/.bundled/skills/` or `{cache}/resolved-skills/`

#### Scenario: A local skill of the same name stays

- **GIVEN** `ai-specs/skills/harness-recipes/SKILL.md` written by the project
- **WHEN** `ai-specs sync` runs
- **THEN** that file is unchanged and it is the resolved `harness-recipes`

## REMOVED Requirements

### Requirement: refresh-bundled literacy matches cache flatten

### Requirement: Always-on bundled literacy skills

### Requirement: Domain coverage across the three skills

### Requirement: Path resolution is a footnote, not a project bin

### Requirement: Playbook commands stay aligned with the public CLI
