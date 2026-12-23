# recipe-schema Specification

## Purpose

Define the canonical file format and directory layout for a recipe package.
## Requirements
### Requirement: recipe.toml schema
The file `recipe.toml` SHALL contain a `[recipe]` table with fields: `id` (string, required), `name` (string, required), `description` (string, required), `version` (string, required), `author` (string, optional), `license` (string, optional). It SHALL contain a `[provides]` table declaring primitives.

#### Scenario: Valid recipe.toml
- **WHEN** `recipe.toml` contains all required `[recipe]` fields and a valid `[provides]` table
- **THEN** validation SHALL pass

#### Scenario: Missing required field
- **WHEN** `recipe.toml` omits `id`, `name`, `description`, or `version`
- **THEN** validation SHALL fail with an explicit error

### Requirement: Primitive declarations in [provides]
The `[provides]` table SHALL support: `skills` (array of objects with `id` and `source`), `commands` (array of objects with `id` and `path`), `mcp` (array of tables with `id` and MCP fields), `templates` (array of tables with `source`, `target`, `condition`, and optional `update_policy`), `docs` (array of tables with `source` and `target`), and `hooks` (array of tables declaring agent-runtime lifecycle hooks).

Provided primitives are materialized into the project cache (`<cache>` is `$AI_SPECS_HOME/cache/projects/<key>/`, see `project-recipe-cache`): commands into `<cache>/commands/<id>.md`, bundled recipe skills into `<cache>/.recipe/<recipe-id>/skills/<skill-id>/`, and dep skills into `<cache>/.deps/<skill-id>/`.

Template `update_policy` MAY be `auto`, `confirm`, or `never-force`; absent values
default to `auto`, and unknown values SHALL fail validation naming the field.

Each `[[provides.hooks]]` entry SHALL contain `id` (string, required, unique within the recipe), `event` (string, required, one of the known abstract events), and `script` (string, required, a path inside the recipe directory). It MAY contain `matcher` (string), `blocking` (boolean, default `false`), and `description` (string). Runtime hooks are declared ONLY in `recipe.toml`; they are never declared in the project manifest.

#### Scenario: Skills with bundled source
- **WHEN** a skill declares `source = "bundled"`
- **THEN** sync SHALL copy the skill from `catalog/recipes/<id>/skills/<skill-id>/` into `<cache>/.recipe/<recipe-id>/skills/<skill-id>/`

#### Scenario: Skills with dep source
- **WHEN** a skill declares `source = "dep"`, `url` (string, required), and optionally `path` (string)
- **THEN** sync SHALL vendor the skill using the standard `[[deps]]` flow
- **AND** the skill SHALL be installed under `<cache>/.deps/<skill-id>/`

#### Scenario: Commands declaration
- **WHEN** a command is declared with `id` and `path`
- **THEN** sync SHALL copy the file at `path` into `<cache>/commands/<id>.md`
- **AND** `path` SHALL be relative to the recipe directory

#### Scenario: MCP preset declaration
- **WHEN** an MCP preset is declared under `[[provides.mcp]]`
- **THEN** sync SHALL merge it into derived MCP configs

#### Scenario: Template with not_exists condition
- **WHEN** a template declares `condition = "not_exists"`, `source` (relative to recipe directory), and `target` (relative to project root)
- **THEN** sync SHALL copy it only if `target` does not already exist

#### Scenario: Docs declaration
- **WHEN** a doc is declared with `source` (relative to recipe directory) and `target` (relative to project root)
- **THEN** sync SHALL copy `source` to `target`
- **AND** the declaration is accepted but sync SHALL NOT write `target` when it is `ai-specs/recipes/<recipe-id>/README.md` (the README stays catalog documentation, and copies recorded by older syncs are retired)

#### Scenario: Hooks declaration is valid
- **WHEN** `[[provides.hooks]]` contains `id`, a known `event`, and a `script` path inside the recipe directory
- **THEN** validation SHALL pass and the hook SHALL be registered for runtime-hook distribution

#### Scenario: Hook with missing required field
- **GIVEN** a `[[provides.hooks]]` entry that omits `id`, `event`, or `script`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit error naming the missing field

#### Scenario: Hook with unknown event
- **GIVEN** a `[[provides.hooks]]` entry whose `event` is not a known abstract event
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an error listing the known events

#### Scenario: Hook script path escapes the recipe directory
- **GIVEN** a `[[provides.hooks]]` entry whose `script` resolves outside the recipe directory (absolute path or `../` traversal)
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit path-escape error

