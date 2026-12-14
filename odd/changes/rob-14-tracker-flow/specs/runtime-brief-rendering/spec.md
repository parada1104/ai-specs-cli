## MODIFIED Requirements

### Requirement: Structured fields resolved from --resolved-config

The brief renderer MUST accept a `--resolved-config <path>` input
(`RenderAgentsOptions.ResolvedConfigPath`) whose value is a JSON file. When supplied, the
renderer MUST read `bindings`, `recipes` and `enabled` from it and emit: the project name
(`[project].name`), the enabled runtimes (`[agents].enabled`), the integration branch (the
bound `worktree-isolation` recipe's `integration_branch`, else `worktree-flow`'s, else
`vcs-flow`'s `base_branch`), the repo topology (when it is declared or `worktree-flow`
is enabled), the vault scope (the bound `canonical-store` recipe's `vault_scope`), the
tracker identifier of the bound `tracker` recipe (its `board_id` for provider `trello`, its `team_key` for provider `linear`; none for `jinna`), the test command (the bound
`test-runner` recipe's `test_command`, else `tdd-flow`'s), the VCS provider bullet, and the
configured MCP servers.

#### Scenario: board_id needle present

- GIVEN `bindings.tracker` is `tracker-flow`
- AND the resolved config has `recipes.tracker-flow.provider = "trello"` and `recipes.tracker-flow.board_id = "abc123"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain `abc123`

#### Scenario: integration_branch needle present

- GIVEN the resolved config has `recipes.worktree-flow.integration_branch = "development"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain the string `development`

#### Scenario: test_command needle present

- GIVEN the resolved config has `recipes.tdd-flow.test_command = "./tests/run.sh"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain `./tests/run.sh`

#### Scenario: vault_scope needle present

- GIVEN `bindings.canonical-store` is `vault-canonical-store`
- AND the resolved config has `recipes.vault-canonical-store.vault_scope = "nnodes/proyectos/ai-specs"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain `nnodes/proyectos/ai-specs`

#### Scenario: --resolved-config absent

- GIVEN the brief renderer is run without `--resolved-config`
- WHEN the renderer runs
- THEN it MUST render successfully using only `[project]`, `[agents]`, `[brief]`, and `[mcp.*]`
- AND structured-field sections that require resolved config MUST be omitted

### Requirement: Capability-binding lookup names the provider recipe

The renderer MUST use the `bindings` map (`capability_id → recipe_id`) from `--resolved-config`
to select which recipe's resolved config supplies the `tracker` board id or team key, the `canonical-store`
vault scope and the `vcs-pr-flow` label and base branch. It MUST NOT hardcode a vendor recipe id
for those lookups. The Trello Tracking section MUST be omitted when no `tracker` is bound or the
bound recipe has no `board_id`, and the Linear Tracking section when the bound recipe has no `team_key`. Provider `jinna` renders neither section.

#### Scenario: Tracker capability selects the board

- GIVEN `bindings.tracker` is `other-tracker`
- AND the resolved config has `recipes.other-tracker.board_id = "xyz"` and `recipes.tracker-flow.board_id = "abc"`
- WHEN the brief is rendered
- THEN the `## Trello Tracking` section MUST contain ``- **Board**: `xyz` ``
- AND `abc` MUST NOT appear in it

#### Scenario: No tracker binding present

- GIVEN the bindings map does not contain a `tracker` entry
- WHEN the brief is rendered
- THEN the Trello Tracking section MUST be omitted

## ADDED Requirements

### Requirement: Tracker section follows the bound provider

The brief renderer MUST choose the tracker section by the bound recipe's `provider` (an unset
provider means `trello`). `trello` renders `## Trello Tracking` with the board when `board_id` is
set. `linear` renders `## Linear Tracking` with the team key when `team_key` is set. `jinna`
renders no tracking section. A section for a provider other than the bound one MUST NOT appear.
Traces S2: "Linear integrado como provider de `tracker-flow`."

#### Scenario: Linear team key renders the Linear section
- GIVEN `bindings.tracker` is `tracker-flow`
- AND the resolved config has `recipes.tracker-flow.provider = "linear"` and `recipes.tracker-flow.team_key = "ROB"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain ``## Linear Tracking`` with ``- **Team**: `ROB` ``
- AND the output MUST NOT contain `## Trello Tracking`

#### Scenario: Jinna renders no tracking section
- GIVEN `bindings.tracker` is `tracker-flow` and its provider is `jinna`
- WHEN the brief renderer renders the manifest
- THEN neither `## Trello Tracking` nor `## Linear Tracking` MUST appear

Pinned: `TestSectionTrelloRendersTheBoundTrackerProvider` (`internal/sync/agentsrender_test.go`).
