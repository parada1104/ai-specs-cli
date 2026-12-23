## MODIFIED Requirements

### Requirement: sync regenerates example + warns on missing values

When `ai-specs sync` runs, the system SHALL:
1. Regenerate project-root `ai-specs.env.example` from enabled recipes.
2. Report as a non-fatal warning every required env var (declared by an enabled
   recipe) that has no value in the process environment, `ai-specs.env` or
   `ai-specs credentials`, naming both ways to set it.

The step MUST be deterministic and non-interactive: it never prompts, never
writes `ai-specs.env` or `.envrc`, and never touches the application's project-root `.env`.

#### Scenario: sync surfaces newly enabled recipe env var

- **GIVEN** `ai-specs.toml` enables a recipe whose `[[provides.mcp]]` env
  references `$CANONICAL_VAULT_PATH`
- **AND** a previous sync ran when the recipe was disabled
- **WHEN** `ai-specs sync` runs again
- **THEN** `ai-specs.env.example` MUST now contain `CANONICAL_VAULT_PATH=` with
  its purpose/help comment

#### Scenario: sync leaves .envrc alone

- **GIVEN** a project with no `.envrc`, and another whose `.envrc` has custom lines or the old managed block
- **WHEN** `ai-specs sync` runs in each
- **THEN** the first still has no `.envrc` and the second is byte-identical

#### Scenario: sync warns about empty required vars

- **GIVEN** enabled recipes require `CANONICAL_VAULT_PATH`
- **AND** no source defines `CANONICAL_VAULT_PATH`
- **WHEN** `ai-specs sync` runs
- **THEN** sync MUST emit a non-fatal warning that `CANONICAL_VAULT_PATH` still
  needs a value
- **AND** the sync MUST still complete successfully (exit 0)

#### Scenario: sync does not write secrets or touch app .env

- **GIVEN** a project where the interactive offer path never wrote `ai-specs.env`
- **WHEN** `ai-specs sync` runs
- **THEN** `ai-specs.env` MUST NOT be created by sync
- **AND** project-root `.env` MUST be unchanged
- **AND** the step MUST complete without prompting

### Requirement: Legacy harness env migration

When `ai-specs/.envrc` exists, the system SHALL parse `export VAR=...` lines and
merge values into project-root `ai-specs.env` without overwriting non-empty
existing keys, and rename the legacy file to a backup. When nested `ai-specs/.env` exists, the system SHALL merge its
dotenv keys into `ai-specs.env` the same way and rename it to a backup.

#### Scenario: Migrate exports into ai-specs.env

- **GIVEN** `ai-specs/.envrc` contains `export TRELLO_TOKEN="abc"`
- **AND** `ai-specs.env` does not define `TRELLO_TOKEN`
- **WHEN** migration runs
- **THEN** `ai-specs.env` MUST contain `TRELLO_TOKEN=abc`
- **AND** `ai-specs/.envrc` MUST no longer exist as the active file
- **AND** a backup of the legacy file MUST exist

#### Scenario: Migrate nested ai-specs/.env

- **GIVEN** `ai-specs/.env` contains `TRELLO_API_KEY=legacy`
- **AND** `ai-specs.env` does not define `TRELLO_API_KEY`
- **WHEN** nested migration runs
- **THEN** `ai-specs.env` MUST contain `TRELLO_API_KEY=legacy`
- **AND** `ai-specs/.env` MUST no longer exist as the active file
- **AND** a backup of the nested file MUST exist

## ADDED Requirements

### Requirement: ai-specs neither needs nor writes .envrc

No command SHALL create, edit or remove a project's `.envrc`, run `direnv` or ask
for it. A block written by an older version (between `# managed-by: ai-specs (do
not remove block)` and `# end managed-by: ai-specs`) stays, because it also loads
the application's `.env`. One exception keeps an existing setup working: in a
linked worktree outside a primary checkout whose `.envrc` has that block, the
bootstrap writes the same block when Git ignores the worktree's `.envrc`.

#### Scenario: New project

- **GIVEN** a new project whose recipes need variables
- **WHEN** `init`, `configure-recipes` and `sync` run
- **THEN** no `.envrc` exists and no output mentions direnv

#### Scenario: Worktree of a project that already uses the block

- **GIVEN** a primary checkout whose `.envrc` has the block, and an external linked worktree where `.envrc` is ignored
- **WHEN** the worktree is bootstrapped
- **THEN** its `.envrc` has the block and custom lines are preserved

## REMOVED Requirements

### Requirement: Merge-safe project-root .envrc managed block

### Requirement: direnv allow on project root