### Requirement: Optional recipe init declaration

A recipe MAY declare an initialization workflow in `recipe.toml` using a top-level `[init]` table. The `[init]` table SHALL be optional, and recipes without `[init]` SHALL remain valid and SHALL preserve their existing parse, add, and sync behavior.

The `[init]` table SHALL support `prompt` (string, required when `[init]` exists), `description` (string, optional), `needs_manifest` (boolean, optional), and `needs_mcp` (array of strings, optional). Additional init fields SHALL be rejected unless a later spec explicitly defines them.

#### Scenario: Recipe without init declaration

- **GIVEN** a valid recipe `recipe.toml` without `[init]`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass
- **AND** the recipe SHALL be treated as having no init workflow
- **AND** existing recipe add and sync behavior SHALL be unchanged

#### Scenario: Recipe with valid init declaration

- **GIVEN** a valid recipe `recipe.toml` with `[init]`
- **AND** `[init]` declares `prompt = "docs/init.md"`
- **AND** `docs/init.md` exists under the recipe directory
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass
- **AND** the parsed recipe metadata SHALL include the init prompt path and optional init fields

#### Scenario: Init declaration without prompt

- **GIVEN** a valid recipe `recipe.toml` with `[init]`
- **AND** `[init]` does not declare `prompt`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit error naming `[init].prompt`

#### Scenario: Unknown init field

- **GIVEN** a valid recipe `recipe.toml` with `[init]`
- **AND** `[init]` declares an unsupported field
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit error naming the unsupported init field

### Requirement: Init prompt path validation

The init `prompt` value SHALL be a relative path inside the recipe directory. The parser SHALL reject absolute paths, parent-directory traversal, empty paths, directory paths, and paths that do not exist.

#### Scenario: Prompt path inside recipe directory

- **GIVEN** `[init]` declares `prompt = "docs/init.md"`
- **AND** `catalog/recipes/example/docs/init.md` exists as a file
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass

#### Scenario: Absolute prompt path

- **GIVEN** `[init]` declares `prompt = "/tmp/init.md"`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit error that init prompt paths MUST be relative to the recipe directory

#### Scenario: Prompt path escapes recipe directory

- **GIVEN** `[init]` declares `prompt = "../init.md"`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit error that init prompt paths MUST stay inside the recipe directory

#### Scenario: Missing prompt file

- **GIVEN** `[init]` declares `prompt = "docs/missing.md"`
- **AND** the file does not exist under the recipe directory
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit error naming the missing init prompt file

### Requirement: ConfigField supports optional validation attribute
The `ConfigField` struct in `internal/schema/recipe.go` SHALL carry a `Validation` map. When the field declares a `validation` table, the map SHALL contain a `regex` string representing a format constraint. When the field declares no `validation` table, `Validation` SHALL be an empty map (never nil).

#### Scenario: ConfigField parsed with validation
- **GIVEN** a `recipe.toml` with `[config.board_id]` where `required = true`, `type = "string"`, and `validation.regex = "^[0-9a-fA-F]{24}$"`
- **WHEN** `schema.LoadRecipeToml` parses the recipe
- **THEN** the resulting `ConfigField` SHALL have `Validation` set to a map containing `{"regex": "^[0-9a-fA-F]{24}$"}`

#### Scenario: ConfigField parsed without validation
- **GIVEN** a `recipe.toml` with `[config.timeout]` where `required = false`, `type = "integer"`, and no `validation` table
- **WHEN** `schema.LoadRecipeToml` parses the recipe
- **THEN** the resulting `ConfigField` SHALL have `Validation` set to an empty map

#### Scenario: ConfigField rejects malformed validation table
- **GIVEN** a `recipe.toml` with `[config.board_id]` where `validation` is a table but contains an unknown key (e.g., `validation.min = 5`)
- **WHEN** `schema.LoadRecipeToml` parses the recipe
- **THEN** validation SHALL fail with an explicit error naming the unsupported validation key

### Requirement: [provides.brief] optional slot in recipe.toml

The `[provides]` table in `recipe.toml` SHALL support an optional `[provides.brief]` table.
When present, it declares per-section brief fragments that the AGENTS.md renderer
(`internal/sync/agentsrender.go`) merges into the runtime brief. When absent, the recipe contributes
no fragments and all existing parse, add, and sync behavior is unchanged.

#### Scenario: [provides.brief] absent — recipe parses and syncs unchanged

