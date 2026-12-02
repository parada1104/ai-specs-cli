## MODIFIED Requirements

### Requirement: CLI-bundled skills never materialize in-project

CLI-bundled skills (recipe-independent skills shipped under
`$AI_SPECS_HOME/bundled-skills/`) SHALL be flattened into the cache at
`{cache}/.bundled/skills/{id}/` and MUST NOT be written into `ai-specs/skills/`
or committed to the project. Sync SHALL delete a leftover in-project copy
(`RemoveBundledSkillLeftovers`) only when the copy's `SKILL.md` equals the bundled
source's `SKILL.md` or matches the hash recorded for that skill in the lock (both
compared with CRLF normalized to LF). A copy equal to neither is customized: sync
SHALL keep it and print a warning to stderr. An `ai-specs/skills/{id}/` with no
bundled counterpart is never touched.

#### Scenario: Leftover bundled skills removed on sync

- **GIVEN** `ai-specs/skills/{harness-lifecycle,harness-recipes,harness-skills-deps}`
  materialized by a prior CLI version and equal to the bundled source
- **WHEN** sync runs
- **THEN** those directories are deleted from the project
- **AND** the skills resolve from `{cache}/.bundled/skills/`

#### Scenario: Untouched copy from an older CLI is removed via the lock hash

- **GIVEN** `ai-specs/skills/skill-creator/SKILL.md` differs from the current bundled
  source but matches the hash the lock records for `skill-creator`
- **WHEN** sync runs
- **THEN** that directory is deleted from the project

#### Scenario: Customized copy is preserved with a warning

- **GIVEN** `ai-specs/skills/skill-creator/SKILL.md` differs from the bundled source
  and from the lock hash
- **WHEN** sync runs
- **THEN** the copy is NOT deleted
- **AND** stderr contains `keeping customized ai-specs/skills/skill-creator/ (differs from CLI-bundled source and lock; resolve manually)`

### Requirement: Recipe-provided conditional templates resolve within the overrides boundary

The `.gitignore` contract for `ai-specs/recipes/` ignores everything under
`recipes/**` except the `recipes/*/overrides/` subtree. Any
`[[provides.templates]]` entry with `condition = "not_exists"` that targets a
path under `ai-specs/recipes/{recipe-id}/` but outside
`ai-specs/recipes/{recipe-id}/overrides/` produces a file that
is silently gitignored and un-committable. Recipe manifests MUST declare
such conditional template targets under the `overrides/` subtree to produce
committable project surface. This applies to all conditional sub-kinds:
card templates (`overrides/templates/`), scripts
(`overrides/bin/`), and any future conditional target kind.

The rule is scoped to targets under `ai-specs/recipes/`. A conditional entry whose
target lies elsewhere (for example the git hook `.git/hooks/post-merge`) is outside
it.

#### Scenario: Gitignore allows overrides templates but not bare recipes paths

- **GIVEN** a project with `ai-specs/.gitignore` rendered by sync
- **WHEN** `git check-ignore` is run against
  `ai-specs/recipes/my-recipe/overrides/templates/card-feature.md`
- **THEN** the path is NOT ignored
- **AND** `git check-ignore` against
  `ai-specs/recipes/my-recipe/templates/card-feature.md` (bare, outside
  `overrides/`) reports the path IS ignored

#### Scenario: Override boundary covers all conditional template sub-paths

- **GIVEN** a recipe declaring multiple `[[provides.templates]]` entries with
  `condition = "not_exists"` targeting both
  `ai-specs/recipes/{id}/overrides/templates/` and
  `ai-specs/recipes/{id}/overrides/bin/`
- **WHEN** sync materializes all entries
- **THEN** every materialized file is committable
- **AND** no materialized file falls outside the `overrides/` subtree

#### Scenario: Targets outside `ai-specs/recipes/` are not subject to the rule

- **GIVEN** a `[[provides.templates]]` entry with `condition = "not_exists"` whose
  target is `.git/hooks/post-merge`
- **WHEN** the recipe manifest is declared
- **THEN** the `overrides/` requirement does not apply to that target

#### Scenario: Non-conditional template targets are unaffected

- **GIVEN** a `[[provides.templates]]` entry WITHOUT `condition = "not_exists"`
  (unconditional template)
- **WHEN** sync materializes the template
- **THEN** the target path behavior is unchanged (this requirement applies
  only to conditional entries whose `not_exists` semantics imply
  project-owned, committable surface)
