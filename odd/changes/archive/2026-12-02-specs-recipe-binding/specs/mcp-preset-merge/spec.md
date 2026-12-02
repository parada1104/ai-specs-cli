# Delta for mcp-preset-merge

## MODIFIED Requirements

### Requirement: Recipe MCP presets merge shallowly with manifest precedence
The system SHALL merge recipe MCP presets using shallow merge where the project manifest always prevails over recipe defaults. Two enabled recipes cannot provide the same MCP preset ID: a duplicate `mcp.id` fails earlier with `recipe conflict` (see `recipe-conflict-resolution`), so the merge only ever sees one recipe per preset ID.

#### Scenario: Project has existing MCP config
- **WHEN** a recipe provides an MCP preset with the same ID as one already configured in the project's `ai-specs.toml`
- **THEN** the project manifest keys are preserved
- **AND** recipe keys not present in the manifest are added
- **AND** a warning is emitted for every conflicting key

#### Scenario: Project has no existing MCP config
- **WHEN** a recipe provides an MCP preset with an ID not present in the project's `ai-specs.toml`
- **THEN** the entire MCP preset from the recipe is created in the merged configuration
