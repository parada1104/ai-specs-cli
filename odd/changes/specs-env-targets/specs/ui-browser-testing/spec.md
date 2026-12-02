## MODIFIED Requirements

### Requirement: Recipe packaging completeness

Whatever topology design locks (1 configurable recipe, 2 siblings, or 3), each shipped recipe MUST include:

- Valid `recipe.toml` (schema-valid, with capability declaration as required)
- README declared via `[[provides.docs]]` (target `ai-specs/recipes/{id}/README.md`); the CLI serves it from the catalog and sync does not write it into the project
- Init contract when project-specific values are required (`init.md` + `[init]`)
- Declared CLI deps and/or MCP presets appropriate to the surfaces it enables
- Brief fragments that state the hybrid precedence (or the single-surface subset)

#### Scenario: Schema validation passes

- GIVEN each new Playwright-family recipe in the catalog
- WHEN recipe schema validation runs
- THEN validation MUST succeed

#### Scenario: Sync materializes assets

- GIVEN a temp project enables a Playwright-family recipe with required config
- WHEN `ai-specs sync` runs
- THEN declared skills MUST be staged in the cache under `{cache}/.recipe/{id}/skills/{skill}/`
- AND declared commands (if any) MUST land in the cache commands dir, `{cache}/commands/{command}.md`
- AND MCP presets (if any) MUST render into the agent MCP config
- AND the recipe README MUST NOT be written to `ai-specs/recipes/{id}/README.md`
