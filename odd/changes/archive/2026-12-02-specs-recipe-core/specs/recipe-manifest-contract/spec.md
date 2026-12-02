# Delta for recipe-manifest-contract

## MODIFIED Requirements

### Requirement: Recipe instance declaration
A project MAY declare an installed recipe using a top-level `[recipes.<id>]` table. The table SHALL contain `enabled` (boolean, required). `version` is not required. Sync SHALL materialize the CLI catalog version with no pin fail-close. Legacy `version` keys SHALL be ignored with a WARN and MUST NOT block sync. Floating or `min_version` pins are not supported. The `id` MUST match a recipe in the CLI recipe catalog.

#### Scenario: No version
- **GIVEN** an enabled recipe with no `version` key
- **WHEN** sync runs
- **THEN** catalog content is materialized successfully

#### Scenario: Legacy WARN
- **GIVEN** an enabled recipe with a stale `version` key
- **WHEN** sync runs
- **THEN** a WARN is emitted
- **AND** sync succeeds with current catalog content

#### Scenario: Recipe disabled
- **WHEN** `[recipes.runtime-memory-openmemory]` declares `enabled = false`
- **THEN** sync SHALL skip materialization for this recipe
- **AND** sync SHALL NOT fail

#### Scenario: Unknown recipe ID
- **WHEN** manifest declares `[recipes.unknown-id]` and the catalog has no such recipe
- **THEN** sync SHALL fail with `recipe unknown-id: recipe.toml not found or not parseable`
- **AND** `ai-specs recipe add unknown-id` SHALL fail with `Recipe 'unknown-id' not found in catalog/recipes/: recipe directory not found: <path>`

### Requirement: [brief].render validation

The value of `[brief].render` MUST be a TOML boolean (`true` or `false`).
Non-boolean values (including capitalized `True`/`False` or string `"false"`)
SHALL be rejected by `ai-specs doctor` with an ERROR (check `brief-render`) reading
`[brief].render must be a boolean (true or false); got <type>` and the hint
`use true or false in lowercase`. Sync does not reject them: a non-boolean value
falls back to the fail-safe default, managed `AGENTS.md` rendering enabled.

#### Scenario: Lowercase boolean accepted

- **GIVEN** a manifest declaring `[brief] render = false`
- **WHEN** the manifest is validated
- **THEN** validation SHALL pass

#### Scenario: Invalid boolean rejected by doctor

- **GIVEN** a manifest declaring `[brief] render = "false"` (string)
- **WHEN** `ai-specs doctor` runs
- **THEN** doctor SHALL report an ERROR referencing `[brief].render`
- **AND** the error MUST indicate that a boolean is required

#### Scenario: Invalid boolean does not fail sync

- **GIVEN** a manifest declaring `[brief] render = "false"` (string)
- **WHEN** `ai-specs sync` runs
- **THEN** sync SHALL treat rendering as enabled
- **AND** sync SHALL NOT fail because of `[brief].render`

#### Scenario: Capitalized True rejected at parse time

- **GIVEN** a manifest file containing `render = True` (invalid TOML boolean)
- **WHEN** the manifest is parsed
- **THEN** parsing SHALL fail with a TOML decode error
- **OR** if caught by doctor, report an explicit boolean-format guidance message

### Requirement: [brief] table scope reduced to project voice

The manifest `[brief]` table is the project's voice. After this change, `intro` and
`purpose` remain exclusively under `[brief]` and MUST NOT be contributed by recipes.
The contributable sections (`runtime_flow`, `context_sources`, `conflict_policy`,
`workflow_rules`, `useful_commands`, `mcp_descriptions`) become optional in `[brief]`:
they augment or override recipe fragments rather than being the sole source.

A manifest `[brief]` with only `intro` and `purpose` (no contributable sections) is
valid and sufficient. The rendered brief will be populated for contributable sections
by enabled recipe fragments.

#### Scenario: Manifest [brief] with only intro and purpose — contributable sections populated by recipes

- **GIVEN** a manifest containing:
  ```toml
  [brief]
  intro = "Demo service for orders."
  purpose = "Process and reconcile order events."
  ```
- **AND** the enabled recipe `worktree-flow` contributes `workflow_rules` fragments
- **WHEN** the AGENTS.md renderer (`internal/sync/agentsrender.go`) renders the manifest
- **THEN** the output MUST contain `## Workflow Rules` populated by recipe fragments
- **AND** `intro` and `purpose` MUST appear from the manifest (project voice)

#### Scenario: Manifest [brief] with no contributable section keys is valid

- **GIVEN** a manifest `[brief]` table containing only `intro` and `purpose`
- **WHEN** `ai-specs sync` runs
- **THEN** validation SHALL pass
- **AND** sync SHALL NOT fail with a missing-key error for any contributable section

#### Scenario: Manifest [brief] additions to contributable sections append after recipe fragments

- **GIVEN** a manifest `[brief].context_sources = ["Project-specific source."]`
- **AND** recipe `vault-canonical-store` contributes a `context_sources` fragment
- **WHEN** the AGENTS.md renderer renders the manifest (APPEND default)
- **THEN** the recipe fragment MUST appear BEFORE `"Project-specific source."` in `## Context Sources`

### Requirement: <section>_mode = "replace" suppresses recipe fragments per section

