## MODIFIED Requirements

### Requirement: Structured fields resolved from --resolved-config

The brief renderer MUST accept a `--resolved-config <path>` input
(`RenderAgentsOptions.ResolvedConfigPath`) whose value is a JSON file. When supplied, the
renderer MUST read `bindings`, `recipes` and `enabled` from it and emit: the project name
(`[project].name`), the enabled runtimes (`[agents].enabled`), the integration branch (the
bound `worktree-isolation` recipe's `integration_branch`, else `worktree-flow`'s, else
`vcs-flow`'s `base_branch`), the repo topology (when it is declared or `worktree-flow`
is enabled), the vault scope (the bound `canonical-store` recipe's `vault_scope`), the
tracker board id (the bound `tracker` recipe's `board_id`), the test command (the bound
`test-runner` recipe's `test_command`, else `tdd-flow`'s), the VCS provider bullet, and the
configured MCP servers.

#### Scenario: board_id needle present

- GIVEN `bindings.tracker` is `trello-mcp-workflow`
- AND the resolved config has `recipes.trello-mcp-workflow.board_id = "abc123"`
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

### Requirement: VCS provider bullet uses binding recipe id

The Runtime Flow VCS supplemental bullet MUST be emitted from the bound `vcs-pr-flow`
recipe id. Only the `vcs-flow` recipe carries a provider: its label is derived from
`recipes.vcs-flow.config.provider` (`github` → GitHub and `gh`, `gitlab` → GitLab and
`glab`, `bitbucket` → Bitbucket and `bb`), with `github` as the declared default. Any
other bound id renders the generic label.

#### Scenario: Provider drives the label
- GIVEN `resolved-config` has `bindings.vcs-pr-flow = "vcs-flow"`
- AND `recipes.vcs-flow.config.provider = "gitlab"`
- WHEN the Runtime Flow section renders
- THEN the VCS bullet names GitLab and the `glab` CLI

#### Scenario: Base branch still configurable
- GIVEN `bindings.vcs-pr-flow = "vcs-flow"`
- AND `recipes.vcs-flow.config.base_branch = "main"`
- WHEN the Runtime Flow section renders
- THEN the VCS bullet includes `base branch: \`main\``