- **GIVEN** a valid `recipe.toml` with no `[provides.brief]` table
- **WHEN** `schema.LoadRecipeToml` parses the recipe
- **THEN** validation SHALL pass
- **AND** the parsed `Recipe` SHALL have `BriefFragments` equal to nil
- **AND** sync SHALL process the recipe without error

#### Scenario: [provides.brief] present with simple array form

- **GIVEN** a `recipe.toml` containing:
  ```toml
  [provides.brief]
  workflow_rules = [
    "Create a dedicated worktree for changes that modify code.",
    "Do not push to `{config.integration_branch}` without a PR.",
  ]
  ```
- **WHEN** `schema.LoadRecipeToml` parses the recipe
- **THEN** validation SHALL pass
- **AND** the `BriefFragments.WorkflowRules` list SHALL contain two `BriefFragment` entries
- **AND** each entry SHALL have `Key` nil and `Text` equal to the corresponding string

#### Scenario: [provides.brief] present with inline-table form

- **GIVEN** a `recipe.toml` containing:
  ```toml
  [[provides.brief.context_sources]]
  key = "trello-source-of-truth"
  text = "Trello is the source of truth for work state and dependencies."
  ```
- **WHEN** `schema.LoadRecipeToml` parses the recipe
- **THEN** validation SHALL pass
- **AND** `BriefFragments.ContextSources` SHALL contain one entry with `Key = "trello-source-of-truth"` and the specified `Text`

#### Scenario: [provides.brief] with both contributable sections

- **GIVEN** a `recipe.toml` with `[provides.brief]` declaring both `workflow_rules` (simple array) and `context_sources` (inline-tables)
- **WHEN** `schema.LoadRecipeToml` parses the recipe
- **THEN** validation SHALL pass
- **AND** both section lists SHALL be populated in the `BriefFragments` object

### Requirement: BriefFragment and BriefFragments dataclasses

`internal/schema/recipe.go` SHALL define:

- `BriefFragment`: a struct with fields `Key` (nil when the fragment has no key) and `Text`.
- `BriefFragments`: a struct with one slice field per contributable section (`RuntimeFlow`,
  `ContextSources`, `ConflictPolicy`, `WorkflowRules`, `UsefulCommands`, `McpDescriptions`), each a
  list of `BriefFragment`. A section the recipe does not declare SHALL stay nil; a declared empty
  array SHALL be an empty list.

The `Recipe` struct SHALL include a field `BriefFragments *BriefFragments`. (The heading keeps its
historical name; the container types are Go structs, not dataclasses.)

#### Scenario: BriefFragment normalized correctly for simple string

- **GIVEN** a fragment text parsed from a simple string array element `"Do X."`
- **WHEN** the parser normalizes it
- **THEN** the resulting `BriefFragment` SHALL have `Key` nil and `Text = "Do X."`

#### Scenario: BriefFragment normalized correctly for inline-table

- **GIVEN** a fragment inline-table `{key = "foo", text = "Do Y."}`
- **WHEN** the parser normalizes it
- **THEN** the resulting `BriefFragment` SHALL have `Key = "foo"` and `Text = "Do Y."`

### Requirement: Validation of [provides.brief] content

`schema.LoadRecipeToml` SHALL validate `[provides.brief]` entries and fail with explicit errors for:

1. Fragment declared for `intro` or `purpose` (project-only sections).
2. Fragment declared for an unknown section name.
3. Inline-table entry missing `text` or `key`.
4. Mixed forms in a single section (TOML array value AND inline-table entries simultaneously).

#### Scenario: intro section in [provides.brief] causes validation failure

- **GIVEN** a `recipe.toml` with `[provides.brief].intro = ["My intro."]`
- **WHEN** `schema.LoadRecipeToml` parses the recipe
- **THEN** validation SHALL fail with an explicit error stating `intro` is a project-only section

#### Scenario: purpose section in [provides.brief] causes validation failure

- **GIVEN** a `recipe.toml` with `[provides.brief].purpose = ["My purpose."]`
- **WHEN** `schema.LoadRecipeToml` parses the recipe
- **THEN** validation SHALL fail with an explicit error stating `purpose` is a project-only section

#### Scenario: Unknown section name causes validation failure

- **GIVEN** a `recipe.toml` with `[provides.brief].custom_rules = ["A rule."]`
- **WHEN** `schema.LoadRecipeToml` parses the recipe
- **THEN** validation SHALL fail with an explicit error naming `custom_rules` as unknown and listing the valid section names

#### Scenario: Inline-table with missing text field fails validation

