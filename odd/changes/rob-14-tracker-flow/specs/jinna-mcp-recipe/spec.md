## ADDED Requirements

### Requirement: tracker-flow provider jinna uses this MCP

`tracker-flow` with `provider = "jinna"` ships no MCP preset of its own. The `jinna` MCP server
that this recipe provisions is its transport (S4: "`jinna-tracker` (`#30`) queda cubierto bajo
este mismo contrato."; no `jinna-tracker` recipe id exists). This recipe stays a standalone MCP
recipe, enabled separately: it declares no `tracker` capability, is not renamed or rewritten by
the `tracker-flow` migration, and its requirements above are unchanged.

#### Scenario: Jinna tracker project keeps the standalone recipe
- **GIVEN** `tracker-flow` with `provider = "jinna"` and `jinna-mcp-recipe` enabled
- **WHEN** `ai-specs sync` runs
- **THEN** `ai-specs.toml` MUST still declare `[recipes.jinna-mcp-recipe]` and no `[recipes.tracker-flow]` rename of it
- **AND** `tracker-flow` MUST contribute no `trello` or `linear` server

Pinned: `TestJinnaStandaloneRemainsMCPOnly`, `TestJinnaStandaloneDoesNotDeclareTrackerCapability`
(`internal/blackbox/capability_baseline_test.go`), `TestMigrateTrackerRecipeNeverMigratesJinnaMCPRecipe`
(`internal/config/migrate_tracker_test.go`) and `TestTrackerFlowCatalogPresetsPerProvider`
(`internal/schema/tracker_flow_catalog_test.go`).
