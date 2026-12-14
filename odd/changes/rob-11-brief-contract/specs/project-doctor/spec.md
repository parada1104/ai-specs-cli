# Delta for project-doctor

ROB-11: doctor reports `[brief]` keys outside the typed brief contract.

## ADDED Requirements

### Requirement: Brief key diagnostics
`ai-specs doctor` SHALL add one `WARN` check named `brief-keys` per diagnostic of the
`[brief]` key contract (defined by runtime-brief-rendering), with the guidance
`rename or remove the key; see the [brief] contract in docs/ai-specs-toml.md`. The checks MUST
NOT change the doctor exit code, and a `[brief]` that satisfies the contract MUST add no check.

#### Scenario: Unknown key and custom section
- **GIVEN** a manifest whose `[brief]` contains `language = "es"` and a `[brief.glossary]` table
- **WHEN** a user runs `ai-specs doctor`
- **THEN** the report MUST contain a `WARN brief-keys` line for `[brief].language: unknown key (ignored); …`
- **AND** a `WARN brief-keys` line for `[brief].glossary: custom brief sections are not supported (ignored); …`
- **AND** the exit code MUST be unaffected by those lines

#### Scenario: Valid brief adds nothing
- **GIVEN** a manifest whose `[brief]` uses only contract keys
- **WHEN** a user runs `ai-specs doctor`
- **THEN** the report MUST contain no `brief-keys` line
