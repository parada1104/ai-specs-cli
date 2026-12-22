# project-test-command Specification

## Requirements

### Requirement: Declared test commands from [project]

The manifest's `[project].test_command` MUST accept a non-empty string or an array of non-empty
strings; it is the repository-root scope. `[project.test_commands]` MUST map keys that are listed in
`[project].subrepos` to a string or array of non-empty strings, each key a subrepo scope. The
resolver (`internal/testcmd`) MUST return the root commands first and then each subrepo's commands in
`[project].subrepos` order. A wrong type, an empty value, or a `test_commands` key that is not a
declared subrepo MUST be reported as an error, and `Declared` MUST report that a test command key is
present even when it is invalid.

#### Scenario: root string and per-subrepo table

- GIVEN `[project].test_command = "./tests/validate.sh"`, `subrepos = ["web", "api"]`, `[project.test_commands] "web" = "npm test"` and `"api" = ["go test ./...", "golangci-lint run"]`
- WHEN the resolver resolves the manifest
- THEN the result MUST be `(".", "./tests/validate.sh")`, `("web", "npm test")`, `("api", "go test ./...")`, `("api", "golangci-lint run")` in that order

#### Scenario: undeclared subrepo key

- GIVEN `subrepos = ["web"]` and `[project.test_commands] "api" = "go test ./..."`
- WHEN the resolver resolves the manifest
- THEN it MUST return the error `[project].test_commands.api is not a declared subrepo`

### Requirement: Retired tdd-flow test_command migrates to [project] on sync

`ai-specs sync` MUST move `[recipes.tdd-flow.config].test_command = X` to `[project].test_command = X`,
inserting into the existing `[project]` table or creating it. The rewrite MUST keep comments and every
other key. The migration MUST run before sync removes the retired `[recipes.tdd-flow]` section, so
the value survives an upgrade from any earlier version.
When `[project].test_command` already holds the same value, only the recipe key MUST be removed. When it
holds a different value, sync MUST refuse with `ERROR: cannot migrate [recipes.tdd-flow.config].test_command: [project].test_command already set to a different value`,
exit 1, and leave `ai-specs.toml` byte-identical. With no recipe test_command the migration MUST be a no-op.

#### Scenario: migrated value

- GIVEN `ai-specs.toml` has `[recipes.tdd-flow.config] test_command = './tests/run.sh'` and no `[project].test_command`
- WHEN `ai-specs sync` runs
- THEN stdout MUST contain the line `  ✓ migrated [recipes.tdd-flow.config].test_command to [project].test_command`
- AND `[project].test_command` MUST equal `./tests/run.sh`
- AND no `[recipes.tdd-flow]` section or subtable MUST remain

#### Scenario: conflicting value refused

- GIVEN `[project].test_command = "make test"` and `[recipes.tdd-flow.config].test_command = './tests/run.sh'`
- WHEN `ai-specs sync` runs
- THEN the exit code MUST be 1
- AND stderr MUST contain the `ERROR: cannot migrate [recipes.tdd-flow.config].test_command: [project].test_command already set to a different value` line
- AND `ai-specs.toml` MUST be byte-identical to its state before the run

### Requirement: Retired tdd-flow recipe is removed on sync

The catalog MUST NOT ship `tdd-flow`. When a manifest still has `[recipes.tdd-flow]`, enabled or not,
`ai-specs sync` MUST succeed, remove that section and its subtables, remove every `[[bindings]]` entry
whose `recipe` is `tdd-flow`, and print one notice that names `[project].test_command` and
`ai-specs verify`. It MUST keep `[project].test_command`, every other section and the full-line
comments of the removed sections. Sync MUST remove the skill, command and README that ai-specs
materialized for the recipe. A README whose bytes differ from what ai-specs wrote MUST stay in place; a
command copy whose bytes differ MUST be saved to the project cache before it is removed, and sync MUST
print the path of the copy. A later sync MUST NOT mention the recipe or change the manifest again.

#### Scenario: active recipe is retired

- GIVEN `[project].test_command = "true"` and `[recipes.tdd-flow] enabled = true` with a comment above it
- WHEN `ai-specs sync` runs
- THEN the exit code MUST be 0
- AND stdout MUST contain the line `  ✓ recipe 'tdd-flow' is retired (use [project].test_command and ai-specs verify); removed it from ai-specs/ai-specs.toml`
- AND the manifest MUST keep the comment and `[project].test_command`, and MUST NOT have a `[recipes.tdd-flow]` section

#### Scenario: binding to the retired recipe

- GIVEN `[[bindings]] capability = "test-runner" recipe = "tdd-flow"` next to the enabled recipe
- WHEN `ai-specs sync` runs
- THEN the exit code MUST be 0
- AND that `[[bindings]]` entry MUST be gone and every other binding MUST stay

#### Scenario: edited README is kept

- GIVEN `ai-specs/recipes/tdd-flow/README.md` was materialized by ai-specs and then edited
- WHEN `ai-specs sync` runs
- THEN the file MUST be byte-identical to its state before the run

#### Scenario: edited command is backed up

- GIVEN `.claude/commands/tdd.md` was materialized by ai-specs and then edited
- WHEN `ai-specs sync` runs
- THEN the command MUST be removed
- AND the printed backup path MUST hold the edited bytes

#### Scenario: the recipe cannot be added

- GIVEN a project without `tdd-flow`
- WHEN `ai-specs recipe add tdd-flow` runs
- THEN the exit code MUST be 1 and `ai-specs.toml` MUST be byte-identical
