# project-doctor Specification

## MODIFIED Requirements

### Requirement: Bundled asset diagnostics

The system MUST validate the CLI-bundled skills and commands expected after sync.
They resolve from the project cache, never from the project surface: a bundled skill
id resolves at `{cache}/.bundled/skills/<id>` and a bundled command at
`{cache}/.bundled/commands/<name>.md`, because sync and `refresh-bundled` flatten
them there. An empty hand-authored `ai-specs/skills/` or `ai-specs/commands/` is
healthy on its own and MUST NOT be checked here.

#### Scenario: Bundled skill present

- **GIVEN** a CLI-bundled skill id (e.g. `skill-creator`) resolves at
  `{cache}/.bundled/skills/skill-creator`
- **WHEN** `ai-specs doctor` runs
- **THEN** the report MUST include an `OK` check naming that bundled skill

#### Scenario: Bundled skill missing

- **GIVEN** a CLI-bundled skill id does not resolve at `{cache}/.bundled/skills/<id>`
- **WHEN** `ai-specs doctor` runs
- **THEN** the report MUST include an `ERROR` check naming the missing bundled skill
- **AND** the report MUST recommend running `ai-specs sync`

#### Scenario: Bundled command present

- **GIVEN** a CLI-bundled command id (e.g. `rules-audit`) resolves at
  `{cache}/.bundled/commands/rules-audit.md`
- **WHEN** `ai-specs doctor` runs
- **THEN** the report MUST include an `OK` check naming that bundled command

#### Scenario: Bundled command missing

- **GIVEN** a CLI-bundled command id does not resolve at
  `{cache}/.bundled/commands/{name}.md`
- **WHEN** `ai-specs doctor` runs
- **THEN** the report MUST include an `ERROR` check naming the missing bundled
  command
- **AND** the report MUST recommend running `ai-specs sync`

### Requirement: Doctor report and exit code
The system MUST produce a clear report with deterministic severities and an exit code suitable for automation. The severity vocabulary is `OK`, `INFO`, `WARN` and `ERROR`.

#### Scenario: Healthy project exits zero
- **GIVEN** all required doctor checks pass and only `OK`, `INFO` or `WARN` checks are present
- **WHEN** `ai-specs doctor` runs
- **THEN** the command MUST print a summary of check counts, one count per severity
- **AND** the command MUST exit `0`

#### Scenario: Project with errors exits non-zero
- **GIVEN** one or more doctor checks produce `ERROR`
- **WHEN** `ai-specs doctor` runs
- **THEN** the command MUST print a summary of check counts
- **AND** the command MUST exit non-zero

#### Scenario: Informational checks never change the exit code
- **GIVEN** the report contains `INFO` checks and no `ERROR` check
- **WHEN** `ai-specs doctor` runs
- **THEN** the command MUST exit `0`

#### Scenario: Clear severity labels
- **GIVEN** `ai-specs doctor` reports checks
- **WHEN** output is printed
- **THEN** each check line MUST include exactly one of `OK`, `INFO`, `WARN`, or `ERROR`
- **AND** each `WARN` or `ERROR` check MUST include actionable guidance or identify the missing/invalid artifact

### Requirement: Pi agent diagnostics

The system MUST validate Pi-specific outputs when `pi` is enabled.

#### Scenario: Pi recognized as valid

- GIVEN `[agents].enabled` contains `pi`
- WHEN `ai-specs doctor` runs
- THEN `pi` MUST NOT be flagged as an unknown agent

#### Scenario: Pi skills symlink valid

- GIVEN `pi` is enabled
- AND `.pi/skills/` is a valid symlink
- WHEN `ai-specs doctor` runs
- THEN the report MUST include `OK` for Pi skills

#### Scenario: Pi skills symlink invalid

- GIVEN `pi` is enabled
- AND `.pi/skills/` is missing or broken
- WHEN `ai-specs doctor` runs
- THEN the report MUST include `ERROR` for Pi skills

#### Scenario: Pi MCP config present

- GIVEN `pi` is enabled
- AND `[mcp.*]` entries exist
- AND `.pi/mcp.json` exists
- WHEN `ai-specs doctor` runs
- THEN the report MUST include `OK` for Pi MCP

#### Scenario: Pi MCP config missing

- GIVEN `pi` is enabled
- AND `[mcp.*]` entries exist
- AND `.pi/mcp.json` is missing
- WHEN `ai-specs doctor` runs
- THEN the report MUST include `ERROR` for Pi MCP

#### Scenario: Pi instruction not expected

- GIVEN `pi` is enabled
- WHEN `ai-specs doctor` runs
- THEN the report MUST NOT flag a missing Pi instruction symlink

## REMOVED Requirements

### Requirement: Active-change missing Tracker link section WARN

Removed: the `openspec/changes/<slug>/` `## Tracker` link scan no longer exists in `doctor`; the `tracker-ledger` check supersedes it.