- **GIVEN** a `[[provides.brief.workflow_rules]]` entry containing only `key = "foo"` (no `text`)
- **WHEN** `schema.LoadRecipeToml` parses the recipe
- **THEN** validation SHALL fail with an explicit error naming the missing `text` field

#### Scenario: Inline-table with missing key field fails validation

- **GIVEN** a `[[provides.brief.workflow_rules]]` entry containing only `text = "A rule."` (no `key`)
- **WHEN** `schema.LoadRecipeToml` parses the recipe
- **THEN** validation SHALL fail with an explicit error naming the missing `key` field

### Requirement: Recipe package layout

A recipe SHALL be declared in a directory `catalog/recipes/<id>/` containing at minimum a `recipe.toml` file. The directory MAY contain `skills/`, `commands/`, `templates/`, and `docs/` subdirectories.

A recipe MAY include canonical root files for human and agent audiences:
- `README.md` (human audience): describes what the recipe does, installation, and configuration. MAY be declared in `provides.docs[]` with target `ai-specs/recipes/<id>/README.md`; the declaration is accepted but sync does not write that path, and the file at the recipe root is not implicitly installed.
- `init.md` (agent audience): executable initialization contract referenced by `[init].prompt`. When `[init]` is declared, the file SHOULD live at the recipe root (`init.md`) rather than under `docs/`.

The audience separation is canonical:
- Recipe root holds files describing the recipe to its consumers (human via `README.md`, agent via `init.md`).
- `skills/<skill-id>/SKILL.md` holds bundled skill definitions (one subdirectory per declared skill in `provides.skills`).
- `docs/` is reserved for documentation assets that will be materialized into consumer projects via `provides.docs[]`.
- `commands/` and `templates/` hold their respective primitive sources.

#### Scenario: Recipe with canonical root files

- **WHEN** a recipe directory contains `recipe.toml`, `README.md`, and `init.md` at the root
- **AND** `recipe.toml` declares `[init].prompt = "init.md"`
- **THEN** validation SHALL pass
- **AND** the recipe SHALL be considered well-formed under the canonical layout

#### Scenario: Multi-skill recipe

- **WHEN** a recipe declares two skills in `provides.skills`
- **THEN** each skill SHALL live at `skills/<skill-id>/SKILL.md`
- **AND** no `SKILL.md` SHALL exist at the recipe root

### Requirement: Init prompt path validation (extended)

The init `prompt` value SHALL be a relative path inside the recipe directory. The parser SHALL
reject absolute paths, parent-directory traversal, empty paths, directory paths, and paths that
do not exist.

The parser SHALL accept any relative path inside the recipe directory; the canonical layout
recommends `init.md` at the root, but `docs/init.md` and other relative paths SHALL remain
valid for backward compatibility.

#### Scenario: Prompt path at recipe root

- **GIVEN** `[init]` declares `prompt = "init.md"`
- **AND** `catalog/recipes/example/init.md` exists as a file
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass

### Requirement: Config fields required when another config value matches

A `[config.<field>]` table MAY declare `required_when = { <config key> = "<value>" }`. The
value is a table from declared `[config]` keys to expected string values. The field is required
when `required = true`, or when every pair holds over the effective config, where a key missing
from the manifest takes its declared default. The table follows the `when_config` parsing rules:
it MUST be a table, every key MUST name a declared `[config]` field, and every value MUST be a
string. Otherwise validation fails naming `[config.<field>].required_when`. Sync's `validate-config`
hook and the merge-config missing-required check enforce the field with this one rule.
Traces S1 and S2: "`team_key` (Linear) and `board_id` (Trello) are required per provider."

#### Scenario: Field required under a matching provider
- **GIVEN** `board_id` declares `required_when = { provider = "trello" }` and `team_key` declares `required_when = { provider = "linear" }`
- **WHEN** the manifest sets `provider = "linear"` with `team_key` and no `board_id`
- **THEN** sync MUST accept the config
- **AND** with `provider = "trello"` and no `board_id`, sync MUST fail naming `board_id`

#### Scenario: Declared default applies to the condition
- **GIVEN** a manifest that sets no `provider`
- **WHEN** `board_id` is checked
- **THEN** the default `trello` applies and `board_id` is required

#### Scenario: Undeclared key and non-table are refused
- **GIVEN** `required_when = { team = "linear" }` where `team` is not a `[config]` field
- **WHEN** the recipe is parsed
- **THEN** validation MUST fail naming the field and the key `team`
- **AND** a `required_when` value that is not a table MUST fail validation

