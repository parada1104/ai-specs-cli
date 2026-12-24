## MODIFIED Requirements

### Requirement: Four-tier skill source scanning

`sync-agent` SHALL scan exactly four tiers for skills, each candidate being a
directory that contains a `SKILL.md`, with the precedence local > recipe > dep >
bundled:

1. `ai-specs/skills/{id}/` — local project skills (highest precedence)
2. `{cache}/.recipe/{recipe-id}/skills/{id}/` — recipe-bundled skills
3. dep skills, scanned in this order: `ai-specs/.deps/{dep-id}/skills/{id}/`,
   then `{cache}/.deps/{dep-id}/skills/{id}/` — vendored dependency skills
4. `{cache}/.bundled/skills/{id}/` — CLI-bundled skills, flattened from
   `$AI_SPECS_HOME/bundled-skills/` (lowest precedence)

The winning copy of each skill id SHALL be flattened into the cache's
`resolved-skills` directory. CLI-bundled skills are recipe-independent and
shipped by the CLI. They SHALL NOT be materialized into `ai-specs/skills/` and
SHALL NOT be committed to the project. Fan-out targets remain unchanged.

#### Scenario: All higher-tier sources present

- **GIVEN** a skill with `id = "test-skill"` exists in local, recipe, and dep
  sources
- **WHEN** `sync-agent` resolves the skill path
- **THEN** it SHALL select the copy from `ai-specs/skills/test-skill/`

#### Scenario: Only recipe and dep sources present

- **GIVEN** a skill exists in cache `.recipe/my-recipe/skills/test-skill/` and
  cache `.deps/my-dep/skills/test-skill/`
- **WHEN** `sync-agent` resolves the skill path
- **THEN** it SHALL select the copy from cache `.recipe/my-recipe/skills/test-skill/`

#### Scenario: Only dep source present

- **GIVEN** a skill exists only in cache `.deps/my-dep/skills/test-skill/`
- **WHEN** `sync-agent` resolves the skill path
- **THEN** it SHALL select the copy from cache `.deps/my-dep/skills/test-skill/`

#### Scenario: In-project dep root is scanned before the cache dep root

- **GIVEN** a skill exists in `ai-specs/.deps/dep-a/skills/test-skill/` and in
  cache `.deps/dep-b/skills/test-skill/`
- **AND** no local or recipe copy exists
- **WHEN** `sync-agent` resolves the skill path
- **THEN** it SHALL select the copy from `ai-specs/.deps/dep-a/skills/test-skill/`

#### Scenario: Bundled skill resolves from cache, not project

- **GIVEN** a CLI-bundled skill `id = "context-precedence"` and no local skill of
  that id
- **WHEN** `sync-agent` resolves the skill path
- **THEN** it SHALL select the copy from `{cache}/.bundled/skills/context-precedence/`
- **AND** `ai-specs/skills/context-precedence/` MUST NOT exist after sync

#### Scenario: Local skill shadows a CLI-bundled skill of the same id

- **GIVEN** a local `ai-specs/skills/skill-creator/` authored in the project
- **AND** a CLI-bundled skill `skill-creator` in `{cache}/.bundled/skills/`
- **WHEN** `sync-agent` resolves the skill path
- **THEN** it SHALL select the local copy
- **AND** it SHALL NOT delete the locally-authored copy during cleanup
