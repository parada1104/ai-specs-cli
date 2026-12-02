# Delta for recipe-brief-fragments

## MODIFIED Requirements

### Requirement: [provides.brief] slot in recipe.toml

A `recipe.toml` MAY declare a `[provides.brief]` table. When absent, the recipe contributes
no fragments and MUST NOT cause any change in renderer behavior.

#### Scenario: Recipe without [provides.brief]

- **GIVEN** a `recipe.toml` that does not contain `[provides.brief]`
- **WHEN** the manifest parser processes the recipe
- **THEN** the recipe SHALL be considered valid
- **AND** no brief fragments SHALL be associated with it
- **AND** the AGENTS.md renderer (`internal/sync/agentsrender.go`) SHALL produce output identical to rendering without that recipe

### Requirement: Two supported fragment forms

`[provides.brief]` SHALL support two syntactic forms for each contributable section.
Both forms MUST be accepted and normalized internally to a fragment with an optional `Key` (nil for
Form 1) and a `Text`.

**Form 1 — simple string array** (key is nil):
```toml
[provides.brief]
workflow_rules = [
  "Create a dedicated worktree for changes that write artifacts or modify code.",
  "Do not push to `{config.integration_branch}` without a PR.",
]
```

**Form 2 — array of inline-tables with explicit key** (enables semantic deduplication):
```toml
[[provides.brief.context_sources]]
key = "trello-source-of-truth"
text = "Trello is the source of truth for work state and dependencies."
```

A single section MAY NOT mix both forms in the same recipe declaration. Mixed-form
declarations SHALL cause a validation error.

#### Scenario: Simple array form parsed and normalized

- **GIVEN** a `recipe.toml` where `[provides.brief].workflow_rules` is a TOML string array
- **WHEN** `schema.LoadRecipeToml` (`internal/schema/recipe.go`) parses the recipe
- **THEN** each string SHALL be normalized to a `BriefFragment` with `Key` nil and `Text` equal to the string
- **AND** the resulting `BriefFragments.WorkflowRules` list SHALL preserve declaration order

#### Scenario: Inline-table form parsed and normalized

- **GIVEN** a `recipe.toml` where `[[provides.brief.context_sources]]` entries each declare `key` and `text`
- **WHEN** `schema.LoadRecipeToml` parses the recipe
- **THEN** each entry SHALL be normalized to a `BriefFragment` with the declared `Key` and `Text`
- **AND** the `Key` field SHALL be preserved for semantic deduplication

#### Scenario: Mixed-form declaration rejected

- **GIVEN** a `recipe.toml` where a section uses both a string array value AND inline-table entries
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit error naming the section and stating that mixed forms are not allowed

#### Scenario: Empty section array accepted

- **GIVEN** a `recipe.toml` where `[provides.brief].workflow_rules = []`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL pass
- **AND** the recipe SHALL contribute zero fragments for that section

#### Scenario: Inline-table missing text field

- **GIVEN** a `[[provides.brief.context_sources]]` entry that declares `key` but omits `text`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit error naming the missing `text` field

#### Scenario: Inline-table missing key field

- **GIVEN** a `[[provides.brief.context_sources]]` entry that declares `text` but omits `key`
- **WHEN** the recipe is parsed
- **THEN** validation SHALL fail with an explicit error naming the missing `key` field

### Requirement: {config.KEY} substitution in fragments

Fragment text strings MUST support `{config.KEY}` placeholder substitution using values
from the recipe's merged config (the same config namespace used elsewhere in the recipe).
Substitution is best-effort: a missing key MUST leave the placeholder verbatim and MUST
NOT cause the render to fail or raise an error.

The substitution namespace is `config.KEY` (not bare `KEY`): `{config.integration_branch}`
resolves to the value of `integration_branch` from the merged recipe config.

#### Scenario: {config.KEY} substituted with resolved value

- **GIVEN** a `recipe.toml` fragment text `"Do not push to \`{config.integration_branch}\` without a PR."`
- **AND** the recipe's merged config contains `integration_branch = "development"`
- **WHEN** the AGENTS.md renderer renders the fragment
- **THEN** the rendered text MUST be `"Do not push to \`development\` without a PR."`

#### Scenario: Missing config key leaves placeholder verbatim

- **GIVEN** a fragment text `"Push to {config.base_branch} via PR."`
- **AND** the recipe's merged config does NOT contain `base_branch`
- **WHEN** the AGENTS.md renderer renders the fragment
- **THEN** the rendered text MUST be `"Push to {config.base_branch} via PR."` (placeholder preserved)
- **AND** the render MUST NOT fail or raise an exception

#### Scenario: Bare key reference (without config. prefix) is not substituted

- **GIVEN** a fragment text `"Use {integration_branch} branch."`
- **WHEN** the AGENTS.md renderer renders the fragment
- **THEN** the text `{integration_branch}` MUST NOT be substituted
- **AND** the rendered text MUST be `"Use {integration_branch} branch."` (verbatim)

### Requirement: Brace escape rule

In fragment text strings, `{{` MUST render as a literal `{` and `}}` MUST render as a
literal `}`. This escape rule applies only in recipe `[provides.brief]` fragment strings.
It MUST NOT apply to manifest `[brief]` prose, `intro`, or `purpose`.

