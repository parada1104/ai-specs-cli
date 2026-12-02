## MODIFIED Requirements

### Requirement: direnv allow on project root

After scaffolding harness env and the root direnv entry file, interactive flows SHOULD run
`direnv allow <project_root>`. If `direnv` is missing, the flow SHALL soft-fail
with install guidance only (`brew install direnv`, then `direnv allow`, printed
to stderr); it does not offer to install `direnv` and does not run an installer.
Failures MUST NOT abort recipe configuration.

#### Scenario: Allow succeeds

- **GIVEN** `direnv` is on PATH
- **AND** the root direnv entry file was ensured
- **WHEN** the env offer path finishes
- **THEN** the system MUST invoke `direnv allow` on the project root

#### Scenario: Soft-fail without direnv

- **GIVEN** `direnv` is not on PATH
- **WHEN** the env offer path finishes
- **THEN** configuration MUST still complete
- **AND** the user MUST see non-fatal guidance to install/allow direnv
- **AND** no install MUST be offered or attempted
