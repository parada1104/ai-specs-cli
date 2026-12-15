## ADDED Requirements

### Requirement: recipe add walks provider recipes as a tree

On a terminal, after `Configure now?` is accepted, `ai-specs recipe add <id>` SHALL walk a recipe
that has branch keys as a tree (S1: "Flujo en árbol: add recipe -> elegir provider -> preguntar si
desea instalar la CLI del provider (ej. gh) -> si el provider tiene MCP, consultar/configurar ->
configurar envs necesarias."). The branch keys are derived from the recipe itself (S2: "Interfaces
de recipes actualizadas para soportar este flujo de forma uniforme."): every config key named by a
`[[deps.cli]].when_config`, a `[[provides.mcp]].when_config` or a field's `required_when`
(`schema.Recipe.BranchKeys`). A recipe without branch keys keeps its previous flow.

#### Scenario: Provider first, then its CLI, its fields, its MCP and its env
- **GIVEN** a recipe whose `provider` selects CLI deps, required fields and MCP presets
- **WHEN** `recipe add <id>` runs on a terminal and the user picks a provider
- **THEN** the provider SHALL be asked before any other field
- **AND** the CLI dep gate SHALL run over the answered provider only (offering `Install <binary> now?` for a missing one)
- **AND** only the fields that apply to that provider SHALL be asked (a field whose `required_when` names another provider is skipped)
- **AND** when an active MCP preset declares env vars, `Configure the <id> MCP now?` SHALL be asked and a yes SHALL open the env offer scoped to the recipe
- **AND** an active MCP preset without env vars SHALL be reported as `  ✓ MCP <id> needs no environment variables; the next sync renders it`

#### Scenario: Declined CLI gate stops the tree
- **WHEN** the CLI dep gate is declined
- **THEN** stderr SHALL be `Skipped <id> (missing CLI deps)` and no answer SHALL be written to the manifest
- **AND** no MCP question or env offer SHALL follow

#### Scenario: Declined MCP keeps the answered fields
- **WHEN** `Configure the <id> MCP now?` is declined
- **THEN** the answered fields SHALL stay written, the env offer SHALL NOT run, and stdout SHALL print `You can configure the MCP environment later with: ai-specs configure-recipes`

#### Scenario: Non-interactive add is unchanged
- **WHEN** `recipe add <id>` runs off a terminal (CI)
- **THEN** it SHALL prompt nothing and print the same `Next steps:` block as before (S4: "No romper ejecución no-interactiva / flags explícitos en CI.")

Pinned: `TestRecipeAddTree*` (`internal/cli/recipe_tree_test.go`), `TestBranchKeys*` and
`TestFieldAppliesForFollowsTheAnsweredBranch` (`internal/schema/branch_keys_test.go`),
`TestRecipeAddTTYVcsFlow*` (`internal/blackbox/recipe_add_tty_test.go`).
