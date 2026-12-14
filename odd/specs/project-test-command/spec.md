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
other key, keep `[recipes.tdd-flow] enabled`, and drop an emptied `[recipes.tdd-flow.config]` header.
When `[project].test_command` already holds the same value, only the recipe key MUST be removed. When it
holds a different value, sync MUST refuse with `ERROR: cannot migrate [recipes.tdd-flow.config].test_command: [project].test_command already set to a different value`,
exit 1, and leave `ai-specs.toml` byte-identical. With no recipe test_command the migration MUST be a no-op.

#### Scenario: migrated value

- GIVEN `ai-specs.toml` has `[recipes.tdd-flow.config] test_command = './tests/run.sh'` and no `[project].test_command`
- WHEN `ai-specs sync` runs
- THEN stdout MUST contain the line `  ✓ migrated [recipes.tdd-flow.config].test_command to [project].test_command`
- AND `[project].test_command` MUST equal `./tests/run.sh`
- AND `[recipes.tdd-flow.config]` MUST no longer appear

#### Scenario: conflicting value refused

- GIVEN `[project].test_command = "make test"` and `[recipes.tdd-flow.config].test_command = './tests/run.sh'`
- WHEN `ai-specs sync` runs
- THEN the exit code MUST be 1
- AND stderr MUST contain the `ERROR: cannot migrate [recipes.tdd-flow.config].test_command: [project].test_command already set to a different value` line
- AND `ai-specs.toml` MUST be byte-identical to its state before the run