A project author MAY set `<section>_mode = "replace"` as a sibling key in `[brief]` to
suppress all recipe contributions for that specific section. In REPLACE mode, only the
manifest-authored content for that section is rendered.

The `_mode` suffix follows the section name: `workflow_rules_mode`, `context_sources_mode`,
`runtime_flow_mode`, `conflict_policy_mode`, `useful_commands_mode`.

The key is optional for every section. When absent, APPEND mode applies by default.

#### Scenario: workflow_rules_mode = "replace" suppresses recipe contributions

- **GIVEN** the manifest declares:
  ```toml
  [brief]
  workflow_rules_mode = "replace"
  workflow_rules = ["Only this project-specific rule."]
  ```
- **AND** an enabled recipe contributes `workflow_rules` fragments
- **WHEN** the AGENTS.md renderer renders the manifest
- **THEN** `## Workflow Rules` MUST contain ONLY `"Only this project-specific rule."`
- **AND** NO recipe-contributed `workflow_rules` fragments MUST appear

#### Scenario: Replace mode for one section does not affect others

- **GIVEN** `workflow_rules_mode = "replace"` is set in `[brief]`
- **AND** an enabled recipe also contributes `context_sources` fragments
- **WHEN** the AGENTS.md renderer renders the manifest
- **THEN** `## Context Sources` MUST still include recipe fragments (APPEND default)

#### Scenario: APPEND is the default when no _mode key is present

- **GIVEN** the manifest `[brief]` contains `workflow_rules = ["Extra rule."]` but no `workflow_rules_mode` key
- **AND** a recipe contributes a `workflow_rules` fragment `"Recipe rule."`
- **WHEN** the AGENTS.md renderer renders the manifest
- **THEN** `## Workflow Rules` MUST contain both `"Recipe rule."` and `"Extra rule."`
- **AND** `"Recipe rule."` MUST appear BEFORE `"Extra rule."`

#### Scenario: Unknown _mode value causes validation failure

- **GIVEN** the manifest declares `workflow_rules_mode = "merge"`
- **WHEN** `ai-specs sync` runs
- **THEN** validation SHALL fail with `[brief].workflow_rules_mode: invalid mode 'merge'; valid values are ['append', 'replace']`

### Requirement: intro and purpose remain project-only in [brief]

`intro` and `purpose` MUST remain exclusively under the project manifest `[brief]` table.
The renderer MUST NOT accept or apply any recipe contribution to these sections.
The manifest `[brief].intro` and `[brief].purpose` values MUST NOT undergo `{config.KEY}`
substitution (they are rendered verbatim).

#### Scenario: intro and purpose rendered verbatim from manifest

- **GIVEN** a manifest `[brief].intro = "This is the {project.name} service."` (contains braces)
- **WHEN** the AGENTS.md renderer renders the manifest
- **THEN** the rendered intro text MUST be `"This is the {project.name} service."` — no substitution performed

#### Scenario: intro absent from manifest — intro section omitted

- **GIVEN** a manifest `[brief]` that does not contain `intro`
- **WHEN** the AGENTS.md renderer renders the manifest
- **THEN** no intro blockquote section MUST appear in the output

### Requirement: mcp_descriptions in [brief] are project overrides

The manifest `[brief].mcp_descriptions` entries function as project-level overrides for
MCP server descriptions. For each server named in `mcp_descriptions`, the manifest value
takes precedence over any recipe-declared default for that server.

#### Scenario: Manifest mcp_descriptions overrides recipe default

- **GIVEN** a recipe declares a default description for the `trello` server (a `[[provides.brief.mcp_descriptions]]` entry with `key = "trello"`)
- **AND** the manifest `[brief].mcp_descriptions.trello = "Our custom Trello description."`
- **WHEN** the AGENTS.md renderer renders the MCP section
- **THEN** the trello server entry MUST use `"Our custom Trello description."`

#### Scenario: Manifest mcp_descriptions for one server does not affect others

- **GIVEN** the manifest `[brief].mcp_descriptions` contains an entry for `trello` only
- **AND** a recipe declares a default description for the `vault` server
- **WHEN** the AGENTS.md renderer renders the MCP section
- **THEN** the vault server entry MUST use the recipe-declared default (gap-fill)

### Requirement: Scaffold template [brief] reduced to intro and purpose

The project manifest scaffold template (`templates/ai-specs.toml.tmpl`) SHALL carry the
`[brief]` table only as a commented example limited to `render`, `intro` and `purpose`,
with an explanatory comment directing project authors to recipes for contributable
sections.

#### Scenario: New project scaffold does not pre-populate contributable sections

- **GIVEN** a new project initialized with `ai-specs init`
- **WHEN** the generated `ai-specs.toml` is inspected
- **THEN** the `[brief]` table MUST appear only as a commented example
- **AND** the example MUST contain only `render`, `intro` and `purpose`
- **AND** it MUST NOT pre-populate `workflow_rules`, `context_sources`, `conflict_policy`,
  `runtime_flow`, or `useful_commands`

#### Scenario: Scaffold comment explains recipe contributions

- **GIVEN** the generated scaffold `ai-specs.toml`
- **WHEN** a project author reads the `[brief]` section
- **THEN** a comment MUST state that enabled recipes contribute the behavioral sections through `[provides.brief]`
- **AND** the comment MUST mention that `<section>_mode = "replace"` can override recipe fragments
