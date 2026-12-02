# Delta for vault-canonical-store

## MODIFIED Requirements

### Requirement: MCP preset stays env-scoped and version-pinned

The recipe SHALL continue to provide MCP id `vault-canonical`, declared as
`command = "ai-specs"`, `args = ["mcp", "vault-fs"]`, with `CANONICAL_VAULT_PATH` in
its `env`. The `ai-specs mcp vault-fs` verb SHALL read `CANONICAL_VAULT_PATH` from the
environment at exec time, expand a leading `~`, refuse (exit `1`) a value that is
empty, still contains `$`, or is not an existing directory, and run the pinned
`@modelcontextprotocol/server-filesystem@2025.7.1` (with `zod@3`) on that single
directory. The recipe SHALL NOT embed machine-specific absolute paths in
`recipe.toml`, and sync SHALL NOT materialize a launcher script into the project.

#### Scenario: Preset uses the CLI verb and the env var

- **GIVEN** the catalog `vault-canonical-store` recipe.toml
- **WHEN** the MCP preset is inspected
- **THEN** `command` is `ai-specs` and `args` are `["mcp", "vault-fs"]`
- **AND** `env` carries `CANONICAL_VAULT_PATH`
- **AND** no argument is a literal machine-specific path

#### Scenario: Verb pins the filesystem package

- **GIVEN** `CANONICAL_VAULT_PATH` names an existing absolute directory
- **WHEN** `ai-specs mcp vault-fs` starts the server
- **THEN** it runs `@modelcontextprotocol/server-filesystem@2025.7.1` with `zod@3` on that directory

#### Scenario: Verb refuses an unusable scope

- **GIVEN** `CANONICAL_VAULT_PATH` is unset or empty
- **WHEN** `ai-specs mcp vault-fs` runs
- **THEN** it exits `1` and names `CANONICAL_VAULT_PATH` on stderr
