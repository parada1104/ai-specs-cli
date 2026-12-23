## ADDED Requirements

### Requirement: Agents get the endpoint key by default

`auth_env` names the variable that holds the endpoint API key and SHALL default to
`METAMCP_ENDPOINT_KEY`, also when an existing manifest omits it or leaves it empty.
The entry rendered for every agent MUST reference that variable in `x-api-key`.

When the variable has no value in the process environment, `ai-specs.env` or the
credentials store, `ai-specs sync` MUST copy the gateway's `ai-specs-endpoint` key
into `ai-specs.env`, keep every other line of that file, and print only the variable
and the path. Sync MUST NOT create a key: without one it warns, says how to set the
variable, and continues. `ai-specs doctor` MUST warn while the variable has no value.
The key MUST NOT appear in output, the manifest or a generated agent config.

#### Scenario: Default values

- **GIVEN** a project where `ai-specs recipe add mcp-gateway` ran with no answers
- **WHEN** `ai-specs gateway up --yes` runs
- **THEN** the endpoint accepts the key in `ai-specs.env` under `METAMCP_ENDPOINT_KEY`
- **AND** every agent entry references that variable

#### Scenario: Project added to a running gateway

- **GIVEN** a gateway another project already set up, and a project without the key
- **WHEN** `ai-specs sync` runs
- **THEN** the project's `ai-specs.env` gains the key and the lines it had are unchanged

#### Scenario: Gateway without the key

- **GIVEN** a gateway with no `ai-specs-endpoint` key and a variable without a value
- **WHEN** `ai-specs sync` runs
- **THEN** exit 0, no key is created, and a warning names the variable and `ai-specs credentials set`
