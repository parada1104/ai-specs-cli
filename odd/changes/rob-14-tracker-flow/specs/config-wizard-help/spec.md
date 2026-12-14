## MODIFIED Requirements

### Requirement: Curated how-to-get help for known MCP env vars

The harness env scaffold SHALL maintain a curated help map for known MCP env var names. When prompting or generating `ai-specs.env.example`, known vars SHALL include how-to-get guidance (with a URL when applicable). Unknown vars SHALL keep the existing purpose string (`required by <mcp> (<recipe>)`).

#### Scenario: Trello env vars include help links in ai-specs.env.example
- **GIVEN** an enabled `tracker-flow` recipe with `provider = "trello"`
- **WHEN** `ai-specs.env.example` is generated
- **THEN** the `TRELLO_API_KEY` and `TRELLO_TOKEN` lines SHALL include help text
  referencing https://trello.com/power-ups/admin

### Requirement: Catalog config fields expose help_text for the wizard

Catalog recipes that declare ConfigFields SHALL include `help_text` describing
what the field means and, where useful, where to obtain the value (with a link).
The config wizard SHALL display `help_text` before prompting (existing behavior).

#### Scenario: board_id and integration_branch have help_text
- **GIVEN** the catalog recipes `tracker-flow` and `worktree-flow`
- **WHEN** their `recipe.toml` config tables are read
- **THEN** `board_id` and `integration_branch` SHALL each have non-empty `help_text`
