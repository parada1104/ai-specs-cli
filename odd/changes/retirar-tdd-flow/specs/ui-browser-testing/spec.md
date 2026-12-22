# Delta: ui-browser-testing

## MODIFIED Requirements

### Requirement: Configurability for project commands

Projects MUST be able to configure how UI suites/smokes are invoked (a string
command, as `[project].test_command` is for the other tests), rather than
hardcoding a single npm script name in skill text.

Exact key names are design-owned; the skill MUST read them from
`[recipes.<id>.config]`.

#### Scenario: Configured smoke command is used

- GIVEN recipe config defines a UI test/smoke command
- WHEN the discipline skill says to run UI verification
- THEN the agent MUST run that configured command (not an invented default that
  ignores config)

#### Scenario: Missing command prompts discovery

- GIVEN the UI test/smoke command is unset
- WHEN an agent needs to run UI verification
- THEN the skill MUST instruct asking the user or discovering the project’s
  Playwright script and proposing a config value
- AND MUST NOT silently invent a permanent default without recording it

### Requirement: Relationship to test-runner

`ui-browser-testing` MUST complement the project's non-UI tests, declared in
`[project].test_command` and `[project.test_commands]`. Enabling UI recipes
MUST NOT change those commands or what `ai-specs verify` runs. The skill MUST
send unit / integration tests to the project test command and browser UI
checks to `ui-browser-testing`, and MUST NOT name the retired `tdd-flow`
recipe.

#### Scenario: Both kinds of tests coexist

- GIVEN a project declares `[project].test_command` and enables `playwright-ui-flow`
- WHEN sync runs
- THEN the recipe MUST materialize and `[project].test_command` MUST be unchanged

### Requirement: Evidence policy for UI verification

UI suite/smoke runs that gate merge readiness MUST leave evidence (command +
pass/fail observation) in the change’s verify/apply artifacts, PR body, or
tracker update.

#### Scenario: Smoke evidence recorded

- GIVEN an agent runs the configured UI smoke/suite before claiming UI readiness
- WHEN the run completes
- THEN the agent MUST record the command used and the observed result before
  treating the UI check as done
