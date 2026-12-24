# external-dirs-layout Specification

## Purpose

Define the project-surface vs CLI-cache split for materialization.
Recipe origin, recipe-deps, managed commands, resolved-skills flatten, and
CLI-bundled skills live under `$AI_SPECS_HOME/cache/projects/<key>/`. The
committed project surface keeps `ai-specs.toml`, local `ai-specs/skills/`,
declared recipe overrides under `ai-specs/recipes/*/overrides/`, and (when
present) regenerable toml-deps under gitignored `ai-specs/.deps/`.

## Requirements

### Requirement: Init does not create in-project origin dirs

`ai-specs init` MUST NOT create in-project `.recipe/` directories. It MUST NOT
pre-create empty `ai-specs/.deps/` — that tree appears only when a toml-dep is
vendored. Leftover `.recipe/` cleanup is handled during sync migration.

#### Scenario: Fresh init

- **WHEN** `ai-specs init` runs in a new project
- **THEN** the project MUST NOT require `ai-specs/.recipe/`
- **AND** `ai-specs/.deps/` MUST NOT exist until a toml-dep is vendored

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

### Requirement: Recipe skill layout

Recipe bundled skill origin SHALL live at `{cache}/.recipe/{id}/skills/{skill}/`.

#### Scenario: Recipe skills in cache

- **WHEN** materialize runs for a recipe
- **THEN** bundled skills are staged under the cache `.recipe` path
- **AND** catalog content matches the installed CLI

### Requirement: Dependency skill layout

Recipe-dependency skill origin SHALL live at `{cache}/.deps/{dep}/skills/{skill}/`.
Toml-deps declared in the project `ai-specs.toml` (`[[deps]]`) SHALL materialize
in-project instead (see toml-deps requirement).

#### Scenario: Recipe-dep skills in cache

- **WHEN** vendor sync runs for a recipe dependency
- **THEN** dependency skills are staged under the cache `.deps` path

### Requirement: toml-deps materialize in-project (gitignored)

Dependencies declared in the project `ai-specs.toml` (`[[deps]]`, added via
`add-dep`) are project governance. Their skills SHALL materialize in-project at
`ai-specs/.deps/{dep}/skills/{skill}/` and SHALL be gitignored (regenerable from
the declared git source). Dependencies pulled in transitively by a recipe
(recipe-deps) are unaffected and SHALL remain under `{cache}/.deps/`.

#### Scenario: toml-dep in-project and ignored

- **GIVEN** a dependency declared in `ai-specs.toml`
- **WHEN** vendor sync runs
- **THEN** its skills materialize under `ai-specs/.deps/`
- **AND** `ai-specs/.gitignore` lists `.deps/`

#### Scenario: recipe-dep stays in cache

- **GIVEN** a dependency vendored by an enabled recipe (not declared in
  `ai-specs.toml`)
- **WHEN** vendor sync runs
- **THEN** its skills materialize under `{cache}/.deps/`, not in-project

### Requirement: Local skills exclusivity

`ai-specs/skills/` SHALL contain only local user skills after sync.

#### Scenario: No skills pollution

- **WHEN** sync completes
- **THEN** `ai-specs/skills/` contains only local skills

### Requirement: recipes/ user surface

`ai-specs/recipes/` SHALL hold only the project-owned override surface. The
project-owned override surface (`ai-specs/recipes/{id}/overrides/`) SHALL be
committed. Bundled recipe docs, hooks, and default templates SHALL resolve from
the cache and SHALL NOT be required as committed content under
`ai-specs/recipes/`. Sync SHALL gitignore `ai-specs/recipes/` with negations
that re-include only the declared override surface.

#### Scenario: Only overrides committed

- **WHEN** sync completes
- **THEN** `ai-specs/.gitignore` ignores `recipes/**` except
  `recipes/*/overrides/`
- **AND** bundled recipe docs/hooks/templates are not required as committed
  content

#### Scenario: Not origin

- **WHEN** sync completes
- **THEN** skills and deps are not required under `ai-specs/recipes/` as origin paths

### Requirement: In-project surface gitignore

`ai-specs/.gitignore` SHALL ignore `.deps/` (toml-dep materialization) and
`recipes/**` (except the declared override surface). Root `.gitignore` SHALL
NOT list `ai-specs/.recipe/` or `ai-specs/.deps/` as agent-surface entries
(recipe/dep origin for recipes lives under `$AI_SPECS_HOME` cache; toml-deps
are ignored via the nested `ai-specs/.gitignore`).

#### Scenario: Gitignore generation

- **WHEN** `ai-specs init` or `sync` completes
- **THEN** `ai-specs/.gitignore` ignores `.deps/` and `recipes/**` except
  `recipes/*/overrides/`
- **AND** root `.gitignore` does NOT require `ai-specs/.recipe/`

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