#### Scenario: {{ and }} render as literal braces

- **GIVEN** a fragment text `"Use {{config.KEY}} syntax in your templates."`
- **WHEN** the AGENTS.md renderer renders the fragment
- **THEN** the rendered text MUST be `"Use {config.KEY} syntax in your templates."`

#### Scenario: Mixed escape and substitution in the same string

- **GIVEN** a fragment text `"Run \`{config.test_command}\` (not {{skip}})."`
- **AND** `config.test_command = "./tests/run.sh"`
- **WHEN** the AGENTS.md renderer renders the fragment
- **THEN** the rendered text MUST be `"Run \`./tests/run.sh\` (not {skip})."`

#### Scenario: Manifest [brief] prose is never substituted

- **GIVEN** a manifest `[brief].workflow_rules` containing `"Run {config.test_command}"`
- **WHEN** the AGENTS.md renderer renders the brief
- **THEN** the text `{config.test_command}` MUST NOT be substituted
- **AND** the rendered text MUST be `"Run {config.test_command}"` (verbatim)

### Requirement: mcp_descriptions override-fills-gap rule

A recipe MAY declare default MCP descriptions for the MCP servers it owns via
`[provides.brief].mcp_descriptions`. Each entry is a `key`/`text` pair
(`[[provides.brief.mcp_descriptions]]` with `key = "<server>"` and `text = "<description>"`);
an entry without a `key` (a plain string in the simple array form) SHALL be ignored by the renderer.
The project manifest `[brief].mcp_descriptions` entries OVERRIDE the recipe defaults on a per-server
basis. If the project declares no entry for a given server, the recipe's declared value fills the gap.

The precedence rule is: project `[brief].mcp_descriptions.<server>` wins if present;
the recipe entry whose `key` is `<server>` is used only when the project has
no entry for that server.

#### Scenario: Recipe fills mcp_descriptions gap

- **GIVEN** a recipe that declares a `[[provides.brief.mcp_descriptions]]` entry with `key = "trello"` and `text = "Project tracking via Trello."`
- **AND** the project manifest `[brief]` does NOT contain an `mcp_descriptions.trello` entry
- **WHEN** the AGENTS.md renderer renders the MCP section
- **THEN** the rendered MCP section for `trello` MUST use `"Project tracking via Trello."`

#### Scenario: Project overrides recipe mcp_descriptions

- **GIVEN** a recipe that declares a `[[provides.brief.mcp_descriptions]]` entry with `key = "trello"` and `text = "Recipe default."`
- **AND** the project manifest `[brief].mcp_descriptions.trello = "Project override."`
- **WHEN** the AGENTS.md renderer renders the MCP section
- **THEN** the rendered MCP section for `trello` MUST use `"Project override."`
- **AND** the recipe value `"Recipe default."` MUST NOT appear in the output

#### Scenario: Multiple recipes, non-overlapping mcp_descriptions

- **GIVEN** recipe A declares an `mcp_descriptions` entry with `key = "trello"` and `text = "A's description."`
- **AND** recipe B declares an `mcp_descriptions` entry with `key = "github"` and `text = "B's description."`
- **AND** the project manifest `[brief]` contains no `mcp_descriptions` entries
- **WHEN** the AGENTS.md renderer renders the MCP section
- **THEN** the trello server entry MUST use `"A's description."`
- **AND** the github server entry MUST use `"B's description."`

#### Scenario: Keyless mcp_descriptions entry ignored

- **GIVEN** a recipe that declares `[provides.brief].mcp_descriptions = ["Some description."]` (simple array form)
- **WHEN** the AGENTS.md renderer renders the MCP section
- **THEN** no server entry MUST be produced from that string

## ADDED Requirements

### Requirement: workflow_rules of unbound VCS sibling recipes are excluded

When the renderer merges `workflow_rules` fragments, it SHALL exclude the fragments of the
VCS sibling recipes (`git-pr-flow`, `gitlab-mr-flow`, `bitbucket-pr-flow`) that are not bound
to the `vcs-pr-flow` capability. When `vcs-pr-flow` is bound, only the bound sibling's
fragments are kept among the siblings; when it is not bound, the fragments of all three siblings
are excluded. Other enabled recipes are unaffected.

#### Scenario: Only the bound VCS sibling contributes workflow_rules

- **GIVEN** `git-pr-flow` and `gitlab-mr-flow` are enabled and both declare `workflow_rules` fragments
- **AND** `vcs-pr-flow` is bound to `git-pr-flow`
- **WHEN** the AGENTS.md renderer renders `## Workflow Rules`
- **THEN** the fragments of `git-pr-flow` MUST appear
- **AND** the fragments of `gitlab-mr-flow` MUST NOT appear

#### Scenario: No VCS binding excludes all VCS siblings

- **GIVEN** `git-pr-flow` is enabled and declares `workflow_rules` fragments
- **AND** `vcs-pr-flow` is not bound
- **WHEN** the AGENTS.md renderer renders `## Workflow Rules`
- **THEN** the fragments of `git-pr-flow` MUST NOT appear
