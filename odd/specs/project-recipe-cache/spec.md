# project-recipe-cache Specification

## Purpose

NEW capability. Defines the per-project CLI cache for recipe origin staging: cache root and keying under `$AI_SPECS_HOME`, layout for `.recipe`, `.deps`, managed commands, and resolved-skills flatten output, shared resolver usage across materialize/vendor/skill-resolution/flatten/orphan paths, and migration cleanup of in-project origin trees.

## Requirements

### Requirement: Cache root and key

The system SHALL stage recipe origin under `$AI_SPECS_HOME/cache/projects/<key>/`. The cache key SHALL be `<12 hex>-<sanitized basename>`: the first 12 hex characters of `sha256(realpath(project_root))`, a hyphen, and the basename of the real path with every run of characters outside `A-Za-z0-9._-` replaced by `-` and leading/trailing `-`, `.` and `_` trimmed (`project` when nothing remains). A sidecar `meta.toml` SHALL record `project_root` (kept current on every sync) and `created_at` (UTC timestamp, written when the file is created) for doctor/debug. The cache root MUST NOT use XDG paths.

#### Scenario: Cache path

- GIVEN project root `/p` and a configured `AI_SPECS_HOME`
- WHEN sync runs
- THEN origin materializes under `$AI_SPECS_HOME/cache/projects/<key>/`
- AND the sidecar records `project_root` as the realpath of `/p`
- AND the sidecar records `created_at`

### Requirement: Cache layout and project surface split

The cache SHALL contain `.recipe` (bundled recipe skills), `.deps` (recipe dep skills), `.bundled` (CLI-bundled skills, with `.bundled/commands`), `commands` (managed command staging), `resolved-skills`, and `backups` (immutable gate snapshots), plus `meta.toml`. The project SHALL retain `ai-specs.toml`, `ai-specs/skills/`, `ai-specs/recipes/` (docs, hooks, project-specific `not_exists` templates), and the in-project, gitignored `ai-specs/.deps/` where the manifest `[[deps]]` are vendored. Recipe origin skills, recipe dep skills, managed commands, resolved-skills, and shared CLI helpers MUST NOT remain required under the project tree.

#### Scenario: Surface split

- GIVEN an enabled recipe
- WHEN sync completes
- THEN skills, recipe dep skills, managed commands, and resolved-skills live under the cache
- AND docs and hooks remain under `ai-specs/recipes/`
- AND `ai-specs/skills/` contains only local user skills
- AND shared helpers are invoked from `$AI_SPECS_HOME`, not from `ai-specs/bin/`

#### Scenario: Manifest deps stay in the project

- GIVEN a manifest that declares `[[deps]]`
- WHEN sync vendors them
- THEN they are written under the in-project `ai-specs/.deps/`
- AND `ai-specs/.deps/` is gitignored

### Requirement: Leftover origin cleanup

Sync SHALL delete a leftover in-project `ai-specs/.recipe` when present, after
migrating any `ai-specs/.recipe/<recipe>/overrides/` to
`ai-specs/recipes/<recipe>/overrides/` (the leftover is kept with a warning when a
migration fails or cannot be verified). Sync MUST NOT delete `ai-specs/.deps/`: it is
the in-project home of the manifest `[[deps]]`, not a leftover. Init MUST NOT require or
create the in-project `ai-specs/.recipe` origin directory. Sync SHALL also delete leftover
`ai-specs/.resolved-skills/` and `ai-specs/.internal/`, plus a stale managed
`ai-specs/bin/premerge_guardian.py` (and an empty `ai-specs/bin/` directory).

#### Scenario: Leftover rm

- GIVEN a leftover `ai-specs/.recipe` directory
- WHEN sync runs
- THEN the tree is deleted from the project

#### Scenario: In-project deps are not leftover

- GIVEN an `ai-specs/.deps/` directory holding vendored manifest deps
- WHEN sync runs
- THEN `ai-specs/.deps/` is not deleted

#### Scenario: Legacy skill-cache leftover rm

- GIVEN leftover `ai-specs/.resolved-skills/` and/or `ai-specs/.internal/`
- WHEN sync runs
- THEN those trees are deleted from the project

#### Scenario: Stale bin helper leftover rm

- GIVEN leftover `ai-specs/bin/premerge_guardian.py`
- WHEN sync runs
- THEN that file is deleted
- AND `ai-specs/bin/` is removed when empty

### Requirement: Shared CLI helpers stay in AI_SPECS_HOME

Shared recipe helpers that are identical for every project (for example the
`ai-specs gates premerge` command) SHALL live under `$AI_SPECS_HOME`. Sync MUST NOT stage
those helpers into the project tree under `ai-specs/bin/` or under the
per-project cache.

#### Scenario: No in-project premerge helper

- GIVEN an enabled recipe that previously staged `ai-specs/bin/premerge_guardian.py`
- WHEN sync completes
- THEN the project MUST NOT require `ai-specs/bin/premerge_guardian.py`
- AND agents invoke `ai-specs gates premerge`

### Requirement: Root agent gitignore refresh on sync

Sync SHALL refresh the managed agent-generated block in the project root
`.gitignore` from `templates/gitignore-root.tmpl` whenever the block markers
are present (or append the block when missing).

#### Scenario: Sync adds missing .pi ignore

- GIVEN a root `.gitignore` whose managed agent block lacks `.pi/`
- WHEN sync runs
- THEN the managed block matches the current template
- AND `.pi/` is ignored

### Requirement: Shared cache resolver

Materialize, vendor, skill-resolution, flatten, and orphan cleanup MUST resolve cache paths through one shared resolver module. No component SHALL hardcode in-project `ai-specs/.recipe` or `ai-specs/.deps` for origin staging.

#### Scenario: Orphan via resolver

- GIVEN a recipe disabled after cache materialization
- WHEN sync runs
- THEN cache origin for that recipe is cleaned via the shared resolver

### Requirement: Runtime snapshot follows the enabled worktree-flow recipe

The per-project runtime snapshot (`runtime.toml` in the CLI-home project cache)
SHALL carry a `[worktree_gate]` table only while `worktree-flow` is enabled. A
successful sync with no recipe contributing the snapshot SHALL remove it. When
only `trello-mcp-workflow` remains enabled, the snapshot SHALL keep its
`[tracker_gate]` hint and SHALL NOT carry a `[worktree_gate]` table, so the
worktree verbs read no policy from it. A failed sync SHALL keep the snapshot the
previous successful sync published.

#### Scenario: Disabling worktree-flow with no other contributing recipe

- GIVEN a project synced with `worktree-flow` enabled
- WHEN `worktree-flow` is disabled and the sync succeeds
- THEN `runtime.toml` SHALL NOT exist

#### Scenario: Disabling worktree-flow while trello-mcp-workflow stays enabled

- GIVEN a project synced with `worktree-flow` and `trello-mcp-workflow` enabled
- WHEN `worktree-flow` is disabled and the sync succeeds
- THEN `runtime.toml` SHALL contain `[tracker_gate]` and SHALL NOT contain `[worktree_gate]`

#### Scenario: A failed disabling run keeps the snapshot

- GIVEN a project synced with `worktree-flow` enabled
- WHEN `worktree-flow` is disabled and a later step of the sync fails
- THEN `runtime.toml` SHALL keep the previously published `[worktree_gate]` table
