# harness-env-scaffold Specification

## Purpose

Define how interactive configure/init/recipe-add flows scaffold harness MCP
environment files: secrets in project-root `ai-specs.env`, committed examples, a
merge-safe project-root `.envrc` managed block, legacy migration, and
`direnv allow`.

## Requirements

### Requirement: Harness secrets live in ai-specs.env

When interactive configure/init/recipe-add collects MCP environment values for
enabled recipes, the system SHALL write those values to project-root
`ai-specs.env` as dotenv `KEY=value` lines. The system SHALL NOT write secret
values into project-root `.envrc`. The system SHALL NOT modify the application's
project-root `.env`.

#### Scenario: Wizard writes harness env file

- **GIVEN** enabled recipes reference `$TRELLO_API_KEY` in MCP env
- **AND** the user provides a value in the interactive prompt
- **WHEN** the env offer path completes successfully
- **THEN** `ai-specs.env` MUST contain `TRELLO_API_KEY=<value>`
- **AND** project-root `.envrc` MUST NOT contain that secret value inline

#### Scenario: Application .env is untouched

- **GIVEN** project-root `.env` already exists with application keys
- **WHEN** the env offer path writes harness values
- **THEN** project-root `.env` MUST be byte-identical to before the run

### Requirement: Committed ai-specs.env.example template

The system SHALL be able to generate project-root `ai-specs.env.example` from
enabled recipes' `[[provides.mcp]]` `$VAR` references, with empty values and
purpose/help comments. Existing `ai-specs.env.example` SHALL be backed up to
`ai-specs.env.example.bak` before overwrite. The generator SHALL NOT write any
example file under the `ai-specs/` directory (`ai-specs/.env.example` and
`ai-specs/.envrc.example` are not created or regenerated).

#### Scenario: Example lists required vars

- **GIVEN** enabled recipes require `TRELLO_API_KEY` and `CANONICAL_VAULT_PATH`
- **WHEN** `generate_env_example` runs
- **THEN** `ai-specs.env.example` MUST list both variables
- **AND** known vars MUST include curated help text when available

#### Scenario: No example under ai-specs/

- **GIVEN** a project whose `ai-specs/` has no env example files
- **WHEN** `generate_env_example` runs
- **THEN** `ai-specs/.env.example` and `ai-specs/.envrc.example` MUST NOT be
  created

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

### Requirement: Optional recipe variables never demand a value

A recipe environment variable declared optional SHALL NOT be demanded by
`configure-recipes` and SHALL NOT produce a `missing/empty in ai-specs.env`
warning from `doctor` when it has no value. Optionality SHALL be declared in the
recipe, not inferred from prose, and SHALL apply to any optional variable, never
to a named one. The declaration SHALL be one authoritative predicate used by
both the env scaffold and the doctor checks.

#### Scenario: An optional variable with no value is silent

- **GIVEN** an enabled recipe declaring a variable optional with a default
- **AND** `ai-specs.env` carries no value for it
- **WHEN** `doctor` runs
- **THEN** no `harness-env` warning names that variable
- **AND** `configure-recipes` does not prompt for it

#### Scenario: A required variable still warns

- **GIVEN** the same recipe also declaring a required variable
- **AND** `ai-specs.env` carries no value for it
- **WHEN** `doctor` runs
- **THEN** the warning names that variable and not the optional one

### Requirement: The env file is owner-only on every write

Every write path to `ai-specs.env` — `configure-recipes`, `recipe add`, the init
wizard, `gateway up` and the legacy migration — SHALL leave the file at `0600`,
including when it already existed with looser permissions, and SHALL never
expose the new contents through the old file's mode at any point during the
write: the writer SHALL create an owner-only temporary file in the target's
directory and rename it into place, so the contents become reachable only
through an inode that was created `0600`. When `ai-specs.env` is a symlink, the
file SHALL keep being a symlink and its resolved target SHALL receive the
contents, through a temporary file in the resolved target's directory.

#### Scenario: An existing world-readable env file is tightened

- **GIVEN** `ai-specs.env` exists with mode `0644`
- **WHEN** any write path rewrites it
- **THEN** its mode is `0600` afterwards

#### Scenario: The new contents never land on the old inode

- **GIVEN** `ai-specs.env` exists with mode `0644` and a hard link to its inode
- **WHEN** any write path rewrites it
- **THEN** the target is a different inode created `0600`
- **AND** the old inode still holds the previous bytes and the previous mode
- **AND** no temporary file is left in the directory

#### Scenario: A symlinked env file keeps its link

- **GIVEN** `ai-specs.env` is a symlink to `real.env`
- **WHEN** any write path rewrites it
- **THEN** `ai-specs.env` is still a symlink
- **AND** `real.env` holds the new contents at mode `0600`
- **AND** no temporary file is left in either directory

### Requirement: Doctor reports a loose env file without changing it

`doctor` SHALL warn when an existing `ai-specs.env` is accessible beyond its
owner, SHALL name the exact fix (`chmod 600`), and SHALL NOT change the file's
permissions itself.

#### Scenario: Doctor names the fix and leaves the file alone

- **GIVEN** `ai-specs.env` exists with mode `0644`
- **WHEN** `doctor` runs
- **THEN** a warning names the path and `chmod 600`
- **AND** the file's mode is still `0644` afterwards

### Requirement: Root-module formatting is checked

The repository's validation SHALL check that every Go package of the root module
is gofmt-clean, not only the nested gate module, so formatting drift cannot
accumulate outside the gate.

#### Scenario: An unformatted root-module file fails validation

- **GIVEN** a root-module Go file that `gofmt -l` lists
- **WHEN** `tests/validate.sh` runs
- **THEN** the `gofmt` check fails and names the file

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
