# recipe-cli Specification

## Purpose

Definir los comandos CLI `ai-specs recipe list` y `ai-specs recipe add <id>` para descubrir e instalar recipes del catálogo del CLI en proyectos consumidores.

## Requirements

### Requirement: Comando recipe list
The system SHALL provide `ai-specs recipe list [path]` that scans the CLI recipe catalog, loads each `recipe.toml`, reads the installation state from the local manifest, and prints one line per recipe.

#### Scenario: Lista con recipes disponibles e instaladas
- **WHEN** the catalog contains public recipes and the manifest declares one of them with `enabled = true`
- **THEN** `recipe list` SHALL print one line per recipe in the form `[<status>]  <id>  <version>  <name>` (status padded to 12 characters, id to 24, version to 8)
- **AND** `<status>` SHALL be `installed`, `available`, or `disabled`, and MUST NOT be `outdated`
- **AND** the version is the catalog version and is informational
- **AND** each recipe of the public catalog SHALL appear exactly once
- **AND** internal `test-*` ids and hidden directories MUST NOT appear (fixtures are not shipped in the catalog)

#### Scenario: Catálogo vacío
- **WHEN** the CLI catalog contains no listable recipe directory
- **THEN** `recipe list` SHALL print `No recipes available.` on stdout
- **AND** exit code SHALL be 0

#### Scenario: Proyecto no inicializado
- **WHEN** `recipe list` runs in a directory without `ai-specs/ai-specs.toml`
- **THEN** it SHALL print `Project not initialized. Run: ai-specs init` on stderr
- **AND** exit code SHALL be 1

### Requirement: Comando recipe add
The system SHALL provide `ai-specs recipe add <id> [path]` that validates the recipe in the catalog, adds it to the local manifest, and prints a preview of its primitives.

#### Scenario: Agregar recipe disponible
- **WHEN** `recipe add <public-id>` runs and the recipe exists in the catalog
- **THEN** it SHALL add `[recipes.<public-id>]` with `enabled = true` and WITHOUT `version`
- **AND** it SHALL print `Recipe '<public-id>' added to the manifest.` followed by `The next sync will materialize:` and the declared skills, commands, mcp, templates and docs
- **AND** exit code SHALL be 0
- **AND** no materialize/sync is triggered

#### Scenario: Reject internal test recipe id
- **WHEN** `recipe add test-fixture` (or any id starting with `test-`) runs
- **THEN** it SHALL fail on stderr with `Recipe 'test-fixture' is an internal test fixture and is not part of the public catalog.`
- **AND** it SHALL NOT mutate the manifest
- **AND** exit code SHALL be 1

#### Scenario: Recipe ya instalada
- **WHEN** a `[recipes.<public-id>]` table already exists in the manifest
- **THEN** it SHALL abort on stderr with `Recipe '<public-id>' is already in the manifest. Use ai-specs sync to materialize it.`
- **AND** it SHALL NOT mutate the manifest
- **AND** exit code SHALL be 1

#### Scenario: Recipe ID inexistente
- **WHEN** `recipe add nonexistent` runs and the catalog has no `nonexistent` directory
- **THEN** it SHALL fail on stderr with `Recipe 'nonexistent' not found in catalog/recipes/: recipe directory not found: <path>`, where `<path>` is `<catalog>/nonexistent`
- **AND** exit code SHALL be 1

### Requirement: Catálogo resuelto desde el CLI
The commands `recipe list`, `recipe add`, and `recipe init` SHALL resolve recipes from the catalog distributed by the CLI. A consumer project SHALL NOT need or own `catalog/recipes/` to use those commands.

#### Scenario: Proyecto consumidor sin catálogo local
- **GIVEN** an initialized project without `catalog/recipes/`
- **AND** the CLI catalog contains the recipe `tracker`
- **WHEN** `ai-specs recipe list`, `ai-specs recipe add tracker`, or `ai-specs recipe init tracker` runs
- **THEN** the command SHALL resolve `tracker` from the CLI catalog
- **AND** it SHALL NOT require a `catalog/recipes/` inside the consumer project

#### Scenario: Catálogo local del proyecto no define el contrato
- **GIVEN** an initialized project that contains a `catalog/recipes/` directory for development or dogfooding
- **AND** the CLI catalog contains the recipe `tracker`
- **WHEN** `ai-specs recipe list`, `ai-specs recipe add tracker`, or `ai-specs recipe init tracker` runs
- **THEN** the contract SHALL keep resolving recipes from the CLI catalog
- **AND** the presence of `project_root/catalog/recipes/` SHALL NOT become a requirement for ordinary consumer projects

#### Scenario: Proyecto no inicializado
- **WHEN** `recipe add` runs in a directory without `ai-specs.toml`
- **THEN** it SHALL fail on stderr with `Project not initialized. Run: ai-specs init`
- **AND** exit code SHALL be 1

### Requirement: Integración con recipe-read.py
`recipe list`, `recipe add`, and `recipe init` SHALL parse `recipe.toml` through `schema.LoadRecipeToml` in `internal/schema/recipe.go`, the single recipe parser and validator. They SHALL NOT duplicate parsing or validation logic. (The heading keeps its historical name; the legacy `lib/_internal/recipe-read.py` and `recipe_schema.py` no longer exist.)

#### Scenario: Recipe.toml inválido en catálogo
- **WHEN** a directory in the catalog contains an invalid `recipe.toml`
- **THEN** `recipe list` SHALL show the recipe with its id and status `error (<detail>)`
- **AND** `recipe add` of that id SHALL fail with `Recipe '<id>' not found in catalog/recipes/: <validation error>`
- **AND** `recipe init` of that id SHALL fail with the validation error