Pinned: `TestRequiredWhenParsesAndValidatesItsKeys`, `TestRequiredWhenRejectsUndeclaredKey`,
`TestRequiredWhenRejectsNonTable`, `TestFieldRequiredForFollowsRequiredWhen`
(`internal/schema/tracker_flow_when_test.go`), `TestTrackerFlowCatalogProviderContract`
(`internal/schema/tracker_flow_catalog_test.go`), `TestValidateConfigEnforcesRequiredWhen`
(`internal/sync/tracker_flow_when_test.go`) and `TestMergeConfigRequiredWhenHoldsReportsMissingLikeRequired`
(`internal/sync/tracker_flow_seams_test.go`). The non-string value refusal runs through the shared
parser; `TestMcpPresetWhenConfigRejectsNonStringValue` pins that parser on `[provides.mcp]`.

### Requirement: MCP presets carry when_config

A `[[provides.mcp]]` preset MAY declare `when_config = { <config key> = "<value>" }`, with the
same key, table and string rules as `required_when`. A preset whose condition does not hold over
the effective config is not in force: it is not rendered into the derived MCP configs, not
counted by `doctor`, and its env variables are neither scaffolded nor required. The `when_config`
key is never rendered: it is stripped with `id`. A preset without `when_config` is always in
force. `[[deps.cli]].when_config` uses the same parser and rule. Traces S2 (the `linear` preset
is in force only for `provider = "linear"`) and S4 (`jinna` declares no preset).

#### Scenario: Only the bound preset is rendered
- **GIVEN** a recipe with presets `trello-srv` (`when_config = { provider = "trello" }`) and `linear-srv` (`when_config = { provider = "linear" }`)
- **WHEN** the manifest sets `provider = "linear"` and sync renders the MCP configs
- **THEN** `linear-srv` MUST be rendered and `trello-srv` MUST NOT
- **AND** no rendered server MUST carry a `when_config` key

#### Scenario: Undeclared key or non-table is refused
- **GIVEN** a preset whose `when_config` names a key that is not a `[config]` field, or is not a table
- **WHEN** the recipe is parsed
- **THEN** validation MUST fail naming `[provides.mcp][<n>].when_config`

Pinned: `TestMcpPresetWhenConfigParsesOutOfTheRenderedConfig`, `TestMcpPresetWhenConfigRejectsNonTable`,
`TestMcpPresetWhenConfigRejectsNonStringValue`, `TestMcpPresetWhenConfigRejectsUndeclaredKey`,
`TestMcpPresetsForFiltersByEffectiveConfigAndDefaults` (`internal/schema/tracker_flow_when_test.go`),
`TestBuildRecipeMCPRendersOnlyTheBoundProviderPreset` and `TestBuildRecipeMCPUsesTheConfigDefaultWhenUnset`
(`internal/sync/tracker_flow_when_test.go`), `TestCollectEnvVarsFollowsTheBoundTrackerProvider` and
`TestRecipeMcpCountFollowsTheBoundTrackerProvider` (`internal/doctor/tracker_flow_provider_test.go`).

### Requirement: Pinned dep skills

A `[[provides.skills]]` entry with `source = "dep"` MAY declare `ref`, a full 40-character commit SHA. Any
other value, or `ref` on a bundled skill, SHALL be a validation error. Sync SHALL download a pinned source
once per CLI home and reuse it for every skill, project and later sync, so a sync whose pinned sources are
already cached needs no network. Without network and without a cached copy, sync SHALL fail and name the
source and the commit. An interrupted download SHALL NOT leave a source that a later sync would accept.

#### Scenario: Second sync is offline

- **GIVEN** a project whose recipe dep skills are pinned and were synced once
- **WHEN** the source repository becomes unreachable and sync runs again
- **THEN** sync succeeds and the skills are unchanged

#### Scenario: Several skills from one source

- **GIVEN** five dep skills with the same `url` and `ref`
- **WHEN** sync runs with an empty cache
- **THEN** the source is downloaded once

### Requirement: Config fields the wizards do not ask

A `[config.<field>]` MAY declare `prompt = false`. The interactive wizards SHALL skip that field and keep its
manifest value or default; `recipe configure --set` and hand edits SHALL keep working for it.

#### Scenario: Field skipped

- **GIVEN** a recipe field with `prompt = false` and a default
- **WHEN** `ai-specs configure-recipes` runs
- **THEN** no question names that field and its value is unchanged
