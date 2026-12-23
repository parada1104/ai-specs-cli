## MODIFIED Requirements

### Requirement: Docs describe iCloud / spaced path setup

Recipe README and catalog docs SHALL state that `CANONICAL_VAULT_PATH` is set in
`ai-specs.env` or `ai-specs credentials` as an absolute path with no `$VAR` in it (spaces are fine), and that the recipe declares the MCP
preset (correcting any stale “recipe does not declare MCP” wording).

#### Scenario: README matches shipped MCP

- **GIVEN** a reader opens the vault-canonical-store README
- **WHEN** they look for MCP setup
- **THEN** they learn the recipe provides `vault-canonical` via env-backed path
- **AND** they see an example value that survives spaces in Obsidian/iCloud paths
