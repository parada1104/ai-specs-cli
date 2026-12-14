## MODIFIED Requirements

### Requirement: Structured fields resolved from --resolved-config

The brief renderer MUST accept a `--resolved-config <path>` input
(`RenderAgentsOptions.ResolvedConfigPath`) whose value is a JSON file. When supplied, the
renderer MUST read `bindings`, `recipes` and `enabled` from it and emit: the project name
(`[project].name`), the enabled runtimes (`[agents].enabled`), the integration branch (the
bound `worktree-isolation` recipe's `integration_branch`, else `worktree-flow`'s, else
`vcs-flow`'s `base_branch`), the repo topology (when it is declared or `worktree-flow`
is enabled), the vault scope (the bound `canonical-store` recipe's `vault_scope`), the
tracker board id (the bound `tracker` recipe's `board_id`), the VCS provider bullet, and the
configured MCP servers. The test commands are not read from `--resolved-config`; they render
from `[project]` (see the Useful Commands requirement and `project-test-command`).

#### Scenario: board_id needle present

- GIVEN `bindings.tracker` is `trello-mcp-workflow`
- AND the resolved config has `recipes.trello-mcp-workflow.board_id = "abc123"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain `abc123`

#### Scenario: integration_branch needle present

- GIVEN the resolved config has `recipes.worktree-flow.integration_branch = "development"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain the string `development`

#### Scenario: test command not taken from the resolved config

- GIVEN the resolved config has `recipes.tdd-flow.test_command = "./tests/run.sh"`
- AND `ai-specs.toml` declares `[project].test_command = "./custom.sh"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain `./custom.sh`
- AND the output MUST NOT contain `./tests/run.sh`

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

## ADDED Requirements

### Requirement: Useful Commands render the declared test commands

The `## Useful Commands` section MUST render the commands returned by `testcmd.Resolve` over the
manifest's `[project]` table, in declared order. A root command keeps the labels `- Full validation:`
(when it contains `validate.sh`) or `- Focused tests:`. A subrepo command MUST be labelled with its
scope as `- Tests (<subrepo>): \`<cmd>\``. An invalid declaration MUST render no command line and MUST
NOT fail the render. The rendered brief MUST NOT contain a literal `{config.test_command}` placeholder.

#### Scenario: root and subrepo commands

- GIVEN `[project]` declares `test_command = "./tests/validate.sh"`, `subrepos = ["web"]` and `[project.test_commands] "web" = "npm test"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain `- Full validation: \`./tests/validate.sh\`` and `- Tests (web): \`npm test\``

#### Scenario: invalid declaration

- GIVEN `[project.test_commands]` declares a key that is not in `[project].subrepos`
- WHEN the brief renderer renders the manifest
- THEN the `## Useful Commands` heading MUST still be emitted
- AND no test command line MUST be rendered
