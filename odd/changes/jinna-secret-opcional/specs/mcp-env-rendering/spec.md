# Delta for mcp-env-rendering

## ADDED Requirements

### Requirement: Optional variables do not stop a server

`ai-specs mcp run` and `ai-specs mcp login` SHALL decide which variables are required with the same rule as `ai-specs sync` and `ai-specs doctor`: a variable the preset lists in `env_optional` is used when it has a value and MUST NOT be reported as missing when it has none.

#### Scenario: Optional variable without a value

- **GIVEN** a preset with `env_optional = ["DEMO_REGION"]` and no value for `DEMO_REGION` or for `DEMO_TOKEN`, which is not listed
- **WHEN** the server starts
- **THEN** only `DEMO_TOKEN` is reported as missing

### Requirement: A rejected OAuth client says what to check

When the authorization server answers `invalid_client` to a login that uses the client configured in the entry, the error SHALL name the client ID and the variable of the client secret, and say whether a secret was sent: without one, that a confidential application needs it; with one, that an application that is not confidential needs none. It MUST NOT print a value.

#### Scenario: Confidential application without its secret

- **GIVEN** a confidential OAuth application and no value for its client secret
- **WHEN** the user runs `ai-specs mcp login <name>` and grants access
- **THEN** it exits non-zero and the error names the variable to set
