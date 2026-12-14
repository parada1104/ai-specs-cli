# Delta for runtime-brief-rendering

ROB-11: the manifest `[brief]` table becomes a closed, typed key contract, and keys outside it
are reported instead of ignored in silence.

## ADDED Requirements

### Requirement: Typed [brief] key contract
The system SHALL define the manifest `[brief]` table as a closed contract of typed keys:
`intro` (string), `purpose` (string), `render` (boolean), the list sections `runtime_flow`,
`context_sources`, `conflict_policy`, `workflow_rules` and `useful_commands`, a
`<section>_mode` key for each of those five list sections, and `mcp_descriptions` (table).
The manifest MUST NOT support custom brief sections.

#### Scenario: Every contract key is accepted silently
- **GIVEN** a `[brief]` that uses only contract keys with their declared types
- **WHEN** a user runs `ai-specs sync`
- **THEN** the brief step MUST print no `[brief]` key warning

#### Scenario: The contract sections match the recipe-contributable sections
- **GIVEN** the `[brief]` contract
- **WHEN** its list and table sections are listed in order
- **THEN** they MUST be `runtime_flow, context_sources, conflict_policy, workflow_rules, useful_commands, mcp_descriptions`

### Requirement: Unknown [brief] keys warn instead of being ignored in silence
The system SHALL report every `[brief]` key outside the contract, and every list or table
section declared with the wrong type, as one warning per key in document order. The warning
MUST name the key and the valid keys or sections. The renderer MUST still ignore such keys and
the warning MUST NOT change the exit code. A non-boolean `render` and an invalid `_mode` value
keep their existing diagnostics and MUST NOT be repeated.

#### Scenario: Unknown scalar key
- **GIVEN** `[brief]` contains `language = "es"`
- **WHEN** a user runs `ai-specs sync`
- **THEN** stderr MUST contain `  ! <manifest>: [brief].language: unknown key (ignored); valid keys: intro, purpose, render, runtime_flow, context_sources, conflict_policy, workflow_rules, useful_commands, mcp_descriptions, <section>_mode`
- **AND** the sync step MUST exit 0

#### Scenario: Would-be custom section
- **GIVEN** `[brief]` contains `workflow_rule = ["typo"]` or a `[brief.glossary]` sub-table
- **WHEN** a user runs `ai-specs sync`
- **THEN** stderr MUST contain `[brief].<key>: custom brief sections are not supported (ignored); valid sections: runtime_flow, context_sources, conflict_policy, workflow_rules, useful_commands, mcp_descriptions`
- **AND** `AGENTS.md` MUST render the contract sections and omit the ignored key's lines

#### Scenario: Mode for an unknown section
- **GIVEN** `[brief]` contains `glossary_mode = "append"`
- **WHEN** the brief keys are validated
- **THEN** the diagnostic MUST be `[brief].glossary_mode: unknown key (ignored); valid keys: …`

#### Scenario: Section declared with the wrong type
- **GIVEN** `[brief]` contains `runtime_flow = "one line"`
- **WHEN** the brief keys are validated
- **THEN** the diagnostic MUST be `[brief].runtime_flow must be a list; got str (ignored)`
- **AND** `mcp_descriptions = ["x"]` MUST yield `[brief].mcp_descriptions must be a table; got list (ignored)`
- **AND** `intro = ["a"]` MUST yield `[brief].intro must be a string; got list`