### Requirement: No materialización
`recipe add` SHALL NOT ejecutar sync, copiar archivos, ni materializar primitives. Su única responsabilidad es declarar la recipe en el manifest.

#### Scenario: Add sin sync
- **WHEN** `recipe add <public-id>` completa exitosamente
- **THEN** los archivos de la recipe NO SHALL existir en `ai-specs/` ni en el proyecto root
- **AND** solo SHALL mutarse `ai-specs.toml`

### Requirement: Idempotencia declarativa
Running `recipe add` twice for the same id SHALL produce the same manifest (no duplicates) or fail cleanly.

#### Scenario: Doble add
- **WHEN** `recipe add <public-id>` runs twice
- **THEN** the second run SHALL fail with `Recipe '<public-id>' is already in the manifest. Use ai-specs sync to materialize it.`
- **AND** the manifest SHALL have exactly one `[recipes.<public-id>]` entry

### Requirement: Command recipe init

The system SHALL provide `ai-specs recipe init <id> [path]` to produce an agent-readable initialization brief for a recipe from the CLI catalog. The optional `path` argument SHALL select the project root using the same path semantics as existing recipe commands.

#### Scenario: Init command for installed recipe with init workflow

- **GIVEN** an initialized project containing `ai-specs/ai-specs.toml`
- **AND** the catalog contains recipe `tracker`
- **AND** the recipe declares a valid `[init]` workflow
- **AND** the manifest declares `[recipes.tracker]`
- **WHEN** `ai-specs recipe init tracker` runs
- **THEN** the command SHALL exit 0
- **AND** it SHALL print an agent-readable initialization brief
- **AND** the brief SHALL include recipe identity, install state, existing recipe config state, init prompt content or path, relevant manifest context, and reviewable next actions

#### Scenario: Init command can inspect available recipe before add

- **GIVEN** an initialized project containing `ai-specs/ai-specs.toml`
- **AND** the catalog contains recipe `tracker`
- **AND** the recipe declares a valid `[init]` workflow
- **AND** the manifest does not declare `[recipes.tracker]`
- **WHEN** `ai-specs recipe init tracker` runs
- **THEN** the command SHALL exit 0
- **AND** the initialization brief SHALL state that the recipe is not installed
- **AND** the brief MAY propose adding `[recipes.tracker]` as a reviewable manifest change

#### Scenario: Init command on uninitialized project

- **GIVEN** a directory without `ai-specs/ai-specs.toml`
- **WHEN** `ai-specs recipe init tracker` runs
- **THEN** the command SHALL fail with `Project not initialized. Run: ai-specs init`
- **AND** exit code SHALL be 1
- **AND** no files SHALL be mutated

#### Scenario: Init command for missing recipe

- **GIVEN** an initialized project containing `ai-specs/ai-specs.toml`
- **AND** `catalog/recipes/missing/` does not exist
- **WHEN** `ai-specs recipe init missing` runs
- **THEN** the command SHALL fail with `Recipe 'missing' not found in catalog/recipes/`
- **AND** exit code SHALL be 1
- **AND** no files SHALL be mutated

#### Scenario: Init command for recipe without init workflow

- **GIVEN** an initialized project containing `ai-specs/ai-specs.toml`
- **AND** the catalog contains recipe `basic`
- **AND** the recipe has no `[init]` declaration
- **WHEN** `ai-specs recipe init basic` runs
- **THEN** the command SHALL fail with `Recipe 'basic' has no init workflow`
- **AND** exit code SHALL be 1
- **AND** no files SHALL be mutated

### Requirement: Init brief is reviewable and idempotent

`ai-specs recipe init` SHALL NOT silently apply behavioral changes. Any manifest edits, config updates, template overrides, or generated files proposed by init SHALL be shown as reviewable actions or patches before mutation. Re-running init SHALL detect existing recipe declarations, existing `[recipes.<id>.config]` keys, and existing target files so it can propose updates instead of duplicates.

#### Scenario: Existing recipe config detected

- **GIVEN** an initialized project whose manifest contains `[recipes.tracker.config]`
- **AND** the table already declares `board_id = "abc123"`
- **WHEN** `ai-specs recipe init tracker` runs
- **THEN** the initialization brief SHALL report the existing `board_id` config key
- **AND** the brief SHALL NOT propose appending a duplicate `board_id` key
- **AND** any replacement SHALL be presented as an update to the existing key

#### Scenario: Existing recipe declaration detected

- **GIVEN** an initialized project whose manifest contains `[recipes.tracker]`
- **WHEN** `ai-specs recipe init tracker` runs
- **THEN** the initialization brief SHALL identify the existing recipe declaration
- **AND** the brief SHALL NOT propose appending a second `[recipes.tracker]` table

#### Scenario: Existing template target detected

- **GIVEN** a recipe init workflow that may propose a template override
- **AND** the target file already exists in the project
- **WHEN** `ai-specs recipe init tracker` runs
- **THEN** the initialization brief SHALL identify the existing target
- **AND** the brief SHALL propose reviewable update, skip, or diff guidance instead of silently overwriting the file

### Requirement: #104 documentation

Docs SHALL state that `not_exists` managed templates do not refresh on sync.

#### Scenario: #104 docs

- **WHEN** users read recipe/template docs
- **THEN** non-refresh behavior for `not_exists` templates is documented

### Requirement: No pin-bump UX

The CLI and hub MUST NOT expose pin-bump or outdated-pin workflows.

#### Scenario: No update path

- **WHEN** a user seeks to bump a recipe pin
- **THEN** the supported path is upgrade plus sync, not `recipe update`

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
