## MODIFIED Requirements

### Requirement: Harness env key diagnostics

Doctor SHALL WARN for each variable required by an enabled recipe or referenced by an
`[mcp.*]` entry that has no value in the process environment, `ai-specs.env` or
`ai-specs credentials`, and name both ways to set it.
Doctor MUST NOT print secret values.

#### Scenario: Empty harness key

- **GIVEN** enabled recipes require `TRELLO_TOKEN`
- **AND** `TRELLO_TOKEN` is missing or empty in every source
- **WHEN** `ai-specs doctor` runs
- **THEN** the report MUST include a WARN naming `TRELLO_TOKEN`
- **AND** the message MUST NOT include any secret value

#### Scenario: Present harness key is OK

- **GIVEN** enabled recipes require `TRELLO_TOKEN`
- **AND** `ai-specs.env` or `ai-specs credentials` holds a non-empty `TRELLO_TOKEN`
- **WHEN** `ai-specs doctor` runs
- **THEN** the report MUST NOT WARN for that key as missing

## ADDED Requirements

### Requirement: Leftover .envrc block is informational

When the project's `.envrc` has the ai-specs block, doctor SHALL add one INFO that
says ai-specs no longer needs it and that it also loads the application's `.env`,
so the user decides. Doctor MUST NOT ask for direnv.

#### Scenario: Project from an older version

- **GIVEN** `.envrc` with the ai-specs block and direnv not installed
- **WHEN** `ai-specs doctor` runs
- **THEN** it reports one INFO about the block and no WARN about direnv

### Requirement: Doctor reports the login of OAuth MCP servers

For each HTTP server with an OAuth client, doctor SHALL say whether a login is
stored, without using the network, and the WARN MUST name `ai-specs mcp login <name>`.

#### Scenario: Jinna without a login

- **GIVEN** `tracker-flow` with `provider = "jinna"` and no stored login
- **WHEN** `ai-specs doctor` runs
- **THEN** it WARNs and names `ai-specs mcp login jinna`

## REMOVED Requirements

### Requirement: direnv substrate diagnostics

### Requirement: Managed root .envrc diagnostics
