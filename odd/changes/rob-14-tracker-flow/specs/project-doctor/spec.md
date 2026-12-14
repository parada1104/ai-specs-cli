## MODIFIED Requirements

### Requirement: Doctor counts MCP servers contributed by recipes

The MCP readiness check SHALL count the servers an enabled recipe contributes (only the `[[provides.mcp]]` presets in force for its effective config, see recipe-schema),
not only the project manifest's `[mcp.*]` entries. A project whose only MCP
servers come from recipes SHALL NOT report `no [mcp.*] entries declared`, and
the per-agent MCP configuration check SHALL run in that case.

#### Scenario: Presets not in force are not counted

- **GIVEN** `tracker-flow` is enabled with `provider = "jinna"` and the manifest declares no `[mcp.*]` table
- **WHEN** `doctor` runs
- **THEN** no MCP server contributed by a `tracker-flow` preset is counted
- **AND** the `no [mcp.*] entries declared` warning still appears

#### Scenario: A recipe-only project is not reported as having no MCP

- **GIVEN** a project whose `ai-specs.toml` declares no `[mcp.*]` table
- **AND** one enabled recipe declares an MCP server
- **WHEN** `doctor` runs
- **THEN** no `mcp` warning claims no entries are declared
- **AND** the per-agent MCP configuration check reports its result

#### Scenario: A project with neither manifest nor recipe MCP still warns

- **GIVEN** a project with no `[mcp.*]` table and no recipe MCP
- **WHEN** `doctor` runs
- **THEN** the `no [mcp.*] entries declared` warning still appears
